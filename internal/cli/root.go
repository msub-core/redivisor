// Package cli wires the redivisor command-line interface.
//
// The root command and every subcommand live here. The CLI binary is the
// single entry point for all redivisor roles — running the HTTP server,
// driving the TUI, and one-shot operations like `backup run`.
package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/buildinfo"
)

// NewRootCommand returns the redivisor root command with every subcommand
// already attached. It is a function rather than a package-level variable so
// tests can construct an isolated command tree per invocation.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "redivisor",
		Short: "Self-hosted Redis dashboard with first-class backup and restore.",
		Long: "Redivisor manages Redis instances, automates backups, and restores them " +
			"across Standalone, Sentinel, and Cluster topologies.",
		Version:       buildinfo.Get().Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		// Default action when called with no args: show help.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	root.SetVersionTemplate(fmt.Sprintf("%s\n", buildinfo.Get().String()))

	root.AddCommand(
		newVersionCommand(),
		newServeCommand(),
		newMigrateCommand(),
		newInstanceCommand(),
		newBackupCommand(),
	)

	return root
}
