package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

func TestBuildLatencyChart(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	regions := map[int64]store.Region{1: {Name: "Mumbai"}, 2: {Name: "Ohio"}}
	hour := func(n int) time.Time { return now.Add(time.Duration(n-24) * time.Hour) }
	points := []store.LatencyPoint{
		{RegionID: 1, Start: hour(0), Average: 100 * time.Millisecond},
		{RegionID: 2, Start: hour(0), Average: 200 * time.Millisecond},
		{RegionID: 1, Start: hour(1), Average: 300 * time.Millisecond},
		// Mumbai has no data for hours 2 to 9.
		{RegionID: 1, Start: hour(10), Average: 200 * time.Millisecond},
	}

	chart := buildLatencyChart(points, regions, now, 24*time.Hour, time.Hour, time.Minute)
	if len(chart.Series) != 2 {
		t.Fatalf("got %d series, want 2", len(chart.Series))
	}
	if chart.Max != 330*time.Millisecond {
		t.Errorf("Max = %v, want 330ms", chart.Max)
	}

	mumbai := chart.Series[0]
	if mumbai.Region != "Mumbai" || mumbai.Average != 200*time.Millisecond {
		t.Errorf("first series = %s avg %v, want Mumbai avg 200ms", mumbai.Region, mumbai.Average)
	}
	// Hours 0 and 1 make a line; hour 10 is alone after a gap, so it is a dot.
	if len(mumbai.Lines) != 1 || len(mumbai.Dots) != 1 {
		t.Fatalf("Mumbai: %d lines and %d dots, want 1 and 1", len(mumbai.Lines), len(mumbai.Dots))
	}
	// Points sit in the middle of their hour, inside the plot area.
	want := plotLeft + (plotRight-plotLeft)*0.5/24
	if !strings.HasPrefix(mumbai.Lines[0], fmt.Sprintf("%.1f,", want)) {
		t.Errorf("line = %q, want to start at x=%.1f", mumbai.Lines[0], want)
	}

	// Ohio has a single point: a dot, never a line with nothing to join.
	if ohio := chart.Series[1]; len(ohio.Lines) != 0 || len(ohio.Dots) != 1 {
		t.Errorf("Ohio: %d lines and %d dots, want 0 and 1", len(ohio.Lines), len(ohio.Dots))
	}
	for _, s := range chart.Series {
		for _, d := range s.Dots {
			if d.Y < plotTop || d.Y > plotBottom {
				t.Errorf("%s dot at y=%.1f, outside the plot area", s.Region, d.Y)
			}
		}
	}
}

func TestChartSlowMonitorHasNoGaps(t *testing.T) {
	// Checked every 10 minutes, drawn in 5 minute steps: a point every
	// other step is normal and makes one line, not a row of dots.
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	var points []store.LatencyPoint
	for i := range 6 {
		points = append(points, store.LatencyPoint{RegionID: 1, Start: now.Add(-time.Hour + time.Duration(i)*10*time.Minute), Average: 100 * time.Millisecond})
	}
	chart := buildLatencyChart(points, nil, now, 24*time.Hour, 5*time.Minute, 10*time.Minute)
	if s := chart.Series[0]; len(s.Lines) != 1 || len(s.Dots) != 0 {
		t.Errorf("%d lines and %d dots, want 1 line", len(s.Lines), len(s.Dots))
	}
}

func TestTimeLabels(t *testing.T) {
	// A zone 5:30 from UTC, like India: labels must still be whole hours.
	zone := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 12, 14, 22, 10, 0, 0, zone)
	x := func(time.Time) float64 { return 0 }

	day := timeLabels(now.Add(-24*time.Hour), now, 24*time.Hour, x)
	var texts []string
	for _, l := range day {
		texts = append(texts, l.Text)
	}
	if got := strings.Join(texts, " "); got != "00:00 03:00 06:00 09:00 12:00 15:00 18:00 21:00" {
		t.Errorf("day labels = %q", got)
	}

	week := timeLabels(now.Add(-7*24*time.Hour), now, 7*24*time.Hour, x)
	if len(week) != 7 || week[0].Text != "Tue 8" || week[6].Text != "Mon 14" {
		t.Errorf("week labels = %+v, want 7 from Tue 8 to Mon 14", week)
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
