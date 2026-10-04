package store

import (
	"testing"
	"time"
)

func TestRegionLifecycle(t *testing.T) {
	s := openTest(t)
	ctx := t.Context()
	org := newOrg(t, s)

	id, code, err := s.CreateRegion(ctx, org, "Mumbai")
	if err != nil {
		t.Fatal(err)
	}

	// A wrong join code is refused.
	if _, _, err := s.EnrollRegion(ctx, "wrong"); err != ErrNotFound {
		t.Errorf("wrong code: err = %v, want ErrNotFound", err)
	}

	region, key, err := s.EnrollRegion(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if region.ID != id || region.Status != RegionPending {
		t.Errorf("after enroll: ID = %d, Status = %q, want %d, pending", region.ID, region.Status, id)
	}

	// The join code only works once.
	if _, _, err := s.EnrollRegion(ctx, code); err != ErrNotFound {
		t.Errorf("reused code: err = %v, want ErrNotFound", err)
	}

	if err := s.ApproveRegion(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	region, err = s.RegionByKey(ctx, key)
	if err != nil || region.Status != RegionActive {
		t.Fatalf("after approve: Status = %q, err = %v, want active", region.Status, err)
	}

	// Another org cannot retire it.
	if err := s.RetireRegion(ctx, org+1, id); err != ErrNotFound {
		t.Errorf("retire from other org: err = %v, want ErrNotFound", err)
	}
	if err := s.RetireRegion(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	region, _ = s.Region(ctx, org, id)
	if region.Status != RegionRetired {
		t.Errorf("after retire: Status = %q, want retired", region.Status)
	}
}

func TestRegionHealth(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name   string
		region Region
		want   string
	}{
		{"online", Region{LastSeen: now, SelfHealthy: true}, HealthOnline},
		{"unhealthy", Region{LastSeen: now, SelfHealthy: false}, HealthUnhealthy},
		{"offline", Region{LastSeen: now.Add(-2 * OfflineAfter), SelfHealthy: true}, HealthOffline},
		{"never seen", Region{}, HealthOffline},
	}
	for _, tt := range tests {
		if got := tt.region.Health(now); got != tt.want {
			t.Errorf("%s: Health = %q, want %q", tt.name, got, tt.want)
		}
	}
}
