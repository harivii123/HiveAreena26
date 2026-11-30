package sim

import "github.com/hivehelsinki/hive-arena/arena"

// GameResult is one line of results.jsonl
type GameResult struct {
	Index       int            `json:"index"`
	ID          string         `json:"id"`
	Players     int            `json:"players"`
	MapSeed     int64          `json:"mapSeed"`
	GameSeed    int64          `json:"gameSeed"`
	Map         MapInfo        `json:"map"`
	Turns       uint           `json:"turns"`
	Winners     []int          `json:"winners"`
	DurationMs  float64        `json:"durationMs"`
	FlowersLeft uint           `json:"flowersLeft"` // on the map at the end
	DeadFields  int            `json:"deadFields"`  // fields emptied (they never regrow)
	Seats       []PlayerResult `json:"seats"`
	Error       string         `json:"error,omitempty"` // the game could not be played
}

type MapInfo struct {
	Radius int `json:"radius"`
	Cells  int `json:"cells"`
	Fields int `json:"fields"`
	Rocks  int `json:"rocks"`
}

// PlayerResult is one seat of a game
type PlayerResult struct {
	Seat     int    `json:"seat"`
	Label    string `json:"label"`
	Strategy string `json:"strategy"`
	Hash     string `json:"hash"`

	Flowers uint `json:"flowers"`
	// Rank by flowers (the engine's: tied players share it); Place as the
	// ladder counts it: failed bots (crashed, timed out) are all last
	Rank   int    `json:"rank"`
	Place  int    `json:"place"`
	Tied   int    `json:"tied"`   // bots sharing that place, itself included
	Status string `json:"status"` // finished, crashed, timeout
	Error  string `json:"error,omitempty"`

	Spent     uint `json:"spent"`     // flowers spent on bees, hives, walls
	Delivered uint `json:"delivered"` // flowers brought to hives
	Pickups   int  `json:"pickups"`   // flowers taken from fields
	Bees      int  `json:"bees"`      // at the end
	Hives     int  `json:"hives"`
	Walls     int  `json:"walls"`
	MaxBees   int  `json:"maxBees"`

	Think    ThinkStats     `json:"think"`
	Rejected int            `json:"rejected"` // turns whose orders went over the cap (the server answers 400)
	Orders   map[string]int `json:"orders"`   // "TYPE/STATUS" -> count
	Timeline []Sample       `json:"timeline"`
	Bot      map[string]any `json:"bot,omitempty"` // the bot's own summary
}

type ThinkStats struct {
	TotalMs float64 `json:"totalMs"`
	MeanMs  float64 `json:"meanMs"`
	MaxMs   float64 `json:"maxMs"`
	Late    int     `json:"late"` // turns over the 2 s timeout (orders lost)
	Turns   int     `json:"turns"`
}

// Sample is a player's state at a turn
type Sample struct {
	Turn     uint `json:"t"`
	Flowers  uint `json:"f"`
	Spent    uint `json:"s"`
	Bees     int  `json:"b"`
	Hives    int  `json:"h"`
	Walls    int  `json:"w"`
	Carrying int  `json:"c"`
}

func countUnits(gs *arena.GameState, player int) (bees, hives, walls, carrying int) {
	for _, h := range gs.Hexes {
		e := h.Entity
		if e == nil || e.Player != player {
			continue
		}
		switch e.Type {
		case arena.BEE:
			bees++
			if e.HasFlower {
				carrying++
			}
		case arena.HIVE:
			hives++
		case arena.WALL:
			walls++
		}
	}
	return
}

// places computes the ladder's places: by flowers, failed bots all last
func places(flowers []uint, failed []bool) (place, tied []int) {
	better := func(a, b int) bool {
		if failed[a] != failed[b] {
			return !failed[a]
		}
		if failed[a] {
			return false
		}
		return flowers[a] > flowers[b]
	}
	place = make([]int, len(flowers))
	tied = make([]int, len(flowers))
	for i := range flowers {
		place[i] = 1
		for j := range flowers {
			if better(j, i) {
				place[i]++
			} else if !better(i, j) {
				tied[i]++
			}
		}
	}
	return
}
