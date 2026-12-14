package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/store"
)

// newTestServer returns a Server backed by a fresh database, and an org in it.
func newTestServer(t *testing.T) (*Server, int64) {
	t.Helper()
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	org, err := st.CreateOrg(t.Context(), "Test org")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sender := &alert.Sender{HTTP: http.DefaultClient, Mail: alert.LogMailer{Log: log}}
	srv, err := New(Config{Store: st, Sender: sender, Log: log, BaseURL: "http://vigil.test"})
	if err != nil {
		t.Fatal(err)
	}
	return srv, org
}

// call sends a JSON request to h and decodes the JSON response into out.
func call(t *testing.T, h http.Handler, method, path, key string, body, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil {
		json.NewDecoder(rec.Body).Decode(out)
	}
	return rec.Code
}

func TestProbeAPI(t *testing.T) {
	srv, org := newTestServer(t)
	h := srv.Handler()
	ctx := t.Context()

	regionID, code, _ := srv.store.CreateRegion(ctx, org, "Mumbai")
	monitorID, _ := srv.store.CreateMonitor(ctx, store.Monitor{
		OrgID: org, Name: "site", Kind: check.KindHTTP, Target: "https://example.com",
		Interval: time.Minute, AllRegions: true,
	})

	var enrolled api.EnrollResponse
	if got := call(t, h, "POST", api.PathEnroll, "", api.EnrollRequest{JoinCode: code}, &enrolled); got != http.StatusOK {
		t.Fatalf("enroll: status %d", got)
	}
	key := enrolled.Key

	// Until it is approved, the region gets no monitors.
	if got := call(t, h, "GET", api.PathMonitors, key, nil, nil); got != http.StatusForbidden {
		t.Errorf("monitors before approval: status %d, want 403", got)
	}
	if got := call(t, h, "GET", api.PathMonitors, "bad-key", nil, nil); got != http.StatusUnauthorized {
		t.Errorf("monitors with bad key: status %d, want 401", got)
	}

	srv.store.ApproveRegion(ctx, org, regionID)

	var monitors api.MonitorsResponse
	call(t, h, "GET", api.PathMonitors, key, nil, &monitors)
	if len(monitors.Monitors) != 1 || monitors.Monitors[0].ID != monitorID {
		t.Fatalf("monitors = %+v, want monitor %d", monitors, monitorID)
	}

	at := time.Now().Truncate(time.Minute)
	results := api.ResultsRequest{
		SelfHealthy: true,
		Results:     []api.Result{{MonitorID: monitorID, CheckedAt: at, Healthy: true, LatencyMicros: 80_000}},
	}
	if got := call(t, h, "POST", api.PathResults, key, results, nil); got != http.StatusAccepted {
		t.Fatalf("results: status %d", got)
	}
	saved, _ := srv.store.RoundResults(ctx, monitorID, store.Round(at, time.Minute))
	if len(saved) != 1 {
		t.Errorf("saved %d results, want 1", len(saved))
	}
}
