package store

import (
	"slices"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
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

func TestUnsupportedResults(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	heroku, _, _ := s.CreateRegion(ctx, org, "Heroku")
	mumbai, _, _ := s.CreateRegion(ctx, org, "Mumbai")
	ping := newMonitor(t, s, Monitor{OrgID: org, Name: "ping", Kind: check.KindPing, AllRegions: true})

	add := func(region, round int64, unsupported bool) {
		err := s.AddResult(ctx, Result{MonitorID: ping.ID, RegionID: region, Round: round, Unsupported: unsupported})
		if err != nil {
			t.Fatal(err)
		}
	}
	add(heroku, 1, true)
	add(mumbai, 1, false)

	got, _ := s.RoundResults(ctx, ping.ID, 1)
	if len(got) != 2 || !got[0].Unsupported || got[1].Unsupported {
		t.Errorf("RoundResults = %+v, want Heroku unsupported and Mumbai not", got)
	}
	if ids, _ := s.UnsupportedRegions(ctx, ping.ID); !slices.Equal(ids, []int64{heroku}) {
		t.Errorf("UnsupportedRegions = %v, want [%d]", ids, heroku)
	}
	kinds, _ := s.UnsupportedKinds(ctx, org)
	if !slices.Equal(kinds[heroku], []string{"ping"}) || len(kinds) != 1 {
		t.Errorf("UnsupportedKinds = %v, want only Heroku: ping", kinds)
	}

	// Once Heroku can ping again, its latest result no longer says so.
	add(heroku, 2, false)
	if ids, _ := s.UnsupportedRegions(ctx, ping.ID); len(ids) != 0 {
		t.Errorf("after a normal result: UnsupportedRegions = %v, want none", ids)
	}
}
