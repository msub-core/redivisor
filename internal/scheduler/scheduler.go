package scheduler

import (
	"context"
	"sync"
	"time"

	cron "github.com/robfig/cron/v3"
	"github.com/rs/zerolog"
)

// Runner is the small slice of backup.Engine the scheduler depends on.
// Keeping the interface here (instead of importing backup) avoids an
// import cycle: backup → scheduler is the natural direction, since the
// scheduler is a *consumer* of engine.Run.
type Runner interface {
	Run(ctx context.Context, instanceID string, opts RunOptions) (string, error)
}

// RunOptions mirrors the small slice of backup.RunOptions we actually
// set. Spelled out here so the scheduler package doesn't drag the
// whole backup package into its callers — the serve wiring adapts.
type RunOptions struct {
	TriggeredBy string
}

// Scheduler drives backup.Engine on cron ticks. It owns a single
// robfig/cron.Cron instance and maintains a map from schedule id to
// the cron entry so Reload can hot-swap entries without restarting
// the whole engine.
type Scheduler struct {
	repo   *Repository
	runner Runner
	cron   *cron.Cron
	log    zerolog.Logger

	// jobTimeout caps how long one scheduled run is allowed to take
	// before its context is cancelled. Without this, a hung Redis on
	// one instance could pin a cron worker forever and block every
	// other schedule from firing once the worker pool is exhausted.
	jobTimeout time.Duration

	mu   sync.Mutex
	jobs map[string]cron.EntryID // schedule.ID → cron entry id
}

// Config wires the scheduler.
type Config struct {
	Repo       *Repository
	Runner     Runner
	Logger     zerolog.Logger
	JobTimeout time.Duration
	// Location sets the timezone every cron expression is evaluated
	// in. Operators usually expect schedules to fire in the server's
	// local time; pass time.UTC if you'd rather everything be UTC.
	Location *time.Location
}

// New constructs a Scheduler. Call Start to begin firing jobs.
func New(cfg Config) *Scheduler {
	if cfg.JobTimeout <= 0 {
		// Big enough that real backups of multi-GB instances finish,
		// small enough that a hung Redis surfaces within a sensible
		// window rather than blocking the schedule forever.
		cfg.JobTimeout = 30 * time.Minute
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	c := cron.New(
		cron.WithLocation(cfg.Location),
		// chain-protect against overlap: if a previous tick is still
		// running, drop the new one rather than queueing it up. For
		// backups, "skip" is almost always the right behaviour — a
		// queued duplicate would just pile on the source.
		cron.WithChain(
			cron.SkipIfStillRunning(cronLogger{cfg.Logger}),
			cron.Recover(cronLogger{cfg.Logger}),
		),
	)
	return &Scheduler{
		repo:       cfg.Repo,
		runner:     cfg.Runner,
		cron:       c,
		log:        cfg.Logger,
		jobTimeout: cfg.JobTimeout,
		jobs:       make(map[string]cron.EntryID),
	}
}

// Start loads every schedule from the repository and starts the cron
// loop. Safe to call once. Stop unblocks Start's goroutines on
// shutdown.
func (s *Scheduler) Start(ctx context.Context) error {
	if err := s.Reload(ctx); err != nil {
		return err
	}
	s.cron.Start()
	s.log.Info().Int("schedules", len(s.jobs)).Msg("scheduler started")
	return nil
}

// Stop blocks until every in-flight job finishes (or the supplied
// context fires), then releases resources. Mirrors http.Server.Shutdown.
func (s *Scheduler) Stop(ctx context.Context) {
	stopCtx := s.cron.Stop()
	select {
	case <-stopCtx.Done():
	case <-ctx.Done():
	}
	s.log.Info().Msg("scheduler stopped")
}

// Reload re-reads every schedule from the database and rebuilds the
// cron entry set from scratch. Doing the full teardown-and-rebuild is
// less clever than diffing — it does reset each entry's next-fire
// timer — but robfig/cron offers no way to recover the original
// expression from an entry, and schedule edits are infrequent enough
// that the timer reset is academic.
func (s *Scheduler) Reload(ctx context.Context) error {
	all, err := s.repo.List(ctx)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, entryID := range s.jobs {
		s.cron.Remove(entryID)
	}
	s.jobs = make(map[string]cron.EntryID, len(all))

	for _, sch := range all {
		if !sch.Enabled {
			continue
		}
		sch := sch // capture per iteration
		entryID, err := s.cron.AddFunc(sch.CronExpr, func() {
			s.runOne(sch)
		})
		if err != nil {
			// Validation should have caught this on write, but log
			// loudly so a bad row doesn't silently disable a schedule.
			s.log.Error().Err(err).
				Str("schedule_id", sch.ID).Str("cron", sch.CronExpr).
				Msg("scheduler: refusing to load malformed cron expression")
			continue
		}
		s.jobs[sch.ID] = entryID
	}
	return nil
}

// Entries returns a snapshot of the current cron entries — useful for
// the API to render "next fire" timestamps without exposing the cron
// package outside the scheduler.
type EntryInfo struct {
	ScheduleID string
	Next       time.Time
	Prev       time.Time
}

// Entries returns one EntryInfo per loaded schedule. Snapshots are
// taken with the cron lock held so a concurrent Reload doesn't see
// half a transition.
func (s *Scheduler) Entries() []EntryInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]EntryInfo, 0, len(s.jobs))
	for id, entryID := range s.jobs {
		e := s.cron.Entry(entryID)
		out = append(out, EntryInfo{
			ScheduleID: id,
			Next:       e.Next,
			Prev:       e.Prev,
		})
	}
	return out
}

