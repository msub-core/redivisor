package users

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/lee101570/redivisor/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	return s
}

// --- user repository --------------------------------------------------

func TestCreateAndLookup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)
	repo := NewRepository(s.DB())

	id, err := repo.Create(ctx, NewUserInput{
		Username:    "Admin",
		Email:       "Admin@Example.COM",
		DisplayName: "Alice",
		Password:    "correct horse battery staple",
		Role:        RoleAdmin,
		Locale:      "ko",
		Timezone:    "Asia/Seoul",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("Create returned empty id")
	}

	// Lookup by ID.
	byID, err := repo.ByID(ctx, id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if byID.Username != "admin" {
		t.Errorf("username not normalised: %q", byID.Username)
	}
	if byID.Email != "admin@example.com" {
		t.Errorf("email not normalised: %q", byID.Email)
	}
	if byID.Role != RoleAdmin || !byID.IsActive {
		t.Errorf("role/active mismatch: %+v", byID)
	}
	if byID.Locale != "ko" || byID.Timezone != "Asia/Seoul" {
		t.Errorf("locale/timezone mismatch: %+v", byID)
	}

	// Lookup by username (case-insensitive).
	byUser, err := repo.ByUsername(ctx, "ADMIN")
	if err != nil {
		t.Fatalf("ByUsername: %v", err)
	}
	if byUser.ID != id {
		t.Errorf("ByUsername id mismatch: %s vs %s", byUser.ID, id)
	}

	// Lookup by email (case-insensitive).
	byEmail, err := repo.ByEmail(ctx, "ADMIN@example.com")
	if err != nil {
		t.Fatalf("ByEmail: %v", err)
	}
	if byEmail.ID != id {
		t.Errorf("ByEmail id mismatch: %s vs %s", byEmail.ID, id)
	}
}

func TestCreateDuplicateUsernameIsRejected(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := NewRepository(newTestStore(t).DB())

	input := NewUserInput{
		Username: "dup", Email: "dup@example.com", DisplayName: "x",
		Password: "longenoughpassword", Role: RoleAdmin,
	}
	if _, err := repo.Create(ctx, input); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	// Same username, different email — still a duplicate.
	dup := input
	dup.Email = "other@example.com"
	_, err := repo.Create(ctx, dup)
	if !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}
}

func TestCreateAllowsBlankEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := NewRepository(newTestStore(t).DB())

	// Two users with no email must both be insertable — NULL is exempt
	// from the UNIQUE(email) constraint in SQLite.
	if _, err := repo.Create(ctx, NewUserInput{
		Username: "noemail1", DisplayName: "x",
		Password: "longenoughpassword", Role: RoleAdmin,
	}); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if _, err := repo.Create(ctx, NewUserInput{
		Username: "noemail2", DisplayName: "y",
		Password: "longenoughpassword", Role: RoleAdmin,
	}); err != nil {
		t.Fatalf("second Create: %v", err)
	}
}

func TestByIDNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := NewRepository(newTestStore(t).DB())
	if _, err := repo.ByID(ctx, "01HZZZNOSUCH0000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCountAndTouchLastLogin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := NewRepository(newTestStore(t).DB())

	if n, _ := repo.Count(ctx); n != 0 {
		t.Errorf("initial count = %d, want 0", n)
	}

	id, err := repo.Create(ctx, NewUserInput{
		Username: "first", Email: "first@example.com", DisplayName: "First",
		Password: "longenoughpassword!", Role: RoleAdmin,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if n, _ := repo.Count(ctx); n != 1 {
		t.Errorf("after-create count = %d, want 1", n)
	}

	if err := repo.TouchLastLogin(ctx, id); err != nil {
		t.Fatalf("TouchLastLogin: %v", err)
	}
	u, _ := repo.ByID(ctx, id)
	if u.LastLoginAt == nil {
		t.Errorf("LastLoginAt not set")
	}
}

func TestNewUserInputValidate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   NewUserInput
		ok   bool
	}{
		{"ok with email", NewUserInput{Username: "abc", Email: "a@b.co", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, true},
		{"ok no email", NewUserInput{Username: "abc", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, true},
		{"missing username", NewUserInput{Email: "a@b.co", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, false},
		{"short username", NewUserInput{Username: "ab", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, false},
		{"bad username chars", NewUserInput{Username: "a b", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, false},
		{"bad email", NewUserInput{Username: "abc", Email: "noatsign", DisplayName: "n", Password: "longenoughpassword", Role: RoleAdmin}, false},
		{"missing name", NewUserInput{Username: "abc", Email: "a@b.co", DisplayName: " ", Password: "longenoughpassword", Role: RoleAdmin}, false},
		{"short pw", NewUserInput{Username: "abc", Email: "a@b.co", DisplayName: "n", Password: "short", Role: RoleAdmin}, false},
		{"bad role", NewUserInput{Username: "abc", Email: "a@b.co", DisplayName: "n", Password: "longenoughpassword", Role: "boss"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.Validate()
			if tc.ok && err != nil {
				t.Errorf("expected ok, got %v", err)
			}
			if !tc.ok && err == nil {
				t.Errorf("expected error")
			}
		})
	}
}

func TestRoleRank(t *testing.T) {
	t.Parallel()
	if RoleAdmin.Rank() <= RoleOperator.Rank() || RoleOperator.Rank() <= RoleViewer.Rank() {
		t.Fatalf("rank ordering broken: %d %d %d",
			RoleAdmin.Rank(), RoleOperator.Rank(), RoleViewer.Rank())
	}
}

func TestPasswordVerify(t *testing.T) {
	t.Parallel()
	hash, err := HashPassword("longenoughpassword")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(hash, "longenoughpassword") {
		t.Error("VerifyPassword should accept the correct password")
	}
	if VerifyPassword(hash, "longenoughpasswor") {
		t.Error("VerifyPassword should reject the wrong password")
	}
}

// --- session repository -----------------------------------------------

func TestIssueAndLookupSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	users := NewRepository(s.DB())
	uid, err := users.Create(ctx, NewUserInput{
		Username: "session", Email: "session@example.com", DisplayName: "Session",
		Password: "longenoughpassword", Role: RoleAdmin,
	})
	if err != nil {
		t.Fatalf("Create user: %v", err)
	}

	sessions := NewSessionRepository(s.DB())
	issued, err := sessions.Issue(ctx, uid, time.Hour, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if issued.Token == "" || issued.ID == "" {
		t.Fatalf("incomplete issued session: %+v", issued)
	}

	got, err := sessions.Lookup(ctx, issued.Token)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.UserID != uid {
		t.Errorf("UserID mismatch: %s vs %s", got.UserID, uid)
	}
}

func TestLookupRejectsExpiredSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	users := NewRepository(s.DB())
	uid, _ := users.Create(ctx, NewUserInput{
		Username: "exp", Email: "exp@example.com", DisplayName: "Exp",
		Password: "longenoughpassword", Role: RoleAdmin,
	})

	now := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	clock := now
	sessions := NewSessionRepository(s.DB(),
		WithSessionClock(func() time.Time { return clock }),
	)
	issued, err := sessions.Issue(ctx, uid, 5*time.Minute, "", "")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	// Advance the clock past the expiry.
	clock = now.Add(10 * time.Minute)
	if _, err := sessions.Lookup(ctx, issued.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired Lookup: expected ErrNotFound, got %v", err)
	}
}

func TestRevokeSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	users := NewRepository(s.DB())
	uid, _ := users.Create(ctx, NewUserInput{
		Username: "rev", Email: "rev@example.com", DisplayName: "Rev",
		Password: "longenoughpassword", Role: RoleAdmin,
	})
	sessions := NewSessionRepository(s.DB())
	issued, _ := sessions.Issue(ctx, uid, time.Hour, "", "")

	if err := sessions.Revoke(ctx, issued.Token); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := sessions.Lookup(ctx, issued.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("Lookup after Revoke: expected ErrNotFound, got %v", err)
	}
}

func TestDeleteExpiredSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	users := NewRepository(s.DB())
	uid, _ := users.Create(ctx, NewUserInput{
		Username: "gcuser", Email: "gc@example.com", DisplayName: "GC",
		Password: "longenoughpassword", Role: RoleAdmin,
	})
	clock := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	sessions := NewSessionRepository(s.DB(),
		WithSessionClock(func() time.Time { return clock }),
	)
	_, _ = sessions.Issue(ctx, uid, time.Minute, "", "")
	_, _ = sessions.Issue(ctx, uid, time.Hour, "", "")

	clock = clock.Add(30 * time.Minute)
	deleted, err := sessions.DeleteExpired(ctx)
	if err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if deleted != 1 {
		t.Errorf("DeleteExpired = %d, want 1", deleted)
	}
}

func TestSessionsCascadeWithUserDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	users := NewRepository(s.DB())
	uid, _ := users.Create(ctx, NewUserInput{
		Username: "cascade", Email: "cascade@example.com", DisplayName: "Cascade",
		Password: "longenoughpassword", Role: RoleAdmin,
	})
	sessions := NewSessionRepository(s.DB())
	issued, _ := sessions.Issue(ctx, uid, time.Hour, "", "")

	// Deleting the parent user should cascade — sessions go with it.
	if _, err := s.DB().ExecContext(ctx, `DELETE FROM users WHERE id = ?`, uid); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if _, err := sessions.Lookup(ctx, issued.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Lookup after user delete: expected ErrNotFound, got %v", err)
	}
}
