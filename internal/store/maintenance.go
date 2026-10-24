package store

import (
	"context"
	"database/sql"
	"time"
)

// Maintenance is a time window in which no alerts are sent.
type Maintenance struct {
	ID        int64
	OrgID     int64
	MonitorID int64 // 0 means every monitor of the org
	StartsAt  time.Time
	EndsAt    time.Time
	Note      string
}

// CreateMaintenance adds a maintenance window and returns its ID.
func (s *Store) CreateMaintenance(ctx context.Context, w Maintenance) (int64, error) {
	// A NULL monitor_id means "every monitor".
	var monitorID sql.NullInt64
	if w.MonitorID != 0 {
		monitorID = sql.NullInt64{Int64: w.MonitorID, Valid: true}
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO maintenance (org_id, monitor_id, starts_at, ends_at, note) VALUES (?, ?, ?, ?, ?)`,
		w.OrgID, monitorID, unix(w.StartsAt), unix(w.EndsAt), w.Note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteMaintenance removes a maintenance window.
func (s *Store) DeleteMaintenance(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM maintenance WHERE org_id = ? AND id = ?`, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MaintenanceWindows lists an org's windows that have not ended by now,
// soonest first.
func (s *Store) MaintenanceWindows(ctx context.Context, orgID int64, now time.Time) ([]Maintenance, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, org_id, monitor_id, starts_at, ends_at, note FROM maintenance
		 WHERE org_id = ? AND ends_at > ? ORDER BY starts_at`, orgID, unix(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var windows []Maintenance
	for rows.Next() {
		var w Maintenance
		var monitorID sql.NullInt64
		var starts, ends int64
		if err := rows.Scan(&w.ID, &w.OrgID, &monitorID, &starts, &ends, &w.Note); err != nil {
			return nil, err
		}
		w.MonitorID = monitorID.Int64 // 0 when NULL
		w.StartsAt = fromUnix(starts)
		w.EndsAt = fromUnix(ends)
		windows = append(windows, w)
	}
	return windows, rows.Err()
}

// InMaintenance reports whether a maintenance window covers the monitor at now.
func (s *Store) InMaintenance(ctx context.Context, orgID, monitorID int64, now time.Time) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM maintenance
		 WHERE org_id = ? AND (monitor_id IS NULL OR monitor_id = ?)
		   AND starts_at <= ? AND ends_at > ?)`,
		orgID, monitorID, unix(now), unix(now)).Scan(&found)
	return found, err
}
