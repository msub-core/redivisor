package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/backup"
)

func newBackupRunCommand(parent *backupOptions) *cobra.Command {
	var (
		pollInterval time.Duration
		pollTimeout  time.Duration
		triggeredBy  string
	)

	cmd := &cobra.Command{
		Use:   "run <id|name>",
		Short: "Run an ad-hoc RDB backup against the named instance.",
		Long: "Triggers BGSAVE on the target instance, retrieves dump.rdb from the resolved " +
			"on-disk path, and stores it under the local --backup-dir. M1 assumes redivisor " +
			"can read the Redis dump file directly (shared volume / same host).",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			svc, err := openBackupServices(ctx, parent)
			if err != nil {
				return err
			}
			defer svc.Store.Close()

			inst, _, err := resolveInstance(ctx, svc.Inventory, args[0])
			if err != nil {
				return err
			}

			engine, err := backup.NewEngine(backup.EngineConfig{
				Inventory: svc.Inventory,
				Runs:      svc.Runs,
				Storage:   svc.Storage,
			})
			if err != nil {
				return err
			}

			res, err := engine.Run(ctx, inst.ID, backup.RunOptions{
				TriggeredBy:  triggeredBy,
				PollInterval: pollInterval,
				PollTimeout:  pollTimeout,
			})
			if err != nil {
				if res.RunID != "" {
					return fmt.Errorf("run %s failed: %w", res.RunID, err)
				}
				return err
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "OK %s (%s)\n", inst.Name, inst.ID)
			fmt.Fprintf(out, "  run_id:    %s\n", res.RunID)
			fmt.Fprintf(out, "  artifact:  %s\n", res.ArtifactID)
			fmt.Fprintf(out, "  object:    %s\n", res.ObjectKey)
			fmt.Fprintf(out, "  bytes:     %d\n", res.Size)
			fmt.Fprintf(out, "  sha256:    %s\n", res.Checksum)
			return nil
		},
	}
	cmd.Flags().DurationVar(&pollInterval, "poll-interval", 200*time.Millisecond,
		"How often to poll LASTSAVE while waiting for BGSAVE to finish.")
	cmd.Flags().DurationVar(&pollTimeout, "poll-timeout", 10*time.Minute,
		"Maximum time to wait for BGSAVE to finish.")
	cmd.Flags().StringVar(&triggeredBy, "triggered-by", "cli",
		"Identifier recorded in the audit/run history (e.g. cli, user:alice).")
	return cmd
}
