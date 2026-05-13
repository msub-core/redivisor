// Package storage abstracts the destinations redivisor writes backup
// artifacts to. M1 ships a local-filesystem adapter; S3, SFTP, and
// WebDAV land in M2 behind the same interface.
//
// The interface is deliberately small: redivisor streams every artifact
// from end to end, so adapters only need to expose Put/Get/Stat/List/
// Delete primitives that handle io.Reader/io.Writer pipelines.
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound is returned by Stat/Get/Delete when the requested object
// does not exist. Callers should match with errors.Is.
var ErrNotFound = errors.New("storage: object not found")

// Stat is a minimal description of an object on the backing store. It
// intentionally avoids storage-specific fields like ETag or HTTP
// metadata; adapters that have those keep them internally.
type Stat struct {
	Key     string
	Size    int64
	ModTime time.Time
}

// Storage is the common interface for every backup target. All methods
// are context-aware and must respect cancellation.
type Storage interface {
	// Kind returns a stable identifier for the adapter implementation
	// (e.g. "local", "s3"). It is persisted alongside each artifact so
	// operators can find an object even after the originating storage
	// target is renamed.
	Kind() string

	// Put writes data under key, returning the Stat of the new object.
	// size is the expected byte count; adapters may use it to optimise
	// (e.g. set Content-Length) but must still tolerate streaming when
	// it is unknown — pass -1 in that case.
	Put(ctx context.Context, key string, r io.Reader, size int64) (Stat, error)

	// Get returns a reader for key. The caller MUST Close the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, Stat, error)

	// Stat returns metadata for key without downloading the body.
	Stat(ctx context.Context, key string) (Stat, error)

	// List returns every object under prefix. The empty prefix matches
	// every object. Results are not guaranteed to be sorted.
	List(ctx context.Context, prefix string) ([]Stat, error)

	// Delete removes the object. Returns ErrNotFound if it didn't exist.
	Delete(ctx context.Context, key string) error
}
