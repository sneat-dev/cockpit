package messageboard

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

var (
	identifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	handleName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

func validID(s string) bool { return identifier.MatchString(s) }

// Service is opt-in. The host must inject the board's isolated qualified DALgo
// database, authority and watching implementation. It must never pass its default DB.
type Service struct {
	db         dal.DB
	authority  Authority
	watcher    Watcher
	cursors    cipher.AEAD
	deployment string
}

// New requires explicit confirmation from the host that the isolated driver's
// transaction and ordered query contract and the continuity hook were qualified.
func New(db dal.DB, authority Authority, watcher Watcher, cursorKey []byte, deployment string, qualified bool) (*Service, error) {
	if !qualified || db == nil || authority == nil || watcher == nil || len(cursorKey) != 32 || !validID(deployment) {
		return nil, ErrUnavailable
	}
	block, err := aes.NewCipher(cursorKey)
	if err != nil {
		return nil, err
	}
	cursors, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, authority: authority, watcher: watcher, cursors: cursors, deployment: deployment}, nil
}

type sessionAssertionKey struct{}

type sessionAssertion struct {
	values []string
}

// WithSessionAssertion supplies the transport's assertions for comparison with
// the authenticated principal. The assertion never establishes an identity.
func WithSessionAssertion(ctx context.Context, values []string) context.Context {
	return context.WithValue(ctx, sessionAssertionKey{}, sessionAssertion{values: values})
}

func (s *Service) principal(ctx context.Context, space, credential string) (Principal, error) {
	if s == nil {
		return Principal{}, ErrUnavailable
	}
	if !validID(space) || credential == "" {
		return Principal{}, ErrDenied
	}
	p, err := s.authority.Authenticate(ctx, space, credential)
	if err != nil {
		return Principal{}, err
	}
	if !validID(p.Actor) || (p.Browser && p.Session != "") || (!p.Browser && !validID(p.Session)) {
		return Principal{}, ErrDenied
	}
	if assertion, fromHTTP := ctx.Value(sessionAssertionKey{}).(sessionAssertion); fromHTTP {
		values := assertion.values
		if p.Browser && len(values) != 0 || !p.Browser && (len(values) != 1 || values[0] != p.Session) {
			return Principal{}, ErrDenied
		}
	}
	return p, nil
}

type access struct {
	space string
	board *record.Key
	p     Principal
	actor actor
}

func (s *Service) authorize(ctx context.Context, tx dal.ReadTransaction, space, credential string, p Principal) (access, error) {
	a := access{space: space, board: boardKey(space), p: p}
	value, err := activeActor(ctx, tx, a.board, p.Actor)
	if err != nil {
		return a, err
	}
	if (value.Kind == "human") != p.Browser {
		return a, ErrDenied
	}
	if err := s.authority.VerifyCaller(ctx, tx, space, credential, p, value.Grant); err != nil {
		return a, err
	}
	a.actor = value
	return a, nil
}

func activeActor(ctx context.Context, tx dal.ReadTransaction, board *record.Key, id string) (actor, error) {
	a, err := read[actor](ctx, tx, key(board, actors, id))
	if record.IsNotFound(err) || (err == nil && (a.Status != "active" || !validID(a.Grant))) {
		return actor{}, ErrDenied
	}
	return a, err
}

func loadQuestion(ctx context.Context, tx dal.ReadTransaction, a access, id string) (message, error) {
	q, err := read[message](ctx, tx, key(a.board, messages, id))
	if record.IsNotFound(err) {
		return message{}, ErrDenied
	}
	if err != nil {
		return message{}, err
	}
	if q.Kind != "question" || q.Thread != id || len(q.Audience) != 2 || (q.Author != a.p.Actor && q.Assignee != a.p.Actor) {
		return message{}, ErrDenied
	}
	for _, audience := range q.Audience {
		if audience.Actor == a.p.Actor && audience.Grant == a.actor.Grant {
			return q, nil
		}
	}
	return message{}, ErrDenied
}

func (s *Service) peer(ctx context.Context, tx dal.ReadTransaction, a access, q message) (string, actor, error) {
	for _, ref := range q.Audience {
		if ref.Actor == a.p.Actor {
			continue
		}
		if !validID(ref.Actor) {
			return "", actor{}, ErrUnavailable
		}
		value, err := activeActor(ctx, tx, a.board, ref.Actor)
		if err != nil {
			return "", actor{}, err
		}
		if value.Grant != ref.Grant {
			return "", actor{}, ErrDenied
		}
		err = s.authority.VerifyGrant(ctx, tx, a.space, ref.Actor, ref.Grant)
		return ref.Actor, value, err
	}
	return "", actor{}, ErrUnavailable
}

