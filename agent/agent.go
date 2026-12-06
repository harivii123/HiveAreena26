// Package agent plays one game on an arena server with a registered
// strategy: the program the ladder runs in our Docker image (cmd/agent).
//
//	agent <host> <game id> <name>        (or ARENA_HOST, ARENA_GAME_ID, ARENA_NAME)
//	agent -strategy greedy -params '{"maxBees":20}' localhost:8000 <id> me
//
// It never exits before the game is over unless the server is gone: a crash
// ranks last on the ladder. Network errors are retried, late or rejected
// orders are logged and the game goes on, and a panicking strategy is
// restarted. Output is kept short (the ladder keeps the last 256 kB).
package agent

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

// The time budget of a bot over a game on the ladder
const timeBudget = 5 * time.Minute

type logger struct{ counts map[string]int }

func (l *logger) Event(turn uint, kind string, fields map[string]any) {
	// Decision events are kept only for the in-house simulator's logger. On the
	// ladder the match output is public, so the agent does not print them.
	l.counts[kind]++
}

type client struct {
	host, id, token string
	http            *http.Client
}

// call performs a request and decodes a 200 answer into out; for other
// statuses it returns the status and the server's message
func (c *client) call(method, path string, query url.Values, body []byte, out any) (int, string, error) {
	u := "http://" + c.host + path + "?" + query.Encode()
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, strings.TrimSpace(string(data)), nil
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, "", err
		}
	}
	return resp.StatusCode, "", nil
}

type joinResponse struct {
	ID    int    `json:"id"`
	Token string `json:"token"`
}

type wsMessage struct {
	Turn     uint `json:"turn"`
	GameOver bool `json:"gameOver"`
}

func (c *client) join(name string) joinResponse {
	deadline := time.Now().Add(2 * time.Minute)
	for wait := 100 * time.Millisecond; ; wait = min(2*wait, 2*time.Second) {
		var jr joinResponse
		status, msg, err := c.call("GET", "/join", url.Values{"id": {c.id}, "name": {name}}, nil, &jr)
		if err == nil && status == http.StatusOK {
			return jr
		}
		fmt.Printf("join failed: status %d %s %v\n", status, msg, err)
		if time.Now().After(deadline) {
			fmt.Println("could not join, giving up")
			os.Exit(1)
		}
		time.Sleep(wait)
	}
}

// listen keeps a websocket open and forwards the turn messages; it
// reconnects when the connection drops (the server then sends the current turn)
func (c *client) listen(turns chan<- wsMessage) {
	for wait := 100 * time.Millisecond; ; wait = min(2*wait, 2*time.Second) {
		ws, _, err := websocket.DefaultDialer.Dial("ws://"+c.host+"/ws?id="+url.QueryEscape(c.id), nil)
		if err != nil {
			time.Sleep(wait)
			continue
		}
		wait = 100 * time.Millisecond
		for {
			var m wsMessage
			if err := ws.ReadJSON(&m); err != nil {
				break
			}
			turns <- m
			if m.GameOver {
				ws.Close()
				return
			}
		}
		ws.Close()
	}
}

type agent struct {
	strategy string
	params   json.RawMessage
	log      *logger
	bot      bot.Bot
	restarts int
}

func (a *agent) newBot() {
	b, _, err := bot.New(a.strategy, a.params, bot.Env{Seed: time.Now().UnixNano(), Log: a.log})
	if err != nil {
		fmt.Println("cannot create the strategy:", err)
		os.Exit(1)
	}
	a.bot = b
}

// think calls the strategy; a panic restarts it with a fresh memory, and the
// turn is played again once
func (a *agent) think(state *arena.GameState, player int) (orders []arena.Order) {
	for attempt := 0; attempt < 2; attempt++ {
		ok := func() (ok bool) {
			defer func() {
				if r := recover(); r != nil {
					// A stack trace would name internal functions; the match
					// output is public, so print only that a restart happened.
					fmt.Printf("t=%d restart\n", state.Turn)
					a.restarts++
					a.newBot()
				}
			}()
			orders = a.bot.Think(state, player)
			return true
		}()
		if ok {
			return orders
		}
	}
	return nil
}

