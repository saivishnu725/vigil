package probe

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
)

func TestNextRun(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 25, 0, time.UTC)
	got := NextRun(now, time.Minute)
	want := time.Date(2026, 1, 1, 10, 1, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("NextRun = %v, want %v", got, want)
	}
}

func TestSchedulerRunsJobs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	results := make(chan check.Result, 10)
	s := NewScheduler(srv.Client(), func(job Job, at time.Time, res check.Result) {
		results <- res
	})

	job := Job{
		MonitorID: 1,
		Spec:      check.Spec{Kind: check.KindHTTP, Target: srv.URL},
		Interval:  100 * time.Millisecond,
	}
	s.Set(t.Context(), []Job{job})

	select {
	case res := <-results:
		if !res.Healthy {
			t.Errorf("Healthy = false, Err = %v", res.Err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no result within 2s")
	}

	// Removing the job stops it.
	s.Set(t.Context(), nil)
	if len(s.running) != 0 {
		t.Errorf("running = %d jobs after removing all, want 0", len(s.running))
	}
}
