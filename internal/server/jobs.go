package server

import (
	"context"
	"sync"
	"time"

	"github.com/saivishnu725/vigil/internal/store"
)

// cleanupEvery is how often old data is deleted.
const cleanupEvery = time.Hour

// Run runs the background jobs until ctx is cancelled.
func (s *Server) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { s.every(ctx, evaluateEvery, "evaluate rounds", s.evaluateAll) })
	wg.Go(func() { s.every(ctx, cleanupEvery, "clean up", s.cleanup) })
	wg.Go(func() { s.every(ctx, certCheckEvery, "check certificates", s.checkCertificates) })
	wg.Go(func() { s.every(ctx, regionCheckEvery, "check regions", s.checkRegions) })
	wg.Go(func() { s.every(ctx, heartbeatEvery, "send heartbeat", s.sendHeartbeat) })
	wg.Wait()
}

// every calls job right away and then every interval until ctx is
// cancelled. Errors are logged under name.
func (s *Server) every(ctx context.Context, interval time.Duration, name string, job func(context.Context, time.Time) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := job(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Error("background job failed", "job", name, "err", err)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// cleanup deletes raw results past their retention and expired sessions.
func (s *Server) cleanup(ctx context.Context, now time.Time) error {
	deleted, err := s.store.PruneResults(ctx, now.Add(-store.RawRetention))
	if err != nil {
		return err
	}
	if deleted > 0 {
		s.log.Info("deleted old raw results", "count", deleted)
	}
	return s.store.DeleteExpiredSessions(ctx, now)
}
