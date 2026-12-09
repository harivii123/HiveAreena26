# Working rules (Claude Code sessions)

Read [README.md](README.md) first: rules, engine intricacies, maps, ladder mechanics, tools.
This file is public (the repository must be public for the ladder): **no strategy here either.**

## Project

- Hive Arena 2026 bot of team **HEI-BOT** (Hari, Eyob, Irina; ladder identifier `heibote64053`).
  Ladder opens **2026-11-30 at 10:00** (Helsinki), mock final **2026-12-06**, final **Friday 2026-12-11** (moved from 12-13).
- Submitting = `main` fast-forwarded to the work branch + a new tag on `main` (only with the user's OK).
- Work on branch `claude/eager-mayer-7x5bir`. **Never push to `main`, create tags, or open the ladder
  registration pull request without the user's explicit OK**: those are ladder submissions.
- The user wants a two-way collaboration: end each phase with a short report (done, results, what
  should change, decisions needed). Raise improvements and disagreements instead of silently choosing.

## What is committed, what is not

- `gameHostRepo/` is the untouched official repository. Never modify it (use our own files next to it,
  e.g. `scripts/server.Dockerfile`).
- **Committed**: tools (`sim`, `analysis`, `cmd/*`, `enginefacts`, `scripts`), the bot core (`bot/`),
  generic baselines (`bot/baseline`), the **current winner only**, Dockerfile, README, CLAUDE.md.
- **Never committed**: `lab/` (git-ignored): experiments, bot variants, configs, run outputs, the plan
  (`lab/PLAN.md`), the experiment journal (`lab/JOURNAL.md`), strategy notes. The lab lives only in the
  cloud container (accepted risk). If `lab/` is missing, the container was replaced: tell the user,
  recreate `lab/PLAN.md` and `lab/JOURNAL.md`, and carry on from the committed winner.
- No strategy in README, CLAUDE.md, code comments of committed tools, or commit messages: describe a
  winner by its evidence (numbers), not by how it plays.

## Loop

1. Idea → implement in `lab/bots/<name>/` (register it in `lab/cmd/sim/main.go`).
2. Run with `go run ./lab/cmd/sim` on fixed seed suites, all formats (2, 3, 4, 6): against a broad,
   fixed pool of playing styles (generic styles, several versions of the real teams, our own past
   versions; `-mode gauntlet`), not only against the teams on the ladder today (more will join), and
   in real matches against the current teams' images. Enough games for the intervals to separate.
3. Analyse (`summary.md`, `-detail` logs, viewer reports). Record every run in `lab/JOURNAL.md`:
   hypothesis, command, entrants + params hashes, results, decision.
4. **Promote** only if the candidate is at least as good as the champion against the broad pool
   (mean place per format) and beats it head-to-head (95% CI above 50%) in the formats where it
   plays differently, and in every other format either plays identically (verified:
   same maps, same games, same flowers) or is not significantly worse; does not regress against the
   zoo; never crashes, stays far below 300 ms per turn, never exceeds the order cap.
   **Since 2026-12-03 (user decision), also:** in real matches (official runner, same maps and
   seats) the candidate significantly beats the previous version, and shows a major gain against
   clauden in multiplayer (3p/4p/6p). In-process results alone are not enough. Then: copy it to `bot/<name>/`, set `bot.DefaultStrategy`,
   `bot.DefaultParams` and `bot.Version`, import it in `cmd/agent`, add a row to README §8, run
   `go vet ./... && go test ./...` and `scripts/ladder_test.sh --committed`, commit with the evidence,
   then check that a fresh clone builds and passes the tests
   (`git clone -q . /tmp/fresh && cd /tmp/fresh && go vet ./... && go test ./...`).
5. Rolling back = a new commit restoring the previous winner (see README §6: tagging an old commit
   does not roll back on the ladder).

## Keep the docs true

- A rule, intricacy, server or ladder fact changes or is discovered → update README §1–6 and add or
  adjust a test in `enginefacts/`.
- A tool changes → update README §7. A promotion → README §8.

## Bot code rules

- Deterministic: use the seed in `bot.Env`, never the global random generator; never depend on Go map
  iteration order (use `bot.SortedCoords`, the sorted lists in `bot.World`).
- Cheap: think time is logged by the simulator and the agent; stay well under 300 ms per turn on 1 core.
- Read game values from `state.Rules`, never hard-code them.
- Keep the agent's output small (the ladder keeps 256 kB per match).

## Cloud sandbox notes

- Docker: start the daemon with `dockerd > /tmp/dockerd.log 2>&1 &` if `docker info` fails.
  Containers cannot reach the internet here: `scripts/ladder_test.sh` handles it (`OFFLINE=1`).
  Docker Hub may answer 429 (rate limit): retry later, or `docker pull` the base images once.
- Docker's build cache grows fast (tens of GB): run `docker builder prune -af` after building images and
  watch `df -h /`. A full disk makes runs fail silently.
- Commit and push the committed parts at the end of each work session: the container is temporary.
