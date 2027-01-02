package server

import (
	"net/http"
	"slices"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// statusPageIncidentWindow is how far back the status page lists incidents.
const statusPageIncidentWindow = 30 * day

// statusPageRoutes adds the public status page. It needs no login.
func (s *Server) statusPageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /status/{slug}", func(w http.ResponseWriter, r *http.Request) {
		s.handleStatusPage(w, r, false)
	})
	mux.HandleFunc("GET /status/{slug}/json", func(w http.ResponseWriter, r *http.Request) {
		s.handleStatusPage(w, r, true)
	})
}

type publicMonitorState struct {
	Name  string `json:"name"`
	Group string `json:"group"`
	State string `json:"state"`
}

// publicMonitor is one monitor as the public sees it: no addresses or
// settings, only its name and health.
type publicMonitor struct {
	Name   string
	Group  string
	State  string
	Uptime string // over the last 90 days
}

// statusPageData is what the status page template needs.
type statusPageData struct {
	OrgName     string
	AllUp       bool
	Monitors    []publicMonitor
	Incidents   []store.Incident
	GeneratedAt time.Time
}

func (s *Server) handleStatusPage(w http.ResponseWriter, r *http.Request, asJSON bool) {
	ctx := r.Context()
	org, err := s.store.OrgBySlug(ctx, r.PathValue("slug"))
	if err != nil {
		s.notFoundOr(w, store.User{}, err)
		return
	}
	monitors, err := s.store.Monitors(ctx, org.ID)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}

	monitors = slices.DeleteFunc(monitors, func(m store.Monitor) bool {
		return !m.Public || m.Paused
	})
	if asJSON {
		states := make([]publicMonitorState, 0, len(monitors))
		for _, m := range monitors {
			states = append(states, publicMonitorState{Name: m.Name, Group: m.Group, State: m.State})
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Monitors []publicMonitorState `json:"monitors"`
		}{Monitors: states})
		return
	}

	data := statusPageData{OrgName: org.Name, AllUp: true, GeneratedAt: time.Now()}
	public := make(map[int64]bool)
	for _, m := range monitors {
		public[m.ID] = true
		data.Monitors = append(data.Monitors, publicMonitor{
			Name:   m.Name,
			Group:  m.Group,
			State:  m.State,
			Uptime: s.uptimeText(ctx, m.ID, 90*day),
		})
		if m.State == store.StateDown || m.State == store.StateDegraded {
			data.AllUp = false
		}
	}

	incidents, err := s.store.OrgIncidents(ctx, org.ID, incidentLimit)
	if err != nil {
		s.internalError(w, store.User{}, err)
		return
	}
	since := time.Now().Add(-statusPageIncidentWindow)
	for _, i := range incidents {
		if public[i.MonitorID] && i.StartedAt.After(since) {
			i.Regions = "" // keep the inside view private
			data.Incidents = append(data.Incidents, i)
		}
	}

	s.render(w, "status", page{Title: org.Name + " status", Data: data})
}
