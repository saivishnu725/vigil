// "vigil-probe" checks monitored targets from one region
// and reports the results
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vigil-probe:", err)
		os.Exit(1)
	}
}

func run() error {
	fmt.Println("vigil-probe: starting")
	return nil
}
