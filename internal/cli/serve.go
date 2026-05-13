package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// ErrNotImplemented is returned by command stubs whose backing functionality
// has not landed yet. The error is intentionally typed so future tests can
// assert against it.
var ErrNotImplemented = errors.New("not implemented yet — tracked in M1")

func newServeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the redivisor HTTP server (placeholder until M1 wiring lands).",
		Long: "Starts the redivisor HTTP server, which exposes the dashboard, REST API, " +
			"and WebSocket endpoints. This command is a stub during early M1 development.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return ErrNotImplemented
		},
	}

	// Flags are declared early so the contract is visible in help output even
	// while the implementation is incomplete.
	cmd.Flags().String("addr", ":8080", "Address to listen on (host:port).")
	cmd.Flags().String("config", "", "Path to redivisor config file.")
	cmd.Flags().String("data-dir", "/var/lib/redivisor", "Directory for the metadata database and local state.")

	return cmd
}
