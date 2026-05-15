package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/api"
	"github.com/lee101570/redivisor/internal/backup"
	"github.com/lee101570/redivisor/internal/obs"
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
	// never surprised by a 403.
	apiToken := os.Getenv(o.apiTokenEnv)
	if apiToken == "" {
		logger.Warn().
			Str("env", o.apiTokenEnv).
			Msg("API token not set — API is restricted to loopback clients")
	} else {
		logger.Info().Msg("API token configured — bearer auth enforced")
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
	backupEngine, err := backup.NewEngine(backup.EngineConfig{
		Inventory: repo,
		Runs:      backupRuns,
		Storage:   localStorage,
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

	// Build the HTTP layer.
	health := api.NewHealthHandler()
	health.AddChecker("metadata", store)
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
		Backups:   api.NewBackupsHandler(backupRuns, backupEngine),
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
