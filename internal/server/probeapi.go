package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/api"
	"github.com/saivishnu725/vigil/internal/store"
)

// maxClockSkew is how far a result's time may be from the server's clock.
// It stops a probe from sending results for rounds long past or far ahead.
const maxClockSkew = 10 * time.Minute

// probeRoutes adds the API used by vigil-probe.
func (s *Server) probeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+api.PathEnroll, s.handleEnroll)
	mux.HandleFunc("POST "+api.PathHeartbeat, s.withRegion(s.handleHeartbeat))
	mux.HandleFunc("GET "+api.PathMonitors, s.withRegion(s.handleMonitors))
	mux.HandleFunc("POST "+api.PathResults, s.withRegion(s.handleResults))
	mux.HandleFunc("POST "+api.PathLocalResult, s.withRegion(s.handleLocalResult))
}

// regionHandler is a handler that knows which region made the request.
type regionHandler func(w http.ResponseWriter, r *http.Request, region store.Region)

// withRegion looks up the region from the request's bearer key and refuses
// requests without a valid key.
func (s *Server) withRegion(next regionHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || key == "" {
			writeError(w, http.StatusUnauthorized, "missing region key")
			return
		}
		region, err := s.store.RegionByKey(r.Context(), key)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "unknown region key")
			return
		}
		if err != nil {
			s.log.Error("look up region", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if region.Status == store.RegionRetired {
			writeError(w, http.StatusForbidden, "region is retired")
			return
		}
		next(w, r, region)
	}
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	var req api.EnrollRequest
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	region, key, err := s.store.EnrollRegion(r.Context(), req.JoinCode)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusForbidden, "invalid or already used join code")
		return
	}
	if err != nil {
		s.log.Error("enroll region", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.log.Info("probe enrolled, waiting for approval", "region", region.Name)
	writeJSON(w, http.StatusOK, api.EnrollResponse{RegionID: region.ID, Name: region.Name, Key: key})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request, region store.Region) {
	var req api.HeartbeatRequest
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.store.TouchRegion(r.Context(), region.ID, req.SelfHealthy, time.Now()); err != nil {
		s.log.Error("heartbeat", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, api.HeartbeatResponse{Name: region.Name, Status: region.Status})
}

func (s *Server) handleMonitors(w http.ResponseWriter, r *http.Request, region store.Region) {
	if region.Status != store.RegionActive {
		writeError(w, http.StatusForbidden, "region is waiting for approval")
		return
	}
	monitors, err := s.store.MonitorsForRegion(r.Context(), region)
	if err != nil {
		s.log.Error("list monitors", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	resp := api.MonitorsResponse{Monitors: []api.Monitor{}}
	for _, m := range monitors {
		resp.Monitors = append(resp.Monitors, monitorForProbe(m))
	}
	id, m, err := s.store.NextLocalCheck(r.Context(), region, time.Now())
	if err == nil {
		resp.LocalCheck = &api.LocalCheck{ID: id, Monitor: monitorForProbe(m)}
	} else if !errors.Is(err, store.ErrNotFound) {
		s.log.Error("fetch local check", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func monitorForProbe(m store.Monitor) api.Monitor {
	return api.Monitor{
		ID:               m.ID,
		Kind:             string(m.Kind),
		Target:           m.Target,
		IntervalSeconds:  int(m.Interval / time.Second),
		TimeoutMillis:    int(m.Timeout.Milliseconds()),
		ExpectedStatus:   m.ExpectedStatus,
		Keyword:          m.Keyword,
		MaxLatencyMillis: int(m.MaxLatency.Milliseconds()),
	}
}

func (s *Server) handleLocalResult(w http.ResponseWriter, r *http.Request, region store.Region) {
	if region.Status != store.RegionActive {
		writeError(w, http.StatusForbidden, "region is waiting for approval")
		return
	}
	var req api.LocalResult
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	err := s.store.FinishLocalCheck(r.Context(), req.ID, store.LocalCheck{
		RegionID:    region.ID,
		Healthy:     req.Healthy,
		Unsupported: req.Unsupported,
		Latency:     time.Duration(req.LatencyMicros) * time.Microsecond,
		StatusCode:  req.StatusCode,
		Reason:      req.Reason,
	}, time.Now())
	if err != nil {
		s.log.Error("save local result", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request, region store.Region) {
	if region.Status != store.RegionActive {
		writeError(w, http.StatusForbidden, "region is waiting for approval")
		return
	}
	var req api.ResultsRequest
	if err := readJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	ctx := r.Context()
	now := time.Now()
	if err := s.store.TouchRegion(ctx, region.ID, req.SelfHealthy, now); err != nil {
		s.log.Error("touch region", "err", err)
	}

	// A probe that cannot reach the internet must not vote: its failures
	// say nothing about the monitored sites.
	if !req.SelfHealthy {
		writeJSON(w, http.StatusAccepted, struct{}{})
		return
	}

	for _, res := range req.Results {
		if res.CheckedAt.Before(now.Add(-maxClockSkew)) || res.CheckedAt.After(now.Add(maxClockSkew)) {
			continue
		}
		m, err := s.store.Monitor(ctx, region.OrgID, res.MonitorID)
		if err != nil || m.Paused || !m.Checks(region.ID) {
			continue // not a monitor this region should be checking
		}
		err = s.store.AddResult(ctx, store.Result{
			MonitorID:  m.ID,
			RegionID:   region.ID,
			Round:      store.Round(res.CheckedAt, m.Interval),
			CheckedAt:  res.CheckedAt,
			Healthy:    res.Healthy,
			Latency:    time.Duration(res.LatencyMicros) * time.Microsecond,
			StatusCode: res.StatusCode,
			Reason:     res.Reason,
			Attempts:   res.Attempts,
			// Older probes never set this, so their results vote as before.
			Unsupported: res.Unsupported,
		})
		if err != nil {
			s.log.Error("save result", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if !res.CertExpires.IsZero() && !res.CertExpires.Equal(m.CertExpires) {
			if err := s.store.SetCertExpiry(ctx, m.ID, res.CertExpires); err != nil {
				s.log.Error("save certificate expiry", "err", err)
			}
		}
	}
	writeJSON(w, http.StatusAccepted, struct{}{})
}
