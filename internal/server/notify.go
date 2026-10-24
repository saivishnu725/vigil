package server

import (
	"context"
	"fmt"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/store"
)

// sendTimeout is how long one alert delivery may take.
const sendTimeout = 30 * time.Second

// stateMessage builds the alert for a monitor that changed from oldState to
// its current state.
func stateMessage(m store.Monitor, oldState string, now time.Time) alert.Message {
	var title, text string
	switch m.State {
	case store.StateDown:
		title = "DOWN: " + m.Name
		text = fmt.Sprintf("%s (%s) is down.\nSeen from: %s.", m.Name, m.Target, m.FailingRegions)
	case store.StateDegraded:
		title = "DEGRADED: " + m.Name
		text = fmt.Sprintf("%s (%s) has problems in some regions.\nSeen from: %s.", m.Name, m.Target, m.FailingRegions)
	default:
		title = "RECOVERED: " + m.Name
		text = fmt.Sprintf("%s (%s) is %s again.", m.Name, m.Target, m.State)
	}
	text += fmt.Sprintf("\nPrevious state: %s.\nTime: %s", oldState, now.UTC().Format(time.RFC1123))

	return alert.Message{
		Title:   title,
		Text:    text,
		Monitor: m.Name,
		State:   m.State,
		Regions: m.FailingRegions,
		Time:    now,
	}
}

// notifyMonitor sends msg to every channel chosen for the monitor.
func (s *Server) notifyMonitor(ctx context.Context, m store.Monitor, msg alert.Message) {
	channels, err := s.store.MonitorChannels(ctx, m.ID)
	if err != nil {
		s.log.Error("list monitor channels", "monitor", m.Name, "err", err)
		return
	}
	s.send(channels, msg)
}

// send delivers msg to each channel in the background, so a slow mail
// server cannot hold up voting. Failures are logged.
func (s *Server) send(channels []store.Channel, msg alert.Message) {
	for _, c := range channels {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
			defer cancel()
			if err := s.sender.Send(ctx, c.Kind, c.Target, msg); err != nil {
				s.log.Error("send alert", "channel", c.Name, "title", msg.Title, "err", err)
				return
			}
			s.log.Info("alert sent", "channel", c.Name, "title", msg.Title)
		}()
	}
}
