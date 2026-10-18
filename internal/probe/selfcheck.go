package probe

import (
	"context"
	"net"
	"time"
)

// DefaultCanaries are well-known, highly available addresses (public DNS
// resolvers on their HTTPS port). If none of them answer, the problem is
// almost certainly the probe's own network.
var DefaultCanaries = []string{"1.1.1.1:443", "8.8.8.8:443", "9.9.9.9:443"}

// canaryTimeout is how long to wait for each canary.
const canaryTimeout = 3 * time.Second

// Online reports whether this machine can reach the internet: true when a
// TCP connection to at least one canary succeeds.
func Online(ctx context.Context, canaries []string) bool {
	var dialer net.Dialer
	for _, addr := range canaries {
		dialCtx, cancel := context.WithTimeout(ctx, canaryTimeout)
		conn, err := dialer.DialContext(dialCtx, "tcp", addr)
		cancel()
		if err == nil {
			conn.Close()
			return true
		}
	}
	return false
}
