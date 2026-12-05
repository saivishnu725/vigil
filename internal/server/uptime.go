package server

import (
	"context"
	"fmt"
	"time"
)

// Uptime windows shown in the portal.
const (
	day   = 24 * time.Hour
	week  = 7 * day
	month = 30 * day
	year  = 365 * day
)

// uptimeText returns a monitor's uptime over the last window as text,
// like "99.95%", or "—" when there is no data yet.
func (s *Server) uptimeText(ctx context.Context, monitorID int64, window time.Duration) string {
	percent, ok, err := s.store.Uptime(ctx, monitorID, time.Now().Add(-window))
	if err != nil {
		s.log.Error("uptime", "err", err)
	}
	if !ok {
		return "—"
	}
	return formatPercent(percent)
}

// formatPercent shows a percentage with two decimals. It never rounds up
// to 100%, so a single failure stays visible.
func formatPercent(p float64) string {
	if p < 100 && p > 99.99 {
		return "99.99%"
	}
	return fmt.Sprintf("%.2f%%", p)
}

// uptimeSummary is a monitor's uptime over the standard windows.
type uptimeSummary struct {
	Day, Week, Month, Year string
}

// uptimeSummaryFor fills in every window for one monitor.
func (s *Server) uptimeSummaryFor(ctx context.Context, monitorID int64) uptimeSummary {
	return uptimeSummary{
		Day:   s.uptimeText(ctx, monitorID, day),
		Week:  s.uptimeText(ctx, monitorID, week),
		Month: s.uptimeText(ctx, monitorID, month),
		Year:  s.uptimeText(ctx, monitorID, year),
	}
}
