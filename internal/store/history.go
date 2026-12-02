package store

import (
	"context"
	"database/sql"
	"time"
)

// RawRetention is how long raw check results are kept. Hourly summaries
// are kept forever.
const RawRetention = 7 * 24 * time.Hour

// hourOf returns the start of the hour t falls in, as Unix seconds.
func hourOf(t time.Time) int64 {
	return t.Truncate(time.Hour).Unix()
}

// AddRoundSummary counts one decided round of a monitor in its hour.
func (s *Store) AddRoundSummary(ctx context.Context, monitorID int64, at time.Time, state string) error {
	var up, degraded, down int
	switch state {
	case StateUp:
		up = 1
	case StateDegraded:
		degraded = 1
	case StateDown:
		down = 1
	default:
		return nil // unknown rounds are not counted
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO uptime_hourly (monitor_id, hour, rounds, up, degraded, down) VALUES (?, ?, 1, ?, ?, ?)
		 ON CONFLICT (monitor_id, hour) DO UPDATE SET
		     rounds = rounds + 1, up = up + excluded.up,
		     degraded = degraded + excluded.degraded, down = down + excluded.down`,
		monitorID, hourOf(at), up, degraded, down)
	return err
}

// addLatencySample adds one healthy check's response time to its hour.
func addLatencySample(ctx context.Context, tx *sql.Tx, r Result) error {
	ms := r.Latency.Milliseconds()
	_, err := tx.ExecContext(ctx,
		`INSERT INTO latency_hourly (monitor_id, region_id, hour, samples, total_ms, max_ms) VALUES (?, ?, ?, 1, ?, ?)
		 ON CONFLICT (monitor_id, region_id, hour) DO UPDATE SET
		     samples = samples + 1, total_ms = total_ms + excluded.total_ms,
		     max_ms = max(max_ms, excluded.max_ms)`,
		r.MonitorID, r.RegionID, hourOf(r.CheckedAt), ms, ms)
	return err
}

// PruneResults deletes raw results older than before. The hourly summaries
// keep what is needed for long-term reports.
func (s *Store) PruneResults(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM results WHERE checked_at < ?`, unix(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
