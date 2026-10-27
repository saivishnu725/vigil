package store

import (
	"testing"
	"time"
)

func TestUsersAndSessions(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	now := time.Now()

	id, err := s.CreateUser(ctx, User{OrgID: org, Email: "Me@Example.com", PasswordHash: "x", Role: RoleOwner})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, User{OrgID: org, Email: "me@example.com", PasswordHash: "y", Role: RoleViewer}); err != ErrEmailTaken {
		t.Errorf("same email in other case: err = %v, want ErrEmailTaken", err)
	}
	if u, err := s.UserByEmail(ctx, "ME@example.com"); err != nil || u.ID != id {
		t.Errorf("UserByEmail: ID = %d, err = %v, want %d", u.ID, err, id)
	}

	token, _ := s.CreateSession(ctx, id, now.Add(time.Hour))
	if u, err := s.UserBySession(ctx, token, now); err != nil || u.ID != id {
		t.Errorf("UserBySession: ID = %d, err = %v", u.ID, err)
	}
	if _, err := s.UserBySession(ctx, token, now.Add(2*time.Hour)); err != ErrNotFound {
		t.Errorf("expired session: err = %v, want ErrNotFound", err)
	}

	// A password reset works once and logs out every session.
	reset, _ := s.CreatePasswordReset(ctx, id, now.Add(time.Hour))
	if err := s.UsePasswordReset(ctx, reset, "new-hash", now); err != nil {
		t.Fatal(err)
	}
	if err := s.UsePasswordReset(ctx, reset, "other", now); err != ErrNotFound {
		t.Errorf("reused reset token: err = %v, want ErrNotFound", err)
	}
	if u, _ := s.User(ctx, id); u.PasswordHash != "new-hash" {
		t.Errorf("PasswordHash = %q, want new-hash", u.PasswordHash)
	}
	if _, err := s.UserBySession(ctx, token, now); err != ErrNotFound {
		t.Errorf("session after reset: err = %v, want ErrNotFound", err)
	}
}
