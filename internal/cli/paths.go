package cli

import (
	"os"
	"path/filepath"
)

// defaultDataDir returns the platform-conventional directory for the
// redivisor metadata database and other long-lived state.
//
// The previous baseline of /var/lib/redivisor only works under root
// (systemd, Docker, etc.) and produced an unhelpful "permission denied"
// for anyone running `./bin/redivisor serve` directly. Production
// deployments still pass --data-dir/--backup-dir explicitly; this
// function only affects what happens when the operator did not.
//
// Resolution order:
//
//  1. os.UserConfigDir() + "redivisor"  (the cross-platform default)
//     - Linux:   $XDG_CONFIG_HOME or $HOME/.config
//     - macOS:   $HOME/Library/Application Support
//     - Windows: %AppData%
//  2. $HOME/.redivisor                  (last-ditch fallback)
//  3. "redivisor-data" relative to cwd  (no HOME at all — unusual)
func defaultDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "redivisor")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".redivisor")
	}
	return "redivisor-data"
}

// defaultBackupDir is the canonical "backups live under data dir" path
// used when --backup-dir is not given.
func defaultBackupDir() string {
	return filepath.Join(defaultDataDir(), "backups")
}
