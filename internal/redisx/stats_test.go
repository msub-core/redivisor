package redisx

import (
	"strings"
	"testing"
)

// Note: SLOWLOG GET and INFO commandstats are not implemented by
// miniredis, so the live "real Redis" check for these two paths lives
// in the testcontainers integration suite. The parsing helpers below
// are pure functions and run here.

func TestParseCommandStatsSkipsHeadersAndZeroCallRows(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"# Commandstats",
		"",
		"cmdstat_get:calls=1234,usec=5678,usec_per_call=4.60,rejected_calls=2,failed_calls=1",
		"cmdstat_set:calls=12,usec=144,usec_per_call=12.00,rejected_calls=0,failed_calls=0",
		"cmdstat_unused:calls=0,usec=0,usec_per_call=0.00,rejected_calls=0,failed_calls=0",
		"garbage line without prefix",
	}, "\n")

	out := parseCommandStats(raw)
	if len(out) != 2 {
		t.Fatalf("expected 2 rows (zero-call should be filtered), got %d: %+v", len(out), out)
	}
	byCmd := map[string]CommandStat{}
	for _, s := range out {
		byCmd[s.Command] = s
	}
	if g := byCmd["get"]; g.Calls != 1234 || g.UsecTotal != 5678 || g.UsecPerCall != 4.6 ||
		g.RejectedCalls != 2 || g.FailedCalls != 1 {
		t.Errorf("get row = %+v", g)
	}
	if s := byCmd["set"]; s.Calls != 12 || s.UsecTotal != 144 {
		t.Errorf("set row = %+v", s)
	}
}

func TestParseCommandStatsTolerantOfMalformed(t *testing.T) {
	t.Parallel()
	raw := "cmdstat_ping:calls=99,usec=,usec_per_call=bogus,failed_calls=4"
	out := parseCommandStats(raw)
	if len(out) != 1 {
		t.Fatalf("expected 1 row, got %d", len(out))
	}
	got := out[0]
	if got.Command != "ping" || got.Calls != 99 || got.FailedCalls != 4 {
		t.Errorf("ping row = %+v", got)
	}
	if got.UsecTotal != 0 || got.UsecPerCall != 0 {
		t.Errorf("malformed numeric should fall through to 0: %+v", got)
	}
}

func TestParseCommandStatsEmpty(t *testing.T) {
	t.Parallel()
	if got := parseCommandStats(""); len(got) != 0 {
		t.Errorf("expected empty result for empty input, got %+v", got)
	}
	if got := parseCommandStats("# Header only\n"); len(got) != 0 {
		t.Errorf("expected empty result for header-only input, got %+v", got)
	}
}
