package terra_test

import (
	"slices"
	"testing"
	"time"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
	_ "github.com/harivii123/HiveAreena26/bot/baseline"
	_ "github.com/harivii123/HiveAreena26/bot/terra"
)

// Full games: no panic, valid orders only, fast, and better than the baseline
func TestGames(t *testing.T) {
	for _, tc := range []struct {
		players int
		seed    int64
	}{{1, 1}, {2, 1}, {3, 2}, {4, 3}, {6, 4}} {
		m, err := arena.GenerateMap(tc.players, tc.seed, arena.DefaultMapSettings())
		if err != nil {
			t.Fatal(err)
		}
		gs := arena.NewGame(m, tc.players, arena.DefaultRules(), tc.seed)
		bots := make([]bot.Bot, tc.players)
		for p := range bots {
			strategy := "terra"
			if p > 0 {
				strategy = "greedy"
			}
			bots[p], _, err = bot.New(strategy, nil, bot.Env{Seed: int64(p)})
			if err != nil {
				t.Fatal(err)
			}
		}
		var slowest time.Duration
		for !gs.GameOver {
			orders := make([][]*arena.Order, tc.players)
			for p, b := range bots {
				t0 := time.Now()
				out := b.Think(gs.PlayerView(p), p)
				if p == 0 {
					slowest = max(slowest, time.Since(t0))
				}
				for i := range out {
					orders[p] = append(orders[p], &out[i])
				}
			}
			processed, err := gs.ProcessOrders(orders)
			if err != nil {
				t.Fatal(err)
			}
			// a pick ordered for a bee spawned this turn fails when the spawn was blocked
			failedSpawn := map[arena.Coords]bool{}
			for _, o := range processed {
				if o.Player == 0 && o.Type == arena.SPAWN && o.Status != arena.OK {
					failedSpawn[o.Target()] = true
				}
			}
			for _, o := range processed {
				if o.Player == 0 && o.Type == arena.FORAGE && o.Status == arena.INVALID_UNIT && failedSpawn[o.Coords] {
					continue
				}
				if o.Player == 0 && (o.Status == arena.INVALID_ORDER || o.Status == arena.INVALID_UNIT || o.Status == arena.UNIT_ALREADY_ACTED) {
					t.Fatalf("%dp turn %d: order %+v", tc.players, gs.Turn, *o)
				}
			}
		}
		for p := 1; p < tc.players; p++ {
			if gs.PlayerResources[0] <= gs.PlayerResources[p] {
				t.Errorf("%dp seed %d: terra %d flowers, greedy %d", tc.players, tc.seed, gs.PlayerResources[0], gs.PlayerResources[p])
			}
		}
		if slowest > 200*time.Millisecond {
			t.Errorf("%dp: slowest turn %v", tc.players, slowest)
		}
		t.Logf("%dp seed %d: terra %d flowers (others %v), slowest turn %v", tc.players, tc.seed, gs.PlayerResources[0], gs.PlayerResources[1:], slowest)
	}
}

// Same game twice: the same orders every turn (no map order, no global random)
func TestDeterministic(t *testing.T) {
	play := func() []int {
		m, err := arena.GenerateMap(4, 9, arena.DefaultMapSettings())
		if err != nil {
			t.Fatal(err)
		}
		gs := arena.NewGame(m, 4, arena.DefaultRules(), 9)
		bots := make([]bot.Bot, 4)
		for p := range bots {
			if bots[p], _, err = bot.New("terra", nil, bot.Env{Seed: int64(p)}); err != nil {
				t.Fatal(err)
			}
		}
		var trace []int
		for !gs.GameOver && gs.Turn < 300 {
			orders := make([][]*arena.Order, 4)
			for p, b := range bots {
				out := b.Think(gs.PlayerView(p), p)
				for i := range out {
					orders[p] = append(orders[p], &out[i])
				}
				trace = append(trace, len(out))
			}
			if _, err := gs.ProcessOrders(orders); err != nil {
				t.Fatal(err)
			}
		}
		for p := range 4 {
			trace = append(trace, int(gs.PlayerResources[p]))
		}
		return trace
	}
	a, b := play(), play()
	if !slices.Equal(a, b) {
		t.Fatalf("two runs differ")
	}
}
