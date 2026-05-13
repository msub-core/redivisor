package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/lee101570/redivisor/internal/inventory"
)

// resolveInstance returns the instance and credentials matching ref,
// where ref is either a ULID (the instance ID) or the instance name.
// Lookup precedence:
//
//  1. If ref looks like a ULID (26 chars, Crockford base32-ish) we try
//     GetByID first.
//  2. Otherwise — and when (1) misses — we fall back to GetByName.
//
// This keeps the CLI ergonomic: users can paste either an ID from a
// `ls` output or a friendly name they remember.
func resolveInstance(
	ctx context.Context,
	repo *inventory.Repository,
	ref string,
) (*inventory.Instance, *inventory.Credentials, error) {
	if ref == "" {
		return nil, nil, errors.New("instance reference (id or name) is required")
	}

	if looksLikeULID(ref) {
		inst, creds, err := repo.GetByID(ctx, ref)
		if err == nil {
			return inst, creds, nil
		}
		if !errors.Is(err, inventory.ErrNotFound) {
			return nil, nil, err
		}
		// Fall through and try by name.
	}

	inst, creds, err := repo.GetByName(ctx, ref)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			return nil, nil, fmt.Errorf("%w: %s", inventory.ErrNotFound, ref)
		}
		return nil, nil, err
	}
	return inst, creds, nil
}

// looksLikeULID is a cheap shape check; a stricter parse would require
// pulling oklog/ulid into the CLI package. We accept any 26-character
// alphanumeric string and let the SQL lookup decide whether it actually
// exists.
func looksLikeULID(s string) bool {
	if len(s) != 26 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9',
			r >= 'A' && r <= 'Z',
			r >= 'a' && r <= 'z':
		default:
			return false
		}
	}
	return true
}
