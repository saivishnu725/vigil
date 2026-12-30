package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/vote"
)

// Monitor states. The vote package explains each one.
const (
	StateUnknown  = vote.Unknown
	StateUp       = vote.Up
	StateDegraded = vote.Degraded
	StateDown     = vote.Down
)

// Monitor is one thing being watched, plus the state the voting gave it.
type Monitor struct {
	ID    int64
	OrgID int64
	Name  string
	Group string // e.g. "Production"; empty for none
	// Public monitors are shown on the org's public status page.
	Public bool

	// What to check and what counts as healthy.
	Kind            check.Kind
	Target          string
	AlternateTarget string // optional address for probes using the alternate target
	Interval        time.Duration
	Timeout         time.Duration
	ExpectedStatus  int
	Keyword         string
	MaxLatency      time.Duration

	// Voting settings.
	Quorum        int // regions that must agree it is down; 0 means a majority
	Confirmations int // rounds in a row a new state needs before it sticks

	// Which regions check it: every active region, or only RegionIDs.
	AllRegions bool
	RegionIDs  []int64
	// AlternateRegionIDs use AlternateTarget. Other regions use Target.
	AlternateRegionIDs []int64

	// Alert channels to notify when the state changes.
	ChannelIDs []int64

	Paused    bool
	CreatedAt time.Time

	// Voting state, written by SaveMonitorState.
	State          string
	StateSince     time.Time
	PendingState   string // a new state waiting for more confirmations
	PendingCount   int    // how many rounds in a row saw PendingState
	LastRound      int64  // the last round that was counted
	FailingRegions string // names of the regions that saw the problem

	// TLS certificate of an HTTPS monitor.
	CertExpires    time.Time // zero when unknown
	CertWarnedDays int       // smallest "days left" warning sent; 0 for none
}

// Spec returns what a probe needs to check the monitor.
func (m Monitor) Spec() check.Spec {
	return check.Spec{
		Kind:    m.Kind,
		Target:  m.Target,
		Timeout: m.Timeout,
		Rules: check.Rules{
			ExpectedStatus: m.ExpectedStatus,
			Keyword:        m.Keyword,
			MaxLatency:     m.MaxLatency,
		},
	}
}

const monitorColumns = `id, org_id, name, kind, target, interval_sec, timeout_ms,
	expected_status, keyword, max_latency_ms, quorum, confirmations, all_regions,
	paused, created_at, state, state_since, pending_state, pending_count,
	last_round, failing_regions, cert_expires_at, cert_warned_days, group_name, public, alternate_target`

