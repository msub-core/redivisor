// Package backup owns redivisor's backup domain: the lifecycle of a
// BackupRun, its produced artifacts, and the repository that persists
// them. The actual execution engine (BGSAVE, dump-file retrieval,
// streaming uploads) is wired up in engine.go in a follow-up commit.
package backup

import (
	"errors"
	"fmt"
	"time"
)

// Sentinel errors. Callers should match with errors.Is.
var (
	ErrNotFound = errors.New("backup: run not found")
)

// Mode picks the backup algorithm.
type Mode string

const (
	// ModeRDB triggers BGSAVE on the source and ships the resulting
	// dump.rdb. Available from M1.
	ModeRDB Mode = "rdb"
	// ModeDump scans the keyspace and serialises individual keys via
	// DUMP/RESTORE. Wired up in M3.
	ModeDump Mode = "dump"
)

// Validate reports whether the mode is one redivisor knows about.
func (m Mode) Validate() error {
	switch m {
	case ModeRDB, ModeDump:
		return nil
	default:
		return fmt.Errorf("backup: unknown mode %q", m)
	}
}

// Status is the lifecycle state of a BackupRun.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

// IsTerminal reports whether the status is final.
func (s Status) IsTerminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCanceled:
		return true
	default:
		return false
	}
}

// Compression covers how artifact bodies are stored. M1 always uses
// CompressionNone; M2 introduces CompressionZstd.
type Compression string

const (
	CompressionNone Compression = "none"
	CompressionZstd Compression = "zstd"
)

// Run is the persistent record of a single backup attempt.
type Run struct {
	ID              string
	InstanceID      string
	ScheduleID      string // empty when triggered ad-hoc
	StorageTargetID string // empty until M2's storage_targets table lands
	Mode            Mode
	Status          Status
	StartedAt       *time.Time
	FinishedAt      *time.Time
	BytesTotal      int64
	ArtifactsCount  int
	ErrorMessage    string
	TriggeredBy     string // "cli" / "api" / "schedule:<id>" / "user:<id>"
	MetadataJSON    string
	CreatedAt       time.Time
}

// Artifact is one produced object — typically a single RDB file in M1;
// Cluster backups (M3) emit one Artifact per master node bundled into a
// single Run.
type Artifact struct {
	ID              string
	RunID           string
	NodeLabel       string // empty for non-cluster
	StorageKind     string // "local" / "s3" / ...
	StorageTargetID string // empty in M1
	ObjectKey       string
	SizeBytes       int64
	ChecksumAlgo    string // typically "sha256"
	ChecksumHex     string
	Compression     Compression
	CreatedAt       time.Time
}
