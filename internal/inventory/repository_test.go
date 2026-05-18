package inventory

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
	"github.com/lee101570/redivisor/internal/store"
)

func newTestRepo(t *testing.T) (*Repository, *store.Store) {
	t.Helper()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if err := s.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	masterKey := make([]byte, rcrypto.MasterKeyLen)
	if _, err := io.ReadFull(rand.Reader, masterKey); err != nil {
		t.Fatalf("rand: %v", err)
	}
	cipher, err := rcrypto.NewCipher(masterKey)
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}

	return NewRepository(s.DB(), cipher), s
}

func TestCreateThenGetByID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	id, err := repo.Create(ctx, Instance{
		Name:     "prod-cache",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "10.0.0.1:6379", DB: 0},
		Tags:     []string{"prod", "cache"},
	}, Credentials{Password: "hunter2"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("Create returned empty ID")
	}

	got, creds, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Name != "prod-cache" {
		t.Errorf("Name = %q, want prod-cache", got.Name)
	}
	if got.Topology != TopologyStandalone {
		t.Errorf("Topology = %q", got.Topology)
	}
	cfg, ok := got.Config.(StandaloneConfig)
	if !ok {
		t.Fatalf("Config has wrong type %T", got.Config)
	}
	if cfg.Addr != "10.0.0.1:6379" || cfg.DB != 0 {
		t.Errorf("Config = %+v", cfg)
	}
	if creds.Password != "hunter2" {
		t.Errorf("credentials round-trip failed: %+v", creds)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "prod" || got.Tags[1] != "cache" {
		t.Errorf("Tags = %v", got.Tags)
	}
}

// TestEmptyTagsRoundTripsAsEmptySlice pins down the JSON contract the
// dashboard depends on: a tagless instance must come back as `[]`, not
// `null`. Returning a nil slice from splitTags used to crash the
// instances list page on `inst.tags.length`.
func TestEmptyTagsRoundTripsAsEmptySlice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	id, err := repo.Create(ctx, Instance{
		Name:     "no-tags",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, _, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Tags == nil {
		t.Fatalf("Tags must be non-nil even when empty (got nil)")
	}
	if len(got.Tags) != 0 {
		t.Errorf("Tags = %v, want empty slice", got.Tags)
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, inst := range list {
		if inst.ID == id && inst.Tags == nil {
			t.Errorf("List entry has nil Tags; want []string{}")
		}
	}
}

func TestCreateRejectsDuplicateName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	inst := Instance{
		Name:     "duplicate",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}
	if _, err := repo.Create(ctx, inst, Credentials{}); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	_, err := repo.Create(ctx, inst, Credentials{})
	if !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}
}

func TestGetByIDNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	_, _, err := repo.GetByID(ctx, "01HZZZZNOSUCHINSTANCE00000")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListExcludesSoftDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	a, _ := repo.Create(ctx, Instance{
		Name:     "alpha",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{})
	_, _ = repo.Create(ctx, Instance{
		Name:     "beta",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6380"},
	}, Credentials{})

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 || list[0].Name != "alpha" || list[1].Name != "beta" {
		t.Fatalf("expected sorted [alpha beta], got %+v", list)
	}

	if err := repo.SoftDelete(ctx, a); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	list, _ = repo.List(ctx)
	if len(list) != 1 || list[0].Name != "beta" {
		t.Fatalf("expected only [beta] after soft delete, got %+v", list)
	}

	if _, _, err := repo.GetByID(ctx, a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID after delete: expected ErrNotFound, got %v", err)
	}
}

