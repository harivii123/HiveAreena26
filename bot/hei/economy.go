// Economy: fields, bees, deliveries, spawning.
package hei

import (
	"math"
	"math/rand"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

type EconomyParams struct {
	FieldFloor    int     `json:"fieldFloor"`    // flowers left on a field until StripTurn
	StripTurn     int     `json:"stripTurn"`     // from this turn, take every flower
	SpawnStopTurn int     `json:"spawnStopTurn"` // no spawns from this turn
	MinBees       int     `json:"minBees"`       // spawn up to this many whatever the fields
	MaxBees       int     `json:"maxBees"`       // never more
	BeesPerField  float64 `json:"beesPerField"`  // target bees per useful field
	// No spawn while the flowers estimated on the fields we forage are fewer than
	// this many per bee (counting the new one) (0: no limit)
	SpawnMinShare float64 `json:"spawnMinShare"`
	// SpawnPayback x > 0: spawn only while a new bee's expected extra harvest is at
	// least x bee costs
	SpawnPayback float64 `json:"spawnPayback"`
	// SpawnModel: with SpawnPayback, estimate the other players' harvest from how fast
	// the known flowers disappear (last 50 turns) compared with our own pickups
	SpawnModel bool `json:"spawnModel"`
	// Farms: fields within FarmRadius of one of our hives keep a floor of 1 (race
	// mode included, until StripTurn); from FarmFrom, idle bees stand on the
	// living farm fields (one bee each) so that nobody else can pick them
	FarmRadius int  `json:"farmRadius"`
	FarmGuard  bool `json:"farmGuard"`
	FarmFrom   int  `json:"farmFrom"`
	// Farm keepers: from FarmFrom, up to FarmKeepers bees stand for good on living
	// fields next to our hives: they pick down to the floor and deliver in place
	FarmKeepers  int     `json:"farmKeepers"`
	MaxFieldDist int     `json:"maxFieldDist"` // ignore fields farther than this from our hives
	MaxPerField  int     `json:"maxPerField"`  // bees heading to the same field
	ReturnWeight float64 `json:"returnWeight"` // cost = dist(bee, field) + w * dist(field, hive)
	FullBonus    float64 `json:"fullBonus"`    // cost bonus for untouched fields (they do not regrow)
	Explore      bool    `json:"explore"`      // idle bees explore unknown cells
	Retaliate    bool    `json:"retaliate"`    // empty bees attack adjacent enemy carriers
	Unseal       bool    `json:"unseal"`       // attack walls next to our hives
	ReserveEnd   int     `json:"reserveEnd"`   // turns kept to come back before the end

	// Extra hives (hives.go)
	Expand        bool    `json:"expand"`        // build hives near distant fields
	MaxHives      int     `json:"maxHives"`      // at most this many hives (expansion)
	ExpandStart   int     `json:"expandStart"`   // expansion window
	ExpandStop    int     `json:"expandStop"`    //
	ExpandReserve int     `json:"expandReserve"` // flowers kept besides the hive's cost
	ExpandMinGain float64 `json:"expandMinGain"` // minimum trip savings of a site
	Emergency     bool    `json:"emergency"`     // build a new hive when ours are sealed
	HiveReserve   int     `json:"hiveReserve"`   // flowers not spent on bees from ReserveFrom (to afford a hive)
	ReserveFrom   int     `json:"reserveFrom"`   //

	// v0.2 knobs (0 / false: off)
	ContestedMemory int  `json:"contestedMemory"`  // a field an enemy bee came near is taken fully for this many turns
	GuardRadius     int  `json:"guardRadius"`      // empty bees attack enemy bees adjacent to them within this distance of our hives
	SealedUnseal    bool `json:"sealedUnseal"`     // when every door is blocked, all bees go and attack the walls
	UnsealMaxPlayer int  `json:"unsealMaxPlayers"` // ... only in games with at most this many players (0: all)
	// DoorFutile N > 0: an empty bee next to our hive that can step away skips the walls
	// rebuilt at least N times within 10 turns of disappearing
	DoorFutile int `json:"doorFutile"`

	// v0.3 knobs
	ExpandSave      bool `json:"expandSave"`      // choose the site first, then save for the hive (no spawning meanwhile)
	ExpandAfterBees int  `json:"expandAfterBees"` // ... once we have at least this many bees

	// Combat knobs
	SafeCarry  bool `json:"safeCarry"`  // carriers route around cells next to enemy bees
	Escort     bool `json:"escort"`     // empty bees stun enemies threatening our carriers
	HuntRadius int  `json:"huntRadius"` // idle bees chase enemy carriers this close (0: off)
	Evade      bool `json:"evade"`      // a carrier next to an enemy bee moves first (attacks aim at cells)
	// CarryDetour N > 0: a carrier takes the safe way home only when it is at most
	// N steps longer than the direct one (else, or with no safe way, the direct one)
	CarryDetour int `json:"carryDetour"`
	// ClearRing N > 0: idle bees next to our hives move to cells N steps from
	// them (no field with flowers) instead of waiting there
	ClearRing int `json:"clearRing"`
	// EagerSidestep: empty bees with no step step aside at once (planner option)
	EagerSidestep bool `json:"eagerSidestep"`
	EagerCarriers bool `json:"eagerCarriers"` // ... and carriers, sideways only
	MovesFirst    bool `json:"movesFirst"`    // all moves before attacks and pickups (dodges stuns)

	// Territory: harvest only fields at most this much farther from our hives than
	// from the nearest enemy hive (-99: off), and never within EnemyHiveAvoid of one
	Territory      int `json:"territory"`
	EnemyHiveAvoid int `json:"enemyHiveAvoid"`

	// Safe expansion: skip hive sites with an enemy bee seen within this radius
	// in the last ExpandSafeMemory turns (0: off)
	ExpandSafeRadius int `json:"expandSafeRadius"`
	ExpandSafeMemory int `json:"expandSafeMemory"`
	// Own-side expansion: a hive site must be at most this much farther from
	// our nearest hive than from the nearest enemy hive (-99: off)
	ExpandSide int `json:"expandSide"`

	// Race mode: once we have seen RaceDeadFields fields emptied by rivals (we
	// never empty one before StripTurn), take every flower (no floor) and
	// allow RaceMaxBees bees (0: unchanged). 0: off
	RaceDeadFields int `json:"raceDeadFields"`
	RaceMaxBees    int `json:"raceMaxBees"`
	// Race mode only on contested fields: when > 0, racing takes every flower
	// only on fields an enemy bee came near in the last RaceContested turns
	// (the other fields keep the floor)
	RaceContested int `json:"raceContested"`
	// Balanced growth: start saving for the next expansion hive only once we
	// have at least BeesPerHive bees per hive (0: off)
	BeesPerHive float64 `json:"beesPerHive"`
	// Cluster sites: score a hive site by the flowers on fields within
	// SiteCluster of it (nearer ones count more; fields already within
	// SiteCluster of one of our hives do not count), minus SiteWalk per step
	// the builder walks (0: trip-savings scoring)
	SiteCluster int     `json:"siteCluster"`
	SiteWalk    float64 `json:"siteWalk"`
	// SiteOnField: a hive may also be built on a field cell (its flowers are lost:
	// they count against the site)
	SiteOnField bool `json:"siteOnField"`
	// SiteAdj: extra weight of the flowers on fields next to a site, on top of
	// the scoring above
	SiteAdj float64 `json:"siteAdj"`
	// SiteGap: minimum distance between two of our hives (0: 4)
	SiteGap int `json:"siteGap"`
}

func EconomyDefaults() EconomyParams {
	return EconomyParams{
		FieldFloor: 1, StripTurn: 960, SpawnStopTurn: 750, MinBees: 6, MaxBees: 30, BeesPerField: 0.7,
		MaxFieldDist: 14, MaxPerField: 2, ReturnWeight: 1, FullBonus: 3, Explore: true, Retaliate: true,
		Unseal: true, ReserveEnd: 2,
		Expand: false, MaxHives: 3, ExpandStart: 50, ExpandStop: 600, ExpandReserve: 6, ExpandMinGain: 30,
		Emergency: true, HiveReserve: 0, ReserveFrom: 0,
		Territory: -99, EnemyHiveAvoid: 0, ExpandSide: -99,
	}
}

type Forager struct {
	P EconomyParams
	// ExtraBees: bees used by a composite strategy, added to the spawn target
	ExtraBees int
	rng       *rand.Rand
	log       bot.Logger
	W         *bot.World
	stats     map[string]float64
	poolHist  []int                 // flowers estimated on the known fields, per turn (SpawnModel)
	pickHist  []float64             // our pickups so far, per turn (SpawnModel)
	prevSeal  map[arena.Coords]bool // walls next to our hives last turn (DoorFutile)
	sealGone  map[arena.Coords]uint // cell -> turn such a wall disappeared
	sealAgain map[arena.Coords]int  // cell -> times a wall reappeared there soon after
	site      *arena.Coords         // where the next hive is being built
	siteSince uint
	contested map[arena.Coords]uint // field -> last turn an enemy bee was seen next to it
	enemySeen map[arena.Coords]uint // cell -> last turn an enemy bee was seen there
	racing    bool
	keptFarms map[arena.Coords]bool // fields our farm keepers hold
}

func NewWith(p EconomyParams, env bot.Env) *Forager {
	log := env.Log
	if log == nil {
		log = bot.NopLogger{}
	}
	return &Forager{P: p, rng: rand.New(rand.NewSource(env.Seed)), log: log, W: bot.NewWorld(), stats: map[string]float64{}, contested: map[arena.Coords]uint{}}
}

// Rng is the bot's random generator (for composite strategies)
func (b *Forager) Rng() *rand.Rand { return b.rng }

func (b *Forager) Summary() map[string]any {
	out := map[string]any{}
	for k, v := range b.stats {
		out[k] = v
	}
	out["radiusKnownTurn"] = b.stats["radiusKnownTurn"]
	return out
}

// Estimate is the expected number of flowers on a field now: exact when
// visible, else the last value seen plus the regrowth since
func Estimate(w *bot.World, f *bot.FieldInfo) int {
	if w.Visible(f.Coords) || f.Resources == 0 {
		return int(f.Resources)
	}
	interval := int(w.Rules.RegrowInterval)
	if interval == 0 {
		return int(f.Resources)
	}
	ticks := int(w.Turn)/interval - int(f.Seen)/interval
	return min(int(w.Rules.FieldFlowers), int(f.Resources)+ticks)
}

func (b *Forager) Think(view *arena.GameState, player int) []arena.Order {
	w := b.W
	w.Update(view, player)
	if w.Radius > 0 && b.stats["radiusKnownTurn"] == 0 {
		b.stats["radiusKnownTurn"] = float64(w.Turn) + 0.001
	}
	p := bot.NewPlanner(w, b.rng)
	return b.Plan(p)
}

// Plan fills the planner with this turn's orders (other strategies reuse it
// for the bees they do not use themselves)
func (b *Forager) Plan(p *bot.Planner) []arena.Order {
	w := b.W
	P := b.P
	p.EagerSidestep = P.EagerSidestep
	p.EagerCarriers = P.EagerCarriers
	turn := int(w.Turn)
	remaining := int(w.Rules.MaxTurns) - turn
	floor := P.FieldFloor
	if P.RaceDeadFields > 0 && !b.racing && turn < P.StripTurn {
		dead := 0
		for _, f := range w.Fields {
			if !f.Inferred && f.Resources == 0 {
				dead++
			}
		}
		if dead >= P.RaceDeadFields {
			b.racing = true
			b.stats["raceTurn"] = float64(turn)
			b.log.Event(w.Turn, "race", map[string]any{"deadFields": dead})
		}
	}
	if b.racing {
		if P.RaceContested <= 0 {
			floor = 0
		}
		if P.RaceMaxBees > 0 {
			P.MaxBees = P.RaceMaxBees
		}
	}
	if P.ExpandSafeRadius > 0 {
		if b.enemySeen == nil {
			b.enemySeen = map[arena.Coords]uint{}
		}
		for _, e := range w.Enemies {
			if e.Type == arena.BEE {
				b.enemySeen[e.Coords] = w.Turn
			}
		}
		for c, t := range b.enemySeen {
			if int(w.Turn-t) > P.ExpandSafeMemory {
				delete(b.enemySeen, c)
			}
		}
	}
	if P.MovesFirst {
		p.MovePrio = bot.PrioDeliver + 2
	}
	if turn >= P.StripTurn {
		floor = 0
	}

	hiveAdj := w.HiveAdjacent()
	toHive := w.DistToAny(hiveAdj)

	// Enemy bees next to each cell, for attacks
	enemyAt := map[arena.Coords]arena.Entity{}
	for _, e := range w.Enemies {
		enemyAt[e.Coords] = e.Entity
	}

	// Carriers: a way home that avoids cells next to enemy bees
	carryField := toHive
	if P.SafeCarry {
		danger := make([]bool, bot.GridSize)
		anyDanger := false
		for _, e := range w.Enemies {
			if e.Type != arena.BEE {
				continue
			}
			for k := -1; k < 6; k++ {
				c := e.Coords
				if k >= 0 {
					c = bot.Neighbour(e.Coords, k)
				}
				if i := bot.Idx(c); i >= 0 {
					danger[i] = true
					anyDanger = true
				}
			}
		}
		if anyDanger {
			blocked := make([]bool, bot.GridSize)
			for i := range blocked {
				blocked[i] = w.StaticBlocked(i) || danger[i]
			}
			carryField = bot.BFSBlocked(hiveAdj, blocked)
		}
	}

	// Escorts: enemy bees next to one of our carriers
	threats := map[arena.Coords]bool{}
	if P.Escort {
		for _, bee := range w.Bees {
			if !bee.HasFlower {
				continue
			}
			for k := range 6 {
				n := bot.Neighbour(bee.Coords, k)
				if e, ok := enemyAt[n]; ok && e.Type == arena.BEE {
					threats[n] = true
				}
			}
		}
	}

	// Walls next to our hives (someone is sealing us)
	sealWalls := map[arena.Coords]bool{}
	if P.Unseal {
		for _, h := range w.Hives {
			for k := range 6 {
				c := bot.Neighbour(h, k)
				if e := w.EntityAt(c); e != nil && e.Type == arena.WALL {
					sealWalls[c] = true
				}
			}
		}
	}

	// Rebuilt walls: a wall next to our hive that reappears soon after it was destroyed
	if P.DoorFutile > 0 {
		if b.sealGone == nil {
			b.sealGone, b.sealAgain = map[arena.Coords]uint{}, map[arena.Coords]int{}
		}
		for c := range sealWalls {
			if !b.prevSeal[c] {
				if t, ok := b.sealGone[c]; ok && w.Turn-t <= 10 {
					b.sealAgain[c]++
				}
			}
		}
		for c := range b.prevSeal {
			if !sealWalls[c] && w.Visible(c) {
				b.sealGone[c] = w.Turn
			}
		}
		b.prevSeal = sealWalls
	}

	// Fields enemy bees come near: they will strip them, take everything
	if P.ContestedMemory > 0 || P.RaceContested > 0 {
		for _, e := range w.Enemies {
			if e.Type != arena.BEE {
				continue
			}
			if w.CellAt(e.Coords) == bot.Field {
				b.contested[e.Coords] = w.Turn
			}
			for k := range 6 {
				if n := bot.Neighbour(e.Coords, k); w.CellAt(n) == bot.Field {
					b.contested[n] = w.Turn
				}
			}
		}
	}
	isFarm := func(c arena.Coords) bool {
		if P.FarmRadius <= 0 || turn >= P.StripTurn {
			return false
		}
		for _, h := range w.Hives {
			if h.Distance(c) <= P.FarmRadius {
				return true
			}
		}
		return false
	}
	floorOf := func(c arena.Coords) int {
		if b.keptFarms[c] && turn < P.StripTurn {
			return max(floor, 1)
		}
		if isFarm(c) {
			return max(floor, 1)
		}
		if t, ok := b.contested[c]; ok && P.ContestedMemory > 0 && int(w.Turn-t) <= P.ContestedMemory {
			return 0
		}
		if t, ok := b.contested[c]; ok && b.racing && P.RaceContested > 0 && int(w.Turn-t) <= P.RaceContested {
			return 0
		}
		return floor
	}

	// Sealed: every door blocked by walls; the walls to break
	sealed := P.SealedUnseal && len(sealWalls) > 0 && OpenDoors(w) == 0 &&
		(P.UnsealMaxPlayer == 0 || w.NumPlayers <= P.UnsealMaxPlayer)
	var toWalls bot.Distances
	if sealed {
		var spots []arena.Coords
		for c := range sealWalls {
			for k := range 6 {
				n := bot.Neighbour(c, k)
				if i := bot.Idx(n); i >= 0 && !w.StaticBlocked(i) {
					spots = append(spots, n)
				}
			}
		}
		toWalls = w.DistToAny(spots)
	}

	// Fields: estimated flowers and how many we may still take
	type fieldState struct {
		f     *bot.FieldInfo
		est   int
		avail int
		trip  int // distance to the nearest hive door
	}
	fields := map[arena.Coords]*fieldState{}
	var fieldOrder []*fieldState
	for _, f := range w.FieldList() {
		if !w.Foragable(f) {
			continue
		}
		trip := toHive.At(f.Coords)
		if trip < 0 || trip > P.MaxFieldDist {
			continue
		}
		if P.Territory > -99 || P.EnemyHiveAvoid > 0 {
			dOur, dEnemy := 1<<20, 1<<20
			for _, h := range w.Hives {
				dOur = min(dOur, h.Distance(f.Coords))
			}
			for h := range w.EnemyHives {
				dEnemy = min(dEnemy, h.Distance(f.Coords))
			}
			if dEnemy <= P.EnemyHiveAvoid || (P.Territory > -99 && dOur > dEnemy+P.Territory) {
				continue
			}
		}
		est := Estimate(w, f)
		fs := &fieldState{f: f, est: est, avail: est - floorOf(f.Coords), trip: trip}
		fields[f.Coords] = fs
		fieldOrder = append(fieldOrder, fs)
	}

	b.planHive(p, toHive)

	// Farm keepers: hold living fields next to our hives
	if P.FarmKeepers > 0 && turn >= P.FarmFrom && turn < P.StripTurn {
		if b.keptFarms == nil {
			b.keptFarms = map[arena.Coords]bool{}
		}
		for c := range b.keptFarms {
			if fs := fields[c]; fs == nil || (fs.est == 0 && w.Visible(c)) {
				delete(b.keptFarms, c) // dead: nothing more to keep
			}
		}
		if len(b.keptFarms) < P.FarmKeepers {
			var cands []*fieldState
			for _, fs := range fieldOrder {
				if fs.est > 0 && !b.keptFarms[fs.f.Coords] && w.AdjacentToOwnHive(fs.f.Coords) {
					cands = append(cands, fs)
				}
			}
			slices.SortStableFunc(cands, func(x, y *fieldState) int { return y.est - x.est })
			for _, fs := range cands {
				if len(b.keptFarms) >= P.FarmKeepers {
					break
				}
				b.keptFarms[fs.f.Coords] = true
			}
		}
		used := map[arena.Coords]bool{}
		for _, c := range bot.SortedCoords(b.keptFarms) {
			e := w.EntityAt(c)
			if e != nil && e.Type == arena.BEE && e.Player == w.Player && !p.Has(c) {
				used[c] = true
				fs := fields[c]
				switch {
				case e.HasFlower && w.AdjacentToOwnHive(c):
					p.Act(arena.Order{Type: arena.FORAGE, Coords: c}, bot.PrioDeliver)
					b.stats["deliver"]++
				case !e.HasFlower && fs != nil && fs.est > max(floor, 1) && remaining > P.ReserveEnd:
					p.Act(arena.Order{Type: arena.FORAGE, Coords: c}, bot.PrioForage)
					fs.avail--
					b.stats["pickup"]++
				default:
					p.Stay(c)
					b.stats["farm"]++
				}
			}
		}
		// Send the nearest empty bee to each unheld farm
		for _, c := range bot.SortedCoords(b.keptFarms) {
			if used[c] || w.EntityAt(c) != nil {
				continue
			}
			d := w.DistTo(c)
			best, bestD := arena.Coords{}, -1
			for _, bee := range w.Bees {
				if bee.HasFlower || p.Has(bee.Coords) || used[bee.Coords] {
					continue
				}
				if dd := d.At(bee.Coords); dd > 0 && (bestD < 0 || dd < bestD) {
					best, bestD = bee.Coords, dd
				}
			}
			if bestD > 0 {
				used[best] = true
				p.MoveTo(best, c, bot.PrioMove)
				b.stats["farmGo"]++
			}
		}
	}

	var idle []bot.Unit
	busy := 0
	for _, bee := range w.Bees {
		c := bee.Coords
		if p.Has(c) {
			busy++ // used by a composite strategy
			continue
		}
		// Evade: a carrier next to an enemy bee moves away before the attack lands
		if P.Evade && bee.HasFlower && !w.AdjacentToOwnHive(c) {
			threat := 0
			for k := range 6 {
				if e, ok := enemyAt[bot.Neighbour(c, k)]; ok && e.Type == arena.BEE {
					threat++
				}
			}
			if threat > 0 {
				best, bestScore := -1, 0
				for k := range 6 {
					n := bot.Neighbour(c, k)
					i := bot.Idx(n)
					if i < 0 || w.StaticBlocked(i) || w.EntityAt(n) != nil {
						continue
					}
					adj := 0
					for j := range 6 {
						if e, ok := enemyAt[bot.Neighbour(n, j)]; ok && e.Type == arena.BEE {
							adj++
						}
					}
					d := carryField.At(n)
					if d < 0 {
						d = toHive.At(n)
					}
					if d < 0 {
						d = 99
					}
					score := adj*100 + d
					if best < 0 || score < bestScore {
						best, bestScore = k, score
					}
				}
				if best >= 0 && p.MoveNow(c, best, bot.PrioDeliver+1) {
					b.stats["evade"]++
					continue
				}
			}
		}
		// Escort: stun an enemy threatening one of our carriers
		if len(threats) > 0 && !bee.HasFlower {
			escorted := false
			for k := range 6 {
				if n := bot.Neighbour(c, k); threats[n] {
					p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack-5)
					b.stats["escort"]++
					delete(threats, n)
					escorted = true
					break
				}
			}
			if escorted {
				continue
			}
		}
		// Steal from an adjacent enemy carrier
		if P.Retaliate && !bee.HasFlower {
			attacked := false
			for k := range 6 {
				n := bot.Neighbour(c, k)
				if e, ok := enemyAt[n]; ok && e.Type == arena.BEE && e.HasFlower {
					p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack)
					b.stats["attack"]++
					attacked = true
					break
				}
			}
			if attacked {
				continue
			}
		}
		// Sealed in: every bee breaks walls
		if sealed {
			done := false
			for k := range 6 {
				if sealWalls[bot.Neighbour(c, k)] {
					p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack)
					b.stats["unseal"]++
					done = true
					break
				}
			}
			if !done && toWalls.At(c) > 0 {
				p.Move(c, toWalls, bot.PrioMove)
				done = true
			}
			if done {
				continue
			}
		}
		// Guard: stun enemy bees near our hives before they act
		if P.GuardRadius > 0 && !bee.HasFlower {
			attacked := false
			for k := range 6 {
				n := bot.Neighbour(c, k)
				e, ok := enemyAt[n]
				if !ok || e.Type != arena.BEE {
					continue
				}
				near := false
				for _, h := range w.Hives {
					if h.Distance(n) <= P.GuardRadius {
						near = true
					}
				}
				if near {
					p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack)
					b.stats["guard"]++
					attacked = true
					break
				}
			}
			if attacked {
				continue
			}
		}
		switch {
		case bee.HasFlower && w.AdjacentToOwnHive(c):
			p.Act(arena.Order{Type: arena.FORAGE, Coords: c}, bot.PrioDeliver)
			b.stats["deliver"]++
		case bee.HasFlower:
			cf := carryField
			if P.CarryDetour > 0 && P.SafeCarry {
				ds := carryField.At(c)
				if ds < 0 { // own cell in danger: one more than its best neighbour
					for k := range 6 {
						if d := carryField.At(bot.Neighbour(c, k)); d >= 0 && (ds < 0 || d+1 < ds) {
							ds = d + 1
						}
					}
				}
				if dd := toHive.At(c); ds < 0 || (dd >= 0 && ds > dd+P.CarryDetour) {
					cf = toHive
					b.stats["carryDirect"]++
				}
			}
			p.Move(c, cf, bot.PrioMove)
		default:
			if fs := fields[c]; fs != nil && fs.est > floorOf(c) && remaining > toHive.At(c)+P.ReserveEnd {
				p.Act(arena.Order{Type: arena.FORAGE, Coords: c}, bot.PrioForage)
				fs.avail--
				b.stats["pickup"]++
				continue
			}
			// Break a wall sealing our hive
			if len(sealWalls) > 0 {
				done := false
				leave := P.DoorFutile > 0 && w.AdjacentToOwnHive(c) && canLeaveDoor(w, c)
				for k := range 6 {
					n := bot.Neighbour(c, k)
					if leave && sealWalls[n] && b.sealAgain[n] >= P.DoorFutile {
						continue
					}
					if sealWalls[n] {
						p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack)
						b.stats["unseal"]++
						done = true
						break
					}
				}
				if done {
					continue
				}
			}
			idle = append(idle, bee)
		}
	}

	// Idle bees: pick fields by cost, within each field's capacity
	type pair struct {
		bee  bot.Unit
		fs   *fieldState
		cost float64
	}
	var pairs []pair
	for _, fs := range fieldOrder {
		if fs.avail <= 0 {
			continue
		}
		d := w.DistTo(fs.f.Coords)
		for _, bee := range idle {
			dd := d.At(bee.Coords)
			if dd < 0 {
				continue
			}
			// Time to get there, forage, and come back before the end
			if dd+1+fs.trip+1+P.ReserveEnd > remaining {
				continue
			}
			cost := float64(dd) + P.ReturnWeight*float64(fs.trip)
			if fs.est >= int(w.Rules.FieldFlowers) {
				cost -= P.FullBonus
			}
			pairs = append(pairs, pair{bee, fs, cost})
		}
	}
	slices.SortStableFunc(pairs, func(a, c pair) int {
		if a.cost != c.cost {
			if a.cost < c.cost {
				return -1
			}
			return 1
		}
		return bot.CompareCoords(a.bee.Coords, c.bee.Coords)
	})
	assigned := map[arena.Coords]bool{}
	heading := map[arena.Coords]int{}
	for _, pr := range pairs {
		if assigned[pr.bee.Coords] || pr.fs.avail <= 0 || heading[pr.fs.f.Coords] >= P.MaxPerField {
			continue
		}
		assigned[pr.bee.Coords] = true
		heading[pr.fs.f.Coords]++
		pr.fs.avail--
		p.MoveTo(pr.bee.Coords, pr.fs.f.Coords, bot.PrioMove)
	}

	// The others: explore, else wait near the fields (off the hive's doors)
	frontier := []arena.Coords{}
	if P.Explore {
		frontier = w.Frontier()
	}
	taken := map[arena.Coords]bool{}
	var waitTargets []arena.Coords
	for _, fs := range fieldOrder {
		if fs.est > 0 {
			waitTargets = append(waitTargets, fs.f.Coords)
		}
	}
	var toWait, toOff bot.Distances
	var huntTargets []arena.Coords
	if P.HuntRadius > 0 {
		for _, e := range w.Enemies {
			if e.Type == arena.BEE && e.HasFlower {
				huntTargets = append(huntTargets, e.Coords)
			}
		}
	}
	var toHunt bot.Distances
	if len(huntTargets) > 0 {
		toHunt = w.DistToAny(huntTargets)
	}
	var farms []arena.Coords
	var farmTaken map[arena.Coords]bool
	for _, bee := range idle {
		if assigned[bee.Coords] {
			continue
		}
		if toHunt != nil {
			if d := toHunt.At(bee.Coords); d > 1 && d <= P.HuntRadius {
				p.Move(bee.Coords, toHunt, bot.PrioMove)
				b.stats["hunt"]++
				continue
			}
		}
		if P.FarmGuard && turn >= P.FarmFrom && P.FarmRadius > 0 {
			if farmTaken == nil {
				farmTaken = map[arena.Coords]bool{}
				for _, fs := range fieldOrder {
					if isFarm(fs.f.Coords) && fs.est > 0 {
						farms = append(farms, fs.f.Coords)
					}
				}
				for _, o := range w.Bees {
					if slices.Contains(farms, o.Coords) {
						farmTaken[o.Coords] = true // one of ours is there already
					}
				}
			}
			if slices.Contains(farms, bee.Coords) {
				p.Stay(bee.Coords)
				b.stats["farm"]++
				continue
			}
			d := w.DistTo(bee.Coords)
			best, bestDist := arena.Coords{}, -1
			for _, f := range farms {
				if dd := d.At(f); dd > 0 && !farmTaken[f] && (bestDist < 0 || dd < bestDist) {
					best, bestDist = f, dd
				}
			}
			if bestDist > 0 {
				farmTaken[best] = true
				p.MoveTo(bee.Coords, best, bot.PrioMove)
				b.stats["farm"]++
				continue
			}
		}
		if len(frontier) > 0 {
			d := w.DistTo(bee.Coords)
			best, bestDist := arena.Coords{}, -1
			for _, f := range frontier {
				if dd := d.At(f); dd > 0 && !taken[f] && (bestDist < 0 || dd < bestDist) {
					best, bestDist = f, dd
				}
			}
			if bestDist > 0 && bestDist+toHive.At(best) < remaining {
				taken[best] = true
				p.MoveTo(bee.Coords, best, bot.PrioMove)
				b.stats["explore"]++
				continue
			}
		}
		if P.ClearRing > 0 && w.AdjacentToOwnHive(bee.Coords) {
			if toOff == nil {
				var goals []arena.Coords
				for i := range bot.GridSize {
					if int(toHive[i]) != P.ClearRing-1 || w.StaticBlocked(i) {
						continue
					}
					c := bot.At(i)
					if fs := fields[c]; fs != nil && fs.est > 0 {
						continue
					}
					goals = append(goals, c)
				}
				toOff = w.DistToAny(goals)
			}
			if toOff.At(bee.Coords) > 0 {
				p.Move(bee.Coords, toOff, bot.PrioMove)
				b.stats["clearRing"]++
				continue
			}
		}
		if w.AdjacentToOwnHive(bee.Coords) && len(waitTargets) > 0 {
			if toWait == nil {
				toWait = w.DistToAny(waitTargets)
			}
			p.Move(bee.Coords, toWait, bot.PrioMove)
			b.stats["wait"]++
			continue
		}
		p.Stay(bee.Coords)
		b.stats["idle"]++
	}

	// Spawning: enough bees for the useful fields, while there is time
	useful := 0
	for _, fs := range fieldOrder {
		if fs.est > floor || (fs.est > 0 && turn < P.StripTurn) {
			useful++
		}
	}
	target := int(math.Round(P.BeesPerField * float64(useful)))
	target = max(P.MinBees, min(P.MaxBees, target)) + b.ExtraBees
	if P.FarmKeepers > 0 {
		target += len(b.keptFarms) // the keepers do not harvest elsewhere
	}
	if P.SpawnMinShare > 0 && len(w.Bees) >= P.MinBees {
		supply := 0
		for _, fs := range fieldOrder {
			supply += fs.est
		}
		if float64(supply) < P.SpawnMinShare*float64(len(w.Bees)+1) {
			target = 0
		}
	}
	if P.SpawnPayback > 0 && P.SpawnModel {
		pool, trips, nf, alive := 0, 0, 0, 0
		for _, f := range w.FieldList() {
			e := Estimate(w, f)
			pool += e
			if e > 0 {
				alive++
			}
		}
		for _, fs := range fieldOrder {
			if fs.est > 0 {
				trips += fs.trip
				nf++
			}
		}
		b.poolHist = append(b.poolHist, pool)
		b.pickHist = append(b.pickHist, b.stats["pickup"])
		const win = 50
		if len(w.Bees) >= P.MinBees && target > len(w.Bees) && len(b.poolHist) > win && nf > 0 && w.Rules.MaxTurns > 0 {
			k := len(b.poolHist) - 1
			regrow := 0.0
			if w.Rules.RegrowInterval > 0 {
				regrow = float64(alive) * win / float64(w.Rules.RegrowInterval)
			}
			total := float64(b.poolHist[k-win]-b.poolHist[k]) + regrow // all players' pickups
			ours := b.pickHist[k] - b.pickHist[k-win]
			n := float64(len(w.Bees))
			others := 0.0
			if ours > 0 {
				others = n * max(0, total-ours) / ours
			} else if total > 0 {
				others = 3 * n
			}
			left := float64(int(w.Rules.MaxTurns) - turn)
			trip := float64(trips)/float64(nf)*2 + 2
			carry := left / trip
			supply := float64(pool) // no future regrowth: contested fields get emptied
			take := func(n float64) float64 { return min(n*carry, supply*n/(n+others)) }
			gain := take(n+1) - take(n)
			b.stats["spawnGainLast"] = gain
			b.stats["spawnOthersLast"] = others
			if gain < P.SpawnPayback*float64(w.Rules.BeeCost) {
				target = len(w.Bees)
			}
		}
	} else if P.SpawnPayback > 0 && len(w.Bees) >= P.MinBees && target > len(w.Bees) {
		pool, trips, nf := 0, 0, 0
		for _, fs := range fieldOrder {
			if fs.est > 0 {
				pool += fs.est
				trips += fs.trip
				nf++
			}
		}
		n, np := float64(len(w.Bees)), float64(max(1, w.NumPlayers))
		gain := float64(pool) * (np - 1) / (np * (np*n + 1))
		if nf > 0 && w.Rules.MaxTurns > 0 {
			trip := float64(trips)/float64(nf)*2 + 2
			gain = min(gain, float64(int(w.Rules.MaxTurns)-turn)/trip)
		}
		b.stats["spawnGainLast"] = gain
		if gain < P.SpawnPayback*float64(w.Rules.BeeCost) {
			target = len(w.Bees)
		}
	}
	if turn < P.SpawnStopTurn && len(w.Bees) < target && len(w.Hives) > 0 {
		var goals []arena.Coords
		for _, fs := range fieldOrder {
			if fs.avail > 0 {
				goals = append(goals, fs.f.Coords)
			}
		}
		prefer := w.DistToAny(goals)
		budget := int(w.Resources)
		if turn >= P.ReserveFrom && (!P.Expand || (turn < P.ExpandStop && len(w.Hives) < P.MaxHives)) {
			budget -= P.HiveReserve
		}
		if b.site != nil {
			budget -= int(w.Rules.HiveCost) // saving for the hive being built
		}
		want := target - len(w.Bees)
		for _, h := range w.Hives {
			if budget < int(w.Rules.BeeCost) || want <= 0 {
				break
			}
			budget -= int(w.Rules.BeeCost)
			want--
			p.Spawn(h, prefer, bot.PrioSpawn)
			b.stats["spawn"]++
		}
	}

	if turn%100 == 0 {
		b.log.Event(w.Turn, "status", map[string]any{"bees": len(w.Bees), "target": target, "useful": useful,
			"flowers": w.Resources, "radius": w.Radius, "idle": len(idle) - len(assigned)})
	}
	orders := p.Orders()
	if turn > 100 && turn <= 200 {
		b.stats["stuckCarry100"] += float64(p.StuckCarriers)
		b.stats["stuckEmpty100"] += float64(p.StuckEmpty)
		b.stats["beeTurns100"] += float64(len(w.Bees))
	}
	return orders
}

// canLeaveDoor: a free cell next to c that is not next to one of our hives
func canLeaveDoor(w *bot.World, c arena.Coords) bool {
	for k := range 6 {
		n := bot.Neighbour(c, k)
		if w.CellAt(n).Walkable() && w.EntityAt(n) == nil && !w.AdjacentToOwnHive(n) {
			return true
		}
	}
	return false
}
