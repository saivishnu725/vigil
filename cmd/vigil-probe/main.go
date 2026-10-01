// Command vigil-probe checks monitored targets from one region
// and reports the results
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
	"github.com/saivishnu725/vigil/internal/probe"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vigil-probe:", err)
		os.Exit(1)
	}
}

func run() error {
	kind := flag.String("kind", "http", "check kind: http, tcp, dns or ping")
	target := flag.String("target", "", "what to check: a URL, host:port or host name")
	interval := flag.Duration("interval", time.Minute, "how often to check")
	status := flag.Int("status", 0, "expected HTTP status (0 means any 2xx)")
	keyword := flag.String("keyword", "", "text that must appear in the response")
	maxLatency := flag.Duration("max-latency", 0, "slowest acceptable response (0 means no limit)")
	flag.Parse()

	if *target == "" {
		return fmt.Errorf("-target is required")
	}

	// Stop cleanly on Ctrl+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	job := probe.Job{
		MonitorID: 1,
		Interval:  *interval,
		Spec: check.Spec{
			Kind:   check.Kind(*kind),
			Target: *target,
			Rules: check.Rules{
				ExpectedStatus: *status,
				Keyword:        *keyword,
				MaxLatency:     *maxLatency,
			},
		},
	}

	scheduler := probe.NewScheduler(&http.Client{}, printResult)
	scheduler.Set(ctx, []probe.Job{job})
	fmt.Printf("checking %s every %v (Ctrl+C to stop)\n", *target, *interval)

	<-ctx.Done()
	return nil
}

// printResult prints one check result as a single line.
func printResult(job probe.Job, at time.Time, res check.Result) {
	latency := res.Latency.Round(time.Millisecond)
	switch {
	case res.Err != nil:
		fmt.Printf("%s %s DOWN after %v (%d tries): %v\n", at.Format(time.TimeOnly), res.Target, latency, res.Attempts, res.Err)
	case !res.Healthy:
		fmt.Printf("%s %s DOWN (%d tries): %s\n", at.Format(time.TimeOnly), res.Target, res.Attempts, res.Reason)
	default:
		fmt.Printf("%s %s UP latency=%v\n", at.Format(time.TimeOnly), res.Target, latency)
	}
}
