package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/store"
	"github.com/rs/zerolog"
)

// fakeRedis is a redisx.Client-compatible fake for the API handler tests.
type fakeRedis struct {
	pingErr error
	info    map[string]string
}

func (f *fakeRedis) Ping(context.Context) (string, error) {
	if f.pingErr != nil {
		return "", f.pingErr
	}
	return "PONG", nil
}
func (f *fakeRedis) Info(context.Context, ...string) (map[string]string, error) { return f.info, nil }
func (f *fakeRedis) ConfigGet(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *fakeRedis) BgSave(context.Context) (string, error) { return "Background saving started", nil }
func (f *fakeRedis) LastSave(context.Context) (time.Time, error) {
	return time.Time{}, nil
}
func (f *fakeRedis) DumpRDB(context.Context) (redisx.RDBStream, error) {
	return nil, errors.New("DumpRDB not used by these tests")
}
func (f *fakeRedis) Scan(context.Context, uint64, string, int64) (redisx.ScanPage, error) {
	return redisx.ScanPage{}, errors.New("Scan not used by these tests")
}
func (f *fakeRedis) KeyType(context.Context, string) (string, error) {
	return "", errors.New("KeyType not used by these tests")
}
func (f *fakeRedis) KeyTTL(context.Context, string) (time.Duration, error) {
	return 0, errors.New("KeyTTL not used by these tests")
}
func (f *fakeRedis) PreviewKey(context.Context, string, string, int) (redisx.KeyPreview, error) {
	return redisx.KeyPreview{}, errors.New("PreviewKey not used by these tests")
}
func (f *fakeRedis) CommandStats(context.Context) ([]redisx.CommandStat, error) {
	return nil, errors.New("CommandStats not used by these tests")
}
func (f *fakeRedis) SlowLog(context.Context, int64) ([]redisx.SlowLogEntry, error) {
	return nil, errors.New("SlowLog not used by these tests")
}
func (f *fakeRedis) Close() error { return nil }

// Compile-time assertion that the fake satisfies the interface.
var _ redisx.Client = (*fakeRedis)(nil)

func newTestInventory(t *testing.T) *inventory.Repository {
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
	return inventory.NewRepository(s.DB(), cipher)
}

// instancesRouter builds a router with the instances handler wired up
// and a connector that returns the supplied fake client.
func instancesRouter(t *testing.T, repo *inventory.Repository, client redisx.Client) http.Handler {
	t.Helper()
	conn := ConnectorFunc(func(context.Context, inventory.Instance, inventory.Credentials) (redisx.Client, error) {
		return client, nil
	})
	return NewRouter(RouterConfig{
		Logger:    zerolog.Nop(),
		Health:    NewHealthHandler(),
		Instances: NewInstancesHandler(repo, conn),
	})
}

// loopbackRequest builds a request that passes the loopback-only auth
// guard used when no token is configured.
func loopbackRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.RemoteAddr = "127.0.0.1:55555"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestInstancesCreateAndList(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{info: map[string]string{}})

	// Create.
	payload := `{"name":"prod","addr":"10.0.0.1:6379","tags":["prod"]}`
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPost, "/api/v1/instances", bytes.NewBufferString(payload)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body)
	}
	var created struct {
		Data instanceDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Data.ID == "" || created.Data.Name != "prod" {
		t.Fatalf("unexpected created DTO: %+v", created.Data)
	}

	// List.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/instances", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Data []instanceDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].Name != "prod" {
		t.Fatalf("unexpected list: %+v", list.Data)
	}
}

func TestInstancesCreateValidation(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{})

	cases := []struct {
		name    string
		payload string
		code    string
	}{
		{"missing fields", `{}`, "validation_failed"},
		{"sentinel rejected", `{"name":"x","addr":"a:1","topology":"sentinel"}`, "validation_failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, loopbackRequest(http.MethodPost, "/api/v1/instances", bytes.NewBufferString(tc.payload)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body)
			}
			env := decodeEnvelope(t, rec.Body)
			if env.Error == nil || env.Error.Code != tc.code {
				t.Errorf("error code = %v, want %s", env.Error, tc.code)
			}
		})
	}
}

func TestInstancesCreateDuplicate(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{})

	payload := `{"name":"dup","addr":"a:1"}`
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPost, "/api/v1/instances", bytes.NewBufferString(payload)))
		if i == 0 && rec.Code != http.StatusCreated {
			t.Fatalf("first create status = %d", rec.Code)
		}
		if i == 1 && rec.Code != http.StatusConflict {
			t.Fatalf("duplicate status = %d, want 409", rec.Code)
		}
	}
}

func TestInstancesGetAndDelete(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{})

	id := mustCreate(t, repo)

	// Get.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/instances/"+id, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}

	// Delete.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodDelete, "/api/v1/instances/"+id, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}

	// Get after delete → 404.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/instances/"+id, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get-after-delete status = %d, want 404", rec.Code)
	}
}

