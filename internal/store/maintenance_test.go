package store

import (
	"testing"
	"time"
)

func TestInMaintenance(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	site := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})
	api := newMonitor(t, s, Monitor{OrgID: org, Name: "api", AllRegions: true})

	now := time.Now()
	s.CreateMaintenance(ctx, Maintenance{OrgID: org, MonitorID: site.ID, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)})

	check := func(name string, monitorID int64, at time.Time, want bool) {
		t.Helper()
		got, err := s.InMaintenance(ctx, org, monitorID, at)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: InMaintenance = %v, want %v", name, got, want)
		}
	}
	check("site during window", site.ID, now, true)
	check("site after window", site.ID, now.Add(2*time.Hour), false)
	check("other monitor", api.ID, now, false)

	// A window without a monitor covers every monitor.
	s.CreateMaintenance(ctx, Maintenance{OrgID: org, StartsAt: now, EndsAt: now.Add(time.Minute)})
	check("org-wide window", api.ID, now, true)

	windows, _ := s.MaintenanceWindows(ctx, org, now)
	if len(windows) != 2 {
		t.Errorf("got %d open windows, want 2", len(windows))
	}
}
