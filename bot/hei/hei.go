// Package hei is our bot.
package hei

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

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
	// Our bees next to an enemy hive stay there (they block a door)
	ParkStay bool `json:"parkStay"`
	// Seal only while we know at most this many enemy hives (0: no limit)
	SealMaxEnemyHives int `json:"sealMaxEnemyHives"`
	// Stop building walls after ordering this many in total (0: no limit)
	WallBudget int `json:"wallBudget"`
	// At most this many of our bees stay parked next to enemy hives (0: no limit)
	ParkMax int `json:"parkMax"`
	// Park only in games with at most this many players (0: always)
	ParkMaxPlayers int `json:"parkMaxPlayers"`
	// Rush: from turn 0, RushBees bees park on the free cells around the enemy's
	// home hive (before it can afford an expansion); parked bees wall the
	// neighbouring ring cells when we have flowers. RushFillAfter: once we have
	// this many bees, send more until the ring is full (0: never).
	RushBees       int `json:"rushBees"`
	RushMaxPlayers int `json:"rushMaxPlayers"`
	RushFillAfter  int `json:"rushFillAfter"`
	RushStop       int `json:"rushStop"`
	RushKeep       int `json:"rushKeep"`    // bees that never rush (the economy)
	RushTargets    int `json:"rushTargets"` // nearest enemy home hives rushed (default 1)
	// Walls built by parked rushers: at most this many (0: no limit)
	RushWallBudget int `json:"rushWallBudget"`
	// Adaptive walls: from RushJudgeTurn, stop walling if the enemy home ring was
	// fully closed in less than RushMinLock of the last 40 turns (0: never stop)
	RushJudgeTurn int     `json:"rushJudgeTurn"`
	RushMinLock   float64 `json:"rushMinLock"`
	// Failing lock: from RushFailTurn, if we saw at least RushFailDeliveries enemy
	// deliveries at the locked home hive in the last 30 turns, stop rush walls
	// (and with RushFailRelease, send the rushers back to the economy)
	RushFailTurn       int  `json:"rushFailTurn"`
	RushFailDeliveries int  `json:"rushFailDeliveries"`
	RushFailRelease    bool `json:"rushFailRelease"`
	// ... or escalate: fill the ring with bees (no more walls), up to
	// RushFillMax rushers in total
	RushFailFill bool `json:"rushFailFill"`
	RushFillMax  int  `json:"rushFillMax"`
	// Defended ring: if an empty enemy bee stays on the same cell of its home
	// ring for RushDefendStay turns in a row before RushDefendBy, abandon the
	// rush for the rest of the game (0: never)
	RushDefendStay int `json:"rushDefendStay"`
	RushDefendBy   int `json:"rushDefendBy"`
	// After abandoning the rush: no ordinary sealing, no parking (pure economy)
	AbortEconomy bool `json:"abortEconomy"`
	// Broken walls: abandon the rush once the enemy destroyed this many of our
	// walls on its home ring before turn RushBrokenBy (0: never; 0 turn: any time).
	// On abandoning, the profile "<players>a" (if any) is applied on top.
	RushBrokenAbort int `json:"rushBrokenAbort"`
	RushBrokenBy    int `json:"rushBrokenBy"`
	// ... and only within this many turns after our first wall on that ring (0: no limit)
	RushBrokenWindow int `json:"rushBrokenWindow"`
	// ... and never if an enemy wall stood on our home ring before this turn
	// (a rival rush locking us too: keep our lock) (0: no condition)
	RushRivalTurn int `json:"rushRivalTurn"`
	RushRivalStay int `json:"rushRivalStay"`
	// Lost walls: once this many of our walls on the enemy home ring were destroyed
	// in total, build a wall there only when at least RushLostReserve flowers remain
	// after paying (0: no limit)
	RushLostStop    int `json:"rushLostStop"`
	RushLostReserve int `json:"rushLostReserve"`
	// Escaped lock: once we see an enemy hive that is not a base before turn
	// RushExpandBy, abandon the rush (profile "<players>a"), or with
	// RushExpandKeep keep the rushers where they are and apply profile "<players>e"
	RushExpandBy   int  `json:"rushExpandBy"`
	RushExpandKeep bool `json:"rushExpandKeep"`
	// Per-format overrides: "2", "3", "4", "6" -> parameters applied on top of
	// these once the number of players is known (first turn)
	Profiles map[string]json.RawMessage `json:"profiles,omitempty"`
}

