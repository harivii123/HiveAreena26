package bot_test

import (
	"testing"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

// From the first view, the radius, the bases and the inferred terrain must
// match the real map
func TestSymmetryInference(t *testing.T) {
	unresolved, total := 0, 0
	for _, players := range []int{2, 3, 4, 6} {
		for seed := int64(1); seed <= 100; seed++ {
			m, err := arena.GenerateMap(players, seed, arena.DefaultMapSettings())
			if err != nil {
				t.Fatal(err)
			}
			gs := arena.NewGame(m, players, arena.DefaultRules(), seed)
			var hives []arena.Coords
			for c, h := range gs.Hexes {
				if h.Entity != nil && h.Entity.Type == arena.HIVE {
					hives = append(hives, c)
				}
			}
			for p := range players {
				total++
				w := bot.NewWorld()
				w.Update(gs.PlayerView(p), p)
				if w.Radius == 0 {
					unresolved++
					if len(w.RadiusCandidates) < 2 {
						t.Fatalf("%dp seed %d: unresolved with candidates %v", players, seed, w.RadiusCandidates)
					}
					found := false
					for _, b := range w.PossibleEnemyBases() {
						if h := gs.Hexes[b]; h != nil && h.Entity != nil && h.Entity.Type == arena.HIVE {
							found = true
						}
					}
					if !found {
						t.Fatalf("%dp seed %d: no real base among the possible ones", players, seed)
					}
					continue
				}
				if cells := 3*w.Radius*(w.Radius+1) + 1; cells != len(gs.Hexes) {
					t.Fatalf("%dp seed %d player %d: radius %d, but %d cells", players, seed, p, w.Radius, len(gs.Hexes))
				}
				if len(w.Bases) != players {
					t.Fatalf("bases %v", w.Bases)
				}
				for _, b := range w.Bases {
					if h := gs.Hexes[b]; h == nil || h.Entity == nil || h.Entity.Type != arena.HIVE {
						t.Fatalf("%dp seed %d: no hive at inferred base %v (hives %v)", players, seed, b, hives)
					}
				}
				for r := range 32 {
					for c := range 64 {
						co := arena.Coords{Row: r, Col: c}
						cell := w.CellAt(co)
						real, exists := gs.Hexes[co]
						switch {
						case cell == bot.Unknown:
						case cell == bot.Void:
							if exists {
								t.Fatalf("%dp seed %d: %v marked outside the map", players, seed, co)
							}
						case !exists:
							t.Fatalf("%dp seed %d: %v known but outside the map", players, seed, co)
						case (cell == bot.Field) != (real.Terrain == arena.FIELD) || (cell == bot.Rock) != (real.Terrain == arena.ROCK):
							t.Fatalf("%dp seed %d: %v inferred %d, real %s", players, seed, co, cell, real.Terrain)
						}
					}
				}
			}
		}
	}
	t.Logf("radius unresolved on the first view: %d of %d", unresolved, total)
	if unresolved > total/4 {
		t.Fatalf("too many unresolved: %d of %d", unresolved, total)
	}
}
