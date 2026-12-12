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
	if pending, _ := s.PendingInvites(ctx, org, now); len(pending) != 1 {
		t.Errorf("got %d pending invites, want 1", len(pending))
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
	if pending, _ := s.PendingInvites(ctx, org, now); len(pending) != 0 {
		t.Errorf("accepted invite still pending")
	}

	// A cancelled invitation's link stops working.
	token, _ = s.CreateInvite(ctx, Invite{OrgID: org, Email: "other@example.com", Role: RoleEditor, Expires: now.Add(time.Hour)})
	pending, _ := s.PendingInvites(ctx, org, now)
	if err := s.DeleteInvite(ctx, org, pending[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invite(ctx, token, now); err != ErrNotFound {
		t.Errorf("cancelled invite: err = %v, want ErrNotFound", err)
	}
}
