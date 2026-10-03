package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Org is an organisation: the owner of monitors, regions and alert settings.
// Every user belongs to exactly one org.
type Org struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

// CreateOrg adds an org and returns its ID.
func (s *Store) CreateOrg(ctx context.Context, name string) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO orgs (name, created_at) VALUES (?, ?)`, name, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Org returns the org with the given ID.
func (s *Store) Org(ctx context.Context, id int64) (Org, error) {
	var org Org
	var created int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, created_at FROM orgs WHERE id = ?`, id).Scan(&org.ID, &org.Name, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	org.CreatedAt = fromUnix(created)
	return org, err
}
