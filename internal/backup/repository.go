package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/oklog/ulid/v2"
)

// Repository persists backup Runs and their Artifacts. The state machine
// is enforced here so the execution engine can stay focused on Redis-
// side concerns.
type Repository struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string
}

// Option configures a Repository.
type Option func(*Repository)

// WithClock overrides the clock used for timestamps.
func WithClock(now func() time.Time) Option { return func(r *Repository) { r.now = now } }

// WithIDGenerator overrides the ID generator.
func WithIDGenerator(gen func() string) Option { return func(r *Repository) { r.newID = gen } }

// NewRepository builds a Repository.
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

// Enqueue creates a new Run in StatusQueued. ID, Status, and CreatedAt
// are assigned by the repository — caller-provided values for those
// fields are ignored.
func (r *Repository) Enqueue(ctx context.Context, run Run) (string, error) {
	if run.InstanceID == "" {
		return "", errors.New("backup: InstanceID is required")
	}
	if err := run.Mode.Validate(); err != nil {
		return "", err
	}
	if run.TriggeredBy == "" {
		return "", errors.New("backup: TriggeredBy is required")
	}

	id := r.newID()
	now := r.now().UTC().Format(time.RFC3339Nano)

	_, err := r.db.ExecContext(ctx,
		`INSERT INTO backup_runs(
		     id, instance_id, schedule_id, storage_target_id,
		     mode, status, triggered_by, metadata_json,
		     artifacts_count, created_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		id, run.InstanceID, nullable(run.ScheduleID), nullable(run.StorageTargetID),
		string(run.Mode), string(StatusQueued), run.TriggeredBy, nullable(run.MetadataJSON),
		now,
	)
	if err != nil {
		return "", fmt.Errorf("backup: insert run: %w", err)
	}
	return id, nil
}

// MarkRunning transitions a queued run into StatusRunning and records
// started_at.
func (r *Repository) MarkRunning(ctx context.Context, runID string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx,
		`UPDATE backup_runs
		    SET status = ?, started_at = ?
		  WHERE id = ? AND status = ?`,
		string(StatusRunning), now, runID, string(StatusQueued),
	)
	if err != nil {
		return fmt.Errorf("backup: mark running: %w", err)
	}
	return ensureRowAffected(res, "backup: run not queued or missing")
}

// Complete finalises a successful run. The supplied Artifact is
// persisted in the same transaction.
func (r *Repository) Complete(ctx context.Context, runID string, art Artifact) (string, error) {
	if art.ObjectKey == "" || art.StorageKind == "" || art.ChecksumAlgo == "" || art.ChecksumHex == "" {
		return "", errors.New("backup: artifact is missing required fields")
	}
	if art.Compression == "" {
		art.Compression = CompressionNone
	}

	now := r.now().UTC().Format(time.RFC3339Nano)
	artID := r.newID()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("backup: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO backup_artifacts(
		     id, run_id, node_label, storage_kind, storage_target_id,
		     object_key, size_bytes, checksum_algo, checksum_hex,
		     compression, created_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		artID, runID, nullable(art.NodeLabel), art.StorageKind, nullable(art.StorageTargetID),
		art.ObjectKey, art.SizeBytes, art.ChecksumAlgo, art.ChecksumHex,
		string(art.Compression), now,
	)
	if err != nil {
		return "", fmt.Errorf("backup: insert artifact: %w", err)
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE backup_runs
		    SET status = ?, finished_at = ?, bytes_total = ?,
		        artifacts_count = artifacts_count + 1
		  WHERE id = ? AND status IN (?, ?)`,
		string(StatusSucceeded), now, art.SizeBytes,
		runID, string(StatusRunning), string(StatusQueued),
	)
	if err != nil {
		return "", fmt.Errorf("backup: update run: %w", err)
	}
	if err := ensureRowAffected(res, "backup: run not in a finalisable state"); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("backup: commit: %w", err)
	}
	return artID, nil
}

