// Package scheduler runs periodic backups. The Repository persists
// per-instance cron schedules; the Scheduler (in scheduler.go) reads
// from the Repository and drives backup.Engine on each tick.
package scheduler

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	cron "github.com/robfig/cron/v3"
)

// Sentinel errors. Callers should match with errors.Is.
var (
	ErrNotFound    = errors.New("scheduler: schedule not found")
	ErrInvalidCron = errors.New("scheduler: cron expression is invalid")
)

// Schedule is one persisted cron entry. Cron expressions use the
// standard 5-field syntax (minute, hour, day-of-month, month,
// day-of-week); robfig/cron's "Standard" parser is the authority.
type Schedule struct {
	ID            string
	InstanceID    string
	CronExpr      string
	Enabled       bool
	TriggeredBy   string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	LastRunAt     *time.Time
	LastRunStatus string
	LastRunError  string
}

// Repository persists Schedule rows.
type Repository struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string
}

// Option tweaks the Repository for tests.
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

// ValidateCron checks that expr parses as a standard 5-field cron
// expression. It does not commit anything; useful for the API layer
// to reject bad input before hitting the database.
func ValidateCron(expr string) error {
	if _, err := cron.ParseStandard(expr); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCron, err)
	}
	return nil
}

// UpsertInput carries the writable fields. ID/timestamps/last_run_*
// are managed by the repository.
type UpsertInput struct {
	InstanceID  string
	CronExpr    string
	Enabled     bool
	TriggeredBy string
}

// Upsert creates or replaces the schedule for the input's instance.
// Returns the resulting Schedule.
func (r *Repository) Upsert(ctx context.Context, in UpsertInput) (*Schedule, error) {
	if in.InstanceID == "" {
		return nil, errors.New("scheduler: instance_id is required")
	}
	if err := ValidateCron(in.CronExpr); err != nil {
		return nil, err
	}
	trig := in.TriggeredBy
	if trig == "" {
		trig = "scheduler"
	}

	now := r.now().UTC().Format(time.RFC3339Nano)
	id := r.newID()

	// One row per instance — UNIQUE(instance_id). Try INSERT first;
	// fall through to UPDATE when the row already exists. Doing the
	// two statements explicitly (rather than ON CONFLICT) keeps the
	// row's id stable across updates, which matters because the
	// scheduler keys its cron.EntryID map by schedule id.
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO backup_schedules(
		     id, instance_id, cron_expr, enabled, triggered_by,
		     created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, in.InstanceID, in.CronExpr, boolToInt(in.Enabled), trig, now, now,
	)
	if err == nil {
		return r.GetByInstance(ctx, in.InstanceID)
	}
	if !isUniqueViolation(err) {
		return nil, fmt.Errorf("scheduler: insert: %w", err)
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE backup_schedules
		   SET cron_expr = ?, enabled = ?, triggered_by = ?, updated_at = ?
		 WHERE instance_id = ?`,
		in.CronExpr, boolToInt(in.Enabled), trig, now, in.InstanceID,
	); err != nil {
		return nil, fmt.Errorf("scheduler: update: %w", err)
	}
	return r.GetByInstance(ctx, in.InstanceID)
}

// GetByInstance returns the schedule for instanceID, or ErrNotFound.
func (r *Repository) GetByInstance(ctx context.Context, instanceID string) (*Schedule, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, instance_id, cron_expr, enabled, triggered_by,
		        created_at, updated_at,
		        last_run_at, last_run_status, last_run_error
		   FROM backup_schedules
		  WHERE instance_id = ?`,
		instanceID)
	return scanSchedule(row)
}

// DeleteByInstance removes the schedule for instanceID. Returns
// ErrNotFound when no row matches.
func (r *Repository) DeleteByInstance(ctx context.Context, instanceID string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM backup_schedules WHERE instance_id = ?`, instanceID)
	if err != nil {
		return fmt.Errorf("scheduler: delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// List returns every schedule, enabled or not, ordered by instance_id
// for deterministic test output and stable log lines.
func (r *Repository) List(ctx context.Context) ([]Schedule, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, instance_id, cron_expr, enabled, triggered_by,
		        created_at, updated_at,
		        last_run_at, last_run_status, last_run_error
		   FROM backup_schedules
		  ORDER BY instance_id`)
	if err != nil {
		return nil, fmt.Errorf("scheduler: list: %w", err)
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

// RecordRun stamps the most-recent-attempt mirror columns. runErr==nil
// means success; a non-nil err lands its message in last_run_error.
func (r *Repository) RecordRun(ctx context.Context, scheduleID string, runErr error) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	status := "succeeded"
	errMsg := ""
	if runErr != nil {
		status = "failed"
		errMsg = runErr.Error()
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE backup_schedules
		   SET last_run_at = ?, last_run_status = ?, last_run_error = ?
		 WHERE id = ?`,
		now, status, nullable(errMsg), scheduleID)
	if err != nil {
		return fmt.Errorf("scheduler: record run: %w", err)
	}
	return nil
}

// --- scanning helpers -------------------------------------------------

type rowScanner interface{ Scan(dest ...any) error }

func scanSchedule(row rowScanner) (*Schedule, error) {
	var (
		s             Schedule
		enabled       int
		lastRunAt     sql.NullString
		lastRunStatus sql.NullString
		lastRunError  sql.NullString
		createdAt     string
		updatedAt     string
	)
	err := row.Scan(
		&s.ID, &s.InstanceID, &s.CronExpr, &enabled, &s.TriggeredBy,
		&createdAt, &updatedAt,
		&lastRunAt, &lastRunStatus, &lastRunError,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scheduler: scan: %w", err)
	}
	s.Enabled = enabled != 0
	if lastRunAt.Valid {
		t, err := time.Parse(time.RFC3339Nano, lastRunAt.String)
		if err != nil {
			return nil, fmt.Errorf("scheduler: parse last_run_at: %w", err)
		}
		s.LastRunAt = &t
	}
	s.LastRunStatus = lastRunStatus.String
	s.LastRunError = lastRunError.String
	s.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("scheduler: parse created_at: %w", err)
	}
	s.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("scheduler: parse updated_at: %w", err)
	}
	return &s, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// isUniqueViolation pattern-matches SQLite's "UNIQUE constraint failed"
// without importing the driver — keeps the repository driver-agnostic
// for the future Postgres switch.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "constraint failed: UNIQUE")
}
