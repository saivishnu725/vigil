package check

import (
	"context"
	"net"
	"time"
)

// TCP opens a TCP connection to address ("host:port") and closes it again.
// The port counts as healthy when the connection succeeds.
func TCP(ctx context.Context, address string, rules Rules) Result {
	res := Result{Target: address}

	var dialer net.Dialer
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", address)
	res.Latency = time.Since(start)
	if err != nil {
		res.Err = err
		return res
	}
	conn.Close()

	res.Reason = rules.evaluateLatency(res)
	res.Healthy = res.Reason == ""
	return res
}
