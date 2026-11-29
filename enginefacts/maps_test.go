package enginefacts

import (
	"slices"
	"testing"

	"github.com/hivehelsinki/hive-arena/arena"
)

// Random maps: every player starts with 1 hive, 3 bees and 0 flowers; maps
// are exactly fair (each base sees the same distances to fields and rocks);
// there are at least 8 fields per player; the three bees face the centre
func TestRandomMaps(t *testing.T) {
	for _, players := range []int{1, 2, 3, 4, 6} {
		for seed := int64(1); seed <= 300; seed++ {
			m, err := arena.GenerateMap(players, seed, arena.DefaultMapSettings())
			if err != nil {
				t.Fatal(err)
			}
			gs := arena.NewGame(m, players, arena.DefaultRules(), seed)
			hives := make([]arena.Coords, players)
			bees := make([]int, players)
			fieldCount := 0
			for c, h := range gs.Hexes {
				if h.Terrain == arena.FIELD {
					fieldCount++
					if h.Resources != 8 {
						t.Fatal("a field does not start with 8 flowers")
					}
				}
				if h.Entity == nil {
					continue
				}
				switch h.Entity.Type {
				case arena.HIVE:
					hives[h.Entity.Player] = c
				case arena.BEE:
					bees[h.Entity.Player]++
				}
			}
			for p := range players {
				if bees[p] != 3 || gs.PlayerResources[p] != 0 {
					t.Fatalf("%d players, seed %d: player %d starts with %d bees, %d flowers", players, seed, p, bees[p], gs.PlayerResources[p])
				}
			}
			if fieldCount < 8*players {
				t.Fatalf("%d players, seed %d: only %d fields", players, seed, fieldCount)
			}
			// Fairness: the sorted distances from each base to every field and rock are the same
			profile := func(base arena.Coords, kind arena.Terrain) []int {
				var d []int
				for c, h := range gs.Hexes {
					if h.Terrain == kind {
						d = append(d, c.Distance(base))
					}
				}
				slices.Sort(d)
				return d
			}
			for _, kind := range []arena.Terrain{arena.FIELD, arena.ROCK} {
				ref := profile(hives[0], kind)
				for p := 1; p < players; p++ {
					if !slices.Equal(ref, profile(hives[p], kind)) {
						t.Fatalf("%d players, seed %d: map not fair for player %d (%s)", players, seed, p, kind)
					}
				}
			}
		}
	}
}

// The same seed always gives the same map
func TestMapSeedReproducible(t *testing.T) {
	a, _ := arena.GenerateMap(4, 42, arena.DefaultMapSettings())
	b, _ := arena.GenerateMap(4, 42, arena.DefaultMapSettings())
	if a.String() != b.String() {
		t.Fatal("same seed, different maps")
	}
}
