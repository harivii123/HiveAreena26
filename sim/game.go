package sim

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

// GameSpec is one game of a run
type GameSpec struct {
	Index    int
	ID       string
	Players  int
	MapSeed  int64
	GameSeed int64
	Seats    []int // entrant index of each seat
	Detail   bool  // write the bots' events and every turn's orders
	Report   bool  // write a report the official viewer can replay
}

// mix derives a seed from several values (splitmix64)
func mix(values ...int64) int64 {
	h := uint64(0x9E3779B97F4A7C15)
	for _, v := range values {
		h ^= uint64(v)
		h += 0x9E3779B97F4A7C15
		h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
		h = (h ^ (h >> 27)) * 0x94D049BB133111EB
		h ^= h >> 31
	}
	return int64(h & math.MaxInt64)
}

type eventLogger struct {
	out   *json.Encoder
	seat  int
	label string
}

func (l *eventLogger) Event(turn uint, kind string, fields map[string]any) {
	line := map[string]any{"turn": turn, "seat": l.seat, "label": l.label, "kind": kind}
	for k, v := range fields {
		line[k] = v
	}
	l.out.Encode(line)
}

type seatState struct {
	bot       bot.Bot
	used      time.Duration
	forfeited bool
	res       *PlayerResult
}

func safeThink(b bot.Bot, view *arena.GameState, player int) (orders []arena.Order, err error) {
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			if len(stack) > 2000 {
				stack = stack[:2000]
			}
			err = fmt.Errorf("panic: %v\n%s", r, stack)
		}
	}()
	return b.Think(view, player), nil
}

