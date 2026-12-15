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
	// Unsupported is true when the region could not run the check at all;
	// such a result is left out of the vote.
	Unsupported bool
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
				status_code, reason, attempts, unsupported)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (monitor_id, region_id, round) DO NOTHING`,
			r.MonitorID, r.RegionID, r.Round, unix(r.CheckedAt), r.Healthy, r.Latency.Microseconds(),
			r.StatusCode, r.Reason, r.Attempts, r.Unsupported)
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
		`SELECT monitor_id, region_id, round, checked_at, healthy, latency_us, status_code, reason, attempts, unsupported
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
			&r.StatusCode, &r.Reason, &r.Attempts, &r.Unsupported)
		if err != nil {
			return nil, err
		}
		r.CheckedAt = fromUnix(checkedAt)
		r.Latency = time.Duration(latencyUS) * time.Microsecond
		results = append(results, r)
	}
	return results, rows.Err()
}

// latestUnsupported keeps only results that are the newest result of their
// region for their monitor, so a region that has since been fixed stops
// showing up as soon as it reports a normal result.
const latestUnsupported = `r.unsupported = 1 AND r.round = (
	SELECT max(x.round) FROM results x WHERE x.monitor_id = r.monitor_id AND x.region_id = r.region_id)`

// UnsupportedRegions returns the IDs of the regions whose latest result for
// a monitor says they cannot run its check.
func (s *Store) UnsupportedRegions(ctx context.Context, monitorID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.region_id FROM results r WHERE r.monitor_id = ? AND `+latestUnsupported+`
		 ORDER BY r.region_id`, monitorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// UnsupportedKinds returns, for each region of an org, the kinds of check
// (e.g. "ping") its latest results say it cannot run.
func (s *Store) UnsupportedKinds(ctx context.Context, orgID int64) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT r.region_id, m.kind FROM results r JOIN monitors m ON m.id = r.monitor_id
		 WHERE m.org_id = ? AND `+latestUnsupported+`
		 ORDER BY r.region_id, m.kind`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	kinds := make(map[int64][]string)
	for rows.Next() {
		var regionID int64
		var kind string
		if err := rows.Scan(&regionID, &kind); err != nil {
			return nil, err
		}
		kinds[regionID] = append(kinds[regionID], kind)
	}
	return kinds, rows.Err()
}
