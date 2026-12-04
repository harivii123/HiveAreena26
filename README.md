# HiveAreena26

Our entry for **Hive Arena 2026**, Hive Helsinki's bot competition, with the tools used to build and test it.

Read this README before any work on the bot. It holds the rules of the game, the intricacies of the
engine (each one checked by a test against the official code), the facts about maps, the ladder's
mechanics, and how to use the tools. It is kept up to date whenever a rule, an intricacy or a tool
changes.

- **Team HEI-BOT** (Hari, Eyob, Irina). Ladder identifier `heibote64053` (the name our bot plays under).
- **Ladder opens 2026-11-30 at 10:00 (Helsinki). Mock final: 2026-12-06. Final: 2026-12-13.**
- `gameHostRepo/` is an **untouched copy** of the official repository (`github.com/hivehelsinki/hive-arena`,
  copied 2026-11-28). Everything else is ours. Official docs: [gameHostRepo/readme.md](gameHostRepo/readme.md),
  [rules](gameHostRepo/docs/rules.md), [API](gameHostRepo/docs/API.md), [ladder](gameHostRepo/docs/ladder.md),
  [Docker contract](gameHostRepo/docs/docker.md).

## Contents

1. [The game](#1-the-game)
2. [Engine intricacies](#2-engine-intricacies-verified-by-tests)
3. [Maps](#3-maps)
4. [Coordinates and directions](#4-coordinates-and-directions)
5. [Playing a game: protocol and timing](#5-playing-a-game-protocol-and-timing)
6. [The ladder](#6-the-ladder)
7. [Repository and tools](#7-repository-and-tools)
8. [Versions](#8-versions)

## 1. The game

A turn-based strategy game on a hexagonal map. Each player starts with **1 hive, 3 bees and 0 flowers**.
Bees take flowers from **fields** and deliver them to their **hives**. Flowers pay for new bees, hives
and wax walls. All players give their orders **at the same time**, every turn, and see only what is
near their own units. **After 1000 turns, the player with the most flowers in stock wins** (tied players
all win). The game ends earlier if no flower is left on any field and no bee carries one.

### Terrain and entities

- Terrain (static for the whole game): `EMPTY`, `ROCK` (impassable, cannot be built on), `FIELD`
  (holds flowers).
- Entities: `BEE` (moves, may carry **one** flower), `HIVE` (spawns bees), `WALL` (blocks movement).
  **One entity per cell.**

### Orders

| Order | Unit | Effect |
|---|---|---|
| `MOVE` dir | bee | one step; fails if the target is rock, outside the map or occupied |
| `FORAGE` | bee | not carrying: take 1 flower from the field it stands on. Carrying and next to one of its own hives: deliver it (+1 flower in stock) |
| `BUILD_WALL` dir | bee | wall on the adjacent cell, costs 1 |
| `BUILD_HIVE` | bee | the bee becomes a hive on its cell, costs 16 |
| `ATTACK` dir | bee | wall: destroyed 1 time in 6. Bee: stunned 1 time in 2 (cannot act for the rest of the turn; loses its flower to the attacker) |
| `SPAWN` dir | hive | new bee on the adjacent cell, costs 6 |

Directions: `E`, `NE`, `NW`, `W`, `SW`, `SE`. Costs are paid when the order runs; without enough
flowers the order fails.

### Order resolution

Each unit acts **at most once per turn**. Orders run in **rounds**: round N gathers every player's Nth
order and runs them in a random order. A player's own orders therefore always run in the order sent,
interleaved with the others' at random.

### Fields

A field starts with 8 flowers. Every 40 turns, a field that has flowers left and is not full regains
one. **An emptied field stays empty for the rest of the game.**

### Values (`state.rules`, read them from the state rather than hard-coding)

| Value | Amount |
|---|---|
| Bee / hive / wall cost | 6 / 16 / 1 flowers |
| Field: initial and maximum content | 8 flowers |
| Field regrowth | +1 every 40 turns, only if not empty |
| Field of view | 4 hexes from any own entity |
| Wall destroyed per attack | 1 in 6 |
| Bee stunned per attack | 1 in 2 |
| Game length | 1000 turns at most |

## 2. Engine intricacies (verified by tests)

Read from the engine's code (`gameHostRepo/arena/game.go`) and checked by
[enginefacts/](enginefacts/) (`go test ./enginefacts`). If the organisers change the engine, these
tests fail: update this section and the bots.

| # | Intricacy | Test |
|---|---|---|
| 1 | **A failed order still uses up the unit's action** (blocked move, not enough flowers, nothing to forage, attack on an empty cell): there is no fallback order for the same unit in the same turn. | `TestFailedOrderUsesTheAction`, `TestAttackEmptyCell` |
| 2 | An **invalid** order (unknown type, missing or unknown direction) does **not** use up the action. | `TestInvalidOrderKeepsTheAction` |
| 3 | A player's orders run in the order sent: a bee can enter a cell another of its bees left **earlier** in the same turn, not later. | `TestOwnOrdersRunInSequence` |
| 4 | **A bee spawned this turn can act this turn** (with a later order addressed to its cell). | `TestSpawnedBeeActsSameTurn` |
| 5 | **A hive built this turn can spawn this turn.** | `TestNewHiveSpawnsSameTurn` |
| 6 | Building a hive with a bee that carries a flower **loses the flower**. | `TestBuildHiveLosesCarriedFlower` |
| 7 | A hive can be built **on a field**: the field keeps its flowers but nobody can forage it any more. | `TestHiveOnFieldBlocksIt` |
| 8 | Delivery works next to **any** of the player's own hives, never an enemy's. | `TestDeliveryNeedsOwnHive` |
| 9 | On a field next to its hive, a carrying bee's `FORAGE` **delivers** (it does not pick a second flower). | `TestDeliveryBeforePickup` |
| 10 | Regrowth happens at turns 40, 80, …, 960 (and 1000, too late to matter), only for fields that are neither empty nor full. | `TestRegrowth` |
| 11 | **Hives cannot be destroyed**: attacking one does nothing. | `TestHivesCannotBeDestroyed` |
| 12 | Walls are destroyed 1 attack in 6, whoever owns them. | `TestWallDestroyRate` |
| 13 | A stun stops a bee that has **not acted yet** this turn (1 in 2). | `TestStunPreventsLaterAction` |
| 14 | **Docs vs code:** the official rules say a stun does nothing to a bee that already acted, but in the engine **a successful stun always takes the target's flower, even if the target already acted** this turn. Only the "cannot act" part depends on order. | `TestStealEvenAfterTargetActed` |
| 15 | If the attacker already carries a flower, a successful stun **destroys** the target's flower (nobody gets it). | `TestStealWithFullHandsDestroysFlower` |
| 16 | Attacks have no owner check: a bee can attack (and stun) its own bees and walls. | `TestAttackOwnBee` |
| 17 | **Walls give vision**: a player sees every hex within 4 of any of its entities, walls included. Other players' flower counts read as 0. | `TestVision` |
| 18 | The game ends early once no field has flowers and no bee carries one; ties share the win. | `TestEarlyEnd`, `TestMaxTurnsAndTies` |
| 19 | Spawning into an occupied cell fails and costs nothing; spending without enough flowers fails. | `TestSpawnBlocked`, `TestNotEnoughResources` |

Server-side facts (from `gameHostRepo/server`, not testable in the engine alone):

- A turn ends as soon as every player has posted (on the ladder: no minimum duration), or after **2 s**.
- Orders can be posted again during the same turn: the last post replaces the previous one (time is
  charged from the turn's start to the **first** post).
- At most **2 × (own bees + hives) + 16** orders per turn, 1 MB payload; more → the whole post is
  rejected (400). Walls do not count.
- Orders for another turn are rejected (400): late orders are lost.
- `/game` answers 400 "Game has not started" until every player has joined.

## 3. Maps

Generated by the official generator for each game (`arena/mapgen.go`), checked by
`TestRandomMaps` and measured with `go run ./cmd/mapstats` (500 maps per format):

- A hexagon, **exactly fair**: every feature is copied by rotations (2, 3, 6 players) or mirrors
  (4 players), so every base sees the same distances to every field and rock. 5-player games do not
  exist on the ladder.
- Each base: a hive 1–3 hexes from the edge, its 3 bees on the neighbouring cells closest to the
  centre, empty ground on the 6 cells around it, no rock within 3 hexes, and a **home cluster of 3–5
  fields 2–4 hexes away**. Other clusters (2–6 fields) are spread elsewhere, never within 4 of a base.
  Closed pockets are filled with rock: every walkable cell is reachable from the bases.
- At least 8 fields per player. Map seeds are reproducible: `random:<seed>` is always the same map.

| Players | Radius | Cells | Fields (per player) | Rocks | Nearest field | Fields ≤ 4 / ≤ 8 from base | Nearest enemy base |
|---|---|---|---|---|---|---|---|
| 1 | 6–8 | 127–217 | 13–51 (29) | ~9% | 2–4 | 4.8 / 17.9 | – |
| 2 | 8–10 | 217–331 | 20–80 (24) | ~9% | 2–4 | 5.2 / 21.3 | 10–18 (14) |
| 3 | 10–12 | 331–469 | 30–114 (24) | ~9% | 2–4 | 5.2 / 22.8 | 11–22 (16) |
| 4 | 11–13 | 397–547 | 40–132 (20) | ~9% | 2–4 | 5.3 / 21.9 | 8–16 (11) |
| 6 | 12–14 | 469–631 | 48–174 (18) | ~9% | 2–4 | 5.9 / 26.2 | 9–13 (11) |

Fields cover 9–29% of the cells (mean ~18%); rocks 0–33% (mean ~9%). Parenthesised values are means.

## 4. Coordinates and directions

The API uses **doubled coordinates, pointy-top hexes**, as strings `"row,col"`
([redblobgames](https://www.redblobgames.com/grids/hexagons/)). On every map `row + col` is even.

| Direction | Offset (row, col) |
|---|---|
| E | (0, +2) |
| NE | (−1, +1) |
| NW | (−1, −1) |
| W | (0, −2) |
| SW | (+1, −1) |
| SE | (+1, +1) |

Distance: `drow + max(0, (dcol − drow) / 2)` with `drow = |Δrow|`, `dcol = |Δcol|`.
A hex within sight of one of our entities but absent from the view is **outside the map**.

## 5. Playing a game: protocol and timing

Agent loop ([API](gameHostRepo/docs/API.md)): `GET /join?id&name` → `{id, token}`; open
`/ws?id` (a message `{turn, gameOver}` when each turn starts); each turn `GET /game?id&token`
(our view) → think → `POST /orders?id&token&turn` with a JSON array of
`{type, coords, direction}`. Exit once `gameOver` is true.

- **2 s per turn**, and a **5-minute total budget** per game on the ladder (from each turn's start to our
  post; a turn without orders counts 2 s). Using it up forfeits the game (last place). The budget is an
  average of 300 ms per turn.
- On the ladder the server runs in dev mode: turns are as fast as the bots.

## 6. The ladder

From [ladder.md](gameHostRepo/docs/ladder.md), [docker.md](gameHostRepo/docs/docker.md) and the
ladder's code (`gameHostRepo/ladder`):

- **Registration**: a pull request adding the team to `teams.json` in `hivehelsinki/hive-arena-teams`
  (`{"name", "repo", "members"}`). The repository must be public, `https://`. The team's identifier
  (lowercase letters/digits + 6 hex digits of a hash of the name) is the name the bot plays under;
  changing the name makes a new team.
- **Submitting**: push a tag on a commit of `main`. The ladder plays **the tag whose commit has the most
  recent commit date** among tags on `main`, built within ~15 minutes.
- **Rolling back**: tagging an older commit does **not** roll back (its commit date is older). Make a new
  commit that restores the old version, then tag it.
- **Build**: `docker build` from the repository root with our [Dockerfile](Dockerfile); 10-minute limit,
  image under 2 GB. Then a **smoke test**: a 1-player game played to the end. A version that fails to
  build or the smoke test never plays (the previous one keeps playing).
- **Running**: one container per game, no arguments, env `ARENA_HOST`, `ARENA_GAME_ID` (private ID of
  our seat: use it everywhere), `ARENA_NAME`. **1 CPU, 256 MB, limited processes, read-only filesystem
  except `/tmp`, uid 65534, no network except the game server.** Exit 0 after the game.
- **Failures**: crashing, not joining (1 minute) or using up the time budget ranks **last**. Failing the
  last 5 matches with the same commit benches the team until a new tag.
- **Output**: the last 256 kB of what the bot prints are kept per match (Docker keeps 1 MB).
- **Matchmaking**: formats 2, 3, 4 and 6 players on random maps, each with its own ladder; a quota of
  matches per team per format per 24 h; opponents drawn among the teams just above (10% random).
- **Ratings**: OpenSkill Plackett-Luce (μ, σ), globally and per format; ranked by **μ − 2σ**. A new team
  starts at the bottom; a new version keeps its rating but raises σ (moves faster). Places: by flowers,
  ties share; failed bots last.
- **Data**: `/api/matches`, `/api/leaderboard`, `/api/teams`, replays at `/matches/<id>/report.json`, bot
  output at `/matches/<id>/logs/<team>`. `gameHostRepo/scripts/ladder_download.py` downloads a team's
  matches (results, replays, logs). Replays of a team's last 100 matches are kept.
- **Finals**: manual matches chosen by the organisers, played in real time (turns last at least 0.5 s),
  not rated.

## 7. Repository and tools

```
README.md        this file
CLAUDE.md        working rules for Claude Code sessions
Dockerfile       the ladder image (root, as the ladder expects)
go.mod           uses ./gameHostRepo for the official engine (replace directive)
gameHostRepo/    the official repository, untouched
bot/             the bot core: strategy interface and registry, world memory (with map symmetry
                 inference), path finding, order planner
bot/terra/       our bot (HEI BOT) since 0.14: the current winner, played by the agent by default
bot/hei/         our bot up to 0.12 (kept for comparisons)
bot/baseline/    generic reference opponents: random (the official template), greedy (naive forager)
agent/           the agent loop (joins, plays, never crashes), shared by cmd/agent and lab builds
cmd/agent/       the program the ladder runs (agent/ with our strategies registered)
cmd/sim/         the simulator (in-process games with the official engine)
cmd/analyze/     summaries of simulator runs
cmd/mapstats/    statistics of the official map generator
sim/, analysis/  the simulator and analysis libraries
enginefacts/     tests of every rule and intricacy stated in this README
scripts/         ladder_test.sh (matches exactly as the ladder plays them), server.Dockerfile
lab/             local only, never committed (git-ignored)
```

Requirements: Go (the module asks for 1.26; Go downloads it automatically), Docker for
`scripts/ladder_test.sh`.

### Tests

```bash
go test ./...
```

### Simulator

Plays games in-process with the official engine: the same map generator, rules and turn processing as
the server, as fast as the bots think, on all CPU cores. It emulates the ladder: 2 s turn timeout,
5-minute budget, order cap, crashes (a panic) and places (failed bots last). Runs are reproducible: the
same command gives the same games (bots get their own seeds and must not use the global random
generator or rely on map iteration order).

```bash
go run ./cmd/sim -list
go run ./cmd/sim -name test -players 2,3,4,6 -seeds 50 -bot a=greedy -bot b=random
go run ./cmd/sim -players 2 -seeds 20 -bot greedy -bot 'capped=greedy:{"maxBees":20}' -detail 2 -reports 1
```

- `-bot label=strategy[:params.json|:{json}]`, repeated. Unknown parameters are refused.
- `-mode rotate` (default): every entrant plays every seat on every map (at most as many entrants
  as seats); `-mode combos`: a round robin, every group of entrants that fits the seats, each in every
  seat order; `-mode gauntlet`: the first entrant plays every game against opponents drawn at random
  from the others (a mini-ladder for one candidate; the same pool and seeds give the same line-ups);
  `-mode sample`: random lineups among more entrants than seats.
- Output in `lab/runs/<date>-<name>/` (or `-out`): `run.json` (command, commit, entrants with their
  effective parameters and hash), `results.jsonl` (one line per game: places, flowers, spent,
  delivered, bees, order statuses, think time, a timeline every 25 turns, the bot's own summary),
  `summary.md`. `-detail N`: the bots' events and every turn's orders for the first N games.
  `-reports N`: replays for the official viewer (large):
  `cd gameHostRepo && go run ./viewer --file ../lab/runs/<run>/reports/<game>.json`.
- Summary: win rate with 95% confidence interval, mean place, flowers, spending, head-to-head (with
  confidence intervals), the economy over time, failed orders by status, think time.
- Speed on 4 cores: a 2-player game takes a fraction of a second, a 6-player game one to two seconds.

```bash
go run ./cmd/analyze lab/runs/<run>
go run ./cmd/mapstats -seeds 500
```

### Agent and Docker

```bash
go run ./cmd/agent localhost:8000 <game id> me          # against a local server
cd gameHostRepo && go run ./server -dev                 # a local server (another terminal)
scripts/ladder_test.sh                                  # build the image, play a smoke test and a duel like the ladder
scripts/ladder_test.sh --committed                      # same, from the last commit (git archive), exactly what the ladder builds
scripts/ladder_test.sh -- random a=hive-bot:test b=example-agent-go
```

The agent retries network errors, keeps playing when orders are rejected, restarts a panicking
strategy, and prints a short log (version, parameters and hash, a status line every 100 turns, a final
summary). `BOT_STRATEGY` / `BOT_PARAMS` (or `-strategy` / `-params`) override the default strategy.

`scripts/ladder_test.sh` uses the official ladder runner (`gameHostRepo/ladder match`). Behind an
HTTPS proxy (cloud sandboxes, where containers cannot reach the internet) it downloads Go modules on
the host and gives them to the builds (`OFFLINE=1`); elsewhere it builds our Dockerfile as is.

## 8. Versions

The committed bot is always the current winner of our local testing. Each promotion is a commit with
the evidence (numbers) that made it win.

| Version | Date | Bot | Notes |
|---|---|---|---|
| 0.0-tools | 2026-11-29 | `greedy` baseline (placeholder) | tools only, not submitted |
| 0.1 | 2026-11-30 | `hei` | vs 0.0 (greedy): finished ahead in 100% of pairings in every format (2p 40, 3p 80, 4p 160, 6p 360; 95% CI lower bounds 91–98%); alone on 1-player maps 738 ± 71 flowers; never crashed, ≤ 42 ms per turn. Submitted 2026-11-30 (tag `v0.1`) |
| 0.2 | 2026-11-30 | `hei` | vs 0.1: 2p finished ahead in 72% of 80 games (95% CI 62–81%), flowers 239 vs 74; 3p/4p/6p identical games (verified on the same maps). Never crashed, ≤ 31 ms per turn |
| 0.3 | 2026-12-01 | `hei` | Real matches (official runner) vs the current opponents (Stinger v3.1, NPC v1.0.6, clauden v2), vs 0.2 on the same maps: **2p** first place 23/36 (0.2: 8/36), ahead of clauden 10/12 (0/12), NPC 11/12 (6/12), Stinger 2/12 (2/12); **3p** first place 3/27 (1/27), ahead of clauden 5/18 (0/18), NPC 9/18 (3/18), mean flowers 74 (51); **4p** mean flowers 79 (18), ahead of Stinger 11/16 (1/16); **6p** (in-process, 18 games) mean place 2.50 (3.78). Never crashed |
| 0.3.1 | 2026-12-01 | `hei` | 3p profile changed, 2p/4p/6p identical to 0.3 (verified). **3p** real matches (27, same maps): first place 8/27 (0.3: 3/27, 0.2: 1/27), mean flowers 125 (74, 51), ahead of Stinger 13/18 (1/18), NPC 9/18 (9/18), clauden 2/18 (5/18) |
| 0.4 | 2026-12-01 | `hei` | 3p/4p/6p profile changed, 2p identical to 0.3.1 (verified). Real matches vs the current opponents, same maps as 0.3.1: **4p** (16) mean place 2.25 (0.3.1: 3.19), mean flowers 126 (79), ahead of Stinger 16/16 (11/16), NPC 9/16 (1/16), clauden 3/16 (1/16); **3p** (27) mean place 2.07 (2.11), flowers 155 (125); **6p** (6, one map) mean place 1.33 (1.33), flowers 217 (198) |
| 0.5 | 2026-12-02 | `hei` | 3p profile changed, 2p/4p/6p identical to 0.4 (verified). **Broad pool** (in-process mini-ladder, 11 playing styles, 40 maps): 3p normalized place 0.312 (0.4: 0.438), overall 0.278 (0.309). **3p real matches** vs the current teams (27, same maps): mean place 2.11 (2.07), flowers 128 (155), ahead of Stinger 15/18 (12/18), NPC 9/18 (10/18), clauden 0/18 (3/18) |
| 0.6 | 2026-12-02 | `hei` | 3p/4p/6p profiles changed, 2p identical to 0.5 (verified, 40 games). **Real matches** vs the current teams (official runner, same maps and seats as 0.5): **4p** (32) mean place 2.06 (0.5: 2.44), placed better in 15 and worse in 4 matches, ahead of clauden 14/32 (10/32), NPC 17/32 (10.5/32), Stinger 31/32 (29/32); **3p** (36) mean place 1.86 (2.11), first place 12 (5), ahead of clauden 9/24 (2/24); **6p** (12) mean place 1.33 (1.92), first place 8 (5), ahead of clauden 11/12 (11/12). **Broad pool** (11 playing styles, 40 maps): normalized place 3p 0.300 (0.325), 4p 0.275 (0.283), 6p 0.235 (0.240). In-process head-to-head vs 0.5 at the same table: 3p 57% (120 games), 4p 42% (480), 6p 51% (180); promoted on the real-match and broad-pool evidence (user decision). Never crashed, ≤ 13 ms per turn in real matches |
| 0.7 | 2026-12-02 | `hei` | 3p/4p profiles changed, 2p/6p identical to 0.6 (verified, 40 + 40 games). **Real matches** vs the current teams (official runner, two map sets, same seats as 0.6): **4p** (64) ahead of clauden 35.5/64 (0.6: 23/64; gained 17, lost 5), mean place 1.94 (2.05), first place 18 (10); **3p** (72) mean place 1.68 (1.96; placed better in 26, worse in 10 matches), first place 33 (21), ahead of clauden 20/48 (16/48), NPC 30/48 (18/48). **Broad pool** (12 playing styles, 40 maps): normalized place 3p 0.175 (0.338), 4p 0.192 (0.283), overall 0.228 (0.291). In-process head-to-head vs 0.6 at the same table: 3p 82% [74–88] (120 games), 4p 71% [63–77] and 72% [64–78] (2 × 160, two seat orders). Never crashed, ≤ 20 ms per turn in real matches |
| 0.8 | 2026-12-03 | `hei` | 2p profile changed, 3p/4p/6p identical to 0.7 (verified, 42 games). **2p real matches** vs the current teams and their older versions (official runner, 12 maps, both seats, 144 matches): first place 110/144 (0.7: 71/144); ahead of Stinger v3.1 19/24 (0/24), Stinger v2 20/24 (0/24), clauden v2 15/24 (15/24), clauden v1 17/24 (16/24), NPC v1.0.6 18/24 (21/24), NPC v1.0.4 21/24 (19/24). **Broad pool 2p** (12 playing styles, 40 maps): normalized place 0.100 (0.300), first place 36/40 (28/40). In-process head-to-head vs 0.7 in 2p: 50% [41–60] (100 games, 89 of them played identically by both); promoted on the real-match and broad-pool evidence (user decision). Never crashed, 0 late turns, ≤ 15 ms per turn in real matches |
| 0.9 | 2026-12-03 | `hei` | 4p/6p profiles changed (one planner option), 2p/3p identical to 0.8 (verified, 60 games). **Real matches** vs the current teams (official runner, 0.9 and 0.8 played the same day on the same maps and seats): **4p** (64, two map sets) mean place 1.84 (0.8: 2.02), placed better in 27 and worse in 17 matches, first place 23 (19); **6p** (24, four maps) mean place 1.33 (1.92), placed better in 12 and worse in 6, first place 16 (10). **Broad pool** (12 playing styles, 60 maps): 4p mean place 1.52 (1.80), first 38/60 (26/60), normalized 0.172 (0.267); 6p 1.97 (2.22), first 22/60 (17/60), normalized 0.193 (0.243). In-process head-to-head vs 0.8 at the same table: 4p 56.5% [53–60] (960 games, three seat orders), 6p 62.6% [59–66] (900 games, two seat orders). Never crashed, 0 late turns, ≤ 19 ms per turn in real matches (124) |
| 0.10 | 2026-12-03 | `hei` | 4p profile changed (two parameters), 2p/3p/6p identical to 0.9 (verified, 24 games). **4p real matches** vs the current teams (official runner, 0.10 and 0.9 played at the same time on the same maps and seats, 40 each): mean place 1.57 (0.9: 1.85), first place 21 (16), mean flowers 114 (88), placed better in 17 and worse in 8 matches; ahead of NPC 30.5/40 (22/40), clauden 27/40 (26.5/40), Stinger 39/40 (36.5/40). **Broad pool 4p** (12 playing styles, 120 maps): mean place 1.47 (1.47), first 78/120 (79/120). In-process head-to-head vs 0.9 at the same table (+ NPC, clauden-like): 4p 74% [66–80] (160 games), mean place 1.90 vs 2.64. Never crashed, 0 late turns in real matches; ≤ 5 ms per turn in-process on an idle machine |
| 0.11 | 2026-12-03 | `hei` | 3p profile changed (three parameters), 2p/4p/6p identical to 0.10 (verified, 24 games). **3p real matches** vs the current teams (official runner, 0.11 and 0.10 on the same maps and seats): fresh maps (72) mean place 1.85 (0.10: 2.19), first place 27 (14), mean flowers 122 (96), placed better in 30 and worse in 12 matches (sign test p = 0.01), ahead of clauden 38/72 (30/72); a second map set (72, same play) placed better in 30 and worse in 14 (p = 0.02), ahead of clauden 29/72 (20.5/72). **Same table** (0.11, 0.10 and one current team, 72 matches each, three seat rotations): with clauden, 0.11 finished ahead of 0.10 in 50 and behind in 22 (p = 0.001), mean place 1.72 vs 2.29, first place 34 vs 11, ahead of clauden 42/72 vs 27/72; with NPC, ahead of 0.10 in 52 and behind in 20, ahead of NPC 28/72 vs 15/72. **Broad pool 3p** (in-process, 12 and 16 playing styles, 360 maps): mean place 1.35 (1.34). In-process head-to-head vs 0.10 at the same table: 3p 66% [59–73] with a clauden-like player, 59% [51–66] with a regrowth farmer (180 games each). Never crashed, 0 late turns, ≤ 28 ms per turn in real matches (216); ≤ 7 ms in-process on an idle machine |
| 0.12 | 2026-12-04 | `hei` | 3p profile changed (two parameters), 2p/4p/6p identical to 0.11 (verified, 24 games). **3p real matches at the same table** (0.12, 0.11 and one current team, five map sets × three seat rotations, 360 matches): 0.12 finished ahead of 0.11 in 211 and behind in 147 (sign test p < 0.001); at the 288 tables with clauden, ahead of clauden in 126 (0.11: 107), first place 97 (0.11: 56). **3p screens** vs clauden + NPC (144, two map sets, same maps and seats as 0.11): mean place 1.90 (1.93), ahead of clauden 49% (47%), NPC 59% (59%). **In-process** (no regrowth farming as clauden does it): broad pool 3p (12 and 16 playing styles, 360 maps) mean place 1.40 (1.37); head-to-head vs 0.11 at the same table 54% [47–61] with a clauden-like player, 54% [46–61] with a regrowth farmer, 51% [44–58] with NPC (180 games each); promoted on the real-match evidence (user decision). Never crashed, 0 late turns, 0 restarts in real matches (432); ≤ 2 ms per turn in-process on an idle machine |
| 0.14 | 2026-12-04 | `terra` | New bot (`bot/terra`), every format changed. **Real matches** vs the current teams (official runner; 0.14 and 0.12 on the same maps and seats, 296 matches each): **2p** (96) first place 68 (0.12: 24), placed better in 45 and worse in 1 match, ahead of clauden 10/32 (0/32), NPC 27/32 (4/32), Stinger 31/32 (20/32); **3p** (72) first place 43 (1), better 62, worse 4, ahead of clauden 43/72 (4/72), NPC 68/72 (18/72); **4p** (80) first place 69 (10), better 65, worse 3, ahead of clauden 72/80 (15/80), NPC 77/80 (28.5/80), Stinger 76/80 (56.5/80); **6p** (48) first place 25 (3), better 35, worse 0, ahead of clauden 27.5/48 (8/48), NPC 43/48 (24/48), clauden v2 46.5/48 (44/48), Stinger 48/48 (48/48), Stinger v3.1 48/48 (48/48); sign tests p < 0.001 in every format. Mean flowers 2p 391 (118), 3p 360 (142), 4p 325 (126), 6p 242 (133). **In-process** head-to-head vs 0.12 at the same table: 2p 75% [63–84] (60 games), 3p 97% [91–99] (90), 4p 95% [90–98] (120), 6p 92% [85–96] (90); broad pool (12 playing styles, 30 maps per format) mean place 2p 1.07 (1.23), 3p 1.07 (1.47), 4p 1.00 (1.53), 6p 1.27 (2.03). Never crashed, 0 late turns, 0 restarts, ≤ 48 ms per turn in real matches (296, machine under load) |
| 0.15 | 2026-12-04 | `terra` | 2p, 3p and 6p changed; 4p identical to 0.14 (verified on 33 games). **Real matches** (official runner; 0.15 and 0.14 on the same maps and seats): **2p** vs the current teams (96) first place 79 (0.14: 68), placed better in 16 and worse in 5 matches (p = 0.03), ahead of clauden 19/32 (10/32), NPC 29/32 (27/32), Stinger 31/32 (31/32); **2p vs clauden** on 64 other maps, both seats (128): ahead 56 (22), better 41, worse 7 (p < 0.001), mean margin over clauden −38 (−128); **3p** (72) first place 55 (43), better 20, worse 10, ahead of clauden 55/72 (43/72; gained 20, lost 8, p = 0.04), NPC 70/72 (68/72); **6p** (48) first place 36 (25), better 17, worse 6 (p = 0.03), ahead of clauden 36/48 (27.5/48), NPC 45/48 (43/48), clauden v2, Stinger and Stinger v3.1 48/48; on 48 other 6p maps (checked after the promotion) the 6p gain was **not confirmed**: first place 29 (0.14: 33), better 8, worse 11 (p = 0.65), ahead of clauden 31/48 (34/48); pooled over the 96: first place 65 (58), ahead of clauden 67 (61.5), better 25, worse 17 (not significant). Mean flowers 2p 427 (391), 3p 395 (360), 6p 278 (242). **In-process** head-to-head vs 0.14 at the same table: 2p 53% [41–65] (60 games), 3p 59% [49–68] (90), 6p 57% [46–66] (90): not significant, the real-match evidence decides (as for 0.8); broad pool (12 playing styles, 30 maps per format) first place 2p 29/30 (28/30), 3p 28/30 (28/30), 4p 30/30 (30/30), 6p 27/30 (25/30), mean place 2p 1.03 (1.07), 3p 1.07, 4p 1.00, 6p 1.27 (same). Never crashed, 0 late turns, 0 restarts, ≤ 40 ms per turn in real matches (296 with logs) |
