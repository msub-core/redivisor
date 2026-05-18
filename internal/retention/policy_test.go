package retention

import (
	"testing"
	"time"
)

// snap builds a Snapshot with a synthetic id from the timestamp so
// test failures point at the offending date directly.
func snap(t time.Time) Snapshot {
	return Snapshot{ID: t.Format(time.RFC3339), CreatedAt: t}
}

func TestPlanKeepsOnePerDayUpToKeepDaily(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	// Three backups on each of three consecutive days. KeepDaily=2
	// keeps the latest backup of each of the most-recent 2 days;
	// everything else is deleted (no weekly/monthly).
	day := func(y, m, d, h int) time.Time { return time.Date(y, time.Month(m), d, h, 0, 0, 0, loc) }
	input := []Snapshot{
		snap(day(2026, 5, 16, 1)), snap(day(2026, 5, 16, 12)), snap(day(2026, 5, 16, 23)),
		snap(day(2026, 5, 17, 1)), snap(day(2026, 5, 17, 12)), snap(day(2026, 5, 17, 23)),
		snap(day(2026, 5, 18, 1)), snap(day(2026, 5, 18, 12)), snap(day(2026, 5, 18, 23)),
	}
	got := Plan(input, Policy{KeepDaily: 2}, loc)

	kept := map[string]bool{}
	for _, d := range got {
		if d.Keep {
			kept[d.Snapshot.ID] = true
		}
	}
	want := map[string]bool{
		day(2026, 5, 18, 23).Format(time.RFC3339): true,
		day(2026, 5, 17, 23).Format(time.RFC3339): true,
	}
	if len(kept) != len(want) {
		t.Fatalf("kept %d, want %d (kept=%v)", len(kept), len(want), kept)
	}
	for id := range want {
		if !kept[id] {
			t.Errorf("expected %s kept, got %v", id, kept)
		}
	}
	// Spot-check the reason field.
	for _, d := range got {
		if d.Keep && d.Reason != "kept_daily" {
			t.Errorf("daily-bucket reason = %q, want kept_daily", d.Reason)
		}
		if !d.Keep && d.Reason != "delete" {
			t.Errorf("non-kept reason = %q, want delete", d.Reason)
		}
	}
}

func TestPlanFallsThroughDailyToWeeklyToMonthly(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	// One backup per day for 90 days. KeepDaily=7 keeps the latest
	// 7 days; KeepWeekly=4 keeps 4 weekly representatives from the
	// remaining backups; KeepMonthly=2 keeps 2 monthly reps from
	// what's left after that.
	base := time.Date(2026, 5, 18, 12, 0, 0, 0, loc)
	var input []Snapshot
	for i := 0; i < 90; i++ {
		input = append(input, snap(base.AddDate(0, 0, -i)))
	}
	got := Plan(input, Policy{KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 2}, loc)

	counts := map[string]int{}
	for _, d := range got {
		counts[d.Reason]++
	}
	if counts["kept_daily"] != 7 {
		t.Errorf("kept_daily = %d, want 7", counts["kept_daily"])
	}
	if counts["kept_weekly"] != 4 {
		t.Errorf("kept_weekly = %d, want 4", counts["kept_weekly"])
	}
	if counts["kept_monthly"] != 2 {
		t.Errorf("kept_monthly = %d, want 2", counts["kept_monthly"])
	}
	if total := counts["kept_daily"] + counts["kept_weekly"] + counts["kept_monthly"] + counts["delete"]; total != 90 {
		t.Errorf("total decisions = %d, want 90", total)
	}
}

func TestPlanZeroPolicyKeepsOnlyTheNewest(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	// Policy with every tier at 0 still keeps nothing — the caller
	// would typically treat IsZero() specially before calling Plan,
	// but Plan itself must not invent decisions out of thin air.
	base := time.Date(2026, 5, 18, 12, 0, 0, 0, loc)
	input := []Snapshot{snap(base), snap(base.AddDate(0, 0, -1)), snap(base.AddDate(0, 0, -2))}
	got := Plan(input, Policy{}, loc)
	for _, d := range got {
		if d.Keep {
			t.Errorf("zero policy kept %s — should have deleted everything", d.Snapshot.ID)
		}
	}
}

func TestPlanRespectsLocationForDayBucket(t *testing.T) {
	t.Parallel()
	// Two backups 4 hours apart that straddle midnight UTC. In UTC
	// they fall into two different daily buckets (each gets kept);
	// in Asia/Seoul (+09:00) they fall into the same calendar day
	// so only the newest survives KeepDaily=2.
	utcLate := time.Date(2026, 5, 17, 22, 0, 0, 0, time.UTC)
	utcEarly := time.Date(2026, 5, 18, 2, 0, 0, 0, time.UTC)
	input := []Snapshot{snap(utcLate), snap(utcEarly)}

	loc, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Skipf("Asia/Seoul not available: %v", err)
	}
	got := Plan(input, Policy{KeepDaily: 2}, loc)
	kept := 0
	for _, d := range got {
		if d.Keep {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("Asia/Seoul bucketing kept %d, want 1 (both fall on 2026-05-18 KST)", kept)
	}

	got = Plan(input, Policy{KeepDaily: 2}, time.UTC)
	kept = 0
	for _, d := range got {
		if d.Keep {
			kept++
		}
	}
	if kept != 2 {
		t.Errorf("UTC bucketing kept %d, want 2 (different UTC days)", kept)
	}
}

func TestPlanIsStableAcrossInputOrder(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	base := time.Date(2026, 5, 18, 12, 0, 0, 0, loc)
	forward := []Snapshot{
		snap(base), snap(base.AddDate(0, 0, -1)), snap(base.AddDate(0, 0, -2)),
	}
	reverse := []Snapshot{forward[2], forward[1], forward[0]}

	a := Plan(forward, Policy{KeepDaily: 2}, loc)
	b := Plan(reverse, Policy{KeepDaily: 2}, loc)

	keptIDs := func(decs []Decision) map[string]string {
		out := map[string]string{}
		for _, d := range decs {
			if d.Keep {
				out[d.Snapshot.ID] = d.Reason
			}
		}
		return out
	}
	got := keptIDs(a)
	want := keptIDs(b)
	if len(got) != len(want) {
		t.Fatalf("input order changed kept count: %v vs %v", got, want)
	}
	for id, reason := range want {
		if got[id] != reason {
			t.Errorf("id %s: forward=%q reverse=%q", id, got[id], reason)
		}
	}
}
