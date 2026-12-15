package server

import (
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/store"
)

func TestEvaluateMonitor(t *testing.T) {
	srv, org := newTestServer(t)
	ctx := t.Context()
	st := srv.store

	// Three active regions and one that is still pending.
	var regionIDs []int64
	for _, name := range []string{"Mumbai", "Frankfurt", "Ohio", "Pending"} {
		id, code, _ := st.CreateRegion(ctx, org, name)
		st.EnrollRegion(ctx, code)
		if name != "Pending" {
			st.ApproveRegion(ctx, org, id)
		}
		regionIDs = append(regionIDs, id)
	}

	id, _ := st.CreateMonitor(ctx, store.Monitor{
		OrgID: org, Name: "site", Kind: check.KindHTTP, Target: "https://example.com",
		Interval: time.Minute, Timeout: time.Second, Confirmations: 2, AllRegions: true,
	})

	// report saves one round of results: healthy[i] is region i's vote.
	report := func(round int64, healthy ...bool) {
		for i, ok := range healthy {
			st.AddResult(ctx, store.Result{MonitorID: id, RegionID: regionIDs[i], Round: round, Healthy: ok})
		}
	}
	// evaluate counts rounds up to and including round.
	evaluate := func(round int64) store.Monitor {
		m, _ := st.Monitor(ctx, org, id)
		regions, _ := srv.regionMap(ctx, org)
		now := time.Unix(round*60, 0).Add(roundWait(m))
		if err := srv.evaluateMonitor(ctx, m, regions, now); err != nil {
			t.Fatal(err)
		}
		m, _ = st.Monitor(ctx, org, id)
		return m
	}

	const r = 1000
	report(r, true, true, true)
	if m := evaluate(r); m.State != store.StateUp {
		t.Fatalf("round 1: State = %q, want up", m.State)
	}

	// Mumbai alone fails: degraded needs confirming, so one round is not enough.
	report(r+1, false, true, true)
	if m := evaluate(r + 1); m.State != store.StateUp {
		t.Errorf("round 2: State = %q, want still up", m.State)
	}
	report(r+2, false, true, true)
	if m := evaluate(r + 2); m.State != store.StateDegraded || m.FailingRegions != "Mumbai" {
		t.Errorf("round 3: State = %q, FailingRegions = %q, want degraded, Mumbai", m.State, m.FailingRegions)
	}

	// Two of three fail (the pending region's vote does not count), twice.
	report(r+3, false, false, true, false)
	report(r+4, false, false, true, false)
	if m := evaluate(r + 4); m.State != store.StateDown || m.FailingRegions != "Mumbai, Frankfurt" {
		t.Errorf("round 5: State = %q, FailingRegions = %q, want down, Mumbai, Frankfurt", m.State, m.FailingRegions)
	}

	// Rounds where nobody reports change nothing.
	if m := evaluate(r + 6); m.State != store.StateDown {
		t.Errorf("silent rounds: State = %q, want still down", m.State)
	}
}

func TestEvaluateAbstainingRegions(t *testing.T) {
	srv, org := newTestServer(t)
	ctx := t.Context()
	st := srv.store

	// Mumbai can ping; the two Heroku regions cannot.
	var regionIDs []int64
	for _, name := range []string{"Mumbai", "Heroku 1", "Heroku 2"} {
		id, code, _ := st.CreateRegion(ctx, org, name)
		st.EnrollRegion(ctx, code)
		st.ApproveRegion(ctx, org, id)
		regionIDs = append(regionIDs, id)
	}
	id, _ := st.CreateMonitor(ctx, store.Monitor{
		OrgID: org, Name: "ping", Kind: check.KindPing, Target: "example.com",
		Interval: time.Minute, Timeout: time.Second, Confirmations: 1, AllRegions: true,
	})

	// report saves one round: Mumbai's result, and the Heroku regions'
	// "cannot run this check" results.
	report := func(round int64, mumbaiReports, mumbaiHealthy bool) {
		if mumbaiReports {
			st.AddResult(ctx, store.Result{MonitorID: id, RegionID: regionIDs[0], Round: round, Healthy: mumbaiHealthy})
		}
		for _, heroku := range regionIDs[1:] {
			st.AddResult(ctx, store.Result{MonitorID: id, RegionID: heroku, Round: round, Unsupported: true})
		}
	}
	evaluate := func(round int64) store.Monitor {
		m, _ := st.Monitor(ctx, org, id)
		regions, _ := srv.regionMap(ctx, org)
		if err := srv.evaluateMonitor(ctx, m, regions, time.Unix(round*60, 0).Add(roundWait(m))); err != nil {
			t.Fatal(err)
		}
		m, _ = st.Monitor(ctx, org, id)
		return m
	}

	const r = 1000
	// Two abstain, Mumbai sees it up: up, not down.
	report(r, true, true)
	if m := evaluate(r); m.State != store.StateUp {
		t.Fatalf("2 abstain, 1 up: State = %q, want up", m.State)
	}
	// Mumbai alone sees it down: 1 of 1 voting region is a majority.
	report(r+1, true, false)
	if m := evaluate(r + 1); m.State != store.StateDown || m.FailingRegions != "Mumbai" {
		t.Errorf("2 abstain, 1 down: State = %q, FailingRegions = %q, want down, Mumbai", m.State, m.FailingRegions)
	}
	// Mumbai recovers, then stops reporting: only abstentions are left, so
	// the monitor must not keep showing a state nobody checked.
	report(r+2, true, true)
	evaluate(r + 2)
	report(r+3, false, false)
	if m := evaluate(r + 3); m.State != store.StateUnknown {
		t.Errorf("all abstain: State = %q, want unknown", m.State)
	}
}
