package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMaintenancePage(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	now := time.Now()
	form := url.Values{
		"monitor": {"0"},
		"starts":  {now.Format(datetimeLocal)},
		"ends":    {now.Add(time.Hour).Format(datetimeLocal)},
		"note":    {"Database upgrade"},
	}
	if rec := b.post("/maintenance", form); rec.Code != http.StatusSeeOther {
		t.Fatalf("add: status %d\n%s", rec.Code, rec.Body)
	}
	if rec := b.get("/maintenance"); !strings.Contains(rec.Body.String(), "Database upgrade") {
		t.Errorf("window not listed")
	}

	form.Set("ends", now.Add(-time.Hour).Format(datetimeLocal))
	if rec := b.post("/maintenance", form); rec.Code != http.StatusBadRequest {
		t.Errorf("end before start: status %d, want 400", rec.Code)
	}
}