// defaultConfig is the configuration that won in the lab (profiles included)
const defaultConfig = `{"expand": true, "maxPlayers": 2, "sealedUnseal": true, "unsealMaxPlayers": 2, "evade": true, "safeCarry": true, "escort": true, "huntRadius": 3, "wallBudget": 25, "parkMax": 4, "rushBees": 3, "profiles": {"3": {"parkStay": false, "maxBees": 24, "expand": true, "raceDeadFields": 3, "maxHives": 5, "siteCluster": 3, "siteWalk": 1.0, "expandMinGain": 25, "expandStart": 45, "expandStop": 200, "expandReserve": 0, "expandSave": true, "expandAfterBees": 5, "beesPerHive": 5, "minBees": 6, "beesPerField": 1.2, "spawnStopTurn": 160, "spawnPayback": 1.0, "spawnModel": true, "fieldFloor": 0, "siteOnField": true, "siteAdj": 1.0}, "4": {"parkStay": false, "maxBees": 24, "expand": true, "raceDeadFields": 3, "maxHives": 5, "siteCluster": 3, "siteWalk": 1.0, "expandMinGain": 25, "expandStart": 45, "expandStop": 200, "expandReserve": 0, "expandSave": true, "expandAfterBees": 5, "beesPerHive": 5, "minBees": 6, "beesPerField": 1.2, "spawnStopTurn": 160, "eagerSidestep": true, "spawnPayback": 1.0, "spawnModel": true}, "6": {"parkStay": false, "maxBees": 12, "expand": false, "raceDeadFields": 3, "eagerSidestep": true}, "2a": {"maxBees": 24, "raceDeadFields": 3, "maxHives": 5, "siteCluster": 3, "siteWalk": 1.0, "expandMinGain": 25, "expandStart": 45, "expandStop": 300, "expandReserve": 0, "expandSave": true, "expandAfterBees": 5, "beesPerHive": 5, "minBees": 6, "beesPerField": 1.2, "spawnStopTurn": 250, "expand": true, "sealBees": 0, "parkStay": false, "spawnMinShare": 12}}, "rushBrokenAbort": 4, "rushBrokenBy": 100, "rushBrokenWindow": 25}`

func Defaults() Params {
	p := Params{EconomyParams: EconomyDefaults(), SealBees: 1, SealStart: 0, SealStop: 1000, Reserve: 0, Park: true, ParkStay: true,
		RushMaxPlayers: 2, RushStop: 1000, RushKeep: 1}
	if err := json.Unmarshal([]byte(defaultConfig), &p); err != nil {
		panic(err)
	}
	return p
}

type Hei struct {
	P         Params
	F         *Forager
	walls     int    // walls ordered so far (ordinary sealing)
	rushWalls int    // walls ordered by parked rushers
	lockHist  []bool // per turn: was the enemy home ring fully closed
	// Enemy deliveries seen at the locked home hive
	prevCarriers  map[arena.Coords]bool
	delivHist     []int
	delivTotal    int
	delivAfter40  int
	deliv40to100  int
	lockFailed    bool
	failTurn      int
	emptyStay     map[arena.Coords]int
	aborted       bool
	abortTurn     int
	ringWalls     map[arena.Coords]bool // our walls seen on the enemy home ring last turn
	brokenWalls   int
	firstRingWall int  // turn we first saw one of our walls on the enemy home ring (0: not yet)
	rivalRush     bool // an enemy wall stood on our home ring before RushRivalTurn
	rivalStay     map[arena.Coords]int
	escaped       int                   // turn we saw an enemy hive that is not a base (0: not yet)
	lostRing      map[arena.Coords]bool // our walls seen on the enemy home ring last turn (all game)
	lostWalls     int                   // ... destroyed so far
	profile       bool                  // the per-format profile was applied
}

// applyProfile overrides the parameters with the profile of this format
func (s *Hei) applyProfile(players int) {
	s.profile = true
	s.applyNamed(strconv.Itoa(players))
}

// applyNamed overrides the parameters with the named profile, if any
func (s *Hei) applyNamed(name string) {
	raw, ok := s.P.Profiles[name]
	if !ok {
		return
	}
	p := s.P
	if err := bot.DecodeParams(raw, &p); err != nil {
		return // validated at creation
	}
	s.P = p
	s.F.P = p.EconomyParams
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
	return &Hei{P: p, F: NewWith(p.EconomyParams, env)}, p, nil
}

