// Package enginefacts checks, against the official engine (gameHostRepo/arena),
// every rule and intricacy that the README states. If the organisers change the
// rules, these tests fail: update the README (and the bots) accordingly.
package enginefacts

import (
	"slices"
	"testing"

	"github.com/hivehelsinki/hive-arena/arena"
)

// C is the centre of the test maps (doubled coordinates: row+col is even)
var C = arena.Coords{Row: 10, Col: 20}

type world struct {
	terrain map[arena.Coords]arena.Terrain
	spawns  []arena.Spawn
}

// newWorld is an empty hexagon of the given radius around C, with a "reserve"
// field at its southern tip, so that games do not end for lack of flowers
func newWorld(radius int) *world {
	w := &world{terrain: map[arena.Coords]arena.Terrain{}}
	for r := C.Row - radius; r <= C.Row+radius; r++ {
		for c := C.Col - 2*radius; c <= C.Col+2*radius; c++ {
			p := arena.Coords{Row: r, Col: c}
			if (r+c)%2 == 0 && p.Distance(C) <= radius {
				w.terrain[p] = arena.EMPTY
			}
		}
	}
	w.terrain[arena.Coords{Row: C.Row + radius, Col: C.Col}] = arena.FIELD
	return w
}

func (w *world) set(c arena.Coords, t arena.Terrain) *world { w.terrain[c] = t; return w }
func (w *world) hive(p int, c arena.Coords) *world {
	w.spawns = append(w.spawns, arena.Spawn{Kind: arena.HIVE, Player: p, Coords: c})
	return w
}
func (w *world) bee(p int, c arena.Coords) *world {
	w.spawns = append(w.spawns, arena.Spawn{Kind: arena.BEE, Player: p, Coords: c})
	return w
}

func (w *world) game(t *testing.T, players int, seed int64) *arena.GameState {
	t.Helper()
	gs := arena.NewGame(arena.MapData{Map: w.terrain, Spawns: w.spawns, Players: players}, players, arena.DefaultRules(), seed)
	if gs == nil {
		t.Fatal("could not create the game")
	}
	return gs
}

func order(t arena.OrderType, c arena.Coords, d arena.Direction) *arena.Order {
	return &arena.Order{Type: t, Coords: c, Direction: d}
}

func step(t *testing.T, gs *arena.GameState, orders ...[]*arena.Order) {
	t.Helper()
	if _, err := gs.ProcessOrders(orders); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, o *arena.Order, s arena.OrderStatus) {
	t.Helper()
	if o.Status != s {
		t.Fatalf("order %s at %v: status %s, expected %s", o.Type, o.Coords, o.Status, s)
	}
}

func n(c arena.Coords, d arena.Direction) arena.Coords { return c.Neighbour(d) }

// --- Values -----------------------------------------------------------------

func TestDefaultRules(t *testing.T) {
	r := arena.DefaultRules()
	want := arena.Rules{FieldFlowers: 8, RegrowInterval: 40, BeeCost: 6, HiveCost: 16, WallCost: 1,
		WallAttackChance: 1.0 / 6.0, StunChance: 0.5, FieldOfView: 4, MaxTurns: 1000}
	if r != want {
		t.Fatalf("rules changed: %+v", r)
	}
}

// --- Actions ----------------------------------------------------------------

// A failed order (blocked, not enough flowers, nothing to forage...) still uses
// up the unit's action: there are no fallback orders for the same unit
func TestFailedOrderUsesTheAction(t *testing.T) {
	gs := newWorld(5).set(n(C, arena.E), arena.ROCK).bee(0, C).game(t, 1, 1)
	blocked := order(arena.MOVE, C, arena.E)
	retry := order(arena.MOVE, C, arena.W)
	step(t, gs, []*arena.Order{blocked, retry})
	expect(t, blocked, arena.BLOCKED)
	expect(t, retry, arena.UNIT_ALREADY_ACTED)
}

// An invalid order (unknown type or direction) does not use up the action
func TestInvalidOrderKeepsTheAction(t *testing.T) {
	gs := newWorld(5).bee(0, C).game(t, 1, 1)
	bad := order(arena.MOVE, C, "X")
	good := order(arena.MOVE, C, arena.W)
	step(t, gs, []*arena.Order{bad, good})
	expect(t, bad, arena.INVALID_ORDER)
	expect(t, good, arena.OK)
}

