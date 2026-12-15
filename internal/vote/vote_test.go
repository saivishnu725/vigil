package vote

import (
	"slices"
	"testing"
)

func TestDecide(t *testing.T) {
	ok := func(region string) Vote { return Vote{Region: region, Healthy: true} }
	bad := func(region string) Vote { return Vote{Region: region, Healthy: false} }
	// abstain is a region that could not run the check (e.g. no ICMP).
	abstain := func(region string) Vote { return Vote{Region: region, Abstain: true} }

	tests := []struct {
		name        string
		votes       []Vote
		quorum      int
		wantState   string
		wantFailing []string
	}{
		{"no votes", nil, 0, Unknown, nil},
		{"all healthy", []Vote{ok("a"), ok("b"), ok("c")}, 0, Up, nil},
		{"one of three fails, majority", []Vote{ok("a"), bad("b"), ok("c")}, 0, Degraded, []string{"b"}},
		{"two of three fail, majority", []Vote{bad("a"), bad("b"), ok("c")}, 0, Down, []string{"a", "b"}},
		{"one of three fails, quorum 1", []Vote{ok("a"), bad("b"), ok("c")}, 1, Down, []string{"b"}},
		{"two of three fail, quorum 3", []Vote{bad("a"), bad("b"), ok("c")}, 3, Degraded, []string{"a", "b"}},
		// A silent region is not counted, so one failing voter alone cannot
		// reach a quorum of 2.
		{"only one region reported", []Vote{bad("a")}, 2, Degraded, []string{"a"}},
		{"single region, majority", []Vote{bad("a")}, 0, Down, []string{"a"}},
		// Abstaining regions count neither as failures nor toward the quorum.
		{"two abstain, one up", []Vote{abstain("a"), abstain("b"), ok("c")}, 0, Up, nil},
		{"two abstain, one down", []Vote{abstain("a"), abstain("b"), bad("c")}, 0, Down, []string{"c"}},
		{"all abstain", []Vote{abstain("a"), abstain("b"), abstain("c")}, 0, Unknown, nil},
		{"abstain does not lower a fixed quorum", []Vote{abstain("a"), bad("b"), ok("c")}, 2, Degraded, []string{"b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide(tt.votes, tt.quorum)
			if got.State != tt.wantState {
				t.Errorf("State = %q, want %q", got.State, tt.wantState)
			}
			if !slices.Equal(got.Failing, tt.wantFailing) {
				t.Errorf("Failing = %v, want %v", got.Failing, tt.wantFailing)
			}
		})
	}
}

func TestDecideAbstained(t *testing.T) {
	got := Decide([]Vote{
		{Region: "heroku-1", Abstain: true},
		{Region: "heroku-2", Abstain: true},
		{Region: "mumbai", Healthy: false},
	}, 0)
	// One of one voting region failed: down, with the other two listed.
	if got.State != Down || got.Voters != 1 {
		t.Errorf("State = %q, Voters = %d, want down and 1", got.State, got.Voters)
	}
	if !slices.Equal(got.Abstained, []string{"heroku-1", "heroku-2"}) {
		t.Errorf("Abstained = %v", got.Abstained)
	}
}
