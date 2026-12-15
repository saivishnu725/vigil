package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// regionRoutes adds the pages for regions.
func (s *Server) regionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /regions", s.requireUser(s.handleRegions))
	mux.HandleFunc("POST /regions", s.requireEditor(s.handleRegionCreate))
	mux.HandleFunc("POST /regions/{id}/approve", s.requireEditor(s.handleRegionApprove))
	mux.HandleFunc("POST /regions/{id}/retire", s.requireEditor(s.handleRegionRetire))
}

// regionRow is one line of the regions table.
type regionRow struct {
	store.Region
	Health      string   // online, unhealthy or offline; empty unless active
	Unsupported []string // kinds of check it cannot run, e.g. "ping"
}

// regionsPage is what the regions template needs.
type regionsPage struct {
	Regions []regionRow
	// Set right after adding a region: the join code is shown only once.
	NewRegion string
	JoinCode  string
	ServerURL string
}

func (s *Server) handleRegions(w http.ResponseWriter, r *http.Request, user store.User) {
	s.showRegions(w, r, user, regionsPage{})
}

// showRegions renders the regions page with data filled in.
func (s *Server) showRegions(w http.ResponseWriter, r *http.Request, user store.User, data regionsPage) {
	regions, err := s.store.Regions(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	unsupported, err := s.store.UnsupportedKinds(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	now := time.Now()
	for _, region := range regions {
		row := regionRow{Region: region, Unsupported: unsupported[region.ID]}
		if region.Status == store.RegionActive || region.Status == store.RegionPending {
			row.Health = region.Health(now)
		}
		data.Regions = append(data.Regions, row)
	}
	data.ServerURL = s.baseURL
	s.render(w, "regions", s.pageFor(r, user, "Regions", data))
}

func (s *Server) handleRegionCreate(w http.ResponseWriter, r *http.Request, user store.User) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		p := s.pageFor(r, user, "Regions", regionsPage{})
		p.Error = "Please give the region a name, like Mumbai or Frankfurt."
		s.renderStatus(w, http.StatusBadRequest, "regions", p)
		return
	}
	_, code, err := s.store.CreateRegion(r.Context(), user.OrgID, name)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	// Show the page directly (no redirect) so the code is never put in a URL.
	s.showRegions(w, r, user, regionsPage{NewRegion: name, JoinCode: code})
}

func (s *Server) handleRegionApprove(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.ApproveRegion(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/regions", "Region approved. Its results now count.")
}

func (s *Server) handleRegionRetire(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.RetireRegion(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/regions", "Region retired. Its results no longer count.")
}
