package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/backup"
	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/storage"
)

// BackupsHandler serves the backup endpoints. Backup creation is mounted
// under an instance (POST /instances/{id}/backups); listing and lookup
// live at the top-level /backups subtree.
type BackupsHandler struct {
	runs    *backup.Repository
	engine  *backup.Engine
	storage storage.Storage
}

// NewBackupsHandler builds the handler. storage may be nil — the
// verify endpoint reports 503 in that case.
func NewBackupsHandler(runs *backup.Repository, engine *backup.Engine, store storage.Storage) *BackupsHandler {
	return &BackupsHandler{runs: runs, engine: engine, storage: store}
}

// Routes returns the /backups subtree (list + get + verify). The
// create endpoint is registered separately by the router under
// /instances/{id}/backups so its path reflects the parent resource.
func (h *BackupsHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
	r.Post("/{id}/verify", h.verify)
	return r
}

// CreateForInstance is the handler for POST /instances/{id}/backups.
//
// M1 runs the backup synchronously inside the request. That is fine for
// the small datasets M1 targets; the async job queue in M2 will move
// long-running backups off the request path.
func (h *BackupsHandler) CreateForInstance(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")

	var req createBackupRequest
	if r.ContentLength > 0 {
		if err := DecodeJSON(r, &req); err != nil {
			writeDecodeError(w, r, err)
			return
		}
	}
	triggeredBy := req.TriggeredBy
	if triggeredBy == "" {
		triggeredBy = "api"
	}

	res, err := h.engine.Run(r.Context(), instanceID, backup.RunOptions{
		TriggeredBy: triggeredBy,
	})
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		// The run row may still exist (failure recorded). Surface its id
		// so the caller can GET /backups/{id} for the full error detail.
		if res.RunID != "" {
			WriteError(w, r, http.StatusBadGateway, "backup_failed",
				"backup run "+res.RunID+" failed: "+err.Error())
			return
		}
		WriteError(w, r, http.StatusBadRequest, "backup_failed", err.Error())
		return
	}

	WriteJSON(w, r, http.StatusCreated, runResultDTO{
		RunID:      res.RunID,
		ArtifactID: res.ArtifactID,
		ObjectKey:  res.ObjectKey,
		SizeBytes:  res.Size,
		Checksum:   res.Checksum,
	})
}

func (h *BackupsHandler) list(w http.ResponseWriter, r *http.Request) {
	instanceID := r.URL.Query().Get("instance")
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			WriteValidationError(w, r, "invalid query", map[string]string{
				"limit": "must be a positive integer",
			})
			return
		}
		limit = n
	}

	runs, err := h.runs.ListRecent(r.Context(), instanceID, limit)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	out := make([]backupRunDTO, 0, len(runs))
	for _, run := range runs {
		out = append(out, toRunDTO(run))
	}
	WriteJSON(w, r, http.StatusOK, out)
}

func (h *BackupsHandler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	run, artifacts, err := h.runs.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, backup.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "backup run not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	dto := toRunDTO(*run)
	dto.Artifacts = make([]backupArtifactDTO, 0, len(artifacts))
	for _, a := range artifacts {
		dto.Artifacts = append(dto.Artifacts, toArtifactDTO(a))
	}
	WriteJSON(w, r, http.StatusOK, dto)
}

