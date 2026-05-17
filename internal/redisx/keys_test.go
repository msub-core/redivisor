package redisx

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lee101570/redivisor/internal/inventory"
)

// connectMini is a small helper used by the keys-related tests. It
// spins up a miniredis, connects redivisor's standaloneClient at the
// matching address, and registers cleanup hooks.
func connectMini(t *testing.T) Client {
	t.Helper()
	mr := newMiniRedis(t)
	inst := inventory.Instance{
		Name:     "keys-test",
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: mr.Addr()},
	}
	c, err := Connect(context.Background(), inst, inventory.Credentials{}, DialOptions{})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestScanWalksKeyspace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := connectMini(t)

	// Seed a few keys with a shared prefix and one outlier.
	for _, k := range []string{"a:1", "a:2", "a:3", "b:1"} {
		if err := setString(ctx, c, k, "v"); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// MATCH narrows; cursor walks until 0.
	seen := map[string]bool{}
	var cursor uint64
	for {
		page, err := c.Scan(ctx, cursor, "a:*", 10)
		if err != nil {
			t.Fatalf("Scan: %v", err)
		}
		for _, k := range page.Keys {
			seen[k] = true
		}
		cursor = page.NextCursor
		if cursor == 0 {
			break
		}
	}
	for _, want := range []string{"a:1", "a:2", "a:3"} {
		if !seen[want] {
			t.Errorf("missing %q in scan results: %v", want, seen)
		}
	}
	if seen["b:1"] {
		t.Errorf("MATCH should have excluded b:1, got %v", seen)
	}
}

func TestKeyTypeAndTTL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := connectMini(t)

	if err := setString(ctx, c, "plain", "value"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := setStringEx(ctx, c, "ephemeral", "value", 5*time.Minute); err != nil {
		t.Fatalf("seed ephemeral: %v", err)
	}

	if got, err := c.KeyType(ctx, "plain"); err != nil || got != "string" {
		t.Errorf("KeyType(plain) = %q, %v", got, err)
	}
	if got, err := c.KeyType(ctx, "does-not-exist"); err != nil || got != "none" {
		t.Errorf("KeyType(missing) = %q, %v", got, err)
	}

	if d, err := c.KeyTTL(ctx, "plain"); err != nil || d >= 0 {
		// go-redis returns -1ns for keys without TTL.
		t.Errorf("KeyTTL(plain) = %s, %v (want negative)", d, err)
	}
	if d, err := c.KeyTTL(ctx, "ephemeral"); err != nil || d <= 0 {
		t.Errorf("KeyTTL(ephemeral) = %s, %v (want positive)", d, err)
	}
}

func TestPreviewKeyVariants(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := connectMini(t)

	// Plain string.
	if err := setString(ctx, c, "str", "hello-world"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	pv, err := c.PreviewKey(ctx, "str", "string", 0)
	if err != nil {
		t.Fatalf("PreviewKey(string): %v", err)
	}
	if pv.Kind != "string" || pv.Length != 11 || len(pv.Elements) != 1 ||
		pv.Elements[0].Value != "hello-world" {
		t.Errorf("string preview = %+v", pv)
	}

	// List.
	if err := pushList(ctx, c, "lst", []string{"a", "b", "c"}); err != nil {
		t.Fatalf("seed list: %v", err)
	}
	pv, err = c.PreviewKey(ctx, "lst", "list", 2)
	if err != nil {
		t.Fatalf("PreviewKey(list): %v", err)
	}
	if pv.Length != 3 || len(pv.Elements) != 2 || !pv.Truncated {
		t.Errorf("list preview = %+v", pv)
	}

	// Hash.
	if err := hsetMany(ctx, c, "h", map[string]string{"f1": "v1", "f2": "v2"}); err != nil {
		t.Fatalf("seed hash: %v", err)
	}
	pv, err = c.PreviewKey(ctx, "h", "hash", 10)
	if err != nil {
		t.Fatalf("PreviewKey(hash): %v", err)
	}
	if pv.Length != 2 || len(pv.Elements) != 2 {
		t.Errorf("hash preview = %+v", pv)
	}
	for _, el := range pv.Elements {
		if el.Field == "" || el.Value == "" {
			t.Errorf("hash element should carry field+value: %+v", el)
		}
	}

	// Missing key: returns kind=none, no error.
	pv, err = c.PreviewKey(ctx, "missing", "none", 0)
	if err != nil {
		t.Fatalf("PreviewKey(none): %v", err)
	}
	if pv.Kind != "none" {
		t.Errorf("expected kind=none, got %q", pv.Kind)
	}
}

func TestClipStringHonoursUTF8(t *testing.T) {
	t.Parallel()
	// 한 (3 bytes in UTF-8) repeated. Clipping at a byte boundary that
	// falls inside a rune must walk back, not produce mojibake.
	in := strings.Repeat("한", 10) // 30 bytes
	out := clipString(in, 10)
	// Must end at the boundary before byte 10 → 9 bytes = 3 chars.
	if !strings.HasSuffix(out, "…") {
		t.Errorf("expected ellipsis on truncation, got %q", out)
	}
	for i := 0; i < len(out)-len("…"); i++ {
		// All bytes before the ellipsis should still be valid UTF-8
		// continuations of complete runes; the simplest check is that
		// the prefix is a valid prefix of the input.
		if i < len(in) && out[i] != in[i] {
			t.Errorf("byte %d differs: out=%x in=%x", i, out[i], in[i])
		}
	}
}

// --- tiny helpers that lean on the underlying go-redis client so the
// tests don't have to re-implement key seeding. They live in the test
// file because the production interface deliberately stays minimal.

func setString(ctx context.Context, c Client, key, value string) error {
	return c.(*standaloneClient).rdb.Set(ctx, key, value, 0).Err()
}

func setStringEx(ctx context.Context, c Client, key, value string, ttl time.Duration) error {
	return c.(*standaloneClient).rdb.Set(ctx, key, value, ttl).Err()
}

func pushList(ctx context.Context, c Client, key string, values []string) error {
	args := make([]any, 0, len(values))
	for _, v := range values {
		args = append(args, v)
	}
	return c.(*standaloneClient).rdb.RPush(ctx, key, args...).Err()
}

func hsetMany(ctx context.Context, c Client, key string, fields map[string]string) error {
	args := make([]any, 0, 2*len(fields))
	for f, v := range fields {
		args = append(args, f, v)
	}
	return c.(*standaloneClient).rdb.HSet(ctx, key, args...).Err()
}
