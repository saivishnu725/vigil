package server

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/store"
)

// Limits for monitor settings.
const (
	maxTimeout       = 60 * time.Second
	maxConfirmations = 10
)

// intervalChoice is one "check every" option in the monitor form.
type intervalChoice struct {
	Seconds int
	Label   string
}

// intervalChoices are the check intervals offered in the form. The short
// test intervals make a monitor change state within a minute or so, which
// is handy while trying vigil out; they are too frequent for real sites.
var intervalChoices = []intervalChoice{
	{30, "30 seconds"},
	{60, "1 minute"},
	{120, "2 minutes"},
	{300, "5 minutes"},
	{600, "10 minutes"},
	{1800, "30 minutes"},
	{3600, "1 hour"},
	{5, "(TEST ONLY) 5 seconds"},
	{10, "(TEST ONLY) 10 seconds"},
}

// validInterval reports whether d is one of the intervalChoices.
func validInterval(d time.Duration) bool {
	for _, c := range intervalChoices {
		if d == time.Duration(c.Seconds)*time.Second {
			return true
		}
	}
	return false
}

// monitorRoutes adds the pages for monitors.
func (s *Server) monitorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /monitors/new", s.requireEditor(s.handleMonitorNew))
	mux.HandleFunc("POST /monitors", s.requireEditor(s.handleMonitorCreate))
	mux.HandleFunc("GET /monitors/{id}", s.requireUser(s.handleMonitorShow))
	mux.HandleFunc("GET /monitors/{id}/edit", s.requireEditor(s.handleMonitorEdit))
	mux.HandleFunc("GET /monitors/{id}/export.csv", s.requireUser(s.handleMonitorExport))
	mux.HandleFunc("POST /monitors/{id}", s.requireEditor(s.handleMonitorUpdate))
	mux.HandleFunc("POST /monitors/{id}/local", s.requireEditor(s.handleMonitorLocal))
	mux.HandleFunc("POST /monitors/{id}/pause", s.requireEditor(s.handleMonitorPause))
	mux.HandleFunc("POST /monitors/{id}/resume", s.requireEditor(s.handleMonitorResume))
	mux.HandleFunc("POST /monitors/{id}/delete", s.requireEditor(s.handleMonitorDelete))
}

// monitorForm is what the add/edit form template needs.
type monitorForm struct {
	IsNew     bool
	Monitor   store.Monitor
	Kinds     []check.Kind
	Intervals []intervalChoice
	Regions   []store.Region
	Channels  []store.Channel
}

// newMonitorForm loads the org's regions and channels for the form.
func (s *Server) newMonitorForm(r *http.Request, user store.User, m store.Monitor, isNew bool) (monitorForm, error) {
	regions, err := s.store.Regions(r.Context(), user.OrgID)
	if err != nil {
		return monitorForm{}, err
	}
	// Retired regions cannot be chosen any more.
	regions = slices.DeleteFunc(regions, func(region store.Region) bool {
		return region.Status == store.RegionRetired
	})
	channels, err := s.store.Channels(r.Context(), user.OrgID)
	if err != nil {
		return monitorForm{}, err
	}
	return monitorForm{
		IsNew:     isNew,
		Monitor:   m,
		Kinds:     check.Kinds,
		Intervals: intervalChoices,
		Regions:   regions,
		Channels:  channels,
	}, nil
}

// showMonitorForm renders the add/edit form, with an error message if any.
func (s *Server) showMonitorForm(w http.ResponseWriter, r *http.Request, user store.User, m store.Monitor, isNew bool, formErr string) {
	form, err := s.newMonitorForm(r, user, m, isNew)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	title := "Edit " + m.Name
	if isNew {
		title = "Add a monitor"
	}
	p := s.pageFor(r, user, title, form)
	p.Error = formErr
	status := http.StatusOK
	if formErr != "" {
		status = http.StatusBadRequest
	}
	s.renderStatus(w, status, "monitor_form", p)
}

func (s *Server) handleMonitorNew(w http.ResponseWriter, r *http.Request, user store.User) {
	// Sensible defaults for a new monitor: check every minute from every
	// region and alert every channel.
	m := store.Monitor{
		Kind:          check.KindHTTP,
		Interval:      time.Minute,
		Timeout:       10 * time.Second,
		Confirmations: 2,
		AllRegions:    true,
	}
	channels, err := s.store.Channels(r.Context(), user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	for _, c := range channels {
		m.ChannelIDs = append(m.ChannelIDs, c.ID)
	}
	s.showMonitorForm(w, r, user, m, true, "")
}

func (s *Server) handleMonitorCreate(w http.ResponseWriter, r *http.Request, user store.User) {
	m, formErr := monitorFromForm(r)
	m.OrgID = user.OrgID
	if formErr != "" {
		s.showMonitorForm(w, r, user, m, true, formErr)
		return
	}
	id, err := s.store.CreateMonitor(r.Context(), m)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, fmt.Sprintf("/monitors/%d", id), "Monitor added.")
}

