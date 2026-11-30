// Package baseline holds generic reference opponents, for testing the tools:
// "random" (the official template: bees move at random) and "greedy" (the
// obvious forager: nearest field, nearest hive, spawn whenever possible).
package baseline

import (
	"encoding/json"
	"math/rand"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

func init() {
	bot.Register(bot.Strategy{Name: "random", Doc: "the official template: every bee moves at random", New: newRandom})
	bot.Register(bot.Strategy{Name: "greedy", Doc: "naive forager: nearest field, nearest hive, spawns whenever it can", New: newGreedy})
}

// --- random -----------------------------------------------------------------

type RandomParams struct{}

type randomBot struct {
	rng *rand.Rand
	w   *bot.World
}

func newRandom(raw json.RawMessage, env bot.Env) (bot.Bot, any, error) {
	var p RandomParams
	if err := bot.DecodeParams(raw, &p); err != nil {
		return nil, nil, err
	}
	return &randomBot{rng: rand.New(rand.NewSource(env.Seed)), w: bot.NewWorld()}, p, nil
}

func (b *randomBot) Think(view *arena.GameState, player int) []arena.Order {
	b.w.Update(view, player)
	var orders []arena.Order
	for _, bee := range b.w.Bees {
		orders = append(orders, arena.Order{Type: arena.MOVE, Coords: bee.Coords, Direction: bot.Dirs[b.rng.Intn(6)]})
	}
	return orders
}

// --- greedy -----------------------------------------------------------------

type GreedyParams struct {
	// Stop spawning at this many bees (0: no limit)
	MaxBees int `json:"maxBees"`
}

type greedyBot struct {
	p     GreedyParams
	rng   *rand.Rand
	log   bot.Logger
	w     *bot.World
	stats map[string]int
}

func newGreedy(raw json.RawMessage, env bot.Env) (bot.Bot, any, error) {
	p := GreedyParams{MaxBees: 0}
	if err := bot.DecodeParams(raw, &p); err != nil {
		return nil, nil, err
	}
	return &greedyBot{p: p, rng: rand.New(rand.NewSource(env.Seed)), log: env.Log, w: bot.NewWorld(), stats: map[string]int{}}, p, nil
}

func (b *greedyBot) Summary() map[string]any {
	out := map[string]any{}
	for k, v := range b.stats {
		out[k] = v
	}
	return out
}

func (b *greedyBot) Think(view *arena.GameState, player int) []arena.Order {
	w := b.w
	w.Update(view, player)
	p := bot.NewPlanner(w, b.rng)

	toHive := w.DistToAny(w.HiveAdjacent())
	var idle []bot.Unit
	for _, bee := range w.Bees {
		switch {
		case bee.HasFlower && w.AdjacentToOwnHive(bee.Coords):
			p.Act(arena.Order{Type: arena.FORAGE, Coords: bee.Coords}, bot.PrioDeliver)
			b.stats["deliver"]++
		case bee.HasFlower:
			p.Move(bee.Coords, toHive, bot.PrioMove)
		case w.CellAt(bee.Coords) == bot.Field && view.Hexes[bee.Coords].Resources > 0:
			p.Act(arena.Order{Type: arena.FORAGE, Coords: bee.Coords}, bot.PrioForage)
			b.stats["pickup"]++
		default:
			idle = append(idle, bee)
		}
	}

	// Idle bees: the nearest free fields with flowers, greedily
	type pair struct {
		bee   bot.Unit
		field arena.Coords
		dist  int
	}
	var pairs []pair
	fieldList := w.FieldList()
	for _, bee := range idle {
		d := w.DistTo(bee.Coords) // distances are symmetric
		for _, f := range fieldList {
			if f.Resources == 0 || !w.Foragable(f) {
				continue
			}
			if dd := d.At(f.Coords); dd > 0 {
				pairs = append(pairs, pair{bee, f.Coords, dd})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, c pair) int { return a.dist - c.dist })
	busyBee, busyField := map[arena.Coords]bool{}, map[arena.Coords]bool{}
	for _, bee := range w.Bees {
		if p.Has(bee.Coords) && w.CellAt(bee.Coords) == bot.Field {
			busyField[bee.Coords] = true
		}
	}
	for _, pr := range pairs {
		if busyBee[pr.bee.Coords] || busyField[pr.field] {
			continue
		}
		busyBee[pr.bee.Coords], busyField[pr.field] = true, true
		p.MoveTo(pr.bee.Coords, pr.field, bot.PrioMove)
	}

	// The others explore: the nearest frontier cell not taken by another explorer
	frontier := w.Frontier()
	taken := map[arena.Coords]bool{}
	for _, bee := range idle {
		if busyBee[bee.Coords] {
			continue
		}
		d := w.DistTo(bee.Coords)
		best, bestDist := arena.Coords{}, -1
		for _, f := range frontier {
			if dd := d.At(f); dd > 0 && !taken[f] && (bestDist < 0 || dd < bestDist) {
				best, bestDist = f, dd
			}
		}
		if bestDist > 0 {
			taken[best] = true
			p.MoveTo(bee.Coords, best, bot.PrioMove)
			b.stats["explore"]++
		} else {
			b.stats["idle"]++
		}
	}

	// Spawn whenever possible, towards the fields
	if len(w.Hives) > 0 && (b.p.MaxBees == 0 || len(w.Bees) < b.p.MaxBees) {
		var fields []arena.Coords
		for _, f := range w.FieldList() {
			if f.Resources > 0 {
				fields = append(fields, f.Coords)
			}
		}
		prefer := w.DistToAny(fields)
		budget := w.Resources
		for _, h := range w.Hives {
			if budget < w.Rules.BeeCost {
				break
			}
			budget -= w.Rules.BeeCost
			p.Spawn(h, prefer, bot.PrioSpawn)
			b.stats["spawn"]++
		}
	}

	if w.Turn%100 == 0 {
		b.log.Event(w.Turn, "status", map[string]any{"bees": len(w.Bees), "hives": len(w.Hives), "flowers": w.Resources, "knownFields": len(w.Fields)})
	}
	return p.Orders()
}
