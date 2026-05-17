// Package users owns the local account directory: user records, role
// names, password hashing, and the repository that persists them.
//
// M1 keeps the surface small — one role per user (viewer, operator,
// admin), one password per user — and leaves the per-resource RBAC
// matrix and API tokens for later milestones.
package users

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Role enumerates the redivisor role hierarchy. viewer ⊂ operator ⊂
// admin: the middleware that enforces permissions treats them as a
// total order.
type Role string

const (
	RoleViewer   Role = "viewer"
	RoleOperator Role = "operator"
	RoleAdmin    Role = "admin"
)

// Validate reports whether r is a known role value.
func (r Role) Validate() error {
	switch r {
	case RoleViewer, RoleOperator, RoleAdmin:
		return nil
	default:
		return fmt.Errorf("users: unknown role %q", r)
	}
}

// Rank gives the role a numeric weight so callers can compare them.
// Higher rank means more privilege.
func (r Role) Rank() int {
	switch r {
	case RoleAdmin:
		return 30
	case RoleOperator:
		return 20
	case RoleViewer:
		return 10
	default:
		return 0
	}
}

// User is the persistent local-account record. PasswordHash is the
// bcrypt output stored at rest; it never leaves the package
// boundary in plaintext form.
type User struct {
	ID           string
	Username     string
	Email        string
	DisplayName  string
	PasswordHash string
	Role         Role
	IsActive     bool
	Locale       string
	Timezone     string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	LastLoginAt  *time.Time
}

// NewUserInput is the editable surface of a User. We split it from the
// stored type so callers can't accidentally set fields the repository
// owns (id, timestamps, password hash).
type NewUserInput struct {
	Username    string
	Email       string
	DisplayName string
	Password    string
	Role        Role
	Locale      string
	Timezone    string
}

// Validate checks the input is well-formed and that the password meets
// the minimum policy. The repository calls this before hashing so a
// bad input doesn't burn a bcrypt round.
func (i NewUserInput) Validate() error {
	if err := ValidateUsername(i.Username); err != nil {
		return err
	}
	// Email is optional; reject only when a value is supplied but
	// clearly malformed. Empty email is allowed — the user can still
	// log in by username.
	if strings.TrimSpace(i.Email) != "" && !looksLikeEmail(i.Email) {
		return errors.New("users: email is not a valid address")
	}
	if strings.TrimSpace(i.DisplayName) == "" {
		return errors.New("users: display_name is required")
	}
	if err := i.Role.Validate(); err != nil {
		return err
	}
	if err := validatePassword(i.Password); err != nil {
		return err
	}
	return nil
}

// usernamePattern is the canonical character set / length for local
// account names. Mirrors the frontend schema so the same string passes
// both layers without translation.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)

// ValidateUsername reports whether s matches the allowed pattern.
func ValidateUsername(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return errors.New("users: username is required")
	}
	if !usernamePattern.MatchString(s) {
		return errors.New("users: username must be 3–32 chars of letters, digits, '.', '_' or '-'")
	}
	return nil
}

// NormalizeUsername returns the stored form of a username (lowercased,
// trimmed). Lowercasing makes lookups case-insensitive so "Admin" and
// "admin" resolve to the same row.
func NormalizeUsername(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// MinPasswordLength is the soft minimum. Stronger checks (common
// passwords, sequences) are left to the operator.
const MinPasswordLength = 8

func validatePassword(pw string) error {
	if len(pw) < MinPasswordLength {
		return fmt.Errorf("users: password must be at least %d characters", MinPasswordLength)
	}
	return nil
}

// looksLikeEmail does a deliberately loose check — it matches "a@b.c"
// patterns without trying to validate every RFC-5322 quirk. Real
// verification happens by sending mail, which is M4 territory.
func looksLikeEmail(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	at := strings.IndexByte(s, '@')
	if at <= 0 || at == len(s)-1 {
		return false
	}
	if strings.IndexByte(s[at+1:], '.') == -1 {
		return false
	}
	return true
}

// HashPassword wraps bcrypt with the redivisor cost parameter.
func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("users: hash password: %w", err)
	}
	return string(hash), nil
}

// VerifyPassword reports whether plain matches the stored hash.
func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// bcryptCost balances security vs login latency. 12 is the Go community
// default and takes ~250ms on modern laptops. The constant lives in
// one place so it's trivial to bump later.
const bcryptCost = 12
