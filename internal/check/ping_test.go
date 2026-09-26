package check

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPingLocalhost(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	got := Ping(ctx, "127.0.0.1", Rules{})
	if got.Err != nil && strings.Contains(got.Err.Error(), "open ICMP socket") {
		t.Skipf("ICMP not allowed on this machine: %v", got.Err)
	}
	if !got.Healthy {
		t.Errorf("Healthy = false, Err = %v, Reason = %q", got.Err, got.Reason)
	}
}
