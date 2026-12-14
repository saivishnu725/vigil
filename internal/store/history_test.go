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

func TestRecentLatency(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	region, _, _ := s.CreateRegion(ctx, org, "Mumbai")
	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true})
	start := time.Now().Truncate(5 * time.Minute).Add(-10 * time.Minute)

	add := func(round int64, at time.Time, healthy bool, latency time.Duration) {
		s.AddResult(ctx, Result{MonitorID: m.ID, RegionID: region, Round: round, CheckedAt: at, Healthy: healthy, Latency: latency})
	}
	add(1, start, true, 100*time.Millisecond)
	add(2, start.Add(time.Minute), true, 300*time.Millisecond)
	add(3, start.Add(2*time.Minute), false, 9*time.Second) // failures are left out
	add(4, start.Add(5*time.Minute), true, 50*time.Millisecond)

	points, err := s.RecentLatency(ctx, m.ID, start.Add(-time.Hour), 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 {
		t.Fatalf("got %d points, want 2: %+v", len(points), points)
	}
	first := points[0]
	if !first.Start.Equal(start) || first.Average != 200*time.Millisecond || first.Max != 300*time.Millisecond {
		t.Errorf("first point = %+v, want start %v, average 200ms, max 300ms", first, start)
	}
	if points[1].Average != 50*time.Millisecond {
		t.Errorf("second point average = %v, want 50ms", points[1].Average)
	}
}
