package bot

import (
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"
)

// Cell is what is known of a hex's terrain. Terrain never changes, so what
// was seen once is known for the rest of the game.
type Cell uint8

const (
	Unknown Cell = iota
	Void         // outside the map (inferred: within sight but absent from the view)
	Empty
	Field
	Rock
)

func (c Cell) Walkable() bool { return c == Empty || c == Field }

// FieldInfo is the last known state of a flower field
type FieldInfo struct {
	Coords    arena.Coords
	Resources uint
	Seen      uint // turn it was last seen
	Inferred  bool // known from the map's symmetry, never seen
}

// Unit is one of the player's own bees this turn
type Unit struct {
	Coords    arena.Coords
	HasFlower bool
}

// Enemy is an enemy entity visible this turn
type Enemy struct {
	Coords arena.Coords
	arena.Entity
}

// World is a bot's memory of the game: the terrain seen so far, the last
// known state of every field, the enemy hives found (hives are permanent),
// and this turn's units. Call Update at the start of every turn.
type World struct {
	Player     int
	NumPlayers int
	Turn       uint
	Rules      arena.Rules
	Resources  uint // the player's flowers
	View       *arena.GameState

	cells      []Cell
	Fields     map[arena.Coords]*FieldInfo
	EnemyHives map[arena.Coords]int // coords -> player
	walls      map[arena.Coords]int // last seen walls: coords -> player

	// This turn
	Bees    []Unit
	Hives   []arena.Coords
	Walls   []arena.Coords
	Enemies []Enemy

	entities  []*arena.Entity // by grid index, this turn's visible entities
	visible   []uint32        // by grid index: turn+1 when visible
	blocked   []bool          // by grid index: StaticBlocked, computed once per turn
	distCache map[int]Distances
	frontier  []arena.Coords
	hiveAdj   []arena.Coords

	// Bees that could not move, by cell: this turn's (filled by the planner)
	// and the previous turn's (a bee still in that cell was stuck there)
	stuck, stuckPrev map[arena.Coords]int

	// Map symmetry (see symmetry.go): known once Radius > 0
	StartHive arena.Coords // our first hive (the base)
	Radius    int          // of the map, 0 while unknown
	// The radii still possible while Radius is unknown
	RadiusCandidates []int
	Center           arena.Coords   // of the map
	Bases            []arena.Coords // every player's base, ours included
	EnemyBases       []arena.Coords
	Inferred         []bool // by grid index: terrain known from symmetry, not seen
	hasStart         bool
	syms             []func(cube) cube
	symDone          bool // no (more) inference possible
	symCopied        []bool
}

func NewWorld() *World {
	return &World{
		cells:      make([]Cell, GridSize),
		Fields:     map[arena.Coords]*FieldInfo{},
		EnemyHives: map[arena.Coords]int{},
		walls:      map[arena.Coords]int{},
		entities:   make([]*arena.Entity, GridSize),
		visible:    make([]uint32, GridSize),
		blocked:    make([]bool, GridSize),
		Inferred:   make([]bool, GridSize),
		symCopied:  make([]bool, GridSize),
		stuck:      map[arena.Coords]int{},
	}
}

func terrainCell(t arena.Terrain) Cell {
	switch t {
	case arena.EMPTY:
		return Empty
	case arena.FIELD:
		return Field
	case arena.ROCK:
		return Rock
	}
	return Unknown
}

