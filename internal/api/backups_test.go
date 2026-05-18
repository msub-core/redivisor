package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/backup"
	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/store"
)

// backupFakeRedis is a redisx.Client that streams a fixed RDB body
// when the engine asks for a dump. The other methods exist purely to
// satisfy the interface.
type backupFakeRedis struct {
	body []byte
}

func (f *backupFakeRedis) Ping(context.Context) (string, error) { return "PONG", nil }
func (f *backupFakeRedis) Info(context.Context, ...string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *backupFakeRedis) ConfigGet(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *backupFakeRedis) BgSave(context.Context) (string, error)      { return "OK", nil }
func (f *backupFakeRedis) LastSave(context.Context) (time.Time, error) { return time.Time{}, nil }
func (f *backupFakeRedis) Close() error                                { return nil }

func (f *backupFakeRedis) DumpRDB(context.Context) (redisx.RDBStream, error) {
	return &backupFakeStream{body: io.NopCloser(bytes.NewReader(f.body)), size: int64(len(f.body))}, nil
}

func (f *backupFakeRedis) Scan(context.Context, uint64, string, int64) (redisx.ScanPage, error) {
	return redisx.ScanPage{}, nil
}
func (f *backupFakeRedis) KeyType(context.Context, string) (string, error)       { return "none", nil }
func (f *backupFakeRedis) KeyTTL(context.Context, string) (time.Duration, error) { return 0, nil }
func (f *backupFakeRedis) PreviewKey(context.Context, string, string, int) (redisx.KeyPreview, error) {
	return redisx.KeyPreview{}, nil
}
func (f *backupFakeRedis) CommandStats(context.Context) ([]redisx.CommandStat, error) {
	return nil, nil
}
func (f *backupFakeRedis) SlowLog(context.Context, int64) ([]redisx.SlowLogEntry, error) {
	return nil, nil
}

type backupFakeStream struct {
	body io.ReadCloser
	size int64
}

func (s *backupFakeStream) Read(p []byte) (int, error) { return s.body.Read(p) }
func (s *backupFakeStream) Close() error               { return s.body.Close() }
func (s *backupFakeStream) Size() int64                { return s.size }

var _ redisx.Client = (*backupFakeRedis)(nil)

// backupTestRig bundles everything the backup API needs, all backed by
// fakes/tempdirs so the test runs without a real Redis.
type backupTestRig struct {
	router     http.Handler
	inventory  *inventory.Repository
	runs       *backup.Repository
	instanceID string
}

func newBackupTestRig(t *testing.T) *backupTestRig {
	t.Helper()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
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
		t.Fatalf("seed instance: %v", err)
	}

	local, err := storage.NewLocal(storage.LocalConfig{BaseDir: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}

	runs := backup.NewRepository(s.DB())
	rdbBody := []byte("REDIS0011fake-payload")

	engine, err := backup.NewEngine(backup.EngineConfig{
		Inventory: invRepo,
		Runs:      runs,
		Storage:   local,
		Connector: backup.ConnectorFunc(func(context.Context, inventory.Instance, inventory.Credentials) (redisx.Client, error) {
			return &backupFakeRedis{body: rdbBody}, nil
		}),
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	router := NewRouter(RouterConfig{
		Logger:  zerolog.Nop(),
		Health:  NewHealthHandler(),
		Backups: NewBackupsHandler(runs, engine, local),
	})

	return &backupTestRig{
		router:     router,
		inventory:  invRepo,
		runs:       runs,
		instanceID: instanceID,
	}
}

func TestBackupCreateListGet(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	// POST /api/v1/instances/{id}/backups
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/instances/"+rig.instanceID+"/backups",
		bytes.NewBufferString(`{"triggered_by":"test"}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body)
	}
	var created struct {
		Data runResultDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Data.RunID == "" || created.Data.ObjectKey == "" || created.Data.Checksum == "" {
		t.Fatalf("incomplete result DTO: %+v", created.Data)
	}

	// GET /api/v1/backups
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Data []backupRunDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].Status != "succeeded" {
		t.Fatalf("unexpected list: %+v", list.Data)
	}

	// GET /api/v1/backups/{id} — includes artifacts.
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups/"+created.Data.RunID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	var got struct {
		Data backupRunDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if len(got.Data.Artifacts) != 1 {
		t.Fatalf("expected 1 artifact, got %+v", got.Data.Artifacts)
	}
	if got.Data.Artifacts[0].ChecksumAlgo != "sha256" {
		t.Errorf("unexpected artifact: %+v", got.Data.Artifacts[0])
	}
}

func TestBackupCreateUnknownInstance(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/instances/01HZZZNOPE0000000000000000/backups",
		nil,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body)
	}
}

func TestBackupGetUnknown(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups/01HZZZNOPE0000000000000000", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestBackupVerifyRoundTrip(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	// Create a backup so there's something to verify.
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/instances/"+rig.instanceID+"/backups",
		bytes.NewBufferString(`{"triggered_by":"verify-test"}`),
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}
	var created struct {
		Data runResultDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	// Verify.
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/backups/"+created.Data.RunID+"/verify",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", rec.Code, rec.Body.String())
	}
	var verified struct {
		Data verifyResultDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &verified); err != nil {
		t.Fatalf("decode verify: %v", err)
	}
	if !verified.Data.ChecksumMatch {
		t.Errorf("checksum mismatch: expected=%q computed=%q",
			verified.Data.ExpectedSHA256, verified.Data.ComputedSHA256)
	}
	if verified.Data.Compression != "zstd" {
		t.Errorf("compression = %q, want zstd", verified.Data.Compression)
	}
	if verified.Data.StoredBytes <= 0 || verified.Data.ReadBytes != verified.Data.StoredBytes {
		t.Errorf("size mismatch: %+v", verified.Data)
	}
}

func TestBackupVerifyUnknownRun(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/backups/01HZZZNOPE0000000000000000/verify",
		nil,
	))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestBackupListInvalidLimit(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups?limit=-1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "validation_failed" {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestBackupListFilterByInstance(t *testing.T) {
	t.Parallel()
	rig := newBackupTestRig(t)

	// Create one backup.
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(
		http.MethodPost,
		"/api/v1/instances/"+rig.instanceID+"/backups",
		nil,
	))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}

	// Filter by the matching instance → 1 result.
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups?instance="+rig.instanceID, nil))
	var matched struct {
		Data []backupRunDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &matched)
	if len(matched.Data) != 1 {
		t.Fatalf("expected 1 run for instance filter, got %d", len(matched.Data))
	}

	// Filter by a different id → 0 results.
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/backups?instance=other", nil))
	var none struct {
		Data []backupRunDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &none)
	if len(none.Data) != 0 {
		t.Fatalf("expected 0 runs for non-matching filter, got %d", len(none.Data))
	}
}
