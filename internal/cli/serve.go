package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/api"
	"github.com/lee101570/redivisor/internal/backup"
	"github.com/lee101570/redivisor/internal/obs"
	"github.com/lee101570/redivisor/internal/retention"
	"github.com/lee101570/redivisor/internal/scheduler"
	"github.com/lee101570/redivisor/internal/server"
	"github.com/lee101570/redivisor/internal/setup"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/users"
	"github.com/lee101570/redivisor/internal/webui"
)

// serveOptions captures the flags `redivisor serve` accepts.
type serveOptions struct {
	instanceOptions // dataDir, dsn, masterKeyEnv, masterKeyFile

	addr            string
	apiTokenEnv     string
	backupDir       string
	logLevel        string
	logFormat       string
	shutdownTimeout time.Duration
}

// defaultAPITokenEnv is the conventional env var for the API bearer token.
const defaultAPITokenEnv = "REDIVISOR_API_TOKEN"

// setupTokenEnv lets operators inject the first-run setup token from
// their orchestrator (docker-compose env file, k8s secret, etc.) instead
// of having to scrape it out of the server log. When set, redivisor
// trusts the value as if it had just minted it.
const setupTokenEnv = "REDIVISOR_SETUP_TOKEN"

func newServeCommand() *cobra.Command {
	o := &serveOptions{}

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the redivisor HTTP server.",
		Long: "Starts the redivisor HTTP server. The server exposes liveness/readiness " +
			"probes and the JSON API the dashboard talks to. M1 wires up /healthz, /readyz, " +
			"and /api/v1/version; the inventory and backup REST endpoints follow shortly.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd, o)
		},
	}

	cmd.Flags().StringVar(&o.addr, "addr", ":8080", "Address to listen on (host:port).")
	cmd.Flags().StringVar(&o.apiTokenEnv, "api-token-env", defaultAPITokenEnv,
		"Environment variable holding the API bearer token. When the variable is "+
			"unset or empty, the API only accepts loopback clients.")
	cmd.Flags().StringVar(&o.backupDir, "backup-dir", defaultBackupDir(),
		"Base directory for local backup artifacts.")
	cmd.Flags().StringVar(&o.dataDir, "data-dir", defaultDataDir(),
		"Directory holding the redivisor metadata database.")
	cmd.Flags().StringVar(&o.dsn, "dsn", "",
		"Override the metadata DSN. When set, --data-dir is ignored.")
	cmd.Flags().StringVar(&o.masterKeyEnv, "master-key-env", defaultMasterKeyEnv,
		"Environment variable holding the base64-encoded 32-byte master key.")
	cmd.Flags().StringVar(&o.masterKeyFile, "master-key-file", "",
		"Path to a file with the base64-encoded 32-byte master key. Overrides --master-key-env when set.")
	cmd.Flags().StringVar(&o.logLevel, "log-level", "info",
		"Log level: trace, debug, info, warn, error.")
	cmd.Flags().StringVar(&o.logFormat, "log-format", "json",
		"Log format: json (production) or console (development).")
	cmd.Flags().DurationVar(&o.shutdownTimeout, "shutdown-timeout", 15*time.Second,
		"Maximum time to wait for in-flight requests during graceful shutdown.")

	return cmd
}

