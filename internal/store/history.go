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
	us := r.Latency.Microseconds()
	_, err := tx.ExecContext(ctx,
		`INSERT INTO latency_hourly (monitor_id, region_id, hour, samples, total_us, max_us) VALUES (?, ?, ?, 1, ?, ?)
		 ON CONFLICT (monitor_id, region_id, hour) DO UPDATE SET
		     samples = samples + 1, total_us = total_us + excluded.total_us,
		     max_us = max(max_us, excluded.max_us)`,
		r.MonitorID, r.RegionID, hourOf(r.CheckedAt), us, us)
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

// Uptime returns the share of a monitor's rounds since since that were up
// or degraded, as a percentage. Degraded counts as available: most regions
// could still reach it. ok is false when there are no rounds to count.
func (s *Store) Uptime(ctx context.Context, monitorID int64, since time.Time) (percent float64, ok bool, err error) {
	var rounds, available sql.NullInt64
	err = s.db.QueryRowContext(ctx,
		`SELECT sum(rounds), sum(up + degraded) FROM uptime_hourly WHERE monitor_id = ? AND hour >= ?`,
		monitorID, hourOf(since)).Scan(&rounds, &available)
	if err != nil || rounds.Int64 == 0 {
		return 0, false, err
	}
	return 100 * float64(available.Int64) / float64(rounds.Int64), true, nil
}

// LatencyPoint is one region's average response time over a period: an
// hour from LatencyHistory, a few minutes from RecentLatency.
type LatencyPoint struct {
	RegionID int64
	Start    time.Time // when the period starts
	Average  time.Duration
	Max      time.Duration
}

// LatencyHistory returns a monitor's hourly response times since since,
// oldest first.
func (s *Store) LatencyHistory(ctx context.Context, monitorID int64, since time.Time) ([]LatencyPoint, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT region_id, hour, total_us / samples, max_us FROM latency_hourly
		 WHERE monitor_id = ? AND hour >= ? ORDER BY hour, region_id`, monitorID, hourOf(since))
	if err != nil {
		return nil, err
	}
	return scanLatencyPoints(rows)
}

// RecentLatency returns a monitor's response times since since, averaged
// over periods of step (e.g. 5 minutes), oldest first. It reads the raw
// results, so since must be within RawRetention.
func (s *Store) RecentLatency(ctx context.Context, monitorID int64, since time.Time, step time.Duration) ([]LatencyPoint, error) {
	stepSec := int64(step / time.Second)
	if stepSec <= 0 {
		stepSec = 1
	}
	// checked_at / step * step rounds each time down to the start of its
	// period (integer division), so results in the same period are grouped.
	rows, err := s.db.QueryContext(ctx,
		`SELECT region_id, checked_at / ? * ? AS start, CAST(avg(latency_us) AS INTEGER), max(latency_us)
		 FROM results
		 WHERE monitor_id = ? AND healthy = 1 AND checked_at >= ?
		 GROUP BY region_id, start
		 ORDER BY start, region_id`, stepSec, stepSec, monitorID, unix(since))
	if err != nil {
		return nil, err
	}
	return scanLatencyPoints(rows)
}

// scanLatencyPoints reads rows of (region, start, average µs, max µs).
func scanLatencyPoints(rows *sql.Rows) ([]LatencyPoint, error) {
	defer rows.Close()

	var points []LatencyPoint
	for rows.Next() {
		var p LatencyPoint
		var start, avgUS, maxUS int64
		if err := rows.Scan(&p.RegionID, &start, &avgUS, &maxUS); err != nil {
			return nil, err
		}
		p.Start = fromUnix(start)
		p.Average = time.Duration(avgUS) * time.Microsecond
		p.Max = time.Duration(maxUS) * time.Microsecond
		points = append(points, p)
	}
	return points, rows.Err()
}

// HourSummary is one hour of a monitor's history.
type HourSummary struct {
	Hour     time.Time
	Rounds   int
	Up       int
	Degraded int
	Down     int
}

// UptimeHistory returns every hourly summary of a monitor, oldest first.
// fn is called for each hour, so a long history is never held in memory.
func (s *Store) UptimeHistory(ctx context.Context, monitorID int64, fn func(HourSummary) error) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT hour, rounds, up, degraded, down FROM uptime_hourly WHERE monitor_id = ? ORDER BY hour`, monitorID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var h HourSummary
		var hour int64
		if err := rows.Scan(&hour, &h.Rounds, &h.Up, &h.Degraded, &h.Down); err != nil {
			return err
		}
		h.Hour = fromUnix(hour)
		if err := fn(h); err != nil {
			return err
		}
	}
	return rows.Err()
}
