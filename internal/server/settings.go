package server

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/saivishnu725/vigil/internal/store"
)

// validSlug matches a status page address: 3 to 40 lowercase letters,
// digits and dashes.
var validSlug = regexp.MustCompile(`^[a-z0-9-]{3,40}$`)

// settingsRoutes adds the org settings page.
func (s *Server) settingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings", s.requireOwner(s.handleSettings))
	mux.HandleFunc("POST /settings", s.requireOwner(s.handleSettingsSave))
}

// settingsPage is what the settings template needs.
type settingsPage struct {
	Form      store.Org
	StatusURL string // the status page address, if it is on
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request, user store.User) {
	p := s.pageFor(r, user, "Settings", nil)
	p.Data = s.settingsData(p.Org)
	s.render(w, "settings", p)
}

// settingsData builds the settings page values for org.
func (s *Server) settingsData(org store.Org) settingsPage {
	data := settingsPage{Form: org}
	if org.StatusSlug != "" {
		data.StatusURL = s.baseURL + "/status/" + org.StatusSlug
	}
	return data
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request, user store.User) {
	org := store.Org{
		ID:         user.OrgID,
		Name:       strings.TrimSpace(r.FormValue("name")),
		StatusSlug: strings.ToLower(strings.TrimSpace(r.FormValue("status_slug"))),
	}

	showError := func(msg string) {
		p := s.pageFor(r, user, "Settings", settingsPage{Form: org})
		p.Error = msg
		s.renderStatus(w, http.StatusBadRequest, "settings", p)
	}
	switch {
	case org.Name == "":
		showError("Please enter an organisation name.")
		return
	case org.StatusSlug != "" && !validSlug.MatchString(org.StatusSlug):
		showError("The status page address may only use 3 to 40 lowercase letters, digits and dashes.")
		return
	}

	err := s.store.UpdateOrg(r.Context(), org)
	if errors.Is(err, store.ErrSlugTaken) {
		showError("That status page address is taken. Please choose another.")
		return
	}
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, "/settings", "Settings saved.")
}
