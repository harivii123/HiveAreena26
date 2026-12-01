package sim

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harivii123/HiveAreena26/bot"
)

type Options struct {
	Name        string        `json:"name"`
	Players     []int         `json:"players"`
	Seeds       int           `json:"seeds"`
	SeedStart   int64         `json:"seedStart"`
	Mode        string        `json:"mode"` // rotate, sample
	Workers     int           `json:"workers"`
	OutDir      string        `json:"outDir"`
	Detail      int           `json:"detail"`  // games with detailed logs
	Reports     int           `json:"reports"` // games with viewer reports
	SampleEvery int           `json:"sampleEvery"`
	TurnTimeout time.Duration `json:"turnTimeout"`
	TimeBudget  time.Duration `json:"timeBudget"`
	MaxTurns    uint          `json:"maxTurns"`
	Quiet       bool          `json:"-"`
}

// RunInfo is written to run.json: everything needed to reproduce the run
type RunInfo struct {
	Options   Options   `json:"options"`
	Entrants  []Entrant `json:"entrants"`
	Command   string    `json:"command"`
	Started   time.Time `json:"started"`
	Finished  time.Time `json:"finished"`
	Games     int       `json:"games"`
	GitCommit string    `json:"gitCommit"`
	GitDirty  bool      `json:"gitDirty"`
	GoVersion string    `json:"goVersion"`
	CPUs      int       `json:"cpus"`
}

// Schedule lists the games of a run. "rotate": every entrant plays every seat
// (entrants fill the seats in turn: needs at most as many entrants as seats);
// "combos": every group of n entrants, each in every seat order (a round
// robin: needs at least as many entrants as seats); "gauntlet": the first
// entrant against opponents drawn from the others (a mini-ladder for one
// candidate); "sample": each game draws its players among the entrants.
func Schedule(entrants []Entrant, opt Options) ([]GameSpec, error) {
	var specs []GameSpec
	k := len(entrants)
	for _, n := range opt.Players {
		for s := int64(0); s < int64(opt.Seeds); s++ {
			mapSeed := opt.SeedStart + s
			switch opt.Mode {
			case "rotate":
				if k > n {
					return nil, fmt.Errorf("rotate: %d entrants for %d seats (use -mode sample)", k, n)
				}
				for r := range k {
					seats := make([]int, n)
					for seat := range n {
						seats[seat] = (seat + r) % k
					}
					specs = append(specs, GameSpec{ID: fmt.Sprintf("p%d-s%d-r%d", n, mapSeed, r), Players: n, MapSeed: mapSeed,
						GameSeed: mix(int64(n), mapSeed, int64(r)), Seats: seats})
				}
			case "combos":
				if k < n {
					return nil, fmt.Errorf("combos: %d entrants for %d seats", k, n)
				}
				for ci, combo := range combinations(k, n) {
					for r := range n {
						seats := make([]int, n)
						for seat := range n {
							seats[seat] = combo[(seat+r)%n]
						}
						specs = append(specs, GameSpec{ID: fmt.Sprintf("p%d-s%d-c%d-r%d", n, mapSeed, ci, r), Players: n, MapSeed: mapSeed,
							GameSeed: mix(int64(n), mapSeed, int64(ci), int64(r)), Seats: seats})
					}
				}
			case "gauntlet":
				// The first entrant plays every game; the other seats are drawn
				// from the other entrants (without repeats when there are
				// enough), the first entrant's seat at random. The draw depends
				// only on the format, the map and the pool: two candidates run
				// with the same pool meet the same line-ups.
				if k < 2 {
					return nil, fmt.Errorf("gauntlet: needs a candidate and at least one opponent")
				}
				rng := rand.New(rand.NewSource(mix(int64(n), mapSeed, 77)))
				pool := rng.Perm(k - 1)
				seats := make([]int, n)
				for i := 1; i < n; i++ {
					seats[i] = 1 + pool[(i-1)%(k-1)]
					if i-1 >= k-1 {
						seats[i] = 1 + rng.Intn(k-1)
					}
				}
				me := rng.Intn(n)
				seats[0], seats[me] = seats[me], 0
				specs = append(specs, GameSpec{ID: fmt.Sprintf("p%d-s%d-g", n, mapSeed), Players: n, MapSeed: mapSeed,
					GameSeed: mix(int64(n), mapSeed, 77), Seats: seats})
			case "sample":
				if k < n {
					return nil, fmt.Errorf("sample: %d entrants for %d seats", k, n)
				}
				rng := rand.New(rand.NewSource(mix(int64(n), mapSeed, 99)))
				seats := rng.Perm(k)[:n]
				specs = append(specs, GameSpec{ID: fmt.Sprintf("p%d-s%d", n, mapSeed), Players: n, MapSeed: mapSeed,
					GameSeed: mix(int64(n), mapSeed), Seats: seats})
			default:
				return nil, fmt.Errorf("unknown mode %q", opt.Mode)
			}
		}
	}
	for i := range specs {
		specs[i].Index = i
		specs[i].Detail = i < opt.Detail
		specs[i].Report = i < opt.Reports
	}
	return specs, nil
}

// combinations returns every n-subset of 0..k-1, in order
func combinations(k, n int) [][]int {
	var out [][]int
	var rec func(start int, cur []int)
	rec = func(start int, cur []int) {
		if len(cur) == n {
			out = append(out, append([]int(nil), cur...))
			return
		}
		for i := start; i < k; i++ {
			rec(i+1, append(cur, i))
		}
	}
	rec(0, nil)
	return out
}