// A player's own orders run in the order given: a bee can move into a cell
// that another bee left earlier in the same turn, not later
func TestOwnOrdersRunInSequence(t *testing.T) {
	a, b := C, n(C, arena.W)
	gs := newWorld(5).bee(0, a).bee(0, b).game(t, 1, 1)
	first, second := order(arena.MOVE, a, arena.E), order(arena.MOVE, b, arena.E)
	step(t, gs, []*arena.Order{first, second})
	expect(t, first, arena.OK)
	expect(t, second, arena.OK)

	gs = newWorld(5).bee(0, a).bee(0, b).game(t, 1, 1)
	first, second = order(arena.MOVE, b, arena.E), order(arena.MOVE, a, arena.E)
	step(t, gs, []*arena.Order{first, second})
	expect(t, first, arena.BLOCKED)
	expect(t, second, arena.OK)
}

// A bee spawned this turn can act this turn (with a later order)
func TestSpawnedBeeActsSameTurn(t *testing.T) {
	gs := newWorld(5).hive(0, C).game(t, 1, 1)
	gs.PlayerResources[0] = 6
	spawn := order(arena.SPAWN, C, arena.E)
	move := order(arena.MOVE, n(C, arena.E), arena.E)
	step(t, gs, []*arena.Order{spawn, move})
	expect(t, spawn, arena.OK)
	expect(t, move, arena.OK)
	if e := gs.EntityAt(n(n(C, arena.E), arena.E)); e == nil || e.Type != arena.BEE {
		t.Fatal("the new bee did not move")
	}
}

// A hive built this turn can spawn this turn
func TestNewHiveSpawnsSameTurn(t *testing.T) {
	gs := newWorld(5).bee(0, C).game(t, 1, 1)
	gs.PlayerResources[0] = 22
	build := order(arena.BUILD_HIVE, C, "")
	spawn := order(arena.SPAWN, C, arena.E)
	step(t, gs, []*arena.Order{build, spawn})
	expect(t, build, arena.OK)
	expect(t, spawn, arena.OK)
	if gs.PlayerResources[0] != 0 {
		t.Fatalf("resources %d", gs.PlayerResources[0])
	}
}

// Building a hive with a bee that carries a flower loses the flower
func TestBuildHiveLosesCarriedFlower(t *testing.T) {
	gs := newWorld(5).bee(0, C).game(t, 1, 1)
	gs.PlayerResources[0] = 16
	gs.Hexes[C].Entity.HasFlower = true
	build := order(arena.BUILD_HIVE, C, "")
	step(t, gs, []*arena.Order{build})
	expect(t, build, arena.OK)
	if e := gs.EntityAt(C); e.Type != arena.HIVE || e.HasFlower || gs.PlayerResources[0] != 0 {
		t.Fatalf("unexpected %+v, resources %d", e, gs.PlayerResources[0])
	}
}

// A hive can be built on a field: the field keeps its flowers, but no bee can
// stand on it any more, so nobody can forage it
func TestHiveOnFieldBlocksIt(t *testing.T) {
	gs := newWorld(5).set(C, arena.FIELD).bee(0, C).bee(0, n(n(C, arena.E), arena.E)).game(t, 1, 1)
	gs.PlayerResources[0] = 16
	build := order(arena.BUILD_HIVE, C, "")
	step(t, gs, []*arena.Order{build})
	expect(t, build, arena.OK)
	if gs.Hexes[C].Terrain != arena.FIELD || gs.Hexes[C].Resources != 8 {
		t.Fatal("the field changed")
	}
	// The other bee moves next to it, then cannot enter
	moveNext := order(arena.MOVE, n(n(C, arena.E), arena.E), arena.W)
	step(t, gs, []*arena.Order{moveNext})
	enter := order(arena.MOVE, n(C, arena.E), arena.W)
	step(t, gs, []*arena.Order{enter})
	expect(t, enter, arena.BLOCKED)
}