// verify re-reads the stored object for a run, re-computes its
// SHA-256, and compares to what the engine recorded at write time.
// Catches silent corruption (bit-rot on the storage side) and any
// engine bug that ever lets the hasher and writer drift.
//
// The hash is over the *stored* bytes (post-compression) so a verify
// pass doesn't have to decompress — both halves are O(file size on
// disk).
func (h *BackupsHandler) verify(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "verify_unavailable",
			"verify endpoint requires a storage adapter")
		return
	}
	id := chi.URLParam(r, "id")
	run, artifacts, err := h.runs.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, backup.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "backup run not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if len(artifacts) == 0 {
		WriteError(w, r, http.StatusConflict, "no_artifact",
			"this run has no artifact to verify (likely a failed run)")
		return
	}
	art := artifacts[0]

	// Bound the read — verify on a multi-GB backup is expected to
	// take a while, but we'd rather surface a 504 than queue a slow
	// request behind an unresponsive storage backend forever.
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	body, stat, err := h.storage.Get(ctx, art.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, r, http.StatusGone, "artifact_missing",
				"the stored object for this run is no longer present")
			return
		}
		WriteError(w, r, http.StatusBadGateway, "storage_get_failed", err.Error())
		return
	}
	defer body.Close()

	hasher := sha256.New()
	n, err := io.Copy(hasher, body)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "storage_read_failed", err.Error())
		return
	}
	computed := hex.EncodeToString(hasher.Sum(nil))

	WriteJSON(w, r, http.StatusOK, verifyResultDTO{
		RunID:          run.ID,
		ObjectKey:      art.ObjectKey,
		ExpectedSHA256: art.ChecksumHex,
		ComputedSHA256: computed,
		ChecksumMatch:  computed == art.ChecksumHex,
		StoredBytes:    stat.Size,
		ReadBytes:      n,
		Compression:    string(art.Compression),
	})
}

// --- DTOs ---

type createBackupRequest struct {
	TriggeredBy string `json:"triggered_by"`
}

type verifyResultDTO struct {
	RunID          string `json:"run_id"`
	ObjectKey      string `json:"object_key"`
	ExpectedSHA256 string `json:"expected_sha256"`
	ComputedSHA256 string `json:"computed_sha256"`
	ChecksumMatch  bool   `json:"checksum_match"`
	StoredBytes    int64  `json:"stored_bytes"`
	ReadBytes      int64  `json:"read_bytes"`
	Compression    string `json:"compression"`
}

type runResultDTO struct {
	RunID      string `json:"run_id"`
	ArtifactID string `json:"artifact_id"`
	ObjectKey  string `json:"object_key"`
	SizeBytes  int64  `json:"size_bytes"`
	Checksum   string `json:"checksum"`
}

type backupRunDTO struct {
	ID             string              `json:"id"`
	InstanceID     string              `json:"instance_id"`
	Mode           string              `json:"mode"`
	Status         string              `json:"status"`
	BytesTotal     int64               `json:"bytes_total"`
	ArtifactsCount int                 `json:"artifacts_count"`
	StartedAt      *time.Time          `json:"started_at,omitempty"`
	FinishedAt     *time.Time          `json:"finished_at,omitempty"`
	ErrorMessage   string              `json:"error_message,omitempty"`
	TriggeredBy    string              `json:"triggered_by"`
	CreatedAt      time.Time           `json:"created_at"`
	Artifacts      []backupArtifactDTO `json:"artifacts,omitempty"`
}

type backupArtifactDTO struct {
	ID           string    `json:"id"`
	ObjectKey    string    `json:"object_key"`
	StorageKind  string    `json:"storage_kind"`
	SizeBytes    int64     `json:"size_bytes"`
	ChecksumAlgo string    `json:"checksum_algo"`
	ChecksumHex  string    `json:"checksum_hex"`
	Compression  string    `json:"compression"`
	CreatedAt    time.Time `json:"created_at"`
}

func toRunDTO(run backup.Run) backupRunDTO {
	return backupRunDTO{
		ID:             run.ID,
		InstanceID:     run.InstanceID,
		Mode:           string(run.Mode),
		Status:         string(run.Status),
		BytesTotal:     run.BytesTotal,
		ArtifactsCount: run.ArtifactsCount,
		StartedAt:      run.StartedAt,
		FinishedAt:     run.FinishedAt,
		ErrorMessage:   run.ErrorMessage,
		TriggeredBy:    run.TriggeredBy,
		CreatedAt:      run.CreatedAt.UTC(),
	}
}

func toArtifactDTO(a backup.Artifact) backupArtifactDTO {
	return backupArtifactDTO{
		ID:           a.ID,
		ObjectKey:    a.ObjectKey,
		StorageKind:  a.StorageKind,
		SizeBytes:    a.SizeBytes,
		ChecksumAlgo: a.ChecksumAlgo,
		ChecksumHex:  a.ChecksumHex,
		Compression:  string(a.Compression),
		CreatedAt:    a.CreatedAt.UTC(),
	}
}
