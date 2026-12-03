package hei

import (
	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

// OpenDoors counts the cells next to our hives where a bee could deliver:
// walkable, without a wall or an enemy bee
func OpenDoors(w *bot.World) int {
	open := 0
	seen := map[arena.Coords]bool{}
	for _, h := range w.Hives {
		for k := range 6 {
			c := bot.Neighbour(h, k)
			if seen[c] || !w.CellAt(c).Walkable() {
				continue
			}
			seen[c] = true
			e := w.EntityAt(c)
			if e == nil || (e.Type == arena.BEE && e.Player == w.Player) {
				open++
			}
		}
	}
	return open
}

// planHive chooses where to build a new hive (expansion, or emergency when
// our hives are sealed), sends the nearest empty bee there, and builds
func (b *Forager) planHive(p *bot.Planner, toHive bot.Distances) {
	w, P := b.W, b.P
	turn := int(w.Turn)
	sealed := len(w.Hives) > 0 && OpenDoors(w) == 0
	if sealed {
		b.stats["sealedTurns"]++
	}
	emergency := P.Emergency && sealed
	expand := P.Expand && turn >= P.ExpandStart && turn < P.ExpandStop && len(w.Hives) < P.MaxHives
	if !emergency && !expand {
		b.site = nil
		return
	}
	// Re-choose the site now and then, or if it became unusable
	if b.site != nil {
		i := bot.Idx(*b.site)
		if i < 0 || w.StaticBlocked(i) || (w.EntityAt(*b.site) != nil && w.EntityAt(*b.site).Player != w.Player) || w.Turn-b.siteSince > 60 {
			b.site = nil
		}
	}
	if b.site == nil {
		if !emergency && P.ExpandSave && len(w.Bees) < P.ExpandAfterBees {
			return
		}
		if !emergency && P.BeesPerHive > 0 && float64(len(w.Bees)) < P.BeesPerHive*float64(len(w.Hives)) {
			return
		}
		site, gain := b.chooseSite(toHive, emergency)
		if site == nil || (!emergency && gain < P.ExpandMinGain) {
			return
		}
		if !emergency && !P.ExpandSave && int(w.Resources) < int(w.Rules.HiveCost)+P.ExpandReserve {
			return
		}
		b.site, b.siteSince = site, w.Turn
		b.log.Event(w.Turn, "hiveSite", map[string]any{"site": site.String(), "gain": gain, "emergency": emergency})
	}
	site := *b.site
	d := w.DistTo(site)
	best, bestDist := -1, -1
	for i, bee := range w.Bees {
		if bee.HasFlower || p.Has(bee.Coords) {
			continue
		}
		if dd := d.At(bee.Coords); dd >= 0 && (bestDist < 0 || dd < bestDist) {
			best, bestDist = i, dd
		}
	}
	if best < 0 {
		return
	}
	bee := w.Bees[best]
	if bestDist == 0 {
		if w.Resources >= w.Rules.HiveCost {
			p.Act(arena.Order{Type: arena.BUILD_HIVE, Coords: bee.Coords}, 12)
			b.stats["hiveBuilt"]++
			b.site = nil
		} else {
			p.Stay(bee.Coords)
		}
		return
	}
	p.Move(bee.Coords, d, bot.PrioMove)
}

// chooseSite scores the cells where a hive could stand. Expansion: the trip
// length it saves on the fields with flowers. Emergency: closeness to the
// fields, away from enemies.
func (b *Forager) chooseSite(toHive bot.Distances, emergency bool) (*arena.Coords, float64) {
	w := b.W
	type fv struct {
		c     arena.Coords
		value float64
		trip  int
	}
	var fields []fv
	for _, f := range w.FieldList() {
		est := Estimate(w, f)
		if est <= 0 || !w.Foragable(f) {
			continue
		}
		trip := toHive.At(f.Coords)
		if trip < 0 {
			trip = 30
		}
		fields = append(fields, fv{f.Coords, float64(est), trip})
	}
	if len(fields) == 0 {
		return nil, 0
	}
	var bees []arena.Coords
	for _, bee := range w.Bees {
		bees = append(bees, bee.Coords)
	}
	reach := w.DistToAny(bees)
	var best *arena.Coords
	bestScore := 0.0
	for i := range bot.GridSize {
		c := bot.At(i)
		cell := w.CellAt(c)
		onField := cell == bot.Field && b.P.SiteOnField && !emergency
		if (cell != bot.Empty && !onField) || w.StaticBlocked(i) || reach.At(c) < 0 {
			continue
		}
		if e := w.EntityAt(c); e != nil && !(e.Type == arena.BEE && e.Player == w.Player) {
			continue
		}
		// Room for doors, away from enemy hives and other hives of ours
		doors, nearEnemy := 0, false
		for k := range 6 {
			n := bot.Neighbour(c, k)
			if w.CellAt(n).Walkable() && !w.StaticBlocked(bot.Idx(n)) {
				doors++
			}
		}
		if doors < 3 {
			continue
		}
		for h := range w.EnemyHives {
			if h.Distance(c) <= 3 {
				nearEnemy = true
			}
		}
		if !nearEnemy && b.P.ExpandSafeRadius > 0 && !emergency {
			for e := range b.enemySeen {
				if e.Distance(c) <= b.P.ExpandSafeRadius {
					nearEnemy = true
					break
				}
			}
		}
		if !nearEnemy && b.P.ExpandSide > -99 && !emergency {
			dOur, dEnemy := 1<<20, 1<<20
			for _, h := range w.Hives {
				dOur = min(dOur, h.Distance(c))
			}
			for h := range w.EnemyHives {
				dEnemy = min(dEnemy, h.Distance(c))
			}
			nearEnemy = dOur > dEnemy+b.P.ExpandSide
		}
		if nearEnemy {
			continue
		}
		gap := 4
		if b.P.SiteGap > 0 {
			gap = b.P.SiteGap
		}
		tooClose := false
		for _, h := range w.Hives {
			if h.Distance(c) < gap {
				tooClose = true
			}
		}
		if tooClose && !emergency {
			continue
		}
		score := 0.0
		if !emergency && (onField || b.P.SiteAdj > 0) {
			for _, f := range fields {
				switch f.c.Distance(c) {
				case 0:
					score -= f.value // lost under the hive
				case 1:
					score += b.P.SiteAdj * f.value
				}
			}
		}
		if R := b.P.SiteCluster; R > 0 && !emergency {
			for _, f := range fields {
				d := f.c.Distance(c)
				if d > R || d == 0 {
					continue
				}
				served := false
				for _, h := range w.Hives {
					if h.Distance(f.c) <= R {
						served = true
						break
					}
				}
				if !served {
					score += f.value * float64(R+1-d) / float64(R)
				}
			}
			score -= b.P.SiteWalk * float64(reach.At(c))
			if best == nil || score > bestScore {
				cc := c
				best, bestScore = &cc, score
			}
			continue
		}
		for _, f := range fields {
			d := f.c.Distance(c)
			if emergency {
				score += f.value / float64(1+d)
			} else if gain := f.trip - (d - 1); gain > 0 && d <= 6 {
				score += float64(gain) * f.value / float64(w.Rules.FieldFlowers)
			}
		}
		if emergency {
			score -= 0.05 * float64(reach.At(c))
			for _, e := range w.Enemies {
				if e.Type == arena.BEE && e.Coords.Distance(c) <= 2 {
					score -= 1
				}
			}
		}
		if best == nil || score > bestScore {
			cc := c
			best, bestScore = &cc, score
		}
	}
	return best, bestScore
}
