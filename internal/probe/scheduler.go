// Package probe runs checks from one region on a schedule.
package probe

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
)

// Job is one monitor the probe should check.
type Job struct {
	MonitorID int64
	Spec      check.Spec
	Interval  time.Duration
}

// ReportFunc receives the outcome of each scheduled check. at is the planned
// start time of the check, which every region shares (see NextRun).
type ReportFunc func(job Job, at time.Time, res check.Result)

// Retry settings used for every check.
const (
	retryAttempts = 3
	retryWait     = 2 * time.Second
)

// NextRun returns the next start time for a check that runs every interval.
// Start times are lined up with the clock (for a 1 minute interval: on every
// whole minute), so all regions check a monitor at the same moment and their
// results can be compared.
func NextRun(now time.Time, interval time.Duration) time.Time {
	return now.Truncate(interval).Add(interval)
}

// Scheduler runs every job on its own interval until the job is removed.
type Scheduler struct {
	client *http.Client
	report ReportFunc

	mu      sync.Mutex
	running map[int64]running // keyed by MonitorID
}

// running is a job that has a goroutine checking it.
type running struct {
	job    Job
	cancel context.CancelFunc
}

// NewScheduler returns a Scheduler that sends every result to report.
func NewScheduler(client *http.Client, report ReportFunc) *Scheduler {
	return &Scheduler{
		client:  client,
		report:  report,
		running: make(map[int64]running),
	}
}

// Set makes jobs the complete list of work. New jobs start, removed jobs
// stop, and changed jobs restart with their new settings. The jobs stop
// when ctx is cancelled.
func (s *Scheduler) Set(ctx context.Context, jobs []Job) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wanted := make(map[int64]Job, len(jobs))
	for _, job := range jobs {
		wanted[job.MonitorID] = job
	}

	// Stop jobs that were removed or changed.
	for id, r := range s.running {
		if job, ok := wanted[id]; !ok || job != r.job {
			r.cancel()
			delete(s.running, id)
		}
	}

	// Start jobs that are not running yet.
	for id, job := range wanted {
		if _, ok := s.running[id]; ok {
			continue
		}
		jobCtx, cancel := context.WithCancel(ctx)
		s.running[id] = running{job: job, cancel: cancel}
		go s.loop(jobCtx, job)
	}
}

// loop checks one job every interval until ctx is cancelled.
func (s *Scheduler) loop(ctx context.Context, job Job) {
	for {
		at := NextRun(time.Now(), job.Interval)
		select {
		case <-time.After(time.Until(at)):
		case <-ctx.Done():
			return
		}

		res := check.RunWithRetries(ctx, s.client, job.Spec, retryAttempts, retryWait)
		if ctx.Err() != nil {
			return // the job was stopped while it was running
		}
		s.report(job, at, res)
	}
}
