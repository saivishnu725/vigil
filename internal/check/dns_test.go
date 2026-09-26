package check

import "testing"

func TestDNS(t *testing.T) {
	// "localhost" comes from the hosts file, so this test needs no network.
	if got := DNS(t.Context(), "localhost", Rules{}); !got.Healthy {
		t.Errorf("localhost: Healthy = false, Err = %v, Reason = %q", got.Err, got.Reason)
	}
	if got := DNS(t.Context(), "localhost", Rules{Keyword: "192.0.2.1"}); got.Healthy {
		t.Errorf("localhost with wrong expected address: Healthy = true, want false")
	}
	// The .invalid top-level domain is reserved and never resolves.
	if got := DNS(t.Context(), "vigil.invalid", Rules{}); got.Healthy {
		t.Errorf("vigil.invalid: Healthy = true, want false")
	}
}
