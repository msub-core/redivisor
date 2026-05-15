package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/oklog/ulid/v2"
)

// Session is the persistent record of a logged-in dashboard user.
type Session struct {
	ID         string
	UserID     string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	IPAddress  string
	UserAgent  string
}

// IsExpired reports whether the session has expired, is revoked, or
// otherwise should not be honored.
func (s *Session) IsExpired(now time.Time) bool {
	if s == nil {
		return true
	}
	if s.RevokedAt != nil {
		return true
	}
	return !s.ExpiresAt.After(now)
}

// IssuedSession bundles a freshly created session with the plaintext
// token the client must store. The plaintext is only available on
// creation — the database keeps just its sha256 hash.
type IssuedSession struct {
	Session
	Token string
}

// SessionRepository handles session lifecycle.
type SessionRepository struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string

	// rand is the source for token bytes; tests swap in a deterministic
	// reader so token values are predictable.
	rand io.Reader
}

// SessionOption configures a SessionRepository.
type SessionOption func(*SessionRepository)

// WithSessionClock overrides the clock.
func WithSessionClock(now func() time.Time) SessionOption {
	return func(r *SessionRepository) { r.now = now }
}

// WithSessionIDGenerator overrides the ID generator.
func WithSessionIDGenerator(gen func() string) SessionOption {
	return func(r *SessionRepository) { r.newID = gen }
}

// WithSessionRand overrides the token entropy source.
func WithSessionRand(rng io.Reader) SessionOption {
	return func(r *SessionRepository) { r.rand = rng }
}

// NewSessionRepository constructs a SessionRepository.
func NewSessionRepository(db *sql.DB, opts ...SessionOption) *SessionRepository {
	entropy := ulid.Monotonic(rand.Reader, 0)
	r := &SessionRepository{
		db:  db,
		now: time.Now,
		newID: func() string {
			return ulid.MustNew(ulid.Now(), entropy).String()
		},
		rand: rand.Reader,
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Issue creates a new session for userID with the given lifetime and
// returns it together with the plaintext token. The caller is
// responsible for delivering the token to the client over an
// authenticated channel (typically a Set-Cookie header).
func (r *SessionRepository) Issue(
	ctx context.Context,
	userID string,
	lifetime time.Duration,
	ipAddress, userAgent string,
) (*IssuedSession, error) {
	if userID == "" {
		return nil, errors.New("users: userID is required")
	}
	if lifetime <= 0 {
		return nil, errors.New("users: lifetime must be positive")
	}

	tokenBytes := make([]byte, 32)
	if _, err := io.ReadFull(r.rand, tokenBytes); err != nil {
		return nil, fmt.Errorf("users: read token bytes: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)

	now := r.now().UTC()
	id := r.newID()
	sess := Session{
		ID:        id,
		UserID:    userID,
		ExpiresAt: now.Add(lifetime),
		CreatedAt: now,
		IPAddress: ipAddress,
		UserAgent: userAgent,
	}

	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions(
		     id, user_id, token_hash, expires_at, created_at,
		     ip_address, user_agent
		 ) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, hashToken(token),
		sess.ExpiresAt.Format(time.RFC3339Nano),
		sess.CreatedAt.Format(time.RFC3339Nano),
		nullable(ipAddress), nullable(userAgent),
	)
	if err != nil {
		return nil, fmt.Errorf("users: insert session: %w", err)
	}
	return &IssuedSession{Session: sess, Token: token}, nil
}

// Lookup resolves a plaintext token to its session record. It updates
// last_used_at as a side effect. Expired or revoked sessions return
// ErrNotFound — callers should not distinguish them from "this token
// is wrong" so attackers learn as little as possible.
func (r *SessionRepository) Lookup(ctx context.Context, token string) (*Session, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	row := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, expires_at, created_at, last_used_at,
		        revoked_at, ip_address, user_agent
		   FROM sessions WHERE token_hash = ?`,
		hashToken(token),
	)
	sess, err := scanSession(row)
	if err != nil {
		return nil, err
	}
	if sess.IsExpired(r.now().UTC()) {
		return nil, ErrNotFound
	}

	// Best-effort last_used_at refresh.
	now := r.now().UTC().Format(time.RFC3339Nano)
	_, _ = r.db.ExecContext(ctx,
		`UPDATE sessions SET last_used_at = ? WHERE id = ?`,
		now, sess.ID,
	)
	return sess, nil
}

// Revoke marks the session matching the token as revoked. Idempotent.
func (r *SessionRepository) Revoke(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	now := r.now().UTC().Format(time.RFC3339Nano)
	_, err := r.db.ExecContext(ctx,
		`UPDATE sessions SET revoked_at = ?
		  WHERE token_hash = ? AND revoked_at IS NULL`,
		now, hashToken(token),
	)
	if err != nil {
		return fmt.Errorf("users: revoke session: %w", err)
	}
	return nil
}

// RevokeAllForUser revokes every active session belonging to userID.
// Useful after a password change.
func (r *SessionRepository) RevokeAllForUser(ctx context.Context, userID string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	_, err := r.db.ExecContext(ctx,
		`UPDATE sessions SET revoked_at = ?
		  WHERE user_id = ? AND revoked_at IS NULL`,
		now, userID,
	)
	if err != nil {
		return fmt.Errorf("users: revoke all sessions: %w", err)
	}
	return nil
}

// DeleteExpired removes sessions whose expires_at is in the past. A
// future scheduler will run this periodically; for now any caller can
// invoke it during quiet maintenance windows.
func (r *SessionRepository) DeleteExpired(ctx context.Context) (int64, error) {
	now := r.now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at <= ?`,
		now,
	)
	if err != nil {
		return 0, fmt.Errorf("users: delete expired sessions: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// --- scanning helpers -------------------------------------------------

type rowScanner interface{ Scan(dest ...any) error }

func scanSession(row rowScanner) (*Session, error) {
	var (
		sess       Session
		expiresAt  string
		createdAt  string
		lastUsedAt sql.NullString
		revokedAt  sql.NullString
		ipAddress  sql.NullString
		userAgent  sql.NullString
	)
	err := row.Scan(
		&sess.ID, &sess.UserID, &expiresAt, &createdAt, &lastUsedAt,
		&revokedAt, &ipAddress, &userAgent,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("users: scan session: %w", err)
	}
	if sess.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return nil, fmt.Errorf("users: parse expires_at: %w", err)
	}
	if sess.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, fmt.Errorf("users: parse created_at: %w", err)
	}
	if lastUsedAt.Valid {
		t, err := parseTime(lastUsedAt.String)
		if err != nil {
			return nil, fmt.Errorf("users: parse last_used_at: %w", err)
		}
		sess.LastUsedAt = &t
	}
	if revokedAt.Valid {
		t, err := parseTime(revokedAt.String)
		if err != nil {
			return nil, fmt.Errorf("users: parse revoked_at: %w", err)
		}
		sess.RevokedAt = &t
	}
	sess.IPAddress = ipAddress.String
	sess.UserAgent = userAgent.String
	return &sess, nil
}

// hashToken returns the hex-encoded sha256 of a session token. Stored
// alongside the session so the plaintext never has to be persisted.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
