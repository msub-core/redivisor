package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/redisx"
)

func newInstanceTestCommand(parent *instanceOptions) *cobra.Command {
	var timeout time.Duration

	cmd := &cobra.Command{
		Use:   "test <id|name>",
		Short: "Probe an instance with PING + INFO.",
		Long: "Opens a connection to the registered instance, runs PING and INFO, and " +
			"prints a one-line health summary. Useful for verifying credentials and " +
			"network reachability immediately after `instance add`.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()

			repo, s, err := openInventory(ctx, parent)
			if err != nil {
				return err
			}
			defer s.Close()

			inst, creds, err := resolveInstance(ctx, repo, args[0])
			if err != nil {
				return err
			}

			client, err := redisx.Connect(ctx, *inst, *creds, redisx.DialOptions{
				DialTimeout:  timeout,
				ReadTimeout:  timeout,
				WriteTimeout: timeout,
			})
			if err != nil {
				return err
			}
			defer client.Close()

			pingReply, err := client.Ping(ctx)
			if err != nil {
				return fmt.Errorf("PING failed: %w", err)
			}
			info, err := client.Info(ctx)
			if err != nil {
				return fmt.Errorf("INFO failed: %w", err)
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "OK %s (%s)\n", inst.Name, inst.ID)
			fmt.Fprintf(out, "  ping:           %s\n", pingReply)
			fmt.Fprintf(out, "  redis_version:  %s\n", firstNonEmpty(info, "redis_version"))
			fmt.Fprintf(out, "  redis_mode:     %s\n", firstNonEmpty(info, "redis_mode"))
			fmt.Fprintf(out, "  uptime_seconds: %s\n", firstNonEmpty(info, "uptime_in_seconds"))
			fmt.Fprintf(out, "  role:           %s\n", firstNonEmpty(info, "role"))
			fmt.Fprintf(out, "  connected_clients: %s\n", firstNonEmpty(info, "connected_clients"))
			return nil
		},
	}
	cmd.Flags().DurationVar(&timeout, "timeout", 5*time.Second, "Per-operation timeout.")
	return cmd
}

func firstNonEmpty(info map[string]string, keys ...string) string {
	for _, k := range keys {
		if v, ok := info[k]; ok && v != "" {
			return v
		}
	}
	return "(not reported)"
}
