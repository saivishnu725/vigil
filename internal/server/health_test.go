package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthAndHeartbeat(t *testing.T) {
	srv, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("/healthz: status %d", rec.Code)
	}

	pings := 0
	hb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { pings++ }))
	defer hb.Close()
	srv.heartbeatURL = hb.URL
	if err := srv.sendHeartbeat(t.Context(), time.Now()); err != nil || pings != 1 {
		t.Errorf("sendHeartbeat: err = %v, pings = %d, want nil, 1", err, pings)
	}
}
