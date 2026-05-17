package setup

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/lee101570/redivisor/internal/store"
	"github.com/lee101570/redivisor/internal/users"
)

func newTestService(t *testing.T) *Service {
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
	return NewService(s.DB(), users.NewRepository(s.DB()))
}

func TestStatusInitiallyNotCompleted(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	st, err := svc.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Completed {
		t.Fatalf("fresh DB should report not completed: %+v", st)
	}
}

func TestEnsureTokenIssuesOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	token, created, err := svc.EnsureToken(ctx, "")
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}
	if !created || token == "" {
		t.Fatalf("expected token to be created, got created=%v token=%q", created, token)
	}

	// A second call must not mint a new token — operator might still
	// be holding the first one.
	token2, created2, err := svc.EnsureToken(ctx, "")
	if err != nil {
		t.Fatalf("EnsureToken (again): %v", err)
	}
	if created2 || token2 != "" {
		t.Fatalf("expected no-op on second call, got created=%v token=%q", created2, token2)
	}
}

func TestCompleteHappyPath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	token, _, err := svc.EnsureToken(ctx, "")
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}

	userID, err := svc.Complete(ctx, token, users.NewUserInput{
		Username:    "admin",
		Email:       "admin@example.com",
		DisplayName: "Admin",
		Password:    "longenoughpassword",
		Locale:      "ko",
		Timezone:    "Asia/Seoul",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if userID == "" {
		t.Fatal("Complete returned empty user id")
	}

	st, err := svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Completed {
		t.Fatalf("expected Completed=true, got %+v", st)
	}

	// Second Complete must be refused.
	_, err = svc.Complete(ctx, token, users.NewUserInput{
		Username: "x", Email: "x@example.com", DisplayName: "X",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	})
	if !errors.Is(err, ErrAlreadyCompleted) {
		t.Fatalf("expected ErrAlreadyCompleted, got %v", err)
	}
}

func TestCompleteRejectsWrongToken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	if _, _, err := svc.EnsureToken(ctx, ""); err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}

	_, err := svc.Complete(ctx, "definitely-not-the-token", users.NewUserInput{
		Username: "admin", Email: "a@b.co", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	})
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}

	// The token must not be consumed by the failed attempt.
	if st, _ := svc.Status(ctx); st.Completed {
		t.Fatal("a failed Complete should not mark bootstrap as completed")
	}
}

func TestCompleteRejectsWhenNoTokenIssued(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	_, err := svc.Complete(ctx, "anything", users.NewUserInput{
		Username: "admin", Email: "a@b.co", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	})
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestCompleteValidatesUserInput(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)
	token, _, _ := svc.EnsureToken(ctx, "")

	_, err := svc.Complete(ctx, token, users.NewUserInput{
		Username: "admin", Email: "not-an-email", DisplayName: "X",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestCompleteForcesAdminRole(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)
	token, _, _ := svc.EnsureToken(ctx, "")

	id, err := svc.Complete(ctx, token, users.NewUserInput{
		Username: "viewer", Email: "viewer@example.com", DisplayName: "Viewer",
		Password: "longenoughpassword",
		Role:     users.RoleViewer, // caller claims viewer
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	u, err := users.NewRepository(svc.db).ByID(ctx, id)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if u.Role != users.RoleAdmin {
		t.Errorf("first account must be admin, got %s", u.Role)
	}
}

func TestEnsureTokenAfterCompletionIsNoOp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)
	token, _, _ := svc.EnsureToken(ctx, "")
	if _, err := svc.Complete(ctx, token, users.NewUserInput{
		Username: "admin", Email: "admin@example.com", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	t2, created, err := svc.EnsureToken(ctx, "")
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}
	if created || t2 != "" {
		t.Fatalf("expected no token after completion, got created=%v token=%q", created, t2)
	}
}

func TestEnsureTokenWithPresetSeedsHash(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	const preset = "from-env-token"
	token, created, err := svc.EnsureToken(ctx, preset)
	if err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}
	if created || token != "" {
		t.Fatalf("preset path must not surface a plaintext token "+
			"(created=%v token=%q)", created, token)
	}

	// The preset is now the valid completion token.
	if _, err := svc.Complete(ctx, preset, users.NewUserInput{
		Username: "admin", Email: "a@b.co", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	}); err != nil {
		t.Fatalf("Complete with preset: %v", err)
	}
}

func TestEnsureTokenPresetOverridesPreviousMint(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	// First boot without env → a random token is minted.
	random, _, err := svc.EnsureToken(ctx, "")
	if err != nil {
		t.Fatalf("EnsureToken (random): %v", err)
	}
	if random == "" {
		t.Fatal("expected a random token")
	}

	// Operator sets REDIVISOR_SETUP_TOKEN and restarts. The env value
	// is now the source of truth — the random token must not work.
	if _, _, err := svc.EnsureToken(ctx, "envtoken"); err != nil {
		t.Fatalf("EnsureToken (preset): %v", err)
	}
	if _, err := svc.Complete(ctx, random, users.NewUserInput{
		Username: "admin", Email: "a@b.co", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("old random token should now be rejected, got %v", err)
	}
	if _, err := svc.Complete(ctx, "envtoken", users.NewUserInput{
		Username: "admin", Email: "a@b.co", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	}); err != nil {
		t.Fatalf("Complete with env token: %v", err)
	}
}

func TestCompleteWithoutToken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newTestService(t)

	// CompleteWithoutToken bypasses the token check, but everything
	// else (admin-role enforcement, validation, bootstrap-completed
	// guard) must still apply.
	id, err := svc.CompleteWithoutToken(ctx, users.NewUserInput{
		Username: "admin", Email: "admin@example.com", DisplayName: "Admin",
		Password: "longenoughpassword",
	})
	if err != nil {
		t.Fatalf("CompleteWithoutToken: %v", err)
	}
	if id == "" {
		t.Fatal("empty user id")
	}

	// Second call should fail with ErrAlreadyCompleted.
	if _, err := svc.CompleteWithoutToken(ctx, users.NewUserInput{
		Username: "xyz", Email: "x@example.com", DisplayName: "X",
		Password: "longenoughpassword",
	}); !errors.Is(err, ErrAlreadyCompleted) {
		t.Fatalf("expected ErrAlreadyCompleted, got %v", err)
	}
}

func TestClockAndRandOverrides(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Build the store inline so we can pass overrides to the Service.
	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	fixedNow := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	svc := NewService(s.DB(), users.NewRepository(s.DB()),
		WithClock(func() time.Time { return fixedNow }),
	)
	token, _, _ := svc.EnsureToken(ctx, "")
	if _, err := svc.Complete(ctx, token, users.NewUserInput{
		Username: "admin", Email: "admin@example.com", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	st, _ := svc.Status(ctx)
	if !st.CompletedAt.Equal(fixedNow) {
		t.Errorf("CompletedAt = %v, want %v", st.CompletedAt, fixedNow)
	}
}
