package server

import (
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

func TestBuildLatencyChart(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	regions := map[int64]store.Region{1: {Name: "Mumbai"}, 2: {Name: "Ohio"}}
	points := []store.LatencyPoint{
		{RegionID: 1, Start: now.Add(-24 * time.Hour), Average: 100 * time.Millisecond},
		{RegionID: 2, Start: now.Add(-24 * time.Hour), Average: 200 * time.Millisecond},
		{RegionID: 1, Start: now.Add(-12 * time.Hour), Average: 300 * time.Millisecond},
	}

	chart := buildLatencyChart(points, regions, now, 24*time.Hour, time.Hour)
	if len(chart.Series) != 2 {
		t.Fatalf("got %d lines, want 2", len(chart.Series))
	}
	mumbai := chart.Series[0]
	if mumbai.Region != "Mumbai" || mumbai.Average != 200*time.Millisecond {
		t.Errorf("first line = %s avg %v, want Mumbai avg 200ms", mumbai.Region, mumbai.Average)
	}
	// Points are drawn in the middle of their hour: the first is half an
	// hour (1/48 of the width) from the left edge.
	if !strings.HasPrefix(mumbai.Points, "16.7,") {
		t.Errorf("Points = %q, want to start at x=16.7", mumbai.Points)
	}
	if chart.Max != 330*time.Millisecond {
		t.Errorf("Max = %v, want 330ms", chart.Max)
	}
}

func TestRoundLatency(t *testing.T) {
	tests := []struct {
		in, want time.Duration
	}{
		{274400 * time.Microsecond, 274 * time.Millisecond},
		{1236 * time.Microsecond, 1240 * time.Microsecond},
		{403 * time.Microsecond, 400 * time.Microsecond},
	}
	for _, tt := range tests {
		if got := roundLatency(tt.in); got != tt.want {
			t.Errorf("roundLatency(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
