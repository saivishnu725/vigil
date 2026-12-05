package server

import (
	"net/http"

	"github.com/saivishnu725/vigil/internal/store"
)

// dashboardRoutes adds the dashboard.
func (s *Server) dashboardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.requireUser(s.handleDashboard))
}

// dashboardRow is one monitor on the dashboard.
type dashboardRow struct {
	store.Monitor
	Uptime string // over the last 24 hours
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request, user store.User) {
	monitors, err := s.store.Monitors(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	var rows []dashboardRow
	for _, m := range monitors {
		rows = append(rows, dashboardRow{Monitor: m, Uptime: s.uptimeText(r.Context(), m.ID, day)})
	}
	s.render(w, "dashboard", s.pageFor(r, user, "Dashboard", rows))
}
