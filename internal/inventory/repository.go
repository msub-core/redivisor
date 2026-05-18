package inventory

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	rcrypto "github.com/lee101570/redivisor/internal/crypto"
)

// Sentinel errors. Callers should match with errors.Is.
var (
	ErrNotFound      = errors.New("inventory: instance not found")
	ErrAlreadyExists = errors.New("inventory: instance with that name already exists")
)

// Repository persists inventory.Instance values to the metadata DB,
// sealing and unsealing credentials with internal/crypto.
//
// Repository is safe for concurrent use as long as the underlying
// *sql.DB is — SQLite serializes writes via the single open connection
// we keep in package store.
type Repository struct {
	db     *sql.DB
	cipher *rcrypto.Cipher

	// now defaults to time.Now but is swappable for deterministic tests.
	now func() time.Time
	// newID defaults to a monotonic ULID generator but is swappable for
	// deterministic tests.
	newID func() string
}

// Option configures a Repository.
type Option func(*Repository)

// WithClock overrides the clock used for created_at/updated_at.
func WithClock(now func() time.Time) Option { return func(r *Repository) { r.now = now } }

// WithIDGenerator overrides the ID generator. By default IDs are
// monotonic ULIDs.
func WithIDGenerator(gen func() string) Option { return func(r *Repository) { r.newID = gen } }

