package server

import (
	"net/http"

	"github.com/saivishnu725/vigil/internal/store"
)

// incidentLimit is how many incidents a page shows.
const incidentLimit = 100

// incidentRoutes adds the incident history page.
func (s *Server) incidentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /incidents", s.requireUser(s.handleIncidents))
}

func (s *Server) handleIncidents(w http.ResponseWriter, r *http.Request, user store.User) {
	incidents, err := s.store.OrgIncidents(r.Context(), user.OrgID, incidentLimit)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	s.render(w, "incidents", s.pageFor(r, user, "Incidents", incidents))
}
