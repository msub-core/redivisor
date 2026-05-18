//go:build integration

// Integration tests for the backup engine that exercise a real Redis
// container instead of the in-process fake. Tagged so they're skipped
// by `go test ./...` (which runs against every CI matrix entry); a
// dedicated Ubuntu-only CI job invokes them with `-tags=integration`.
//
// The tests live in package backup_test to keep them at arm's length
// from the unit tests' shared helpers — anything they need from the
// engine must be reachable through the public API.

package backup_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/lee101570/redivisor/internal/backup"
	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/store"
)

// TestEngineRunAgainstRealRedis exercises the PSYNC backup path end-
// to-end against an actual redis:7 container. Both delivery framings
// (length-prefixed bulk-string from disk-backed BGSAVE, and the
// EOF-marker form from diskless replication) get a turn so we'd notice
// if one regressed.
func TestEngineRunAgainstRealRedis(t *testing.T) {
	cases := []struct {
		name string
		args []string // extra redis-server flags
	}{
		{
			name: "disk_backed",
			// Default behaviour: BGSAVE writes dump.rdb to /data,
			// the replica reads the length-prefixed body.
			args: []string{"--repl-diskless-sync", "no"},
		},
		{
			name: "diskless",
			// Force the EOF-marker streaming path. The 0s delay
			// shortens the keepalive window so tests don't wait the
			// default 5 seconds.
			args: []string{
				"--repl-diskless-sync", "yes",
				"--repl-diskless-sync-delay", "0",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runBackupAgainstContainer(t, tc.args)
		})
	}
}

func runBackupAgainstContainer(t *testing.T, redisArgs []string) {
	t.Helper()

	// Bound the entire scenario; a stuck container or hanging PSYNC
	// must surface as a test timeout rather than the runner's
	// global kill.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	container, err := tcredis.Run(ctx, "redis:7",
		testcontainers.WithCmdArgs(redisArgs...),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}

	addr, err := container.PortEndpoint(ctx, "6379/tcp", "")
	if err != nil {
		t.Fatalf("PortEndpoint: %v", err)
	}

	// Seed enough keys that the resulting RDB body is unambiguously
	// non-trivial. An empty dump is still ~150 bytes; with payload
	// we expect well past that.
	seedKeys(ctx, t, addr, 200)

	engine, instanceID, storageDir := buildEngine(t, addr)

	res, err := engine.Run(ctx, instanceID, backup.RunOptions{TriggeredBy: "integration-test"})
	if err != nil {
		t.Fatalf("engine.Run: %v", err)
	}

	if res.Size <= 0 {
		t.Fatalf("Size = %d, want positive (seeded body should be non-empty)", res.Size)
	}
	if res.Checksum == "" {
		t.Fatal("Checksum is empty")
	}

	// Re-read the stored artifact and verify three invariants:
	//   1. SHA-256 of the on-disk (compressed) bytes matches what the
	//      engine recorded — the recorded hash is over the stored
	//      bytes so this is the same check /verify will do.
	//   2. Stored size matches the recorded size.
	//   3. zstd-decompressing the stored bytes yields a buffer whose
	//      first 5 bytes are "REDIS" — the RDB magic. Catches a
	//      compression-pipeline bug that would otherwise silently
	//      store a truncated frame.
	full := readArtifact(t, storageDir, res.ObjectKey)
	sum := sha256.Sum256(full)
	if got := hex.EncodeToString(sum[:]); got != res.Checksum {
		t.Errorf("stored body checksum %s != recorded %s", got, res.Checksum)
	}
	if int64(len(full)) != res.Size {
		t.Errorf("stored size %d != recorded %d", len(full), res.Size)
	}
	dec, err := zstd.NewReader(bytes.NewReader(full))
	if err != nil {
		t.Fatalf("zstd reader: %v", err)
	}
	defer dec.Close()
	rdb, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("decompress: %v", err)
	}
	if len(rdb) < 5 || string(rdb[:5]) != "REDIS" {
		t.Fatalf("decompressed body does not start with RDB magic; first 16 bytes = %q",
			truncate(rdb, 16))
	}
}

func seedKeys(ctx context.Context, t *testing.T, addr string, n int) {
	t.Helper()
	rdb := goredis.NewClient(&goredis.Options{Addr: addr})
	defer rdb.Close()

	pipe := rdb.Pipeline()
	payload := strings.Repeat("x", 64)
	for i := 0; i < n; i++ {
		pipe.Set(ctx, key(i), payload, 0)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		t.Fatalf("seed pipeline: %v", err)
	}
}

func key(i int) string { return "redivisor:itest:key:" + strconv.Itoa(i) }

func buildEngine(t *testing.T, addr string) (*backup.Engine, string, string) {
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
		Name:     "itest-primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: addr},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("inventory.Create: %v", err)
	}

	storageDir := t.TempDir()
	local, err := storage.NewLocal(storage.LocalConfig{BaseDir: storageDir})
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	runs := backup.NewRepository(s.DB())
	engine, err := backup.NewEngine(backup.EngineConfig{
		Inventory: invRepo,
		Runs:      runs,
		Storage:   local,
		Connector: backup.ConnectorFunc(func(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error) {
			return redisx.Connect(ctx, inst, creds, redisx.DialOptions{})
		}),
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return engine, instanceID, storageDir
}

func readArtifact(t *testing.T, baseDir, objectKey string) []byte {
	t.Helper()
	// The local storage adapter writes to BaseDir/objectKey verbatim.
	// Use the same path so the test mirrors what an operator would
	// see on disk.
	path := filepath.Join(baseDir, objectKey)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read artifact %s: %v", path, err)
	}
	return body
}

func truncate(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return b[:n]
}
