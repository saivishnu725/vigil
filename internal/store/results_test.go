package store

import (
	"testing"
	"time"
)

func TestRound(t *testing.T) {
	at := time.Unix(600, 0)
	if got := Round(at, time.Minute); got != 10 {
		t.Errorf("Round = %d, want 10", got)
	}
	if got := Round(at.Add(59*time.Second), time.Minute); got != 10 {
		t.Errorf("Round 59s later = %d, want 10", got)
	}
}

func TestResults(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	region, _, _ := s.CreateRegion(ctx, org, "Mumbai")
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})

	r := Result{MonitorID: m.ID, RegionID: region, Round: 7, Healthy: true, Latency: 120 * time.Millisecond}
	if err := s.AddResult(ctx, r); err != nil {
		t.Fatal(err)
	}
	// A duplicate for the same round is ignored.
	r.Healthy = false
	if err := s.AddResult(ctx, r); err != nil {
		t.Fatal(err)
	}

	got, err := s.RoundResults(ctx, m.ID, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Healthy || got[0].Latency != 120*time.Millisecond {
		t.Errorf("RoundResults = %+v, want one healthy result with 120ms", got)
	}
}
