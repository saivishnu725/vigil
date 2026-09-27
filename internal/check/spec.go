package check

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Kind is the type of check to run.
type Kind string

// The kinds of check vigil supports.
const (
	KindHTTP Kind = "http" // fetch a web page
	KindTCP  Kind = "tcp"  // open a port
	KindDNS  Kind = "dns"  // look up a domain name
	KindPing Kind = "ping" // send an ICMP echo
)

// Kinds lists every supported kind, in the order the portal shows them.
var Kinds = []Kind{KindHTTP, KindTCP, KindDNS, KindPing}

// DefaultTimeout is used when a Spec has no timeout.
const DefaultTimeout = 10 * time.Second

// Spec says what to check and what counts as healthy.
type Spec struct {
	Kind    Kind
	Target  string        // a URL for HTTP, host:port for TCP, a host name otherwise
	Timeout time.Duration // how long one attempt may take
	Rules   Rules
}

// Run runs one attempt of the check described by spec. client is only used
// for HTTP checks.
func Run(ctx context.Context, client *http.Client, spec Spec) Result {
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	switch spec.Kind {
	case KindHTTP:
		return HTTP(ctx, client, spec.Target, spec.Rules)
	case KindTCP:
		return TCP(ctx, spec.Target, spec.Rules)
	case KindDNS:
		return DNS(ctx, spec.Target, spec.Rules)
	case KindPing:
		return Ping(ctx, spec.Target, spec.Rules)
	default:
		return Result{Target: spec.Target, Err: fmt.Errorf("unknown check kind %q", spec.Kind)}
	}
}
