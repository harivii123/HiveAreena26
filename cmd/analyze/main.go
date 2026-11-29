// analyze summarizes simulator runs: it writes summary.md in each run
// directory and prints it.
//
//	go run ./cmd/analyze lab/runs/<run>...
package main

import (
	"fmt"
	"os"

	"github.com/harivii123/HiveAreena26/analysis"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: analyze <run directory>...")
		os.Exit(1)
	}
	for _, dir := range os.Args[1:] {
		if err := analysis.SummarizeDir(dir); err != nil {
			fmt.Fprintln(os.Stderr, dir+":", err)
			os.Exit(1)
		}
	}
}
