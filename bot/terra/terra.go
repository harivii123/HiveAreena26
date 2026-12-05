// Package terra is our bot (HEI-BOT) since v0.14: a territory economy. Hives
// are built next to clusters of fields early; every living field next to one
// of our hives gets a bee that picks it down to a floor and delivers in place;
// fields we cannot keep are stripped; everything is drained after the last
// regrowth.
package terra

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"
	"strconv"

	"github.com/hivehelsinki/hive-arena/arena"

	"github.com/harivii123/HiveAreena26/bot"
)

func init() {
	bot.Register(bot.Strategy{Name: "terra", Doc: "our bot (HEI-BOT) since v0.14", New: New})
}

type Params struct {
	Floor         int     `json:"floor"`         // flowers kept on the fields we keep
	SaveBees      int     `json:"saveBees"`      // bees needed before planning an extra hive
	SiteMin       float64 `json:"siteMin"`       // minimum value of a hive site
	SiteWalk      float64 `json:"siteWalk"`      // value lost per step to the site
	SiteNear      float64 `json:"siteNear"`      // weight of the fields two steps from a site
	HoldValue     float64 `json:"holdValue"`     // share of a field's future regrowth counted in site values
	MaxHives      int     `json:"maxHives"`      //
	MaxBees       int     `json:"maxBees"`       //
	Workers       int     `json:"workers"`       // bees spawned for fields no hive serves
	HoldFrom      int     `json:"holdFrom"`      // from this turn every living served field gets a keeper
	SquatFrom     int     `json:"squatFrom"`     // from this turn idle bees stand on living fields of our side
	SideMargin    int     `json:"sideMargin"`    // a field is ours to keep if (dist to our hives) <= (dist to enemy bases) + margin
	Deny          bool    `json:"deny"`          // strip the fields that are not ours to keep
	SaveStrict    bool    `json:"saveStrict"`    // no spawn while saving for a hive
	RemoteW       float64 `json:"remoteW"`       // job cost: bee->field + w * field->delivery cell
	RemotePen     float64 `json:"remotePen"`     // extra cost of a field no hive serves
	KeepPen       float64 `json:"keepPen"`       // extra cost of a keep job (no flower to pick)
	EnemyGap      int     `json:"enemyGap"`      // no hive site this close to an enemy hive or base
	Retaliate     bool    `json:"retaliate"`     // idle bees attack adjacent enemy carriers and intruders on our fields
	Explore       bool    `json:"explore"`       // idle bees explore while the map is not known
	SpawnEnd      int     `json:"spawnEnd"`      // no spawn in the last N turns
	DoorYield     bool    `json:"doorYield"`     // an empty bee on a hive's last free door steps away for a carrier
	OpenDoors     bool    `json:"openDoors"`     // carriers head for delivery cells no wall or enemy takes
	Unseal        bool    `json:"unseal"`        // break walls next to our hives (all bees when every door is blocked)
	ScoutSite     bool    `json:"scoutSite"`     // the scout stops once a hive site is chosen
	ScoutFrom     int     `json:"scoutFrom"`     // scout only with at least this many players
	LatePick      bool    `json:"latePick"`      // a pick next to an enemy bee is our last order
	ThreatWait    int     `json:"threatWait"`    // next to an enemy bee, pick only from a field with at least this many flowers (0: always)    // a pick next to an enemy bee is our last order
	ExploreAll    bool    `json:"exploreAll"`    // idle bees explore the unknown cells even once the map's symmetry is known
	InferDecay    int     `json:"inferDecay"`    // fields inferred on the others' side lose a flower every this many turns (0: never)
	ThreatFrom    int     `json:"threatFrom"`    // keepers guard threatened served fields from this turn
	SpawnFirst    bool    `json:"spawnFirst"`    // spawn onto a rich field next to a hive rather than send a bee from afar
	NearDist      int     `json:"nearDist"`      // ... unless a free bee is this close to it
	SpawnRich     int     `json:"spawnRich"`     // ... with at least this many flowers to pick
	SiteSwitch    float64 `json:"siteSwitch"`    // move to a better site while building if its score is this much higher (share)
	SiteSave      bool    `json:"siteSave"`      // value a site's fields by the walking it saves them
	ScoutUntil    int     `json:"scoutUntil"`    // one bee explores around our base until this turn
	ScoutRadius   int     `json:"scoutRadius"`   // ... up to this distance from it
	BeesPerHive   float64 `json:"beesPerHive"`   // plan a new hive only with at least this many bees per hive
	OpenServed    int     `json:"openServed"`    // plan a new hive only while at most this many rich served fields lack a bee
	ThreatDist    int     `json:"threatDist"`    // a served field with an enemy bee this close gets a keeper at once
	RemoteMax     int     `json:"remoteMax"`     // workers are spawned for fields at most this far from a delivery cell
	RemoteMin     int     `json:"remoteMin"`     // ... with at least this many flowers to take
	SafePick      bool    `json:"safePick"`      // a bee next to an enemy bee does not pick (it would be robbed): it attacks it
	HiveEnd       int     `json:"hiveEnd"`       // no new hive in the last N turns
	SafeFrom      int     `json:"safeFrom"`      // safePick only from this turn
	SiteContest   float64 `json:"siteContest"`   // extra site value of fields nearer an enemy home than our hives
	BuildLate     bool    `json:"buildLate"`     // the builder works until the stock arrives as it does
	BuildSlack    float64 `json:"buildSlack"`    // turns of margin for buildLate
	CarrierFirst  bool    `json:"carrierFirst"`  // an empty bee next to an enemy carrier attacks it before anything else
	CarrierEscape bool    `json:"carrierEscape"` // a carrier next to an enemy bee delivers or steps away before our other orders
	RemoteSafe    bool    `json:"remoteSafe"`    // no pick on a field no hive of ours serves while an enemy bee is next to it
	RegrowSide    bool    `json:"regrowSide"`    // fields out of sight regrow in our estimates only on our side
	WorkerSeen    int     `json:"workerSeen"`    // workers only for fields seen within this many turns (0: any)
	RaidFrom      int     `json:"raidFrom"`      // from this turn idle bees camp next to the served fields of the enemy with the most hives (0: never)
	RaidMax       int     `json:"raidMax"`       // ... at most this many (0: every idle bee)
	KeeperFree    bool    `json:"keeperFree"`    // a keeper with no enemy bee near takes a better job (its field stays a keep job)
	SideGuard     bool    `json:"sideGuard"`     // idle bees attack enemy bees standing on any field of our side
	StripRemote   bool    `json:"stripRemote"`   // fields no hive of ours serves (and not next to the planned site) keep no flower
	ContestW      float64 `json:"contestW"`      // pick jobs on fields about as near an enemy home as our hives cost this much less
	ContestBand   int     `json:"contestBand"`   // ... when (dist to enemy homes) - (dist to our hives) is within [-band, band]
	// per-format overrides, applied on the first turn: "<players>" -> params
	Profiles map[string]json.RawMessage `json:"profiles,omitempty"`
}

