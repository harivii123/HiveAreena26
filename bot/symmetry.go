package bot

import (
	"github.com/hivehelsinki/hive-arena/arena"
)

// Random maps are hexagons, exactly symmetric under rotations (2, 3, 6
// players) or two mirrors (4 players) about their centre (see
// arena/mapgen.go). Once the radius is known (from the edge, which is in
// sight of the starting hive), every cell seen tells the terrain of all its
// images, and the starting hive gives every base.

type cube struct{ x, y, z int }

func abs(x int) int { return max(x, -x) }

func (c cube) dist() int { return max(abs(c.x), abs(c.y), abs(c.z)) }

func rotate60(c cube) cube { return cube{-c.z, -c.x, -c.y} }

// symmetries returns the transformations of a random map for n players
// (the same as arena/mapgen.go), the identity first; nil if there are none
func symmetries(n int) []func(cube) cube {
	switch n {
	case 1, 2, 3, 6:
		var result []func(cube) cube
		for i := range n {
			turns := i * 6 / n
			result = append(result, func(c cube) cube {
				for range turns {
					c = rotate60(c)
				}
				return c
			})
		}
		return result
	case 4:
		return []func(cube) cube{
			func(c cube) cube { return c },
			func(c cube) cube { return cube{c.x, c.z, c.y} },
			func(c cube) cube { return cube{-c.x, -c.y, -c.z} },
			func(c cube) cube { return cube{-c.x, -c.z, -c.y} },
		}
	}
	return nil
}

func toCube(c arena.Coords, radius int) cube {
	z := c.Row - radius
	x := (c.Col - z - 2*radius - radius%2) / 2
	return cube{x, -x - z, z}
}

func fromCube(c cube, radius int) arena.Coords {
	return arena.Coords{Row: c.z + radius, Col: 2*c.x + c.z + 2*radius + radius%2}
}

// inferSymmetry finds the radius of the map if it is not known yet, then
// copies every known cell to its images. Called at the end of Update.
func (w *World) inferSymmetry() {
	if w.symDone {
		return
	}
	if w.Radius == 0 {
		if !w.findRadius() {
			return
		}
	}
	changed := false
	for i, cell := range w.cells {
		if cell == Unknown || cell == Void || w.symCopied[i] {
			continue
		}
		w.symCopied[i] = true
		c := toCube(At(i), w.Radius)
		for _, s := range w.syms[1:] {
			j := Idx(fromCube(s(c), w.Radius))
			if j < 0 || w.cells[j] != Unknown {
				continue
			}
			w.cells[j] = cell
			w.symCopied[j] = true
			w.Inferred[j] = true
			changed = true
			if cell == Field {
				p := At(j)
				if _, ok := w.Fields[p]; !ok {
					w.Fields[p] = &FieldInfo{Coords: p, Resources: w.Rules.FieldFlowers, Seen: 0, Inferred: true}
				}
			}
		}
	}
	if changed {
		w.frontier = nil
	}
}

// findRadius tries every radius the generator can draw for this number of
// players, and keeps it if exactly one fits what was seen
func (w *World) findRadius() bool {
	settings := arena.DefaultMapSettings()
	base, ok := settings.Radius[w.NumPlayers]
	syms := symmetries(w.NumPlayers)
	if !ok || syms == nil || !w.hasStart {
		w.symDone = true // not a random map we know: no inference
		return false
	}
	var fits []int
	for r := base; r <= base+settings.ExtraRadius; r++ {
		if w.radiusFits(r, syms) {
			fits = append(fits, r)
		}
	}
	w.RadiusCandidates = fits
	if len(fits) == 0 {
		w.symDone = true // nothing fits: not a generated map
		return false
	}
	if len(fits) > 1 {
		return false // ambiguous: wait for more information
	}
	found := fits[0]
	w.Radius, w.syms = found, syms
	w.Center = fromCube(cube{}, found)
	// Everything beyond the radius is outside the map
	for i := range w.cells {
		if w.cells[i] == Unknown && (At(i).Row+At(i).Col)%2 == (w.Center.Row+w.Center.Col)%2 && toCube(At(i), found).dist() > found {
			w.cells[i] = Void
		}
	}
	// Every base is an image of ours
	start := toCube(w.StartHive, found)
	for _, s := range syms {
		b := fromCube(s(start), found)
		w.Bases = append(w.Bases, b)
		if b != w.StartHive {
			w.EnemyBases = append(w.EnemyBases, b)
			if _, seen := w.EnemyHives[b]; !seen {
				w.EnemyHives[b] = -1
			}
		}
	}
	return true
}

// PossibleEnemyBases returns the enemy bases if the radius is known, else
// the enemy bases of every radius still possible (neighbouring radii put
// them about 2 cells apart)
func (w *World) PossibleEnemyBases() []arena.Coords {
	if w.Radius > 0 {
		return w.EnemyBases
	}
	syms := symmetries(w.NumPlayers)
	var out []arena.Coords
	for _, r := range w.RadiusCandidates {
		start := toCube(w.StartHive, r)
		for _, s := range syms[1:] {
			out = append(out, fromCube(s(start), r))
		}
	}
	return out
}

func (w *World) radiusFits(r int, syms []func(cube) cube) bool {
	center := fromCube(cube{}, r)
	parity := (center.Row + center.Col) % 2
	if d := toCube(w.StartHive, r).dist(); d < r-3 || d > r-1 {
		return false
	}
	// Every cell of this hexagon in sight of one of our entities must be in
	// the view (this also covers the edge where coordinates are negative)
	fov := w.Rules.FieldOfView
	var own []arena.Coords
	for _, b := range w.Bees {
		own = append(own, b.Coords)
	}
	own = append(append(own, w.Hives...), w.Walls...)
	for _, o := range own {
		for row := o.Row - fov; row <= o.Row+fov; row++ {
			for col := o.Col - 2*fov; col <= o.Col+2*fov; col++ {
				p := arena.Coords{Row: row, Col: col}
				if (row+col)&1 != parity || p.Distance(o) > fov {
					continue
				}
				if toCube(p, r).dist() <= r && !w.Visible(p) {
					return false
				}
			}
		}
	}
	for i, cell := range w.cells {
		if cell == Unknown {
			continue
		}
		p := At(i)
		if (p.Row+p.Col)%2 != parity {
			continue
		}
		c := toCube(p, r)
		inside := c.dist() <= r
		if cell == Void {
			if inside {
				return false
			}
			continue
		}
		if !inside {
			return false
		}
		for _, s := range syms[1:] {
			j := Idx(fromCube(s(c), r))
			if j < 0 {
				return false
			}
			if other := w.cells[j]; other != Unknown && other != cell {
				return false
			}
		}
	}
	return true
}
