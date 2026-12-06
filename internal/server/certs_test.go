package server

import "testing"

func TestCertWarningDue(t *testing.T) {
	tests := []struct {
		daysLeft, warned, want int
	}{
		{30, 0, 0},  // far away
		{14, 0, 14}, // first warning
		{12, 14, 0}, // already warned at 14
		{7, 14, 7},  // next step
		{5, 0, 7},   // missed earlier steps: warn once at the current one
		{0, 3, 1},   // last day
		{-2, 1, 0},  // expired, already sent the last warning
	}
	for _, tt := range tests {
		if got := certWarningDue(tt.daysLeft, tt.warned); got != tt.want {
			t.Errorf("certWarningDue(%d, %d) = %d, want %d", tt.daysLeft, tt.warned, got, tt.want)
		}
	}
}
