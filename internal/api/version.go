package api

import (
	"net/http"

	"github.com/lee101570/redivisor/internal/buildinfo"
)

// VersionHandler returns the same build information as `redivisor version`
// over HTTP so the dashboard can show it on the about screen.
func VersionHandler(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, r, http.StatusOK, buildinfo.Get())
}