// NewRepository builds a Repository.
func NewRepository(db *sql.DB, cipher *rcrypto.Cipher, opts ...Option) *Repository {
	r := &Repository{
		db:     db,
		cipher: cipher,
		now:    time.Now,
		newID:  defaultIDGenerator(),
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// defaultIDGenerator returns a function that produces ULIDs with strict
// monotonicity within the same millisecond. The generator captures its
// own entropy source so callers do not need to thread a *rand.Rand.
func defaultIDGenerator() func() string {
	entropy := ulid.Monotonic(rand.Reader, 0)
	return func() string {
		return ulid.MustNew(ulid.Now(), entropy).String()
	}
}

// Create persists a new instance and its credentials in a single
// transaction. ID is assigned when inst.ID is empty.
func (r *Repository) Create(ctx context.Context, inst Instance, creds Credentials) (string, error) {
	if err := inst.Validate(); err != nil {
		return "", err
	}
	if inst.ID == "" {
		inst.ID = r.newID()
	}
	now := r.now().UTC().Format(time.RFC3339Nano)

	cfgJSON, err := MarshalConfig(inst.Config)
	if err != nil {
		return "", fmt.Errorf("inventory: marshal config: %w", err)
	}

	credsJSON, err := json.Marshal(creds)
	if err != nil {
		return "", fmt.Errorf("inventory: marshal credentials: %w", err)
	}
	sealed, err := r.cipher.Seal(credsJSON, credentialsAAD(inst.ID))
	if err != nil {
		return "", fmt.Errorf("inventory: seal credentials: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("inventory: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO instances(id, name, topology, config_json, tls_config_json, tags, created_at, updated_at)
		 VALUES (?, ?, ?, ?, NULL, ?, ?, ?)`,
		inst.ID, inst.Name, string(inst.Topology), string(cfgJSON),
		joinTags(inst.Tags), now, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, inst.Name)
		}
		return "", fmt.Errorf("inventory: insert instance: %w", err)
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO instance_credentials(instance_id, encrypted_blob, key_id, rotated_at)
		 VALUES (?, ?, ?, ?)`,
		inst.ID, sealed, r.cipher.KeyID(), now,
	)
	if err != nil {
		return "", fmt.Errorf("inventory: insert credentials: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("inventory: commit: %w", err)
	}
	return inst.ID, nil
}

// GetByID loads an instance and decrypts its credentials.
func (r *Repository) GetByID(ctx context.Context, id string) (*Instance, *Credentials, error) {
	return r.lookup(ctx, "id = ? AND deleted_at IS NULL", id)
}

// GetByName loads an instance by its unique name.
func (r *Repository) GetByName(ctx context.Context, name string) (*Instance, *Credentials, error) {
	return r.lookup(ctx, "name = ? AND deleted_at IS NULL", name)
}

func (r *Repository) lookup(ctx context.Context, where string, arg any) (*Instance, *Credentials, error) {
	const q = `SELECT i.id, i.name, i.topology, i.config_json, i.tags,
                      i.created_at, i.updated_at, i.deleted_at,
                      c.encrypted_blob
               FROM instances i
               LEFT JOIN instance_credentials c ON c.instance_id = i.id
               WHERE %s`
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(q, where), arg)

	var (
		inst         Instance
		topology     string
		configJSON   string
		tags         sql.NullString
		createdAt    string
		updatedAt    string
		deletedAt    sql.NullString
		encryptedRaw []byte
	)
	if err := row.Scan(
		&inst.ID, &inst.Name, &topology, &configJSON, &tags,
		&createdAt, &updatedAt, &deletedAt, &encryptedRaw,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, fmt.Errorf("inventory: query: %w", err)
	}

	inst.Topology = Topology(topology)
	cfg, err := UnmarshalConfig(inst.Topology, []byte(configJSON))
	if err != nil {
		return nil, nil, err
	}
	inst.Config = cfg
	inst.Tags = splitTags(tags.String)

	if inst.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, nil, fmt.Errorf("inventory: parse created_at: %w", err)
	}
	if inst.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return nil, nil, fmt.Errorf("inventory: parse updated_at: %w", err)
	}
	if deletedAt.Valid {
		t, err := parseTime(deletedAt.String)
		if err != nil {
			return nil, nil, fmt.Errorf("inventory: parse deleted_at: %w", err)
		}
		inst.DeletedAt = &t
	}

	creds := &Credentials{}
	if len(encryptedRaw) > 0 {
		plain, err := r.cipher.Open(encryptedRaw, credentialsAAD(inst.ID))
		if err != nil {
			return nil, nil, fmt.Errorf("inventory: decrypt credentials: %w", err)
		}
		if err := json.Unmarshal(plain, creds); err != nil {
			return nil, nil, fmt.Errorf("inventory: decode credentials: %w", err)
		}
	}

	return &inst, creds, nil
}

// List returns every active (not soft-deleted) instance, ordered by name.
// Credentials are not returned; the typical caller (list view) does not
// need them and we keep secrets close to where they are used.
func (r *Repository) List(ctx context.Context) ([]Instance, error) {
	const q = `SELECT id, name, topology, config_json, tags, created_at, updated_at
               FROM instances
               WHERE deleted_at IS NULL
               ORDER BY name ASC`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("inventory: list: %w", err)
	}
	defer rows.Close()

	out := make([]Instance, 0, 16)
	for rows.Next() {
		var (
			inst       Instance
			topology   string
			configJSON string
			tags       sql.NullString
			createdAt  string
			updatedAt  string
		)
		if err := rows.Scan(&inst.ID, &inst.Name, &topology, &configJSON, &tags, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("inventory: scan: %w", err)
		}
		inst.Topology = Topology(topology)
		cfg, err := UnmarshalConfig(inst.Topology, []byte(configJSON))
		if err != nil {
			return nil, err
		}
		inst.Config = cfg
		inst.Tags = splitTags(tags.String)
		if inst.CreatedAt, err = parseTime(createdAt); err != nil {
			return nil, fmt.Errorf("inventory: parse created_at: %w", err)
		}
		if inst.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, fmt.Errorf("inventory: parse updated_at: %w", err)
		}
		out = append(out, inst)
	}
	return out, rows.Err()
}

// UpdateParams describes the fields that an Update call may change. Any
// nil pointer means "leave this field as-is" — so callers can do a
// partial update without first loading the row. Tags are passed as a
// non-nil slice (use an empty slice to clear all tags).
type UpdateParams struct {
	Name     *string
	Config   ConnectConfig
	Tags     *[]string
	NewCreds *Credentials
}

