package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/probe"
)

// monitorValues is a valid monitor form.
func monitorValues() url.Values {
	return url.Values{
		"name":          {"Home page"},
		"kind":          {"http"},
		"target":        {"https://example.com"},
		"interval":      {"60"},
		"timeout":       {"10"},
		"confirmations": {"2"},
		"all_regions":   {"on"},
	}
}

func TestMonitorPages(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	if rec := b.get("/monitors/new"); rec.Code != http.StatusOK {
		t.Fatalf("new form: status %d\n%s", rec.Code, rec.Body)
	}

	bad := monitorValues()
	bad.Set("target", "example.com") // no http:// or https://
	if rec := b.post("/monitors", bad); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid target: status %d, want 400", rec.Code)
	}

	rec := b.post("/monitors", monitorValues())
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: status %d\n%s", rec.Code, rec.Body)
	}
	path, _, _ := strings.Cut(rec.Header().Get("Location"), "?")

	if rec := b.get(path); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Home page") {
		t.Errorf("detail page: status %d", rec.Code)
	}
	if rec := b.get(path + "/edit"); rec.Code != http.StatusOK {
		t.Errorf("edit form: status %d", rec.Code)
	}
	if rec := b.post(path+"/pause", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("pause: status %d", rec.Code)
	}
	if rec := b.get("/"); !strings.Contains(rec.Body.String(), "paused") {
		t.Errorf("dashboard does not show the monitor as paused")
	}

	// Someone from another org cannot see it.
	other := signUp(t, srv, "other@example.com")
	if rec := other.get(path); rec.Code != http.StatusNotFound {
		t.Errorf("other org: status %d, want 404", rec.Code)
	}

	if rec := b.post(path+"/delete", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("delete: status %d", rec.Code)
	}
	if rec := b.get(path); rec.Code != http.StatusNotFound {
		t.Errorf("after delete: status %d, want 404", rec.Code)
	}
}

func TestMonitorLocalCheck(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")
	other := signUp(t, srv, "other@example.com")
	ctx := t.Context()

	addProbe := func(email, name string) (int64, string) {
		t.Helper()
		user, err := srv.store.UserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		id, code, err := srv.store.CreateRegion(ctx, user.OrgID, name)
		if err != nil {
			t.Fatal(err)
		}
		_, key, err := srv.store.EnrollRegion(ctx, code)
		if err != nil {
			t.Fatal(err)
		}
		if err := srv.store.ApproveRegion(ctx, user.OrgID, id); err != nil {
			t.Fatal(err)
		}
		return id, key
	}
	localID, localKey := addProbe("me@example.com", "Office")
	publicID, publicKey := addProbe("me@example.com", "Mumbai")
	otherID, _ := addProbe("other@example.com", "Other org")

	resultPosted := make(chan struct{}, 1)
	h := srv.Handler()
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
		if r.URL.Path == api.PathLocalResult && r.Header.Get("Authorization") == "Bearer "+localKey {
			resultPosted <- struct{}{}
		}
	}))
	defer httpServer.Close()

	v := monitorValues()
	v.Del("all_regions")
	v.Set("regions", fmt.Sprint(publicID))
	v.Set("local_target", "invalid-address")
	if rec := b.post("/monitors", v); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Local target:") {
		t.Fatalf("invalid local target: status %d", rec.Code)
	}
	v.Set("local_target", httpServer.URL+"/health")
	rec := b.post("/monitors", v)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: status %d", rec.Code)
	}
	path, _, _ := strings.Cut(rec.Header().Get("Location"), "?")
	body := b.get(path).Body.String()
	if !strings.Contains(body, "<button>Local</button>") || !strings.Contains(body, ">Office</option>") {
		t.Error("the page should offer the Local button and the Office probe")
	}
	if rec := b.post(path+"/local", url.Values{"region": {fmt.Sprint(otherID)}}); rec.Code != http.StatusNotFound {
		t.Errorf("queue for another org's probe: got %d, want 404", rec.Code)
	}

	form := url.Values{"region": {fmt.Sprint(localID)}}
	if rec := other.post(path+"/local", form); rec.Code != http.StatusNotFound {
		t.Errorf("queue for another org's monitor: got %d, want 404", rec.Code)
	}
	if rec := b.post(path+"/local", form); rec.Code != http.StatusSeeOther {
		t.Fatalf("queue: status %d", rec.Code)
	}
	if body := b.get(path).Body.String(); !strings.Contains(body, "Waiting for <strong>Office</strong>") {
		t.Error("the pending check should name the chosen probe")
	}
	var localWork, publicWork api.MonitorsResponse
	call(t, h, "GET", api.PathMonitors, localKey, nil, &localWork)
	call(t, h, "GET", api.PathMonitors, publicKey, nil, &publicWork)
	if localWork.LocalCheck == nil || localWork.LocalCheck.Monitor.Target != v.Get("local_target") || len(localWork.Monitors) != 0 {
		t.Fatalf("Office work = %+v, want only a manual check of the alternate address", localWork)
	}
	if publicWork.LocalCheck != nil || len(publicWork.Monitors) != 1 || publicWork.Monitors[0].Target != v.Get("target") {
		t.Fatalf("Mumbai work = %+v, want only the scheduled check of the regular address", publicWork)
	}

	// A different probe cannot finish the request, even with its ID.
	call(t, h, "POST", api.PathLocalResult, publicKey, api.LocalResult{ID: localWork.LocalCheck.ID, Reason: "wrong probe"}, nil)
	if body := b.get(path).Body.String(); !strings.Contains(body, "Waiting for <strong>Office</strong>") {
		t.Fatal("another probe finished the local check")
	}

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := probe.NewClient(httpServer.URL, localKey, httpServer.Client())
	agent := probe.NewAgent(client, httpServer.Client(), []string{"127.0.0.1:1"}, srv.log)
	go agent.Run(runCtx)
	select {
	case <-resultPosted:
	case <-runCtx.Done():
		t.Fatal("the Office probe did not report a result")
	}
	if body := b.get(path).Body.String(); !strings.Contains(body, "HTTP 204") || !strings.Contains(body, "<strong>Passed</strong>") {
		t.Error("the selected probe's result is missing from the monitor page")
	}
}

