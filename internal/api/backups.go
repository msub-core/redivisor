package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/backup"
	"github.com/lee101570/redivisor/internal/inventory"
)

// BackupsHandler serves the backup endpoints. Backup creation is mounted
// under an instance (POST /instances/{id}/backups); listing and lookup
// live at the top-level /backups subtree.
type BackupsHandler struct {
	runs   *backup.Repository
	engine *backup.Engine
}

// NewBackupsHandler builds the handler.
func NewBackupsHandler(runs *backup.Repository, engine *backup.Engine) *BackupsHandler {
	return &BackupsHandler{runs: runs, engine: engine}
}

// Routes returns the /backups subtree (list + get). The create endpoint
// is registered separately by the router under /instances/{id}/backups
// so its path reflects the parent resource.
func (h *BackupsHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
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

// --- DTOs ---

type createBackupRequest struct {
	TriggeredBy string `json:"triggered_by"`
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
