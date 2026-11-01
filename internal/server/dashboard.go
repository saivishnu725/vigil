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
	monitors, err := s.store.Monitors(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	s.render(w, "dashboard", s.pageFor(r, user, "Dashboard", monitors))
}