// Update takes in the view of a new turn
func (w *World) Update(view *arena.GameState, player int) {
	w.Player = player
	w.NumPlayers = view.NumPlayers
	w.Turn = view.Turn
	w.Rules = view.Rules
	w.View = view
	w.Resources = 0
	if player < len(view.PlayerResources) {
		w.Resources = view.PlayerResources[player]
	}
	clear(w.entities)
	w.Bees, w.Hives, w.Walls, w.Enemies = w.Bees[:0], w.Hives[:0], w.Walls[:0], w.Enemies[:0]
	w.distCache = map[int]Distances{}
	w.frontier, w.hiveAdj = nil, nil
	w.stuckPrev, w.stuck = w.stuck, map[arena.Coords]int{}

	mark := uint32(view.Turn) + 1
	for c, hex := range view.Hexes {
		i := Idx(c)
		if i < 0 {
			continue
		}
		w.cells[i] = terrainCell(hex.Terrain)
		w.visible[i] = mark
		if hex.Terrain == arena.FIELD {
			f := w.Fields[c]
			if f == nil {
				f = &FieldInfo{Coords: c}
				w.Fields[c] = f
			}
			f.Resources, f.Seen, f.Inferred = hex.Resources, view.Turn, false
		}
		delete(w.walls, c)
		e := hex.Entity
		if e == nil {
			continue
		}
		w.entities[i] = e
		switch {
		case e.Player == player && e.Type == arena.BEE:
			w.Bees = append(w.Bees, Unit{Coords: c, HasFlower: e.HasFlower})
		case e.Player == player && e.Type == arena.HIVE:
			w.Hives = append(w.Hives, c)
		case e.Player == player && e.Type == arena.WALL:
			w.Walls = append(w.Walls, c)
			w.walls[c] = player
		default:
			w.Enemies = append(w.Enemies, Enemy{Coords: c, Entity: *e})
			if e.Type == arena.HIVE {
				w.EnemyHives[c] = e.Player
			} else if e.Type == arena.WALL {
				w.walls[c] = e.Player
			}
		}
	}

	// Fixed orders (map iteration is random)
	slices.SortFunc(w.Bees, func(a, b Unit) int { return CompareCoords(a.Coords, b.Coords) })
	slices.SortFunc(w.Hives, CompareCoords)
	slices.SortFunc(w.Walls, CompareCoords)
	slices.SortFunc(w.Enemies, func(a, b Enemy) int { return CompareCoords(a.Coords, b.Coords) })

	// Cells within sight of our entities but absent from the view are outside the map
	fov := view.Rules.FieldOfView
	inferVoid := func(center arena.Coords) {
		for r := center.Row - fov; r <= center.Row+fov; r++ {
			for col := center.Col - 2*fov; col <= center.Col+2*fov; col++ {
				c := arena.Coords{Row: r, Col: col}
				if (r+col)&1 != (center.Row+center.Col)&1 || c.Distance(center) > fov {
					continue
				}
				if i := Idx(c); i >= 0 && w.cells[i] == Unknown && w.visible[i] != mark {
					w.cells[i] = Void
				}
			}
		}
	}
	for _, b := range w.Bees {
		inferVoid(b.Coords)
	}
	for _, h := range w.Hives {
		inferVoid(h)
	}
	for _, wl := range w.Walls {
		inferVoid(wl)
	}
	if !w.hasStart && len(w.Hives) > 0 {
		w.StartHive, w.hasStart = w.Hives[0], true
	}
	w.inferSymmetry()
	w.computeBlocked()
}

// computeBlocked marks the cells that cannot be walked through as far as we
// know: not walkable terrain (or unknown), a hive, or a wall last seen there
func (w *World) computeBlocked() {
	for i, cell := range w.cells {
		w.blocked[i] = !cell.Walkable() || (w.entities[i] != nil && w.entities[i].Type != arena.BEE)
	}
	for c := range w.EnemyHives {
		if i := Idx(c); i >= 0 {
			w.blocked[i] = true
		}
	}
	for c := range w.walls {
		if i := Idx(c); i >= 0 {
			w.blocked[i] = true
		}
	}
}

func (w *World) CellAt(c arena.Coords) Cell {
	i := Idx(c)
	if i < 0 {
		return Void
	}
	return w.cells[i]
}

// EntityAt returns the entity visible at c this turn, if any
func (w *World) EntityAt(c arena.Coords) *arena.Entity {
	i := Idx(c)
	if i < 0 {
		return nil
	}
	return w.entities[i]
}

