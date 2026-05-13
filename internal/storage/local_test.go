package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func newLocal(t *testing.T) *Local {
	t.Helper()
	l, err := NewLocal(LocalConfig{BaseDir: t.TempDir(), FsyncOnWrite: false})
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	return l
}

func TestPutAndGetRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newLocal(t)

	body := []byte("hello redivisor\n")
	stat, err := l.Put(ctx, "redivisor/instance/2026/05/13/run.rdb", bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if stat.Size != int64(len(body)) {
		t.Errorf("Size = %d, want %d", stat.Size, len(body))
	}

	r, _, err := l.Get(ctx, "redivisor/instance/2026/05/13/run.rdb")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer r.Close()
	got, _ := io.ReadAll(r)
	if !bytes.Equal(got, body) {
		t.Fatalf("body round-trip mismatch")
	}
}

func TestPutCreatesNestedDirectories(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newLocal(t)

	_, err := l.Put(ctx, "a/b/c/file.rdb", strings.NewReader("x"), 1)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
}

func TestStatMissingReturnsErrNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newLocal(t)
	if _, err := l.Stat(ctx, "no/such/object"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newLocal(t)
	if err := l.Delete(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListUnderPrefix(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newLocal(t)

	keys := []string{
		"prefix/2026/01/a.rdb",
		"prefix/2026/02/b.rdb",
		"prefix/2026/02/c.rdb",
		"other/d.rdb",
	}
	for _, k := range keys {
		if _, err := l.Put(ctx, k, strings.NewReader("x"), 1); err != nil {
			t.Fatalf("Put %s: %v", k, err)
		}
	}

	listed, err := l.List(ctx, "prefix/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	got := keysOf(listed)
	want := []string{
		"prefix/2026/01/a.rdb",
		"prefix/2026/02/b.rdb",
		"prefix/2026/02/c.rdb",
	}
	if !equalStringSlices(got, want) {
		t.Fatalf("List() = %v, want %v", got, want)
	}

	// Prefix that points at no directory and no file: empty result.
	none, err := l.List(ctx, "does-not-exist/")
	if err != nil {
		t.Fatalf("List(missing): %v", err)
	}
	if len(none) != 0 {
		t.Errorf("expected empty list, got %v", none)
	}
}

func TestResolveKeyRejectsTraversal(t *testing.T) {
	t.Parallel()
	l := newLocal(t)

	for _, bad := range []string{
		"",
		"/abs/path",
		"..",
		"..//evil",
		"../../etc/passwd",
		"a/../../../etc/passwd",
		`a\b\c`,
	} {
		if _, err := l.resolveKey(bad); err == nil {
			t.Errorf("resolveKey(%q) should have failed", bad)
		}
	}
}

func TestPutRespectsContextCancel(t *testing.T) {
	t.Parallel()
	l := newLocal(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before Put

	_, err := l.Put(ctx, "should-not-exist", strings.NewReader("x"), 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	// Make sure the temp file was cleaned up — the parent dir is empty.
	entries, _ := filepath.Glob(filepath.Join(l.cfg.BaseDir, "*"))
	for _, e := range entries {
		if strings.Contains(e, ".tmp-") {
			t.Errorf("temp file leaked: %s", e)
		}
	}
}

func keysOf(items []Stat) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Key)
	}
	sort.Strings(out)
	return out
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
