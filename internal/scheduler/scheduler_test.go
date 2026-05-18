package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// fakeRunner records every Run call so tests can wait on the
// scheduler to fire and assert on the forwarded args.
type fakeRunner struct {
	mu     sync.Mutex
	calls  []string // instanceIDs in call order
	count  int32
	errFor func(instanceID string) error
}

func (f *fakeRunner) Run(_ context.Context, instanceID string, _ RunOptions) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, instanceID)
	f.mu.Unlock()
	atomic.AddInt32(&f.count, 1)
	if f.errFor != nil {
		return "", f.errFor(instanceID)
	}
	return "run-" + instanceID, nil
}

func (f *fakeRunner) Count() int { return int(atomic.LoadInt32(&f.count)) }

// waitFor polls cond until it returns true or deadline passes. Used
// instead of time.Sleep so tests stay deterministic even on slow CI
// runners.
func waitFor(t *testing.T, deadline time.Duration, cond func() bool) {
	t.Helper()
	end := time.Now().Add(deadline)
	for time.Now().Before(end) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", deadline)
}

func TestSchedulerFiresLoadedEntries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, instanceID := newTestStore(t)
	repo := NewRepository(s.DB())

	// "* * * * * *" is 6-field (with seconds), which the Standard
	// parser rejects. Use the 1-minute granularity that cron gives
	// us — but bypass the wait by injecting a hand-crafted cron
	// expression that fires every minute. For test speed we instead
	// use the cron library's @every directive which IS supported by
	// the Standard parser via the descriptor branch.
	_, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "@every 100ms",
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("seed schedule: %v", err)
	}

	runner := &fakeRunner{}
	sched := New(Config{
		Repo:     repo,
		Runner:   runner,
		Logger:   zerolog.Nop(),
		Location: time.UTC,
	})
	if err := sched.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		sched.Stop(stopCtx)
	})

	waitFor(t, 3*time.Second, func() bool { return runner.Count() >= 2 })

	runner.mu.Lock()
	defer runner.mu.Unlock()
	for _, id := range runner.calls {
		if id != instanceID {
			t.Errorf("scheduler fired for %q, expected %q", id, instanceID)
		}
	}
}

func TestSchedulerSkipsDisabledRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, instanceID := newTestStore(t)
	repo := NewRepository(s.DB())

	if _, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "@every 50ms",
		Enabled:    false, // disabled — must not fire
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	runner := &fakeRunner{}
	sched := New(Config{Repo: repo, Runner: runner, Logger: zerolog.Nop(), Location: time.UTC})
	if err := sched.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		sched.Stop(stopCtx)
	})

	// Wait long enough that the cron WOULD have fired if it were
	// enabled, then assert nothing happened.
	time.Sleep(300 * time.Millisecond)
	if runner.Count() != 0 {
		t.Errorf("disabled schedule fired %d times", runner.Count())
	}
}

func TestSchedulerRecordsFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, instanceID := newTestStore(t)
	repo := NewRepository(s.DB())

	sch, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "@every 100ms",
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	runner := &fakeRunner{
		errFor: func(string) error { return errors.New("simulated backup failure") },
	}
	sched := New(Config{Repo: repo, Runner: runner, Logger: zerolog.Nop(), Location: time.UTC})
	if err := sched.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		sched.Stop(stopCtx)
	})

	waitFor(t, 2*time.Second, func() bool { return runner.Count() >= 1 })

	// Give the record-run goroutine a moment to land (it runs in
	// the same goroutine as runOne after the runner returns).
	waitFor(t, 1*time.Second, func() bool {
		got, _ := repo.GetByInstance(ctx, instanceID)
		return got != nil && got.LastRunStatus == "failed"
	})
	got, _ := repo.GetByInstance(ctx, instanceID)
	if got.LastRunError != "simulated backup failure" {
		t.Errorf("LastRunError = %q", got.LastRunError)
	}
	_ = sch
}

func TestSchedulerReloadRemovesDeletedEntries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, instanceID := newTestStore(t)
	repo := NewRepository(s.DB())

	if _, err := repo.Upsert(ctx, UpsertInput{
		InstanceID: instanceID,
		CronExpr:   "@every 50ms",
		Enabled:    true,
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	runner := &fakeRunner{}
	sched := New(Config{Repo: repo, Runner: runner, Logger: zerolog.Nop(), Location: time.UTC})
	if err := sched.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		sched.Stop(stopCtx)
	})

	waitFor(t, 2*time.Second, func() bool { return runner.Count() >= 1 })

	// Delete the row and reload — the previously running entry must
	// disappear from the scheduler, after which no further calls
	// should land.
	if err := repo.DeleteByInstance(ctx, instanceID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := sched.Reload(ctx); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(sched.Entries()) != 0 {
		t.Errorf("entries after reload: %d", len(sched.Entries()))
	}
	countAfterReload := runner.Count()
	time.Sleep(200 * time.Millisecond)
	if runner.Count() != countAfterReload {
		t.Errorf("scheduler kept firing after delete+reload: was %d, now %d",
			countAfterReload, runner.Count())
	}
}
