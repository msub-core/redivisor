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
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/scheduler"
	"github.com/lee101570/redivisor/internal/store"
)

// reloadCounter is a SchedulerReloader that just counts Reload calls
// so tests can confirm the handler wired the post-write hook.
type reloadCounter struct {
	calls int32
}

func (r *reloadCounter) Reload(context.Context) error {
	atomic.AddInt32(&r.calls, 1)
	return nil
}

func (r *reloadCounter) Calls() int { return int(atomic.LoadInt32(&r.calls)) }

func newSchedulesRig(t *testing.T) (http.Handler, string, *scheduler.Repository, *reloadCounter) {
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
		Name:     "primary",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, inventory.Credentials{})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	schedRepo := scheduler.NewRepository(s.DB())
	rc := &reloadCounter{}
	h := NewSchedulesHandler(invRepo, schedRepo, rc)

	router := NewRouter(RouterConfig{
		Logger:    zerolog.Nop(),
		Health:    NewHealthHandler(),
		Schedules: h,
	})
	return router, id, schedRepo, rc
}

func TestSchedulesUpsertCreatesRowAndReloads(t *testing.T) {
	t.Parallel()
	r, id, _, rc := newSchedulesRig(t)

	body := `{"cron_expr":"*/15 * * * *","enabled":true,"triggered_by":"scheduler"}`
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/schedule",
		bytes.NewBufferString(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data scheduleDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data.CronExpr != "*/15 * * * *" || !env.Data.Enabled {
		t.Errorf("dto = %+v", env.Data)
	}
	if rc.Calls() != 1 {
		t.Errorf("Reload called %d times, want 1", rc.Calls())
	}
}

func TestSchedulesUpsertRejectsBadCron(t *testing.T) {
	t.Parallel()
	r, id, _, rc := newSchedulesRig(t)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/schedule",
		bytes.NewBufferString(`{"cron_expr":"not cron"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}
	if rc.Calls() != 0 {
		t.Errorf("Reload should not fire on validation failure, got %d calls", rc.Calls())
	}
}

func TestSchedulesUpsertRequiresCronExpr(t *testing.T) {
	t.Parallel()
	r, id, _, _ := newSchedulesRig(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/schedule",
		bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestSchedulesGetReturns404WhenAbsent(t *testing.T) {
	t.Parallel()
	r, id, _, _ := newSchedulesRig(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/schedule", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestSchedulesDeleteAndReload(t *testing.T) {
	t.Parallel()
	r, id, _, rc := newSchedulesRig(t)

	// Seed via PUT, then delete.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/schedule",
		bytes.NewBufferString(`{"cron_expr":"0 2 * * *","enabled":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("seed status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodDelete,
		"/api/v1/instances/"+id+"/schedule", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("delete status = %d", rec.Code)
	}
	// PUT + DELETE each fire Reload.
	if rc.Calls() != 2 {
		t.Errorf("Reload calls = %d, want 2", rc.Calls())
	}

	// Subsequent DELETE returns 404.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodDelete,
		"/api/v1/instances/"+id+"/schedule", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete-of-deleted status = %d, want 404", rec.Code)
	}
}

func TestSchedulesUnknownInstance(t *testing.T) {
	t.Parallel()
	r, _, _, _ := newSchedulesRig(t)
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		rec := httptest.NewRecorder()
		req := loopbackRequest(method, "/api/v1/instances/missing/schedule", nil)
		if method == http.MethodPut {
			req = loopbackRequest(method, "/api/v1/instances/missing/schedule",
				bytes.NewBufferString(`{"cron_expr":"0 0 * * *"}`))
		}
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", method, rec.Code)
		}
	}
}
