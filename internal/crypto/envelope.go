// Package crypto provides authenticated encryption for redivisor secrets
// stored at rest — Redis credentials, storage adapter keys, and the like.
//
// M1 wraps secrets with AES-256-GCM directly under a master key supplied
// at startup. The on-disk format reserves a version byte so a future
// release can transparently upgrade to a true envelope scheme (per-secret
// data keys wrapped by the master) without breaking existing rows.
//
// Cipher is safe for concurrent use by multiple goroutines.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	// envelopeVersion is prepended to every ciphertext. A version mismatch
	// surfaces clearly during decryption instead of producing garbage.
	envelopeVersion byte = 0x01

	// MasterKeyLen is the required length of the master key in bytes.
	MasterKeyLen = 32

	gcmNonceLen = 12

	// MinCiphertextLen is the smallest legal envelope payload —
	// version byte + nonce + GCM tag (16 bytes).
	MinCiphertextLen = 1 + gcmNonceLen + 16
)

// Errors returned by this package. Callers can wrap with errors.Is.
var (
	ErrInvalidMasterKey = errors.New("crypto: master key must be 32 bytes")
	ErrShortCiphertext  = errors.New("crypto: ciphertext too short")
	ErrUnknownVersion   = errors.New("crypto: unknown envelope version")
	ErrDecryptionFailed = errors.New("crypto: decryption failed")
)

// Cipher seals and opens secrets under a single master key. It also
// exposes a stable KeyID() so callers (and stored rows) can tell which
// master key wrapped a given ciphertext.
type Cipher struct {
	aead  cipher.AEAD
	keyID string
}

// NewCipher constructs a Cipher from a 32-byte master key. The key is
// copied — callers may zero the input slice after the call.
func NewCipher(masterKey []byte) (*Cipher, error) {
	if len(masterKey) != MasterKeyLen {
		return nil, fmt.Errorf("%w (got %d)", ErrInvalidMasterKey, len(masterKey))
	}

	keyCopy := make([]byte, MasterKeyLen)
	copy(keyCopy, masterKey)

	block, err := aes.NewCipher(keyCopy)
	if err != nil {
		return nil, fmt.Errorf("crypto: build AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: build GCM: %w", err)
	}

	return &Cipher{
		aead:  aead,
		keyID: deriveKeyID(keyCopy),
	}, nil
}

// KeyID returns a stable, non-secret identifier derived from the master
// key (HMAC-style: SHA-256 of the key, first 16 hex characters). It is
// safe to store next to the ciphertext and to log.
func (c *Cipher) KeyID() string { return c.keyID }

// Seal encrypts plaintext under the master key, binding additional data
// (aad) into the authenticated tag. The returned slice is independent of
// plaintext and can be stored directly.
//
// The on-disk layout is:
//
//	[ version:1 ][ nonce:12 ][ ciphertext+tag:N+16 ]
//
// AAD is bound implicitly: the version byte and the caller-supplied aad
// are both included in the GCM authenticated data.
func (c *Cipher) Seal(plaintext []byte, aad string) ([]byte, error) {
	nonce := make([]byte, gcmNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("crypto: read nonce: %w", err)
	}

	additional := buildAdditional(envelopeVersion, aad)
	sealed := c.aead.Seal(nil, nonce, plaintext, additional)

	out := make([]byte, 0, 1+gcmNonceLen+len(sealed))
	out = append(out, envelopeVersion)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// Open decrypts a value produced by Seal. The aad must match the value
// originally passed to Seal or decryption fails.
func (c *Cipher) Open(envelope []byte, aad string) ([]byte, error) {
	if len(envelope) < MinCiphertextLen {
		return nil, ErrShortCiphertext
	}
	if envelope[0] != envelopeVersion {
		return nil, fmt.Errorf("%w: 0x%02x", ErrUnknownVersion, envelope[0])
	}
	nonce := envelope[1 : 1+gcmNonceLen]
	ciphertext := envelope[1+gcmNonceLen:]

	additional := buildAdditional(envelope[0], aad)
	plaintext, err := c.aead.Open(nil, nonce, ciphertext, additional)
	if err != nil {
		// Don't leak the upstream error verbatim; it may aid an attacker
		// distinguishing failure modes. A single sentinel is enough.
		return nil, ErrDecryptionFailed
	}
	return plaintext, nil
}

func deriveKeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:8]) // 16 hex chars
}

func buildAdditional(version byte, aad string) []byte {
	out := make([]byte, 0, 1+len(aad))
	out = append(out, version)
	out = append(out, aad...)
	return out
}
