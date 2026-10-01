package check

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTP(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus int
		wantErr    bool
	}{
		{
			name:       "ok",
			handler:    func(w http.ResponseWriter, r *http.Request) {},
			wantStatus: http.StatusOK,
		},
		{
			name: "server error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "timeout",
			handler: func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()

			got := HTTP(ctx, srv.Client(), srv.URL, Rules{})

			if (got.Err != nil) != tt.wantErr {
				t.Fatalf("Err = %v, wantErr %v", got.Err, tt.wantErr)
			}
			if got.StatusCode != tt.wantStatus {
				t.Errorf("StatusCode = %d, want %d", got.StatusCode, tt.wantStatus)
			}
		})
	}
}

func TestRulesEvaluate(t *testing.T) {
	tests := []struct {
		name    string
		rules   Rules
		status  int
		latency time.Duration
		body    string
		wantOK  bool
	}{
		{name: "default accepts 200", status: 200, wantOK: true},
		{name: "default rejects 503", status: 503, wantOK: false},
		{name: "keyword found", rules: Rules{Keyword: "Welcome"}, status: 200, body: "<h1>Welcome</h1>", wantOK: true},
		{name: "expected status 204 matches 204", rules: Rules{ExpectedStatus: 204}, status: 204, wantOK: true},
		{name: "expected status 204 rejects 200", rules: Rules{ExpectedStatus: 204}, status: 200, wantOK: false},
		{name: "keyword missing", rules: Rules{Keyword: "Welcome"}, status: 200, body: "<h1>Error</h1>", wantOK: false},
		{name: "too slow", rules: Rules{MaxLatency: time.Second}, status: 200, latency: 2 * time.Second, wantOK: false},
		{name: "fast enough", rules: Rules{MaxLatency: time.Second}, status: 200, latency: 500 * time.Millisecond, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Result{StatusCode: tt.status, Latency: tt.latency}
			reason := tt.rules.evaluate(res, []byte(tt.body))
			if gotOK := reason == ""; gotOK != tt.wantOK {
				t.Errorf("evaluate() = %q, wantOK %v", reason, tt.wantOK)
			}
		})
	}
}

func TestHTTPCertExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	got := HTTP(t.Context(), srv.Client(), srv.URL, Rules{})
	want := srv.Certificate().NotAfter
	if !got.CertExpires.Equal(want) {
		t.Errorf("CertExpires = %v, want %v", got.CertExpires, want)
	}
}
