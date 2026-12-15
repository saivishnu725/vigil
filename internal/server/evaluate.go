package server

import (
	"context"
	"strings"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/store"
	"github.com/saivishnu725/vigil/internal/vote"
)

const (
	// evaluateEvery is how often the server looks for rounds to close.
	evaluateEvery = 5 * time.Second
	// maxCatchUp is the most old rounds evaluated in one go. After a longer
	// gap (server restart, changed interval) only the latest round is used.
	maxCatchUp = 10
	// probeDelay covers a probe's retries, upload delay and clock skew. It
	// matches the probe's settings: 3 tries, 2s apart, sent every 5s.
	probeDelay = 2*2*time.Second + 5*time.Second + 10*time.Second
)

// evaluateAll evaluates every unpaused monitor.
func (s *Server) evaluateAll(ctx context.Context, now time.Time) error {
	monitors, err := s.store.UnpausedMonitors(ctx)
	if err != nil {
		return err
	}
	regionsByOrg := make(map[int64]map[int64]store.Region)
	for _, m := range monitors {
		regions, ok := regionsByOrg[m.OrgID]
		if !ok {
			regions, err = s.regionMap(ctx, m.OrgID)
			if err != nil {
				return err
			}
			regionsByOrg[m.OrgID] = regions
		}
		if err := s.evaluateMonitor(ctx, m, regions, now); err != nil {
			return err
		}
	}
	return nil
}

// regionMap returns an org's regions keyed by ID.
func (s *Server) regionMap(ctx context.Context, orgID int64) (map[int64]store.Region, error) {
	regions, err := s.store.Regions(ctx, orgID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]store.Region, len(regions))
	for _, r := range regions {
		byID[r.ID] = r
	}
	return byID, nil
}

// roundWait is how long after a round starts the server waits for results:
// at least one interval, and long enough for a slow check with retries.
func roundWait(m store.Monitor) time.Duration {
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = check.DefaultTimeout
	}
	return max(m.Interval, 3*timeout) + probeDelay
}

// lastClosedRound returns the newest round of m whose results are all in.
func lastClosedRound(m store.Monitor, now time.Time) int64 {
	return store.Round(now.Add(-roundWait(m)), m.Interval)
}

// evaluateMonitor counts the votes of every closed round of m that has not
// been counted yet, and saves the new state.
func (s *Server) evaluateMonitor(ctx context.Context, m store.Monitor, regions map[int64]store.Region, now time.Time) error {
	latest := lastClosedRound(m, now)
	from := m.LastRound + 1
	if m.LastRound == 0 || from > latest+maxCatchUp || latest-from >= maxCatchUp {
		from = latest // first run, or a long gap: start fresh
	}
	if from > latest {
		return nil // nothing new to count
	}

	for round := from; round <= latest; round++ {
		results, err := s.store.RoundResults(ctx, m.ID, round)
		if err != nil {
			return err
		}

		// Only active regions vote. A retired region stops counting at once.
		// A region that cannot run this check (e.g. no ICMP) abstains.
		var votes []vote.Vote
		for _, r := range results {
			region, ok := regions[r.RegionID]
			if !ok || region.Status != store.RegionActive {
				continue
			}
			votes = append(votes, vote.Vote{Region: region.Name, Healthy: r.Healthy, Abstain: r.Unsupported})
		}

		outcome := vote.Decide(votes, m.Quorum)
		roundStart := time.Unix(round*int64(m.Interval/time.Second), 0)
		if err := s.store.AddRoundSummary(ctx, m.ID, roundStart, outcome.State); err != nil {
			return err
		}
		// Every region that reported abstained: nobody can run this check,
		// so the last state (maybe "up") would be a guess. Go back to
		// unknown, like a new monitor, without an alert. A round where
		// nobody reported at all still keeps the last state, as before.
		if outcome.State == vote.Unknown && len(outcome.Abstained) > 0 {
			if m.State != store.StateUnknown {
				s.log.Warn("no region can run this check; state is unknown",
					"monitor", m.Name, "abstained", strings.Join(outcome.Abstained, ", "))
				m.State = store.StateUnknown
				m.StateSince = now
			}
			m.PendingState, m.PendingCount = "", 0
			m.FailingRegions = ""
			m.LastRound = round
			continue
		}

		oldState := m.State
		status, changed := vote.Confirm(vote.Status{
			State:   m.State,
			Pending: m.PendingState,
			Count:   m.PendingCount,
		}, outcome.State, m.Confirmations)

		m.State = status.State
		m.PendingState = status.Pending
		m.PendingCount = status.Count
		m.LastRound = round
		if outcome.State == m.State {
			m.FailingRegions = strings.Join(outcome.Failing, ", ")
		}
		if changed {
			m.StateSince = now
			s.stateChanged(ctx, m, oldState)
		}
	}
	return s.store.SaveMonitorState(ctx, m)
}

// stateChanged is called once for every confirmed change of a monitor's
// state, so each change sends exactly one alert.
func (s *Server) stateChanged(ctx context.Context, m store.Monitor, oldState string) {
	s.log.Info("monitor state changed", "monitor", m.Name, "from", oldState, "to", m.State,
		"failing_regions", m.FailingRegions)

	if err := s.store.RecordIncident(ctx, m.ID, m.State, m.FailingRegions, m.StateSince); err != nil {
		s.log.Error("record incident", "monitor", m.Name, "err", err)
	}

	// The first state of a new monitor is not news.
	if oldState == store.StateUnknown {
		return
	}
	inMaintenance, err := s.store.InMaintenance(ctx, m.OrgID, m.ID, m.StateSince)
	if err != nil {
		s.log.Error("check maintenance", "err", err)
	}
	if inMaintenance {
		s.log.Info("alert skipped: maintenance window", "monitor", m.Name)
		return
	}
	s.notifyMonitor(ctx, m, stateMessage(m, oldState, m.StateSince))
}