// Main runs the agent: the strategies it can play are the ones registered by
// the importing program.
func Main() {
	strategy := flag.String("strategy", envOr("BOT_STRATEGY", bot.DefaultStrategy), "strategy to play")
	params := flag.String("params", os.Getenv("BOT_PARAMS"), "strategy parameters: JSON, or a JSON file")
	flag.Parse()

	host, id, name := os.Getenv("ARENA_HOST"), os.Getenv("ARENA_GAME_ID"), os.Getenv("ARENA_NAME")
	if flag.NArg() >= 3 {
		host, id, name = flag.Arg(0), flag.Arg(1), flag.Arg(2)
	}
	if host == "" || id == "" || name == "" {
		fmt.Println("usage: agent [-strategy s] [-params json] <host> <game id> <name>")
		fmt.Println("or set ARENA_HOST, ARENA_GAME_ID and ARENA_NAME")
		os.Exit(1)
	}

	raw := json.RawMessage(*params)
	if *params == "" {
		raw = bot.DefaultParams
	} else if !strings.HasPrefix(strings.TrimSpace(*params), "{") {
		data, err := os.ReadFile(*params)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		raw = data
	}

	a := &agent{strategy: *strategy, params: raw, log: &logger{counts: map[string]int{}}}
	a.newBot()
	_, eff, _ := bot.New(a.strategy, a.params, bot.Env{Seed: 1})
	_ = eff
	// The match output is public on the ladder: print only the version, never
	// the strategy name or its parameters.
	fmt.Printf("hive-bot %s\n", bot.Version)

	c := &client{host: host, id: id, http: &http.Client{Timeout: 3 * time.Second}}
	jr := c.join(name)
	c.token = jr.Token
	fmt.Printf("joined game %s as player %d\n", id, jr.ID)

	turns := make(chan wsMessage, 16)
	go c.listen(turns)

	lastPlayed := -1
	var used, thinkTotal, thinkMax time.Duration
	var played, late int
	lastContact := time.Now()
	var state arena.GameState

	for {
		// Wait for a turn message; poll anyway every 250 ms in case the
		// websocket is down
		turnStart := time.Now()
		select {
		case <-turns:
			turnStart = time.Now()
		case <-time.After(250 * time.Millisecond):
		}

		state = arena.GameState{}
		status, msg, err := c.call("GET", "/game", url.Values{"id": {c.id}, "token": {c.token}}, nil, &state)
		if err != nil || status != http.StatusOK {
			if status == http.StatusBadRequest && strings.Contains(msg, "not started") {
				lastContact = time.Now()
				continue
			}
			if time.Since(lastContact) > 2*time.Minute {
				fmt.Printf("server unreachable for 2 minutes (%d %s %v), giving up\n", status, msg, err)
				os.Exit(1)
			}
			continue
		}
		lastContact = time.Now()

		if state.GameOver {
			fmt.Printf("game over at turn %d: flowers %d, winners %v; played %d turns, think avg %.1f ms max %.0f ms, %d late, answer time used %.1f s, %d restarts\n",
				state.Turn, state.PlayerResources[jr.ID], state.Winners, played, ms(thinkTotal)/float64(max(1, played)), ms(thinkMax), late, used.Seconds(), a.restarts)
			// Counters for local test matches only (never set on the ladder)
			if s, ok := a.bot.(bot.Summarizer); ok && os.Getenv("BOT_SUMMARY") != "" {
				data, _ := json.Marshal(s.Summary())
				fmt.Printf("summary %s\n", data)
			}
			os.Exit(0)
		}
		if int(state.Turn) <= lastPlayed {
			continue
		}

		t0 := time.Now()
		orders := a.think(&state, jr.ID)
		d := time.Since(t0)
		thinkTotal += d
		thinkMax = max(thinkMax, d)
		if orders == nil {
			orders = []arena.Order{}
		}
		payload, _ := json.Marshal(orders)
		q := url.Values{"id": {c.id}, "token": {c.token}, "turn": {fmt.Sprint(state.Turn)}}
		status, msg, err = c.call("POST", "/orders", q, payload, nil)
		if err != nil {
			status, msg, err = c.call("POST", "/orders", q, payload, nil) // one retry
		}
		used += time.Since(turnStart)
		lastPlayed = int(state.Turn)
		played++
		if err != nil || status != http.StatusOK {
			late++
			if late <= 20 {
				fmt.Printf("t=%d orders not accepted: %d %s %v\n", state.Turn, status, msg, err)
			}
		}
		if state.Turn%100 == 0 {
			bees, hives := 0, 0
			for _, h := range state.Hexes {
				if h.Entity != nil && h.Entity.Player == jr.ID {
					switch h.Entity.Type {
					case arena.BEE:
						bees++
					case arena.HIVE:
						hives++
					}
				}
			}
			fmt.Printf("t=%d flowers=%d bees=%d hives=%d think avg %.1f ms max %.0f ms, answer time %.1f s of %s\n",
				state.Turn, state.PlayerResources[jr.ID], bees, hives, ms(thinkTotal)/float64(played), ms(thinkMax), used.Seconds(), timeBudget)
		}
	}
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
