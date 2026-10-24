package store

import "testing"

func TestMonitorChannels(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)

	email, _ := s.CreateChannel(ctx, Channel{OrgID: org, Name: "Me", Kind: "email", Target: "me@example.com"})
	slack, _ := s.CreateChannel(ctx, Channel{OrgID: org, Name: "Ops", Kind: "slack", Target: "https://hooks.slack.com/x"})

	m := newMonitor(t, s, Monitor{OrgID: org, Name: "site", AllRegions: true, ChannelIDs: []int64{slack}})
	if len(m.ChannelIDs) != 1 || m.ChannelIDs[0] != slack {
		t.Fatalf("ChannelIDs = %v, want [%d]", m.ChannelIDs, slack)
	}

	m.ChannelIDs = []int64{email, slack}
	if err := s.UpdateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	channels, err := s.MonitorChannels(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 2 {
		t.Errorf("got %d channels, want 2", len(channels))
	}

	// Deleting a channel removes it from the monitor too.
	s.DeleteChannel(ctx, org, email)
	channels, _ = s.MonitorChannels(ctx, m.ID)
	if len(channels) != 1 || channels[0].ID != slack {
		t.Errorf("after delete: channels = %+v, want only Ops", channels)
	}
}