func runServe(cmd *cobra.Command, o *serveOptions) error {
	cmd.SilenceUsage = true

	// SIGINT/SIGTERM → cancellation. signal.NotifyContext re-establishes
	// the default handlers after one signal, so a second Ctrl-C still
	// kills the process if shutdown hangs.
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := obs.New(obs.Config{
		Level:  o.logLevel,
		Format: obs.Format(o.logFormat),
		Out:    cmd.ErrOrStderr(),
	})

	// Surface unwritable data/backup dirs as a friendly startup error
	// rather than waiting for SQLite or the storage adapter to produce
	// a cryptic open-file message — the most common deployment trip-up
	// is /var/lib/redivisor being owned by root while redivisor runs
	// as a less-privileged user.
	if o.dsn == "" {
		if err := ensureWritableDir("--data-dir", o.dataDir); err != nil {
			return err
		}
	}
	if err := ensureWritableDir("--backup-dir", o.backupDir); err != nil {
		return err
	}

	// Bring the metadata DB up. The cipher is loaded too, but kept
	// for later wiring — once the REST API for inventory lands it
	// will travel through the request scope.
	openCtx, openCancel := context.WithTimeout(ctx, 30*time.Second)
	repo, store, err := openInventory(openCtx, &o.instanceOptions)
	openCancel()
	if err != nil {
		return err
	}
	defer store.Close()

	logger.Info().
		Str("dsn", dsnSummary(o)).
		Str("driver", string(store.Driver())).
		Msg("metadata store ready")

	// Resolve the API token. An empty value puts the API into
	// loopback-only mode; we log which mode is active so operators are
	// never surprised by a 403. The warning escalates to "this is
	// almost certainly a mistake" when the operator explicitly pointed
	// --api-token-env at a non-default variable but that variable is
	// blank — i.e. they intended bearer mode and silently lost it.
	apiToken := os.Getenv(o.apiTokenEnv)
	switch {
	case apiToken != "":
		logger.Info().Msg("API token configured — bearer auth enforced")
	case o.apiTokenEnv != defaultAPITokenEnv:
		logger.Warn().
			Str("env", o.apiTokenEnv).
			Msgf("API token env %q is empty — bearer mode NOT enabled. "+
				"Either export %s=<token> or omit --api-token-env to fall back to loopback-only.",
				o.apiTokenEnv, o.apiTokenEnv)
	default:
		logger.Warn().
			Str("env", o.apiTokenEnv).
			Msgf("API token not set (%s is empty) — API is restricted to loopback clients. "+
				"Set %s=<random-token> to enable remote bearer auth.",
				o.apiTokenEnv, o.apiTokenEnv)
	}

	// Backup wiring: local storage adapter + run repository + engine.
	localStorage, err := storage.NewLocal(storage.LocalConfig{
		BaseDir:      o.backupDir,
		FsyncOnWrite: true,
	})
	if err != nil {
		return fmt.Errorf("serve: local storage: %w", err)
	}
	backupRuns := backup.NewRepository(store.DB())
	retentionRepo := retention.NewRepository(store.DB())
	retentionAdapter := retentionAdapter{
		runs:     backupRuns,
		storage:  localStorage,
		logger:   logger,
		policies: retentionRepo,
	}
	backupEngine, err := backup.NewEngine(backup.EngineConfig{
		Inventory:     repo,
		Runs:          backupRuns,
		Storage:       localStorage,
		RetentionHook: retentionAdapter,
	})
	if err != nil {
		return fmt.Errorf("serve: backup engine: %w", err)
	}

	// Bootstrap: make sure the first-run wizard can authenticate. The
	// rules:
	//   - REDIVISOR_SETUP_TOKEN set → trust that value, log nothing
	//     sensitive (the operator already has it).
	//   - Otherwise mint a random token on first boot and log it so the
	//     operator can paste it into the wizard.
	//   - Loopback callers are exempt from the token check entirely
	//     (handled in the setup HTTP layer); this still runs so a token
	//     exists as a fallback for non-loopback access.
	usersRepo := users.NewRepository(store.DB())
	sessionsRepo := users.NewSessionRepository(store.DB())
	setupSvc := setup.NewService(store.DB(), usersRepo)
	authAPI := api.NewAuthHandler(usersRepo, sessionsRepo)
	envSetupToken := os.Getenv(setupTokenEnv)
	bootstrapCtx, bootstrapCancel := context.WithTimeout(ctx, 5*time.Second)
	token, created, err := setupSvc.EnsureToken(bootstrapCtx, envSetupToken)
	bootstrapCancel()
	if err != nil {
		return fmt.Errorf("serve: bootstrap: %w", err)
	}
	switch {
	case envSetupToken != "":
		logger.Info().
			Str("env", setupTokenEnv).
			Msg("setup token loaded from environment — loopback callers are also exempt")
	case created:
		logger.Warn().
			Str("token", token).
			Msg("first run detected — paste this setup token into the dashboard at /setup, " +
				"or open the wizard from localhost to skip it")
	}

	// Scheduler: persisted cron schedules per instance, replayed on
	// startup and reloaded on every API write. The runner adapter
	// just translates the scheduler's tiny RunOptions into the
	// backup engine's full RunOptions.
	scheduleRepo := scheduler.NewRepository(store.DB())
	scheduleRunner := schedulerRunner{engine: backupEngine}
	sched := scheduler.New(scheduler.Config{
		Repo:   scheduleRepo,
		Runner: scheduleRunner,
		Logger: logger,
	})
	startSchedCtx, startSchedCancel := context.WithTimeout(ctx, 5*time.Second)
	if err := sched.Start(startSchedCtx); err != nil {
		startSchedCancel()
		return fmt.Errorf("serve: scheduler: %w", err)
	}
	startSchedCancel()
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), o.shutdownTimeout)
		sched.Stop(stopCtx)
		stopCancel()
	}()

	// Build the HTTP layer.
	health := api.NewHealthHandler()
	health.AddChecker("metadata", store)
	// Also gate readiness on the backup directory being reachable —
	// a NAS that's been unmounted under us is a common failure that
	// would otherwise only surface on the next backup attempt.
	health.AddChecker("backup_storage", pathPinger(o.backupDir))
	if !webui.HasBundle() {
		logger.Warn().Msg(
			"dashboard bundle is missing; rebuild after `pnpm --dir web build`. " +
				"The API endpoints still work.")
	}

	router := api.NewRouter(api.RouterConfig{
		Logger: logger,
		Health: health,
		Auth: api.AuthConfig{
			Token:         apiToken,
			SessionLookup: authAPI.LookupSession,
			BootstrapCheck: func(ctx context.Context) (bool, error) {
				st, err := setupSvc.Status(ctx)
				return st.Completed, err
			},
		},
		AuthAPI:   authAPI,
		Setup:     api.NewSetupHandler(setupSvc),
		Instances: api.NewInstancesHandler(repo, nil),
		Backups:   api.NewBackupsHandler(backupRuns, backupEngine, localStorage),
		Keys:      api.NewKeysHandler(repo, nil),
		Stats:     api.NewStatsHandler(repo, nil),
		Schedules: api.NewSchedulesHandler(repo, scheduleRepo, sched),
		Retention: api.NewRetentionHandler(repo, retentionRepo, retentionAdapter.preview),
		WebUI:     webui.Handler(),
	})

	srv := server.New(server.Config{
		Addr:            o.addr,
		Handler:         router,
		Logger:          logger,
		ShutdownTimeout: o.shutdownTimeout,
		ReadyHook:       func() { health.SetReady(true) },
	})

	if err := srv.Run(ctx); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info().Msg("shutdown complete")
	return nil
}

