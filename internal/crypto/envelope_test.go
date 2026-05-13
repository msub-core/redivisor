package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, MasterKeyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return key
}

func TestNewCipherRejectsWrongKeyLength(t *testing.T) {
	t.Parallel()
	for _, length := range []int{0, 1, 16, 31, 33, 64} {
		_, err := NewCipher(make([]byte, length))
		if !errors.Is(err, ErrInvalidMasterKey) {
			t.Errorf("length=%d: expected ErrInvalidMasterKey, got %v", length, err)
		}
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	t.Parallel()
	c, err := NewCipher(newTestKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}

	cases := []struct {
		name      string
		plaintext []byte
		aad       string
	}{
		{"empty plaintext", []byte{}, "credentials:01HAA"},
		{"short", []byte("hunter2"), "credentials:01HAB"},
		{"large", bytes.Repeat([]byte{'A'}, 64*1024), "credentials:01HAC"},
		{"empty aad", []byte("secret"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealed, err := c.Seal(tc.plaintext, tc.aad)
			if err != nil {
				t.Fatalf("Seal: %v", err)
			}
			if len(sealed) < MinCiphertextLen {
				t.Fatalf("sealed shorter than minimum: %d < %d", len(sealed), MinCiphertextLen)
			}
			got, err := c.Open(sealed, tc.aad)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			if !bytes.Equal(got, tc.plaintext) {
				t.Errorf("round-trip mismatch")
			}
		})
	}
}

func TestSealProducesDistinctOutputForSamePlaintext(t *testing.T) {
	t.Parallel()
	c, _ := NewCipher(newTestKey(t))
	a, _ := c.Seal([]byte("same"), "aad")
	b, _ := c.Seal([]byte("same"), "aad")
	if bytes.Equal(a, b) {
		t.Fatal("expected distinct nonces to produce distinct ciphertexts")
	}
}

func TestOpenRejectsTamperedCiphertext(t *testing.T) {
	t.Parallel()
	c, _ := NewCipher(newTestKey(t))
	sealed, _ := c.Seal([]byte("secret"), "aad")

	// Flip a byte in the GCM tag region.
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0xFF

	if _, err := c.Open(tampered, "aad"); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("expected ErrDecryptionFailed, got %v", err)
	}
}

func TestOpenRejectsWrongAAD(t *testing.T) {
	t.Parallel()
	c, _ := NewCipher(newTestKey(t))
	sealed, _ := c.Seal([]byte("secret"), "credentials:abc")

	if _, err := c.Open(sealed, "credentials:xyz"); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("expected ErrDecryptionFailed, got %v", err)
	}
}

func TestOpenRejectsWrongKey(t *testing.T) {
	t.Parallel()
	c1, _ := NewCipher(newTestKey(t))
	c2, _ := NewCipher(newTestKey(t))
	sealed, _ := c1.Seal([]byte("secret"), "aad")

	if _, err := c2.Open(sealed, "aad"); !errors.Is(err, ErrDecryptionFailed) {
		t.Fatalf("expected ErrDecryptionFailed, got %v", err)
	}
}

func TestOpenRejectsShortAndUnknownVersion(t *testing.T) {
	t.Parallel()
	c, _ := NewCipher(newTestKey(t))

	if _, err := c.Open([]byte{0x01, 0x02}, ""); !errors.Is(err, ErrShortCiphertext) {
		t.Errorf("short input: expected ErrShortCiphertext, got %v", err)
	}

	// Build a buffer the right size but with an unknown version byte.
	bogus := make([]byte, MinCiphertextLen)
	bogus[0] = 0x99
	if _, err := c.Open(bogus, ""); !errors.Is(err, ErrUnknownVersion) {
		t.Errorf("bad version: expected ErrUnknownVersion, got %v", err)
	}
}

func TestKeyIDStableAcrossInstances(t *testing.T) {
	t.Parallel()
	key := newTestKey(t)
	a, _ := NewCipher(key)
	b, _ := NewCipher(key)
	if a.KeyID() != b.KeyID() {
		t.Errorf("KeyID should be deterministic, got %q vs %q", a.KeyID(), b.KeyID())
	}
}

func TestLoadMasterKeyEnv(t *testing.T) {
	// t.Setenv prohibits t.Parallel — see https://pkg.go.dev/testing#T.Setenv.
	key := newTestKey(t)
	encoded := base64.StdEncoding.EncodeToString(key)
	t.Setenv("REDIVISOR_MASTER_KEY_TEST", encoded)

	got, err := LoadMasterKey(MasterKeySource{Env: "REDIVISOR_MASTER_KEY_TEST"})
	if err != nil {
		t.Fatalf("LoadMasterKey: %v", err)
	}
	if !bytes.Equal(got, key) {
		t.Fatal("master key round-trip mismatch")
	}
}

func TestLoadMasterKeyFile(t *testing.T) {
	t.Parallel()
	key := newTestKey(t)
	// Include a trailing newline to make sure trimming works.
	encoded := base64.StdEncoding.EncodeToString(key) + "\n"
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, []byte(encoded), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	got, err := LoadMasterKey(MasterKeySource{File: path})
	if err != nil {
		t.Fatalf("LoadMasterKey: %v", err)
	}
	if !bytes.Equal(got, key) {
		t.Fatal("master key round-trip mismatch")
	}
}

func TestLoadMasterKeyRejectsWrongLength(t *testing.T) {
	// t.Setenv prohibits t.Parallel — see https://pkg.go.dev/testing#T.Setenv.
	t.Setenv("REDIVISOR_BAD", base64.StdEncoding.EncodeToString([]byte("only-16-bytes!!!!")))
	_, err := LoadMasterKey(MasterKeySource{Env: "REDIVISOR_BAD"})
	if !errors.Is(err, ErrInvalidMasterKey) {
		t.Fatalf("expected ErrInvalidMasterKey, got %v", err)
	}
}

func TestLoadMasterKeyRequiresSource(t *testing.T) {
	t.Parallel()
	_, err := LoadMasterKey(MasterKeySource{})
	if err == nil || !strings.Contains(err.Error(), "Env or File") {
		t.Fatalf("expected 'Env or File' error, got %v", err)
	}
}
