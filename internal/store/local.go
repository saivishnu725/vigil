package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// LocalCheckWait is how long an unanswered manual check stays in the queue.
const LocalCheckWait = 3 * time.Minute

// LocalCheck is the latest manual check requested for a monitor.
type LocalCheck struct {
	RegionID    int64
	RequestedAt time.Time
	FinishedAt  time.Time
	Healthy     bool
	Unsupported bool
	Latency     time.Duration
	StatusCode  int
	Reason      string
}

// QueueLocalCheck replaces the monitor's previous request. Both the monitor
// and the approved probe must belong to this org.
func (s *Store) QueueLocalCheck(ctx context.Context, orgID, monitorID, regionID int64, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO local_checks (monitor_id, region_id, requested_at)
		SELECT m.id, r.id, ? FROM monitors m JOIN regions r ON r.org_id = m.org_id
		WHERE m.org_id = ? AND m.id = ? AND r.id = ? AND r.status = ?
		AND m.paused = 0 AND m.local_target <> ''`, unix(now), orgID, monitorID, regionID, RegionActive)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// LocalCheck returns the latest request and any result for this monitor.
func (s *Store) LocalCheck(ctx context.Context, monitorID int64) (LocalCheck, error) {
	var c LocalCheck
	var requested, finished, latency int64
	err := s.db.QueryRowContext(ctx, `SELECT region_id, requested_at, finished_at, healthy,
		unsupported, latency_us, status_code, reason FROM local_checks WHERE monitor_id = ?`, monitorID).
		Scan(&c.RegionID, &requested, &finished, &c.Healthy, &c.Unsupported, &latency, &c.StatusCode, &c.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return LocalCheck{}, ErrNotFound
	}
	c.RequestedAt = fromUnix(requested)
	c.FinishedAt = fromUnix(finished)
	c.Latency = time.Duration(latency) * time.Microsecond
	return c, err
}

// NextLocalCheck returns the oldest pending request for this probe. The
// returned monitor settings use the alternate target.
func (s *Store) NextLocalCheck(ctx context.Context, region Region, now time.Time) (int64, Monitor, error) {
	var id, timeout, latency int64
	var m Monitor
	err := s.db.QueryRowContext(ctx, `SELECT c.id, m.id, m.kind, m.local_target, m.timeout_ms,
		m.expected_status, m.keyword, m.max_latency_ms
		FROM local_checks c JOIN monitors m ON m.id = c.monitor_id
		WHERE c.region_id = ? AND m.org_id = ? AND c.finished_at = 0 AND c.requested_at > ?
		AND m.paused = 0 ORDER BY c.id LIMIT 1`, region.ID, region.OrgID, unix(now.Add(-LocalCheckWait))).
		Scan(&id, &m.ID, &m.Kind, &m.Target, &timeout, &m.ExpectedStatus, &m.Keyword, &latency)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, Monitor{}, ErrNotFound
	}
	m.Timeout = time.Duration(timeout) * time.Millisecond
	m.MaxLatency = time.Duration(latency) * time.Millisecond
	return id, m, err
}

// FinishLocalCheck only accepts the first result from the selected probe.
// Late results for expired, replaced or cancelled requests are ignored.
func (s *Store) FinishLocalCheck(ctx context.Context, id int64, c LocalCheck, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE local_checks SET finished_at = ?, healthy = ?,
		unsupported = ?, latency_us = ?, status_code = ?, reason = ?
		WHERE id = ? AND region_id = ? AND finished_at = 0 AND requested_at > ?
		AND EXISTS (SELECT 1 FROM regions WHERE id = local_checks.region_id AND status = ?)`,
		unix(now), c.Healthy, c.Unsupported, c.Latency.Microseconds(), c.StatusCode, c.Reason,
		id, c.RegionID, unix(now.Add(-LocalCheckWait)), RegionActive)
	return err
}
