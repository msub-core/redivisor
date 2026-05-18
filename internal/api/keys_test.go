package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
)

// keysFakeRedis serves canned responses to the handler so the tests
// don't need miniredis here — miniredis is exercised in
// internal/redisx/keys_test.go. The fake also lets each test assert
// on the parameters the handler forwarded.
type keysFakeRedis struct {
	scanPages       []redisx.ScanPage
	scanCallIndex   int
	typeByKey       map[string]string
	ttlByKey        map[string]time.Duration
	previewByKey    map[string]redisx.KeyPreview
	scanError       error
	typeError       error
	ttlError        error
	previewError    error
	lastScanCount   int64
	lastScanMatch   string
	lastScanCursor  uint64
	lastPreviewKey  string
	lastPreviewKind string
}

func (f *keysFakeRedis) Ping(context.Context) (string, error) { return "PONG", nil }
func (f *keysFakeRedis) Info(context.Context, ...string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *keysFakeRedis) ConfigGet(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *keysFakeRedis) BgSave(context.Context) (string, error)      { return "OK", nil }
func (f *keysFakeRedis) LastSave(context.Context) (time.Time, error) { return time.Time{}, nil }
func (f *keysFakeRedis) DumpRDB(context.Context) (redisx.RDBStream, error) {
	return nil, errors.New("unused")
}
func (f *keysFakeRedis) Close() error { return nil }

func (f *keysFakeRedis) Scan(_ context.Context, cursor uint64, match string, count int64) (redisx.ScanPage, error) {
	f.lastScanCursor = cursor
	f.lastScanMatch = match
	f.lastScanCount = count
	if f.scanError != nil {
		return redisx.ScanPage{}, f.scanError
	}
	if f.scanCallIndex >= len(f.scanPages) {
		return redisx.ScanPage{}, nil
	}
	page := f.scanPages[f.scanCallIndex]
	f.scanCallIndex++
	return page, nil
}

func (f *keysFakeRedis) KeyType(_ context.Context, key string) (string, error) {
	if f.typeError != nil {
		return "", f.typeError
	}
	if t, ok := f.typeByKey[key]; ok {
		return t, nil
	}
	return "none", nil
}

func (f *keysFakeRedis) KeyTTL(_ context.Context, key string) (time.Duration, error) {
	if f.ttlError != nil {
		return 0, f.ttlError
	}
	if d, ok := f.ttlByKey[key]; ok {
		return d, nil
	}
	return -1 * time.Nanosecond, nil
}

func (f *keysFakeRedis) PreviewKey(_ context.Context, key, kind string, _ int) (redisx.KeyPreview, error) {
	f.lastPreviewKey = key
	f.lastPreviewKind = kind
	if f.previewError != nil {
		return redisx.KeyPreview{}, f.previewError
	}
	if pv, ok := f.previewByKey[key]; ok {
		return pv, nil
	}
	return redisx.KeyPreview{Kind: kind}, nil
}

func (f *keysFakeRedis) CommandStats(context.Context) ([]redisx.CommandStat, error) {
	return nil, nil
}
func (f *keysFakeRedis) SlowLog(context.Context, int64) ([]redisx.SlowLogEntry, error) {
	return nil, nil
}

var _ redisx.Client = (*keysFakeRedis)(nil)

func keysRouter(t *testing.T, repo *inventory.Repository, client *keysFakeRedis) http.Handler {
	t.Helper()
	conn := ConnectorFunc(func(context.Context, inventory.Instance, inventory.Credentials) (redisx.Client, error) {
		return client, nil
	})
	return NewRouter(RouterConfig{
		Logger: zerolog.Nop(),
		Health: NewHealthHandler(),
		Keys:   NewKeysHandler(repo, conn),
	})
}

// seedInstance reuses the instances repository to create one row so
// the keys endpoint has something to look up.
func seedInstance(t *testing.T, repo *inventory.Repository) string {
	t.Helper()
	id, err := repo.Create(context.Background(), inventory.Instance{
		Name:     "primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("seed instance: %v", err)
	}
	return id
}

func TestKeysListSendsScanArgsAndFlattensTTL(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)

	fake := &keysFakeRedis{
		scanPages: []redisx.ScanPage{{
			Keys:       []string{"users:1", "users:2"},
			NextCursor: 17,
		}},
		typeByKey: map[string]string{
			"users:1": "hash",
			"users:2": "string",
		},
		ttlByKey: map[string]time.Duration{
			"users:1": -1 * time.Nanosecond, // no expiry
			"users:2": 90 * time.Second,
		},
	}
	r := keysRouter(t, repo, fake)

	req := loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/keys?cursor=5&match=users:*&count=25", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastScanCursor != 5 || fake.lastScanMatch != "users:*" || fake.lastScanCount != 25 {
		t.Errorf("SCAN forwarded cursor=%d match=%q count=%d",
			fake.lastScanCursor, fake.lastScanMatch, fake.lastScanCount)
	}

	var env struct {
		Data keyListDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data.Cursor != 17 {
		t.Errorf("Cursor = %d, want 17", env.Data.Cursor)
	}
	if len(env.Data.Keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(env.Data.Keys))
	}
	for _, e := range env.Data.Keys {
		switch e.Key {
		case "users:1":
			if e.Type != "hash" || e.TTLSeconds != -1 {
				t.Errorf("users:1 = %+v", e)
			}
		case "users:2":
			if e.Type != "string" || e.TTLSeconds != 90 {
				t.Errorf("users:2 = %+v", e)
			}
		}
	}
}

func TestKeysListClampsCountAndRejectsBadInput(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)
	fake := &keysFakeRedis{scanPages: []redisx.ScanPage{{}}}
	r := keysRouter(t, repo, fake)

	// count above the cap: handler should clamp before forwarding.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/keys?count=9999", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if fake.lastScanCount != keyListMaxCount {
		t.Errorf("count clamp: forwarded %d, want %d", fake.lastScanCount, keyListMaxCount)
	}

	// Negative count → 400 validation_failed.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/keys?count=-1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("negative count status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestKeysLookupRendersPreview(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)

	fake := &keysFakeRedis{
		typeByKey: map[string]string{"emails": "set"},
		ttlByKey:  map[string]time.Duration{"emails": 60 * time.Second},
		previewByKey: map[string]redisx.KeyPreview{
			"emails": {
				Kind:      "set",
				Length:    3,
				Elements:  []redisx.KeyPreviewElement{{Value: "a"}, {Value: "b"}},
				Truncated: true,
			},
		},
	}
	r := keysRouter(t, repo, fake)

	target := "/api/v1/instances/" + id + "/keys/lookup?key=" + url.QueryEscape("emails")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastPreviewKey != "emails" || fake.lastPreviewKind != "set" {
		t.Errorf("PreviewKey forwarded key=%q kind=%q",
			fake.lastPreviewKey, fake.lastPreviewKind)
	}

	var env struct {
		Data keyDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data.Key != "emails" || env.Data.Type != "set" ||
		env.Data.Length != 3 || env.Data.TTLSeconds != 60 ||
		!env.Data.Truncated || len(env.Data.Elements) != 2 {
		t.Errorf("detail DTO = %+v", env.Data)
	}
}

func TestKeysLookupReturns404ForMissingKey(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)
	fake := &keysFakeRedis{
		typeByKey: map[string]string{}, // every key resolves to "none"
	}
	r := keysRouter(t, repo, fake)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/keys/lookup?key=ghost", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestKeysListUnknownInstance(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	fake := &keysFakeRedis{}
	r := keysRouter(t, repo, fake)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/nonexistent/keys", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
