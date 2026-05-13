package backup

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

// setupRepo prepares a metadata DB with the schema migrated up and a
// freshly registered instance, returning the backup repository and the
// instance ID.
func setupRepo(t *testing.T) (*Repository, string) {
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
	cipher, err := rcrypto.NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}

	invRepo := inventory.NewRepository(s.DB(), cipher)
	instanceID, err := invRepo.Create(ctx, inventory.Instance{
		Name:     "primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("inventory Create: %v", err)
	}

	return NewRepository(s.DB()), instanceID
}

func TestEnqueueValidates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := setupRepo(t)

	cases := []struct {
		name string
		run  Run
	}{
		{"missing instance", Run{Mode: ModeRDB, TriggeredBy: "cli"}},
		{"missing trigger", Run{InstanceID: "x", Mode: ModeRDB}},
		{"bogus mode", Run{InstanceID: "x", Mode: "weird", TriggeredBy: "cli"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := repo.Enqueue(ctx, tc.run); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRunLifecycleSuccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, instanceID := setupRepo(t)

	runID, err := repo.Enqueue(ctx, Run{
		InstanceID:  instanceID,
		Mode:        ModeRDB,
		TriggeredBy: "cli",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	if err := repo.MarkRunning(ctx, runID); err != nil {
		t.Fatalf("MarkRunning: %v", err)
	}

	_, err = repo.Complete(ctx, runID, Artifact{
		StorageKind:  "local",
		ObjectKey:    "redivisor/" + instanceID + "/run.rdb",
		SizeBytes:    1024,
		ChecksumAlgo: "sha256",
		ChecksumHex:  "abcd",
		Compression:  CompressionNone,
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	run, arts, err := repo.Get(ctx, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded", run.Status)
	}
	if run.BytesTotal != 1024 || run.ArtifactsCount != 1 {
		t.Errorf("run summary mismatch: %+v", run)
	}
	if len(arts) != 1 || arts[0].ObjectKey != "redivisor/"+instanceID+"/run.rdb" {
		t.Errorf("unexpected artifacts: %+v", arts)
	}
	if run.StartedAt == nil || run.FinishedAt == nil {
		t.Errorf("expected timestamps to be set: %+v", run)
	}
}

func TestRunLifecycleFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, instanceID := setupRepo(t)

	runID, err := repo.Enqueue(ctx, Run{
		InstanceID:  instanceID,
		Mode:        ModeRDB,
		TriggeredBy: "cli",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := repo.MarkRunning(ctx, runID); err != nil {
		t.Fatalf("MarkRunning: %v", err)
	}
	if err := repo.Fail(ctx, runID, "BGSAVE refused"); err != nil {
		t.Fatalf("Fail: %v", err)
	}

	run, _, err := repo.Get(ctx, runID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.Status != StatusFailed {
		t.Errorf("Status = %s, want failed", run.Status)
	}
	if run.ErrorMessage != "BGSAVE refused" {
		t.Errorf("ErrorMessage = %q", run.ErrorMessage)
	}

	// Failing again after the run is already terminal is rejected.
	if err := repo.Fail(ctx, runID, "second try"); err == nil {
		t.Fatal("expected Fail on terminal run to error")
	}
}

func TestGetUnknown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := setupRepo(t)

	if _, _, err := repo.Get(ctx, "01HZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListRecentFiltersByInstance(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, instanceID := setupRepo(t)

	for i := 0; i < 3; i++ {
		if _, err := repo.Enqueue(ctx, Run{
			InstanceID:  instanceID,
			Mode:        ModeRDB,
			TriggeredBy: "cli",
		}); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
	}

	// Without filter.
	all, err := repo.ListRecent(ctx, "", 10)
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("expected 3 runs, got %d", len(all))
	}

	// With (matching) filter.
	filtered, err := repo.ListRecent(ctx, instanceID, 10)
	if err != nil {
		t.Fatalf("ListRecent (filter): %v", err)
	}
	if len(filtered) != 3 {
		t.Errorf("expected 3 filtered runs, got %d", len(filtered))
	}

	// With non-matching filter.
	none, err := repo.ListRecent(ctx, "no-such-instance", 10)
	if err != nil {
		t.Fatalf("ListRecent (bogus): %v", err)
	}
	if len(none) != 0 {
		t.Errorf("expected 0 runs, got %d", len(none))
	}
}

func TestCustomClockAndIDGenerator(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer s.Close()
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	key := make([]byte, rcrypto.MasterKeyLen)
	_, _ = io.ReadFull(rand.Reader, key)
	cipher, _ := rcrypto.NewCipher(key)
	invRepo := inventory.NewRepository(s.DB(), cipher)
	instanceID, err := invRepo.Create(ctx, inventory.Instance{
		Name:     "fixed",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("inventory Create: %v", err)
	}

	fixedNow := time.Date(2026, 5, 13, 12, 0, 0, 0, time.UTC)
	repo := NewRepository(s.DB(),
		WithClock(func() time.Time { return fixedNow }),
		WithIDGenerator(func() string { return "01HFIXEDRUNXXXXXXXXXXXXXXX" }),
	)

	id, err := repo.Enqueue(ctx, Run{
		InstanceID:  instanceID,
		Mode:        ModeRDB,
		TriggeredBy: "cli",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if id != "01HFIXEDRUNXXXXXXXXXXXXXXX" {
		t.Errorf("ID = %q, want fixed", id)
	}
	run, _, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !run.CreatedAt.Equal(fixedNow) {
		t.Errorf("CreatedAt = %v, want %v", run.CreatedAt, fixedNow)
	}
}
