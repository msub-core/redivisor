package crypto

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// MasterKeySource describes where to read the master key from. Exactly
// one of Env or File must be set when handed to LoadMasterKey.
type MasterKeySource struct {
	// Env is the name of an environment variable holding the master
	// key encoded as standard base64.
	Env string
	// File is a filesystem path. The file contents are read verbatim
	// and base64-decoded; surrounding whitespace is tolerated.
	File string
}

// LoadMasterKey resolves a 32-byte master key from src. It returns
// ErrInvalidMasterKey if the decoded material is not exactly 32 bytes.
func LoadMasterKey(src MasterKeySource) ([]byte, error) {
	switch {
	case src.Env != "" && src.File != "":
		return nil, errors.New("crypto: set only one of MasterKeySource.Env or .File")
	case src.Env != "":
		raw, ok := os.LookupEnv(src.Env)
		if !ok {
			return nil, fmt.Errorf("crypto: env var %q is not set", src.Env)
		}
		return decodeMasterKey(raw)
	case src.File != "":
		data, err := os.ReadFile(src.File)
		if err != nil {
			return nil, fmt.Errorf("crypto: read master key file: %w", err)
		}
		return decodeMasterKey(string(data))
	default:
		return nil, errors.New("crypto: MasterKeySource requires Env or File")
	}
}

func decodeMasterKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)

	// Accept both standard and URL-safe base64; the operator should not
	// have to remember which we use.
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if key, err := enc.DecodeString(trimmed); err == nil && len(key) == MasterKeyLen {
			return key, nil
		}
	}
	return nil, fmt.Errorf("%w (input must be base64-encoded 32 bytes)", ErrInvalidMasterKey)
}
