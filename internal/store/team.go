package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/auth"
)

// Invite is a pending invitation to join an org.
type Invite struct {
	ID      int64 // SQLite's built-in rowid, used to cancel the invitation
	OrgID   int64
	Email   string
	Role    string
	Expires time.Time
}

// CreateInvite returns the token for an invitation link.
func (s *Store) CreateInvite(ctx context.Context, inv Invite) (string, error) {
	token := auth.NewToken()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO invites (token_hash, org_id, email, role, expires_at) VALUES (?, ?, ?, ?, ?)`,
		auth.HashToken(token), inv.OrgID, strings.TrimSpace(inv.Email), inv.Role, unix(inv.Expires))
	return token, err
}

// Invite returns the invitation for token, if it has not expired.
func (s *Store) Invite(ctx context.Context, token string, now time.Time) (Invite, error) {
	var inv Invite
	var expires int64
	err := s.db.QueryRowContext(ctx,
		`SELECT org_id, email, role, expires_at FROM invites WHERE token_hash = ? AND expires_at > ?`,
		auth.HashToken(token), unix(now)).Scan(&inv.OrgID, &inv.Email, &inv.Role, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrNotFound
	}
	inv.Expires = fromUnix(expires)
	return inv, err
}

// PendingInvites lists an org's invitations that have not been used or
// expired yet, oldest first.
func (s *Store) PendingInvites(ctx context.Context, orgID int64, now time.Time) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT rowid, org_id, email, role, expires_at FROM invites
		 WHERE org_id = ? AND expires_at > ? ORDER BY rowid`, orgID, unix(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invites []Invite
	for rows.Next() {
		var inv Invite
		var expires int64
		if err := rows.Scan(&inv.ID, &inv.OrgID, &inv.Email, &inv.Role, &expires); err != nil {
			return nil, err
		}
		inv.Expires = fromUnix(expires)
		invites = append(invites, inv)
	}
	return invites, rows.Err()
}

// DeleteInvite cancels one of an org's invitations; its link stops working.
func (s *Store) DeleteInvite(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM invites WHERE org_id = ? AND rowid = ?`, orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AcceptInvite turns an invitation into a user account with the given
// password hash. The invitation works once.
func (s *Store) AcceptInvite(ctx context.Context, token, passwordHash string, now time.Time) (User, error) {
	var user User
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var inv Invite
		err := tx.QueryRowContext(ctx,
			`DELETE FROM invites WHERE token_hash = ? AND expires_at > ? RETURNING org_id, email, role`,
			auth.HashToken(token), unix(now)).Scan(&inv.OrgID, &inv.Email, &inv.Role)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx,
			`INSERT INTO users (org_id, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
			inv.OrgID, inv.Email, passwordHash, inv.Role, now.Unix())
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrEmailTaken
			}
			return err
		}
		id, err := res.LastInsertId()
		user = User{ID: id, OrgID: inv.OrgID, Email: inv.Email, PasswordHash: passwordHash, Role: inv.Role}
		return err
	})
	return user, err
}

// TeamMembers lists the users of an org by email.
func (s *Store) TeamMembers(ctx context.Context, orgID int64) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE org_id = ? ORDER BY email`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// SetUserRole changes the role of one of an org's users.
func (s *Store) SetUserRole(ctx context.Context, orgID, userID int64, role string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET role = ? WHERE org_id = ? AND id = ?`, role, orgID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RemoveUser deletes one of an org's users, which also logs them out.
func (s *Store) RemoveUser(ctx context.Context, orgID, userID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE org_id = ? AND id = ?`, orgID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
