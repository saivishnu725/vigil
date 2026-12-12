package store

import (
	"testing"
	"time"
)

func TestInvites(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)
	now := time.Now()

	token, err := s.CreateInvite(ctx, Invite{OrgID: org, Email: "friend@example.com", Role: RoleViewer, Expires: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if inv, err := s.Invite(ctx, token, now); err != nil || inv.Email != "friend@example.com" {
		t.Errorf("Invite = %+v, %v", inv, err)
	}

	user, err := s.AcceptInvite(ctx, token, "hash", now)
	if err != nil {
		t.Fatal(err)
	}
	if user.OrgID != org || user.Role != RoleViewer {
		t.Errorf("new user = %+v, want a viewer in org %d", user, org)
	}
	if _, err := s.AcceptInvite(ctx, token, "hash", now); err != ErrNotFound {
		t.Errorf("reused invite: err = %v, want ErrNotFound", err)
	}

	if err := s.SetUserRole(ctx, org, user.ID, RoleEditor); err != nil {
		t.Fatal(err)
	}
	members, _ := s.TeamMembers(ctx, org)
	if len(members) != 1 || members[0].Role != RoleEditor {
		t.Errorf("members = %+v, want one editor", members)
	}
	if err := s.RemoveUser(ctx, org, user.ID); err != nil {
		t.Fatal(err)
	}
}
