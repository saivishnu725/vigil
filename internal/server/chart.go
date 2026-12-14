package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// Size of the response time chart, in SVG units. The lines are drawn in
// the plot area, which leaves room around it for the labels.
const (
	chartWidth  = 800
	chartHeight = 230
	plotLeft    = 60  // room for the response time labels
	plotRight   = 785 // a little room so dots at the edge are not cut off
	plotTop     = 12
	plotBottom  = 200 // the time labels go below this
)

// chartColors are used for the regions in turn.
var chartColors = []string{"#0969da", "#cf222e", "#1a7f37", "#8250df", "#bc4c00", "#1b7c83", "#6e7781"}

// latencyChart is a line chart of response times, one line per region.
type latencyChart struct {
	Width, Height int
	Left, Right   int // edges of the plot area
	Top, Bottom   int
	TextRight     int // where the response time labels end
	TickBottom    int // where the little marks under the times end
	TextBelow     int // where the time labels sit
	Series        []chartSeries
	Max           time.Duration // the value at the top of the chart
	Gridlines     []chartLabel  // response time lines across the chart
	Times         []chartLabel  // time labels along the bottom
}

// chartSeries is one region's line.
type chartSeries struct {
	Region  string
	Color   string
	Lines   []string      // "x,y x,y ..." for SVG <polyline>s, one per run of data
	Dots    []chartPoint  // points with no data on either side
	Average time.Duration // over the whole window
}

// chartPoint is a position in the chart.
type chartPoint struct {
	X, Y float64
}

// chartLabel is a piece of text at a position: X for time labels, Y for
// gridlines.
type chartLabel struct {
	X, Y float64
	Text string
}

// buildLatencyChart turns points into chart lines. Times run from
// now-window on the left to now on the right. step is how long each point
// covers; a point is drawn in the middle of its period. interval is how
// often the monitor is checked. Where there is no data for longer than one
// step or interval (the site was down, or the probe stopped) the line is
// broken.
func buildLatencyChart(points []store.LatencyPoint, regions map[int64]store.Region, now time.Time, window, step, interval time.Duration) latencyChart {
	chart := latencyChart{
		Width: chartWidth, Height: chartHeight,
		Left: plotLeft, Right: plotRight, Top: plotTop, Bottom: plotBottom,
		TextRight: plotLeft - 8, TickBottom: plotBottom + 5, TextBelow: plotBottom + 20,
	}
	if len(points) == 0 {
		return chart
	}
	start := now.Add(-window)

	// xFor and yFor turn a time and a response time into a position.
	xFor := func(t time.Time) float64 {
		return plotLeft + (plotRight-plotLeft)*float64(t.Sub(start))/float64(window)
	}
	yFor := func(d time.Duration) float64 {
		return plotBottom - (plotBottom-plotTop)*float64(d)/float64(chart.Max)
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
	for _, d := range []time.Duration{chart.Max / 2, chart.Max} {
		chart.Gridlines = append(chart.Gridlines, chartLabel{Y: yFor(d), Text: roundLatency(d).String()})
	}
	chart.Times = timeLabels(start, now, window, xFor)

	// Group the points by region, keeping the order regions first appear in.
	var order []int64
	byRegion := make(map[int64][]store.LatencyPoint)
	for _, p := range points {
		if _, seen := byRegion[p.RegionID]; !seen {
			order = append(order, p.RegionID)
		}
		byRegion[p.RegionID] = append(byRegion[p.RegionID], p)
	}

	for i, regionID := range order {
		series := chartSeries{Color: chartColors[i%len(chartColors)]}
		series.Region = regions[regionID].Name
		if series.Region == "" {
			series.Region = fmt.Sprintf("region %d", regionID)
		}

		var run []chartPoint // points next to each other in time
		var total time.Duration
		finishRun := func() {
			switch len(run) {
			case 0:
			case 1:
				series.Dots = append(series.Dots, run[0])
			default:
				coords := make([]string, len(run))
				for j, pt := range run {
					coords[j] = fmt.Sprintf("%.1f,%.1f", pt.X, pt.Y)
				}
				series.Lines = append(series.Lines, strings.Join(coords, " "))
			}
			run = nil
		}

		// A monitor checked every 10 minutes has a point every other step,
		// which is not a gap.
		gap := max(step, interval)
		regionPoints := byRegion[regionID]
		for j, p := range regionPoints {
			if j > 0 && p.Start.Sub(regionPoints[j-1].Start) > gap {
				finishRun() // a gap: start a new line
			}
			run = append(run, chartPoint{X: xFor(p.Start.Add(step / 2)), Y: yFor(p.Average)})
			total += p.Average
		}
		finishRun()

		series.Average = roundLatency(total / time.Duration(len(regionPoints)))
		chart.Series = append(chart.Series, series)
	}
	return chart
}

// timeLabels returns labels for the bottom of the chart, in the server's
// time zone: every 3 hours for a day ("15:00"), every midnight for longer
// windows ("Mon 14").
func timeLabels(start, end time.Time, window time.Duration, xFor func(time.Time) float64) []chartLabel {
	var labels []chartLabel
	year, month, day := start.Date()
	loc := start.Location()

	if window <= 24*time.Hour {
		// Go through each whole hour and label every third one.
		t := time.Date(year, month, day, start.Hour(), 0, 0, 0, loc)
		for ; t.Before(end); t = t.Add(time.Hour) {
			if t.After(start) && t.Hour()%3 == 0 {
				labels = append(labels, chartLabel{X: xFor(t), Text: t.Format("15:04")})
			}
		}
		return labels
	}

	// time.Date handles a day number past the end of the month: 32 January
	// becomes 1 February.
	for i := 1; ; i++ {
		t := time.Date(year, month, day+i, 0, 0, 0, 0, loc)
		if !t.Before(end) {
			return labels
		}
		labels = append(labels, chartLabel{X: xFor(t), Text: t.Format("Mon 2")})
	}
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
