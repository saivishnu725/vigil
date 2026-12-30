// Package server is vigil-server: it collects results from probes, votes on
// each monitor's state, sends alerts and serves the portal.
package server

import (
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/store"
)

// Config is everything New needs.
type Config struct {
	Store  *store.Store
	Sender *alert.Sender
	Log    *slog.Logger
	// BaseURL is the address users open the portal at, e.g.
	// "https://vigil.example.com". It is used in links sent by email.
	BaseURL string
	// HeartbeatURL, if set, is fetched every minute to tell an outside
	// "dead man's switch" service that vigil-server is alive.
	HeartbeatURL string
	// LocalTargets are the exact addresses the server may check on demand.
	LocalTargets []string
}

// Server holds everything the HTTP handlers and background jobs need.
type Server struct {
	store         *store.Store
	sender        *alert.Sender
	log           *slog.Logger
	baseURL       string
	secureCookies bool // true when the portal is served over HTTPS
	heartbeatURL  string
	localTargets  []string
	localClient   *http.Client
	templates     map[string]*template.Template
}

// New returns a Server built from cfg.
func New(cfg Config) (*Server, error) {
	templates, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	baseURL := strings.TrimSuffix(cfg.BaseURL, "/")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Server{
		store:         cfg.Store,
		sender:        cfg.Sender,
		log:           cfg.Log,
		baseURL:       baseURL,
		secureCookies: strings.HasPrefix(baseURL, "https://"),
		heartbeatURL:  cfg.HeartbeatURL,
		localTargets:  cfg.LocalTargets,
		localClient: &http.Client{
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse // only check the approved address
			},
		},
		templates: templates,
	}, nil
}

// Handler returns the HTTP handler for every route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.probeRoutes(mux)
	s.accountRoutes(mux)
	s.dashboardRoutes(mux)
	s.monitorRoutes(mux)
	s.incidentRoutes(mux)
	s.regionRoutes(mux)
	s.channelRoutes(mux)
	s.maintenanceRoutes(mux)
	s.settingsRoutes(mux)
	s.teamRoutes(mux)
	s.statusPageRoutes(mux)
	mux.HandleFunc("GET /healthz", s.handleHealth)

	static, _ := fs.Sub(staticFiles, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	// Refuse form posts that come from other websites (CSRF protection).
	// Probes are not browsers and send no Origin header, so they pass.
	return http.NewCrossOriginProtection().Handler(mux)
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