func TestInstancesGetUnknown(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet, "/api/v1/instances/01HZZZNOPE0000000000000000", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestInstancesPing(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)

	t.Run("success", func(t *testing.T) {
		fake := &fakeRedis{info: map[string]string{
			"redis_version":     "7.2.0",
			"connected_clients": "3",
			"irrelevant":        "dropped",
		}}
		r := instancesRouter(t, repo, fake)
		id := mustCreate(t, repo)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPost, "/api/v1/instances/"+id+"/ping", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("ping status = %d, body=%s", rec.Code, rec.Body)
		}
		var resp struct {
			Data pingResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.Data.Ping != "PONG" {
			t.Errorf("ping = %q", resp.Data.Ping)
		}
		if resp.Data.Info["redis_version"] != "7.2.0" {
			t.Errorf("info missing redis_version: %v", resp.Data.Info)
		}
		if _, ok := resp.Data.Info["irrelevant"]; ok {
			t.Errorf("info should be summarized, got %v", resp.Data.Info)
		}
	})

	t.Run("ping failure surfaces 502", func(t *testing.T) {
		fake := &fakeRedis{pingErr: errors.New("connection refused")}
		r := instancesRouter(t, repo, fake)
		id := mustCreate(t, repo)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPost, "/api/v1/instances/"+id+"/ping", nil))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", rec.Code)
		}
	})
}

func TestInstancesUpdate(t *testing.T) {
	t.Parallel()

	t.Run("rename and edit fields", func(t *testing.T) {
		repo := newTestInventory(t)
		r := instancesRouter(t, repo, &fakeRedis{})
		id, err := repo.Create(context.Background(), inventory.Instance{
			Name:     "before",
			Topology: inventory.TopologyStandalone,
			Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
			Tags:     []string{"prod"},
		}, inventory.Credentials{Password: "kept"})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}

		payload := `{"name":"after","addr":"10.0.0.9:6390","db":3,"tags":["staging"]}`
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPut, "/api/v1/instances/"+id, bytes.NewBufferString(payload)))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
		}
		var resp struct {
			Data instanceDTO `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.Data.Name != "after" || resp.Data.Address != "10.0.0.9:6390" {
			t.Errorf("unexpected dto: %+v", resp.Data)
		}

		// Credentials must survive the rename so operators don't have to
		// retype passwords just to fix a typo.
		_, creds, err := repo.GetByID(context.Background(), id)
		if err != nil {
			t.Fatalf("GetByID: %v", err)
		}
		if creds.Password != "kept" {
			t.Errorf("password should be preserved, got %q", creds.Password)
		}
	})

	t.Run("credentials block replaces secret", func(t *testing.T) {
		repo := newTestInventory(t)
		r := instancesRouter(t, repo, &fakeRedis{})
		id, _ := repo.Create(context.Background(), inventory.Instance{
			Name:     "rot",
			Topology: inventory.TopologyStandalone,
			Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
		}, inventory.Credentials{Password: "old"})

		payload := `{"credentials":{"username":"ops","password":"new"}}`
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPut, "/api/v1/instances/"+id, bytes.NewBufferString(payload)))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
		}
		_, creds, _ := repo.GetByID(context.Background(), id)
		if creds.Username != "ops" || creds.Password != "new" {
			t.Errorf("credentials not rotated: %+v", creds)
		}
	})

	t.Run("not found returns 404", func(t *testing.T) {
		repo := newTestInventory(t)
		r := instancesRouter(t, repo, &fakeRedis{})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPut, "/api/v1/instances/01HZZZNOPE0000000000000000",
			bytes.NewBufferString(`{"name":"x"}`)))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("duplicate name returns 409", func(t *testing.T) {
		repo := newTestInventory(t)
		r := instancesRouter(t, repo, &fakeRedis{})
		_, _ = repo.Create(context.Background(), inventory.Instance{
			Name:     "alpha",
			Topology: inventory.TopologyStandalone,
			Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
		}, inventory.Credentials{})
		beta, _ := repo.Create(context.Background(), inventory.Instance{
			Name:     "beta",
			Topology: inventory.TopologyStandalone,
			Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6380"},
		}, inventory.Credentials{})

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPut, "/api/v1/instances/"+beta,
			bytes.NewBufferString(`{"name":"alpha"}`)))
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
	})

	t.Run("empty name rejected", func(t *testing.T) {
		repo := newTestInventory(t)
		r := instancesRouter(t, repo, &fakeRedis{})
		id := mustCreate(t, repo)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodPut, "/api/v1/instances/"+id,
			bytes.NewBufferString(`{"name":""}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})
}

func TestInstancesCreateRejectsNonJSON(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	r := instancesRouter(t, repo, &fakeRedis{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/instances", bytes.NewBufferString("name=x"))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
}

// mustCreate registers a uniquely-named instance and returns its ID.
func mustCreate(t *testing.T, repo *inventory.Repository) string {
	t.Helper()
	id, err := repo.Create(context.Background(), inventory.Instance{
		Name:     "inst-" + randSuffix(t),
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("seed instance: %v", err)
	}
	return id
}

func randSuffix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		t.Fatalf("rand: %v", err)
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}