func TestIncidentPages(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")
	rec := b.post("/monitors", monitorValues())
	path, _, _ := strings.Cut(rec.Header().Get("Location"), "?")

	user, _ := srv.store.UserByEmail(t.Context(), "me@example.com")
	monitors, _ := srv.store.Monitors(t.Context(), user.OrgID)
	srv.store.RecordIncident(t.Context(), monitors[0].ID, "down", "Mumbai, Ohio", time.Now())

	for _, page := range []string{"/incidents", path} {
		rec := b.get(page)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Mumbai, Ohio") || !strings.Contains(rec.Body.String(), "ongoing") {
			t.Errorf("%s: status %d, incident not shown", page, rec.Code)
		}
	}
}

func TestDashboardGroups(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	for _, group := range []string{"Staging", "Production", ""} {
		v := monitorValues()
		v.Set("name", "site "+group)
		v.Set("group", group)
		b.post("/monitors", v)
	}

	body := b.get("/").Body.String()
	ungrouped := strings.Index(body, "Ungrouped")
	production := strings.Index(body, ">Production<")
	staging := strings.Index(body, ">Staging<")
	if ungrouped < 0 || production < 0 || staging < 0 || !(ungrouped < production && production < staging) {
		t.Errorf("group headings missing or out of order: %d %d %d", ungrouped, production, staging)
	}
}

func TestExportCSV(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")
	rec := b.post("/monitors", monitorValues())
	path, _, _ := strings.Cut(rec.Header().Get("Location"), "?")

	user, _ := srv.store.UserByEmail(t.Context(), "me@example.com")
	monitors, _ := srv.store.Monitors(t.Context(), user.OrgID)
	hour := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for _, state := range []string{"up", "up", "up", "down"} {
		srv.store.AddRoundSummary(t.Context(), monitors[0].ID, hour, state)
	}

	rec = b.get(path + "/export.csv")
	// e.g. attachment; filename="vigil-1-Example-2026-12-14-2216.csv"
	disposition := rec.Header().Get("Content-Disposition")
	if !regexp.MustCompile(`filename="vigil-\d+-[A-Za-z0-9-]+-\d{4}-\d{2}-\d{2}-\d{4}\.csv"$`).MatchString(disposition) {
		t.Errorf("Content-Disposition = %q, want a filename ending in the date and time", disposition)
	}
	want := "hour_utc,rounds,up,degraded,down,uptime_percent\n2026-03-01T10:00:00Z,4,3,0,1,75.00\n"
	if rec.Body.String() != want {
		t.Errorf("CSV =\n%s\nwant\n%s", rec.Body, want)
	}
}

func TestMonitorIntervals(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	if body := b.get("/monitors/new").Body.String(); !strings.Contains(body, "(TEST ONLY) 5 seconds") {
		t.Error("the form does not offer the 5 second test interval")
	}

	tests := []struct {
		interval, timeout string
		want              int
	}{
		{"5", "3", http.StatusSeeOther},     // test interval
		{"10", "10", http.StatusSeeOther},   // timeout equal to the interval
		{"5", "10", http.StatusBadRequest},  // timeout longer than the interval
		{"45", "10", http.StatusBadRequest}, // not one of the choices
	}
	for _, tt := range tests {
		v := monitorValues()
		v.Set("interval", tt.interval)
		v.Set("timeout", tt.timeout)
		if rec := b.post("/monitors", v); rec.Code != tt.want {
			t.Errorf("interval %ss, timeout %ss: status %d, want %d", tt.interval, tt.timeout, rec.Code, tt.want)
		}
	}
}
