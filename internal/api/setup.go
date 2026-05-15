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
}

type completeSetupRequest struct {
	Token       string `json:"token"`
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
	WriteJSON(w, r, http.StatusOK, setupStatusDTO{Completed: st.Completed})
}

func (h *SetupHandler) complete(w http.ResponseWriter, r *http.Request) {
	var req completeSetupRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	if req.Token == "" {
		WriteValidationError(w, r, "invalid setup payload", map[string]string{
			"token": "is required",
		})
		return
	}

	userID, err := h.svc.Complete(r.Context(), req.Token, users.NewUserInput{
		Email:       req.Email,
		DisplayName: req.DisplayName,
		Password:    req.Password,
		Locale:      req.Locale,
		Timezone:    req.Timezone,
	})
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
