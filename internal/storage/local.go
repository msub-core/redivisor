package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LocalConfig configures the local-filesystem adapter.
type LocalConfig struct {
	// BaseDir is the root every key is written under. It is created
	// (with parents) when it does not exist.
	BaseDir string
	// FsyncOnWrite forces fsync(2) on the new file and its parent
	// directory before Put returns. Trades a bit of latency for
	// durability across power loss; recommended for production.
	FsyncOnWrite bool
}

// Local writes objects to a directory tree under BaseDir. Keys are
// treated as relative paths and are validated to prevent traversal
// outside BaseDir.
type Local struct {
	cfg LocalConfig
}

// NewLocal constructs a local-filesystem storage adapter. BaseDir is
// created with 0o750 permissions if it does not exist.
func NewLocal(cfg LocalConfig) (*Local, error) {
	if cfg.BaseDir == "" {
		return nil, errors.New("storage/local: BaseDir is required")
	}
	abs, err := filepath.Abs(cfg.BaseDir)
	if err != nil {
		return nil, fmt.Errorf("storage/local: resolve base dir: %w", err)
	}
	cfg.BaseDir = abs
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("storage/local: create base dir: %w", err)
	}
	return &Local{cfg: cfg}, nil
}

// Kind reports the adapter identifier persisted with each artifact.
func (l *Local) Kind() string { return "local" }

// resolveKey turns a logical key into a clean absolute path under
// BaseDir, rejecting traversal attempts.
func (l *Local) resolveKey(key string) (string, error) {
	if key == "" {
		return "", errors.New("storage/local: empty key")
	}
	// Reject absolute keys outright — keys are always relative.
	if strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return "", fmt.Errorf("storage/local: key must be a relative POSIX path: %q", key)
	}
	cleaned := filepath.Clean(filepath.FromSlash(key))
	if cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("storage/local: refusing to step outside base dir: %q", key)
	}
	full := filepath.Join(l.cfg.BaseDir, cleaned)
	// Defence in depth: make sure the join didn't escape.
	rel, err := filepath.Rel(l.cfg.BaseDir, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("storage/local: refusing to step outside base dir: %q", key)
	}
	return full, nil
}

// Put streams r into key, fsync'ing on close when configured. Writes
// are atomic: data lands in a sibling "<file>.tmp" first and is renamed
// over the destination once the body has flushed.
func (l *Local) Put(ctx context.Context, key string, r io.Reader, _ int64) (Stat, error) {
	full, err := l.resolveKey(key)
	if err != nil {
		return Stat{}, err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return Stat{}, fmt.Errorf("storage/local: mkdir: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(full), filepath.Base(full)+".tmp-*")
	if err != nil {
		return Stat{}, fmt.Errorf("storage/local: temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		// Best-effort cleanup if anything below errors out before rename.
		_ = os.Remove(tmpPath)
	}()

	written, err := copyWithContext(ctx, tmp, r)
	if err != nil {
		_ = tmp.Close()
		return Stat{}, err
	}

	if l.cfg.FsyncOnWrite {
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			return Stat{}, fmt.Errorf("storage/local: fsync: %w", err)
		}
	}
	if err := tmp.Close(); err != nil {
		return Stat{}, fmt.Errorf("storage/local: close: %w", err)
	}

	if err := os.Rename(tmpPath, full); err != nil {
		return Stat{}, fmt.Errorf("storage/local: rename: %w", err)
	}

	if l.cfg.FsyncOnWrite {
		if err := fsyncDir(filepath.Dir(full)); err != nil {
			return Stat{}, fmt.Errorf("storage/local: fsync dir: %w", err)
		}
	}

	info, err := os.Stat(full)
	if err != nil {
		return Stat{}, fmt.Errorf("storage/local: stat after write: %w", err)
	}
	_ = written // already reflected in info.Size()
	return statFromInfo(key, info), nil
}

// Get opens key for streaming reads.
func (l *Local) Get(_ context.Context, key string) (io.ReadCloser, Stat, error) {
	full, err := l.resolveKey(key)
	if err != nil {
		return nil, Stat{}, err
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Stat{}, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return nil, Stat{}, fmt.Errorf("storage/local: open: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, Stat{}, fmt.Errorf("storage/local: stat: %w", err)
	}
	return f, statFromInfo(key, info), nil
}

// Stat returns metadata for key without opening the file body.
func (l *Local) Stat(_ context.Context, key string) (Stat, error) {
	full, err := l.resolveKey(key)
	if err != nil {
		return Stat{}, err
	}
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Stat{}, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return Stat{}, fmt.Errorf("storage/local: stat: %w", err)
	}
	return statFromInfo(key, info), nil
}

// List walks BaseDir under prefix and returns Stat for every regular
// file. Directories are not returned.
func (l *Local) List(_ context.Context, prefix string) ([]Stat, error) {
	root := l.cfg.BaseDir
	cleanPrefix := ""
	if prefix != "" {
		full, err := l.resolveKey(prefix)
		// A prefix that points to a directory is fine; resolveKey only
		// fails on traversal-like inputs, which we want to keep
		// rejecting here too.
		if err != nil {
			return nil, err
		}
		info, statErr := os.Stat(full)
		switch {
		case errors.Is(statErr, fs.ErrNotExist):
			return nil, nil
		case statErr != nil:
			return nil, fmt.Errorf("storage/local: stat prefix: %w", statErr)
		case info.IsDir():
			root = full
		default:
			cleanPrefix = filepath.Base(full)
			root = filepath.Dir(full)
		}
	}

	out := make([]Stat, 0, 16)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if cleanPrefix != "" && !strings.HasPrefix(d.Name(), cleanPrefix) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(l.cfg.BaseDir, path)
		if err != nil {
			return err
		}
		out = append(out, statFromInfo(filepath.ToSlash(rel), info))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("storage/local: walk: %w", err)
	}
	return out, nil
}

// Delete removes the object at key.
func (l *Local) Delete(_ context.Context, key string) error {
	full, err := l.resolveKey(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %s", ErrNotFound, key)
	case err != nil:
		return fmt.Errorf("storage/local: remove: %w", err)
	}
	return nil
}

func statFromInfo(key string, info fs.FileInfo) Stat {
	return Stat{
		Key:     key,
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}
}

// copyWithContext copies r → w while respecting ctx cancellation. The
// stdlib io.Copy doesn't take a context; we wrap it by polling between
// 32 KiB chunks, which keeps overhead negligible while still bounding
// the cancellation latency to a single buffer fill.
func copyWithContext(ctx context.Context, w io.Writer, r io.Reader) (int64, error) {
	const bufSize = 32 * 1024
	buf := make([]byte, bufSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := r.Read(buf)
		if n > 0 {
			written, werr := w.Write(buf[:n])
			total += int64(written)
			if werr != nil {
				return total, fmt.Errorf("storage/local: write: %w", werr)
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		switch {
		case errors.Is(err, io.EOF):
			return total, nil
		case err != nil:
			return total, fmt.Errorf("storage/local: read: %w", err)
		}
	}
}

// fsyncDir opens dir and calls Sync. Required after rename(2) on Linux
// to make the directory entry durable. macOS does not need it, but
// calling Sync there is harmless.
func fsyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
