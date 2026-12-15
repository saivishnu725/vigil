// Package check runs health checks against monitored targets
package check

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Result is outcome of one check
type Result struct {
	Target     string // what was checked: a URL, host:port or host name
	StatusCode int
	Latency    time.Duration
	Err        error
	Healthy    bool
	Reason     string // why it is unhealthy; empty when healthy
	Attempts   int    // how many tries RunWithRetries made

	// Unsupported is true when this machine cannot run the check at all,
	// for example a ping where the probe may not open an ICMP socket. Err
	// says why. Such a result says nothing about the target, so the server
	// leaves it out of the vote instead of counting it as a failure.
	Unsupported bool

	// CertExpires is when the site's TLS certificate expires.
	// It is only set for HTTPS checks.
	CertExpires time.Time
}

// maxBodyBytes caps how much of a response body is read
const maxBodyBytes = 1 << 20 // 1 MiB

// Rules describe what a healthy response looks like
type Rules struct {
	ExpectedStatus int           // 0 means any 2xx
	Keyword        string        // must appear in the body
	MaxLatency     time.Duration // slowest acceptable response
}

// evaluate returns why a response is unhealthy, or "" if it is healthy.
func (r Rules) evaluate(res Result, body []byte) string {
	switch {
	case r.ExpectedStatus != 0 && res.StatusCode != r.ExpectedStatus:
		return fmt.Sprintf("status %d, want %d", res.StatusCode, r.ExpectedStatus)
	case r.ExpectedStatus == 0 && (res.StatusCode < 200 || res.StatusCode > 299):
		return fmt.Sprintf("status %d, want 2xx", res.StatusCode)
	case r.Keyword != "" && !bytes.Contains(body, []byte(r.Keyword)):
		return fmt.Sprintf("keyword %q not found", r.Keyword)
	}
	return r.evaluateLatency(res)
}

// evaluateLatency checks only the latency rule. Checks that have no status
// code or body (TCP, DNS, ping) use it on its own.
func (r Rules) evaluateLatency(res Result) string {
	if r.MaxLatency != 0 && res.Latency > r.MaxLatency {
		return fmt.Sprintf("latency %v exceeds %v", res.Latency.Round(time.Millisecond), r.MaxLatency)
	}
	return ""
}

// HTTP sends a GET request to url and judges the response against rules.
func HTTP(ctx context.Context, client *http.Client, url string, rules Rules) Result {
	res := Result{Target: url}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		res.Err = fmt.Errorf("build request: %w", err)
		return res
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		res.Latency = time.Since(start)
		res.Err = err
		return res
	}
	defer resp.Body.Close()

	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		res.CertExpires = resp.TLS.PeerCertificates[0].NotAfter
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	res.Latency = time.Since(start)
	res.StatusCode = resp.StatusCode
	if err != nil {
		res.Err = fmt.Errorf("read body: %w", err)
		return res
	}

	res.Reason = rules.evaluate(res, body)
	res.Healthy = res.Reason == ""
	return res
}