func Defaults() Params {
	return Params{Floor: 1, SaveBees: 4, SiteMin: 20, SiteWalk: 0.5, SiteNear: 0.3, HoldValue: 0.5,
		MaxHives: 12, MaxBees: 40, Workers: 3, HoldFrom: 150, SquatFrom: 250, SideMargin: 0, Deny: true,
		RemoteW: 1, RemotePen: 2, KeepPen: 8, EnemyGap: 3, Retaliate: true, Explore: true,
		SpawnEnd: 15, HiveEnd: 150, ThreatDist: 3, RemoteMax: 6, RemoteMin: 3, OpenServed: 1, SafePick: false, BeesPerHive: 3, SiteSwitch: 0.2, SiteSave: true, DoorYield: true, OpenDoors: true, Unseal: true, ScoutSite: true, ScoutFrom: 2, ThreatWait: 0, LatePick: true, ExploreAll: true, InferDecay: 6, ThreatFrom: 0, SpawnFirst: true, NearDist: 2, SpawnRich: 2, ScoutUntil: 40, ScoutRadius: 8, BuildSlack: 2,
		CarrierFirst: true, CarrierEscape: true, BuildLate: true,
		Profiles: map[string]json.RawMessage{
			"2": json.RawMessage(`{"spawnEnd": 700, "keeperFree": true, "threatDist": 1}`),
			"4": json.RawMessage(`{"carrierFirst": false, "carrierEscape": false, "buildLate": false}`),
			"6": json.RawMessage(`{"beesPerHive": 2, "openServed": 3}`)}}
}

type Terra struct {
	P     Params
	W     *bot.World
	rng   *rand.Rand
	log   bot.Logger
	site  *arena.Coords
	since uint
	// walls next to our hives; sealed: no open door left
	sealWalls map[arena.Coords]bool
	sealed    bool
	// this turn's spending
	spawnAt map[arena.Coords]bool
	spend   int
	nbees   int
	stats   map[string]float64
	sideF   map[arena.Coords]bool // fields of our side with flowers (sideGuard)
	profile bool                  // the per-format profile was applied
	// income tracking (buildLate)
	lastTurn, lastRes, lastSpent int
	incomes                      []int
}

func New(raw json.RawMessage, env bot.Env) (bot.Bot, any, error) {
	p := Defaults()
	if err := bot.DecodeParams(raw, &p); err != nil {
		return nil, nil, err
	}
	for k, prof := range p.Profiles {
		q := p
		if err := bot.DecodeParams(prof, &q); err != nil {
			return nil, nil, fmt.Errorf("profile %s: %w", k, err)
		}
	}
	log := env.Log
	if log == nil {
		log = bot.NopLogger{}
	}
	return &Terra{P: p, W: bot.NewWorld(), rng: rand.New(rand.NewSource(env.Seed)), log: log, stats: map[string]float64{}, lastTurn: -1}, p, nil
}

func (t *Terra) Summary() map[string]any {
	out := map[string]any{}
	for k, v := range t.stats {
		out[k] = v
	}
	return out
}

// estimate of a field's flowers now (fields out of sight regrow)
func estimate(w *bot.World, f *bot.FieldInfo) int {
	if w.Visible(f.Coords) || f.Resources == 0 {
		return int(f.Resources)
	}
	iv := int(w.Rules.RegrowInterval)
	if iv == 0 {
		return int(f.Resources)
	}
	ticks := int(w.Turn)/iv - int(f.Seen)/iv
	return min(int(w.Rules.FieldFlowers), int(f.Resources)+ticks)
}

type fieldState struct {
	f       *bot.FieldInfo
	est     int
	floor   int
	served  bool // next to one of our hives
	threat  bool // an enemy bee is near
	guarded bool // not served, an enemy bee next to it: no pick (remoteSafe)
	side    bool // ours to keep
	margin  int  // dist to enemy homes - dist to our hives
	bee     int  // index of our bee standing on it (-1: none)
	taken   bool // a bee works or keeps it this turn
}

const (
	jobPick = iota
	jobKeep
	jobSquat
)

type job struct {
	fs   *fieldState
	kind int
}

