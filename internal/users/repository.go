package users

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
)

// Sentinel errors. Callers should match with errors.Is.
var (
	ErrNotFound      = errors.New("users: user not found")
	ErrAlreadyExists = errors.New("users: user with that email already exists")
)

// Repository persists User records.
type Repository struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string
}

// Option configures a Repository.
type Option func(*Repository)

// WithClock overrides time.Now (for deterministic tests).
func WithClock(now func() time.Time) Option { return func(r *Repository) { r.now = now } }

// WithIDGenerator overrides the ID generator (for deterministic tests).
func WithIDGenerator(gen func() string) Option { return func(r *Repository) { r.newID = gen } }

// NewRepository constructs a Repository.
func NewRepository(db *sql.DB, opts ...Option) *Repository {
	r := &Repository{
		db:    db,
		now:   time.Now,
		newID: defaultIDGenerator(),
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func defaultIDGenerator() func() string {
	entropy := ulid.Monotonic(rand.Reader, 0)
	return func() string {
		return ulid.MustNew(ulid.Now(), entropy).String()
	}
}

// Create inserts a new user. Returns the assigned ID.
func (r *Repository) Create(ctx context.Context, in NewUserInput) (string, error) {
	if err := in.Validate(); err != nil {
		return "", err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return "", err
	}

	id := r.newID()
	now := r.now().UTC().Format(time.RFC3339Nano)

	_, err = r.db.ExecContext(ctx,
		`INSERT INTO users(
		     id, email, display_name, password_hash, role, is_active,
		     locale, timezone, created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id,
		normalizeEmail(in.Email),
		strings.TrimSpace(in.DisplayName),
		hash,
		string(in.Role),
		nullable(in.Locale),
		nullable(in.Timezone),
		now,
		now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, in.Email)
		}
		return "", fmt.Errorf("users: insert: %w", err)
	}
	return id, nil
}

// ByID returns the user with the given ID. Inactive users are
// returned too; callers decide whether to honor IsActive (login
// flows check it, other reads typically don't).
func (r *Repository) ByID(ctx context.Context, id string) (*User, error) {
	return r.lookup(ctx, "id = ?", id)
}

// ByEmail looks up a user by their email address (case-insensitive).
func (r *Repository) ByEmail(ctx context.Context, email string) (*User, error) {
	return r.lookup(ctx, "email = ?", normalizeEmail(email))
}

func (r *Repository) lookup(ctx context.Context, where string, arg any) (*User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, email, display_name, password_hash, role, is_active,
		        locale, timezone, created_at, updated_at, last_login_at
		   FROM users WHERE `+where,
		arg)

	var (
		u           User
		role        string
		isActive    int
		locale      sql.NullString
		timezone    sql.NullString
		createdAt   string
		updatedAt   string
		lastLoginAt sql.NullString
	)
	err := row.Scan(
		&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &role, &isActive,
		&locale, &timezone, &createdAt, &updatedAt, &lastLoginAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("users: scan: %w", err)
	}

	u.Role = Role(role)
	u.IsActive = isActive != 0
	u.Locale = locale.String
	u.Timezone = timezone.String

	if u.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, fmt.Errorf("users: parse created_at: %w", err)
	}
	if u.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return nil, fmt.Errorf("users: parse updated_at: %w", err)
	}
	if lastLoginAt.Valid {
		t, err := parseTime(lastLoginAt.String)
		if err != nil {
			return nil, fmt.Errorf("users: parse last_login_at: %w", err)
		}
		u.LastLoginAt = &t
	}
	return &u, nil
}

// Count returns the number of users in the directory. Used by the
// bootstrap check: "is this the first run?" reduces to Count == 0.
func (r *Repository) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("users: count: %w", err)
	}
	return n, nil
}

// TouchLastLogin records the time of a successful login.
func (r *Repository) TouchLastLogin(ctx context.Context, id string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET last_login_at = ?, updated_at = ?
		  WHERE id = ?`,
		now, now, id,
	)
	if err != nil {
		return fmt.Errorf("users: touch last_login_at: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- helpers ----------------------------------------------------------

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func parseTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "constraint failed: UNIQUE")
}
