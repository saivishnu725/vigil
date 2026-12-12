package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestStatusPage(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	public := monitorValues()
	public.Set("name", "Public API")
	public.Set("public", "on")
	b.post("/monitors", public)
	private := monitorValues()
	private.Set("name", "Secret admin")
	b.post("/monitors", private)

	visitor := &browser{t: t, h: srv.Handler()}
	if rec := visitor.get("/status/acme"); rec.Code != http.StatusNotFound {
		t.Errorf("before turning it on: status %d, want 404", rec.Code)
	}

	if rec := b.post("/settings", url.Values{"name": {"Acme"}, "status_slug": {"Not Valid!"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid address: status %d, want 400", rec.Code)
	}
	if rec := b.post("/settings", url.Values{"name": {"Acme"}, "status_slug": {"acme"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("save settings: status %d\n%s", rec.Code, rec.Body)
	}

	rec := visitor.get("/status/acme")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Public API") {
		t.Errorf("status page: status %d, public monitor missing", rec.Code)
	}
	if strings.Contains(body, "Secret admin") || strings.Contains(body, "example.com") {
		t.Errorf("status page shows private details:\n%s", body)
	}

	// Another org cannot take the same address.
	other := signUp(t, srv, "other@example.com")
	if rec := other.post("/settings", url.Values{"name": {"Other"}, "status_slug": {"acme"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("taken address: status %d, want 400", rec.Code)
	}
}
