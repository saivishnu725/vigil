package vote

import (
	"slices"
	"testing"
)

func TestDecide(t *testing.T) {
	ok := func(region string) Vote { return Vote{Region: region, Healthy: true} }
	bad := func(region string) Vote { return Vote{Region: region, Healthy: false} }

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
