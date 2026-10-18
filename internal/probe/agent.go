package probe

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/check"
)

const (
	// syncEvery is how often the agent sends a heartbeat and fetches the
	// list of monitors.
	syncEvery = 30 * time.Second
	// flushEvery is how often buffered results are sent to the server.
	flushEvery = 5 * time.Second
	// maxPending caps the results kept while the server is unreachable.
	maxPending = 5000
)

// Agent connects a Scheduler to vigil-server: it fetches the monitors to
// check, runs them, and uploads the results.
type Agent struct {
	client    *Client
	scheduler *Scheduler
	canaries  []string // addresses used to test this probe's own network
	log       *slog.Logger

	mu      sync.Mutex
	pending []api.Result // results not yet sent
}

// NewAgent returns an Agent that talks to the server through client and
// runs HTTP checks with checkClient. canaries are used to tell whether the
// probe itself is online (see Online).
func NewAgent(client *Client, checkClient *http.Client, canaries []string, log *slog.Logger) *Agent {
	a := &Agent{client: client, canaries: canaries, log: log}
	a.scheduler = NewScheduler(checkClient, a.addResult)
	return a
}

// Run works until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) {
	syncTicker := time.NewTicker(syncEvery)
	defer syncTicker.Stop()
	flushTicker := time.NewTicker(flushEvery)
	defer flushTicker.Stop()

	a.sync(ctx)
	for {
		select {
		case <-syncTicker.C:
			a.sync(ctx)
		case <-flushTicker.C:
			a.flush(ctx)
		case <-ctx.Done():
			return
		}
	}
}

// sync sends a heartbeat and, once the region is approved, refreshes the
// list of monitors to check.
func (a *Agent) sync(ctx context.Context) {
	selfHealthy := Online(ctx, a.canaries)
	if !selfHealthy {
		a.log.Warn("this probe cannot reach the internet; its failures will not vote")
	}
	status, err := a.client.Heartbeat(ctx, selfHealthy)
	if err != nil {
		a.log.Warn("heartbeat failed", "err", err)
		return
	}
	if status != api.RegionActive {
		a.log.Info("region is not active yet; approve it in the portal", "status", status)
		a.scheduler.Set(ctx, nil)
		return
	}

	monitors, err := a.client.Monitors(ctx)
	if err != nil {
		a.log.Warn("fetch monitors failed", "err", err)
		return
	}
	jobs := make([]Job, 0, len(monitors))
	for _, m := range monitors {
		jobs = append(jobs, jobFromAPI(m))
	}
	a.scheduler.Set(ctx, jobs)
}

// addResult is the Scheduler's ReportFunc: it buffers a result for flush.
//
// A failure is first double-checked against the canaries. If the probe is
// offline itself, the failure says nothing about the target and is dropped
// so it cannot vote.
func (a *Agent) addResult(job Job, at time.Time, res check.Result) {
	if !res.Healthy && !Online(context.Background(), a.canaries) {
		a.log.Warn("dropping failed check: this probe is offline", "target", res.Target)
		return
	}

	reason := res.Reason
	if res.Err != nil {
		reason = res.Err.Error()
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending = append(a.pending, api.Result{
		MonitorID:     job.MonitorID,
		CheckedAt:     at,
		Healthy:       res.Healthy,
		LatencyMillis: int(res.Latency.Milliseconds()),
		StatusCode:    res.StatusCode,
		Reason:        reason,
		Attempts:      res.Attempts,
		CertExpires:   res.CertExpires,
	})
	if len(a.pending) > maxPending {
		a.pending = a.pending[len(a.pending)-maxPending:] // drop the oldest
	}
}

// flush sends the buffered results. If sending fails they are kept for the
// next try.
func (a *Agent) flush(ctx context.Context) {
	a.mu.Lock()
	batch := a.pending
	a.pending = nil
	a.mu.Unlock()

	if len(batch) == 0 {
		return
	}
	err := a.client.SendResults(ctx, api.ResultsRequest{SelfHealthy: true, Results: batch})
	if err == nil {
		return
	}
	a.log.Warn("send results failed; will retry", "count", len(batch), "err", err)

	a.mu.Lock()
	a.pending = append(batch, a.pending...)
	if len(a.pending) > maxPending {
		a.pending = a.pending[len(a.pending)-maxPending:]
	}
	a.mu.Unlock()
}

// jobFromAPI turns a monitor from the server into a Job.
func jobFromAPI(m api.Monitor) Job {
	return Job{
		MonitorID: m.ID,
		Interval:  time.Duration(m.IntervalSeconds) * time.Second,
		Spec: check.Spec{
			Kind:    check.Kind(m.Kind),
			Target:  m.Target,
			Timeout: time.Duration(m.TimeoutMillis) * time.Millisecond,
			Rules: check.Rules{
				ExpectedStatus: m.ExpectedStatus,
				Keyword:        m.Keyword,
				MaxLatency:     time.Duration(m.MaxLatencyMillis) * time.Millisecond,
			},
		},
	}
}
