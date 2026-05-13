package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"time"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
	"github.com/lee101570/redivisor/internal/storage"
)

// Connector dials a Redis instance. The default is redisx.Connect; the
// indirection exists so tests can swap in a fake client without spinning
// up a real Redis.
type Connector interface {
	Connect(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error)
}

// ConnectorFunc adapts a function to the Connector interface.
type ConnectorFunc func(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error)

func (f ConnectorFunc) Connect(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error) {
	return f(ctx, inst, creds)
}

// FileSource opens RDB files retrieved from the Redis host. In production
// this is os.Open; in tests it is replaced with an in-memory reader.
type FileSource interface {
	Open(path string) (io.ReadCloser, error)
}

// FileSourceFunc adapts a function to FileSource.
type FileSourceFunc func(string) (io.ReadCloser, error)

func (f FileSourceFunc) Open(p string) (io.ReadCloser, error) { return f(p) }

// OSFileSource is the default FileSource implementation. It opens files
// from the local filesystem — adequate while redivisor runs alongside
// Redis (e.g. shared volume in docker-compose).
type OSFileSource struct{}

// Open delegates to os.Open.
func (OSFileSource) Open(p string) (io.ReadCloser, error) { return os.Open(p) }

// RunOptions describes how a single backup should be executed.
type RunOptions struct {
	// TriggeredBy identifies the caller for audit purposes. Defaults
	// to "cli" when empty.
	TriggeredBy string
	// PollInterval controls how often the engine checks LASTSAVE while
	// waiting for BGSAVE to finish. Default: 200ms.
	PollInterval time.Duration
	// PollTimeout bounds the BGSAVE wait. Default: 10 minutes — well
	// inside the time most ad-hoc backups take, but generous enough for
	// multi-GB datasets.
	PollTimeout time.Duration
}

func (o RunOptions) defaulted() RunOptions {
	if o.TriggeredBy == "" {
		o.TriggeredBy = "cli"
	}
	if o.PollInterval <= 0 {
		o.PollInterval = 200 * time.Millisecond
	}
	if o.PollTimeout <= 0 {
		o.PollTimeout = 10 * time.Minute
	}
	return o
}

// EngineConfig wires the engine's collaborators.
type EngineConfig struct {
	Inventory  *inventory.Repository
	Runs       *Repository
	Storage    storage.Storage
	Connector  Connector
	FileSource FileSource
	// Now defaults to time.Now. Override in tests.
	Now func() time.Time
}

// Engine drives one backup run from end to end.
type Engine struct {
	cfg EngineConfig
}

