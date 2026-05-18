package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"time"

	"github.com/klauspost/compress/zstd"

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

// RunOptions describes how a single backup should be executed.
type RunOptions struct {
	// TriggeredBy identifies the caller for audit purposes. Defaults
	// to "cli" when empty.
	TriggeredBy string
}

func (o RunOptions) defaulted() RunOptions {
	if o.TriggeredBy == "" {
		o.TriggeredBy = "cli"
	}
	return o
}

// EngineConfig wires the engine's collaborators.
type EngineConfig struct {
	Inventory *inventory.Repository
	Runs      *Repository
	Storage   storage.Storage
	Connector Connector
	// RetentionHook, when set, is called after a successful run so
	// rotation policies can drop stale backups. Failures are logged
	// by the hook itself — they MUST NOT abort the successful run.
	RetentionHook RetentionHook
	// Now defaults to time.Now. Override in tests.
	Now func() time.Time
}

// RetentionHook is the minimum slice of retention.Apply the engine
// needs. Kept here so the backup package doesn't have to import
// retention (which already imports backup-shaped types).
type RetentionHook interface {
	AfterRun(ctx context.Context, instanceID string)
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

	res, err := e.runOnce(ctx, runID, inst, creds)
	if err != nil {
		// Best-effort failure record. We deliberately swallow the Fail
		// error: the original cause is more useful to the caller, and
		// failing to mark "failed" is itself a degenerate case.
		_ = e.cfg.Runs.Fail(context.WithoutCancel(ctx), runID, err.Error())
		return RunResult{RunID: runID}, err
	}
	// Retention runs after the run-row has been committed as
	// succeeded. We use a detached context so a request-scope cancel
	// (eg. an HTTP client disconnecting) doesn't half-apply the
	// rotation — the run itself is already a fait accompli.
	if e.cfg.RetentionHook != nil {
		e.cfg.RetentionHook.AfterRun(context.WithoutCancel(ctx), inst.ID)
	}
	return res, nil
}

// runOnce performs the connect-dump-stream-commit dance and returns
// the bookkeeping required to close the run out as succeeded.
//
// The dump itself comes over Redis's replication socket via PSYNC, so
// the engine never needs filesystem access to the source host.
func (e *Engine) runOnce(
	ctx context.Context,
	runID string,
	inst *inventory.Instance,
	creds *inventory.Credentials,
) (RunResult, error) {
	client, err := e.cfg.Connector.Connect(ctx, *inst, *creds)
	if err != nil {
		return RunResult{}, fmt.Errorf("connect: %w", err)
	}
	defer client.Close()

	if err := e.cfg.Runs.MarkRunning(ctx, runID); err != nil {
		return RunResult{}, err
	}

	stream, err := client.DumpRDB(ctx)
	if err != nil {
		return RunResult{}, fmt.Errorf("dump RDB: %w", err)
	}
	defer stream.Close()

	objectKey := buildObjectKey(e.cfg.Now(), inst.ID, runID)

	// Compression pipeline: the RDB body comes off the wire
	// uncompressed, gets piped through a zstd encoder, then tee'd into
	// a SHA-256 hasher so the recorded checksum matches the *stored*
	// bytes (and therefore matches what /verify recomputes off disk).
	//
	// The producing goroutine is the encoder; the consuming goroutine
	// is Storage.Put. The io.Pipe gives us backpressure for free —
	// the encoder blocks when storage is slow, so we never buffer a
	// multi-GB RDB in memory.
	hasher := sha256.New()
	pr, pw := io.Pipe()
	encErrCh := make(chan error, 1)
	go func() {
		enc, encErr := zstd.NewWriter(pw)
		if encErr != nil {
			_ = pw.CloseWithError(fmt.Errorf("zstd writer: %w", encErr))
			encErrCh <- encErr
			return
		}
		_, copyErr := io.Copy(enc, stream)
		closeErr := enc.Close()
		// Close the pipe with whichever non-nil error landed first so
		// the storage side sees the original cause.
		var pipeErr error
		switch {
		case copyErr != nil:
			pipeErr = copyErr
		case closeErr != nil:
			pipeErr = closeErr
		}
		_ = pw.CloseWithError(pipeErr)
		encErrCh <- pipeErr
	}()

	// We can't predict the compressed length (zstd ratio depends on
	// the data), so always tell storage "stream until EOF".
	tee := io.TeeReader(pr, hasher)
	stat, putErr := e.cfg.Storage.Put(ctx, objectKey, tee, -1)
	encErr := <-encErrCh
	if encErr != nil {
		return RunResult{}, fmt.Errorf("compress RDB: %w", encErr)
	}
	if putErr != nil {
		return RunResult{}, fmt.Errorf("upload artifact: %w", putErr)
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))

	artID, err := e.cfg.Runs.Complete(ctx, runID, Artifact{
		RunID:        runID,
		StorageKind:  e.cfg.Storage.Kind(),
		ObjectKey:    objectKey,
		SizeBytes:    stat.Size,
		ChecksumAlgo: "sha256",
		ChecksumHex:  checksum,
		Compression:  CompressionZstd,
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

func buildObjectKey(now time.Time, instanceID, runID string) string {
	t := now.UTC()
	return path.Join(
		"redivisor",
		instanceID,
		strconv.Itoa(t.Year()),
		fmt.Sprintf("%02d", int(t.Month())),
		fmt.Sprintf("%02d", t.Day()),
		// .zst suffix makes the file self-describing — operators
		// pulling backups manually know to pipe through zstd -d
		// without consulting metadata.
		runID+".rdb.zst",
	)
}
