package vote

import "testing"

func TestConfirm(t *testing.T) {
	// Each test feeds a series of round states and checks the final state
	// and how many times it changed.
	tests := []struct {
		name          string
		start         string
		rounds        []string
		confirmations int
		wantState     string
		wantChanges   int
	}{
		{"first state is taken at once", Unknown, []string{Down}, 3, Down, 1},
		{"one blip is ignored", Up, []string{Down, Up, Up}, 2, Up, 0},
		{"two downs in a row confirm", Up, []string{Down, Down}, 2, Down, 1},
		{"alternating never confirms", Up, []string{Down, Up, Down, Up}, 2, Up, 0},
		{"unknown rounds change nothing", Up, []string{Down, Unknown, Down}, 2, Down, 1},
		{"a different pending state restarts the count", Up, []string{Down, Degraded, Down}, 2, Up, 0},
		{"confirmations 1 switches at once", Up, []string{Degraded}, 1, Degraded, 1},
		{"recovery also needs confirming", Down, []string{Up, Up}, 2, Up, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Status{State: tt.start}
			changes := 0
			for _, round := range tt.rounds {
				var changed bool
				s, changed = Confirm(s, round, tt.confirmations)
				if changed {
					changes++
				}
			}
			if s.State != tt.wantState || changes != tt.wantChanges {
				t.Errorf("State = %q after %d changes, want %q after %d", s.State, changes, tt.wantState, tt.wantChanges)
			}
		})
	}
}
