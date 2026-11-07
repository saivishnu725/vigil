package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestChannelTestAlert(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	received := make(chan string, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.URL.Path
	}))
	defer hook.Close()

	rec := b.post("/channels", url.Values{"name": {"Hook"}, "kind": {"webhook"}, "target": {hook.URL + "/vigil"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("add channel: status %d\n%s", rec.Code, rec.Body)
	}
	if rec := b.post("/channels", url.Values{"name": {"Bad"}, "kind": {"email"}, "target": {"not-an-email"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("bad email: status %d, want 400", rec.Code)
	}

	user, _ := srv.store.UserByEmail(t.Context(), "me@example.com")
	channels, _ := srv.store.Channels(t.Context(), user.OrgID)
	if len(channels) != 1 {
		t.Fatalf("got %d channels, want 1", len(channels))
	}
	rec = b.post("/channels/"+itoa(channels[0].ID)+"/test", nil)
	if !strings.Contains(rec.Header().Get("Location"), "sent") {
		t.Errorf("test alert: redirect %q, want a success notice", rec.Header().Get("Location"))
	}
	if path := <-received; path != "/vigil" {
		t.Errorf("webhook got path %q", path)
	}
}
