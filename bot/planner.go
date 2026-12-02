package bot

import (
	"math/rand"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"
)

// Order priorities: orders are sent sorted by priority (lowest first). A
// player's Nth order runs in round N, interleaved at random with the other
// players' Nth orders, so what must happen before the enemy acts goes first.
const (
	PrioDeliver = 10 // bank flowers before an attack can steal them
	PrioAttack  = 20 // stun enemy bees before they act
	PrioForage  = 30
	PrioMove    = 40 // all moves share this band, in dependency order
	PrioBuild   = 50
	PrioSpawn   = 60 // after moves: may use a cell a bee just left
	PrioLast    = 90
)

// Planner collects a turn's orders and resolves movement without our own
// units getting in each other's way: no two of our bees aim at the same cell,
// a bee only enters a cell occupied by one of ours if that one moves out
// first (and its order is sent first), and spawns use cells left free.
type Planner struct {
	w        *World
	rng      *rand.Rand
	reserved []bool
	vacated  []bool
	acted    map[arena.Coords]bool
	fixed    []planned
	movers   []mover
	spawns   []spawnReq
	seq      int
	// MovePrio is the priority band of resolved moves (default PrioMove)
	MovePrio int
	// StuckCarriers, StuckEmpty: bees asked to move that found no step this turn
	StuckCarriers, StuckEmpty int
	// EagerSidestep: an empty bee that finds no step steps aside at once (at most
	// one step farther from its goal), and the others may then use its cell
	EagerSidestep bool
	// EagerCarriers: carriers too, sideways only (no farther from their goal)
	EagerCarriers bool
	avoid         map[*int16]Distances
	// cells blocked for detours: static obstacles and bees
	beeBlocked []bool
}

type planned struct {
	order arena.Order
	prio  int
	seq   int
}

type mover struct {
	from arena.Coords
	dist Distances
	prio int
}

type spawnReq struct {
	hive   arena.Coords
	prefer Distances
	prio   int
}

func NewPlanner(w *World, rng *rand.Rand) *Planner {
	return &Planner{
		w:        w,
		rng:      rng,
		reserved: make([]bool, GridSize),
		vacated:  make([]bool, GridSize),
		acted:    map[arena.Coords]bool{},
		MovePrio: PrioMove,
	}
}

// Has reports whether the unit at c already has an order this turn
func (p *Planner) Has(c arena.Coords) bool { return p.acted[c] }

// Act adds a non-move order for the unit at o.Coords (which stays in place)
func (p *Planner) Act(o arena.Order, prio int) {
	if p.acted[o.Coords] {
		return
	}
	p.acted[o.Coords] = true
	if i := Idx(o.Coords); i >= 0 {
		p.reserved[i] = true
	}
	if o.Type == arena.BUILD_WALL {
		if i := Idx(o.Target()); i >= 0 {
			p.reserved[i] = true
		}
	}
	p.fixed = append(p.fixed, planned{order: o, prio: prio, seq: p.next()})
}

// Stay keeps the bee at c in place without an order
func (p *Planner) Stay(c arena.Coords) {
	p.acted[c] = true
	if i := Idx(c); i >= 0 {
		p.reserved[i] = true
	}
}

// MoveNow sends the bee at from one step in the k-th direction of Dirs, with
// the given priority (an early move, e.g. to dodge an attack). The target
// must be free now: no unit there, not reserved (a cell never seen counts as
// free: the move fails if it is rock).
func (p *Planner) MoveNow(from arena.Coords, k int, prio int) bool {
	to := Neighbour(from, k)
	i := Idx(to)
	if p.acted[from] || i < 0 || p.reserved[i] || (p.w.StaticBlocked(i) && p.w.cells[i] != Unknown) || p.w.entities[i] != nil {
		return false
	}
	p.acted[from] = true
	p.reserved[i] = true
	if j := Idx(from); j >= 0 {
		p.vacated[j] = true
	}
	p.fixed = append(p.fixed, planned{order: arena.Order{Type: arena.MOVE, Coords: from, Direction: Dirs[k]}, prio: prio, seq: p.next()})
	return true
}

// Move asks the bee at from to take one step down the distance field. Bees
// closer to their goal are resolved first (prio breaks ties: lower first).
func (p *Planner) Move(from arena.Coords, dist Distances, prio int) {
	if p.acted[from] {
		return
	}
	p.acted[from] = true
	p.movers = append(p.movers, mover{from: from, dist: dist, prio: prio})
}

