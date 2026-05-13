package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/backup"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/storage"
	"github.com/lee101570/redivisor/internal/store"
)

// backupOptions bundles the flags shared by every `redivisor backup`
// subcommand. It embeds instanceOptions because the metadata DB +
// master key resolution rules are the same.
type backupOptions struct {
	instanceOptions
	storageBaseDir string
}

const defaultBackupBaseDir = "/var/lib/redivisor/backups"

func newBackupCommand() *cobra.Command {
	opts := &backupOptions{}

	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Run and inspect Redis backups.",
		Long: "Trigger ad-hoc backups and browse the resulting run history. M1 ships RDB " +
			"snapshots stored on the local filesystem; remote storage adapters land in M2.",
	}

	// Inherit the metadata DB and master key flags from the instance
	// command so operators do not have to remember a second set.
	cmd.PersistentFlags().StringVar(&opts.dataDir, "data-dir", "/var/lib/redivisor",
		"Directory holding the redivisor metadata database.")
	cmd.PersistentFlags().StringVar(&opts.dsn, "dsn", "",
		"Override the metadata DSN. When set, --data-dir is ignored.")
	cmd.PersistentFlags().StringVar(&opts.masterKeyEnv, "master-key-env", defaultMasterKeyEnv,
		"Environment variable holding the base64-encoded 32-byte master key.")
	cmd.PersistentFlags().StringVar(&opts.masterKeyFile, "master-key-file", "",
		"Path to a file with the base64-encoded 32-byte master key. Overrides --master-key-env when set.")
	cmd.PersistentFlags().StringVar(&opts.storageBaseDir, "backup-dir", defaultBackupBaseDir,
		"Base directory for local backup artifacts (M1 stores RDB files here).")

	cmd.AddCommand(
		newBackupRunCommand(opts),
		newBackupListCommand(opts),
	)
	return cmd
}

// backupServices is the bundle of collaborators every backup subcommand
// needs: an open metadata store and the repositories layered on it.
// The caller owns *store.Store and must Close it.
type backupServices struct {
	Store     *store.Store
	Inventory *inventory.Repository
	Runs      *backup.Repository
	Storage   storage.Storage
}

func openBackupServices(ctx context.Context, opts *backupOptions) (*backupServices, error) {
	if opts.storageBaseDir == "" {
		return nil, errors.New("--backup-dir is required")
	}
	local, err := storage.NewLocal(storage.LocalConfig{BaseDir: opts.storageBaseDir, FsyncOnWrite: true})
	if err != nil {
		return nil, fmt.Errorf("local storage: %w", err)
	}

	repo, s, err := openInventory(ctx, &opts.instanceOptions)
	if err != nil {
		return nil, err
	}
	return &backupServices{
		Store:     s,
		Inventory: repo,
		Runs:      backup.NewRepository(s.DB()),
		Storage:   local,
	}, nil
}
