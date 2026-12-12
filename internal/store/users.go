package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/auth"
)

// User roles.
const (
	RoleOwner  = "owner"  // everything, including managing the team
	RoleEditor = "editor" // change monitors, regions and alerts
	RoleViewer = "viewer" // look only
)

// ErrEmailTaken is returned when an email address already has an account.
var ErrEmailTaken = errors.New("email already registered")

// User is a person who can log in to the portal.
type User struct {
	ID           int64
	OrgID        int64
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

// CanEdit reports whether the user may change settings.
func (u User) CanEdit() bool {
	return u.Role == RoleOwner || u.Role == RoleEditor
}

const userColumns = `id, org_id, email, password_hash, role, created_at`

// scanUser reads one row selected with userColumns.
func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var created int64
	err := row.Scan(&u.ID, &u.OrgID, &u.Email, &u.PasswordHash, &u.Role, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	u.CreatedAt = fromUnix(created)
	return u, err
}

// CreateUser adds a user to an org with an already hashed password.
func (s *Store) CreateUser(ctx context.Context, u User) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (org_id, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.OrgID, strings.TrimSpace(u.Email), u.PasswordHash, u.Role, time.Now().Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, ErrEmailTaken
		}
		return 0, err
	}
	return res.LastInsertId()
}

// SignUp creates a new org with its first user, the owner, in one step.
func (s *Store) SignUp(ctx context.Context, orgName, email, passwordHash string) (User, error) {
	var user User
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		now := time.Now().Unix()
		res, err := tx.ExecContext(ctx, `INSERT INTO orgs (name, created_at) VALUES (?, ?)`, orgName, now)
		if err != nil {
			return err
		}
		orgID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx,
			`INSERT INTO users (org_id, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
			orgID, strings.TrimSpace(email), passwordHash, RoleOwner, now)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrEmailTaken
			}
			return err
		}
		userID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		user = User{ID: userID, OrgID: orgID, Email: strings.TrimSpace(email), PasswordHash: passwordHash, Role: RoleOwner}
		return nil
	})
	return user, err
}

// User returns the user with the given ID.
func (s *Store) User(ctx context.Context, id int64) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// UserByEmail returns the user with the given email address (any case).
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = ?`, strings.TrimSpace(email)))
}

// SetPassword replaces a user's password hash and logs them out everywhere.
func (s *Store) SetPassword(ctx context.Context, userID int64, passwordHash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

// CreateSession logs a user in and returns the session token for the cookie.
func (s *Store) CreateSession(ctx context.Context, userID int64, expires time.Time) (string, error) {
	token := auth.NewToken()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		auth.HashToken(token), userID, unix(expires))
	return token, err
}

// UserBySession returns the user logged in with token, if the session has
// not expired.
func (s *Store) UserBySession(ctx context.Context, token string, now time.Time) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT u.id, u.org_id, u.email, u.password_hash, u.role, u.created_at
		 FROM users u JOIN sessions s ON s.user_id = u.id
		 WHERE s.token_hash = ? AND s.expires_at > ?`, auth.HashToken(token), unix(now)))
}

// DeleteSession logs out one session.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, auth.HashToken(token))
	return err
}

// CreatePasswordReset returns a token for a password reset link.
func (s *Store) CreatePasswordReset(ctx context.Context, userID int64, expires time.Time) (string, error) {
	token := auth.NewToken()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		auth.HashToken(token), userID, unix(expires))
	return token, err
}

// UsePasswordReset sets a new password using a reset token. The token works
// once and only until it expires.
func (s *Store) UsePasswordReset(ctx context.Context, token, passwordHash string, now time.Time) error {
	var userID int64
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM password_resets WHERE token_hash = ? AND expires_at > ? RETURNING user_id`,
		auth.HashToken(token), unix(now)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.SetPassword(ctx, userID, passwordHash)
}

// DeleteExpiredSessions removes sessions, reset tokens and invitations that
// have expired.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	for _, table := range []string{"sessions", "password_resets", "invites"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE expires_at <= ?`, unix(now)); err != nil {
			return err
		}
	}
	return nil
}
