package probe

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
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
	// serverDownAfter is how long the server may be unreachable before the
	// fallback alert is sent.
	serverDownAfter = 5 * time.Minute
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

	// Fallback alert for when vigil-server itself is unreachable.
	fallback       *alert.Sender
	fallbackKind   string // alert.KindSlack, KindDiscord or KindWebhook
	fallbackTarget string // webhook URL
	lastContact    time.Time
	serverDown     bool // a "server unreachable" alert was sent

	// What the last sync saw, so only changes are logged.
	lastStatus   string
	lastMonitors int

	// One manual check at a time, so it cannot hold up heartbeats or scheduled checks.
	localID   int64
	localDone chan error

	// Kinds of check this probe cannot run, already logged once. Guarded
	// by mu.
	unsupported map[check.Kind]bool
}

// NewAgent returns an Agent that talks to the server through client and
// runs HTTP checks with checkClient. canaries are used to tell whether the
// probe itself is online (see Online).
func NewAgent(client *Client, checkClient *http.Client, canaries []string, log *slog.Logger) *Agent {
	a := &Agent{client: client, canaries: canaries, log: log, lastContact: time.Now(),
		unsupported: make(map[check.Kind]bool)}
	a.scheduler = NewScheduler(checkClient, a.addResult)
	return a
}

// SetFallback makes the agent send an alert straight to a chat or webhook
// URL when vigil-server cannot be reached for serverDownAfter, and again
// when it is back. This is how you hear about the server being down, since
// the server cannot send that alert itself.
func (a *Agent) SetFallback(sender *alert.Sender, kind, target string) {
	a.fallback = sender
	a.fallbackKind = kind
	a.fallbackTarget = target
}

// Run works until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) {
	syncTicker := time.NewTicker(syncEvery)
	defer syncTicker.Stop()
	flushTicker := time.NewTicker(flushEvery)
	defer flushTicker.Stop()

	a.log.Info("probe started; contacting the server")
	a.lastMonitors = -1 // log the first monitor count, even if it is 0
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
	region, err := a.client.Heartbeat(ctx, selfHealthy)
	a.watchServer(ctx, err == nil && selfHealthy, time.Now())
	if err != nil {
		a.log.Warn("heartbeat failed", "err", err)
		return
	}
	if region.Status != a.lastStatus {
		a.lastStatus = region.Status
		if region.Status == api.RegionActive {
			a.log.Info("connected", "region", region.Name, "status", region.Status)
		} else {
			a.log.Info("region is not active yet; approve it in the portal", "region", region.Name, "status", region.Status)
		}
	}
	if region.Status != api.RegionActive {
		a.scheduler.Set(ctx, nil)
		return
	}

	work, err := a.client.Monitors(ctx)
	if err != nil {
		a.log.Warn("fetch monitors failed", "err", err)
		return
	}
	if len(work.Monitors) != a.lastMonitors {
		a.lastMonitors = len(work.Monitors)
		a.log.Info("checking monitors", "count", len(work.Monitors))
	}
	jobs := make([]Job, 0, len(work.Monitors))
	for _, m := range work.Monitors {
		jobs = append(jobs, jobFromAPI(m))
	}
	a.scheduler.Set(ctx, jobs)
	a.startLocalCheck(ctx, work.LocalCheck)
}

func (a *Agent) startLocalCheck(ctx context.Context, job *api.LocalCheck) {
	if a.localDone != nil {
		select {
		case err := <-a.localDone:
			a.localDone = nil
			if err != nil {
				a.log.Warn("send local result failed", "err", err)
				a.localID = 0 // retry if the server still has the request
			}
		default:
			return
		}
	}
	if job == nil || job.ID == a.localID {
		return
	}

	a.localID = job.ID
	done := make(chan error, 1)
	a.localDone = done
	go func() {
		client := *a.scheduler.client
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse // report the alternate address's response
		}
		res := check.Run(ctx, &client, jobFromAPI(job.Monitor).Spec)
		reason := res.Reason
		if res.Err != nil {
			reason = res.Err.Error()
		}
		done <- a.client.SendLocalResult(ctx, api.LocalResult{
			ID:            job.ID,
			Healthy:       res.Healthy,
			Unsupported:   res.Unsupported,
			LatencyMicros: res.Latency.Microseconds(),
			StatusCode:    res.StatusCode,
			Reason:        reason,
		})
	}()
}

// addResult is the Scheduler's ReportFunc: it buffers a result for flush.
//
// A failure is first double-checked against the canaries. If the probe is
// offline itself, the failure says nothing about the target and is dropped
// so it cannot vote. A check this probe cannot run at all is sent marked
// Unsupported, so the server knows to leave this region out of its vote.
func (a *Agent) addResult(job Job, at time.Time, res check.Result) {
	if !res.Healthy && !res.Unsupported && !Online(context.Background(), a.canaries) {
		a.log.Warn("dropping failed check: this probe is offline", "target", res.Target)
		return
	}

	reason := res.Reason
	if res.Err != nil {
		reason = res.Err.Error()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if res.Unsupported && !a.unsupported[job.Spec.Kind] {
		a.unsupported[job.Spec.Kind] = true // log once, not every round
		a.log.Warn("this probe cannot run these checks; it will abstain from their votes",
			"kind", job.Spec.Kind, "err", res.Err)
	}
	a.pending = append(a.pending, api.Result{
		MonitorID:     job.MonitorID,
		CheckedAt:     at,
		Healthy:       res.Healthy,
		LatencyMicros: res.Latency.Microseconds(),
		StatusCode:    res.StatusCode,
		Reason:        reason,
		Attempts:      res.Attempts,
		CertExpires:   res.CertExpires,
		Unsupported:   res.Unsupported,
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

// watchServer sends the fallback alerts. reached says whether this sync
// reached the server. A probe that is offline itself proves nothing about
// the server, so only a failure while online counts.
func (a *Agent) watchServer(ctx context.Context, reached bool, now time.Time) {
	if a.fallback == nil {
		return
	}
	switch {
	case reached:
		a.lastContact = now
		if a.serverDown {
			a.serverDown = false
			a.sendFallback(ctx, "vigil-server is reachable again", "This probe can reach vigil-server again.")
		}
	case !a.serverDown && now.Sub(a.lastContact) > serverDownAfter && Online(ctx, a.canaries):
		a.serverDown = true
		a.sendFallback(ctx, "vigil-server is unreachable",
			"This probe has not reached vigil-server since "+a.lastContact.UTC().Format(time.RFC1123)+
				". Monitors are not being evaluated and no other alerts will be sent until it is back.")
	}
}

// sendFallback delivers one fallback alert, logging any failure.
func (a *Agent) sendFallback(ctx context.Context, title, text string) {
	msg := alert.Message{Title: title, Text: text, Time: time.Now()}
	if err := a.fallback.Send(ctx, a.fallbackKind, a.fallbackTarget, msg); err != nil {
		a.log.Error("send fallback alert", "err", err)
		return
	}
	a.log.Info("fallback alert sent", "title", title)
}
