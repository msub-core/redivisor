package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/store"
)

// fakeClient implements redisx.Client. The state machine mimics a
// well-behaved Redis: LASTSAVE only advances after a BGSAVE call.
type fakeClient struct {
	mu sync.Mutex

	pingErr      error
	configGetErr error
	bgSaveErr    error
	lastSaveErr  error

	dir        string
	dbfilename string

	baseline  time.Time
	completed time.Time
	bgSaved   bool
}

func newFakeClient(dir, dbfile string, baseline time.Time) *fakeClient {
	return &fakeClient{
		dir:        dir,
		dbfilename: dbfile,
		baseline:   baseline,
		completed:  baseline,
	}
}

func (f *fakeClient) Ping(_ context.Context) (string, error) {
	return "PONG", f.pingErr
}

func (f *fakeClient) Info(_ context.Context, _ ...string) (map[string]string, error) {
	return map[string]string{"redis_version": "fake"}, nil
}

func (f *fakeClient) ConfigGet(_ context.Context, param string) (map[string]string, error) {
	if f.configGetErr != nil {
		return nil, f.configGetErr
	}
	switch param {
	case "dir":
		return map[string]string{"dir": f.dir}, nil
	case "dbfilename":
		return map[string]string{"dbfilename": f.dbfilename}, nil
	default:
		return map[string]string{}, nil
	}
}

func (f *fakeClient) BgSave(_ context.Context) (string, error) {
	if f.bgSaveErr != nil {
		return "", f.bgSaveErr
	}
	f.mu.Lock()
	f.bgSaved = true
	// Schedule LASTSAVE to advance shortly so the engine's poll picks it up.
	f.completed = f.baseline.Add(2 * time.Second)
	f.mu.Unlock()
	return "Background saving started", nil
}

func (f *fakeClient) LastSave(_ context.Context) (time.Time, error) {
	if f.lastSaveErr != nil {
		return time.Time{}, f.lastSaveErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bgSaved {
		return f.completed, nil
	}
	return f.baseline, nil
}

func (f *fakeClient) Close() error { return nil }

// Ensure the fake satisfies the interface at compile time.
var _ redisx.Client = (*fakeClient)(nil)

// setupEngine builds an Engine wired against an in-process metadata DB,
// a tempdir-backed Local storage adapter, a fake client that owns a
// single RDB file, and an in-memory FileSource.
func setupEngine(t *testing.T) (*Engine, string, string) {
	t.Helper()
	ctx := context.Background()

	// store + migrations
	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	// cipher + inventory
	key := make([]byte, rcrypto.MasterKeyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	cipher, _ := rcrypto.NewCipher(key)
	invRepo := inventory.NewRepository(s.DB(), cipher)

	instanceID, err := invRepo.Create(ctx, inventory.Instance{
		Name:     "primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("inventory.Create: %v", err)
	}

	// local storage
	local, err := storage.NewLocal(storage.LocalConfig{BaseDir: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	// backup repo + engine
	runs := NewRepository(s.DB())

	rdbBody := []byte("REDIS0011\xfe\x00\xff" + strings.Repeat("payload", 100))
	baseline := time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC)
	fake := newFakeClient("/var/lib/redis", "dump.rdb", baseline)
	rdbPath := "/var/lib/redis/dump.rdb"

	engine, err := NewEngine(EngineConfig{
		Inventory: invRepo,
		Runs:      runs,
		Storage:   local,
		Connector: ConnectorFunc(func(_ context.Context, _ inventory.Instance, _ inventory.Credentials) (redisx.Client, error) {
			return fake, nil
		}),
		FileSource: FileSourceFunc(func(p string) (io.ReadCloser, error) {
			if p != rdbPath {
				return nil, errors.New("unexpected path: " + p)
			}
			return io.NopCloser(bytes.NewReader(rdbBody)), nil
		}),
		Now: func() time.Time { return baseline.Add(3 * time.Second) },
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return engine, instanceID, string(rdbBody)
}

func TestEngineRunHappyPath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, instanceID, rdbBody := setupEngine(t)

	res, err := engine.Run(ctx, instanceID, RunOptions{
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.RunID == "" || res.ArtifactID == "" || res.ObjectKey == "" {
		t.Fatalf("missing identifiers: %+v", res)
	}
	if res.Size != int64(len(rdbBody)) {
		t.Errorf("Size = %d, want %d", res.Size, len(rdbBody))
	}
	// Object key follows the documented convention.
	want := "redivisor/" + instanceID + "/2026/05/13/" + res.RunID + ".rdb"
	if res.ObjectKey != want {
		t.Errorf("ObjectKey = %q, want %q", res.ObjectKey, want)
	}

	// Run row is marked succeeded with bytes_total set.
	run, arts, err := engine.cfg.Runs.Get(ctx, res.RunID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded", run.Status)
	}
	if run.BytesTotal != int64(len(rdbBody)) || run.ArtifactsCount != 1 {
		t.Errorf("run summary mismatch: %+v", run)
	}
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact, got %d", len(arts))
	}

	// Body in storage matches the source.
	r, _, err := engine.cfg.Storage.Get(ctx, res.ObjectKey)
	if err != nil {
		t.Fatalf("storage.Get: %v", err)
	}
	defer r.Close()
	got, _ := io.ReadAll(r)
	if string(got) != rdbBody {
		t.Errorf("storage body mismatch")
	}
}

func TestEngineFailsWhenBGSaveErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, instanceID, _ := setupEngine(t)

	// Reach into the (single, in-package) fake and induce a BGSAVE error.
	originalConnector := engine.cfg.Connector
	failing := newFakeClient("/var/lib/redis", "dump.rdb", time.Now())
	failing.bgSaveErr = errors.New("LOADING Redis is loading the dataset in memory")
	engine.cfg.Connector = ConnectorFunc(func(_ context.Context, _ inventory.Instance, _ inventory.Credentials) (redisx.Client, error) {
		return failing, nil
	})
	t.Cleanup(func() { engine.cfg.Connector = originalConnector })

	_, err := engine.Run(ctx, instanceID, RunOptions{
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  100 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected BGSAVE failure")
	}
}

func TestEngineRejectsNonStandalone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, _, _ := setupEngine(t)

	// Register a Sentinel instance directly so the engine has to reject it.
	id, err := engine.cfg.Inventory.Create(ctx, inventory.Instance{
		Name:     "sentinel-mock",
		Topology: inventory.TopologySentinel,
		Config: inventory.SentinelConfig{
			MasterName: "mymaster",
			Sentinels:  []string{"127.0.0.1:26379"},
		},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, err = engine.Run(ctx, id, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "only supports standalone") {
		t.Fatalf("expected standalone-only error, got %v", err)
	}
}

func TestBuildObjectKey(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 13, 12, 34, 56, 0, time.UTC)
	got := buildObjectKey(now, "01HAA", "01HBB")
	want := "redivisor/01HAA/2026/05/13/01HBB.rdb"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