// Update mutates an existing, non-deleted instance. Credentials are only
// touched when NewCreds is non-nil; passing nil leaves the encrypted
// blob in place so the UI can offer "blank password = unchanged".
//
// Returns ErrNotFound if the instance does not exist (or is
// soft-deleted) and ErrAlreadyExists if a rename collides with another
// active instance.
func (r *Repository) Update(ctx context.Context, id string, params UpdateParams) error {
	if id == "" {
		return errors.New("inventory: id is required")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("inventory: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Load the current row inside the transaction so concurrent writers
	// can't race past us. We only need the fields we may overwrite.
	var (
		currentName     string
		currentTopology string
		currentConfig   string
		currentTags     sql.NullString
	)
	err = tx.QueryRowContext(ctx,
		`SELECT name, topology, config_json, tags
		 FROM instances
		 WHERE id = ? AND deleted_at IS NULL`,
		id,
	).Scan(&currentName, &currentTopology, &currentConfig, &currentTags)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("inventory: load instance: %w", err)
	}

	name := currentName
	if params.Name != nil {
		name = *params.Name
	}
	topology := Topology(currentTopology)
	cfg, err := UnmarshalConfig(topology, []byte(currentConfig))
	if err != nil {
		return err
	}
	if params.Config != nil {
		if params.Config.topology() != topology {
			return fmt.Errorf("inventory: config topology %q does not match instance topology %q",
				params.Config.topology(), topology)
		}
		cfg = params.Config
	}
	tags := splitTags(currentTags.String)
	if params.Tags != nil {
		tags = *params.Tags
	}

	merged := Instance{
		ID:       id,
		Name:     name,
		Topology: topology,
		Config:   cfg,
		Tags:     tags,
	}
	if err := merged.Validate(); err != nil {
		return err
	}

	cfgJSON, err := MarshalConfig(cfg)
	if err != nil {
		return fmt.Errorf("inventory: marshal config: %w", err)
	}

	now := r.now().UTC().Format(time.RFC3339Nano)
	_, err = tx.ExecContext(ctx,
		`UPDATE instances
		 SET name = ?, config_json = ?, tags = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		name, string(cfgJSON), joinTags(tags), now, id,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %s", ErrAlreadyExists, name)
		}
		return fmt.Errorf("inventory: update instance: %w", err)
	}

	if params.NewCreds != nil {
		credsJSON, err := json.Marshal(*params.NewCreds)
		if err != nil {
			return fmt.Errorf("inventory: marshal credentials: %w", err)
		}
		sealed, err := r.cipher.Seal(credsJSON, credentialsAAD(id))
		if err != nil {
			return fmt.Errorf("inventory: seal credentials: %w", err)
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE instance_credentials
			 SET encrypted_blob = ?, key_id = ?, rotated_at = ?
			 WHERE instance_id = ?`,
			sealed, r.cipher.KeyID(), now, id,
		)
		if err != nil {
			return fmt.Errorf("inventory: update credentials: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("inventory: commit: %w", err)
	}
	return nil
}

// SoftDelete marks an instance as deleted without removing the row. The
// underlying credentials remain encrypted at rest until the row is
// hard-deleted by a future GC.
func (r *Repository) SoftDelete(ctx context.Context, id string) error {
	now := r.now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx,
		`UPDATE instances SET deleted_at = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		now, now, id,
	)
	if err != nil {
		return fmt.Errorf("inventory: soft delete: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("inventory: rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func credentialsAAD(instanceID string) string {
	return "redivisor.instance_credentials:" + instanceID
}

func joinTags(tags []string) sql.NullString {
	if len(tags) == 0 {
		return sql.NullString{}
	}
	return sql.NullString{String: strings.Join(tags, ","), Valid: true}
}

func splitTags(raw string) []string {
	// Always return a non-nil slice so JSON serialisation produces
	// `[]` rather than `null` — the dashboard treats tags as a list
	// and would otherwise crash on a missing length.
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := parts[:0]
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseTime(raw string) (time.Time, error) {
	// We always write with RFC3339Nano; accept RFC3339 as fallback for
	// hand-edited rows.
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, raw)
}

// isUniqueViolation matches modernc.org/sqlite's error text. Wrapping
// errors.Is checks would be nicer; the driver does not expose typed
// codes for unique-violation cleanly, so a substring check is what we
// have until that changes.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "constraint failed: UNIQUE")
}
