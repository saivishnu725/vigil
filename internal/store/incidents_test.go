package store

import (
	"testing"
	"time"
)

func TestRecordIncident(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})
	start := time.Unix(1_000_000, 0)

	steps := []struct {
		state, regions string
		at             time.Duration
	}{
		{StateDegraded, "Mumbai", 0},
		{StateDown, "Mumbai, Ohio", time.Minute},
		{StateUp, "", 5 * time.Minute},
		{StateUp, "", 6 * time.Minute}, // nothing open: no change
	}
	for _, step := range steps {
		if err := s.RecordIncident(ctx, m.ID, step.state, step.regions, start.Add(step.at)); err != nil {
			t.Fatal(err)
		}
	}

	incidents, err := s.MonitorIncidents(ctx, m.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(incidents) != 1 {
		t.Fatalf("got %d incidents, want 1", len(incidents))
	}
	got := incidents[0]
	if got.State != StateDown || got.Regions != "Mumbai, Ohio" || got.Open() || got.Duration(time.Now()) != 5*time.Minute {
		t.Errorf("incident = %+v, want down from Mumbai, Ohio lasting 5m", got)
	}
}
