package retention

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
	ErrNotFound = errors.New("retention: policy not found")
)

// StoredPolicy is the persisted form of Policy plus bookkeeping.
type StoredPolicy struct {
	ID         string
	InstanceID string
	Policy     Policy
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Repository persists per-instance retention policies.
type Repository struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string
}

// Option tunes the Repository for tests.
type Option func(*Repository)

// WithClock overrides the clock.
func WithClock(now func() time.Time) Option {
	return func(r *Repository) { r.now = now }
}

// WithIDGenerator overrides the ID generator.
func WithIDGenerator(gen func() string) Option {
	return func(r *Repository) { r.newID = gen }
}

// NewRepository constructs a Repository against the supplied DB.
func NewRepository(db *sql.DB, opts ...Option) *Repository {
	entropy := ulid.Monotonic(rand.Reader, 0)
	r := &Repository{
		db:  db,
		now: time.Now,
		newID: func() string {
			return ulid.MustNew(ulid.Now(), entropy).String()
		},
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// UpsertInput carries the writable fields. ID/timestamps are managed
// by the repository.
type UpsertInput struct {
	InstanceID string
	Policy     Policy
}

// Upsert creates or updates the policy for the input's instance.
// Validates non-negative counts and that at least one tier is > 0
// when a row is being persisted (a zero policy is rejected because
// "delete everything older than the newest" is so destructive that
// the absence of a row is the safer way to opt out — the engine
// treats no-row as "keep everything").
func (r *Repository) Upsert(ctx context.Context, in UpsertInput) (*StoredPolicy, error) {
	if in.InstanceID == "" {
		return nil, errors.New("retention: instance_id is required")
	}
	if in.Policy.KeepDaily < 0 || in.Policy.KeepWeekly < 0 || in.Policy.KeepMonthly < 0 {
		return nil, errors.New("retention: keep counts must be non-negative")
	}
	if in.Policy.IsZero() {
		return nil, errors.New(
			"retention: at least one of keep_daily / keep_weekly / keep_monthly must be > 0. " +
				"To opt out of rotation entirely, delete the policy row instead.")
	}

	now := r.now().UTC().Format(time.RFC3339Nano)
	id := r.newID()

	// INSERT-first / UPDATE-fallback so the id stays stable across
	// edits — matches the pattern in scheduler.Repository.
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO backup_retention_policies(
		     id, instance_id, keep_daily, keep_weekly, keep_monthly,
		     created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, in.InstanceID,
		in.Policy.KeepDaily, in.Policy.KeepWeekly, in.Policy.KeepMonthly,
		now, now,
	)
	if err == nil {
		return r.GetByInstance(ctx, in.InstanceID)
	}
	if !isUniqueViolation(err) {
		return nil, fmt.Errorf("retention: insert: %w", err)
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE backup_retention_policies
		   SET keep_daily = ?, keep_weekly = ?, keep_monthly = ?, updated_at = ?
		 WHERE instance_id = ?`,
		in.Policy.KeepDaily, in.Policy.KeepWeekly, in.Policy.KeepMonthly, now,
		in.InstanceID,
	); err != nil {
		return nil, fmt.Errorf("retention: update: %w", err)
	}
	return r.GetByInstance(ctx, in.InstanceID)
}

// GetByInstance returns the policy for instanceID, or ErrNotFound.
func (r *Repository) GetByInstance(ctx context.Context, instanceID string) (*StoredPolicy, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, instance_id, keep_daily, keep_weekly, keep_monthly,
		        created_at, updated_at
		   FROM backup_retention_policies
		  WHERE instance_id = ?`,
		instanceID)
	var (
		p         StoredPolicy
		createdAt string
		updatedAt string
	)
	err := row.Scan(
		&p.ID, &p.InstanceID,
		&p.Policy.KeepDaily, &p.Policy.KeepWeekly, &p.Policy.KeepMonthly,
		&createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("retention: scan: %w", err)
	}
	if p.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return nil, fmt.Errorf("retention: parse created_at: %w", err)
	}
	if p.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return nil, fmt.Errorf("retention: parse updated_at: %w", err)
	}
	return &p, nil
}

// DeleteByInstance removes the policy for instanceID. Returns
// ErrNotFound when no row matches.
func (r *Repository) DeleteByInstance(ctx context.Context, instanceID string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM backup_retention_policies WHERE instance_id = ?`, instanceID)
	if err != nil {
		return fmt.Errorf("retention: delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "constraint failed: UNIQUE")
}
