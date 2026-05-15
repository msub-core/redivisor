// Package setup drives redivisor's first-run experience.
//
// Before any administrator account exists, every /api/v1 endpoint
// except /api/v1/setup is locked down. The flow is:
//
//  1. On first boot, redivisor mints a one-shot setup token and writes
//     its hash to the settings table. The plaintext is logged so the
//     operator can copy it.
//  2. The dashboard's /setup page collects the admin account details
//     (locale, timezone, email, password) and POSTs them along with
//     the token to /api/v1/setup.
//  3. Complete() validates the token, creates the admin user, and
//     marks bootstrap.completed_at — at which point the rest of the
//     API becomes reachable.
package setup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/lee101570/redivisor/internal/users"
)

// Settings keys touched by the bootstrap flow.
const (
	keyCompletedAt = "bootstrap.completed_at"
	keyTokenHash   = "bootstrap.token_hash"
)

// Sentinel errors.
var (
	ErrAlreadyCompleted = errors.New("setup: bootstrap already completed")
	ErrInvalidToken     = errors.New("setup: invalid or expired setup token")
)

// Status is a snapshot of the bootstrap state.
type Status struct {
	Completed   bool
	CompletedAt time.Time
}

// Service owns the bootstrap lifecycle.
type Service struct {
	db    *sql.DB
	users *users.Repository

	now  func() time.Time
	rand io.Reader
}

// Option configures a Service.
type Option func(*Service)

// WithClock overrides time.Now.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithRand overrides the entropy source for setup tokens.
func WithRand(r io.Reader) Option { return func(s *Service) { s.rand = r } }

// NewService constructs a setup Service.
func NewService(db *sql.DB, users *users.Repository, opts ...Option) *Service {
	s := &Service{
		db:    db,
		users: users,
		now:   time.Now,
		rand:  rand.Reader,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Status reports whether bootstrap has been completed.
func (s *Service) Status(ctx context.Context) (Status, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT value_json FROM settings WHERE key = ?`, keyCompletedAt)
	var raw string
	switch err := row.Scan(&raw); {
	case errors.Is(err, sql.ErrNoRows):
		return Status{Completed: false}, nil
	case err != nil:
		return Status{}, fmt.Errorf("setup: read status: %w", err)
	}

	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return Status{}, fmt.Errorf("setup: parse completed_at: %w", err)
		}
	}
	return Status{Completed: true, CompletedAt: t}, nil
}

// EnsureToken arranges for a setup token to exist when bootstrap is not
// yet completed.
//
//   - preset != "": the caller (typically `redivisor serve` reading
//     REDIVISOR_SETUP_TOKEN) is supplying the plaintext. We hash it and
//     write it into settings, replacing whatever was there before so the
//     env var is always the source of truth. created=false and token=""
//     because the operator already knows the value.
//   - preset == "" and no token row exists: mint a fresh random token
//     and return it (created=true) so the caller can log it.
//   - preset == "" and a token row exists: leave it alone — the
//     operator may still be holding the original. created=false,
//     token="".
//   - bootstrap already completed: no-op.
func (s *Service) EnsureToken(ctx context.Context, preset string) (token string, created bool, err error) {
	status, err := s.Status(ctx)
	if err != nil {
		return "", false, err
	}
	if status.Completed {
		return "", false, nil
	}

	if preset != "" {
		if err := s.writeTokenHash(ctx, hashToken(preset)); err != nil {
			return "", false, err
		}
		return "", false, nil
	}

	if _, ok, err := s.readSetting(ctx, keyTokenHash); err != nil {
		return "", false, err
	} else if ok {
		return "", false, nil
	}

	tokenBytes := make([]byte, 24)
	if _, err := io.ReadFull(s.rand, tokenBytes); err != nil {
		return "", false, fmt.Errorf("setup: read token bytes: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(tokenBytes)

	if err := s.writeTokenHash(ctx, hashToken(token)); err != nil {
		return "", false, err
	}
	return token, true, nil
}

// writeTokenHash upserts the setup token hash setting.
func (s *Service) writeTokenHash(ctx context.Context, hash string) error {
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO settings(key, value_json, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json,
		                                updated_at = excluded.updated_at`,
		keyTokenHash, hash, now,
	); err != nil {
		return fmt.Errorf("setup: persist token hash: %w", err)
	}
	return nil
}

// Complete validates the supplied token, creates the first admin
// account, and marks bootstrap as completed in a single transaction.
// Returns the new admin's ID.
func (s *Service) Complete(ctx context.Context, token string, in users.NewUserInput) (string, error) {
	// Check status before the token: if bootstrap is already done the
	// token row has been deleted, and we want the caller to learn
	// that fact rather than a misleading "invalid token".
	status, err := s.Status(ctx)
	if err != nil {
		return "", err
	}
	if status.Completed {
		return "", ErrAlreadyCompleted
	}

	storedHash, ok, err := s.readSetting(ctx, keyTokenHash)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrInvalidToken
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(storedHash)) != 1 {
		return "", ErrInvalidToken
	}
	return s.finish(ctx, in)
}

