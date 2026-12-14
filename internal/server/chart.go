package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// Size of the response time chart, in SVG units.
const (
	chartWidth  = 800
	chartHeight = 200
)

// chartColors are used for the regions in turn.
var chartColors = []string{"#0969da", "#cf222e", "#1a7f37", "#8250df", "#bc4c00", "#1b7c83", "#6e7781"}

// latencyChart is a line chart of response times, one line per region.
type latencyChart struct {
	Width, Height int
	Series        []chartSeries
	Max           time.Duration // the value at the top of the chart
	Window        string        // e.g. "24h"
}

// chartSeries is one region's line.
type chartSeries struct {
	Region  string
	Color   string
	Points  string        // "x,y x,y ..." for an SVG <polyline>
	Average time.Duration // over the whole window
}

// buildLatencyChart turns points into chart lines. Times run from
// now-window on the left to now on the right. step is how long each point
// covers; a point is drawn in the middle of its period.
func buildLatencyChart(points []store.LatencyPoint, regions map[int64]store.Region, now time.Time, window, step time.Duration) latencyChart {
	chart := latencyChart{Width: chartWidth, Height: chartHeight, Window: window.String()}
	if len(points) == 0 {
		return chart
	}

	// Find the top of the chart, with some room above the highest point.
	var highest time.Duration
	for _, p := range points {
		highest = max(highest, p.Average)
	}
	chart.Max = roundLatency(highest * 11 / 10)
	if chart.Max == 0 {
		chart.Max = time.Millisecond
	}

	// Group the points by region, keeping the order regions first appear in.
	var order []int64
	byRegion := make(map[int64][]store.LatencyPoint)
	for _, p := range points {
		if _, seen := byRegion[p.RegionID]; !seen {
			order = append(order, p.RegionID)
		}
		byRegion[p.RegionID] = append(byRegion[p.RegionID], p)
	}

	start := now.Add(-window)
	for i, regionID := range order {
		var coords []string
		var total time.Duration
		for _, p := range byRegion[regionID] {
			middle := p.Start.Add(step / 2)
			x := float64(chartWidth) * float64(middle.Sub(start)) / float64(window)
			y := float64(chartHeight) * (1 - float64(p.Average)/float64(chart.Max))
			coords = append(coords, fmt.Sprintf("%.1f,%.1f", x, y))
			total += p.Average
		}
		name := regions[regionID].Name
		if name == "" {
			name = fmt.Sprintf("region %d", regionID)
		}
		chart.Series = append(chart.Series, chartSeries{
			Region:  name,
			Color:   chartColors[i%len(chartColors)],
			Points:  strings.Join(coords, " "),
			Average: roundLatency(total / time.Duration(len(byRegion[regionID]))),
		})
	}
	return chart
}

// roundLatency rounds a response time for display: to the millisecond when
// it is at least 10ms (e.g. 274ms), and to 10µs below that (e.g. 1.24ms,
// 400µs), so fast local checks do not all show as 0.
func roundLatency(d time.Duration) time.Duration {
	if d >= 10*time.Millisecond {
		return d.Round(time.Millisecond)
	}
	return d.Round(10 * time.Microsecond)
}
