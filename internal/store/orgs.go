package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrSlugTaken is returned when another org already uses a status page address.
var ErrSlugTaken = errors.New("status page address already taken")

// Org is an organisation: the owner of monitors, regions and alert settings.
// Every user belongs to exactly one org.
type Org struct {
	ID         int64
	Name       string
	StatusSlug string // public status page address; empty when turned off
	CreatedAt  time.Time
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

// scanOrg reads one row of id, name, status_slug, created_at.
func scanOrg(row *sql.Row) (Org, error) {
	var org Org
	var slug sql.NullString
	var created int64
	err := row.Scan(&org.ID, &org.Name, &slug, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	org.StatusSlug = slug.String // "" when NULL
	org.CreatedAt = fromUnix(created)
	return org, err
}

// Org returns the org with the given ID.
func (s *Store) Org(ctx context.Context, id int64) (Org, error) {
	return scanOrg(s.db.QueryRowContext(ctx,
		`SELECT id, name, status_slug, created_at FROM orgs WHERE id = ?`, id))
}

// OrgBySlug returns the org whose public status page is at slug.
func (s *Store) OrgBySlug(ctx context.Context, slug string) (Org, error) {
	return scanOrg(s.db.QueryRowContext(ctx,
		`SELECT id, name, status_slug, created_at FROM orgs WHERE status_slug = ?`, slug))
}

// UpdateOrg saves an org's name and status page address. An empty slug
// turns the status page off.
func (s *Store) UpdateOrg(ctx context.Context, org Org) error {
	var slug sql.NullString
	if org.StatusSlug != "" {
		slug = sql.NullString{String: org.StatusSlug, Valid: true}
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE orgs SET name = ?, status_slug = ? WHERE id = ?`, org.Name, slug, org.ID)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrSlugTaken
	}
	return err
}
