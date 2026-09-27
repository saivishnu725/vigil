package check

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunWithRetries(t *testing.T) {
	// The server fails the first two requests, then succeeds.
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	spec := Spec{Kind: KindHTTP, Target: srv.URL}

	got := RunWithRetries(t.Context(), srv.Client(), spec, 3, 0)
	if !got.Healthy || got.Attempts != 3 {
		t.Errorf("3 attempts: Healthy = %v, Attempts = %d, want true, 3", got.Healthy, got.Attempts)
	}

	calls = 0
	got = RunWithRetries(t.Context(), srv.Client(), spec, 2, 0)
	if got.Healthy || got.Attempts != 2 {
		t.Errorf("2 attempts: Healthy = %v, Attempts = %d, want false, 2", got.Healthy, got.Attempts)
	}
}
