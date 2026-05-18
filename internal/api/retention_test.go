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

	"github.com/rs/zerolog"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/retention"
	"github.com/lee101570/redivisor/internal/store"
)

// recordingPreview captures the (instance, policy) the handler
// forwarded and returns a canned report.
type recordingPreview struct {
	called     int
	lastPolicy retention.Policy
	lastInst   string
	report     retention.ApplyReport
	err        error
}

func (rp *recordingPreview) fn(_ context.Context, instanceID string, policy retention.Policy) (retention.ApplyReport, error) {
	rp.called++
	rp.lastInst = instanceID
	rp.lastPolicy = policy
	return rp.report, rp.err
}

func newRetentionRig(t *testing.T) (http.Handler, string, *recordingPreview) {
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

	policies := retention.NewRepository(s.DB())
	rp := &recordingPreview{}
	router := NewRouter(RouterConfig{
		Logger:    zerolog.Nop(),
		Health:    NewHealthHandler(),
		Retention: NewRetentionHandler(invRepo, policies, rp.fn),
	})
	return router, id, rp
}

func TestRetentionUpsertAndGet(t *testing.T) {
	t.Parallel()
	r, id, _ := newRetentionRig(t)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/retention",
		bytes.NewBufferString(`{"keep_daily":7,"keep_weekly":4,"keep_monthly":12}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data policyDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data.KeepDaily != 7 || env.Data.KeepWeekly != 4 || env.Data.KeepMonthly != 12 {
		t.Errorf("upsert dto = %+v", env.Data)
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/retention", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET status = %d", rec.Code)
	}
}

func TestRetentionUpsertRejectsAllZeroPolicy(t *testing.T) {
	t.Parallel()
	r, id, _ := newRetentionRig(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/retention",
		bytes.NewBufferString(`{"keep_daily":0,"keep_weekly":0,"keep_monthly":0}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}
}

func TestRetentionUpsertRejectsEmptyBody(t *testing.T) {
	t.Parallel()
	r, id, _ := newRetentionRig(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPut,
		"/api/v1/instances/"+id+"/retention",
		bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestRetentionPreviewForwardsPolicy(t *testing.T) {
	t.Parallel()
	r, id, rp := newRetentionRig(t)

	at := time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC)
	rp.report = retention.ApplyReport{
		Considered: 3,
		Kept:       1,
		Decisions: []retention.Decision{
			{Snapshot: retention.Snapshot{ID: "keep1", CreatedAt: at}, Keep: true, Reason: "kept_daily"},
			{Snapshot: retention.Snapshot{ID: "drop1", CreatedAt: at.AddDate(0, 0, -1)}, Keep: false, Reason: "delete"},
			{Snapshot: retention.Snapshot{ID: "drop2", CreatedAt: at.AddDate(0, 0, -2)}, Keep: false, Reason: "delete"},
		},
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPost,
		"/api/v1/instances/"+id+"/retention/preview",
		bytes.NewBufferString(`{"keep_daily":1}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rp.called != 1 || rp.lastInst != id || rp.lastPolicy.KeepDaily != 1 {
		t.Errorf("preview not forwarded as expected: called=%d inst=%q policy=%+v",
			rp.called, rp.lastInst, rp.lastPolicy)
	}

	var env struct {
		Data previewDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data.Considered != 3 || env.Data.Kept != 1 || env.Data.WouldDrop != 2 ||
		len(env.Data.Decisions) != 3 {
		t.Errorf("preview dto = %+v", env.Data)
	}
}

func TestRetentionPreviewSurfacesPreviewError(t *testing.T) {
	t.Parallel()
	r, id, rp := newRetentionRig(t)
	rp.err = errors.New("simulated")

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodPost,
		"/api/v1/instances/"+id+"/retention/preview",
		bytes.NewBufferString(`{"keep_daily":1}`)))
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}
}

func TestRetentionUnknownInstance(t *testing.T) {
	t.Parallel()
	r, _, _ := newRetentionRig(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/missing/retention", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
