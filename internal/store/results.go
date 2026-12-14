package store

import (
	"context"
	"database/sql"
	"time"
)

// Result is one region's outcome for one round of a monitor.
type Result struct {
	MonitorID  int64
	RegionID   int64
	Round      int64
	CheckedAt  time.Time
	Healthy    bool
	Latency    time.Duration
	StatusCode int
	Reason     string
	Attempts   int
}

// Round returns the number of the round a check at time at belongs to:
// how many whole intervals have passed since 1970.
func Round(at time.Time, interval time.Duration) int64 {
	sec := int64(interval / time.Second)
	if sec <= 0 {
		sec = 1
	}
	return at.Unix() / sec
}

// AddResult saves a result. A second result from the same region for the
// same round is ignored, so a probe that sends twice cannot vote twice.
// The response time of a healthy result is also added to the hourly summary.
func (s *Store) AddResult(ctx context.Context, r Result) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO results (monitor_id, region_id, round, checked_at, healthy, latency_us,
				status_code, reason, attempts)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (monitor_id, region_id, round) DO NOTHING`,
			r.MonitorID, r.RegionID, r.Round, unix(r.CheckedAt), r.Healthy, r.Latency.Microseconds(),
			r.StatusCode, r.Reason, r.Attempts)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 || !r.Healthy {
			return nil // a duplicate, or a failure whose time means nothing
		}
		return addLatencySample(ctx, tx, r)
	})
}

// RoundResults returns every result saved for one round of a monitor.
func (s *Store) RoundResults(ctx context.Context, monitorID, round int64) ([]Result, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT monitor_id, region_id, round, checked_at, healthy, latency_us, status_code, reason, attempts
		 FROM results WHERE monitor_id = ? AND round = ? ORDER BY region_id`, monitorID, round)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []Result
	for rows.Next() {
		var r Result
		var checkedAt, latencyUS int64
		err := rows.Scan(&r.MonitorID, &r.RegionID, &r.Round, &checkedAt, &r.Healthy, &latencyUS,
			&r.StatusCode, &r.Reason, &r.Attempts)
		if err != nil {
			return nil, err
		}
		r.CheckedAt = fromUnix(checkedAt)
		r.Latency = time.Duration(latencyUS) * time.Microsecond
		results = append(results, r)
	}
	return results, rows.Err()
}