// NextFireFor returns the next fire time of the schedule with the
// given id, or zero time if it isn't loaded (disabled or unknown).
func (s *Scheduler) NextFireFor(scheduleID string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	entryID, ok := s.jobs[scheduleID]
	if !ok {
		return time.Time{}
	}
	return s.cron.Entry(entryID).Next
}

// runOne is the per-tick handler. It runs the backup with a bounded
// context, records the outcome on the schedule row, and recovers
// from panics (cron.Recover wraps us, but defensive logging here gives
// us scheduler context the recover layer doesn't have).
func (s *Scheduler) runOne(sch Schedule) {
	ctx, cancel := context.WithTimeout(context.Background(), s.jobTimeout)
	defer cancel()

	trig := sch.TriggeredBy
	if trig == "" {
		trig = "scheduler"
	}
	s.log.Info().Str("schedule_id", sch.ID).Str("instance_id", sch.InstanceID).
		Str("cron", sch.CronExpr).Msg("scheduled backup starting")

	runID, runErr := s.runner.Run(ctx, sch.InstanceID, RunOptions{TriggeredBy: trig})

	// Record-run uses a fresh context — the parent may have been
	// cancelled by the timeout we just hit, and we still want the
	// failure persisted.
	recCtx, recCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s.repo.RecordRun(recCtx, sch.ID, runErr); err != nil {
		s.log.Warn().Err(err).Str("schedule_id", sch.ID).Msg("scheduler: failed to record run")
	}
	recCancel()

	if runErr != nil {
		s.log.Warn().Err(runErr).
			Str("schedule_id", sch.ID).Str("instance_id", sch.InstanceID).
			Str("run_id", runID).
			Msg("scheduled backup failed")
		return
	}
	s.log.Info().
		Str("schedule_id", sch.ID).Str("instance_id", sch.InstanceID).
		Str("run_id", runID).
		Msg("scheduled backup completed")
}

// cronLogger adapts a zerolog.Logger to robfig/cron's Logger interface
// so the chain wrappers (SkipIfStillRunning, Recover) emit structured
// lines rather than going to the default printf logger.
type cronLogger struct{ z zerolog.Logger }

func (l cronLogger) Info(msg string, keysAndValues ...any) {
	l.z.Info().Fields(kvPairs(keysAndValues)).Msg(msg)
}

func (l cronLogger) Error(err error, msg string, keysAndValues ...any) {
	l.z.Error().Err(err).Fields(kvPairs(keysAndValues)).Msg(msg)
}

func kvPairs(kvs []any) map[string]any {
	if len(kvs) == 0 {
		return nil
	}
	out := make(map[string]any, len(kvs)/2)
	for i := 0; i+1 < len(kvs); i += 2 {
		k, ok := kvs[i].(string)
		if !ok {
			continue
		}
		out[k] = kvs[i+1]
	}
	return out
}
