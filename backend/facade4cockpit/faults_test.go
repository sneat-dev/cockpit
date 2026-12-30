package facade4cockpit_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/cockpit/backend/facade4cockpit"
)

var errInjected = errors.New("injected failure")

type configOption = func(*facade4cockpit.Config)

// sweepStorageFaults seeds a fresh database, then fails the 1st, 2nd, ... storage
// operation of run in turn. Every failure must reach the caller of run.
func sweepStorageFaults(t *testing.T, seed, run func(*facade4cockpit.Service, *fakeClock) error, opts ...configOption) {
	t.Helper()
	for step := 1; ; step++ {
		db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
		clock := newFakeClock(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
		service := func(db dal.DB) *facade4cockpit.Service {
			svc, _, _, _ := newTestService(t, append([]configOption{func(c *facade4cockpit.Config) { c.DB, c.Clock = db, clock }}, opts...)...)
			return svc
		}
		if seed != nil {
			if err := seed(service(db), clock); err != nil {
				t.Fatalf("seed: %v", err)
			}
		}
		faults := &faultDB{DB: db, failAt: step, err: errInjected}
		err := run(service(faults), clock)
		if faults.count < step {
			if err != nil {
				t.Fatalf("run without a fault: %v", err)
			}
			if step == 1 {
				t.Fatal("run performed no storage operation")
			}
			return
		}
		if !errors.Is(err, errInjected) {
			t.Fatalf("storage operation %d failed but the caller got %v", step, err)
		}
	}
}

// limitedReader returns predictable bytes until its budget is spent, then fails.
type limitedReader struct{ left, used int }

func (r *limitedReader) Read(p []byte) (int, error) {
	if len(p) > r.left {
		return 0, errInjected
	}
	r.left -= len(p)
	for i := range p {
		r.used++
		p[i] = byte(r.used)
	}
	return len(p), nil
}

// githubStub is an in-memory GitHub. Keys are "METHOD path"; a value is an int status,
// an error, a raw string body, or a value to encode as JSON.
type githubStub map[string]any

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errInjected }

func (g githubStub) RoundTrip(req *http.Request) (*http.Response, error) {
	reply, found := g[req.Method+" "+req.URL.Path]
	if !found {
		reply = http.StatusNotFound
	}
	if fn, ok := reply.(func(*http.Request) any); ok {
		reply = fn(req)
	}
	response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: req}
	var body io.Reader = strings.NewReader("{}")
	switch v := reply.(type) {
	case int:
		response.StatusCode = v
	case error:
		return nil, v
	case string:
		body = strings.NewReader(v)
	case io.Reader:
		body = v
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	response.Body = io.NopCloser(body)
	return response, nil
}

// withGitHub configures the GitHub App against stub.
func withGitHub(stub githubStub) configOption {
	return func(c *facade4cockpit.Config) {
		c.GitHubApp = facade4cockpit.GitHubAppConfig{
			PrivateKeyPEM:           testRSAKeys().pkcs1,
			WebhookSecret:           "whsec",
			APIBaseURL:              "https://github.test",
			EnableInstallationLinks: true,
			OAuthClientID:           "Iv1.test", OAuthClientSecret: "oauth-secret", OAuthBaseURL: "https://github.test",
			HTTPClient: &http.Client{Transport: stub},
		}
	}
}
