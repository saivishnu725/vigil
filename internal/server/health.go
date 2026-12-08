package server

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// heartbeatEvery is how often the outside heartbeat URL is fetched.
const heartbeatEvery = time.Minute

// handleHealth answers "ok" when the server and its database work. Load
// balancers and outside monitors can poll it.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}

// sendHeartbeat tells an outside service that vigil-server is alive.
//
// vigil cannot report its own death, so this works the other way round:
// services such as healthchecks.io expect a request every minute and alert
// you when the requests stop. Only send it while the database works, so a
// broken server also stops the heartbeat.
func (s *Server) sendHeartbeat(ctx context.Context, now time.Time) error {
	if s.heartbeatURL == "" {
		return nil
	}
	if err := s.store.Ping(ctx); err != nil {
		return fmt.Errorf("database unavailable, heartbeat not sent: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.heartbeatURL, nil)
	if err != nil {
		return err
	}
	resp, err := s.sender.HTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("heartbeat: %s", resp.Status)
	}
	return nil
}
