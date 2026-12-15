package check

import (
	"context"
	"net/http"
	"time"
)

// RunWithRetries runs the check up to attempts times, waiting wait between
// tries, and stops at the first healthy result. A single network blip then
// does not turn into a failure report. Result.Attempts says how many tries
// were made.
func RunWithRetries(ctx context.Context, client *http.Client, spec Spec, attempts int, wait time.Duration) Result {
	if attempts < 1 {
		attempts = 1
	}

	var res Result
	for i := 1; i <= attempts; i++ {
		res = Run(ctx, client, spec)
		res.Attempts = i
		// Trying again will not help a check this machine cannot run.
		if res.Healthy || res.Unsupported || i == attempts {
			break
		}

		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return res
		}
	}
	return res
}
