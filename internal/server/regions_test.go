package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/saivishnu725/vigil/internal/api"
)

func TestRegionPages(t *testing.T) {
	srv, _ := newTestServer(t)
	b := signUp(t, srv, "me@example.com")

	rec := b.post("/regions", url.Values{"name": {"Mumbai"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("add region: status %d", rec.Code)
	}
	code := regexp.MustCompile(`-join ([0-9a-f]{64})`).FindStringSubmatch(rec.Body.String())
	if code == nil {
		t.Fatalf("join code not shown:\n%s", rec.Body)
	}

	// A probe enrolls with the code.
	var enrolled api.EnrollResponse
	call(t, srv.Handler(), "POST", api.PathEnroll, "", api.EnrollRequest{JoinCode: code[1]}, &enrolled)

	rec = b.get("/regions")
	if !strings.Contains(rec.Body.String(), "waiting for approval") {
		t.Fatalf("region not shown as waiting for approval:\n%s", rec.Body)
	}

	path := "/regions/" + itoa(enrolled.RegionID)
	if rec := b.post(path+"/approve", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("approve: status %d", rec.Code)
	}
	if got := call(t, srv.Handler(), "GET", api.PathMonitors, enrolled.Key, nil, nil); got != http.StatusOK {
		t.Errorf("monitors after approval: status %d, want 200", got)
	}

	if rec := b.post(path+"/retire", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("retire: status %d", rec.Code)
	}
	if got := call(t, srv.Handler(), "GET", api.PathMonitors, enrolled.Key, nil, nil); got != http.StatusForbidden {
		t.Errorf("monitors after retiring: status %d, want 403", got)
	}
}
