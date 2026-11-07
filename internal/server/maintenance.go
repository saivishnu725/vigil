package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// datetimeLocal is the format of an <input type="datetime-local"> value.
const datetimeLocal = "2006-01-02T15:04"

// maintenanceRoutes adds the pages for maintenance windows.
func (s *Server) maintenanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /maintenance", s.requireUser(s.handleMaintenance))
	mux.HandleFunc("POST /maintenance", s.requireEditor(s.handleMaintenanceCreate))
	mux.HandleFunc("POST /maintenance/{id}/delete", s.requireEditor(s.handleMaintenanceDelete))
}

// maintenanceRow is one window with its monitor's name.
type maintenanceRow struct {
	store.Maintenance
	MonitorName string // empty for every monitor
	Active      bool   // the window is open right now
}

// maintenancePage is what the maintenance template needs.
type maintenancePage struct {
	Windows  []maintenanceRow
	Monitors []store.Monitor
	TimeZone string
}

func (s *Server) handleMaintenance(w http.ResponseWriter, r *http.Request, user store.User) {
	s.showMaintenance(w, r, user, "")
}

// showMaintenance renders the maintenance page, with an error if any.
func (s *Server) showMaintenance(w http.ResponseWriter, r *http.Request, user store.User, formErr string) {
	ctx := r.Context()
	now := time.Now()
	windows, err := s.store.MaintenanceWindows(ctx, user.OrgID, now)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	monitors, err := s.store.Monitors(ctx, user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	names := make(map[int64]string)
	for _, m := range monitors {
		names[m.ID] = m.Name
	}

	data := maintenancePage{Monitors: monitors}
	data.TimeZone, _ = now.Zone()
	for _, win := range windows {
		data.Windows = append(data.Windows, maintenanceRow{
			Maintenance: win,
			MonitorName: names[win.MonitorID],
			Active:      !now.Before(win.StartsAt),
		})
	}

	p := s.pageFor(r, user, "Maintenance", data)
	p.Error = formErr
	status := http.StatusOK
	if formErr != "" {
		status = http.StatusBadRequest
	}
	s.renderStatus(w, status, "maintenance", p)
}

func (s *Server) handleMaintenanceCreate(w http.ResponseWriter, r *http.Request, user store.User) {
	starts, err1 := time.ParseInLocation(datetimeLocal, r.FormValue("starts"), time.Local)
	ends, err2 := time.ParseInLocation(datetimeLocal, r.FormValue("ends"), time.Local)
	monitorID, _ := strconv.ParseInt(r.FormValue("monitor"), 10, 64) // 0: every monitor

	switch {
	case err1 != nil || err2 != nil:
		s.showMaintenance(w, r, user, "Please enter a start and an end time.")
		return
	case !ends.After(starts):
		s.showMaintenance(w, r, user, "The end must be after the start.")
		return
	case !ends.After(time.Now()):
		s.showMaintenance(w, r, user, "That window has already ended.")
		return
	}
	if monitorID != 0 {
		if _, err := s.store.Monitor(r.Context(), user.OrgID, monitorID); err != nil {
			s.showMaintenance(w, r, user, "Please choose one of your monitors.")
			return
		}
	}

	_, err := s.store.CreateMaintenance(r.Context(), store.Maintenance{
		OrgID:     user.OrgID,
		MonitorID: monitorID,
		StartsAt:  starts,
		EndsAt:    ends,
		Note:      strings.TrimSpace(r.FormValue("note")),
	})
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, "/maintenance", "Maintenance window added. No alerts are sent while it is open.")
}

func (s *Server) handleMaintenanceDelete(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.DeleteMaintenance(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/maintenance", "Maintenance window deleted.")
}
