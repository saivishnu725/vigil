package server

import (
	"context"
	"fmt"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/store"
)

// regionCheckEvery is how often region heartbeats are looked at.
const regionCheckEvery = 30 * time.Second

// checkRegions alerts once when an active region goes offline and once when
// it comes back. These alerts are about vigil itself, not about a monitored
// site, so they go to every alert channel of the org.
func (s *Server) checkRegions(ctx context.Context, now time.Time) error {
	regions, err := s.store.ActiveRegions(ctx)
	if err != nil {
		return err
	}
	for _, region := range regions {
		offline := region.Health(now) == store.HealthOffline
		if offline == region.OfflineAlerted {
			continue // nothing new
		}

		msg := alert.Message{
			Title: "Region back online: " + region.Name,
			Text:  fmt.Sprintf("The %s probe is reporting again.", region.Name),
			Time:  now,
		}
		if offline {
			msg.Title = "Region offline: " + region.Name
			msg.Text = fmt.Sprintf("The %s probe has not been heard from since %s. "+
				"Monitors are still checked from your other regions.",
				region.Name, region.LastSeen.UTC().Format(time.RFC1123))
		}
		s.log.Info(msg.Title)

		channels, err := s.store.Channels(ctx, region.OrgID)
		if err != nil {
			return err
		}
		s.send(channels, msg)
		if err := s.store.SetRegionOfflineAlerted(ctx, region.ID, offline); err != nil {
			return err
		}
	}
	return nil
}