func (t *Terra) Think(view *arena.GameState, player int) []arena.Order {
	w := t.W
	w.Update(view, player)
	if !t.profile {
		t.profile = true
		if raw, ok := t.P.Profiles[strconv.Itoa(w.NumPlayers)]; ok {
			q := t.P
			if bot.DecodeParams(raw, &q) == nil {
				t.P = q
			}
		}
	}
	P := t.P
	p := bot.NewPlanner(w, t.rng)
	turn := int(w.Turn)
	maxT := int(w.Rules.MaxTurns)
	remaining := maxT - turn
	if t.lastTurn >= 0 && turn == t.lastTurn+1 {
		t.incomes = append(t.incomes, max(0, int(w.Resources)-t.lastRes+t.lastSpent))
		if len(t.incomes) > 20 {
			t.incomes = t.incomes[1:]
		}
	}
	iv := max(1, int(w.Rules.RegrowInterval))
	lastRegrow := (maxT - 1) / iv * iv
	regrowLeft := func(at int) int {
		if at >= lastRegrow {
			return 0
		}
		return lastRegrow/iv - at/iv
	}
	draining := turn >= lastRegrow

	// Enemy homes: hives seen and bases inferred from the map's symmetry
	var enemyHomes []arena.Coords
	seenHome := map[arena.Coords]bool{}
	for _, c := range bot.SortedCoords(w.EnemyHives) {
		enemyHomes = append(enemyHomes, c)
		seenHome[c] = true
	}
	for _, c := range w.EnemyBases {
		if !seenHome[c] {
			enemyHomes = append(enemyHomes, c)
		}
	}
	distOf := func(c arena.Coords, list []arena.Coords) int {
		d := 1 << 20
		for _, h := range list {
			d = min(d, c.Distance(h))
		}
		return d
	}

	// Fields
	hiveSet := map[arena.Coords]bool{}
	for _, h := range w.Hives {
		hiveSet[h] = true
	}
	servedCell := func(c arena.Coords) bool {
		for k := range 6 {
			if hiveSet[bot.Neighbour(c, k)] {
				return true
			}
		}
		return false
	}
	beeAt := map[arena.Coords]int{}
	for i, b := range w.Bees {
		beeAt[b.Coords] = i
	}
	var siteAdj map[arena.Coords]bool
	if t.site != nil {
		siteAdj = map[arena.Coords]bool{}
		for k := range 6 {
			siteAdj[bot.Neighbour(*t.site, k)] = true
		}
	}
	var fields []*fieldState
	byCell := map[arena.Coords]*fieldState{}
	sideF := map[arena.Coords]bool{}
	t.sideF = sideF
	for _, f := range w.FieldList() {
		est := estimate(w, f)
		if est <= 0 || !w.Foragable(f) {
			continue
		}
		fs := &fieldState{f: f, est: est, bee: -1}
		fs.served = servedCell(f.Coords)
		fs.side = len(enemyHomes) == 0 || distOf(f.Coords, w.Hives) <= distOf(f.Coords, enemyHomes)+P.SideMargin
		if len(enemyHomes) > 0 {
			fs.margin = distOf(f.Coords, enemyHomes) - distOf(f.Coords, w.Hives)
		} else {
			fs.margin = 1 << 10
		}
		if P.RegrowSide && !fs.side && !f.Inferred && fs.est > int(f.Resources) {
			// out of sight on another player's side: its owner picks the regrowth
			fs.est = int(f.Resources)
		}
		if f.Inferred && !fs.side && P.InferDecay > 0 {
			// never seen, on another player's side: picked by its owner
			if fs.est -= turn / P.InferDecay; fs.est <= 0 {
				continue
			}
		}
		switch {
		case draining:
			fs.floor = 0
		case fs.served || siteAdj[f.Coords] || (fs.side && !P.StripRemote) || !P.Deny:
			fs.floor = P.Floor
		}
		if i, ok := beeAt[f.Coords]; ok {
			fs.bee = i
		}
		if fs.served && turn >= P.ThreatFrom {
			for _, e := range w.Enemies {
				if e.Type == arena.BEE && e.Coords.Distance(f.Coords) <= P.ThreatDist {
					fs.threat = true
					break
				}
			}
		}
		if P.RemoteSafe && !fs.served {
			for k := range 6 {
				if e := w.EntityAt(bot.Neighbour(f.Coords, k)); e != nil && e.Type == arena.BEE && e.Player != w.Player {
					fs.guarded = true
					break
				}
			}
		}
		fields = append(fields, fs)
		byCell[f.Coords] = fs
		if fs.side {
			sideF[f.Coords] = true
		}
	}

	// Delivery cells: next to our hives, not taken by a wall or an enemy
	hiveAdj := w.HiveAdjacent()
	var doors []arena.Coords
	for _, c := range hiveAdj {
		if e := w.EntityAt(c); e != nil && (e.Type != arena.BEE || e.Player != w.Player) {
			continue
		}
		doors = append(doors, c)
	}
	if len(doors) == 0 || !P.OpenDoors {
		doors = hiveAdj
	}
	toHive := w.DistToAny(doors)

	// Hive site
	openServed := 0
	for _, fs := range fields {
		if fs.served && fs.est-fs.floor > 0 && fs.bee < 0 {
			openServed++
		}
	}
	t.sealWalls, t.sealed = map[arena.Coords]bool{}, false
	if P.Unseal {
		open := 0
		for _, h := range w.Hives {
			for k := range 6 {
				c := bot.Neighbour(h, k)
				if !w.CellAt(c).Walkable() {
					continue
				}
				e := w.EntityAt(c)
				switch {
				case e != nil && e.Type == arena.WALL:
					t.sealWalls[c] = true
				case e == nil || (e.Type == arena.BEE && e.Player == w.Player):
					open++
				}
			}
		}
		t.sealed = len(t.sealWalls) > 0 && open == 0
		if t.sealed {
			t.stats["sealedTurns"]++
		}
	}
	t.planSite(fields, byCell, enemyHomes, regrowLeft, remaining, openServed, toHive)

	assigned := make([]bool, len(w.Bees))
	t.scout(p, assigned)
	resources := int(w.Resources)

	// Builder
	if t.site != nil {
		site := *t.site
		d := w.DistTo(site)
		best, bestD := -1, 0
		for i, b := range w.Bees {
			if b.HasFlower || assigned[i] {
				continue
			}
			if dd := d.At(b.Coords); dd >= 0 && (best < 0 || dd < bestD) {
				best, bestD = i, dd
			}
		}
		if best >= 0 && P.BuildLate && bestD > 0 && resources < int(w.Rules.HiveCost) {
			need, sum := float64(int(w.Rules.HiveCost)-resources), 0
			for _, v := range t.incomes {
				sum += v
			}
			if sum == 0 || need*float64(len(t.incomes))/float64(sum) > float64(bestD)+P.BuildSlack {
				best = -1
				t.tick("buildLater")
			}
		}
		if best >= 0 {
			assigned[best] = true
			b := w.Bees[best]
			if bestD == 0 {
				if resources >= int(w.Rules.HiveCost) {
					p.Act(arena.Order{Type: arena.BUILD_HIVE, Coords: b.Coords}, bot.PrioDeliver+2)
					resources -= int(w.Rules.HiveCost)
					t.stats["hives"]++
					n := len(w.Hives) + 1
					if n <= 8 {
						t.stats["hive"+string(rune('0'+n))+"Turn"] = float64(turn)
					}
					t.log.Event(w.Turn, "hive", map[string]any{"site": site.String()})
					t.site = nil
				} else {
					p.Stay(b.Coords)
				}
			} else {
				p.Move(b.Coords, d, bot.PrioMove)
			}
		}
	}

	// Sealed in: every other bee breaks the walls next to our hives
	if t.sealed {
		var spots []arena.Coords
		for _, c := range bot.SortedCoords(t.sealWalls) {
			for k := range 6 {
				if n := bot.Neighbour(c, k); bot.Idx(n) >= 0 && !w.StaticBlocked(bot.Idx(n)) {
					spots = append(spots, n)
				}
			}
		}
		toWalls := w.DistToAny(spots)
		for i, b := range w.Bees {
			if assigned[i] {
				continue
			}
			if k := t.sealWallNext(b.Coords); k >= 0 {
				assigned[i] = true
				p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
				t.stats["unseal"]++
			} else if toWalls.At(b.Coords) > 0 {
				assigned[i] = true
				p.Move(b.Coords, toWalls, bot.PrioMove)
			}
		}
	}

	// An empty bee next to an enemy carrier attacks it first
	if P.CarrierFirst {
		for i, b := range w.Bees {
			if assigned[i] || b.HasFlower {
				continue
			}
			if k := t.carrierNext(b.Coords); k >= 0 {
				assigned[i] = true
				if fs := byCell[b.Coords]; fs != nil {
					fs.taken = true
				}
				p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioDeliver-1)
				t.stats["carrierFirst"]++
			}
		}
	}

	// An empty bee on the last free door of a hive steps away when a carrier waits
	if P.DoorYield {
		t.doorYield(p, assigned)
	}

	// Carriers deliver
	for i, b := range w.Bees {
		if assigned[i] || !b.HasFlower {
			continue
		}
		assigned[i] = true
		if fs := byCell[b.Coords]; fs != nil {
			fs.taken = true
		}
		t.tick("carry")
		threatened := P.CarrierEscape && t.enemyNext(b.Coords) >= 0
		if w.AdjacentToOwnHive(b.Coords) {
			prio := bot.PrioDeliver
			if threatened {
				prio = bot.PrioDeliver - 2
			}
			p.Act(arena.Order{Type: arena.FORAGE, Coords: b.Coords}, prio)
		} else if threatened && t.escape(p, b.Coords, toHive) {
			t.stats["carrierEscape"]++
		} else if toHive.At(b.Coords) > 0 {
			p.Move(b.Coords, toHive, bot.PrioMove)
		} else if k := t.sealWallNext(b.Coords); k >= 0 {
			p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
			t.stats["unseal"]++
		} else {
			p.Stay(b.Coords)
		}
	}

	// Bees already on a field
	for _, fs := range fields {
		i := fs.bee
		if i < 0 || assigned[i] {
			continue
		}
		b := w.Bees[i]
		avail := fs.est - fs.floor
		if fs.guarded {
			avail = 0
		}
		canDeliver := fs.served || remaining > toHive.At(b.Coords)+2
		threatened := t.enemyNext(b.Coords) >= 0
		switch {
		case fs.guarded && fs.est-fs.floor > 0:
			// hold it (nobody else picks it) until the enemy bee leaves
			assigned[i], fs.taken = true, true
			t.stats["guardWait"]++
			t.idleAct(p, i, true)
		case avail > 0 && canDeliver && threatened && P.ThreatWait > 0 && fs.est < P.ThreatWait && !draining:
			assigned[i], fs.taken = true, true
			t.stats["threatWait"]++
			t.idleAct(p, i, true)
		case avail > 0 && canDeliver && P.SafePick && turn >= P.SafeFrom && t.enemyNext(b.Coords) >= 0:
			assigned[i], fs.taken = true, true
			k := t.enemyNext(b.Coords)
			p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
			t.stats["safeHold"]++
		case avail > 0 && canDeliver:
			assigned[i], fs.taken = true, true
			prio := bot.PrioForage
			if P.LatePick && t.enemyNext(b.Coords) >= 0 {
				prio = bot.PrioLast
				t.stats["latePick"]++
			}
			p.Act(arena.Order{Type: arena.FORAGE, Coords: b.Coords}, prio)
			t.stats["picks"]++
			t.tick("pick")
		case fs.served && (turn >= P.HoldFrom || fs.threat) && !draining && !(P.KeeperFree && !fs.threat):
			assigned[i], fs.taken = true, true
			t.idleAct(p, i, true)
		}
	}

	// Spending this turn
	t.spawnAt, t.spend, t.nbees = map[arena.Coords]bool{}, resources, len(w.Bees)
	if P.SpawnFirst && remaining > P.SpawnEnd {
		t.spawnServed(p, byCell, assigned)
	}

	// Jobs for the other empty bees
	var jobs []job
	for _, fs := range fields {
		if fs.taken {
			continue
		}
		avail := fs.est - fs.floor
		if fs.guarded {
			avail = 0
		}
		switch {
		case avail > 0:
			jobs = append(jobs, job{fs, jobPick})
		case draining:
		case fs.served && (turn >= P.HoldFrom || fs.threat):
			jobs = append(jobs, job{fs, jobKeep})
		case fs.side && turn >= P.SquatFrom:
			jobs = append(jobs, job{fs, jobSquat})
		}
	}
	// Raiders: the empty bees no pick or keep job needs (before squatting)
	if P.RaidFrom > 0 && turn >= P.RaidFrom {
		free, need := 0, 0
		for i, b := range w.Bees {
			if !assigned[i] && !b.HasFlower {
				free++
			}
		}
		for _, jb := range jobs {
			if jb.kind != jobSquat {
				need++
			}
		}
		lim := free - need
		if P.RaidMax > 0 {
			lim = min(lim, P.RaidMax)
		}
		if lim > 0 {
			t.raid(p, assigned, lim)
		}
	}
	type pair struct {
		cost float64
		bee  int
		job  int
	}
	var pairs []pair
	for j, jb := range jobs {
		d := w.DistTo(jb.fs.f.Coords)
		extra := 0.0
		switch jb.kind {
		case jobPick:
			if !jb.fs.served {
				th := toHive.At(jb.fs.f.Coords)
				if th < 0 {
					th = 30
				}
				extra = P.RemotePen + P.RemoteW*float64(th)
				if P.ContestW > 0 && jb.fs.margin >= -P.ContestBand && jb.fs.margin <= P.ContestBand {
					extra -= P.ContestW
				}
			}
		case jobKeep:
			extra = P.KeepPen
		case jobSquat:
			extra = 2 * P.KeepPen
		}
		for i, b := range w.Bees {
			if assigned[i] || b.HasFlower {
				continue
			}
			db := d.At(b.Coords)
			if db < 0 {
				continue
			}
			if jb.kind == jobPick && !jb.fs.served {
				th := toHive.At(jb.fs.f.Coords)
				if th < 0 || remaining < db+th+3 {
					continue
				}
			}
			pairs = append(pairs, pair{float64(db) + extra, i, j})
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		switch {
		case a.cost < b.cost:
			return -1
		case a.cost > b.cost:
			return 1
		}
		return 0
	})
	jobTaken := make([]bool, len(jobs))
	for _, pr := range pairs {
		if assigned[pr.bee] || jobTaken[pr.job] {
			continue
		}
		assigned[pr.bee], jobTaken[pr.job] = true, true
		jobs[pr.job].fs.taken = true
		t.tick([]string{"toPick", "toKeep", "toSquat"}[jobs[pr.job].kind])
		if jobs[pr.job].kind == jobPick && !jobs[pr.job].fs.served {
			t.tick("toRemote")
		}
		p.Move(w.Bees[pr.bee].Coords, w.DistTo(jobs[pr.job].fs.f.Coords), bot.PrioMove)
	}

	// Idle bees
	for i := range w.Bees {
		if !assigned[i] {
			assigned[i] = true
			t.idleAct(p, i, false)
		}
	}

	// Spawning
	t.planSpawns(p, jobs, jobTaken, remaining)

	orders := p.Orders()
	// A bee spawned onto a field with flowers to pick picks at once
	var extra []arena.Order
	for _, o := range orders {
		if o.Type != arena.SPAWN {
			continue
		}
		c := o.Target()
		if fs := byCell[c]; fs != nil && fs.est-fs.floor > 0 {
			extra = append(extra, arena.Order{Type: arena.FORAGE, Coords: c})
		}
	}
	orders = append(orders, extra...)
	t.record(turn, fields)
	t.lastTurn, t.lastRes, t.lastSpent = turn, int(w.Resources), 0
	for _, o := range orders {
		switch o.Type {
		case arena.SPAWN:
			t.lastSpent += int(w.Rules.BeeCost)
		case arena.BUILD_HIVE:
			t.lastSpent += int(w.Rules.HiveCost)
		}
	}
	return orders
}

