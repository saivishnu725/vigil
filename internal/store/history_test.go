package store

import (
	"testing"
	"time"
)

func TestPruneKeepsSummaries(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	region, _, _ := s.CreateRegion(ctx, org, "Mumbai")
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})

	old := time.Now().Add(-30 * 24 * time.Hour)
	s.AddResult(ctx, Result{MonitorID: m.ID, RegionID: region, Round: 1, CheckedAt: old, Healthy: true, Latency: 100 * time.Millisecond})
	s.AddRoundSummary(ctx, m.ID, old, StateUp)

	deleted, err := s.PruneResults(ctx, time.Now().Add(-RawRetention))
	if err != nil || deleted != 1 {
		t.Fatalf("PruneResults = %d, %v, want 1 deleted", deleted, err)
	}

	var rounds, samples int
	s.db.QueryRow(`SELECT rounds FROM uptime_hourly WHERE monitor_id = ?`, m.ID).Scan(&rounds)
	s.db.QueryRow(`SELECT samples FROM latency_hourly WHERE monitor_id = ?`, m.ID).Scan(&samples)
	if rounds != 1 || samples != 1 {
		t.Errorf("summaries after prune: rounds = %d, samples = %d, want 1 and 1", rounds, samples)
	}
}

func TestUptime(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})
	now := time.Now()

	if _, ok, _ := s.Uptime(ctx, m.ID, now.Add(-time.Hour)); ok {
		t.Error("no data: ok = true, want false")
	}

	// 2 up, 1 degraded, 1 down in the last hour: 3 of 4 available.
	for _, state := range []string{StateUp, StateUp, StateDegraded, StateDown} {
		s.AddRoundSummary(ctx, m.ID, now, state)
	}
	// A down round long ago, outside a 1-day window.
	s.AddRoundSummary(ctx, m.ID, now.Add(-48*time.Hour), StateDown)

	got, ok, err := s.Uptime(ctx, m.ID, now.Add(-24*time.Hour))
	if err != nil || !ok || got != 75 {
		t.Errorf("Uptime = %v, %v, %v, want 75, true, nil", got, ok, err)
	}
}

func TestLatencyBelowOneMillisecond(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	region, _, _ := s.CreateRegion(ctx, org, "Local")
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})
	now := time.Now()

	s.AddResult(ctx, Result{MonitorID: m.ID, RegionID: region, Round: 1, CheckedAt: now, Healthy: true, Latency: 300 * time.Microsecond})
	s.AddResult(ctx, Result{MonitorID: m.ID, RegionID: region, Round: 2, CheckedAt: now, Healthy: true, Latency: 500 * time.Microsecond})

	points, err := s.LatencyHistory(ctx, m.ID, now.Add(-time.Hour))
	if err != nil || len(points) != 1 {
		t.Fatalf("LatencyHistory = %v, %v, want 1 point", points, err)
	}
	if points[0].Average != 400*time.Microsecond || points[0].Max != 500*time.Microsecond {
		t.Errorf("average %v, max %v, want 400µs and 500µs", points[0].Average, points[0].Max)
	}
	results, _ := s.RoundResults(ctx, m.ID, 1)
	if len(results) != 1 || results[0].Latency != 300*time.Microsecond {
		t.Errorf("RoundResults = %+v, want latency 300µs", results)
	}
}
