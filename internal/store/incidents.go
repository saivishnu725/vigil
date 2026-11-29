package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// Incident is a period when a monitor was degraded or down.
type Incident struct {
	ID          int64
	MonitorID   int64
	MonitorName string // filled in by OrgIncidents
	State       string // the worst state seen: degraded or down
	Regions     string // every region that saw the problem, comma-separated
	StartedAt   time.Time
	EndedAt     time.Time // zero while the incident is open
}

// Open reports whether the incident is still going on.
func (i Incident) Open() bool {
	return i.EndedAt.IsZero()
}

// Duration is how long the incident lasted, or has lasted so far.
func (i Incident) Duration(now time.Time) time.Duration {
	end := i.EndedAt
	if i.Open() {
		end = now
	}
	return end.Sub(i.StartedAt).Round(time.Second)
}

// RecordIncident updates a monitor's incidents after its state changed to
// state at time at. Going down or degraded opens an incident (or makes the
// open one worse); going up closes it.
func (s *Store) RecordIncident(ctx context.Context, monitorID int64, state, regions string, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var open Incident
		var started int64
		err := tx.QueryRowContext(ctx,
			`SELECT id, state, regions, started_at FROM incidents
			 WHERE monitor_id = ? AND ended_at = 0`, monitorID).Scan(&open.ID, &open.State, &open.Regions, &started)
		hasOpen := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		err = nil

		switch {
		case state == StateUp && hasOpen:
			_, err = tx.ExecContext(ctx, `UPDATE incidents SET ended_at = ? WHERE id = ?`, unix(at), open.ID)
		case state == StateUp, state == StateUnknown:
			// nothing to record
		case hasOpen:
			worst := open.State
			if state == StateDown {
				worst = StateDown
			}
			_, err = tx.ExecContext(ctx, `UPDATE incidents SET state = ?, regions = ? WHERE id = ?`,
				worst, mergeNames(open.Regions, regions), open.ID)
		default:
			_, err = tx.ExecContext(ctx,
				`INSERT INTO incidents (monitor_id, state, regions, started_at) VALUES (?, ?, ?, ?)`,
				monitorID, state, regions, unix(at))
		}
		return err
	})
}

// mergeNames joins two comma-separated name lists without duplicates.
func mergeNames(a, b string) string {
	var names []string
	for _, list := range []string{a, b} {
		for name := range strings.SplitSeq(list, ",") {
			name = strings.TrimSpace(name)
			if name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return strings.Join(names, ", ")
}

// MonitorIncidents lists a monitor's most recent incidents, newest first.
func (s *Store) MonitorIncidents(ctx context.Context, monitorID int64, limit int) ([]Incident, error) {
	return s.queryIncidents(ctx,
		`SELECT i.id, i.monitor_id, m.name, i.state, i.regions, i.started_at, i.ended_at
		 FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		 WHERE i.monitor_id = ? ORDER BY i.started_at DESC LIMIT ?`, monitorID, limit)
}

// OrgIncidents lists the most recent incidents of all of an org's monitors,
// newest first.
func (s *Store) OrgIncidents(ctx context.Context, orgID int64, limit int) ([]Incident, error) {
	return s.queryIncidents(ctx,
		`SELECT i.id, i.monitor_id, m.name, i.state, i.regions, i.started_at, i.ended_at
		 FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		 WHERE m.org_id = ? ORDER BY i.started_at DESC LIMIT ?`, orgID, limit)
}

// queryIncidents runs a SELECT of incident columns plus the monitor name.
func (s *Store) queryIncidents(ctx context.Context, query string, args ...any) ([]Incident, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var incidents []Incident
	for rows.Next() {
		var i Incident
		var started, ended int64
		err := rows.Scan(&i.ID, &i.MonitorID, &i.MonitorName, &i.State, &i.Regions, &started, &ended)
		if err != nil {
			return nil, err
		}
		i.StartedAt = fromUnix(started)
		i.EndedAt = fromUnix(ended)
		incidents = append(incidents, i)
	}
	return incidents, rows.Err()
}
