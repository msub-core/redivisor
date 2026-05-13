package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/store"
)

// migrateOptions are shared by every `redivisor migrate` subcommand.
type migrateOptions struct {
	dataDir string
	dsn     string
}

func newMigrateCommand() *cobra.Command {
	opts := &migrateOptions{}

	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Manage the redivisor metadata database schema.",
		Long: "Apply, roll back, or inspect schema migrations for the redivisor " +
			"metadata database. The database is created automatically if missing.",
	}

	cmd.PersistentFlags().StringVar(&opts.dataDir, "data-dir", "/var/lib/redivisor",
		"Directory holding the redivisor metadata database.")
	cmd.PersistentFlags().StringVar(&opts.dsn, "dsn", "",
		"Override the metadata DSN. When set, --data-dir is ignored.")

	cmd.AddCommand(
		newMigrateUpCommand(opts),
		newMigrateDownCommand(opts),
		newMigrateStatusCommand(opts),
	)
	return cmd
}

func newMigrateUpCommand(opts *migrateOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "up",
		Short: "Apply all pending migrations.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := openStoreFromOptions(ctx, opts)
			if err != nil {
				return err
			}
			defer s.Close()

			before, err := s.Status(ctx)
			if err != nil {
				return err
			}
			if err := s.Up(ctx); err != nil {
				return err
			}
			after, err := s.Status(ctx)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if before.Version == after.Version {
				fmt.Fprintf(out, "already at version %d (no changes)\n", after.Version)
			} else {
				fmt.Fprintf(out, "migrated %d → %d\n", before.Version, after.Version)
			}
			return nil
		},
	}
}

func newMigrateDownCommand(opts *migrateOptions) *cobra.Command {
	var assumeYes bool

	cmd := &cobra.Command{
		Use:   "down",
		Short: "Roll back ALL applied migrations (destructive).",
		Long: "Rolls every applied migration back. This DROPS application tables and " +
			"DELETES every row they contain. Requires --yes to proceed.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !assumeYes {
				return errors.New("refusing to roll back without --yes (this is destructive)")
			}
			ctx := cmd.Context()
			s, err := openStoreFromOptions(ctx, opts)
			if err != nil {
				return err
			}
			defer s.Close()

			before, err := s.Status(ctx)
			if err != nil {
				return err
			}
			if err := s.Down(ctx); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "rolled back from version %d to 0\n", before.Version)
			return nil
		},
	}
	cmd.Flags().BoolVar(&assumeYes, "yes", false, "Confirm the destructive roll-back.")
	return cmd
}

func newMigrateStatusCommand(opts *migrateOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the current migration version.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := openStoreFromOptions(ctx, opts)
			if err != nil {
				return err
			}
			defer s.Close()

			st, err := s.Status(ctx)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if st.Version == 0 {
				fmt.Fprintln(out, "no migrations applied yet")
				return nil
			}
			dirty := "clean"
			if st.Dirty {
				dirty = "DIRTY (manual recovery required)"
			}
			fmt.Fprintf(out, "version %d (%s)\n", st.Version, dirty)
			return nil
		},
	}
}

// openStoreFromOptions resolves the DSN, creates the parent directory if
// needed, and opens the Store. It is shared by every migrate subcommand
// so the resolution rules stay in one place.
func openStoreFromOptions(ctx context.Context, opts *migrateOptions) (*store.Store, error) {
	dsn := opts.dsn
	if dsn == "" {
		if opts.dataDir == "" {
			return nil, errors.New("either --dsn or --data-dir must be set")
		}
		if err := os.MkdirAll(opts.dataDir, 0o750); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
		dsn = filepath.Join(opts.dataDir, "metadata.db")
	}
	return store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
}
