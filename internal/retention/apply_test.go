package retention

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// fakeLister returns canned rows; fakeDeleter records what got
// deleted so tests can assert without touching real storage.
type fakeLister struct{ rows []RunRow }

func (f *fakeLister) ListRecent(_ context.Context, _ string, _ int) ([]RunRow, error) {
	return f.rows, nil
}

type fakeDeleter struct {
	deletedRows    []string
	deletedObjects []string
	objErrFor      string // delete fails for this objectKey
	rowErrFor      string // delete fails for this runID
}

func (d *fakeDeleter) DeleteRun(_ context.Context, runID string) error {
	if runID == d.rowErrFor {
		return errors.New("simulated db error")
	}
	d.deletedRows = append(d.deletedRows, runID)
	return nil
}

func (d *fakeDeleter) DeleteObject(_ context.Context, key string) error {
	if key == d.objErrFor {
		return errors.New("simulated storage error")
	}
	d.deletedObjects = append(d.deletedObjects, key)
	return nil
}

func TestApplyKeepsRecentAndDropsTheRest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	loc := time.UTC
	base := time.Date(2026, 5, 18, 12, 0, 0, 0, loc)
	rows := make([]RunRow, 0, 5)
	for i := 0; i < 5; i++ {
		rows = append(rows, RunRow{
			ID:        "r" + string(rune('a'+i)),
			CreatedAt: base.AddDate(0, 0, -i),
			Status:    "succeeded",
			ObjectKey: "obj/" + string(rune('a'+i)),
		})
	}

	lister := &fakeLister{rows: rows}
	deleter := &fakeDeleter{}

	report, err := Apply(ctx, zerolog.Nop(), lister, deleter, loc,
		"inst", Policy{KeepDaily: 2})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if report.Kept != 2 || report.Deleted != 3 || report.Considered != 5 {
		t.Errorf("report = %+v", report)
	}
	if len(deleter.deletedRows) != 3 || len(deleter.deletedObjects) != 3 {
		t.Errorf("deleter: rows=%v objects=%v", deleter.deletedRows, deleter.deletedObjects)
	}
}

func TestApplySkipsFailedAndStorageless(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	loc := time.UTC
	base := time.Date(2026, 5, 18, 0, 0, 0, 0, loc)
	rows := []RunRow{
		{ID: "ok", CreatedAt: base, Status: "succeeded", ObjectKey: "x"},
		{ID: "failed", CreatedAt: base, Status: "failed", ObjectKey: ""},
		{ID: "old-ok", CreatedAt: base.AddDate(0, 0, -10), Status: "succeeded", ObjectKey: "y"},
	}
	deleter := &fakeDeleter{}
	report, err := Apply(ctx, zerolog.Nop(), &fakeLister{rows: rows}, deleter, loc,
		"inst", Policy{KeepDaily: 1})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if report.Considered != 2 {
		t.Errorf("considered = %d, want 2 (failed row should be skipped)", report.Considered)
	}
	if len(deleter.deletedRows) != 1 || deleter.deletedRows[0] != "old-ok" {
		t.Errorf("deleted = %v, want [old-ok]", deleter.deletedRows)
	}
}

func TestApplyDryRunMakesNoCalls(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	loc := time.UTC
	base := time.Date(2026, 5, 18, 0, 0, 0, 0, loc)
	rows := []RunRow{
		{ID: "a", CreatedAt: base, Status: "succeeded", ObjectKey: "x"},
		{ID: "b", CreatedAt: base.AddDate(0, 0, -1), Status: "succeeded", ObjectKey: "y"},
	}
	deleter := &fakeDeleter{}
	report, err := Apply(ctx, zerolog.Nop(), &fakeLister{rows: rows}, deleter, loc,
		"inst", Policy{KeepDaily: 1}, DryRun())
	if err != nil {
		t.Fatalf("Apply dry-run: %v", err)
	}
	if report.Deleted != 0 {
		t.Errorf("dry-run report.Deleted = %d, want 0", report.Deleted)
	}
	if len(deleter.deletedRows) != 0 || len(deleter.deletedObjects) != 0 {
		t.Error("dry-run touched deleter")
	}
	// Decisions should still reflect what *would* happen.
	if report.Kept != 1 || report.Considered != 2 {
		t.Errorf("dry-run plan = %+v", report)
	}
}

func TestApplyZeroPolicyIsNoop(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	deleter := &fakeDeleter{}
	report, err := Apply(ctx, zerolog.Nop(), &fakeLister{}, deleter, time.UTC,
		"inst", Policy{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if report.Considered != 0 || report.Deleted != 0 {
		t.Errorf("zero-policy report = %+v", report)
	}
}

func TestApplyContinuesAfterStorageError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	loc := time.UTC
	base := time.Date(2026, 5, 18, 0, 0, 0, 0, loc)
	// Three deletable backups; storage delete fails for the middle
	// one. Apply must skip it (without dropping the DB row) and
	// continue with the third.
	rows := []RunRow{
		{ID: "newest", CreatedAt: base, Status: "succeeded", ObjectKey: "obj/n"},
		{ID: "mid", CreatedAt: base.AddDate(0, 0, -1), Status: "succeeded", ObjectKey: "obj/m"},
		{ID: "old", CreatedAt: base.AddDate(0, 0, -2), Status: "succeeded", ObjectKey: "obj/o"},
	}
	deleter := &fakeDeleter{objErrFor: "obj/m"}
	report, err := Apply(ctx, zerolog.Nop(), &fakeLister{rows: rows}, deleter, loc,
		"inst", Policy{KeepDaily: 1})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if report.Deleted != 1 {
		t.Errorf("deleted = %d, want 1 (only obj/o survives both halves)", report.Deleted)
	}
	if len(report.Errors) != 1 {
		t.Errorf("errors = %d, want 1", len(report.Errors))
	}
	// Critically: the failed run's DB row must NOT have been deleted.
	for _, id := range deleter.deletedRows {
		if id == "mid" {
			t.Errorf("DB row for 'mid' deleted despite storage failure")
		}
	}
}