// MoveTo asks the bee at from to take one step towards target
func (p *Planner) MoveTo(from, target arena.Coords, prio int) {
	p.Move(from, p.w.DistTo(target), prio)
}

// Spawn asks the hive to spawn a bee in a free neighbouring cell, preferring
// the lowest value of prefer (nil: any), once the moves are resolved
func (p *Planner) Spawn(hive arena.Coords, prefer Distances, prio int) {
	if p.acted[hive] {
		return
	}
	p.acted[hive] = true
	p.spawns = append(p.spawns, spawnReq{hive: hive, prefer: prefer, prio: prio})
}

func (p *Planner) next() int { p.seq++; return p.seq }

// bestStep returns the direction of the free neighbour with the lowest
// distance, if lower than the bee's own (-1: none)
func (p *Planner) bestStep(m mover, dist Distances) int {
	if dist == nil {
		return -1
	}
	cur := dist.At(m.from)
	if cur == 0 {
		return -1
	}
	if cur < 0 {
		// The bee's own cell is an obstacle in a detour field: its distance
		// is one more than its best neighbour's
		for k := range 6 {
			if i := Idx(Neighbour(m.from, k)); i >= 0 && dist[i] >= 0 && (cur < 0 || int(dist[i])+1 < cur) {
				cur = int(dist[i]) + 1
			}
		}
	}
	best, bestDist := -1, 0
	for _, k := range p.rng.Perm(6) {
		i := Idx(Neighbour(m.from, k))
		if !p.free(i) {
			continue
		}
		d := int(dist[i])
		if d < 0 || (cur >= 0 && d >= cur) {
			continue
		}
		if best < 0 || d < bestDist {
			best, bestDist = k, d
		}
	}
	return best
}

// sidestep moves a bee that was already stuck last turn to a free cell no
// further from its goal (any free cell after 3 turns stuck)
func (p *Planner) sidestep(m mover) int {
	stuck := p.w.stuckPrev[m.from]
	cur := m.dist.At(m.from)
	if stuck == 0 || cur == 0 {
		return -1
	}
	best, bestDist := -1, 0
	for _, k := range p.rng.Perm(6) {
		i := Idx(Neighbour(m.from, k))
		if !p.free(i) {
			continue
		}
		d := int(m.dist[i])
		if d < 0 {
			d = 1 << 14
		}
		if stuck < 3 && cur >= 0 && d > cur+1 {
			continue
		}
		if best < 0 || d < bestDist {
			best, bestDist = k, d
		}
	}
	return best
}

// sideStepEager moves a bee to a free cell at most slack steps farther from
// its goal (the nearest such cell)
func (p *Planner) sideStepEager(m mover, slack int) int {
	cur := m.dist.At(m.from)
	if cur <= 0 {
		return -1
	}
	best, bestDist := -1, 0
	for _, k := range p.rng.Perm(6) {
		i := Idx(Neighbour(m.from, k))
		if !p.free(i) {
			continue
		}
		d := int(m.dist[i])
		if d < 0 || d > cur+slack {
			continue
		}
		if best < 0 || d < bestDist {
			best, bestDist = k, d
		}
	}
	return best
}

func (p *Planner) commit(m mover, k int) planned {
	to := Idx(Neighbour(m.from, k))
	p.reserved[to] = true
	if from := Idx(m.from); from >= 0 {
		p.vacated[from] = true
	}
	return planned{order: arena.Order{Type: arena.MOVE, Coords: m.from, Direction: Dirs[k]}, prio: p.MovePrio, seq: p.next()}
}

// avoiding returns the distances to the same goal as dist (its zero cells),
// going around the cells where a bee stands at the start of the turn
func (p *Planner) avoiding(dist Distances) Distances {
	if p.avoid == nil {
		p.avoid = map[*int16]Distances{}
	}
	key := &dist[0]
	if d, ok := p.avoid[key]; ok {
		return d
	}
	var goals []arena.Coords
	for i, v := range dist {
		if v == 0 {
			goals = append(goals, At(i))
		}
	}
	if p.beeBlocked == nil {
		p.beeBlocked = make([]bool, GridSize)
		for i := range p.beeBlocked {
			e := p.w.entities[i]
			p.beeBlocked[i] = p.w.blocked[i] || (e != nil && e.Type == arena.BEE)
		}
	}
	d := BFSBlocked(goals, p.beeBlocked)
	p.avoid[key] = d
	return d
}

// free reports whether one of our units could end the turn in cell i
func (p *Planner) free(i int) bool {
	if i < 0 || p.reserved[i] || p.w.StaticBlocked(i) {
		return false
	}
	return p.w.entities[i] == nil || p.vacated[i]
}