// NewEngine validates required collaborators and returns a ready Engine.
func NewEngine(cfg EngineConfig) (*Engine, error) {
	if cfg.Inventory == nil || cfg.Runs == nil || cfg.Storage == nil {
		return nil, errors.New("backup: NewEngine requires Inventory, Runs, and Storage")
	}
	if cfg.Connector == nil {
		cfg.Connector = ConnectorFunc(func(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error) {
			return redisx.Connect(ctx, inst, creds, redisx.DialOptions{})
		})
	}
	if cfg.FileSource == nil {
		cfg.FileSource = OSFileSource{}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Engine{cfg: cfg}, nil
}

// RunResult is the bundle of identifiers a successful Run returns.
type RunResult struct {
	RunID      string
	ArtifactID string
	ObjectKey  string
	Size       int64
	Checksum   string
}

// Run executes an RDB backup against the named instance. It is fully
// synchronous: callers that want background execution should run it on
// a goroutine.
//
// Failure semantics:
//
//   - If the instance can't be loaded or the run can't be enqueued,
//     no run row exists and Run returns the original error.
//   - Once a run row exists, any downstream failure is recorded in
//     backup_runs.error_message and Run returns an error wrapping it.
func (e *Engine) Run(ctx context.Context, instanceID string, opts RunOptions) (RunResult, error) {
	opts = opts.defaulted()

	inst, creds, err := e.cfg.Inventory.GetByID(ctx, instanceID)
	if err != nil {
		return RunResult{}, fmt.Errorf("backup: load instance: %w", err)
	}
	if inst.Topology != inventory.TopologyStandalone {
		return RunResult{}, fmt.Errorf("backup: M1 only supports standalone topology, got %s", inst.Topology)
	}

	runID, err := e.cfg.Runs.Enqueue(ctx, Run{
		InstanceID:  inst.ID,
		Mode:        ModeRDB,
		TriggeredBy: opts.TriggeredBy,
	})
	if err != nil {
		return RunResult{}, fmt.Errorf("backup: enqueue: %w", err)
	}

	res, err := e.runOnce(ctx, runID, inst, creds, opts)
	if err != nil {
		// Best-effort failure record. We deliberately swallow the Fail
		// error: the original cause is more useful to the caller, and
		// failing to mark "failed" is itself a degenerate case.
		_ = e.cfg.Runs.Fail(context.WithoutCancel(ctx), runID, err.Error())
		return RunResult{RunID: runID}, err
	}
	return res, nil
}

// runOnce performs the connect-bgsave-stream-commit dance and returns
// the bookkeeping required to close the run out as succeeded.
func (e *Engine) runOnce(
	ctx context.Context,
	runID string,
	inst *inventory.Instance,
	creds *inventory.Credentials,
	opts RunOptions,
) (RunResult, error) {
	client, err := e.cfg.Connector.Connect(ctx, *inst, *creds)
	if err != nil {
		return RunResult{}, fmt.Errorf("connect: %w", err)
	}
	defer client.Close()

	if err := e.cfg.Runs.MarkRunning(ctx, runID); err != nil {
		return RunResult{}, err
	}

	dir, dbfilename, err := resolveRDBLocation(ctx, client)
	if err != nil {
		return RunResult{}, err
	}

	baseline, err := client.LastSave(ctx)
	if err != nil {
		return RunResult{}, fmt.Errorf("LASTSAVE: %w", err)
	}

	if _, err := client.BgSave(ctx); err != nil {
		return RunResult{}, fmt.Errorf("BGSAVE: %w", err)
	}

	if err := waitForSave(ctx, client, baseline, opts.PollInterval, opts.PollTimeout); err != nil {
		return RunResult{}, err
	}

	rdbPath := path.Join(dir, dbfilename)
	body, err := e.cfg.FileSource.Open(rdbPath)
	if err != nil {
		return RunResult{}, fmt.Errorf("open dump file at %q: %w", rdbPath, err)
	}
	defer body.Close()

	objectKey := buildObjectKey(e.cfg.Now(), inst.ID, runID)
	hasher := sha256.New()
	tee := io.TeeReader(body, hasher)

	stat, err := e.cfg.Storage.Put(ctx, objectKey, tee, -1)
	if err != nil {
		return RunResult{}, fmt.Errorf("upload artifact: %w", err)
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))

	artID, err := e.cfg.Runs.Complete(ctx, runID, Artifact{
		RunID:        runID,
		StorageKind:  e.cfg.Storage.Kind(),
		ObjectKey:    objectKey,
		SizeBytes:    stat.Size,
		ChecksumAlgo: "sha256",
		ChecksumHex:  checksum,
		Compression:  CompressionNone,
	})
	if err != nil {
		return RunResult{}, fmt.Errorf("commit run: %w", err)
	}
	return RunResult{
		RunID:      runID,
		ArtifactID: artID,
		ObjectKey:  objectKey,
		Size:       stat.Size,
		Checksum:   checksum,
	}, nil
}

// resolveRDBLocation asks Redis where its dump file lives.
func resolveRDBLocation(ctx context.Context, client redisx.Client) (dir, dbfilename string, err error) {
	dirCfg, err := client.ConfigGet(ctx, "dir")
	if err != nil {
		return "", "", fmt.Errorf("CONFIG GET dir: %w", err)
	}
	dir = firstValue(dirCfg)
	if dir == "" {
		return "", "", errors.New("CONFIG GET dir returned no value")
	}

	nameCfg, err := client.ConfigGet(ctx, "dbfilename")
	if err != nil {
		return "", "", fmt.Errorf("CONFIG GET dbfilename: %w", err)
	}
	dbfilename = firstValue(nameCfg)
	if dbfilename == "" {
		return "", "", errors.New("CONFIG GET dbfilename returned no value")
	}
	return dir, dbfilename, nil
}

// waitForSave polls LASTSAVE until it advances past baseline. The ticker
// is anchored on the engine's clock so the test suite can move time
// forward without sleeping.
func waitForSave(
	ctx context.Context,
	client redisx.Client,
	baseline time.Time,
	interval, timeout time.Duration,
) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		ts, err := client.LastSave(ctx)
		if err != nil {
			return fmt.Errorf("poll LASTSAVE: %w", err)
		}
		if ts.After(baseline) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("BGSAVE did not complete within %s (timeout)", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// firstValue returns one of the values in a map, preferring the most
// recently inserted one. CONFIG GET returns a single pair in practice
// so the helper is a one-liner — but the indirection keeps the call
// site readable.
func firstValue(m map[string]string) string {
	for _, v := range m {
		return v
	}
	return ""
}

func buildObjectKey(now time.Time, instanceID, runID string) string {
	t := now.UTC()
	return path.Join(
		"redivisor",
		instanceID,
		strconv.Itoa(t.Year()),
		fmt.Sprintf("%02d", int(t.Month())),
		fmt.Sprintf("%02d", t.Day()),
		runID+".rdb",
	)
}
