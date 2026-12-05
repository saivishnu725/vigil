package server

import "testing"

func TestFormatPercent(t *testing.T) {
	tests := map[float64]string{
		100:     "100.00%",
		99.999:  "99.99%",
		99.5:    "99.50%",
		0:       "0.00%",
		66.6666: "66.67%",
	}
	for in, want := range tests {
		if got := formatPercent(in); got != want {
			t.Errorf("formatPercent(%v) = %q, want %q", in, got, want)
		}
	}
}
