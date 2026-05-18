package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"
)

// RunLister is the minimum slice of backup.Repository.ListRecent
// Apply needs. Keeping the interface here keeps retention import-
// cycle-free vs backup; the engine wires the real method in.
type RunLister interface {
	ListRecent(ctx context.Context, instanceID string, limit int) ([]RunRow, error)
}

// RunDeleter is the minimum slice of backup.Repository.DeleteRun and
// Storage.Delete that Apply calls per dropped backup.
type RunDeleter interface {
	DeleteRun(ctx context.Context, runID string) error
	DeleteObject(ctx context.Context, objectKey string) error
}

// RunRow is the snapshot of a backup row Apply needs. The engine
// flattens its richer backup.Run + first-artifact pair into this
// shape so retention doesn't have to know about either struct.
type RunRow struct {
	ID        string
	CreatedAt time.Time
	Status    string
	ObjectKey string // empty when the run is not "succeeded"
}

// ApplyReport summarises what Apply did. Useful for the audit log,
// the dashboard's dry-run preview, and tests.
type ApplyReport struct {
	Considered int
	Kept       int
	Deleted    int
	Errors     []error // per-deletion failures; presence does NOT abort Apply
	Decisions  []Decision
}

// applyOptions tweaks Apply's behaviour. DryRun lets the API
// preview-endpoint reuse Plan + the engine's row materialisation
// without touching storage.
type applyOptions struct {
	dryRun bool
	limit  int
}

// ApplyOption tunes Apply.
type ApplyOption func(*applyOptions)

// DryRun makes Apply return the report without performing any
// deletions. Used by the UI to preview rotations before the operator
// commits to a policy.
func DryRun() ApplyOption {
	return func(o *applyOptions) { o.dryRun = true }
}

// WithListLimit caps how many backup runs Apply considers. The
// default (0) means "ListRecent's own default", which today is 50 —
// fine for the small per-instance histories M1/M2 see, but lets
// callers crank it up for backfill scenarios.
func WithListLimit(n int) ApplyOption {
	return func(o *applyOptions) { o.limit = n }
}

// Apply rotates the backups for instanceID against policy. It is safe
// to call repeatedly; idempotent given the same backup history.
//
// On any per-deletion error Apply continues with the next candidate
// rather than aborting — a transient storage failure on one stale
// object shouldn't trap the rest of the rotation. Failures are
// collected in the returned ApplyReport.Errors slice so the caller
// can log/audit them.
func Apply(
	ctx context.Context,
	logger zerolog.Logger,
	lister RunLister,
	deleter RunDeleter,
	loc *time.Location,
	instanceID string,
	policy Policy,
	opts ...ApplyOption,
) (ApplyReport, error) {
	if instanceID == "" {
		return ApplyReport{}, errors.New("retention: instance_id is required")
	}
	if policy.IsZero() {
		return ApplyReport{}, nil
	}

	options := applyOptions{}
	for _, o := range opts {
		o(&options)
	}
	limit := options.limit
	if limit <= 0 {
		// Reasonable default: 5 years of daily backups fits easily.
		limit = 2000
	}

	rows, err := lister.ListRecent(ctx, instanceID, limit)
	if err != nil {
		return ApplyReport{}, fmt.Errorf("retention: list runs: %w", err)
	}
	candidates := make([]Snapshot, 0, len(rows))
	rowByID := make(map[string]RunRow, len(rows))
	for _, row := range rows {
		// Only successful, object-backed runs participate in rotation.
		// A failed run row is metadata-only; deleting it would lose
		// audit history without freeing storage.
		if row.Status != "succeeded" || row.ObjectKey == "" {
			continue
		}
		candidates = append(candidates, Snapshot{ID: row.ID, CreatedAt: row.CreatedAt})
		rowByID[row.ID] = row
	}

	decisions := Plan(candidates, policy, loc)
	report := ApplyReport{
		Considered: len(candidates),
		Decisions:  decisions,
	}
	for _, d := range decisions {
		if d.Keep {
			report.Kept++
		}
	}
	if options.dryRun {
		report.Deleted = 0
		return report, nil
	}

	for _, d := range decisions {
		if d.Keep {
			continue
		}
		row := rowByID[d.Snapshot.ID]
		// Storage delete first, then DB. The reverse order would
		// leave an orphan blob on a crash between the two halves;
		// this order leaves an unreachable blob the next rotation
		// will catch (because the run row already lists it).
		if err := deleter.DeleteObject(ctx, row.ObjectKey); err != nil {
			logger.Warn().Err(err).
				Str("instance_id", instanceID).Str("run_id", row.ID).
				Str("object_key", row.ObjectKey).
				Msg("retention: storage delete failed; skipping DB row")
			report.Errors = append(report.Errors, fmt.Errorf("storage delete %s: %w", row.ID, err))
			continue
		}
		if err := deleter.DeleteRun(ctx, row.ID); err != nil {
			logger.Warn().Err(err).
				Str("instance_id", instanceID).Str("run_id", row.ID).
				Msg("retention: db delete failed (storage object already gone)")
			report.Errors = append(report.Errors, fmt.Errorf("db delete %s: %w", row.ID, err))
			continue
		}
		report.Deleted++
	}
	if report.Deleted > 0 {
		logger.Info().
			Str("instance_id", instanceID).
			Int("kept", report.Kept).
			Int("deleted", report.Deleted).
			Int("errors", len(report.Errors)).
			Msg("retention applied")
	}
	return report, nil
}
