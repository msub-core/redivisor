// Package retention implements GFS (grandfather-father-son) backup
// rotation. The Repository persists per-instance policies; Plan
// classifies a snapshot of backups against a policy into
// keep/delete buckets; Apply ties Plan to the live storage and run
// repositories so the scheduler can call it at the end of every
// successful backup.
//
// Splitting Plan out as a pure function keeps the tricky calendar
// logic deterministically testable — no clock, no I/O, just inputs
// and outputs.
package retention

import (
	"fmt"
	"sort"
	"time"
)

// Policy is the keep-count tuple. 0 in any tier means "this tier is
// disabled" — operators can opt out of weekly/monthly without losing
// dailies. With every tier at 0, every backup older than the most
// recent one gets deleted.
type Policy struct {
	KeepDaily   int
	KeepWeekly  int
	KeepMonthly int
}

// IsZero reports whether the policy keeps nothing in any tier. The
// scheduler treats an absent policy row identically to "no rotation"
// (everything kept); this method exists to distinguish that from an
// operator who has explicitly set every bucket to zero.
func (p Policy) IsZero() bool {
	return p.KeepDaily == 0 && p.KeepWeekly == 0 && p.KeepMonthly == 0
}

// Snapshot is the bit of a backup run Plan needs to make a decision.
// Defining it here (instead of importing backup.Run) keeps this
// package import-cycle-free and easier to test.
type Snapshot struct {
	ID        string
	CreatedAt time.Time
}

// Decision is the per-snapshot output. Reason carries the bucket
// classification ("kept_daily", "kept_weekly", "kept_monthly",
// "delete") so callers (UI dry-run, audit log) can explain *why*.
type Decision struct {
	Snapshot Snapshot
	Keep     bool
	Reason   string
}

// Plan classifies snapshots against the policy. The result has one
// entry per input, in the same order as the input was given (which
// itself doesn't have to be sorted — Plan sorts internally).
//
// Algorithm: walk newest-first, assigning each snapshot the first
// eligible bucket:
//   - daily: at most one keeper per calendar day (in the policy's
//     timezone), up to KeepDaily distinct days.
//   - weekly: at most one keeper per ISO week, up to KeepWeekly weeks,
//     skipping anything already daily-kept.
//   - monthly: at most one keeper per (year, month), up to
//     KeepMonthly months, skipping anything already kept.
//
// Anything that doesn't earn a bucket is marked delete. Ties within a
// bucket window go to the newest snapshot (which is what an operator
// inspecting a single day's backups would expect).
func Plan(snapshots []Snapshot, policy Policy, loc *time.Location) []Decision {
	if loc == nil {
		loc = time.UTC
	}

	// Index input order so we can hand decisions back in the same
	// order the caller supplied (handy when the caller already has
	// the rows in some specific render order).
	type indexed struct {
		snap     Snapshot
		original int
	}
	idx := make([]indexed, len(snapshots))
	for i, s := range snapshots {
		idx[i] = indexed{snap: s, original: i}
	}
	sort.Slice(idx, func(i, j int) bool {
		return idx[i].snap.CreatedAt.After(idx[j].snap.CreatedAt)
	})

	decisions := make([]Decision, len(snapshots))

	keptDays := make(map[string]bool, policy.KeepDaily)
	keptWeeks := make(map[string]bool, policy.KeepWeekly)
	keptMonths := make(map[string]bool, policy.KeepMonthly)

	for _, it := range idx {
		ts := it.snap.CreatedAt.In(loc)
		dayKey := ts.Format("2006-01-02")
		isoYear, isoWeek := ts.ISOWeek()
		weekKey := isoWeekKey(isoYear, isoWeek)
		monthKey := ts.Format("2006-01")

		decision := Decision{Snapshot: it.snap, Keep: false, Reason: "delete"}

		switch {
		case policy.KeepDaily > 0 && !keptDays[dayKey] && len(keptDays) < policy.KeepDaily:
			keptDays[dayKey] = true
			decision.Keep = true
			decision.Reason = "kept_daily"

		case policy.KeepWeekly > 0 && !keptWeeks[weekKey] && len(keptWeeks) < policy.KeepWeekly:
			keptWeeks[weekKey] = true
			decision.Keep = true
			decision.Reason = "kept_weekly"

		case policy.KeepMonthly > 0 && !keptMonths[monthKey] && len(keptMonths) < policy.KeepMonthly:
			keptMonths[monthKey] = true
			decision.Keep = true
			decision.Reason = "kept_monthly"
		}

		decisions[it.original] = decision
	}

	return decisions
}

// isoWeekKey renders an ISO-year/week pair into a sortable key. We
// can't reuse time.Format because ISO year differs from calendar year
// at year boundaries (Dec 30 2024 was in ISO week 1 of 2025) and
// "%G-W%V" isn't part of Go's Reference Time vocabulary.
func isoWeekKey(year, week int) string {
	return fmt.Sprintf("%04d-W%02d", year, week)
}