// recentStep is how much time each point of the last day's response time
// chart covers.
const recentStep = 5 * time.Minute

// monitorPage is what the monitor detail template needs.
type monitorPage struct {
	Monitor store.Monitor
	Regions []store.Region // the regions that check it
	// Abstaining holds the IDs of those regions that cannot run its check.
	Abstaining   map[int64]bool
	Channels     []store.Channel
	Incidents    []store.Incident
	Uptime       uptimeSummary
	Chart        latencyChart
	Windows      []string // response time chart windows to choose from
	LocalProbes  []store.Region
	LocalCheck   *store.LocalCheck
	LocalProbe   string
	LocalExpired bool
}

func (s *Server) handleMonitorShow(w http.ResponseWriter, r *http.Request, user store.User) {
	m, ok := s.loadMonitor(w, r, user)
	if !ok {
		return
	}
	ctx := r.Context()

	allRegions, err := s.store.Regions(ctx, user.OrgID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	var regions []store.Region
	for _, region := range allRegions {
		if region.Status == store.RegionActive && m.Checks(region.ID) {
			regions = append(regions, region)
		}
	}
	channels, err := s.store.MonitorChannels(ctx, m.ID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}

	incidents, err := s.store.MonitorIncidents(ctx, m.ID, 10)
	if err != nil {
		s.internalError(w, user, err)
		return
	}

	// The chart shows the last day by default, in 5 minute steps read from
	// the raw results. ?window=7d shows a week of hourly summaries.
	now := time.Now()
	window, step := day, recentStep
	var points []store.LatencyPoint
	if r.URL.Query().Get("window") == "7d" {
		window, step = week, time.Hour
		points, err = s.store.LatencyHistory(ctx, m.ID, now.Add(-window))
	} else {
		points, err = s.store.RecentLatency(ctx, m.ID, now.Add(-window), step)
	}
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	unsupported, err := s.store.UnsupportedRegions(ctx, m.ID)
	if err != nil {
		s.internalError(w, user, err)
		return
	}
	abstaining := make(map[int64]bool)
	for _, id := range unsupported {
		abstaining[id] = true
	}
	regionsByID := make(map[int64]store.Region)
	for _, region := range allRegions {
		regionsByID[region.ID] = region
	}

	data := monitorPage{
		Chart:      buildLatencyChart(points, regionsByID, now, window, step, m.Interval),
		Monitor:    m,
		Regions:    regions,
		Abstaining: abstaining,
		Channels:   channels,
		Incidents:  incidents,
		Uptime:     s.uptimeSummaryFor(ctx, m.ID),
	}
	if m.LocalTarget != "" {
		for _, region := range allRegions {
			if region.Status == store.RegionActive {
				data.LocalProbes = append(data.LocalProbes, region)
			}
		}
		local, err := s.store.LocalCheck(ctx, m.ID)
		if err == nil {
			probe := regionsByID[local.RegionID]
			data.LocalCheck = &local
			data.LocalProbe = probe.Name
			data.LocalExpired = now.Sub(local.RequestedAt) >= store.LocalCheckWait || probe.Status == store.RegionRetired
		} else if !errors.Is(err, store.ErrNotFound) {
			s.internalError(w, user, err)
			return
		}
	}
	s.render(w, "monitor", s.pageFor(r, user, m.Name, data))
}

func (s *Server) handleMonitorLocal(w http.ResponseWriter, r *http.Request, user store.User) {
	m, ok := s.loadMonitor(w, r, user)
	if !ok {
		return
	}
	regionID, err := strconv.ParseInt(r.FormValue("region"), 10, 64)
	if err != nil {
		s.renderError(w, http.StatusBadRequest, user)
		return
	}
	if err := s.store.QueueLocalCheck(r.Context(), user.OrgID, m.ID, regionID, time.Now()); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/monitors/%d#local", m.ID), http.StatusSeeOther)
}

func (s *Server) handleMonitorEdit(w http.ResponseWriter, r *http.Request, user store.User) {
	m, ok := s.loadMonitor(w, r, user)
	if !ok {
		return
	}
	s.showMonitorForm(w, r, user, m, false, "")
}

func (s *Server) handleMonitorUpdate(w http.ResponseWriter, r *http.Request, user store.User) {
	old, ok := s.loadMonitor(w, r, user)
	if !ok {
		return
	}
	m, formErr := monitorFromForm(r)
	m.ID = old.ID
	m.OrgID = user.OrgID
	if formErr != "" {
		s.showMonitorForm(w, r, user, m, false, formErr)
		return
	}
	if err := s.store.UpdateMonitor(r.Context(), m); err != nil {
		s.internalError(w, user, err)
		return
	}
	redirectNotice(w, r, fmt.Sprintf("/monitors/%d", m.ID), "Monitor saved.")
}

func (s *Server) handleMonitorPause(w http.ResponseWriter, r *http.Request, user store.User) {
	s.setPaused(w, r, user, true)
}

func (s *Server) handleMonitorResume(w http.ResponseWriter, r *http.Request, user store.User) {
	s.setPaused(w, r, user, false)
}

// setPaused pauses or resumes the monitor in the URL.
func (s *Server) setPaused(w http.ResponseWriter, r *http.Request, user store.User, paused bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.SetMonitorPaused(r.Context(), user.OrgID, id, paused); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	notice := "Monitor resumed."
	if paused {
		notice = "Monitor paused. It will not be checked and sends no alerts."
	}
	redirectNotice(w, r, fmt.Sprintf("/monitors/%d", id), notice)
}

func (s *Server) handleMonitorDelete(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return
	}
	if err := s.store.DeleteMonitor(r.Context(), user.OrgID, id); err != nil {
		s.notFoundOr(w, user, err)
		return
	}
	redirectNotice(w, r, "/", "Monitor deleted.")
}