// Fail finalises a run as StatusFailed with the supplied message.
func (r *Repository) Fail(ctx context.Context, runID, message string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx,
		`UPDATE backup_runs
		    SET status = ?, finished_at = ?, error_message = ?
		  WHERE id = ? AND status NOT IN (?, ?, ?)`,
		string(StatusFailed), now, message,
		runID, string(StatusSucceeded), string(StatusFailed), string(StatusCanceled),
	)
	if err != nil {
		return fmt.Errorf("backup: mark failed: %w", err)
	}
	return ensureRowAffected(res, "backup: run already terminal or missing")
}

// Get returns a single run plus all its artifacts.
func (r *Repository) Get(ctx context.Context, runID string) (*Run, []Artifact, error) {
	run, err := r.queryRun(ctx, "id = ?", runID)
	if err != nil {
		return nil, nil, err
	}
	arts, err := r.queryArtifacts(ctx, runID)
	if err != nil {
		return nil, nil, err
	}
	return run, arts, nil
}

// ListRecent returns the most recent runs, newest first, optionally
// filtered by instance ID. limit must be > 0.
func (r *Repository) ListRecent(ctx context.Context, instanceID string, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = 50
	}

	var (
		rows *sql.Rows
		err  error
	)
	if instanceID == "" {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, instance_id, schedule_id, storage_target_id,
			        mode, status, started_at, finished_at, bytes_total,
			        artifacts_count, error_message, triggered_by,
			        metadata_json, created_at
			   FROM backup_runs
			  ORDER BY created_at DESC
			  LIMIT ?`, limit)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, instance_id, schedule_id, storage_target_id,
			        mode, status, started_at, finished_at, bytes_total,
			        artifacts_count, error_message, triggered_by,
			        metadata_json, created_at
			   FROM backup_runs
			  WHERE instance_id = ?
			  ORDER BY created_at DESC
			  LIMIT ?`, instanceID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("backup: list: %w", err)
	}
	defer rows.Close()

	out := make([]Run, 0, limit)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *run)
	}
	return out, rows.Err()
}

// SucceededWithKey is the small shape retention.Apply needs from the
// backups package. We expose it here (rather than letting retention
// import backup.Run / backup.Artifact directly) so the cross-package
// surface stays narrow.
type SucceededWithKey struct {
	RunID     string
	CreatedAt time.Time
	ObjectKey string
}