func (s *Service) view(ctx context.Context, tx dal.ReadTransaction, a access, q message) (*Question, error) {
	question := &Question{ID: q.Thread, Author: q.Author, Assignee: q.Assignee, Session: q.Session, Body: q.Body, At: q.At,
		Blocking: q.Blocking, Choices: q.Choices, Recommended: q.Recommended, State: q.State, Terminal: q.Terminal,
		DecidedBy: q.DecidedBy, DecidedAt: q.DecidedAt}
	if requested := q.context(); requested != (Context{}) {
		if err := s.authority.VerifyContext(ctx, tx, a.space, a.p.Actor, requested); err == nil {
			question.Context = requested
		} else if !errors.Is(err, ErrDenied) {
			return nil, err
		}
	}
	if q.State == "pending" {
		question.CanAnswer = q.Assignee == a.p.Actor
		question.CanCancel = q.Author == a.p.Actor
		_, _, err := s.peer(ctx, tx, a, q)
		if err != nil && !errors.Is(err, ErrDenied) {
			return nil, err
		}
		question.CanReply = err == nil
	}
	if q.Terminal != "" {
		terminal, err := read[message](ctx, tx, key(a.board, messages, q.Terminal))
		if err != nil {
			return nil, err
		}
		if terminal.Thread != q.Thread || (terminal.Kind != "answer" && terminal.Kind != "cancel") {
			return nil, ErrUnavailable
		}
		question.Answer = terminal.Body
	}
	return question, nil
}

func digest(parts ...string) string {
	data, _ := json.Marshal(parts)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validate(op, id string, in Input) error {
	if !validID(in.Key) || (op != "ask" && !validID(id)) || (in.Entry != "" && !validID(in.Entry)) ||
		len(in.Body) > 64*1024 || !utf8.ValidString(in.Body) {
		return ErrInvalid
	}
	if op != "ask" && (in.Assignee != "" || in.Blocking || len(in.Choices) != 0 || in.Recommended != "" || in.Context != (Context{})) {
		return ErrInvalid
	}
	if in.Entry != "" && op != "read" && op != "ack" {
		return ErrInvalid
	}
	switch op {
	case "read", "ack":
		if in.Body != "" {
			return ErrInvalid
		}
	case "cancel":
	case "reply", "answer", "ask":
		if strings.TrimSpace(in.Body) == "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	if op != "ask" {
		return nil
	}
	if !handleName.MatchString(in.Assignee) || len(in.Choices) == 1 || len(in.Choices) > 10 {
		return ErrInvalid
	}
	for i, choice := range in.Choices {
		if strings.TrimSpace(choice) == "" || len(choice) > 256 || !utf8.ValidString(choice) || slices.Contains(in.Choices[:i], choice) {
			return ErrInvalid
		}
	}
	if in.Recommended != "" && !slices.Contains(in.Choices, in.Recommended) {
		return ErrInvalid
	}
	for _, ref := range []string{in.Worktree, in.Repo, in.Task, in.Effort} {
		if ref != "" && !validID(ref) {
			return ErrInvalid
		}
	}
	return nil
}

type cursor struct {
	Binding string
	High    int64
	Seq     int64
	ID      string
	Expiry  time.Time
}

func (s *Service) binding(a access, family, filter string) string {
	return digest(s.deployment, a.space, a.p.Actor, a.actor.Grant, fmt.Sprint(a.actor.Revision), family, filter)
}

func (s *Service) encode(c cursor) string {
	c.Expiry = time.Now().Add(15 * time.Minute)
	body, _ := json.Marshal(c)
	nonce := make([]byte, s.cursors.NonceSize())
	rand.Read(nonce)
	return base64.RawURLEncoding.EncodeToString(s.cursors.Seal(nonce, nonce, body, nil))
}

func (s *Service) decode(token, binding string, high int64) (cursor, error) {
	if token == "" {
		return cursor{Binding: binding, High: high}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(token)
	n := s.cursors.NonceSize()
	if err != nil || len(data) <= n || len(token) > 1024 {
		return cursor{}, ErrStale
	}
	body, err := s.cursors.Open(nil, data[:n], data[n:], nil)
	var c cursor
	if err != nil || json.Unmarshal(body, &c) != nil || c.Binding != binding || time.Now().After(c.Expiry) {
		return cursor{}, ErrStale
	}
	return c, nil
}
