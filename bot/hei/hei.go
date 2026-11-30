// Package hei is our bot.
package hei

import (
	"encoding/json"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

func init() {
	bot.Register(bot.Strategy{Name: "hei", Doc: "our bot (HEI-BOT)", New: New})
}

type Params struct {
	EconomyParams
	SealBees  int  `json:"sealBees"`  // bees building walls
	SealStart int  `json:"sealStart"` // turn sealing starts
	SealStop  int  `json:"sealStop"`  // turn sealing stops
	Reserve   int  `json:"reserve"`   // flowers kept for the economy before spending on walls
	Park      bool `json:"park"`      // without flowers, stand on a cell next to the enemy hive instead
	// Seal only in games with at most this many players (0: always)
	MaxPlayers int `json:"maxPlayers"`
}

func Defaults() Params {
	e := EconomyDefaults()
	e.Expand = true
	e.SealedUnseal = true
	e.UnsealMaxPlayer = 2
	return Params{EconomyParams: e, SealBees: 1, SealStart: 0, SealStop: 1000, Reserve: 0, Park: true, MaxPlayers: 2}
}

type Hei struct {
	P Params
	F *Forager
}

func New(raw json.RawMessage, env bot.Env) (bot.Bot, any, error) {
	p := Defaults()
	if err := bot.DecodeParams(raw, &p); err != nil {
		return nil, nil, err
	}
	return &Hei{P: p, F: NewWith(p.EconomyParams, env)}, p, nil
}

func (s *Hei) Summary() map[string]any { return s.F.Summary() }

// Targets returns the enemy hives we know the position of, nearest first
func Targets(w *bot.World) []arena.Coords {
	out := bot.SortedCoords(w.EnemyHives)
	slices.SortStableFunc(out, func(a, b arena.Coords) int {
		return a.Distance(w.StartHive) - b.Distance(w.StartHive)
	})
	return out
}

func (s *Hei) Think(view *arena.GameState, player int) []arena.Order {
	f := s.F
	w := f.W
	w.Update(view, player)
	p := bot.NewPlanner(w, f.Rng())
	turn := int(w.Turn)

	f.ExtraBees = 0
	// Our bees already standing next to an enemy hive block it for good: they stay
	for _, h := range Targets(w) {
		for k := range 6 {
			c := bot.Neighbour(h, k)
			if e := w.EntityAt(c); e != nil && e.Type == arena.BEE && e.Player == w.Player && !p.Has(c) {
				p.Stay(c)
				f.ExtraBees++
			}
		}
	}
	if turn >= s.P.SealStart && turn < s.P.SealStop && (s.P.MaxPlayers == 0 || w.NumPlayers <= s.P.MaxPlayers) {
		// Ring cells still open: walkable neighbours of enemy hives without a wall or one of our bees
		var open []arena.Coords
		openSet := map[arena.Coords]bool{}
		for _, h := range Targets(w) {
			if len(open) > 0 {
				break // one hive at a time, the nearest first
			}
			for k := range 6 {
				c := bot.Neighbour(h, k)
				if !w.CellAt(c).Walkable() {
					continue
				}
				if e := w.EntityAt(c); e != nil && (e.Type == arena.WALL || (e.Type == arena.BEE && e.Player == w.Player)) {
					continue
				}
				if !openSet[c] {
					openSet[c] = true
					open = append(open, c)
				}
			}
		}
		if len(open) > 0 {
			f.ExtraBees += s.P.SealBees
			// Build spots: cells next to an open ring cell (outside the ring)
			var spots []arena.Coords
			for _, c := range open {
				for k := range 6 {
					n := bot.Neighbour(c, k)
					if w.CellAt(n).Walkable() && !openSet[n] {
						spots = append(spots, n)
					}
				}
			}
			toSpots := w.DistToAny(spots)
			// The sealers: the empty bees closest to the ring
			bees := slices.Clone(w.Bees)
			slices.SortStableFunc(bees, func(a, b bot.Unit) int { return toSpots.At(a.Coords) - toSpots.At(b.Coords) })
			used := 0
			for _, bee := range bees {
				if used >= s.P.SealBees {
					break
				}
				if bee.HasFlower || toSpots.At(bee.Coords) < 0 || p.Has(bee.Coords) {
					continue
				}
				used++
				c := bee.Coords
				built := false
				for k := range 6 {
					n := bot.Neighbour(c, k)
					if openSet[n] && w.EntityAt(n) == nil {
						if int(w.Resources) >= s.P.Reserve+int(w.Rules.WallCost) {
							p.Act(arena.Order{Type: arena.BUILD_WALL, Coords: c, Direction: bot.Dirs[k]}, 15)
							built = true
						} else if s.P.Park {
							p.Move(c, w.DistTo(n), bot.PrioMove)
							built = true
						}
						break
					}
				}
				if built {
					continue
				}
				if toSpots.At(c) == 0 {
					p.Stay(c) // wait for an enemy bee to leave the ring
					continue
				}
				p.Move(c, toSpots, bot.PrioMove)
			}
		}
	}
	return f.Plan(p)
}