func (s *Hei) Summary() map[string]any {
	out := s.F.Summary()
	out["enemyDeliveriesSeen"] = s.delivTotal
	out["enemyDeliveriesAfter40"] = s.delivAfter40
	out["enemyDeliveries40to100"] = s.deliv40to100
	out["rushWalls"] = s.rushWalls
	out["lockFailTurn"] = s.failTurn
	out["rushAbortTurn"] = s.abortTurn
	out["rushBrokenWalls"] = s.brokenWalls
	out["rushEscapedTurn"] = s.escaped
	out["rushLostWalls"] = s.lostWalls
	return out
}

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
	if !s.profile {
		s.applyProfile(view.NumPlayers)
	}
	p := bot.NewPlanner(w, f.Rng())
	turn := int(w.Turn)

	f.ExtraBees = 0
	isBase := map[arena.Coords]bool{}
	for _, b := range w.EnemyBases {
		isBase[b] = true
	}
	rushing := s.P.RushBees > 0 && turn < s.P.RushStop && (s.P.RushMaxPlayers == 0 || w.NumPlayers <= s.P.RushMaxPlayers)
	// A defended home ring (enemy bees parked on it) cannot be locked: give up the rush
	if rushing && !s.aborted && s.P.RushDefendStay > 0 && turn < s.P.RushDefendBy && len(w.EnemyBases) > 0 {
		target := w.EnemyBases[0]
		for _, b := range w.EnemyBases[1:] {
			if b.Distance(w.StartHive) < target.Distance(w.StartHive) {
				target = b
			}
		}
		if s.emptyStay == nil {
			s.emptyStay = map[arena.Coords]int{}
		}
		for k := range 6 {
			c := bot.Neighbour(target, k)
			e := w.EntityAt(c)
			if w.Visible(c) && e != nil && e.Type == arena.BEE && e.Player != w.Player && !e.HasFlower {
				s.emptyStay[c]++
				if s.emptyStay[c] >= s.P.RushDefendStay {
					s.aborted, s.abortTurn = true, turn
				}
			} else {
				s.emptyStay[c] = 0
			}
		}
	}
	// A rival rush: an enemy wall on our home ring early in the game
	// (or an enemy bee parked there for RushRivalStay turns in a row)
	if !s.rivalRush && turn < s.P.RushRivalTurn {
		if s.rivalStay == nil {
			s.rivalStay = map[arena.Coords]int{}
		}
		for k := range 6 {
			c := bot.Neighbour(w.StartHive, k)
			e := w.EntityAt(c)
			switch {
			case e != nil && e.Player != w.Player && e.Type == arena.WALL:
				s.rivalRush = true
			case e != nil && e.Player != w.Player && e.Type == arena.BEE:
				s.rivalStay[c]++
				if s.P.RushRivalStay > 0 && s.rivalStay[c] >= s.P.RushRivalStay {
					s.rivalRush = true
				}
			default:
				s.rivalStay[c] = 0
			}
		}
	}
	// Broken walls: the enemy destroys our walls on its home ring
	if rushing && !s.aborted && s.P.RushBrokenAbort > 0 && (s.P.RushBrokenBy == 0 || turn < s.P.RushBrokenBy) &&
		(s.P.RushBrokenWindow == 0 || s.firstRingWall == 0 || turn <= s.firstRingWall+s.P.RushBrokenWindow) && len(w.EnemyBases) > 0 {
		target := w.EnemyBases[0]
		for _, b := range w.EnemyBases[1:] {
			if b.Distance(w.StartHive) < target.Distance(w.StartHive) {
				target = b
			}
		}
		now := map[arena.Coords]bool{}
		for k := range 6 {
			c := bot.Neighbour(target, k)
			if !w.Visible(c) {
				if s.ringWalls[c] {
					now[c] = true // unseen: keep it
				}
				continue
			}
			e := w.EntityAt(c)
			if e != nil && e.Type == arena.WALL && e.Player == w.Player {
				now[c] = true
				if s.firstRingWall == 0 {
					s.firstRingWall = turn
				}
			} else if s.ringWalls[c] {
				s.brokenWalls++
			}
		}
		s.ringWalls = now
		if s.brokenWalls >= s.P.RushBrokenAbort && !s.rivalRush {
			s.aborted, s.abortTurn = true, turn
			s.applyNamed(strconv.Itoa(w.NumPlayers) + "a")
		}
	}
	// Lost walls (all game): our walls on the enemy home ring that disappeared
	if rushing && !s.aborted && len(w.EnemyBases) > 0 {
		target := w.EnemyBases[0]
		for _, b := range w.EnemyBases[1:] {
			if b.Distance(w.StartHive) < target.Distance(w.StartHive) {
				target = b
			}
		}
		now := map[arena.Coords]bool{}
		for k := range 6 {
			c := bot.Neighbour(target, k)
			if !w.Visible(c) {
				if s.lostRing[c] {
					now[c] = true
				}
				continue
			}
			e := w.EntityAt(c)
			if e != nil && e.Type == arena.WALL && e.Player == w.Player {
				now[c] = true
			} else if s.lostRing[c] {
				s.lostWalls++
			}
		}
		s.lostRing = now
	}
	// Escaped lock: the enemy built a hive away from its base
	if rushing && !s.aborted && s.escaped == 0 && turn < s.P.RushExpandBy {
		for _, c := range bot.SortedCoords(w.EnemyHives) {
			if w.EnemyHives[c] >= 0 && !isBase[c] {
				s.escaped = turn
				if s.P.RushExpandKeep {
					s.applyNamed(strconv.Itoa(w.NumPlayers) + "e")
				} else {
					s.aborted, s.abortTurn = true, turn
					s.applyNamed(strconv.Itoa(w.NumPlayers) + "a")
				}
				break
			}
		}
	}
	if s.aborted {
		rushing = false
		if s.P.AbortEconomy {
			s.P.SealBees, s.P.ParkStay = 0, false
		}
	}
	budget := int(w.Resources)
	// How often the enemy home ring was fully closed lately (adaptive walls)
	wallsUseful := true
	if rushing && len(w.EnemyBases) > 0 {
		target := w.EnemyBases[0]
		for _, b := range w.EnemyBases[1:] {
			if b.Distance(w.StartHive) < target.Distance(w.StartHive) {
				target = b
			}
		}
		closed := true
		for k := range 6 {
			c := bot.Neighbour(target, k)
			if !w.CellAt(c).Walkable() {
				continue
			}
			e := w.EntityAt(c)
			if e == nil || !(e.Type == arena.WALL || (e.Type == arena.BEE && e.Player == w.Player)) {
				closed = false
			}
		}
		// Deliveries: an enemy bee next to its home hive that carried a flower
		// last turn and is still there without one
		deliv := 0
		carriers := map[arena.Coords]bool{}
		for k := range 6 {
			c := bot.Neighbour(target, k)
			e := w.EntityAt(c)
			if e == nil || e.Type != arena.BEE || e.Player == w.Player {
				continue
			}
			if e.HasFlower {
				carriers[c] = true
			} else if s.prevCarriers[c] {
				deliv++
			}
		}
		s.prevCarriers = carriers
		s.delivHist = append(s.delivHist, deliv)
		if len(s.delivHist) > 30 {
			s.delivHist = s.delivHist[1:]
		}
		s.delivTotal += deliv
		if turn >= 40 {
			s.delivAfter40 += deliv
		}
		if turn >= 40 && turn < 100 {
			s.deliv40to100 += deliv
		}
		recent := 0
		for _, d := range s.delivHist {
			recent += d
		}
		if !s.lockFailed && s.P.RushFailDeliveries > 0 && turn >= s.P.RushFailTurn && recent >= s.P.RushFailDeliveries {
			s.lockFailed, s.failTurn = true, turn
		}
		if s.lockFailed {
			wallsUseful = false
		}
		s.lockHist = append(s.lockHist, closed)
		if len(s.lockHist) > 40 {
			s.lockHist = s.lockHist[1:]
		}
		if s.P.RushMinLock > 0 && turn >= s.P.RushJudgeTurn {
			n := 0
			for _, c := range s.lockHist {
				if c {
					n++
				}
			}
			wallsUseful = float64(n)/float64(len(s.lockHist)) >= s.P.RushMinLock
		}
	}
	// Our bees already standing next to an enemy hive block it for good: they
	// stay (around a home hive while rushing: always, and they wall the ring)
	parkedOthers := 0
	for _, h := range Targets(w) {
		if s.aborted && isBase[h] {
			continue // the rush was abandoned: our bees there go back to work
		}
		base := rushing && isBase[h] && !(s.lockFailed && s.P.RushFailRelease)
		if !base && (!s.P.ParkStay || (s.P.ParkMaxPlayers > 0 && w.NumPlayers > s.P.ParkMaxPlayers)) {
			continue
		}
		for k := range 6 {
			c := bot.Neighbour(h, k)
			e := w.EntityAt(c)
			if e == nil || e.Type != arena.BEE || e.Player != w.Player || p.Has(c) {
				continue
			}
			if !base {
				if s.P.ParkMax > 0 && parkedOthers >= s.P.ParkMax {
					continue
				}
				parkedOthers++
			}
			f.ExtraBees++
			rationed := s.P.RushLostStop > 0 && s.lostWalls >= s.P.RushLostStop && budget-int(w.Rules.WallCost) < s.P.RushLostReserve
			if base && wallsUseful && !rationed && budget >= int(w.Rules.WallCost) && (s.P.RushWallBudget == 0 || s.rushWalls < s.P.RushWallBudget) {
				// Wall a neighbouring free ring cell
				walled := false
				for j := range 6 {
					n := bot.Neighbour(c, j)
					if n.Distance(h) == 1 && w.CellAt(n).Walkable() && w.EntityAt(n) == nil {
						p.Act(arena.Order{Type: arena.BUILD_WALL, Coords: c, Direction: bot.Dirs[j]}, 12)
						budget -= int(w.Rules.WallCost)
						s.rushWalls++
						walled = true
						break
					}
				}
				if walled {
					continue
				}
			}
			p.Stay(c)
		}
	}
	// Rush: send bees to the free cells around the enemy home hive
	if rushing && s.P.RushTargets <= 1 && len(w.EnemyBases) > 0 && !(s.lockFailed && s.P.RushFailRelease) {
		target := w.EnemyBases[0]
		for _, b := range w.EnemyBases[1:] {
			if b.Distance(w.StartHive) < target.Distance(w.StartHive) {
				target = b
			}
		}
		var open []arena.Coords
		parked := 0
		for k := range 6 {
			c := bot.Neighbour(target, k)
			if !w.CellAt(c).Walkable() {
				continue
			}
			e := w.EntityAt(c)
			switch {
			case e != nil && e.Type == arena.BEE && e.Player == w.Player:
				parked++
			case e != nil && e.Type == arena.WALL:
			default:
				open = append(open, c)
			}
		}
		want := s.P.RushBees
		if s.P.RushFillAfter > 0 && len(w.Bees) >= s.P.RushFillAfter {
			want = parked + len(open)
		}
		if s.lockFailed && s.P.RushFailFill {
			want = parked + len(open)
			if s.P.RushFillMax > 0 {
				want = min(want, s.P.RushFillMax)
			}
		}
		free := 0
		for _, bee := range w.Bees {
			if !p.Has(bee.Coords) {
				free++
			}
		}
		need := min(want-parked, len(open), free-s.P.RushKeep)
		if need > 0 {
			f.ExtraBees += need
			toRing := w.DistOptimistic(open)
			bees := slices.Clone(w.Bees)
			slices.SortStableFunc(bees, func(a, b bot.Unit) int { return toRing.At(a.Coords) - toRing.At(b.Coords) })
			taken := map[arena.Coords]bool{}
			for _, bee := range bees {
				if need == 0 {
					break
				}
				if bee.HasFlower || p.Has(bee.Coords) || toRing.At(bee.Coords) < 0 {
					continue
				}
				// Its own free ring cell, the nearest not taken
				best, bestD := arena.Coords{}, -1
				var bestField bot.Distances
				for _, c := range open {
					d := w.DistOptimistic([]arena.Coords{c})
					if dd := d.At(bee.Coords); dd >= 0 && !taken[c] && (bestD < 0 || dd < bestD) {
						best, bestD, bestField = c, dd, d
					}
				}
				if bestD < 0 {
					continue
				}
				taken[best] = true
				need--
				// One step down the optimistic field (it may cross unexplored cells)
				step, stepD := -1, bestD
				for _, k := range s.F.Rng().Perm(6) {
					n := bot.Neighbour(bee.Coords, k)
					if d := bestField.At(n); d >= 0 && d < stepD && w.EntityAt(n) == nil {
						step, stepD = k, d
					}
				}
				if step < 0 || !p.MoveNow(bee.Coords, step, bot.PrioMove) {
					p.Stay(bee.Coords)
				}
			}
		}
	}
	// Rush: send bees to the free cells around the nearest enemy home hives
	// (RushTargets of them, RushBees bees each), handed out round-robin
	if rushing && s.P.RushTargets > 1 && len(w.EnemyBases) > 0 && !(s.lockFailed && s.P.RushFailRelease) {
		targets := slices.Clone(w.EnemyBases)
		slices.SortStableFunc(targets, func(a, b arena.Coords) int {
			return a.Distance(w.StartHive) - b.Distance(w.StartHive)
		})
		targets = targets[:min(max(1, s.P.RushTargets), len(targets))]
		type tinfo struct {
			open []arena.Coords
			need int
		}
		var infos []tinfo
		total := 0
		for ti, target := range targets {
			var open []arena.Coords
			parked := 0
			for k := range 6 {
				c := bot.Neighbour(target, k)
				if !w.CellAt(c).Walkable() {
					continue
				}
				e := w.EntityAt(c)
				switch {
				case e != nil && e.Type == arena.BEE && e.Player == w.Player:
					parked++
				case e != nil && e.Type == arena.WALL:
				default:
					open = append(open, c)
				}
			}
			want := s.P.RushBees
			if s.P.RushFillAfter > 0 && len(w.Bees) >= s.P.RushFillAfter {
				want = parked + len(open)
			}
			if ti == 0 && s.lockFailed && s.P.RushFailFill {
				want = parked + len(open)
				if s.P.RushFillMax > 0 {
					want = min(want, s.P.RushFillMax)
				}
			}
			need := max(0, min(want-parked, len(open)))
			infos = append(infos, tinfo{open, need})
			total += need
		}
		free := 0
		for _, bee := range w.Bees {
			if !p.Has(bee.Coords) {
				free++ // carriers count as the economy kept at home
			}
		}
		left := free - s.P.RushKeep
		if total > 0 && left > 0 {
			f.ExtraBees += min(total, left)
			fields := map[arena.Coords]bot.Distances{}
			field := func(c arena.Coords) bot.Distances {
				if d, ok := fields[c]; ok {
					return d
				}
				d := w.DistOptimistic([]arena.Coords{c})
				fields[c] = d
				return d
			}
			taken := map[arena.Coords]bool{}
			for progress := true; progress && left > 0; {
				progress = false
				for i := range infos {
					if infos[i].need <= 0 || left <= 0 {
						continue
					}
					// The nearest free bee to one of this target's free cells
					var bestBee, bestCell arena.Coords
					bestD := -1
					for _, c := range infos[i].open {
						if taken[c] {
							continue
						}
						d := field(c)
						for _, bee := range w.Bees {
							if bee.HasFlower || p.Has(bee.Coords) {
								continue
							}
							if dd := d.At(bee.Coords); dd >= 0 && (bestD < 0 || dd < bestD) {
								bestBee, bestCell, bestD = bee.Coords, c, dd
							}
						}
					}
					if bestD < 0 {
						infos[i].need = 0
						continue
					}
					taken[bestCell] = true
					infos[i].need--
					left--
					progress = true
					// One step down the optimistic field (it may cross unexplored cells)
					d := field(bestCell)
					step, stepD := -1, bestD
					for _, k := range s.F.Rng().Perm(6) {
						n := bot.Neighbour(bestBee, k)
						if dd := d.At(n); dd >= 0 && dd < stepD && w.EntityAt(n) == nil {
							step, stepD = k, dd
						}
					}
					if step < 0 || !p.MoveNow(bestBee, step, bot.PrioMove) {
						p.Stay(bestBee)
					}
				}
			}
		}
	}
	seenEnemyHives := 0
	for _, pl := range w.EnemyHives {
		if pl >= 0 || w.Radius > 0 {
			seenEnemyHives++
		}
	}
	tooMany := s.P.SealMaxEnemyHives > 0 && seenEnemyHives > s.P.SealMaxEnemyHives*max(1, w.NumPlayers-1)
	overBudget := s.P.WallBudget > 0 && s.walls >= s.P.WallBudget
	if !rushing && turn >= s.P.SealStart && turn < s.P.SealStop && !tooMany && !overBudget && (s.P.MaxPlayers == 0 || w.NumPlayers <= s.P.MaxPlayers) {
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
							s.walls++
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
