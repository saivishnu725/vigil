package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

func TestCheckRegions(t *testing.T) {
	srv, org := newTestServer(t)
	ctx := t.Context()

	titles := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		titles <- r.URL.Query().Get("x") // just count calls
	}))
	defer hook.Close()
	srv.store.CreateChannel(ctx, store.Channel{OrgID: org, Name: "hook", Kind: "webhook", Target: hook.URL})

	id, code, _ := srv.store.CreateRegion(ctx, org, "Mumbai")
	srv.store.EnrollRegion(ctx, code)
	srv.store.ApproveRegion(ctx, org, id)
	now := time.Now()
	srv.store.TouchRegion(ctx, id, true, now)

	// expectAlerts runs checkRegions at time at and counts the alerts sent.
	expectAlerts := func(at time.Time, want int) {
		t.Helper()
		if err := srv.checkRegions(ctx, at); err != nil {
			t.Fatal(err)
		}
		for range want {
			select {
			case <-titles:
			case <-time.After(2 * time.Second):
				t.Fatalf("expected %d alerts", want)
			}
		}
	}

	expectAlerts(now, 0)                           // online: nothing
	expectAlerts(now.Add(2*store.OfflineAfter), 1) // offline: one alert
	expectAlerts(now.Add(3*store.OfflineAfter), 0) // still offline: no repeat
	srv.store.TouchRegion(ctx, id, true, now.Add(3*store.OfflineAfter))
	expectAlerts(now.Add(3*store.OfflineAfter), 1) // back: one alert
	select {
	case <-titles:
		t.Error("an extra alert was sent")
	case <-time.After(100 * time.Millisecond):
	}
}