// scanMonitor reads one row selected with monitorColumns.
// It does not load the region or channel lists.
func scanMonitor(row interface{ Scan(...any) error }) (Monitor, error) {
	var m Monitor
	var intervalSec, timeoutMS, maxLatencyMS, created, stateSince, certExpires int64
	err := row.Scan(&m.ID, &m.OrgID, &m.Name, &m.Kind, &m.Target, &intervalSec, &timeoutMS,
		&m.ExpectedStatus, &m.Keyword, &maxLatencyMS, &m.Quorum, &m.Confirmations, &m.AllRegions,
		&m.Paused, &created, &m.State, &stateSince, &m.PendingState, &m.PendingCount,
		&m.LastRound, &m.FailingRegions, &certExpires, &m.CertWarnedDays, &m.Group, &m.Public, &m.AlternateTarget)
	if errors.Is(err, sql.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	m.Interval = time.Duration(intervalSec) * time.Second
	m.Timeout = time.Duration(timeoutMS) * time.Millisecond
	m.MaxLatency = time.Duration(maxLatencyMS) * time.Millisecond
	m.CreatedAt = fromUnix(created)
	m.StateSince = fromUnix(stateSince)
	m.CertExpires = fromUnix(certExpires)
	return m, err
}

// queryMonitors runs a SELECT of monitorColumns and loads each monitor's
// region and channel lists.
func (s *Store) queryMonitors(ctx context.Context, query string, args ...any) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var monitors []Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		monitors = append(monitors, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Load region and channel lists after closing rows, so only one query
	// is open at a time.
	for i := range monitors {
		monitors[i].RegionIDs, monitors[i].AlternateRegionIDs, err = s.monitorRegions(ctx, monitors[i].ID)
		if err != nil {
			return nil, err
		}
		monitors[i].ChannelIDs, err = s.monitorChannelIDs(ctx, monitors[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return monitors, nil
}

// monitorRegions returns the selected regions and the regions using the alternate target.
func (s *Store) monitorRegions(ctx context.Context, monitorID int64) ([]int64, []int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT region_id, 0 FROM monitor_regions WHERE monitor_id = ?
		 UNION ALL
		 SELECT region_id, 1 FROM monitor_alternate_regions WHERE monitor_id = ?
		 ORDER BY region_id`, monitorID, monitorID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var ids, alternateIDs []int64
	for rows.Next() {
		var id int64
		var alternate bool
		if err := rows.Scan(&id, &alternate); err != nil {
			return nil, nil, err
		}
		if alternate {
			alternateIDs = append(alternateIDs, id)
		} else {
			ids = append(ids, id)
		}
	}
	return ids, alternateIDs, rows.Err()
}

// setMonitorRegions replaces the regions chosen for a monitor.
func setMonitorRegions(ctx context.Context, tx *sql.Tx, m Monitor) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_regions WHERE monitor_id = ?`, m.ID); err != nil {
		return err
	}
	for _, regionID := range m.RegionIDs {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO monitor_regions (monitor_id, region_id) VALUES (?, ?)`, m.ID, regionID)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_alternate_regions WHERE monitor_id = ?`, m.ID); err != nil {
		return err
	}
	if m.AlternateTarget == "" {
		return nil
	}
	for _, regionID := range m.AlternateRegionIDs {
		if !m.Checks(regionID) {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO monitor_alternate_regions (monitor_id, region_id)
			SELECT ?, id FROM regions WHERE id = ? AND org_id = ? AND status <> ?`,
			m.ID, regionID, m.OrgID, RegionRetired)
		if err != nil {
			return err
		}
	}
	return nil
}

// CreateMonitor adds a monitor and returns its ID. Only the settings fields
// of m are used; the voting state starts as unknown.
func (s *Store) CreateMonitor(ctx context.Context, m Monitor) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO monitors (org_id, name, group_name, public, kind, target, interval_sec,
				timeout_ms, expected_status, keyword, max_latency_ms, quorum, confirmations,
				all_regions, paused, created_at, alternate_target)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.OrgID, m.Name, m.Group, m.Public, m.Kind, m.Target, int64(m.Interval/time.Second), m.Timeout.Milliseconds(),
			m.ExpectedStatus, m.Keyword, m.MaxLatency.Milliseconds(), m.Quorum, m.Confirmations,
			m.AllRegions, m.Paused, time.Now().Unix(), m.AlternateTarget)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		m.ID = id
		if err := setMonitorRegions(ctx, tx, m); err != nil {
			return err
		}
		return setMonitorChannels(ctx, tx, id, m.ChannelIDs)
	})
	return id, err
}

// UpdateMonitor saves the settings fields of m. The voting state is kept.
func (s *Store) UpdateMonitor(ctx context.Context, m Monitor) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE monitors SET name = ?, group_name = ?, public = ?, kind = ?, target = ?, interval_sec = ?,
				timeout_ms = ?, expected_status = ?, keyword = ?, max_latency_ms = ?, quorum = ?,
				confirmations = ?, all_regions = ?, alternate_target = ?
			 WHERE org_id = ? AND id = ?`,
			m.Name, m.Group, m.Public, m.Kind, m.Target, int64(m.Interval/time.Second), m.Timeout.Milliseconds(),
			m.ExpectedStatus, m.Keyword, m.MaxLatency.Milliseconds(), m.Quorum,
			m.Confirmations, m.AllRegions, m.AlternateTarget, m.OrgID, m.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := setMonitorRegions(ctx, tx, m); err != nil {
			return err
		}
		return setMonitorChannels(ctx, tx, m.ID, m.ChannelIDs)
	})
}

// SaveMonitorState saves the voting state fields of m.
func (s *Store) SaveMonitorState(ctx context.Context, m Monitor) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET state = ?, state_since = ?, pending_state = ?, pending_count = ?,
			last_round = ?, failing_regions = ?
		 WHERE id = ?`,
		m.State, unix(m.StateSince), m.PendingState, m.PendingCount, m.LastRound, m.FailingRegions, m.ID)
	return err
}

// SetMonitorPaused pauses or resumes a monitor. A paused monitor is not
// checked and sends no alerts.
func (s *Store) SetMonitorPaused(ctx context.Context, orgID, id int64, paused bool) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET paused = ? WHERE org_id = ? AND id = ?`, paused, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMonitor removes a monitor and all of its history.
func (s *Store) DeleteMonitor(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM monitors WHERE org_id = ? AND id = ?`, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Monitor returns one of an org's monitors.
func (s *Store) Monitor(ctx context.Context, orgID, id int64) (Monitor, error) {
	monitors, err := s.queryMonitors(ctx,
		`SELECT `+monitorColumns+` FROM monitors WHERE org_id = ? AND id = ?`, orgID, id)
	if err != nil {
		return Monitor{}, err
	}
	if len(monitors) == 0 {
		return Monitor{}, ErrNotFound
	}
	return monitors[0], nil
}

// Monitors lists an org's monitors by group, then name. Monitors without a
// group come first.
func (s *Store) Monitors(ctx context.Context, orgID int64) ([]Monitor, error) {
	return s.queryMonitors(ctx,
		`SELECT `+monitorColumns+` FROM monitors WHERE org_id = ? ORDER BY group_name, name, id`, orgID)
}

// UnpausedMonitors lists every monitor of every org that is not paused.
func (s *Store) UnpausedMonitors(ctx context.Context) ([]Monitor, error) {
	return s.queryMonitors(ctx,
		`SELECT `+monitorColumns+` FROM monitors WHERE paused = 0 ORDER BY id`)
}

// MonitorsForRegion lists the unpaused monitors a region must check.
func (s *Store) MonitorsForRegion(ctx context.Context, region Region) ([]Monitor, error) {
	return s.queryMonitors(ctx,
		`SELECT `+monitorColumns+` FROM monitors
		 WHERE org_id = ? AND paused = 0 AND (all_regions = 1
		     OR id IN (SELECT monitor_id FROM monitor_regions WHERE region_id = ?))
		 ORDER BY id`,
		region.OrgID, region.ID)
}

// Checks reports whether the monitor is checked from the region.
func (m Monitor) Checks(regionID int64) bool {
	if m.AllRegions {
		return true
	}
	for _, id := range m.RegionIDs {
		if id == regionID {
			return true
		}
	}
	return false
}

// TargetForRegion picks the address the probe should use for its regular checks.
func (m Monitor) TargetForRegion(regionID int64) string {
	if m.AlternateTarget != "" && slices.Contains(m.AlternateRegionIDs, regionID) {
		return m.AlternateTarget
	}
	return m.Target
}

// SetCertExpiry records when a monitor's TLS certificate expires.
func (s *Store) SetCertExpiry(ctx context.Context, monitorID int64, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET cert_expires_at = ? WHERE id = ?`, unix(expires), monitorID)
	return err
}

// SetCertWarned records the smallest "days left" warning sent for a
// monitor's certificate; 0 starts over after the certificate was renewed.
func (s *Store) SetCertWarned(ctx context.Context, monitorID int64, days int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET cert_warned_days = ? WHERE id = ?`, days, monitorID)
	return err
}
