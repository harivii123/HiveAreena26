// agent plays one game on an arena server with a registered strategy: the
// program the ladder runs in our Docker image (see package agent).
//
//	agent <host> <game id> <name>        (or ARENA_HOST, ARENA_GAME_ID, ARENA_NAME)
//	agent -strategy greedy -params '{"maxBees":20}' localhost:8000 <id> me
package main

import (
	"github.com/harivii123/HiveAreena26/agent"
	_ "github.com/harivii123/HiveAreena26/bot/baseline"
	_ "github.com/harivii123/HiveAreena26/bot/hei"
	_ "github.com/harivii123/HiveAreena26/bot/terra"
)

func main() { agent.Main() }
