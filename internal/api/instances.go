package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
)

// pingProbeTimeout caps a single preflight / ping attempt. 15s is
// deliberately generous: an operator may be testing against a remote
// instance the first time, and the previous 5s wasn't enough to
// finish dial + AUTH + INFO over the public internet.
const pingProbeTimeout = 15 * time.Second

// classifyPingErr maps a raw go-redis / context error from a ping or
// auth-time read into a structured (code, message) pair the dashboard
// can localize. Falls back to ping_failed when the cause is unknown.
func classifyPingErr(err error) (code string, message string) {
	if err == nil {
		return "", ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline_exceeded",
			"no response within timeout — check network reachability, TLS requirement, or credentials"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "NOAUTH"):
		return "auth_required", msg
	case strings.Contains(msg, "WRONGPASS"), strings.Contains(msg, "invalid password"):
		return "auth_failed", msg
	case strings.Contains(msg, "i/o timeout"), strings.Contains(msg, "context deadline"):
		return "deadline_exceeded",
			"the Redis server did not respond in time — possibly unreachable, blocked by a firewall, or requiring TLS"
	default:
		return "ping_failed", msg
	}
}

// Connector dials a Redis instance for the ping endpoint. Production
// wraps redisx.Connect; tests inject a fake. It mirrors backup.Connector
// intentionally — keeping a local interface avoids an api → backup
// dependency just for a type definition.
type Connector interface {
	Connect(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error)
}

// ConnectorFunc adapts a function to Connector.
type ConnectorFunc func(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error)

func (f ConnectorFunc) Connect(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error) {
	return f(ctx, inst, creds)
}

// DefaultConnector is the production Connector — a thin wrapper over
// redisx.Connect with default dial options.
var DefaultConnector Connector = ConnectorFunc(
	func(ctx context.Context, inst inventory.Instance, creds inventory.Credentials) (redisx.Client, error) {
		return redisx.Connect(ctx, inst, creds, redisx.DialOptions{})
	},
)

// InstancesHandler serves the /api/v1/instances subtree.
type InstancesHandler struct {
	repo      *inventory.Repository
	connector Connector
}

// NewInstancesHandler builds the handler. connector may be nil, in
// which case DefaultConnector is used.
func NewInstancesHandler(repo *inventory.Repository, connector Connector) *InstancesHandler {
	if connector == nil {
		connector = DefaultConnector
	}
	return &InstancesHandler{repo: repo, connector: connector}
}

// Routes returns a chi.Router mountable at /instances.
func (h *InstancesHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Post("/preflight", h.preflight)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.update)
	r.Delete("/{id}", h.delete)
	r.Post("/{id}/ping", h.ping)
	return r
}

// --- DTOs ---

type instanceDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Topology string `json:"topology"`
	Address  string `json:"address"`
	// DB is only set for standalone topology; clients use it to pre-fill
	// the edit form. Omitted (nil) for cluster/sentinel where the
	// concept does not apply.
	DB        *int      `json:"db,omitempty"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toInstanceDTO(inst inventory.Instance) instanceDTO {
	dto := instanceDTO{
		ID:        inst.ID,
		Name:      inst.Name,
		Topology:  string(inst.Topology),
		Address:   instanceAddress(inst),
		Tags:      inst.Tags,
		CreatedAt: inst.CreatedAt.UTC(),
		UpdatedAt: inst.UpdatedAt.UTC(),
	}
	if cfg, ok := inst.Config.(inventory.StandaloneConfig); ok {
		db := cfg.DB
		dto.DB = &db
	}
	return dto
}

type createInstanceRequest struct {
	Name     string   `json:"name"`
	Topology string   `json:"topology"` // optional; defaults to "standalone"
	Addr     string   `json:"addr"`
	DB       int      `json:"db"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	Tags     []string `json:"tags"`
}

