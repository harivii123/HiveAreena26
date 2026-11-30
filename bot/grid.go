package bot

import "github.com/hivehelsinki/hive-arena/arena"

// The grid indexes coordinates densely, for fast path finding. Random maps
// have a radius of at most 14: rows 0..28, columns 0..56. Coordinates
// outside the grid are treated as outside the map.
const (
	gridRows = 32
	gridCols = 64
	GridSize = gridRows * gridCols
)

// Idx returns the grid index of coordinates, or -1 outside the grid
func Idx(c arena.Coords) int {
	if c.Row < 0 || c.Col < 0 || c.Row >= gridRows || c.Col >= gridCols {
		return -1
	}
	return c.Row*gridCols + c.Col
}

// At returns the coordinates of a grid index
func At(i int) arena.Coords { return arena.Coords{Row: i / gridCols, Col: i % gridCols} }

// Dirs are the six directions, in the order of the engine's neighbour list
var Dirs = [6]arena.Direction{arena.E, arena.NE, arena.NW, arena.W, arena.SW, arena.SE}

var dirOffsets = [6]arena.Coords{{Row: 0, Col: 2}, {Row: -1, Col: 1}, {Row: -1, Col: -1}, {Row: 0, Col: -2}, {Row: 1, Col: -1}, {Row: 1, Col: 1}}

// Neighbour returns the neighbour of c in the k-th direction of Dirs
func Neighbour(c arena.Coords, k int) arena.Coords {
	return arena.Coords{Row: c.Row + dirOffsets[k].Row, Col: c.Col + dirOffsets[k].Col}
}

// DirTo returns the direction from a cell to an adjacent one
func DirTo(from, to arena.Coords) (arena.Direction, bool) {
	for k, o := range dirOffsets {
		if from.Row+o.Row == to.Row && from.Col+o.Col == to.Col {
			return Dirs[k], true
		}
	}
	return "", false
}

// Distances is a breadth-first distance field over the grid (-1: unreached)
type Distances []int16

func (d Distances) At(c arena.Coords) int {
	i := Idx(c)
	if i < 0 {
		return -1
	}
	return int(d[i])
}

// BFSBlocked computes the distances from the sources (always at distance 0)
// through the cells that are not blocked
func BFSBlocked(sources []arena.Coords, blocked []bool) Distances {
	dist := make(Distances, GridSize)
	for i := range dist {
		dist[i] = -1
	}
	queue := make([]int32, 0, 512)
	for _, s := range sources {
		if i := Idx(s); i >= 0 && dist[i] < 0 {
			dist[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for head := 0; head < len(queue); head++ {
		i := int(queue[head])
		row, col := i/gridCols, i%gridCols
		next := dist[i] + 1
		for k := range 6 {
			r, c := row+dirOffsets[k].Row, col+dirOffsets[k].Col
			if r < 0 || c < 0 || r >= gridRows || c >= gridCols {
				continue
			}
			j := r*gridCols + c
			if dist[j] >= 0 || blocked[j] {
				continue
			}
			dist[j] = next
			queue = append(queue, int32(j))
		}
	}
	return dist
}

// BFS computes the distances from the sources (always at distance 0) through
// the cells for which pass is true
func BFS(sources []arena.Coords, pass func(i int) bool) Distances {
	dist := make(Distances, GridSize)
	for i := range dist {
		dist[i] = -1
	}
	queue := make([]int32, 0, 1024)
	for _, s := range sources {
		if i := Idx(s); i >= 0 && dist[i] < 0 {
			dist[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for head := 0; head < len(queue); head++ {
		i := int(queue[head])
		c := At(i)
		for k := range 6 {
			j := Idx(Neighbour(c, k))
			if j < 0 || dist[j] >= 0 || !pass(j) {
				continue
			}
			dist[j] = dist[i] + 1
			queue = append(queue, int32(j))
		}
	}
	return dist
}