// scout: one empty bee explores the unknown cells around our base early on
func (t *Terra) scout(p *bot.Planner, assigned []bool) {
	w := t.W
	if int(w.Turn) >= t.P.ScoutUntil || len(w.Hives) == 0 || w.NumPlayers < t.P.ScoutFrom || (t.P.ScoutSite && t.site != nil) {
		return
	}
	var targets []arena.Coords
	for _, c := range t.frontier() {
		if c.Distance(w.StartHive) <= t.P.ScoutRadius {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		return
	}
	d := w.DistToAny(targets)
	best, bestD := -1, 0
	for i, b := range w.Bees {
		if assigned[i] || b.HasFlower {
			continue
		}
		if dd := d.At(b.Coords); dd >= 0 && (best < 0 || dd < bestD) {
			best, bestD = i, dd
		}
	}
	if best < 0 {
		return
	}
	assigned[best] = true
	p.Move(w.Bees[best].Coords, d, bot.PrioMove)
}

// raid: idle empty bees camp next to the fields served by the hives of the
// enemy with the most hives seen and attack the bees there (carriers first)
func (t *Terra) raid(p *bot.Planner, assigned []bool, lim int) {
	w := t.W
	count := map[int]int{}
	hives := bot.SortedCoords(w.EnemyHives)
	for _, c := range hives {
		count[w.EnemyHives[c]]++
	}
	leader, best := -1, 0
	for pl := range w.NumPlayers {
		if pl != w.Player && count[pl] > best {
			leader, best = pl, count[pl]
		}
	}
	if leader < 0 {
		return
	}
	pos := map[arena.Coords]bool{}
	for _, h := range hives {
		if w.EnemyHives[h] != leader {
			continue
		}
		for k := range 6 {
			f := bot.Neighbour(h, k)
			if w.CellAt(f) != bot.Field {
				continue
			}
			for k2 := range 6 {
				m := bot.Neighbour(f, k2)
				if i := bot.Idx(m); i >= 0 && !w.StaticBlocked(i) {
					pos[m] = true
				}
			}
		}
	}
	if len(pos) == 0 {
		return
	}
	attack := func(c arena.Coords) bool {
		k := t.carrierNext(c)
		if k < 0 {
			for k2 := range 6 {
				n := bot.Neighbour(c, k2)
				if e := w.EntityAt(n); e != nil && e.Type == arena.BEE && e.Player != w.Player && w.CellAt(n) == bot.Field {
					k = k2
					break
				}
			}
		}
		if k < 0 {
			return false
		}
		p.Act(arena.Order{Type: arena.ATTACK, Coords: c, Direction: bot.Dirs[k]}, bot.PrioAttack)
		t.stats["raidAttack"]++
		return true
	}
	n := 0
	for i, b := range w.Bees {
		if assigned[i] || b.HasFlower || !pos[b.Coords] || n >= lim {
			continue
		}
		assigned[i] = true
		n++
		t.stats["raidHold"]++
		if !attack(b.Coords) {
			p.Stay(b.Coords)
		}
	}
	var free []arena.Coords
	for _, c := range bot.SortedCoords(pos) {
		if w.EntityAt(c) == nil {
			free = append(free, c)
		}
	}
	if len(free) == 0 {
		return
	}
	d := w.DistToAny(free)
	type cand struct{ i, d int }
	var cs []cand
	for i, b := range w.Bees {
		if assigned[i] || b.HasFlower {
			continue
		}
		if dd := d.At(b.Coords); dd > 0 {
			cs = append(cs, cand{i, dd})
		}
	}
	slices.SortStableFunc(cs, func(a, b cand) int { return a.d - b.d })
	for _, c := range cs {
		if n >= lim {
			break
		}
		assigned[c.i] = true
		n++
		t.stats["raidMove"]++
		b := w.Bees[c.i]
		if k := t.carrierNext(b.Coords); k >= 0 {
			p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
			t.stats["raidAttack"]++
			continue
		}
		p.Move(b.Coords, d, bot.PrioMove)
	}
}

// escape: a threatened carrier steps towards the delivery cells before our
// other orders (fewest enemy bees next to the new cell)
func (t *Terra) escape(p *bot.Planner, c arena.Coords, toHive bot.Distances) bool {
	w := t.W
	cur := toHive.At(c)
	best, bestD, bestE := -1, 0, 0
	for k := range 6 {
		n := bot.Neighbour(c, k)
		d := toHive.At(n)
		if d < 0 || (cur >= 0 && d >= cur) || w.EntityAt(n) != nil || w.StaticBlocked(bot.Idx(n)) {
			continue
		}
		en := 0
		for k2 := range 6 {
			if e := w.EntityAt(bot.Neighbour(n, k2)); e != nil && e.Type == arena.BEE && e.Player != w.Player {
				en++
			}
		}
		if best < 0 || en < bestE || (en == bestE && d < bestD) {
			best, bestD, bestE = k, d, en
		}
	}
	return best >= 0 && p.MoveNow(c, best, bot.PrioDeliver-2)
}

// carrierNext returns the direction of an adjacent enemy bee carrying a flower, -1 if none
func (t *Terra) carrierNext(c arena.Coords) int {
	w := t.W
	for k := range 6 {
		if e := w.EntityAt(bot.Neighbour(c, k)); e != nil && e.Type == arena.BEE && e.Player != w.Player && e.HasFlower {
			return k
		}
	}
	return -1
}

// enemyNext returns the direction of an adjacent enemy bee (carriers first), -1 if none
func (t *Terra) enemyNext(c arena.Coords) int {
	w := t.W
	best := -1
	for k := range 6 {
		e := w.EntityAt(bot.Neighbour(c, k))
		if e == nil || e.Type != arena.BEE || e.Player == w.Player {
			continue
		}
		if e.HasFlower {
			return k
		}
		if best < 0 {
			best = k
		}
	}
	return best
}

// idleAct: attack an adjacent enemy carrier or intruder, explore, leave the
// delivery cells free, or stay
func (t *Terra) idleAct(p *bot.Planner, i int, keeper bool) {
	w := t.W
	b := w.Bees[i]
	if t.P.Retaliate {
		for k := range 6 {
			n := bot.Neighbour(b.Coords, k)
			e := w.EntityAt(n)
			if e == nil || e.Type != arena.BEE || e.Player == w.Player {
				continue
			}
			intruder := w.CellAt(n) == bot.Field && (w.AdjacentToOwnHive(n) || (t.P.SideGuard && t.sideF[n]))
			if e.HasFlower || intruder {
				p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
				return
			}
		}
	}
	if k := t.sealWallNext(b.Coords); k >= 0 {
		p.Act(arena.Order{Type: arena.ATTACK, Coords: b.Coords, Direction: bot.Dirs[k]}, bot.PrioAttack)
		t.stats["unseal"]++
		return
	}
	if keeper {
		t.tick("idleKeep")
		p.Stay(b.Coords)
		return
	}
	if t.P.Explore && (w.Radius == 0 || t.P.ExploreAll) {
		if fr := t.frontier(); len(fr) > 0 {
			if d := w.DistToAny(fr); d.At(b.Coords) > 0 {
				t.tick("explore")
				p.Move(b.Coords, d, bot.PrioMove)
				return
			}
		}
	}
	// Off the delivery cells (they are doors for carriers and spawns)
	if w.AdjacentToOwnHive(b.Coords) && w.CellAt(b.Coords) != bot.Field {
		for _, k := range t.rng.Perm(6) {
			n := bot.Neighbour(b.Coords, k)
			if w.CellAt(n) == bot.Empty && !w.AdjacentToOwnHive(n) && w.EntityAt(n) == nil {
				if p.MoveNow(b.Coords, k, bot.PrioMove) {
					return
				}
			}
		}
	}
	t.tick("idleNoJob")
	p.Stay(b.Coords)
}

// doorYield: for each hive whose door cells are all taken, an empty bee of ours
// on one of them moves off when one of our carriers is within 2 steps
func (t *Terra) doorYield(p *bot.Planner, assigned []bool) {
	w := t.W
	beeAt := map[arena.Coords]int{}
	for i, b := range w.Bees {
		beeAt[b.Coords] = i
	}
	for _, h := range w.Hives {
		free, empty := false, -1
		for k := range 6 {
			c := bot.Neighbour(h, k)
			if !w.CellAt(c).Walkable() {
				continue
			}
			e := w.EntityAt(c)
			if e == nil {
				free = true
				break
			}
			if i, ok := beeAt[c]; ok && !w.Bees[i].HasFlower && !assigned[i] && empty < 0 {
				empty = i
			}
		}
		if free || empty < 0 {
			continue
		}
		c := w.Bees[empty].Coords
		waiting := false
		for _, b := range w.Bees {
			if b.HasFlower && !w.AdjacentToOwnHive(b.Coords) && b.Coords.Distance(c) <= 2 {
				waiting = true
				break
			}
		}
		if !waiting {
			continue
		}
		best, bestScore := -1, 0
		for _, k := range t.rng.Perm(6) {
			n := bot.Neighbour(c, k)
			if !w.CellAt(n).Walkable() || w.EntityAt(n) != nil {
				continue
			}
			score := 1
			if !w.AdjacentToOwnHive(n) {
				score += 2
			}
			for _, b := range w.Bees {
				if b.HasFlower && b.Coords.Distance(n) <= 1 {
					score -= 4
					break
				}
			}
			if best < 0 || score > bestScore {
				best, bestScore = k, score
			}
		}
		if best >= 0 && p.MoveNow(c, best, bot.PrioMove) {
			assigned[empty] = true
			t.stats["doorYield"]++
		}
	}
}

// frontier: the known cells next to unknown ones that a bee can stand on
func (t *Terra) frontier() []arena.Coords {
	var out []arena.Coords
	for _, c := range t.W.Frontier() {
		if !t.W.StaticBlocked(bot.Idx(c)) {
			out = append(out, c)
		}
	}
	return out
}

// sealWallNext returns the direction of a wall next to c that seals one of our hives, -1 if none
func (t *Terra) sealWallNext(c arena.Coords) int {
	for k := range 6 {
		if t.sealWalls[bot.Neighbour(c, k)] {
			return k
		}
	}
	return -1
}

// tick counts a bee-turn of the given kind per stage of the game
func (t *Terra) tick(k string) {
	switch turn := int(t.W.Turn); {
	case turn < 150:
		t.stats[k+"A"]++
	case turn < 300:
		t.stats[k+"B"]++
	}
}

// planSpawns: bees onto the fields next to our hives that need one, then
// workers for the other fields
// trySpawn spends a bee's cost at hive h towards target if we can afford it
func (t *Terra) trySpawn(p *bot.Planner, h, target arena.Coords, rich bool) bool {
	w := t.W
	cost := int(w.Rules.BeeCost)
	if t.spawnAt[h] || t.nbees >= t.P.MaxBees || t.spend < cost {
		return false
	}
	reserve := 0
	if t.site != nil {
		reserve = int(w.Rules.HiveCost)
	}
	if t.spend-cost < reserve && (t.P.SaveStrict || !rich) {
		return false
	}
	if e := w.EntityAt(target); e != nil {
		return false
	}
	p.Spawn(h, w.DistTo(target), bot.PrioSpawn)
	t.spawnAt[h] = true
	t.spend -= cost
	t.nbees++
	return true
}

// spawnServed: a bee is spawned straight onto a rich field next to a hive when
// none of ours is close to it
func (t *Terra) spawnServed(p *bot.Planner, byCell map[arena.Coords]*fieldState, assigned []bool) {
	w := t.W
	for _, h := range w.Hives {
		var best *fieldState
		for k := range 6 {
			fs := byCell[bot.Neighbour(h, k)]
			if fs == nil || fs.taken || fs.bee >= 0 || fs.est-fs.floor < t.P.SpawnRich || w.EntityAt(fs.f.Coords) != nil {
				continue
			}
			d := w.DistTo(fs.f.Coords)
			near := false
			for i, b := range w.Bees {
				if !assigned[i] && !b.HasFlower && d.At(b.Coords) >= 0 && d.At(b.Coords) <= t.P.NearDist {
					near = true
					break
				}
			}
			if near {
				continue
			}
			if best == nil || fs.est > best.est {
				best = fs
			}
		}
		if best != nil && t.trySpawn(p, h, best.f.Coords, best.est-best.floor >= 3) {
			best.taken = true
			t.stats["spawnFirst"]++
		}
	}
}

func (t *Terra) planSpawns(p *bot.Planner, jobs []job, jobTaken []bool, remaining int) {
	w := t.W
	P := t.P
	cost := int(w.Rules.BeeCost)
	if remaining <= P.SpawnEnd || len(w.Hives) == 0 {
		return
	}
	reserve := 0
	if t.site != nil {
		reserve = int(w.Rules.HiveCost)
	}
	try := func(h arena.Coords, target arena.Coords, rich bool) bool {
		return t.trySpawn(p, h, target, rich)
	}
	// 1) pick jobs on fields next to a hive
	for kind := jobPick; kind <= jobKeep; kind++ {
		for j, jb := range jobs {
			if jobTaken[j] || jb.kind != kind || !jb.fs.served {
				continue
			}
			c := jb.fs.f.Coords
			for _, h := range w.Hives {
				if h.Distance(c) == 1 {
					rich := kind == jobPick && jb.fs.est-jb.fs.floor >= 3
					if kind == jobKeep && remaining < 120 {
						break
					}
					if try(h, c, rich) {
						jobTaken[j] = true
					}
					break
				}
			}
		}
	}
	// 2) workers for the richest open field no hive serves
	bestJ, bestScore := -1, 0.0
	var bestHive arena.Coords
	for j, jb := range jobs {
		if jobTaken[j] || jb.kind != jobPick || jb.fs.served {
			continue
		}
		avail := jb.fs.est - jb.fs.floor
		if avail < P.RemoteMin {
			continue
		}
		if P.WorkerSeen > 0 && (jb.fs.f.Inferred || int(w.Turn)-int(jb.fs.f.Seen) > P.WorkerSeen) {
			continue
		}
		d := w.DistTo(jb.fs.f.Coords)
		hb, hd := arena.Coords{}, -1
		for _, h := range w.Hives {
			if dd := hiveDist(d, h); dd >= 0 && (hd < 0 || dd < hd) {
				hb, hd = h, dd
			}
		}
		if hd < 0 || hd-1 > P.RemoteMax || remaining < 2*hd+10 || t.spawnAt[hb] {
			continue
		}
		score := float64(avail) / float64(hd+1)
		if bestJ < 0 || score > bestScore {
			bestJ, bestScore, bestHive = j, score, hb
		}
	}
	if bestJ >= 0 && t.nbees < P.MaxBees && t.spend >= cost && t.spend-cost >= reserve {
		k := "workerSeen"
		if !w.Visible(jobs[bestJ].fs.f.Coords) {
			k = "workerUnseen"
		}
		if int(w.Turn) >= 250 {
			k += "Late"
		}
		t.stats[k]++
		p.Spawn(bestHive, w.DistTo(jobs[bestJ].fs.f.Coords), bot.PrioSpawn)
		t.spawnAt[bestHive] = true
		t.spend -= cost
		t.nbees++
		jobTaken[bestJ] = true
	}
}

// hiveDist: distance from a hive (a blocked cell) along a distance field
func hiveDist(d bot.Distances, h arena.Coords) int {
	best := -1
	for k := range 6 {
		if v := d.At(bot.Neighbour(h, k)); v >= 0 && (best < 0 || v+1 < best) {
			best = v + 1
		}
	}
	return best
}

var ring2 = func() []arena.Coords {
	seen := map[arena.Coords]bool{{}: true}
	var out []arena.Coords
	for k := range 6 {
		n := bot.Neighbour(arena.Coords{}, k)
		seen[n] = true
	}
	for k := range 6 {
		n := bot.Neighbour(arena.Coords{}, k)
		for k2 := range 6 {
			m := bot.Neighbour(n, k2)
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out
}()

// planSite keeps or chooses the next hive site: the cell next to the most
// flowers (and future regrowth) not yet served by one of our hives
func (t *Terra) planSite(fields []*fieldState, byCell map[arena.Coords]*fieldState, enemyHomes []arena.Coords, regrowLeft func(int) int, remaining, openServed int, toHive bot.Distances) {
	w := t.W
	P := t.P
	turn := int(w.Turn)
	if len(w.Hives) == 0 || len(w.Hives) >= P.MaxHives || remaining < P.HiveEnd {
		t.site = nil
		return
	}
	if t.site != nil {
		e := w.EntityAt(*t.site)
		if (e != nil && !(e.Type == arena.BEE && e.Player == w.Player)) || w.StaticBlocked(bot.Idx(*t.site)) || w.Turn-t.since > 40 {
			t.site = nil
		}
	}
	if t.site == nil && !t.sealed && (len(w.Bees) < P.SaveBees || openServed > P.OpenServed || float64(len(w.Bees)) < P.BeesPerHive*float64(len(w.Hives))) {
		return
	}
	var empties []arena.Coords
	for _, b := range w.Bees {
		if !b.HasFlower {
			empties = append(empties, b.Coords)
		}
	}
	if len(empties) == 0 {
		return
	}
	reach := w.DistToAny(empties)
	value := func(fs *fieldState, at int) float64 {
		v := float64(fs.est-1) + P.HoldValue*float64(regrowLeft(at))
		if P.SiteSave {
			d := toHive.At(fs.f.Coords)
			if d < 0 {
				d = 10
			}
			v *= float64(d) / float64(d+1)
		}
		if !fs.side {
			v *= 1 + P.SiteContest
		}
		return v
	}
	var best *arena.Coords
	bestScore, curScore := 0.0, -1e9
	for i := range bot.GridSize {
		r := reach[i]
		if r < 0 {
			continue
		}
		c := bot.At(i)
		cell := w.CellAt(c)
		if (cell != bot.Empty && cell != bot.Field) || w.StaticBlocked(i) {
			continue
		}
		if e := w.EntityAt(c); e != nil && !(e.Type == arena.BEE && e.Player == w.Player) {
			continue
		}
		tooClose := false
		for _, h := range w.Hives {
			if h.Distance(c) < 2 {
				tooClose = true
				break
			}
		}
		for _, h := range enemyHomes {
			if h.Distance(c) <= P.EnemyGap {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}
		at := turn + int(r)
		score, walk := 0.0, 0
		for k := range 6 {
			n := bot.Neighbour(c, k)
			if w.CellAt(n).Walkable() {
				walk++
			}
			if fs := byCell[n]; fs != nil && !fs.served {
				score += value(fs, at)
			}
		}
		if walk < 2 || score <= 0 {
			continue
		}
		if fs := byCell[c]; fs != nil {
			score -= value(fs, at) + 1
		}
		if P.SiteNear > 0 {
			for _, o := range ring2 {
				m := arena.Coords{Row: c.Row + o.Row, Col: c.Col + o.Col}
				if fs := byCell[m]; fs != nil && !fs.served {
					score += P.SiteNear * value(fs, at)
				}
			}
		}
		score -= P.SiteWalk * float64(r)
		if t.site != nil && c == *t.site {
			curScore = score
		}
		if best == nil || score > bestScore {
			cc := c
			best, bestScore = &cc, score
		}
	}
	if t.site != nil {
		if best == nil || *best == *t.site || bestScore <= curScore*(1+P.SiteSwitch) {
			return
		}
		t.stats["siteSwitch"]++
	}
	if best != nil && bestScore >= P.SiteMin {
		t.site, t.since = best, w.Turn
		inferred := 0
		for _, fs := range fields {
			if fs.f.Inferred {
				inferred++
			}
		}
		t.log.Event(w.Turn, "site", map[string]any{"site": best.String(), "score": bestScore, "fields": len(fields), "inferred": inferred, "radius": w.Radius})
	}
}

func (t *Terra) record(turn int, fields []*fieldState) {
	if turn != 100 && turn != 150 && turn != 200 && turn != 300 && turn != 500 && turn != 800 {
		return
	}
	held, served := 0, 0
	for _, fs := range fields {
		if fs.served {
			served++
			if fs.bee >= 0 {
				held++
			}
		}
	}
	key := func(s string) string { return s + itoa(turn) }
	t.stats[key("served")] = float64(served)
	t.stats[key("held")] = float64(held)
	t.stats[key("bees")] = float64(len(t.W.Bees))
	t.stats[key("hives")] = float64(len(t.W.Hives))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
