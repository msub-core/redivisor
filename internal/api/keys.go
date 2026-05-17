package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/inventory"
)

// KeysHandler exposes the read-only key-browser endpoints. Mutating
// operations (DEL, EXPIRE) are intentionally absent in M1 — they ride
// in with the operator-role gate in a follow-up so we don't accidentally
// ship a dashboard that lets every viewer delete production keys.
type KeysHandler struct {
	repo      *inventory.Repository
	connector Connector
}

// NewKeysHandler builds the handler. connector may be nil, in which
// case DefaultConnector is used.
func NewKeysHandler(repo *inventory.Repository, connector Connector) *KeysHandler {
	if connector == nil {
		connector = DefaultConnector
	}
	return &KeysHandler{repo: repo, connector: connector}
}

// Mounts /keys + /keys/lookup under instances/{id}. The lookup variant
// takes the key as a query parameter so binary-safe keys still survive
// HTTP transport (no path-segment ambiguity).
func (h *KeysHandler) Mount(parent chi.Router) {
	parent.Get("/instances/{id}/keys", h.list)
	parent.Get("/instances/{id}/keys/lookup", h.lookup)
}

// --- DTOs ---

type keyListEntryDTO struct {
	Key  string `json:"key"`
	Type string `json:"type"`
	// TTLSeconds: -1 for "no expiry", -2 for "key vanished between
	// SCAN and the per-key TYPE/TTL fan-out" (rare race), otherwise
	// the integer seconds until expiry.
	TTLSeconds int64 `json:"ttl_seconds"`
}

type keyListDTO struct {
	Cursor int64             `json:"cursor"` // 0 = end of walk
	Keys   []keyListEntryDTO `json:"keys"`
}

type keyPreviewElementDTO struct {
	Field string  `json:"field,omitempty"`
	Value string  `json:"value"`
	Score float64 `json:"score,omitempty"`
}

type keyDetailDTO struct {
	Key        string                 `json:"key"`
	Type       string                 `json:"type"`
	TTLSeconds int64                  `json:"ttl_seconds"`
	Length     int64                  `json:"length"`
	Elements   []keyPreviewElementDTO `json:"elements"`
	Truncated  bool                   `json:"truncated"`
}

// --- handlers ---

const (
	// keyListDefaultCount is the COUNT hint we pass to SCAN when the
	// caller doesn't specify one. Mirrors redis-cli's default and is
	// modest enough that a single page won't tip a large instance over.
	keyListDefaultCount int64 = 50
	// keyListMaxCount caps the COUNT to prevent abuse. Redis treats
	// COUNT as a hint, so very large values mostly waste server work
	// without bounding wall-clock time better than a saner cap does.
	keyListMaxCount int64 = 500
)

func (h *KeysHandler) list(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	cursor, ok := parseUintQuery(r, "cursor", 0)
	if !ok {
		WriteValidationError(w, r, "invalid query", map[string]string{
			"cursor": "must be a non-negative integer",
		})
		return
	}
	match := r.URL.Query().Get("match")

	count := keyListDefaultCount
	if raw := r.URL.Query().Get("count"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			WriteValidationError(w, r, "invalid query", map[string]string{
				"count": "must be a positive integer",
			})
			return
		}
		if parsed > keyListMaxCount {
			parsed = keyListMaxCount
		}
		count = parsed
	}

	inst, creds, err := h.repo.GetByID(r.Context(), instanceID)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	client, err := h.connector.Connect(ctx, *inst, *creds)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "connect_failed", err.Error())
		return
	}
	defer client.Close()

	page, err := client.Scan(ctx, cursor, match, count)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "scan_failed", err.Error())
		return
	}

	// For each key in the page, fan out a TYPE + TTL lookup. We do
	// these serially because miniredis (and many real masters under
	// load) handle pipelines poorly with mixed reads. The page size
	// is bounded by keyListMaxCount so the round-trip count is
	// predictable.
	entries := make([]keyListEntryDTO, 0, len(page.Keys))
	for _, k := range page.Keys {
		kind, terr := client.KeyType(ctx, k)
		if terr != nil {
			WriteError(w, r, http.StatusBadGateway, "scan_failed", terr.Error())
			return
		}
		ttl, terr := client.KeyTTL(ctx, k)
		if terr != nil {
			WriteError(w, r, http.StatusBadGateway, "scan_failed", terr.Error())
			return
		}
		entries = append(entries, keyListEntryDTO{
			Key:        k,
			Type:       kind,
			TTLSeconds: ttlToSeconds(ttl),
		})
	}

	WriteJSON(w, r, http.StatusOK, keyListDTO{
		// SCAN cursors are conceptually uint64 but JSON numbers cap
		// at 2^53; using int64 is safe in practice (Redis cursors
		// never exceed a 32-bit hash index) and keeps the wire shape
		// consistent with everything else.
		Cursor: int64(page.NextCursor),
		Keys:   entries,
	})
}

func (h *KeysHandler) lookup(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	key := r.URL.Query().Get("key")
	if key == "" {
		WriteValidationError(w, r, "invalid query", map[string]string{
			"key": "is required",
		})
		return
	}

	inst, creds, err := h.repo.GetByID(r.Context(), instanceID)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	client, err := h.connector.Connect(ctx, *inst, *creds)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "connect_failed", err.Error())
		return
	}
	defer client.Close()

	kind, err := client.KeyType(ctx, key)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "lookup_failed", err.Error())
		return
	}
	if kind == "none" {
		WriteError(w, r, http.StatusNotFound, "key_not_found", "key not found")
		return
	}
	ttl, err := client.KeyTTL(ctx, key)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "lookup_failed", err.Error())
		return
	}
	preview, err := client.PreviewKey(ctx, key, kind, 0)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "lookup_failed", err.Error())
		return
	}

	dto := keyDetailDTO{
		Key:        key,
		Type:       kind,
		TTLSeconds: ttlToSeconds(ttl),
		Length:     preview.Length,
		Elements:   make([]keyPreviewElementDTO, 0, len(preview.Elements)),
		Truncated:  preview.Truncated,
	}
	for _, el := range preview.Elements {
		dto.Elements = append(dto.Elements, keyPreviewElementDTO(el))
	}
	WriteJSON(w, r, http.StatusOK, dto)
}

// ttlToSeconds normalises go-redis's TTL semantics into integer
// seconds. go-redis returns -1ns for keys without TTL and -2ns for
// keys that don't exist; we forward those sentinels as -1 / -2 so
// the dashboard can switch on them without knowing the underlying
// time.Duration encoding.
func ttlToSeconds(d time.Duration) int64 {
	switch {
	case d == -1*time.Nanosecond:
		return -1
	case d == -2*time.Nanosecond:
		return -2
	}
	return int64(d / time.Second)
}

// parseUintQuery returns the parsed value and ok=true when the query
// parameter is absent (then the default is returned) or parses cleanly
// as a non-negative integer.
func parseUintQuery(r *http.Request, name string, def uint64) (uint64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