func (w *World) Visible(c arena.Coords) bool {
	i := Idx(c)
	return i >= 0 && w.visible[i] == uint32(w.Turn)+1
}

// StaticBlocked reports whether a cell can never be walked through as far as
// we know: not walkable terrain (or unknown), a hive, or a wall last seen there
func (w *World) StaticBlocked(i int) bool { return w.blocked[i] }

// Passable is the path-finding filter: known walkable cells without buildings
// (bees are ignored: they move)
func (w *World) Passable(i int) bool { return !w.StaticBlocked(i) }

// DistTo returns the distances to a target cell, through passable cells
// (cached for the turn)
func (w *World) DistTo(target arena.Coords) Distances {
	i := Idx(target)
	if d, ok := w.distCache[i]; ok {
		return d
	}
	d := BFSBlocked([]arena.Coords{target}, w.blocked)
	w.distCache[i] = d
	return d
}

// Stuck returns for how many turns in a row the bee at c could not move
// (as of the previous turn)
func (w *World) Stuck(c arena.Coords) int { return w.stuckPrev[c] }

// DistToAny returns the distances to the nearest of several cells (not cached)
func (w *World) DistToAny(targets []arena.Coords) Distances {
	return BFSBlocked(targets, w.blocked)
}

// DistOptimistic returns the distances to the nearest target, treating cells
// never seen (and not known to be outside the map) as walkable: for heading
// across unexplored ground
func (w *World) DistOptimistic(targets []arena.Coords) Distances {
	blocked := make([]bool, GridSize)
	for i := range blocked {
		blocked[i] = w.blocked[i] && w.cells[i] != Unknown
	}
	return BFSBlocked(targets, blocked)
}

// HiveAdjacent returns the walkable cells next to our hives, where bees
// deliver their flowers
func (w *World) HiveAdjacent() []arena.Coords {
	if w.hiveAdj != nil {
		return w.hiveAdj
	}
	seen := map[arena.Coords]bool{}
	for _, h := range w.Hives {
		for k := range 6 {
			c := Neighbour(h, k)
			if i := Idx(c); i >= 0 && !seen[c] && !w.StaticBlocked(i) {
				seen[c] = true
				w.hiveAdj = append(w.hiveAdj, c)
			}
		}
	}
	slices.SortFunc(w.hiveAdj, CompareCoords)
	if w.hiveAdj == nil {
		w.hiveAdj = []arena.Coords{}
	}
	return w.hiveAdj
}

// AdjacentToOwnHive reports whether a bee at c can deliver
func (w *World) AdjacentToOwnHive(c arena.Coords) bool {
	for k := range 6 {
		if e := w.EntityAt(Neighbour(c, k)); e != nil && e.Type == arena.HIVE && e.Player == w.Player {
			return true
		}
	}
	return false
}

// Frontier returns the known walkable cells next to unknown ones: where to go
// to explore
func (w *World) Frontier() []arena.Coords {
	if w.frontier != nil {
		return w.frontier
	}
	w.frontier = []arena.Coords{}
	for i, cell := range w.cells {
		if !cell.Walkable() {
			continue
		}
		c := At(i)
		for k := range 6 {
			if j := Idx(Neighbour(c, k)); j >= 0 && w.cells[j] == Unknown {
				w.frontier = append(w.frontier, c)
				break
			}
		}
	}
	return w.frontier
}

// FieldList returns the known fields, in a fixed order
func (w *World) FieldList() []*FieldInfo {
	list := make([]*FieldInfo, 0, len(w.Fields))
	for _, c := range SortedCoords(w.Fields) {
		list = append(list, w.Fields[c])
	}
	return list
}

// Foragable reports whether a bee could stand on the field (no building on it)
func (w *World) Foragable(f *FieldInfo) bool {
	return !w.StaticBlocked(Idx(f.Coords))
}
