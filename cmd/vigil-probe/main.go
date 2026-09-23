// Command vigil-probe checks monitored targets from one region
// and reports the results
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/saivishnu725/vigil/internal/check"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vigil-probe:", err)
		os.Exit(1)
	}
}

func run() error {
	client := &http.Client{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res := check.HTTP(ctx, client, "https://svnu.in/", check.Rules{})
	if res.Err != nil {
		fmt.Printf("%s DOWN after %v: %v\n", res.Target, res.Latency.Round(time.Millisecond), res.Err)
		return nil
	}
	if !res.Healthy {
		fmt.Printf("%s DOWN status=%d: %s\n", res.Target, res.StatusCode, res.Reason)
		return nil
	}
	fmt.Printf("%s UP status=%d latency=%v\n", res.Target, res.StatusCode, res.Latency.Round(time.Millisecond))
	return nil
}
