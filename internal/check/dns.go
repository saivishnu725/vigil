package check

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"
)

// DNS looks up host and counts it as healthy when it resolves to at least
// one address. If rules.Keyword is set, it must be one of the addresses,
// which catches a domain that points somewhere unexpected.
func DNS(ctx context.Context, host string, rules Rules) Result {
	res := Result{Target: host}

	start := time.Now()
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	res.Latency = time.Since(start)
	if err != nil {
		res.Err = err
		return res
	}

	switch {
	case len(addrs) == 0:
		res.Reason = "no addresses"
	case rules.Keyword != "" && !slices.Contains(addrs, rules.Keyword):
		res.Reason = fmt.Sprintf("resolved to %s, want %s", strings.Join(addrs, ", "), rules.Keyword)
	default:
		res.Reason = rules.evaluateLatency(res)
	}
	res.Healthy = res.Reason == ""
	return res
}