// Orders resolves the moves and spawns and returns all the orders, sorted
func (p *Planner) Orders() []arena.Order {
	// Every unit that does not move keeps its cell (cells left by MoveNow are free)
	for c := range p.acted {
		if i := Idx(c); i >= 0 && !p.vacated[i] {
			p.reserved[i] = true
		}
	}
	for _, m := range p.movers {
		if i := Idx(m.from); i >= 0 {
			p.reserved[i] = false
		}
	}

	slices.SortStableFunc(p.movers, func(a, b mover) int {
		da, db := a.dist.At(a.from), b.dist.At(b.from)
		if da < 0 {
			da = 1 << 14
		}
		if db < 0 {
			db = 1 << 14
		}
		if da != db {
			return da - db
		}
		if a.prio != b.prio {
			return a.prio - b.prio
		}
		return CompareCoords(a.from, b.from)
	})

	// Movers are tried in passes: a bee blocked by one of ours may go once
	// that one has moved (its order is then sent after). The first pass
	// follows the distance field; a bee that cannot improve tries a detour
	// around the bees in the way. Bees still blocked step aside if they were
	// already stuck last turn (it breaks jams, e.g. at the hive's door).
	var moves []planned
	pending := p.movers
	for pass := 0; pass < 4 && len(pending) > 0; pass++ {
		var next []mover
		for _, m := range pending {
			if k := p.bestStep(m, m.dist); k >= 0 {
				moves = append(moves, p.commit(m, k))
			} else if k := p.bestStep(m, p.avoiding(m.dist)); k >= 0 {
				moves = append(moves, p.commit(m, k))
			} else {
				next = append(next, m)
			}
		}
		if len(next) == len(pending) {
			break
		}
		pending = next
	}
	if p.EagerSidestep && len(pending) > 0 {
		var rest []mover
		for _, m := range pending {
			e := p.w.EntityAt(m.from)
			carrier := e != nil && e.HasFlower
			if p.w.stuckPrev[m.from] == 0 && (!carrier || p.EagerCarriers) {
				slack := 1
				if carrier {
					slack = 0
				}
				if k := p.sideStepEager(m, slack); k >= 0 {
					moves = append(moves, p.commit(m, k))
					continue
				}
			}
			rest = append(rest, m)
		}
		for pass := 0; pass < 3 && len(rest) > 0 && len(rest) < len(pending); pass++ {
			var next []mover
			for _, m := range rest {
				if k := p.bestStep(m, m.dist); k >= 0 {
					moves = append(moves, p.commit(m, k))
				} else if k := p.bestStep(m, p.avoiding(m.dist)); k >= 0 {
					moves = append(moves, p.commit(m, k))
				} else {
					next = append(next, m)
				}
			}
			if len(next) == len(rest) {
				break
			}
			rest = next
		}
		pending = rest
	}
	for _, m := range pending {
		if k := p.sidestep(m); k >= 0 {
			moves = append(moves, p.commit(m, k))
			continue
		}
		if i := Idx(m.from); i >= 0 {
			p.reserved[i] = true
		}
		if e := p.w.EntityAt(m.from); e != nil && e.HasFlower {
			p.StuckCarriers++
		} else {
			p.StuckEmpty++
		}
		p.w.stuck[m.from] = p.w.stuckPrev[m.from] + 1
	}

	for _, s := range p.spawns {
		best, bestScore := -1, 0
		for _, k := range p.rng.Perm(6) {
			i := Idx(Neighbour(s.hive, k))
			if !p.free(i) {
				continue
			}
			score := 0
			if s.prefer != nil {
				score = int(s.prefer[i])
				if score < 0 {
					score = 1 << 14
				}
			}
			if best < 0 || score < bestScore {
				best, bestScore = k, score
			}
		}
		if best < 0 {
			continue
		}
		p.reserved[Idx(Neighbour(s.hive, best))] = true
		p.fixed = append(p.fixed, planned{order: arena.Order{Type: arena.SPAWN, Coords: s.hive, Direction: Dirs[best]}, prio: s.prio, seq: p.next()})
	}

	all := append(p.fixed, moves...)
	slices.SortStableFunc(all, func(a, b planned) int {
		if a.prio != b.prio {
			return a.prio - b.prio
		}
		return a.seq - b.seq
	})
	orders := make([]arena.Order, len(all))
	for i, pl := range all {
		orders[i] = pl.order
	}
	return orders
}