func playGame(spec GameSpec, entrants []Entrant, opt Options) (result GameResult) {
	start := time.Now()
	result = GameResult{Index: spec.Index, ID: spec.ID, Players: spec.Players, MapSeed: spec.MapSeed, GameSeed: spec.GameSeed}
	defer func() { result.DurationMs = float64(time.Since(start).Microseconds()) / 1000 }()

	mapData, err := arena.GenerateMap(spec.Players, spec.MapSeed, arena.DefaultMapSettings())
	if err != nil {
		result.Error = err.Error()
		return
	}
	for _, t := range mapData.Map {
		result.Map.Cells++
		switch t {
		case arena.FIELD:
			result.Map.Fields++
		case arena.ROCK:
			result.Map.Rocks++
		}
	}
	result.Map.Radius = int(math.Round((-3 + math.Sqrt(9+12*float64(result.Map.Cells-1))) / 6))

	rules := arena.DefaultRules()
	if opt.MaxTurns > 0 {
		rules.MaxTurns = opt.MaxTurns
	}
	gs := arena.NewGame(mapData, spec.Players, rules, spec.GameSeed)

	// Detailed logs
	var events, turns *json.Encoder
	if spec.Detail {
		dir := filepath.Join(opt.OutDir, "logs")
		os.MkdirAll(dir, 0o755)
		if f, err := os.Create(filepath.Join(dir, spec.ID+".events.jsonl")); err == nil {
			w := bufio.NewWriter(f)
			defer func() { w.Flush(); f.Close() }()
			events = json.NewEncoder(w)
		}
		if f, err := os.Create(filepath.Join(dir, spec.ID+".turns.jsonl")); err == nil {
			w := bufio.NewWriter(f)
			defer func() { w.Flush(); f.Close() }()
			turns = json.NewEncoder(w)
		}
	}

	seats := make([]*seatState, spec.Players)
	names := make([]string, spec.Players)
	for s := range seats {
		e := entrants[spec.Seats[s]]
		names[s] = e.Label
		var log bot.Logger = bot.NopLogger{}
		if events != nil {
			log = &eventLogger{out: events, seat: s, label: e.Label}
		}
		res := &PlayerResult{Seat: s, Label: e.Label, Strategy: e.Strategy, Hash: e.Hash, Status: "finished", Orders: map[string]int{}}
		b, _, err := bot.New(e.Strategy, e.Params, bot.Env{Seed: mix(spec.GameSeed, int64(s)), Log: log, Map: fmt.Sprintf("random:%d", spec.MapSeed)})
		st := &seatState{bot: b, res: res}
		if err != nil {
			res.Status, res.Error, st.forfeited = "crashed", err.Error(), true
		}
		seats[s] = st
	}

	var history []arena.Turn
	if spec.Report {
		history = append(history, arena.Turn{State: gs.Clone()})
	}

	sample := func() {
		for s, st := range seats {
			b, h, w, c := countUnits(gs, s)
			st.res.Timeline = append(st.res.Timeline, Sample{Turn: gs.Turn, Flowers: gs.PlayerResources[s], Spent: st.res.Spent, Bees: b, Hives: h, Walls: w, Carrying: c})
		}
	}
	sample()

	for !gs.GameOver {
		orders := make([][]*arena.Order, spec.Players)
		for s, st := range seats {
			if st.forfeited {
				continue
			}
			view := gs.PlayerView(s)
			t0 := time.Now()
			out, err := safeThink(st.bot, view, s)
			d := time.Since(t0)
			ms := float64(d.Microseconds()) / 1000
			st.res.Think.Turns++
			st.res.Think.TotalMs += ms
			st.res.Think.MaxMs = max(st.res.Think.MaxMs, ms)
			if err != nil {
				st.res.Status, st.res.Error, st.forfeited = "crashed", err.Error(), true
				continue
			}
			if d > opt.TurnTimeout {
				st.res.Think.Late++
				st.used += opt.TurnTimeout
			} else {
				st.used += d
				bees, hives, _, _ := countUnits(gs, s)
				if len(out) > 2*(bees+hives)+16 {
					st.res.Rejected++
				} else {
					for i := range out {
						o := out[i]
						orders[s] = append(orders[s], &o)
					}
				}
			}
			if opt.TimeBudget > 0 && st.used > opt.TimeBudget {
				st.res.Status, st.forfeited = "timeout", true
			}
		}

		processed, err := gs.ProcessOrders(orders)
		if err != nil {
			result.Error = err.Error()
			break
		}
		for _, o := range processed {
			res := seats[o.Player].res
			res.Orders[string(o.Type)+"/"+string(o.Status)]++
			if o.Status != arena.OK {
				continue
			}
			switch o.Type {
			case arena.SPAWN:
				res.Spent += rules.BeeCost
			case arena.BUILD_HIVE:
				res.Spent += rules.HiveCost
			case arena.BUILD_WALL:
				res.Spent += rules.WallCost
			case arena.FORAGE:
				res.Pickups++
			}
		}
		for s, st := range seats {
			b, _, _, _ := countUnits(gs, s)
			st.res.MaxBees = max(st.res.MaxBees, b)
		}
		if gs.Turn%uint(opt.SampleEvery) == 0 || gs.GameOver {
			sample()
		}
		if turns != nil {
			line := map[string]any{"turn": gs.Turn - 1, "flowers": gs.PlayerResources, "orders": processed}
			turns.Encode(line)
		}
		if spec.Report {
			history = append(history, arena.Turn{Orders: processed, State: gs.Clone()})
		}
	}

	// Results
	flowers := make([]uint, spec.Players)
	failed := make([]bool, spec.Players)
	for s, st := range seats {
		flowers[s] = gs.PlayerResources[s]
		failed[s] = st.res.Status != "finished"
	}
	place, tied := places(flowers, failed)
	engine := arena.NewGameResult(gs, names)
	for s, st := range seats {
		r := st.res
		r.Flowers = flowers[s]
		r.Rank = engine.Players[s].Rank
		r.Place, r.Tied = place[s], tied[s]
		r.Delivered = r.Flowers + r.Spent
		r.Pickups -= int(r.Delivered) // FORAGE OK counts pickups and deliveries
		r.Bees, r.Hives, r.Walls, _ = countUnits(gs, s)
		if r.Think.Turns > 0 {
			r.Think.MeanMs = r.Think.TotalMs / float64(r.Think.Turns)
		}
		if sm, ok := st.bot.(bot.Summarizer); ok && st.bot != nil {
			r.Bot = sm.Summary()
		}
		result.Seats = append(result.Seats, *r)
	}
	result.Turns = gs.Turn
	result.Winners = gs.Winners
	for _, h := range gs.Hexes {
		if h.Terrain == arena.FIELD {
			result.FlowersLeft += h.Resources
			if h.Resources == 0 {
				result.DeadFields++
			}
		}
	}

	if spec.Report {
		dir := filepath.Join(opt.OutDir, "reports")
		os.MkdirAll(dir, 0o755)
		pg := arena.PersistedGame{Id: spec.ID, Map: fmt.Sprintf("random:%d", spec.MapSeed), CreatedDate: time.Now(), Players: names, History: history, Result: engine}
		if f, err := os.Create(filepath.Join(dir, spec.ID+".json")); err == nil {
			pg.WriteJSON(f)
			f.Close()
		}
	}
	return result
}
