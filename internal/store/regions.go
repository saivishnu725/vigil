package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/auth"
)

// Region statuses. See the regions table in migrations/001_core.sql.
const (
	RegionWaiting = "waiting"
	RegionPending = api.RegionPending
	RegionActive  = api.RegionActive
	RegionRetired = api.RegionRetired
)

// Region health, worked out from its heartbeats.
const (
	HealthOnline    = "online"
	HealthUnhealthy = "unhealthy" // the probe cannot reach the internet itself
	HealthOffline   = "offline"   // no heartbeat for OfflineAfter
)

// OfflineAfter is how long a region may be silent before it counts as offline.
const OfflineAfter = 90 * time.Second

// Region is a checking location: one running vigil-probe.
type Region struct {
	ID          int64
	OrgID       int64
	Name        string
	Status      string
	LastSeen    time.Time
	SelfHealthy bool
	CreatedAt   time.Time
	// OfflineAlerted is true once an "offline" alert was sent, until the
	// region is back.
	OfflineAlerted bool
}

// Health says whether the region is online, unhealthy or offline at now.
func (r Region) Health(now time.Time) string {
	switch {
	case now.Sub(r.LastSeen) > OfflineAfter:
		return HealthOffline
	case !r.SelfHealthy:
		return HealthUnhealthy
	default:
		return HealthOnline
	}
}

const regionColumns = `id, org_id, name, status, last_seen_at, self_healthy, created_at, offline_alerted`

// scanRegion reads one row selected with regionColumns.
func scanRegion(row interface{ Scan(...any) error }) (Region, error) {
	var r Region
	var lastSeen, created int64
	err := row.Scan(&r.ID, &r.OrgID, &r.Name, &r.Status, &lastSeen, &r.SelfHealthy, &created, &r.OfflineAlerted)
	if errors.Is(err, sql.ErrNoRows) {
		return Region{}, ErrNotFound
	}
	r.LastSeen = fromUnix(lastSeen)
	r.CreatedAt = fromUnix(created)
	return r, err
}

// CreateRegion adds a region that waits for a probe to enroll. It returns
// the one-time join code to give to that probe.
func (s *Store) CreateRegion(ctx context.Context, orgID int64, name string) (id int64, joinCode string, err error) {
	joinCode = auth.NewToken()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO regions (org_id, name, status, join_code_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		orgID, name, RegionWaiting, auth.HashToken(joinCode), time.Now().Unix())
	if err != nil {
		return 0, "", err
	}
	id, err = res.LastInsertId()
	return id, joinCode, err
}

// Regions lists an org's regions, oldest first.
func (s *Store) Regions(ctx context.Context, orgID int64) ([]Region, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+regionColumns+` FROM regions WHERE org_id = ? ORDER BY id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var regions []Region
	for rows.Next() {
		r, err := scanRegion(rows)
		if err != nil {
			return nil, err
		}
		regions = append(regions, r)
	}
	return regions, rows.Err()
}

// Region returns one of an org's regions.
func (s *Store) Region(ctx context.Context, orgID, id int64) (Region, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+regionColumns+` FROM regions WHERE org_id = ? AND id = ?`, orgID, id)
	return scanRegion(row)
}

// RegionByKey returns the region that owns the probe key.
func (s *Store) RegionByKey(ctx context.Context, key string) (Region, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+regionColumns+` FROM regions WHERE key_hash = ?`, auth.HashToken(key))
	return scanRegion(row)
}

// EnrollRegion swaps a join code for a permanent probe key. The code works
// once; afterwards the region is pending until someone approves it.
func (s *Store) EnrollRegion(ctx context.Context, joinCode string) (region Region, key string, err error) {
	key = auth.NewToken()
	res, err := s.db.ExecContext(ctx,
		`UPDATE regions SET status = ?, key_hash = ?, join_code_hash = NULL
		 WHERE join_code_hash = ? AND status = ?`,
		RegionPending, auth.HashToken(key), auth.HashToken(joinCode), RegionWaiting)
	if err != nil {
		return Region{}, "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Region{}, "", ErrNotFound
	}
	region, err = s.RegionByKey(ctx, key)
	return region, key, err
}

// ApproveRegion lets a pending region's results count.
func (s *Store) ApproveRegion(ctx context.Context, orgID, id int64) error {
	return s.setRegionStatus(ctx, orgID, id, RegionPending, RegionActive)
}

// RetireRegion stops a region from counting, straight away.
func (s *Store) RetireRegion(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE regions SET status = ?, join_code_hash = NULL WHERE org_id = ? AND id = ?`,
		RegionRetired, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// setRegionStatus moves a region from one status to another.
func (s *Store) setRegionStatus(ctx context.Context, orgID, id int64, from, to string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE regions SET status = ? WHERE org_id = ? AND id = ? AND status = ?`, to, orgID, id, from)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchRegion records a heartbeat from the region's probe.
func (s *Store) TouchRegion(ctx context.Context, id int64, selfHealthy bool, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE regions SET last_seen_at = ?, self_healthy = ? WHERE id = ?`, unix(now), selfHealthy, id)
	return err
}

// ActiveRegions lists the active regions of every org.
func (s *Store) ActiveRegions(ctx context.Context) ([]Region, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+regionColumns+` FROM regions WHERE status = ? ORDER BY id`, RegionActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var regions []Region
	for rows.Next() {
		r, err := scanRegion(rows)
		if err != nil {
			return nil, err
		}
		regions = append(regions, r)
	}
	return regions, rows.Err()
}

// SetRegionOfflineAlerted records whether an "offline" alert is outstanding.
func (s *Store) SetRegionOfflineAlerted(ctx context.Context, id int64, alerted bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE regions SET offline_alerted = ? WHERE id = ?`, alerted, id)
	return err
}