// ListSucceededWithKey returns succeeded runs for an instance joined
// with their first artifact's object_key. Newest first, capped by
// limit (0 → 2000, enough for ~5 years of daily backups).
//
// Runs without an artifact are skipped — they'd be either failed
// (filtered out by status='succeeded') or a partial-write that the
// dashboard already surfaces as failed; either way, retention has no
// blob to rotate.
func (r *Repository) ListSucceededWithKey(
	ctx context.Context, instanceID string, limit int,
) ([]SucceededWithKey, error) {
	if limit <= 0 {
		limit = 2000
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT br.id, br.created_at, ba.object_key
		   FROM backup_runs br
		   JOIN backup_artifacts ba ON ba.run_id = br.id
		  WHERE br.instance_id = ? AND br.status = 'succeeded'
		  ORDER BY br.created_at DESC
		  LIMIT ?`, instanceID, limit)
	if err != nil {
		return nil, fmt.Errorf("backup: list succeeded: %w", err)
	}
	defer rows.Close()
	out := make([]SucceededWithKey, 0, limit)
	for rows.Next() {
		var (
			row       SucceededWithKey
			createdAt string
		)
		if err := rows.Scan(&row.RunID, &createdAt, &row.ObjectKey); err != nil {
			return nil, fmt.Errorf("backup: scan succeeded: %w", err)
		}
		t, err := time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			// Fall back to RFC3339 (no nanos) for rows seeded by an
			// older code path.
			t, err = time.Parse(time.RFC3339, createdAt)
			if err != nil {
				return nil, fmt.Errorf("backup: parse created_at: %w", err)
			}
		}
		row.CreatedAt = t
		out = append(out, row)
	}
	return out, rows.Err()
}

// DeleteRun removes a run row. Cascading FKs drop its artifacts in
// the same transaction; callers are responsible for removing the
// underlying storage object first (so a crash between the two halves
// leaves an orphan blob rather than an unreachable DB row pointing
// at a missing blob).
func (r *Repository) DeleteRun(ctx context.Context, runID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM backup_runs WHERE id = ?`, runID)
	if err != nil {
		return fmt.Errorf("backup: delete run: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- internals ---

func (r *Repository) queryRun(ctx context.Context, where string, args ...any) (*Run, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, instance_id, schedule_id, storage_target_id,
		        mode, status, started_at, finished_at, bytes_total,
		        artifacts_count, error_message, triggered_by,
		        metadata_json, created_at
		   FROM backup_runs WHERE `+where, args...)
	return scanRun(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRun(s rowScanner) (*Run, error) {
	var (
		run             Run
		scheduleID      sql.NullString
		storageTargetID sql.NullString
		mode            string
		status          string
		startedAt       sql.NullString
		finishedAt      sql.NullString
		bytesTotal      sql.NullInt64
		errorMessage    sql.NullString
		metadataJSON    sql.NullString
		createdAt       string
	)
	if err := s.Scan(
		&run.ID, &run.InstanceID, &scheduleID, &storageTargetID,
		&mode, &status, &startedAt, &finishedAt, &bytesTotal,
		&run.ArtifactsCount, &errorMessage, &run.TriggeredBy,
		&metadataJSON, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("backup: scan run: %w", err)
	}
	run.ScheduleID = scheduleID.String
	run.StorageTargetID = storageTargetID.String
	run.Mode = Mode(mode)
	run.Status = Status(status)
	run.BytesTotal = bytesTotal.Int64
	run.ErrorMessage = errorMessage.String
	run.MetadataJSON = metadataJSON.String

	t, err := parseTime(createdAt)
	if err != nil {
		return nil, fmt.Errorf("backup: parse created_at: %w", err)
	}
	run.CreatedAt = t

	if startedAt.Valid {
		t, err := parseTime(startedAt.String)
		if err != nil {
			return nil, fmt.Errorf("backup: parse started_at: %w", err)
		}
		run.StartedAt = &t
	}
	if finishedAt.Valid {
		t, err := parseTime(finishedAt.String)
		if err != nil {
			return nil, fmt.Errorf("backup: parse finished_at: %w", err)
		}
		run.FinishedAt = &t
	}
	return &run, nil
}

func (r *Repository) queryArtifacts(ctx context.Context, runID string) ([]Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, run_id, node_label, storage_kind, storage_target_id,
		        object_key, size_bytes, checksum_algo, checksum_hex,
		        compression, created_at
		   FROM backup_artifacts
		  WHERE run_id = ?
		  ORDER BY created_at ASC`, runID)
	if err != nil {
		return nil, fmt.Errorf("backup: list artifacts: %w", err)
	}
	defer rows.Close()

	out := make([]Artifact, 0, 1)
	for rows.Next() {
		var (
			art             Artifact
			nodeLabel       sql.NullString
			storageTargetID sql.NullString
			compression     string
			createdAt       string
		)
		if err := rows.Scan(
			&art.ID, &art.RunID, &nodeLabel, &art.StorageKind, &storageTargetID,
			&art.ObjectKey, &art.SizeBytes, &art.ChecksumAlgo, &art.ChecksumHex,
			&compression, &createdAt,
		); err != nil {
			return nil, fmt.Errorf("backup: scan artifact: %w", err)
		}
		art.NodeLabel = nodeLabel.String
		art.StorageTargetID = storageTargetID.String
		art.Compression = Compression(compression)
		t, err := parseTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("backup: parse artifact created_at: %w", err)
		}
		art.CreatedAt = t
		out = append(out, art)
	}
	return out, rows.Err()
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func ensureRowAffected(res sql.Result, msg string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("backup: rows affected: %w", err)
	}
	if n == 0 {
		return errors.New(msg)
	}
	return nil
}

func parseTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}
