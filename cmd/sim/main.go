// sim plays games between registered strategies with the official engine, in
// parallel, and summarizes the results.
//
//	go run ./cmd/sim -players 2,3,4,6 -seeds 50 -bot a=greedy -bot b=random
//	go run ./cmd/sim -list
//
// This command knows the committed strategies only; the lab has its own
// entry point that also registers the strategies under development.
package main

import (
	"github.com/harivii123/HiveAreena26/analysis"
	_ "github.com/harivii123/HiveAreena26/bot/baseline"
	_ "github.com/harivii123/HiveAreena26/bot/hei"
	_ "github.com/harivii123/HiveAreena26/bot/terra"
	"github.com/harivii123/HiveAreena26/sim"
)

func main() {
	sim.Main(analysis.SummarizeDir)
}