func gitInfo() (string, bool) {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "", false
	}
	status, _ := exec.Command("git", "status", "--porcelain", "--untracked-files=no").Output()
	return strings.TrimSpace(string(out)), len(strings.TrimSpace(string(status))) > 0
}

// Run plays all the games and writes run.json and results.jsonl in OutDir
func Run(entrants []Entrant, opt Options, command string) ([]GameResult, error) {
	specs, err := Schedule(entrants, opt)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(opt.OutDir, 0o755); err != nil {
		return nil, err
	}
	info := RunInfo{Options: opt, Entrants: entrants, Command: command, Started: time.Now(), Games: len(specs),
		GoVersion: runtime.Version(), CPUs: runtime.NumCPU()}
	info.GitCommit, info.GitDirty = gitInfo()
	writeInfo := func() error {
		data, _ := json.MarshalIndent(info, "", "  ")
		return os.WriteFile(filepath.Join(opt.OutDir, "run.json"), data, 0o644)
	}
	if err := writeInfo(); err != nil {
		return nil, err
	}

	f, err := os.Create(filepath.Join(opt.OutDir, "results.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := bufio.NewWriter(f)
	enc := json.NewEncoder(out)

	jobs := make(chan GameSpec)
	done := make(chan GameResult)
	var wg sync.WaitGroup
	for range opt.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for spec := range jobs {
				done <- playGame(spec, entrants, opt)
			}
		}()
	}
	go func() {
		for _, s := range specs {
			jobs <- s
		}
		close(jobs)
		wg.Wait()
		close(done)
	}()

	var results []GameResult
	t0 := time.Now()
	lastPrint := time.Time{}
	for r := range done {
		results = append(results, r)
		enc.Encode(r)
		if !opt.Quiet && (time.Since(lastPrint) > 2*time.Second || len(results) == len(specs)) {
			lastPrint = time.Now()
			fmt.Fprintf(os.Stderr, "[%d/%d] %.0fs elapsed\n", len(results), len(specs), time.Since(t0).Seconds())
		}
	}
	out.Flush()
	sort.Slice(results, func(i, j int) bool { return results[i].Index < results[j].Index })
	info.Finished = time.Now()
	return results, writeInfo()
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, " ") }
func (m *multiFlag) Set(s string) error { *m = append(*m, s); return nil }

// Main is the command line of the simulator. Strategies must be registered
// by the importing program (cmd/sim registers the committed ones; the lab
// registers its own as well).
func Main(summarize func(dir string) error) {
	var bots multiFlag
	var opt Options
	var players string
	flag.Var(&bots, "bot", "entrant: label=strategy[:params.json|:{json}] (repeat)")
	flag.StringVar(&players, "players", "2", "players per game, comma-separated (1, 2, 3, 4, 6)")
	flag.IntVar(&opt.Seeds, "seeds", 50, "maps per player count")
	flag.Int64Var(&opt.SeedStart, "seed-start", 1, "first map seed")
	flag.StringVar(&opt.Mode, "mode", "rotate", "rotate (every entrant in every seat), combos (round robin of every group), gauntlet (the first entrant against random line-ups of the others) or sample (random line-ups)")
	flag.IntVar(&opt.Workers, "workers", runtime.NumCPU(), "games played in parallel")
	flag.StringVar(&opt.Name, "name", "run", "run name (used in the output directory)")
	flag.StringVar(&opt.OutDir, "out", "", "output directory (default lab/runs/<date>-<name>)")
	flag.IntVar(&opt.Detail, "detail", 0, "write bot events and per-turn orders for the first N games")
	flag.IntVar(&opt.Reports, "reports", 0, "write viewer reports for the first N games (large)")
	flag.IntVar(&opt.SampleEvery, "sample", 25, "record each player's state every N turns")
	flag.DurationVar(&opt.TurnTimeout, "timeout", 2*time.Second, "turn timeout (orders later are lost)")
	flag.DurationVar(&opt.TimeBudget, "budget", 5*time.Minute, "total answer time per game (0: none)")
	var maxTurns uint
	flag.UintVar(&maxTurns, "max-turns", 0, "override the game length (0: the rules' 1000)")
	list := flag.Bool("list", false, "list the registered strategies")
	flag.Parse()
	opt.MaxTurns = maxTurns

	if *list {
		for _, s := range bot.Strategies() {
			fmt.Printf("%-20s %s\n", s.Name, s.Doc)
		}
		return
	}
	for _, p := range strings.Split(players, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			fail(err)
		}
		opt.Players = append(opt.Players, n)
	}
	if len(bots) == 0 {
		fail(fmt.Errorf("no entrants: give -bot label=strategy (see -list)"))
	}
	var entrants []Entrant
	labels := map[string]bool{}
	for _, b := range bots {
		e, err := ParseEntrant(b)
		if err != nil {
			fail(err)
		}
		if labels[e.Label] {
			fail(fmt.Errorf("duplicate label %q", e.Label))
		}
		labels[e.Label] = true
		entrants = append(entrants, e)
	}
	if opt.OutDir == "" {
		opt.OutDir = filepath.Join("lab", "runs", time.Now().Format("20060102-150405")+"-"+opt.Name)
	}
	if opt.SampleEvery <= 0 {
		opt.SampleEvery = 25
	}
	if _, err := Run(entrants, opt, strings.Join(os.Args, " ")); err != nil {
		fail(err)
	}
	fmt.Fprintln(os.Stderr, "results in", opt.OutDir)
	if summarize != nil {
		if err := summarize(opt.OutDir); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
