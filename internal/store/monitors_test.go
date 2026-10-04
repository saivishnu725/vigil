package store

import (
	"slices"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
)

// newMonitor creates a monitor for a test and returns it as stored.
func newMonitor(t *testing.T, s *Store, m Monitor) Monitor {
	t.Helper()
	if m.Kind == "" {
		m.Kind = check.KindHTTP
	}
	if m.Interval == 0 {
		m.Interval = time.Minute
	}
	id, err := s.CreateMonitor(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Monitor(t.Context(), m.OrgID, id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMonitorCRUD(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)

	m := newMonitor(t, s, Monitor{
		OrgID:      org,
		Name:       "Home page",
		Target:     "https://example.com",
		Timeout:    5 * time.Second,
		Keyword:    "Example",
		MaxLatency: 2 * time.Second,
		AllRegions: true,
	})
	if m.Name != "Home page" || m.Timeout != 5*time.Second || m.MaxLatency != 2*time.Second || m.State != StateUnknown {
		t.Errorf("stored monitor = %+v", m)
	}

	m.Name = "Landing page"
	if err := s.UpdateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMonitorPaused(ctx, org, m.ID, true); err != nil {
		t.Fatal(err)
	}
	m, _ = s.Monitor(ctx, org, m.ID)
	if m.Name != "Landing page" || !m.Paused {
		t.Errorf("after update: Name = %q, Paused = %v", m.Name, m.Paused)
	}

	if err := s.DeleteMonitor(ctx, org, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Monitor(ctx, org, m.ID); err != ErrNotFound {
		t.Errorf("after delete: err = %v, want ErrNotFound", err)
	}
}

func TestMonitorsForRegion(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	mumbai, _, _ := s.CreateRegion(ctx, org, "Mumbai")
	frankfurt, _, _ := s.CreateRegion(ctx, org, "Frankfurt")

	all := newMonitor(t, s, Monitor{OrgID: org, Name: "all", AllRegions: true})
	onlyMumbai := newMonitor(t, s, Monitor{OrgID: org, Name: "mumbai", RegionIDs: []int64{mumbai}})
	paused := newMonitor(t, s, Monitor{OrgID: org, Name: "paused", AllRegions: true})
	s.SetMonitorPaused(ctx, org, paused.ID, true)

	ids := func(regionID int64) []int64 {
		monitors, err := s.MonitorsForRegion(ctx, Region{ID: regionID, OrgID: org})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, m := range monitors {
			ids = append(ids, m.ID)
		}
		return ids
	}
	if got, want := ids(mumbai), []int64{all.ID, onlyMumbai.ID}; !slices.Equal(got, want) {
		t.Errorf("Mumbai checks %v, want %v", got, want)
	}
	if got, want := ids(frankfurt), []int64{all.ID}; !slices.Equal(got, want) {
		t.Errorf("Frankfurt checks %v, want %v", got, want)
	}
}
