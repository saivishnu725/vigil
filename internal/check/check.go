// Package check runs health checks agianst monitored targets
package check

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Result is outcome of one check
type Result struct {
	URL        string
	StatusCode int
	Latency    time.Duration
	Err        error
}

// HTTP sends a GET request to url and reports what happened
func HTTP(ctx context.Context, client *http.Client, url string) Result {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Result{URL: url, Err: fmt.Errorf("build request: %w", err)}
	}

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return Result{URL: url, Latency: latency, Err: err}
	}
	defer resp.Body.Close()

	return Result{URL: url, StatusCode: resp.StatusCode, Latency: latency}
}
