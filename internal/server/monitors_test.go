package server

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/store"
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

func TestMonitorProbeTargets(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")
	ctx := t.Context()
	user, err := srv.store.UserByEmail(ctx, "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	addProbe := func(name string) (int64, string) {
		t.Helper()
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
	officeID, officeKey := addProbe("Office")
	_, remoteKey := addProbe("Mumbai")

	v := monitorValues()
	v.Set("alternate_regions", fmt.Sprint(officeID))
	if rec := b.post("/monitors", v); rec.Code != http.StatusBadRequest {
		t.Fatalf("Local without an alternate target: status %d, want 400", rec.Code)
	}
	v.Set("alternate_target", "http://192.0.2.10/health")
	rec := b.post("/monitors", v)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: status %d\n%s", rec.Code, rec.Body)
	}
	path, _, _ := strings.Cut(rec.Header().Get("Location"), "?")
	if body := b.get(path + "/edit").Body.String(); !strings.Contains(body, fmt.Sprintf(`value="%d" selected>Local`, officeID)) {
		t.Error("the selected Local mode is missing from the edit form")
	}

	h := srv.Handler()
	checkTarget := func(key, target string) api.Monitor {
		t.Helper()
		var resp api.MonitorsResponse
		if code := call(t, h, "GET", api.PathMonitors, key, nil, &resp); code != http.StatusOK ||
			len(resp.Monitors) != 1 || resp.Monitors[0].Target != target {
			t.Fatalf("work = %+v, status %d, want one monitor with target %s", resp, code, target)
		}
		return resp.Monitors[0]
	}
	office := checkTarget(officeKey, v.Get("alternate_target"))
	remote := checkTarget(remoteKey, v.Get("target"))
	if office.ID != remote.ID || office.IntervalSeconds != remote.IntervalSeconds {
		t.Fatal("both probes should receive the same monitor and interval")
	}
	now := time.Now()
	req := api.ResultsRequest{
		SelfHealthy: true,
		Results:     []api.Result{{MonitorID: office.ID, CheckedAt: now, Healthy: true}},
	}
	for _, key := range []string{officeKey, remoteKey} {
		if code := call(t, h, "POST", api.PathResults, key, req, nil); code != http.StatusAccepted {
			t.Fatalf("report: status %d", code)
		}
	}
	results, err := srv.store.RoundResults(ctx, office.ID, store.Round(now, time.Minute))
	if err != nil || len(results) != 2 {
		t.Fatalf("round has %d results, want one per probe, err = %v", len(results), err)
	}

	v.Del("alternate_regions")
	v.Del("all_regions")
	v.Set("regions", fmt.Sprint(officeID))
	if rec := b.post(path, v); rec.Code != http.StatusSeeOther {
		t.Fatalf("edit: status %d\n%s", rec.Code, rec.Body)
	}
	checkTarget(officeKey, v.Get("target"))
	var resp api.MonitorsResponse
	if code := call(t, h, "GET", api.PathMonitors, remoteKey, nil, &resp); code != http.StatusOK || len(resp.Monitors) != 0 {
		t.Errorf("unselected probe: status %d, work %+v", code, resp)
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
