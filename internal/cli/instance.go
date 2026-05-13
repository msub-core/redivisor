package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/store"
)

// instanceOptions holds the flags every `redivisor instance ...` command
// inherits. The struct embeds migrateOptions so the metadata DB
// resolution rules stay consistent across commands.
type instanceOptions struct {
	migrateOptions
	masterKeyEnv  string
	masterKeyFile string
}

// defaultMasterKeyEnv is the conventional environment variable name the
// operator handbook recommends for the AES master key.
const defaultMasterKeyEnv = "REDIVISOR_MASTER_KEY"

func newInstanceCommand() *cobra.Command {
	opts := &instanceOptions{}

	cmd := &cobra.Command{
		Use:   "instance",
		Short: "Manage Redis instances tracked by redivisor.",
		Long: "Register, list, test, and remove Redis instances. Credentials are " +
			"sealed with AES-256-GCM before being written to the metadata database.",
	}

	cmd.PersistentFlags().StringVar(&opts.dataDir, "data-dir", "/var/lib/redivisor",
		"Directory holding the redivisor metadata database.")
	cmd.PersistentFlags().StringVar(&opts.dsn, "dsn", "",
		"Override the metadata DSN. When set, --data-dir is ignored.")
	cmd.PersistentFlags().StringVar(&opts.masterKeyEnv, "master-key-env", defaultMasterKeyEnv,
		"Environment variable holding the base64-encoded 32-byte master key.")
	cmd.PersistentFlags().StringVar(&opts.masterKeyFile, "master-key-file", "",
		"Path to a file with the base64-encoded 32-byte master key. Overrides --master-key-env when set.")

	cmd.AddCommand(
		newInstanceAddCommand(opts),
		newInstanceListCommand(opts),
		newInstanceRemoveCommand(opts),
		newInstanceTestCommand(opts),
	)
	return cmd
}

// openInventory resolves the metadata DSN, loads the master key, and
// returns a ready-to-use repository. The caller owns the *store.Store
// and must Close it.
func openInventory(ctx context.Context, opts *instanceOptions) (*inventory.Repository, *store.Store, error) {
	s, err := openStoreFromOptions(ctx, &opts.migrateOptions)
	if err != nil {
		return nil, nil, err
	}
	// Make sure the schema is at the latest version. `migrate up` is
	// idempotent, so running it on every command keeps fresh setups
	// frictionless without a separate setup step.
	if err := s.Up(ctx); err != nil {
		_ = s.Close()
		return nil, nil, fmt.Errorf("ensure schema up to date: %w", err)
	}

	cipher, err := loadCipher(opts)
	if err != nil {
		_ = s.Close()
		return nil, nil, err
	}
	return inventory.NewRepository(s.DB(), cipher), s, nil
}

// loadCipher resolves the master key from --master-key-file (if set)
// otherwise --master-key-env, and constructs a Cipher.
func loadCipher(opts *instanceOptions) (*rcrypto.Cipher, error) {
	src := rcrypto.MasterKeySource{}
	switch {
	case opts.masterKeyFile != "":
		src.File = opts.masterKeyFile
	case opts.masterKeyEnv != "":
		src.Env = opts.masterKeyEnv
	default:
		return nil, errors.New("either --master-key-env or --master-key-file must be set")
	}
	key, err := rcrypto.LoadMasterKey(src)
	if err != nil {
		return nil, err
	}
	return rcrypto.NewCipher(key)
}