// updateInstanceRequest expresses a partial update. Every pointer field
// uses `nil` to mean "leave unchanged" so PUT semantics are explicit
// rather than guessing from zero values — e.g. an empty Tags slice
// genuinely clears the tag list, while omitting Tags preserves it.
//
// Credentials follow the same rule: omit the object to keep the stored
// secret, or send a non-nil object to replace it. The dashboard relies
// on this so an operator can rename an instance without retyping the
// Redis password.
type updateInstanceRequest struct {
	Name        *string            `json:"name,omitempty"`
	Addr        *string            `json:"addr,omitempty"`
	DB          *int               `json:"db,omitempty"`
	Tags        *[]string          `json:"tags,omitempty"`
	Credentials *updateCredentials `json:"credentials,omitempty"`
}

type updateCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type pingResponse struct {
	Ping string            `json:"ping"`
	Info map[string]string `json:"info"`
}

// --- handlers ---

func (h *InstancesHandler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.List(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	out := make([]instanceDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toInstanceDTO(it))
	}
	WriteJSON(w, r, http.StatusOK, out)
}

func (h *InstancesHandler) create(w http.ResponseWriter, r *http.Request) {
	var req createInstanceRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}

	// M1 only supports Standalone. Reject other topologies explicitly
	// rather than silently coercing.
	topology := req.Topology
	if topology == "" {
		topology = string(inventory.TopologyStandalone)
	}
	if topology != string(inventory.TopologyStandalone) {
		WriteValidationError(w, r, "unsupported topology", map[string]string{
			"topology": "only 'standalone' is supported in this release",
		})
		return
	}

	details := map[string]string{}
	if req.Name == "" {
		details["name"] = "is required"
	}
	if req.Addr == "" {
		details["addr"] = "is required"
	}
	if len(details) > 0 {
		WriteValidationError(w, r, "invalid instance", details)
		return
	}

	inst := inventory.Instance{
		Name:     req.Name,
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: req.Addr, DB: req.DB},
		Tags:     req.Tags,
	}
	creds := inventory.Credentials{Username: req.Username, Password: req.Password}

	id, err := h.repo.Create(r.Context(), inst, creds)
	if err != nil {
		if errors.Is(err, inventory.ErrAlreadyExists) {
			WriteError(w, r, http.StatusConflict, "already_exists", err.Error())
			return
		}
		WriteError(w, r, http.StatusBadRequest, "create_failed", err.Error())
		return
	}

	created, _, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusCreated, toInstanceDTO(*created))
}

func (h *InstancesHandler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	inst, _, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusOK, toInstanceDTO(*inst))
}

func (h *InstancesHandler) update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req updateInstanceRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}

	// Load the current row so we can fold per-topology config edits onto
	// the existing struct and surface a 404 before doing any work.
	current, _, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	details := map[string]string{}
	params := inventory.UpdateParams{}

	if req.Name != nil {
		trimmed := *req.Name
		if trimmed == "" {
			details["name"] = "must not be empty"
		} else {
			params.Name = &trimmed
		}
	}

	// Only Standalone is supported in M1, so addr/db fold into a
	// StandaloneConfig. When a different topology lands, branch here.
	if req.Addr != nil || req.DB != nil {
		base, ok := current.Config.(inventory.StandaloneConfig)
		if !ok {
			WriteError(w, r, http.StatusBadRequest, "unsupported_topology",
				"only standalone instances can be edited in this release")
			return
		}
		if req.Addr != nil {
			if *req.Addr == "" {
				details["addr"] = "must not be empty"
			} else {
				base.Addr = *req.Addr
			}
		}
		if req.DB != nil {
			if *req.DB < 0 {
				details["db"] = "must be >= 0"
			} else {
				base.DB = *req.DB
			}
		}
		cfg := base
		params.Config = cfg
	}

	if req.Tags != nil {
		tags := append([]string(nil), (*req.Tags)...)
		params.Tags = &tags
	}

	if req.Credentials != nil {
		creds := inventory.Credentials{
			Username: req.Credentials.Username,
			Password: req.Credentials.Password,
		}
		params.NewCreds = &creds
	}

	if len(details) > 0 {
		WriteValidationError(w, r, "invalid instance", details)
		return
	}

	if err := h.repo.Update(r.Context(), id, params); err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		if errors.Is(err, inventory.ErrAlreadyExists) {
			WriteError(w, r, http.StatusConflict, "already_exists", err.Error())
			return
		}
		WriteError(w, r, http.StatusBadRequest, "update_failed", err.Error())
		return
	}

	updated, _, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusOK, toInstanceDTO(*updated))
}

