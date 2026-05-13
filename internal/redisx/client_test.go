package redisx

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/lee101570/redivisor/internal/inventory"
)

func newMiniRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr := miniredis.RunT(t)
	return mr
}

func TestConnectStandalonePing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mr := newMiniRedis(t)

	inst := inventory.Instance{
		Name:     "test",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: mr.Addr()},
	}
	c, err := Connect(ctx, inst, inventory.Credentials{}, DialOptions{
		DialTimeout: 500 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	reply, err := c.Ping(ctx)
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if reply != "PONG" {
		t.Errorf("Ping reply = %q, want PONG", reply)
	}
}

func TestStandaloneAuth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mr := newMiniRedis(t)
	mr.RequireAuth("hunter2")

	inst := inventory.Instance{
		Name:     "auth-test",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: mr.Addr()},
	}

	// Without credentials: Ping should fail.
	bad, err := Connect(ctx, inst, inventory.Credentials{}, DialOptions{})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = bad.Close() })
	if _, err := bad.Ping(ctx); err == nil {
		t.Fatal("expected auth error, got nil")
	}

	// With the right password it succeeds.
	good, err := Connect(ctx, inst, inventory.Credentials{Password: "hunter2"}, DialOptions{})
	if err != nil {
		t.Fatalf("Connect (good): %v", err)
	}
	t.Cleanup(func() { _ = good.Close() })
	if reply, err := good.Ping(ctx); err != nil || reply != "PONG" {
		t.Fatalf("Ping after auth: reply=%q err=%v", reply, err)
	}
}

func TestStandaloneInfoParses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mr := newMiniRedis(t)

	inst := inventory.Instance{
		Name:     "info-test",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: mr.Addr()},
	}
	c, _ := Connect(ctx, inst, inventory.Credentials{}, DialOptions{})
	t.Cleanup(func() { _ = c.Close() })

	info, err := c.Info(ctx)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	// miniredis emits a minimal INFO that always includes connected_clients.
	// We assert on that key so the test does not depend on which sections
	// miniredis chooses to support.
	if _, ok := info["connected_clients"]; !ok {
		t.Errorf("expected connected_clients key in parsed INFO, got %v", info)
	}
}

func TestSentinelAndClusterUnsupportedYet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []inventory.Instance{
		{
			Name:     "s",
			Topology: inventory.TopologySentinel,
			Config: inventory.SentinelConfig{
				MasterName: "mymaster",
				Sentinels:  []string{"127.0.0.1:26379"},
			},
		},
		{
			Name:     "c",
			Topology: inventory.TopologyCluster,
			Config:   inventory.ClusterConfig{Seeds: []string{"127.0.0.1:6379"}},
		},
	}
	for _, inst := range cases {
		if _, err := Connect(ctx, inst, inventory.Credentials{}, DialOptions{}); !errors.Is(err, ErrTopologyNotSupported) {
			t.Errorf("%s: expected ErrTopologyNotSupported, got %v", inst.Topology, err)
		}
	}
}

func TestParseInfoIgnoresHeadersAndBlanks(t *testing.T) {
	t.Parallel()
	raw := "# Server\r\nredis_version:7.2.0\r\nuptime_in_seconds:12345\r\n\r\n# Clients\r\nconnected_clients:3\r\n"
	got := parseInfo(raw)
	want := map[string]string{
		"redis_version":     "7.2.0",
		"uptime_in_seconds": "12345",
		"connected_clients": "3",
	}
	if len(got) != len(want) {
		t.Fatalf("parsed map size = %d, want %d (%v)", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("[%s] = %q, want %q", k, got[k], v)
		}
	}
}
