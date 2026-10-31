package server

import (
	"net/http"

	"github.com/saivishnu725/vigil/internal/store"
)

// dashboardRoutes adds the dashboard.
func (s *Server) dashboardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.requireUser(s.handleDashboard))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request, user store.User) {
	s.render(w, "dashboard", s.pageFor(r, user, "Dashboard", nil))
}