// dsnSummary returns a brief description of which metadata source is
// being used. Helpful in logs without exposing full paths from the
// caller's environment.
func dsnSummary(o *serveOptions) string {
	if o.dsn != "" {
		return o.dsn
	}
	return o.dataDir + "/metadata.db"
}

// ensureWritableDir creates dir if it doesn't exist and probes it with
// a tiny file. The flagName is part of the error string so the
// operator sees which CLI flag to adjust rather than just a path.
//
// Probing is necessary because MkdirAll succeeds for any path the
// process can already see — the surprise comes later, when SQLite or
// the storage adapter cannot create files inside it.
func ensureWritableDir(flagName, dir string) error {
	if dir == "" {
		return fmt.Errorf("serve: %s is required", flagName)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("serve: resolve %s %q: %w", flagName, dir, err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return fmt.Errorf("serve: cannot create %s %q: %w "+
			"(typical cause: directory exists but is owned by another user, "+
			"or its parent is read-only)", flagName, abs, err)
	}
	probe, err := os.CreateTemp(abs, ".redivisor-writable-")
	if err != nil {
		return fmt.Errorf("serve: %s %q is not writable: %w "+
			"(check filesystem permissions or pick a different path)",
			flagName, abs, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
	return nil
}

// schedulerRunner adapts backup.Engine to scheduler.Runner. The
// scheduler package defines its own RunOptions / Runner so it doesn't
// have to import backup; this glue translates between the two.
type schedulerRunner struct{ engine *backup.Engine }

func (s schedulerRunner) Run(ctx context.Context, instanceID string, opts scheduler.RunOptions) (string, error) {
	res, err := s.engine.Run(ctx, instanceID, backup.RunOptions{TriggeredBy: opts.TriggeredBy})
	return res.RunID, err
}

// retentionAdapter is the bridge between backup/storage on one side
// and the retention package on the other. It satisfies both
// backup.RetentionHook (for the post-run trigger) and the lister /
// deleter shapes retention.Apply expects.
//
// We register the same struct as both the engine's hook and the API
// handler's preview closure so reads (preview) and writes (post-run)
// share one implementation.
type retentionAdapter struct {
	runs     *backup.Repository
	storage  storage.Storage
	policies *retention.Repository
	logger   zerolog.Logger
}

// ListRecent satisfies retention.RunLister.
func (a retentionAdapter) ListRecent(ctx context.Context, instanceID string, limit int) ([]retention.RunRow, error) {
	src, err := a.runs.ListSucceededWithKey(ctx, instanceID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]retention.RunRow, 0, len(src))
	for _, r := range src {
		out = append(out, retention.RunRow{
			ID:        r.RunID,
			CreatedAt: r.CreatedAt,
			Status:    "succeeded", // ListSucceededWithKey filters
			ObjectKey: r.ObjectKey,
		})
	}
	return out, nil
}

// DeleteRun satisfies retention.RunDeleter.
func (a retentionAdapter) DeleteRun(ctx context.Context, runID string) error {
	return a.runs.DeleteRun(ctx, runID)
}

// DeleteObject satisfies retention.RunDeleter. We swallow ErrNotFound
// because a rotation can race with a manual cleanup and we'd rather
// keep going than fail the whole pass.
func (a retentionAdapter) DeleteObject(ctx context.Context, key string) error {
	err := a.storage.Delete(ctx, key)
	if err != nil && errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	return err
}

// AfterRun satisfies backup.RetentionHook. Loads the policy (no row =
// keep everything), then runs Apply with a fresh detached context.
func (a retentionAdapter) AfterRun(ctx context.Context, instanceID string) {
	stored, err := a.policies.GetByInstance(ctx, instanceID)
	if err != nil {
		if !errors.Is(err, retention.ErrNotFound) {
			a.logger.Warn().Err(err).Str("instance_id", instanceID).
				Msg("retention: failed to load policy")
		}
		return
	}
	if _, err := retention.Apply(ctx, a.logger, a, a, time.Local,
		instanceID, stored.Policy); err != nil {
		a.logger.Warn().Err(err).Str("instance_id", instanceID).
			Msg("retention: apply failed")
	}
}

// preview is the api.RetentionPreview the handler invokes for the
// dry-run endpoint. Always honours DryRun().
func (a retentionAdapter) preview(ctx context.Context, instanceID string, policy retention.Policy) (retention.ApplyReport, error) {
	return retention.Apply(ctx, a.logger, a, a, time.Local,
		instanceID, policy, retention.DryRun())
}

// pathPinger turns a directory path into something the readiness
// handler can probe. Each call stats the directory; if it disappeared
// (unmounted, deleted, perms changed) /readyz starts failing within
// the next probe interval.
type pathPinger string

func (p pathPinger) Ping(_ context.Context) error {
	info, err := os.Stat(string(p))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("not a directory")
	}
	return nil
}