func (h *InstancesHandler) delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.repo.SoftDelete(r.Context(), id); err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// preflight tests a candidate connection *without* persisting anything.
// The create dialog calls it so an operator can confirm a Redis address
// and credentials work before clicking "Add". The handler builds a
// transient inventory.Instance + Credentials in memory and hands them
// to the same Connector used by /ping — no repository write.
func (h *InstancesHandler) preflight(w http.ResponseWriter, r *http.Request) {
	var req preflightRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	if req.Addr == "" {
		WriteError(w, r, http.StatusBadRequest, "invalid_addr", "addr is required")
		return
	}

	inst := inventory.Instance{
		Topology: inventory.TopologyStandalone,
		Config:   inventory.StandaloneConfig{Addr: req.Addr, DB: req.DB},
	}
	creds := inventory.Credentials{Username: req.Username, Password: req.Password}

	ctx, cancel := context.WithTimeout(r.Context(), pingProbeTimeout)
	defer cancel()

	client, err := h.connector.Connect(ctx, inst, creds)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "connect_failed", err.Error())
		return
	}
	defer client.Close()

	reply, err := client.Ping(ctx)
	if err != nil {
		code, msg := classifyPingErr(err)
		WriteError(w, r, http.StatusBadGateway, code, msg)
		return
	}
	info, err := client.Info(ctx)
	if err != nil {
		code, msg := classifyPingErr(err)
		if code == "ping_failed" {
			code = "info_failed"
		}
		WriteError(w, r, http.StatusBadGateway, code, msg)
		return
	}

	WriteJSON(w, r, http.StatusOK, pingResponse{
		Ping: reply,
		Info: summarizeInfo(info),
	})
}

type preflightRequest struct {
	Addr     string `json:"addr"`
	DB       int    `json:"db"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *InstancesHandler) ping(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	inst, creds, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), pingProbeTimeout)
	defer cancel()

	client, err := h.connector.Connect(ctx, *inst, *creds)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "connect_failed", err.Error())
		return
	}
	defer client.Close()

	reply, err := client.Ping(ctx)
	if err != nil {
		code, msg := classifyPingErr(err)
		WriteError(w, r, http.StatusBadGateway, code, msg)
		return
	}
	info, err := client.Info(ctx)
	if err != nil {
		code, msg := classifyPingErr(err)
		if code == "ping_failed" {
			code = "info_failed"
		}
		WriteError(w, r, http.StatusBadGateway, code, msg)
		return
	}

	WriteJSON(w, r, http.StatusOK, pingResponse{
		Ping: reply,
		Info: summarizeInfo(info),
	})
}

// --- helpers ---

// instanceAddress renders a one-line connection summary for an instance.
func instanceAddress(inst inventory.Instance) string {
	switch cfg := inst.Config.(type) {
	case inventory.StandaloneConfig:
		return cfg.Addr
	case inventory.SentinelConfig:
		return cfg.MasterName
	case inventory.ClusterConfig:
		if len(cfg.Seeds) > 0 {
			return cfg.Seeds[0]
		}
		return ""
	default:
		return ""
	}
}

// summarizeInfo trims a full INFO map down to the handful of fields the
// dashboard actually shows, keeping ping responses small.
func summarizeInfo(info map[string]string) map[string]string {
	keys := []string{
		"redis_version", "redis_mode", "role",
		"uptime_in_seconds", "connected_clients",
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := info[k]; ok {
			out[k] = v
		}
	}
	return out
}

func writeDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrUnsupportedMedia) {
		WriteError(w, r, http.StatusUnsupportedMediaType, "unsupported_media",
			"Content-Type must be application/json")
		return
	}
	WriteError(w, r, http.StatusBadRequest, "invalid_json", err.Error())
}
