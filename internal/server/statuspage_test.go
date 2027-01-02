package server

import (
	"encoding/json"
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
	created := b.post("/monitors", public)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create public monitor: status %d", created.Code)
	}
	private := monitorValues()
	private.Set("name", "Secret admin")
	b.post("/monitors", private)

	visitor := &browser{t: t, h: srv.Handler()}
	if rec := visitor.get("/status/acme"); rec.Code != http.StatusNotFound {
		t.Errorf("before turning it on: status %d, want 404", rec.Code)
	}
	if rec := visitor.get("/status/acme/json"); rec.Code != http.StatusNotFound {
		t.Errorf("JSON before turning it on: status %d, want 404", rec.Code)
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

	rec = visitor.get("/status/acme/json")
	var snapshot struct {
		Monitors []map[string]string `json:"monitors"`
	}
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("JSON status page: HTTP %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Monitors) != 1 || len(snapshot.Monitors[0]) != 3 ||
		snapshot.Monitors[0]["name"] != "Public API" || snapshot.Monitors[0]["state"] != "unknown" {
		t.Errorf("unexpected public snapshot: %+v", snapshot)
	}

	path, _, _ := strings.Cut(created.Header().Get("Location"), "?")
	if rec := b.post(path+"/pause", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("pause public monitor: status %d", rec.Code)
	}
	if rec := visitor.get("/status/acme/json"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"monitors":[]}` {
		t.Errorf("JSON after pausing: HTTP %d, body %s", rec.Code, rec.Body)
	}

	// Another org cannot take the same address.
	other := signUp(t, srv, "other@example.com")
	if rec := other.post("/settings", url.Values{"name": {"Other"}, "status_slug": {"acme"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("taken address: status %d, want 400", rec.Code)
	}
}
