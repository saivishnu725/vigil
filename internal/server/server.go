// Package server is vigil-server: it collects results from probes, votes on
// each monitor's state, sends alerts and serves the portal.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/store"
)

// Server holds everything the HTTP handlers and background jobs need.
type Server struct {
	store  *store.Store
	sender *alert.Sender
	log    *slog.Logger
}

// New returns a Server that keeps its data in st and delivers alerts
// through sender.
func New(st *store.Store, sender *alert.Sender, log *slog.Logger) *Server {
	return &Server{store: st, sender: sender, log: log}
}

// Run runs the background jobs until ctx is cancelled.
func (s *Server) Run(ctx context.Context) {
	s.evaluateLoop(ctx)
}

// Handler returns the HTTP handler for every route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.probeRoutes(mux)
	return mux
}

// maxJSONBytes caps the size of a JSON request body.
const maxJSONBytes = 1 << 20 // 1 MiB

// readJSON decodes the request body into v.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
	return json.NewDecoder(r.Body).Decode(v)
}

// writeJSON sends v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeError sends an api.Error response.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, api.Error{Error: msg})
}
