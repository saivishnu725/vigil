package check

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	got := Run(t.Context(), srv.Client(), Spec{Kind: KindHTTP, Target: srv.URL})
	if !got.Healthy {
		t.Errorf("http: Healthy = false, Err = %v, Reason = %q", got.Err, got.Reason)
	}

	got = Run(t.Context(), srv.Client(), Spec{Kind: "smtp", Target: "example.com"})
	if got.Err == nil {
		t.Errorf("unknown kind: Err = nil, want an error")
	}
}
