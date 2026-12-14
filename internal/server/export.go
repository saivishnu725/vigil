package server

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// handleMonitorExport downloads a monitor's hourly uptime history as CSV.
func (s *Server) handleMonitorExport(w http.ResponseWriter, r *http.Request, user store.User) {
	m, ok := s.loadMonitor(w, r, user)
	if !ok {
		return
	}

	// The time of the export, in the server's time zone, keeps downloads
	// made on different days apart: vigil-1-my-site-2026-12-14-2216.csv
	filename := fmt.Sprintf("vigil-%d-%s-%s.csv", m.ID, safeFilename(m.Name), time.Now().Format("2006-01-02-1504"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)

	out := csv.NewWriter(w)
	out.Write([]string{"hour_utc", "rounds", "up", "degraded", "down", "uptime_percent"})
	err := s.store.UptimeHistory(r.Context(), m.ID, func(h store.HourSummary) error {
		uptime := 100 * float64(h.Up+h.Degraded) / float64(h.Rounds)
		return out.Write([]string{
			h.Hour.UTC().Format(time.RFC3339),
			strconv.Itoa(h.Rounds),
			strconv.Itoa(h.Up),
			strconv.Itoa(h.Degraded),
			strconv.Itoa(h.Down),
			strconv.FormatFloat(uptime, 'f', 2, 64),
		})
	})
	out.Flush()
	if err != nil {
		// The download has started, so all we can do is log it.
		s.log.Error("export uptime", "monitor", m.Name, "err", err)
	}
}

// safeFilename keeps only letters, digits and dashes.
func safeFilename(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			return r
		default:
			return '-'
		}
	}, name)
}