func TestSoftDeleteUnknown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	if err := repo.SoftDelete(ctx, "01HZZZNOSUCH00000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCredentialsAADBindingPreventsRowSwap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, s := newTestRepo(t)

	idA, _ := repo.Create(ctx, Instance{
		Name:     "a",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{Password: "secretA"})
	idB, _ := repo.Create(ctx, Instance{
		Name:     "b",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6380"},
	}, Credentials{Password: "secretB"})

	// Swap the encrypted blobs at the SQL layer. AAD is bound to the
	// instance ID, so decryption must fail.
	if _, err := s.DB().ExecContext(ctx, `
		UPDATE instance_credentials
		   SET encrypted_blob =
		       (SELECT encrypted_blob FROM instance_credentials WHERE instance_id = ?)
		 WHERE instance_id = ?`, idA, idB); err != nil {
		t.Fatalf("manual swap: %v", err)
	}

	_, _, err := repo.GetByID(ctx, idB)
	if err == nil {
		t.Fatal("expected decryption error after row swap, got nil")
	}
}

func TestValidateRejectsBadInstances(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		inst Instance
	}{
		{"no name", Instance{Topology: TopologyStandalone, Config: StandaloneConfig{Addr: "x:1"}}},
		{"unknown topology", Instance{Name: "x", Topology: "fancy", Config: StandaloneConfig{Addr: "x:1"}}},
		{"nil config", Instance{Name: "x", Topology: TopologyStandalone}},
		{"empty standalone addr", Instance{Name: "x", Topology: TopologyStandalone, Config: StandaloneConfig{}}},
		{"empty cluster seeds", Instance{Name: "x", Topology: TopologyCluster, Config: ClusterConfig{}}},
		{"sentinel mismatch", Instance{Name: "x", Topology: TopologyStandalone, Config: SentinelConfig{MasterName: "m", Sentinels: []string{"a:1"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.inst.Validate(); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestRoundTripConfigJSON(t *testing.T) {
	t.Parallel()

	cases := []ConnectConfig{
		StandaloneConfig{Addr: "127.0.0.1:6379", DB: 1},
		SentinelConfig{MasterName: "mymaster", Sentinels: []string{"a:26379", "b:26379"}, DB: 0},
		ClusterConfig{Seeds: []string{"a:6379", "b:6379"}, ReadOnly: true},
	}
	for _, cfg := range cases {
		t.Run(string(cfg.topology()), func(t *testing.T) {
			raw, err := MarshalConfig(cfg)
			if err != nil {
				t.Fatalf("MarshalConfig: %v", err)
			}
			back, err := UnmarshalConfig(cfg.topology(), raw)
			if err != nil {
				t.Fatalf("UnmarshalConfig: %v", err)
			}
			if back.topology() != cfg.topology() {
				t.Fatalf("topology mismatch: %v vs %v", back.topology(), cfg.topology())
			}
		})
	}
}

func TestCustomIDGeneratorAndClock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fixedNow := time.Date(2026, 5, 13, 12, 0, 0, 0, time.UTC)

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer s.Close()
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	key := make([]byte, rcrypto.MasterKeyLen)
	_, _ = io.ReadFull(rand.Reader, key)
	cipher, _ := rcrypto.NewCipher(key)

	repo := NewRepository(s.DB(), cipher,
		WithClock(func() time.Time { return fixedNow }),
		WithIDGenerator(func() string { return "01HFIXEDIDXXXXXXXXXXXXXXXX" }),
	)
	id, err := repo.Create(ctx, Instance{
		Name:     "fixed",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != "01HFIXEDIDXXXXXXXXXXXXXXXX" {
		t.Fatalf("ID generator override failed: %q", id)
	}
	got, _, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if !got.CreatedAt.Equal(fixedNow) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, fixedNow)
	}
}

func TestUpdatePartialFieldsAndPreservesCredentials(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	id, err := repo.Create(ctx, Instance{
		Name:     "original",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379", DB: 0},
		Tags:     []string{"prod"},
	}, Credentials{Username: "alice", Password: "hunter2"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	newName := "renamed"
	newCfg := StandaloneConfig{Addr: "10.0.0.5:6390", DB: 2}
	newTags := []string{"staging", "cache"}
	if err := repo.Update(ctx, id, UpdateParams{
		Name:   &newName,
		Config: newCfg,
		Tags:   &newTags,
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, creds, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Name != "renamed" {
		t.Errorf("Name = %q", got.Name)
	}
	cfg := got.Config.(StandaloneConfig)
	if cfg.Addr != "10.0.0.5:6390" || cfg.DB != 2 {
		t.Errorf("Config = %+v", cfg)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "staging" || got.Tags[1] != "cache" {
		t.Errorf("Tags = %v", got.Tags)
	}
	if creds.Username != "alice" || creds.Password != "hunter2" {
		t.Errorf("credentials should be preserved when NewCreds is nil: %+v", creds)
	}
}

func TestUpdateRotatesCredentials(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	id, _ := repo.Create(ctx, Instance{
		Name:     "rotate-me",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{Password: "old"})

	rotated := Credentials{Username: "ops", Password: "fresh"}
	if err := repo.Update(ctx, id, UpdateParams{NewCreds: &rotated}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	_, creds, err := repo.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if creds.Username != "ops" || creds.Password != "fresh" {
		t.Errorf("credentials not rotated: %+v", creds)
	}
}

func TestUpdateClearsTagsWithEmptySlice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	id, _ := repo.Create(ctx, Instance{
		Name:     "tagged",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
		Tags:     []string{"prod", "cache"},
	}, Credentials{})

	empty := []string{}
	if err := repo.Update(ctx, id, UpdateParams{Tags: &empty}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, _, _ := repo.GetByID(ctx, id)
	if got.Tags == nil || len(got.Tags) != 0 {
		t.Errorf("Tags = %v, want empty slice", got.Tags)
	}
}

func TestUpdateRejectsDuplicateName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	_, _ = repo.Create(ctx, Instance{
		Name:     "alpha",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6379"},
	}, Credentials{})
	beta, _ := repo.Create(ctx, Instance{
		Name:     "beta",
		Topology: TopologyStandalone,
		Config:   StandaloneConfig{Addr: "127.0.0.1:6380"},
	}, Credentials{})

	clash := "alpha"
	err := repo.Update(ctx, beta, UpdateParams{Name: &clash})
	if !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}
}

func TestUpdateNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := newTestRepo(t)

	name := "doesnt-matter"
	err := repo.Update(ctx, "01HZZZZNOSUCHINSTANCE00000", UpdateParams{Name: &name})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
