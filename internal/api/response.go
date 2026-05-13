// Package api implements redivisor's HTTP layer — the chi router, the
// shared middleware stack, and the handler set that exposes the same
// inventory and backup capabilities the CLI already does.
//
// Every response uses the {data | error, meta} envelope so the web UI
// and external scripts can rely on a single shape regardless of which
// endpoint they hit.
package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/lee101570/redivisor/internal/obs"
)

// Envelope is the JSON shape every redivisor API response uses. Exactly
// one of Data or Error is populated.
type Envelope struct {
	Data  any          `json:"data,omitempty"`
	Error *APIError    `json:"error,omitempty"`
	Meta  EnvelopeMeta `json:"meta"`
}

// EnvelopeMeta carries cross-cutting metadata. RequestID makes it easy
// to correlate a client-side report with a server-side log line.
type EnvelopeMeta struct {
	RequestID string `json:"request_id,omitempty"`
}

// APIError is the machine-readable error portion of an Envelope.
//
//   - Code identifies the error class. It mirrors the i18n message key
//     so the web UI can translate without inspecting Message.
//   - Message is a human-readable fallback in English.
//   - Details optionally carries per-field validation results.
type APIError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// WriteJSON serialises payload inside an Envelope with HTTP status code.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	env := Envelope{
		Data: payload,
		Meta: EnvelopeMeta{RequestID: middleware.GetReqID(r.Context())},
	}
	writeEnvelope(w, r, status, env)
}

// WriteError serialises an APIError inside an Envelope.
func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	env := Envelope{
		Error: &APIError{Code: code, Message: message},
		Meta:  EnvelopeMeta{RequestID: middleware.GetReqID(r.Context())},
	}
	writeEnvelope(w, r, status, env)
}

// WriteValidationError serialises an APIError with per-field details.
func WriteValidationError(w http.ResponseWriter, r *http.Request, message string, details map[string]string) {
	env := Envelope{
		Error: &APIError{Code: "validation_failed", Message: message, Details: details},
		Meta:  EnvelopeMeta{RequestID: middleware.GetReqID(r.Context())},
	}
	writeEnvelope(w, r, http.StatusBadRequest, env)
}

func writeEnvelope(w http.ResponseWriter, r *http.Request, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(env); err != nil {
		// At this point headers are flushed; logging is all we have.
		l := obs.FromContext(r.Context())
		l.Warn().Err(err).Msg("encode response failed")
	}
}

// DecodeJSON deserialises r.Body into dst. It refuses unknown fields so
// typos in client payloads surface as 400s rather than silent drops.
func DecodeJSON(r *http.Request, dst any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return ErrUnsupportedMedia
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}