// loadMonitor loads the monitor named in the URL. If it cannot, it shows
// an error page and returns false.
func (s *Server) loadMonitor(w http.ResponseWriter, r *http.Request, user store.User) (store.Monitor, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.renderError(w, http.StatusNotFound, user)
		return store.Monitor{}, false
	}
	m, err := s.store.Monitor(r.Context(), user.OrgID, id)
	if err != nil {
		s.notFoundOr(w, user, err)
		return store.Monitor{}, false
	}
	return m, true
}

// monitorFromForm reads the monitor form. It returns the monitor and a
// message for the first invalid field, or "" when everything is valid.
// The monitor is returned even when invalid, so the form can be shown again.
func monitorFromForm(r *http.Request) (store.Monitor, string) {
	m := store.Monitor{
		Name:           strings.TrimSpace(r.FormValue("name")),
		Group:          strings.TrimSpace(r.FormValue("group")),
		Public:         r.FormValue("public") == "on",
		Kind:           check.Kind(r.FormValue("kind")),
		Target:         strings.TrimSpace(r.FormValue("target")),
		LocalTarget:    strings.TrimSpace(r.FormValue("local_target")),
		Interval:       time.Duration(formInt(r, "interval")) * time.Second,
		Timeout:        time.Duration(formInt(r, "timeout")) * time.Second,
		ExpectedStatus: formInt(r, "expected_status"),
		Keyword:        r.FormValue("keyword"),
		MaxLatency:     time.Duration(formInt(r, "max_latency")) * time.Millisecond,
		Quorum:         formInt(r, "quorum"),
		Confirmations:  formInt(r, "confirmations"),
		AllRegions:     r.FormValue("all_regions") == "on",
		RegionIDs:      formIDs(r, "regions"),
		ChannelIDs:     formIDs(r, "channels"),
	}

	switch {
	case m.Name == "":
		return m, "Please give the monitor a name."
	case !slices.Contains(check.Kinds, m.Kind):
		return m, "Please choose a check type."
	case m.Target == "":
		return m, "Please enter what to check."
	case !validInterval(m.Interval):
		return m, "Please choose how often to check."
	case m.Timeout <= 0 || m.Timeout > maxTimeout:
		return m, "The timeout must be between 1 and 60 seconds."
	case m.Timeout > m.Interval:
		return m, "The timeout cannot be longer than the check interval."
	case m.ExpectedStatus != 0 && (m.ExpectedStatus < 100 || m.ExpectedStatus > 599):
		return m, "The expected status must be a valid HTTP status code, or 0 for any 2xx."
	case m.MaxLatency < 0 || m.Quorum < 0:
		return m, "Numbers cannot be negative."
	case m.Confirmations < 1 || m.Confirmations > maxConfirmations:
		return m, "Confirmations must be between 1 and 10."
	case !m.AllRegions && len(m.RegionIDs) == 0:
		return m, "Choose at least one region, or check from all regions."
	}
	if msg := validTarget(m.Kind, m.Target); msg != "" {
		return m, msg
	}
	if m.LocalTarget != "" {
		if msg := validTarget(m.Kind, m.LocalTarget); msg != "" {
			return m, "Local target: " + msg
		}
	}
	return m, ""
}

// validTarget checks that the target has the right form for its kind.
func validTarget(kind check.Kind, target string) string {
	switch kind {
	case check.KindHTTP:
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "A web page address must start with http:// or https://."
		}
	case check.KindTCP:
		if _, _, err := net.SplitHostPort(target); err != nil {
			return "A port check needs host:port, for example example.com:22."
		}
	default:
		if strings.ContainsAny(target, "/: ") {
			return "Enter just a host name, for example example.com."
		}
	}
	return ""
}

// formInt reads a whole number from the form; anything else counts as 0.
func formInt(r *http.Request, name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(name)))
	return n
}

// formIDs reads every checked box called name as a list of IDs.
func formIDs(r *http.Request, name string) []int64 {
	r.ParseForm()
	var ids []int64
	for _, v := range r.Form[name] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