// Spending fails without enough flowers, and uses up the action
func TestNotEnoughResources(t *testing.T) {
	gs := newWorld(5).hive(0, C).game(t, 1, 1)
	gs.PlayerResources[0] = 5
	spawn := order(arena.SPAWN, C, arena.E)
	step(t, gs, []*arena.Order{spawn})
	expect(t, spawn, arena.NOT_ENOUGH_RESOURCES)
}

// Spawning into an occupied cell is blocked, and costs nothing
func TestSpawnBlocked(t *testing.T) {
	gs := newWorld(5).hive(0, C).bee(0, n(C, arena.E)).game(t, 1, 1)
	gs.PlayerResources[0] = 6
	spawn := order(arena.SPAWN, C, arena.E)
	step(t, gs, []*arena.Order{spawn})
	expect(t, spawn, arena.BLOCKED)
	if gs.PlayerResources[0] != 6 {
		t.Fatal("a blocked spawn was paid")
	}
}

// --- Foraging ---------------------------------------------------------------

// A bee carrying a flower delivers it next to any hive of its own, never to
// an enemy hive
func TestDeliveryNeedsOwnHive(t *testing.T) {
	bee := C
	gs := newWorld(5).hive(1, n(bee, arena.E)).hive(0, n(n(bee, arena.W), arena.W)).bee(0, bee).game(t, 2, 1)
	gs.Hexes[bee].Entity.HasFlower = true
	deliver := order(arena.FORAGE, bee, "")
	step(t, gs, []*arena.Order{deliver}, nil)
	expect(t, deliver, arena.CANNOT_FORAGE)

	gs = newWorld(5).hive(1, n(bee, arena.E)).hive(0, n(bee, arena.W)).bee(0, bee).game(t, 2, 1)
	gs.Hexes[bee].Entity.HasFlower = true
	deliver = order(arena.FORAGE, bee, "")
	step(t, gs, []*arena.Order{deliver}, nil)
	expect(t, deliver, arena.OK)
	if gs.PlayerResources[0] != 1 {
		t.Fatal("not delivered")
	}
}

// On a field next to its hive, a bee carrying a flower delivers it (it does
// not pick another one)
func TestDeliveryBeforePickup(t *testing.T) {
	gs := newWorld(5).set(C, arena.FIELD).hive(0, n(C, arena.E)).bee(0, C).game(t, 1, 1)
	gs.Hexes[C].Entity.HasFlower = true
	f := order(arena.FORAGE, C, "")
	step(t, gs, []*arena.Order{f})
	expect(t, f, arena.OK)
	if gs.PlayerResources[0] != 1 || gs.Hexes[C].Resources != 8 || gs.EntityAt(C).HasFlower {
		t.Fatal("expected a delivery")
	}
}

func TestForageEmptyField(t *testing.T) {
	gs := newWorld(5).set(C, arena.FIELD).bee(0, C).game(t, 1, 1)
	gs.Hexes[C].Resources = 0
	f := order(arena.FORAGE, C, "")
	step(t, gs, []*arena.Order{f})
	expect(t, f, arena.CANNOT_FORAGE)
}

// Fields regain a flower every 40 turns (at turns 40, 80, ...) only if they
// are not empty and not full: an emptied field stays empty forever
func TestRegrowth(t *testing.T) {
	a := n(C, arena.E)
	b := n(C, arena.W)
	c := n(C, arena.NE)
	gs := newWorld(5).set(a, arena.FIELD).set(b, arena.FIELD).set(c, arena.FIELD).hive(0, n(C, arena.SW)).game(t, 1, 1)
	gs.Hexes[a].Resources = 3
	gs.Hexes[b].Resources = 0
	for range 39 {
		step(t, gs, nil)
	}
	if gs.Hexes[a].Resources != 3 {
		t.Fatal("regrew too early")
	}
	step(t, gs, nil) // turn 40
	if gs.Hexes[a].Resources != 4 || gs.Hexes[b].Resources != 0 || gs.Hexes[c].Resources != 8 {
		t.Fatalf("after 40 turns: %d %d %d", gs.Hexes[a].Resources, gs.Hexes[b].Resources, gs.Hexes[c].Resources)
	}
	for range 400 {
		step(t, gs, nil)
	}
	if gs.Hexes[a].Resources != 8 || gs.Hexes[b].Resources != 0 {
		t.Fatal("unexpected regrowth")
	}
}