// CompleteWithoutToken is the loopback / dev-convenience variant: it
// skips the setup-token check on the assumption the caller has already
// authorised the request out-of-band (e.g. the handler verified the
// peer is on a loopback address). It still enforces "bootstrap not yet
// completed" so a second call can't silently take over.
func (s *Service) CompleteWithoutToken(ctx context.Context, in users.NewUserInput) (string, error) {
	return s.finish(ctx, in)
}

// finish carries out the shared half of Complete / CompleteWithoutToken:
// validate input, create the admin user, mark bootstrap completed, and
// clear the setup-token row if one happens to be sitting around.
func (s *Service) finish(ctx context.Context, in users.NewUserInput) (string, error) {
	// Always enforce admin for the first account regardless of caller
	// input — there's nobody else to grant the role to. We override
	// before Validate so a caller that left Role blank doesn't trip
	// the "unknown role" check.
	in.Role = users.RoleAdmin
	if err := in.Validate(); err != nil {
		return "", err
	}

	status, err := s.Status(ctx)
	if err != nil {
		return "", err
	}
	if status.Completed {
		return "", ErrAlreadyCompleted
	}

	// users.Create has its own bcrypt + INSERT internals — we wrap by
	// running it first, then closing out the settings rows. If the user
	// insert fails we leave the token in place so the operator can
	// retry; if the settings update fails afterwards we roll back the
	// new user to avoid an orphaned admin without a recorded
	// completion timestamp.
	userID, err := s.users.Create(ctx, in)
	if err != nil {
		return "", err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		_ = s.rollbackUser(ctx, userID)
		return "", fmt.Errorf("setup: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO settings(key, value_json, updated_at) VALUES (?, ?, ?)`,
		keyCompletedAt, now, now,
	); err != nil {
		_ = s.rollbackUser(ctx, userID)
		return "", fmt.Errorf("setup: mark completed: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM settings WHERE key = ?`, keyTokenHash,
	); err != nil {
		_ = s.rollbackUser(ctx, userID)
		return "", fmt.Errorf("setup: clear token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		_ = s.rollbackUser(ctx, userID)
		return "", fmt.Errorf("setup: commit: %w", err)
	}
	return userID, nil
}

// rollbackUser removes a user that was inserted as part of an aborted
// setup. Best-effort — failures are swallowed so the caller still sees
// the original error.
func (s *Service) rollbackUser(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
	return err
}

// readSetting fetches a value_json by key. ok=false means the row is
// absent.
func (s *Service) readSetting(ctx context.Context, key string) (string, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT value_json FROM settings WHERE key = ?`, key)
	var v string
	switch err := row.Scan(&v); {
	case errors.Is(err, sql.ErrNoRows):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("setup: read setting %q: %w", key, err)
	}
	return v, true, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
