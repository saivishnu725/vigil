package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Channel is a destination for alerts.
type Channel struct {
	ID        int64
	OrgID     int64
	Name      string
	Kind      string // one of the alert.Kind* constants
	Target    string // email address or URL
	CreatedAt time.Time
}

// CreateChannel adds an alert channel and returns its ID.
func (s *Store) CreateChannel(ctx context.Context, c Channel) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO channels (org_id, name, kind, target, created_at) VALUES (?, ?, ?, ?, ?)`,
		c.OrgID, c.Name, c.Kind, c.Target, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteChannel removes an alert channel.
func (s *Store) DeleteChannel(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM channels WHERE org_id = ? AND id = ?`, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Channel returns one of an org's channels.
func (s *Store) Channel(ctx context.Context, orgID, id int64) (Channel, error) {
	channels, err := s.queryChannels(ctx,
		`SELECT id, org_id, name, kind, target, created_at FROM channels WHERE org_id = ? AND id = ?`, orgID, id)
	if err != nil {
		return Channel{}, err
	}
	if len(channels) == 0 {
		return Channel{}, ErrNotFound
	}
	return channels[0], nil
}

// Channels lists an org's alert channels by name.
func (s *Store) Channels(ctx context.Context, orgID int64) ([]Channel, error) {
	return s.queryChannels(ctx,
		`SELECT id, org_id, name, kind, target, created_at FROM channels WHERE org_id = ? ORDER BY name, id`, orgID)
}

// MonitorChannels lists the channels a monitor sends alerts to.
func (s *Store) MonitorChannels(ctx context.Context, monitorID int64) ([]Channel, error) {
	return s.queryChannels(ctx,
		`SELECT c.id, c.org_id, c.name, c.kind, c.target, c.created_at
		 FROM channels c JOIN monitor_channels mc ON mc.channel_id = c.id
		 WHERE mc.monitor_id = ? ORDER BY c.name, c.id`, monitorID)
}

// queryChannels runs a SELECT of channel columns.
func (s *Store) queryChannels(ctx context.Context, query string, args ...any) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []Channel
	for rows.Next() {
		var c Channel
		var created int64
		if err := rows.Scan(&c.ID, &c.OrgID, &c.Name, &c.Kind, &c.Target, &created); err != nil {
			return nil, err
		}
		c.CreatedAt = fromUnix(created)
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

// setMonitorChannels replaces the channels a monitor alerts.
func setMonitorChannels(ctx context.Context, tx *sql.Tx, monitorID int64, channelIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_channels WHERE monitor_id = ?`, monitorID); err != nil {
		return err
	}
	for _, channelID := range channelIDs {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO monitor_channels (monitor_id, channel_id) VALUES (?, ?)`, monitorID, channelID)
		if err != nil {
			return err
		}
	}
	return nil
}

// monitorChannelIDs returns the IDs of the channels a monitor alerts.
func (s *Store) monitorChannelIDs(ctx context.Context, monitorID int64) ([]int64, error) {
	channels, err := s.MonitorChannels(ctx, monitorID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	ids := make([]int64, 0, len(channels))
	for _, c := range channels {
		ids = append(ids, c.ID)
	}
	return ids, nil
}