// --- Combat -----------------------------------------------------------------

// Attacking a hive does nothing: hives cannot be destroyed
func TestHivesCannotBeDestroyed(t *testing.T) {
	gs := newWorld(5).hive(1, n(C, arena.E)).bee(0, C).game(t, 2, 1)
	for range 300 {
		a := order(arena.ATTACK, C, arena.E)
		step(t, gs, []*arena.Order{a}, nil)
		expect(t, a, arena.OK)
	}
	if e := gs.EntityAt(n(C, arena.E)); e == nil || e.Type != arena.HIVE {
		t.Fatal("the hive was destroyed")
	}
}

// An attack destroys a wall about 1 time in 6 (any wall: also your own)
func TestWallDestroyRate(t *testing.T) {
	destroyed, trials := 0, 3000
	for seed := range int64(trials) {
		gs := newWorld(3).bee(0, C).game(t, 1, seed)
		gs.Hexes[n(C, arena.E)].Entity = &arena.Entity{Type: arena.WALL, Player: 0}
		step(t, gs, []*arena.Order{order(arena.ATTACK, C, arena.E)})
		if gs.EntityAt(n(C, arena.E)) == nil {
			destroyed++
		}
	}
	if rate := float64(destroyed) / float64(trials); rate < 0.13 || rate > 0.20 {
		t.Fatalf("wall destroy rate %.3f", rate)
	}
}

// Attacking an empty cell fails (INVALID_TARGET) and uses up the action
func TestAttackEmptyCell(t *testing.T) {
	gs := newWorld(5).bee(0, C).game(t, 1, 1)
	a := order(arena.ATTACK, C, arena.E)
	m := order(arena.MOVE, C, arena.E)
	step(t, gs, []*arena.Order{a, m})
	expect(t, a, arena.INVALID_TARGET)
	expect(t, m, arena.UNIT_ALREADY_ACTED)
}

// A stunned bee that has not acted yet cannot act this turn (about 1 in 2)
func TestStunPreventsLaterAction(t *testing.T) {
	stunned, trials := 0, 2000
	for seed := range int64(trials) {
		gs := newWorld(5).bee(0, C).bee(1, n(C, arena.E)).bee(1, n(C, arena.SW)).game(t, 2, seed)
		attack := order(arena.ATTACK, C, arena.E)
		// Player 1's bee acts in round 2, after the attack of round 1
		dummy := order(arena.MOVE, n(C, arena.SW), arena.SW)
		move := order(arena.MOVE, n(C, arena.E), arena.E)
		step(t, gs, []*arena.Order{attack}, []*arena.Order{dummy, move})
		if move.Status == arena.UNIT_STUNNED {
			stunned++
		}
	}
	if rate := float64(stunned) / float64(trials); rate < 0.45 || rate > 0.55 {
		t.Fatalf("stun rate %.3f", rate)
	}
}

// The docs say a stun does nothing to a bee that has already acted, but in the
// engine, a successful stun always takes the target's flower, even if the
// target already acted this turn
func TestStealEvenAfterTargetActed(t *testing.T) {
	stolen, trials := 0, 2000
	for seed := range int64(trials) {
		target := n(n(C, arena.E), arena.E)
		gs := newWorld(5).bee(0, C).bee(0, n(C, arena.SW)).bee(1, target).game(t, 2, seed)
		gs.Hexes[target].Entity.HasFlower = true
		// Round 1: player 1's bee moves next to the attacker; round 2: the attack
		move := order(arena.MOVE, target, arena.W)
		dummy := order(arena.MOVE, n(C, arena.SW), arena.SW)
		attack := order(arena.ATTACK, C, arena.E)
		step(t, gs, []*arena.Order{dummy, attack}, []*arena.Order{move})
		expect(t, move, arena.OK)
		expect(t, attack, arena.OK)
		if gs.EntityAt(C).HasFlower {
			stolen++
			if gs.EntityAt(n(C, arena.E)).HasFlower {
				t.Fatal("the flower was duplicated")
			}
		}
	}
	if rate := float64(stolen) / float64(trials); rate < 0.45 || rate > 0.55 {
		t.Fatalf("steal rate %.3f", rate)
	}
}

