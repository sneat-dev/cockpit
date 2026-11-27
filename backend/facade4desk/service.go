package facade4desk

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-dev/wb/api/desk"
)

// Config configures a Desk Service.
type Config struct {
	DB               dal.DB
	Pepper           []byte
	Clock            Clock
	Rand             io.Reader
	Spaces           Spaces
	Accounts         AccountStatus
	Limiter          Limiter
	MinSchemaVersion int
}

// Service implements Desk enrollment, approval, credentials, snapshots, and heartbeats.
type Service struct {
	db               dal.DB
	pepper           []byte
	clock            Clock
	rand             io.Reader
	spaces           Spaces
	accounts         AccountStatus
	limiter          Limiter
	minSchemaVersion int
}

// NewService constructs a validated Service.
func NewService(cfg Config) (*Service, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("%w: db is required", ErrNotConfigured)
	}
	if len(cfg.Pepper) < sha256.Size {
		return nil, fmt.Errorf("%w: pepper must be at least %d bytes", ErrNotConfigured, sha256.Size)
	}
	clock := cfg.Clock
	if clock == nil {
		clock = RealClock{}
	}
	randReader := cfg.Rand
	if randReader == nil {
		randReader = rand.Reader
	}
	limiter := cfg.Limiter
	if limiter == nil {
		limiter = NewTokenBucketLimiter(clock)
	}
	minSchema := cfg.MinSchemaVersion
	if minSchema <= 0 {
		minSchema = desk.SchemaVersion
	}
	pepperCopy := append([]byte(nil), cfg.Pepper...)
	return &Service{
		db:               cfg.DB,
		pepper:           pepperCopy,
		clock:            clock,
		rand:             randReader,
		spaces:           cfg.Spaces,
		accounts:         cfg.Accounts,
		limiter:          limiter,
		minSchemaVersion: minSchema,
	}, nil
}

// MinSchemaVersion returns the configured minimum accepted schema_version.
func (s *Service) MinSchemaVersion() int { return s.minSchemaVersion }

// Limiter returns the configured rate limiter.
func (s *Service) Limiter() Limiter { return s.limiter }

// MachineLogDigest computes a safe log digest of machineID using the service pepper.
func (s *Service) MachineLogDigest(machineID string) string {
	return MachineDigest(s.pepper, machineID)
}
