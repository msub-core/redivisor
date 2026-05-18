package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
)

// statsFakeRedis serves canned commandstats/slowlog and records what
// the handler asked for. The other Client methods are stubbed.
type statsFakeRedis struct {
	stats       []redisx.CommandStat
	slow        []redisx.SlowLogEntry
	statsErr    error
	slowErr     error
	lastSlowArg int64
}

func (f *statsFakeRedis) Ping(context.Context) (string, error) { return "PONG", nil }
func (f *statsFakeRedis) Info(context.Context, ...string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *statsFakeRedis) ConfigGet(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (f *statsFakeRedis) BgSave(context.Context) (string, error)      { return "OK", nil }
func (f *statsFakeRedis) LastSave(context.Context) (time.Time, error) { return time.Time{}, nil }
func (f *statsFakeRedis) DumpRDB(context.Context) (redisx.RDBStream, error) {
	return nil, errors.New("unused")
}
func (f *statsFakeRedis) Scan(context.Context, uint64, string, int64) (redisx.ScanPage, error) {
	return redisx.ScanPage{}, nil
}
func (f *statsFakeRedis) KeyType(context.Context, string) (string, error)       { return "none", nil }
func (f *statsFakeRedis) KeyTTL(context.Context, string) (time.Duration, error) { return 0, nil }
func (f *statsFakeRedis) PreviewKey(context.Context, string, string, int) (redisx.KeyPreview, error) {
	return redisx.KeyPreview{}, nil
}
func (f *statsFakeRedis) Close() error { return nil }

func (f *statsFakeRedis) CommandStats(context.Context) ([]redisx.CommandStat, error) {
	return f.stats, f.statsErr
}
func (f *statsFakeRedis) SlowLog(_ context.Context, count int64) ([]redisx.SlowLogEntry, error) {
	f.lastSlowArg = count
	return f.slow, f.slowErr
}

var _ redisx.Client = (*statsFakeRedis)(nil)

func statsRouter(t *testing.T, repo *inventory.Repository, fake *statsFakeRedis) http.Handler {
	t.Helper()
	conn := ConnectorFunc(func(context.Context, inventory.Instance, inventory.Credentials) (redisx.Client, error) {
		return fake, nil
	})
	return NewRouter(RouterConfig{
		Logger: zerolog.Nop(),
		Health: NewHealthHandler(),
		Stats:  NewStatsHandler(repo, conn),
	})
}

func TestCommandStatsHandlerSerialisesRows(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)
	fake := &statsFakeRedis{stats: []redisx.CommandStat{
		{Command: "get", Calls: 100, UsecTotal: 500, UsecPerCall: 5.0, FailedCalls: 2},
		{Command: "set", Calls: 25, UsecTotal: 300, UsecPerCall: 12.0},
	}}
	r := statsRouter(t, repo, fake)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/commandstats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	var env struct {
		Data []commandStatDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Data) != 2 || env.Data[0].Command != "get" || env.Data[0].FailedCalls != 2 {
		t.Errorf("commandstats DTO mismatch: %+v", env.Data)
	}
}

func TestSlowLogHandlerClampsCountAndFlattensEntries(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)

	at := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	fake := &statsFakeRedis{slow: []redisx.SlowLogEntry{
		{
			ID:         42,
			At:         at,
			Duration:   3 * time.Millisecond,
			Command:    "KEYS",
			Args:       []string{"*"},
			ClientAddr: "10.0.0.5:51234",
		},
	}}
	r := statsRouter(t, repo, fake)

	// Count above cap should be clamped server-side.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/slowlog?count=10000", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if fake.lastSlowArg != slowLogMaxCount {
		t.Errorf("count clamp: forwarded %d, want %d", fake.lastSlowArg, slowLogMaxCount)
	}

	var env struct {
		Data []slowLogDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Data) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(env.Data))
	}
	e := env.Data[0]
	if e.ID != 42 || e.Command != "KEYS" || e.DurationMicros != 3000 ||
		e.AtUnixMillis != at.UnixMilli() || e.ClientAddr != "10.0.0.5:51234" {
		t.Errorf("slowlog DTO mismatch: %+v", e)
	}
}

func TestSlowLogRejectsBadCount(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	id := seedInstance(t, repo)
	fake := &statsFakeRedis{}
	r := statsRouter(t, repo, fake)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
		"/api/v1/instances/"+id+"/slowlog?count=-1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestStatsUnknownInstance(t *testing.T) {
	t.Parallel()
	repo := newTestInventory(t)
	fake := &statsFakeRedis{}
	r := statsRouter(t, repo, fake)

	for _, p := range []string{"/commandstats", "/slowlog"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, loopbackRequest(http.MethodGet,
			"/api/v1/instances/missing"+p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", p, rec.Code)
		}
	}
}
