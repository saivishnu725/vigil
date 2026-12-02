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
