package bot_test

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
	_ "github.com/harivii123/HiveAreena26/bot/baseline"
)

var C = arena.Coords{Row: 10, Col: 20}

func line(players int, bees []arena.Coords) *arena.GameState {
	terrain := map[arena.Coords]arena.Terrain{}
	for r := C.Row - 6; r <= C.Row+6; r++ {
		for c := C.Col - 12; c <= C.Col+12; c++ {
			p := arena.Coords{Row: r, Col: c}
			if (r+c)%2 == 0 && p.Distance(C) <= 6 {
				terrain[p] = arena.EMPTY
			}
		}
	}
	terrain[arena.Coords{Row: C.Row + 6, Col: C.Col}] = arena.FIELD
	var spawns []arena.Spawn
	for _, b := range bees {
		spawns = append(spawns, arena.Spawn{Kind: arena.BEE, Player: 0, Coords: b})
	}
	return arena.NewGame(arena.MapData{Map: terrain, Spawns: spawns, Players: players}, players, arena.DefaultRules(), 1)
}

func east(c arena.Coords, n int) arena.Coords { return arena.Coords{Row: c.Row, Col: c.Col + 2*n} }

// A queue of bees all moving the same way moves as one: front first
func TestPlannerChain(t *testing.T) {
	bees := []arena.Coords{east(C, -2), east(C, -1), C}
	gs := line(1, bees)
	w := bot.NewWorld()
	w.Update(gs.PlayerView(0), 0)
	p := bot.NewPlanner(w, rand.New(rand.NewSource(1)))
	target := east(C, 4)
	for _, b := range []arena.Coords{east(C, -2), C, east(C, -1)} { // any order
		p.Move(b, w.DistTo(target), bot.PrioMove)
	}
	orders := p.Orders()
	if len(orders) != 3 {
		t.Fatalf("%d orders", len(orders))
	}
	var ptrs []*arena.Order
	for i := range orders {
		ptrs = append(ptrs, &orders[i])
	}
	gs.ProcessOrders([][]*arena.Order{ptrs})
	for _, o := range ptrs {
		if o.Status != arena.OK {
			t.Fatalf("order %v %v: %s", o.Coords, o.Direction, o.Status)
		}
	}
}

// Two bees never aim at the same cell
func TestPlannerNoCollision(t *testing.T) {
	a, b := east(C, -1), east(C, 1)
	gs := line(1, []arena.Coords{a, b})
	w := bot.NewWorld()
	w.Update(gs.PlayerView(0), 0)
	for seed := range int64(50) {
		p := bot.NewPlanner(w, rand.New(rand.NewSource(seed)))
		p.MoveTo(a, C, bot.PrioMove)
		p.MoveTo(b, C, bot.PrioMove)
		orders := p.Orders()
		if len(orders) != 1 {
			t.Fatalf("seed %d: %d orders for one free cell", seed, len(orders))
		}
	}
}

// Same seed, same game: bots must be deterministic
func TestGreedyDeterministic(t *testing.T) {
	play := func() []arena.Order {
		m, _ := arena.GenerateMap(2, 7, arena.DefaultMapSettings())
		gs := arena.NewGame(m, 2, arena.DefaultRules(), 7)
		var bots []bot.Bot
		for i := range 2 {
			b, _, err := bot.New("greedy", nil, bot.Env{Seed: int64(i)})
			if err != nil {
				t.Fatal(err)
			}
			bots = append(bots, b)
		}
		var last []arena.Order
		for !gs.GameOver && gs.Turn < 300 {
			all := make([][]*arena.Order, 2)
			for p, b := range bots {
				orders := b.Think(gs.PlayerView(p), p)
				for i := range orders {
					all[p] = append(all[p], &orders[i])
				}
				if p == 0 {
					last = orders
				}
			}
			gs.ProcessOrders(all)
		}
		return last
	}
	if a, b := play(), play(); !reflect.DeepEqual(a, b) {
		t.Fatal("two identical games diverged")
	}
}
