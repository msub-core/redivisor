package scheduler

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/store"
)

// newTestStore opens a fresh SQLite metadata DB and runs migrations.
// Scheduler tests need an instances row to FK against, so we also
// seed one and hand back its id.
func newTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	key := make([]byte, rcrypto.MasterKeyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	cipher, _ := rcrypto.NewCipher(key)
	invRepo := inventory.NewRepository(s.DB(), cipher)

	id, err := invRepo.Create(ctx, inventory.Instance{
		Name:     "prim",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("seed instance: %v", err)
	}
	return s, id
}

func TestValidateCron(t *testing.T) {
	t.Parallel()
	if err := ValidateCron("*/5 * * * *"); err != nil {
		t.Errorf("valid 5-field expression rejected: %v", err)
	}
	if err := ValidateCron("not a cron expression"); err == nil {
		t.Error("expected error for garbage")
	}
}

func TestRepositoryUpsertCreatesAndUpdates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, instanceID := newTestStore(t)
	repo := NewRepository(s.DB())

	// Insert.
	created, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "0 2 * * *",
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if created.ID == "" || created.CronExpr != "0 2 * * *" || !created.Enabled {
		t.Fatalf("created row = %+v", created)
	}
	originalID := created.ID

	// Update — id should stay stable so the scheduler's entry map
	// keeps tracking the same row.
	updated, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "*/15 * * * *",
		Enabled:    false,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.ID != originalID {
		t.Errorf("id changed across upsert: %q → %q", originalID, updated.ID)
	}
	if updated.CronExpr != "*/15 * * * *" || updated.Enabled {
		t.Errorf("update did not persist: %+v", updated)
	}
}

func TestRepositoryRejectsInvalidCron(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, id := newTestStore(t)
	repo := NewRepository(s.DB())

	_, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: id,
		CronExpr:   "definitely not cron",
	})
	if !errors.Is(err, ErrInvalidCron) {
		t.Errorf("error = %v, want ErrInvalidCron", err)
	}
}

func TestRepositoryDeleteAndNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, id := newTestStore(t)
	repo := NewRepository(s.DB())

	if err := repo.DeleteByInstance(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete of nonexistent: got %v, want ErrNotFound", err)
	}
	if _, err := repo.GetByInstance(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("get of nonexistent: got %v, want ErrNotFound", err)
	}

	if _, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: id,
		CronExpr:   "0 0 * * *",
		Enabled:    true,
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := repo.DeleteByInstance(ctx, id); err != nil {
		t.Errorf("delete after seed: %v", err)
	}
	if _, err := repo.GetByInstance(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("get after delete: got %v, want ErrNotFound", err)
	}
}

func TestRepositoryRecordRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, id := newTestStore(t)
	clock := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	repo := NewRepository(s.DB(), WithClock(func() time.Time { return clock }))

	sch, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: id,
		CronExpr:   "0 0 * * *",
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Success path.
	if err := repo.RecordRun(ctx, sch.ID, nil); err != nil {
		t.Fatalf("RecordRun success: %v", err)
	}
	got, _ := repo.GetByInstance(ctx, id)
	if got.LastRunAt == nil || got.LastRunStatus != "succeeded" || got.LastRunError != "" {
		t.Errorf("after success: %+v", got)
	}

	// Failure path overwrites the previous columns.
	if err := repo.RecordRun(ctx, sch.ID, errors.New("boom")); err != nil {
		t.Fatalf("RecordRun failure: %v", err)
	}
	got, _ = repo.GetByInstance(ctx, id)
	if got.LastRunStatus != "failed" || got.LastRunError != "boom" {
		t.Errorf("after failure: %+v", got)
	}
}
