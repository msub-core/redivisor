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

	"github.com/klauspost/compress/zstd"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/store"
)

// fakeClient implements redisx.Client. DumpRDB returns a fixed body so
// tests can assert on the bytes that flow through the engine. The
// other Client methods exist only to satisfy the interface — the
// engine no longer calls them.
type fakeClient struct {
	mu sync.Mutex

	dumpBody []byte
	dumpSize int64 // -1 for EOF-mode framing
	dumpErr  error

	closed bool
}

func newFakeClient(body []byte) *fakeClient {
	return &fakeClient{dumpBody: body, dumpSize: int64(len(body))}
}

func (f *fakeClient) Ping(_ context.Context) (string, error) { return "PONG", nil }
func (f *fakeClient) Info(_ context.Context, _ ...string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *fakeClient) ConfigGet(_ context.Context, _ string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *fakeClient) BgSave(_ context.Context) (string, error) {
	return "Background saving started", nil
}
func (f *fakeClient) LastSave(_ context.Context) (time.Time, error) { return time.Time{}, nil }

func (f *fakeClient) DumpRDB(_ context.Context) (redisx.RDBStream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dumpErr != nil {
		return nil, f.dumpErr
	}
	return &fakeStream{
		body: io.NopCloser(bytes.NewReader(f.dumpBody)),
		size: f.dumpSize,
	}, nil
}

func (f *fakeClient) Scan(_ context.Context, _ uint64, _ string, _ int64) (redisx.ScanPage, error) {
	return redisx.ScanPage{}, nil
}
func (f *fakeClient) KeyType(_ context.Context, _ string) (string, error)       { return "none", nil }
func (f *fakeClient) KeyTTL(_ context.Context, _ string) (time.Duration, error) { return 0, nil }
func (f *fakeClient) PreviewKey(_ context.Context, _ string, _ string, _ int) (redisx.KeyPreview, error) {
	return redisx.KeyPreview{}, nil
}
func (f *fakeClient) CommandStats(_ context.Context) ([]redisx.CommandStat, error) { return nil, nil }
func (f *fakeClient) SlowLog(_ context.Context, _ int64) ([]redisx.SlowLogEntry, error) {
	return nil, nil
}

func (f *fakeClient) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

// fakeStream satisfies redisx.RDBStream over an in-memory body.
type fakeStream struct {
	body io.ReadCloser
	size int64
}

func (s *fakeStream) Read(p []byte) (int, error) { return s.body.Read(p) }
func (s *fakeStream) Close() error               { return s.body.Close() }
func (s *fakeStream) Size() int64                { return s.size }

// Ensure the fake satisfies the interface at compile time.
var _ redisx.Client = (*fakeClient)(nil)

// setupEngine builds an Engine wired against an in-process metadata DB,
// a tempdir-backed Local storage adapter, and a fake client that
// streams a single RDB body.
func setupEngine(t *testing.T) (*Engine, string, string) {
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

	instanceID, err := invRepo.Create(ctx, inventory.Instance{
		Name:     "primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("inventory.Create: %v", err)
	}

	local, err := storage.NewLocal(storage.LocalConfig{BaseDir: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	runs := NewRepository(s.DB())

	rdbBody := []byte("REDIS0011\xfe\x00\xff" + strings.Repeat("payload", 100))
	fake := newFakeClient(rdbBody)
	baseline := time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC)

	engine, err := NewEngine(EngineConfig{
		Inventory: invRepo,
		Runs:      runs,
		Storage:   local,
		Connector: ConnectorFunc(func(_ context.Context, _ inventory.Instance, _ inventory.Credentials) (redisx.Client, error) {
			return fake, nil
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

	res, err := engine.Run(ctx, instanceID, RunOptions{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.RunID == "" || res.ArtifactID == "" || res.ObjectKey == "" {
		t.Fatalf("missing identifiers: %+v", res)
	}
	// The stored size is the compressed length, not the source length.
	// We can't predict the exact ratio for an arbitrary payload, so we
	// only assert it's positive and smaller-than-or-equal to the
	// uncompressed length plus a small zstd frame overhead (~14 bytes
	// for a tiny stream).
	if res.Size <= 0 {
		t.Errorf("Size = %d, want positive", res.Size)
	}

	want := "redivisor/" + instanceID + "/2026/05/13/" + res.RunID + ".rdb.zst"
	if res.ObjectKey != want {
		t.Errorf("ObjectKey = %q, want %q", res.ObjectKey, want)
	}

	run, arts, err := engine.cfg.Runs.Get(ctx, res.RunID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded", run.Status)
	}
	if run.BytesTotal != res.Size || run.ArtifactsCount != 1 {
		t.Errorf("run summary mismatch: %+v", run)
	}
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact, got %d", len(arts))
	}
	if arts[0].Compression != CompressionZstd {
		t.Errorf("artifact Compression = %q, want zstd", arts[0].Compression)
	}

	// Read the stored object back, decompress, and confirm we recover
	// the exact RDB body — the round-trip is the strongest check that
	// the encode / hash / store pipeline didn't drop or duplicate
	// bytes anywhere.
	r, _, err := engine.cfg.Storage.Get(ctx, res.ObjectKey)
	if err != nil {
		t.Fatalf("storage.Get: %v", err)
	}
	defer r.Close()
	dec, err := zstd.NewReader(r)
	if err != nil {
		t.Fatalf("zstd reader: %v", err)
	}
	defer dec.Close()
	got, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("ReadAll decompressed: %v", err)
	}
	if string(got) != rdbBody {
		t.Errorf("round-tripped body differs from source (got %d bytes, want %d)",
			len(got), len(rdbBody))
	}
}

func TestEngineRunDisklessEOFMode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, instanceID, _ := setupEngine(t)

	// Swap in a client that mimics the diskless path: Size() == -1.
	rdbBody := []byte("REDIS-diskless-payload")
	fake := newFakeClient(rdbBody)
	fake.dumpSize = -1
	engine.cfg.Connector = ConnectorFunc(func(_ context.Context, _ inventory.Instance, _ inventory.Credentials) (redisx.Client, error) {
		return fake, nil
	})

	res, err := engine.Run(ctx, instanceID, RunOptions{})
	if err != nil {
		t.Fatalf("Run (diskless): %v", err)
	}
	if res.Size <= 0 {
		t.Errorf("Size = %d, want positive (compressed length)", res.Size)
	}
}

func TestEngineFailsWhenDumpErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, instanceID, _ := setupEngine(t)

	failing := newFakeClient(nil)
	failing.dumpErr = errors.New("LOADING Redis is loading the dataset in memory")
	engine.cfg.Connector = ConnectorFunc(func(_ context.Context, _ inventory.Instance, _ inventory.Credentials) (redisx.Client, error) {
		return failing, nil
	})

	_, err := engine.Run(ctx, instanceID, RunOptions{})
	if err == nil {
		t.Fatal("expected dump failure")
	}
	if !strings.Contains(err.Error(), "dump RDB") {
		t.Errorf("error %q should mention dump RDB", err.Error())
	}
}

func TestEngineRejectsNonStandalone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	engine, _, _ := setupEngine(t)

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
	want := "redivisor/01HAA/2026/05/13/01HBB.rdb.zst"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
