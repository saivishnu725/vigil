package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestInviteViewer(t *testing.T) {
	srv, _ := newTestServer(t)
	mailer := &fakeMailer{}
	srv.sender.Mail = mailer
	owner := signUp(t, srv, "owner@example.com")

	if rec := owner.post("/team/invite", url.Values{"email": {"friend@example.com"}, "role": {"owner"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("invite as owner: status %d, want 400", rec.Code)
	}
	owner.post("/team/invite", url.Values{"email": {"friend@example.com"}, "role": {"viewer"}})
	_, link, ok := strings.Cut(mailer.body, "/invite?token=")
	if !ok {
		t.Fatalf("no invite link in email: %q", mailer.body)
	}
	token := strings.Fields(link)[0]

	friend := &browser{t: t, h: srv.Handler()}
	if rec := friend.get("/invite?token=" + token); rec.Code != http.StatusOK {
		t.Fatalf("invite page: status %d", rec.Code)
	}
	if rec := friend.post("/invite", url.Values{"token": {token}, "password": {"friend-pass"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("accept: status %d\n%s", rec.Code, rec.Body)
	}

	// The viewer sees the owner's dashboard but cannot change anything.
	if rec := friend.get("/"); !strings.Contains(rec.Body.String(), "Acme") {
		t.Errorf("viewer does not see the org's dashboard")
	}
	if rec := friend.get("/monitors/new"); rec.Code != http.StatusForbidden {
		t.Errorf("viewer opening the add form: status %d, want 403", rec.Code)
	}
	if rec := friend.post("/monitors", monitorValues()); rec.Code != http.StatusForbidden {
		t.Errorf("viewer adding a monitor: status %d, want 403", rec.Code)
	}
	if rec := friend.post("/team/invite", url.Values{"email": {"x@example.com"}, "role": {"viewer"}}); rec.Code != http.StatusForbidden {
		t.Errorf("viewer inviting: status %d, want 403", rec.Code)
	}

	// The owner promotes the viewer to editor.
	user, _ := srv.store.UserByEmail(t.Context(), "friend@example.com")
	owner.post("/team/"+itoa(user.ID)+"/role", url.Values{"role": {"editor"}})
	if rec := friend.post("/monitors", monitorValues()); rec.Code != http.StatusSeeOther {
		t.Errorf("editor adding a monitor: status %d, want a redirect", rec.Code)
	}
}