// If the attacker already carries a flower, a stun destroys the target's flower
func TestStealWithFullHandsDestroysFlower(t *testing.T) {
	for seed := range int64(200) {
		gs := newWorld(5).bee(0, C).bee(1, n(C, arena.E)).game(t, 2, seed)
		gs.Hexes[C].Entity.HasFlower = true
		gs.Hexes[n(C, arena.E)].Entity.HasFlower = true
		step(t, gs, []*arena.Order{order(arena.ATTACK, C, arena.E)}, nil)
		if !gs.EntityAt(n(C, arena.E)).HasFlower {
			if !gs.EntityAt(C).HasFlower {
				t.Fatal("the attacker lost its flower")
			}
			return // the target's flower is gone, nobody has it
		}
	}
	t.Fatal("no stun in 200 attacks")
}

// Attacks have no owner check: a bee can attack (and stun) its own bees
func TestAttackOwnBee(t *testing.T) {
	gs := newWorld(5).bee(0, C).bee(0, n(C, arena.E)).game(t, 1, 1)
	a := order(arena.ATTACK, C, arena.E)
	step(t, gs, []*arena.Order{a})
	expect(t, a, arena.OK)
}

// --- Vision -----------------------------------------------------------------

// Players see the hexes within 4 of any of their entities, walls included;
// other players' flowers read as 0
func TestVision(t *testing.T) {
	far := arena.Coords{Row: C.Row, Col: C.Col + 2*8}
	w := newWorld(10).hive(0, arena.Coords{Row: C.Row, Col: C.Col - 2*8}).hive(1, C)
	gs := w.game(t, 2, 1)
	gs.Hexes[far].Entity = &arena.Entity{Type: arena.WALL, Player: 0}
	gs.PlayerResources[1] = 7
	view := gs.PlayerView(0)
	if _, ok := view.Hexes[arena.Coords{Row: far.Row, Col: far.Col - 2*4}]; !ok {
		t.Fatal("a hex 4 away from the wall is not visible")
	}
	if _, ok := view.Hexes[arena.Coords{Row: far.Row, Col: far.Col - 2*5}]; ok {
		t.Fatal("a hex 5 away from everything is visible")
	}
	if _, ok := view.Hexes[C]; ok {
		t.Fatal("the enemy hive is visible")
	}
	if view.PlayerResources[1] != 0 {
		t.Fatal("enemy flowers are visible")
	}
}

// --- End of the game ----------------------------------------------------------

// The game ends early once no field has flowers and no bee carries one
func TestEarlyEnd(t *testing.T) {
	w := &world{terrain: newWorld(5).terrain}
	w.set(arena.Coords{Row: C.Row + 5, Col: C.Col}, arena.EMPTY).set(C, arena.FIELD).hive(0, n(C, arena.E)).bee(0, C)
	gs := w.game(t, 1, 1)
	gs.Hexes[C].Resources = 1
	step(t, gs, []*arena.Order{order(arena.FORAGE, C, "")})
	if gs.GameOver {
		t.Fatal("over while a bee carries a flower")
	}
	step(t, gs, []*arena.Order{order(arena.FORAGE, C, "")})
	if !gs.GameOver || gs.Turn != 2 || !slices.Equal(gs.Winners, []int{0}) {
		t.Fatalf("expected the end at turn 2: over %v turn %d", gs.GameOver, gs.Turn)
	}
}

// The game ends after 1000 turns; tied players all win
func TestMaxTurnsAndTies(t *testing.T) {
	gs := newWorld(5).hive(0, n(C, arena.W)).hive(1, n(C, arena.E)).game(t, 2, 1)
	for range 999 {
		step(t, gs, nil, nil)
	}
	if gs.GameOver {
		t.Fatal("over too early")
	}
	step(t, gs, nil, nil)
	if !gs.GameOver || !slices.Equal(gs.Winners, []int{0, 1}) {
		t.Fatalf("expected a tie at turn 1000: %v %v", gs.GameOver, gs.Winners)
	}
}
