package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/setup"
	"github.com/lee101570/redivisor/internal/users"
)

// SetupHandler exposes the bootstrap endpoints.
//
// /api/v1/setup/status is intentionally unauthenticated so the
// dashboard can decide whether to render the wizard or the regular
// login flow on a fresh boot.
type SetupHandler struct {
	svc *setup.Service
}

// NewSetupHandler builds the handler.
func NewSetupHandler(svc *setup.Service) *SetupHandler {
	return &SetupHandler{svc: svc}
}

// Routes returns a chi.Router mountable at /setup.
func (h *SetupHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/status", h.status)
	r.Post("/", h.complete)
	return r
}

type setupStatusDTO struct {
	Completed bool `json:"completed"`
	// TokenRequired is true when the caller must supply the setup
	// token to complete the wizard. Loopback callers are exempt — the
	// dashboard uses this flag to hide the "paste the token" step
	// when redivisor is being administered locally (the common docker
	// / homelab case).
	TokenRequired bool `json:"token_required"`
}

type completeSetupRequest struct {
	Token       string `json:"token"`
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	Locale      string `json:"locale"`
	Timezone    string `json:"timezone"`
}

type completeSetupResponse struct {
	UserID string `json:"user_id"`
}

func (h *SetupHandler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusOK, setupStatusDTO{
		Completed:     st.Completed,
		TokenRequired: !isLoopback(r.RemoteAddr),
	})
}

func (h *SetupHandler) complete(w http.ResponseWriter, r *http.Request) {
	var req completeSetupRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}

	in := users.NewUserInput{
		Username:    req.Username,
		Email:       req.Email,
		DisplayName: req.DisplayName,
		Password:    req.Password,
		Locale:      req.Locale,
		Timezone:    req.Timezone,
	}

	// Loopback callers don't need to supply the setup token — they
	// already had filesystem-level access to launch the process. For
	// everyone else the token is still mandatory.
	var (
		userID string
		err    error
	)
	switch {
	case req.Token != "":
		userID, err = h.svc.Complete(r.Context(), req.Token, in)
	case isLoopback(r.RemoteAddr):
		userID, err = h.svc.CompleteWithoutToken(r.Context(), in)
	default:
		WriteValidationError(w, r, "invalid setup payload", map[string]string{
			"token": "is required",
		})
		return
	}
	switch {
	case errors.Is(err, setup.ErrAlreadyCompleted):
		WriteError(w, r, http.StatusConflict, "already_completed",
			"setup has already been completed")
		return
	case errors.Is(err, setup.ErrInvalidToken):
		WriteError(w, r, http.StatusUnauthorized, "invalid_token",
			"the supplied setup token is missing or wrong")
		return
	case err != nil:
		WriteValidationError(w, r, err.Error(), nil)
		return
	}
	WriteJSON(w, r, http.StatusCreated, completeSetupResponse{UserID: userID})
}
