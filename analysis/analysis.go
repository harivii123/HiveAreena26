// Package analysis reads simulator runs (run.json + results.jsonl) and
// summarizes them: win rates with confidence intervals, places, flowers,
// head-to-head results, the economy over time, failed orders, think time.
package analysis

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/harivii123/HiveAreena26/sim"
)

type Run struct {
	Dir     string
	Info    sim.RunInfo
	Results []sim.GameResult
}

func Load(dir string) (*Run, error) {
	run := &Run{Dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &run.Info); err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, "results.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var r sim.GameResult
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, err
		}
		run.Results = append(run.Results, r)
	}
	sort.Slice(run.Results, func(i, j int) bool { return run.Results[i].Index < run.Results[j].Index })
	return run, sc.Err()
}

// Wilson returns the 95% confidence interval of a proportion
func Wilson(successes float64, n int) (lo, hi float64) {
	if n == 0 {
		return 0, 1
	}
	z := 1.96
	nf := float64(n)
	p := successes / nf
	den := 1 + z*z/nf
	center := (p + z*z/(2*nf)) / den
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / den
	return max(0, center-half), min(1, center+half)
}

type meanVar struct {
	n          int
	sum, sumSq float64
}

func (m *meanVar) add(x float64) { m.n++; m.sum += x; m.sumSq += x * x }
func (m *meanVar) mean() float64 {
	if m.n == 0 {
		return 0
	}
	return m.sum / float64(m.n)
}

// ci95 is the half-width of the 95% confidence interval of the mean
func (m *meanVar) ci95() float64 {
	if m.n < 2 {
		return 0
	}
	mu := m.mean()
	v := (m.sumSq - float64(m.n)*mu*mu) / float64(m.n-1)
	return 1.96 * math.Sqrt(max(0, v)/float64(m.n))
}

type entrantStats struct {
	label            string
	seats            int
	wins             float64
	place, flowers   meanVar
	spent, delivered meanVar
	bees, hives      meanVar
	failures         map[string]int
	thinkMean        meanVar
	thinkMax         float64
	late, rejected   int
	orders           map[string]int
	checkpoints      map[uint]*[2]meanVar // turn -> flowers, bees
	bot              map[string]*meanVar
}

type pairStats struct {
	ahead float64
	games int
}

var checkpoints = []uint{100, 250, 500, 750, 1000}

func valueAt(timeline []sim.Sample, turn uint) (sim.Sample, bool) {
	if len(timeline) == 0 {
		return sim.Sample{}, false
	}
	for _, s := range timeline {
		if s.Turn == turn {
			return s, true
		}
	}
	last := timeline[len(timeline)-1]
	if last.Turn < turn {
		return last, true // the game ended earlier
	}
	return sim.Sample{}, false
}

// Summary writes the markdown summary of a run
func Summary(run *Run) string {
	var b strings.Builder
	info := run.Info
	fmt.Fprintf(&b, "# Run %s\n\n", info.Options.Name)
	fmt.Fprintf(&b, "- Started %s, %d games, %.0f s\n", info.Started.Format("2006-01-02 15:04"), len(run.Results), info.Finished.Sub(info.Started).Seconds())
	dirty := ""
	if info.GitDirty {
		dirty = " (uncommitted changes)"
	}
	fmt.Fprintf(&b, "- Commit %s%s, %s, %d CPUs\n", info.GitCommit, dirty, info.GoVersion, info.CPUs)
	fmt.Fprintf(&b, "- Mode %s, seeds %d..%d, players %v\n", info.Options.Mode, info.Options.SeedStart, info.Options.SeedStart+int64(info.Options.Seeds)-1, info.Options.Players)
	fmt.Fprintf(&b, "- Command: `%s`\n\n", info.Command)
	b.WriteString("| entrant | strategy | params hash | effective params |\n|---|---|---|---|\n")
	for _, e := range info.Entrants {
		params, _ := json.Marshal(e.Effective)
		fmt.Fprintf(&b, "| %s | %s | %s | `%s` |\n", e.Label, e.Strategy, e.Hash, params)
	}

	var errors []string
	for _, r := range run.Results {
		if r.Error != "" {
			errors = append(errors, r.ID+": "+r.Error)
		}
	}
	if len(errors) > 0 {
		fmt.Fprintf(&b, "\n**%d games failed to play:** %s\n", len(errors), strings.Join(errors, "; "))
	}

	formats := map[int][]sim.GameResult{}
	for _, r := range run.Results {
		if r.Error == "" {
			formats[r.Players] = append(formats[r.Players], r)
		}
	}
	var keys []int
	for k := range formats {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	labels := make([]string, len(info.Entrants))
	for i, e := range info.Entrants {
		labels[i] = e.Label
	}
	for _, n := range keys {
		writeFormat(&b, n, formats[n], labels)
	}
	return b.String()
}

func writeFormat(b *strings.Builder, players int, games []sim.GameResult, labels []string) {
	stats := map[string]*entrantStats{}
	get := func(l string) *entrantStats {
		s := stats[l]
		if s == nil {
			s = &entrantStats{label: l, failures: map[string]int{}, orders: map[string]int{}, checkpoints: map[uint]*[2]meanVar{}, bot: map[string]*meanVar{}}
			stats[l] = s
		}
		return s
	}
	pairs := map[[2]string]*pairStats{}
	var turns, flowersLeft, deadFields meanVar

	for _, g := range games {
		turns.add(float64(g.Turns))
		flowersLeft.add(float64(g.FlowersLeft))
		deadFields.add(float64(g.DeadFields))
		for _, p := range g.Seats {
			s := get(p.Label)
			s.seats++
			if p.Place == 1 {
				s.wins += 1 / float64(max(1, p.Tied))
			}
			s.place.add(float64(p.Place))
			s.flowers.add(float64(p.Flowers))
			s.spent.add(float64(p.Spent))
			s.delivered.add(float64(p.Delivered))
			s.bees.add(float64(p.MaxBees))
			s.hives.add(float64(p.Hives))
			if p.Status != "finished" {
				s.failures[p.Status]++
			}
			s.thinkMean.add(p.Think.MeanMs)
			s.thinkMax = max(s.thinkMax, p.Think.MaxMs)
			s.late += p.Think.Late
			s.rejected += p.Rejected
			for k, v := range p.Orders {
				s.orders[k] += v
			}
			for _, t := range checkpoints {
				if v, ok := valueAt(p.Timeline, t); ok {
					cp := s.checkpoints[t]
					if cp == nil {
						cp = &[2]meanVar{}
						s.checkpoints[t] = cp
					}
					cp[0].add(float64(v.Flowers))
					cp[1].add(float64(v.Bees))
				}
			}
			for k, v := range p.Bot {
				if f, ok := v.(float64); ok {
					mv := s.bot[k]
					if mv == nil {
						mv = &meanVar{}
						s.bot[k] = mv
					}
					mv.add(f)
				}
			}
		}
		for _, a := range g.Seats {
			for _, c := range g.Seats {
				if a.Label == c.Label {
					continue
				}
				ps := pairs[[2]string{a.Label, c.Label}]
				if ps == nil {
					ps = &pairStats{}
					pairs[[2]string{a.Label, c.Label}] = ps
				}
				ps.games++
				switch {
				case a.Place < c.Place:
					ps.ahead++
				case a.Place == c.Place:
					ps.ahead += 0.5
				}
			}
		}
	}

	var present []string
	for _, l := range labels {
		if stats[l] != nil {
			present = append(present, l)
		}
	}
	sort.SliceStable(present, func(i, j int) bool {
		return stats[present[i]].place.mean() < stats[present[j]].place.mean()
	})

	fmt.Fprintf(b, "\n## %d player(s): %d games\n\n", players, len(games))
	fmt.Fprintf(b, "Game length %.0f turns on average; flowers left on the map at the end %.0f; emptied fields %.1f.\n\n", turns.mean(), flowersLeft.mean(), deadFields.mean())
	b.WriteString("| entrant | seats | win % (95% CI) | mean place | flowers | spent | delivered | max bees | hives | failures | think ms mean / max | late | over cap |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, l := range present {
		s := stats[l]
		lo, hi := Wilson(s.wins, s.seats)
		var fails []string
		for k, v := range s.failures {
			fails = append(fails, fmt.Sprintf("%s %d", k, v))
		}
		sort.Strings(fails)
		failText := "-"
		if len(fails) > 0 {
			failText = strings.Join(fails, ", ")
		}
		fmt.Fprintf(b, "| %s | %d | %.1f (%.1f-%.1f) | %.2f | %.1f ± %.1f | %.1f | %.1f | %.1f | %.1f | %s | %.2f / %.0f | %d | %d |\n",
			l, s.seats, 100*s.wins/float64(s.seats), 100*lo, 100*hi, s.place.mean(), s.flowers.mean(), s.flowers.ci95(),
			s.spent.mean(), s.delivered.mean(), s.bees.mean(), s.hives.mean(), failText, s.thinkMean.mean(), s.thinkMax, s.late, s.rejected)
	}

	if len(present) > 1 {
		b.WriteString("\n**Head-to-head**: how often the row finished ahead of the column (ties count half), % [95% CI] (games)\n\n|  |")
		for _, c := range present {
			fmt.Fprintf(b, " %s |", c)
		}
		b.WriteString("\n|---|")
		for range present {
			b.WriteString("---|")
		}
		b.WriteString("\n")
		for _, r := range present {
			fmt.Fprintf(b, "| %s |", r)
			for _, c := range present {
				ps := pairs[[2]string{r, c}]
				if r == c || ps == nil {
					b.WriteString(" - |")
					continue
				}
				lo, hi := Wilson(ps.ahead, ps.games)
				fmt.Fprintf(b, " %.0f [%.0f-%.0f] (%d) |", 100*ps.ahead/float64(ps.games), 100*lo, 100*hi, ps.games)
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("\n**Economy over time**: mean flowers / bees at each turn\n\n| entrant |")
	for _, t := range checkpoints {
		fmt.Fprintf(b, " t%d |", t)
	}
	b.WriteString("\n|---|")
	for range checkpoints {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, l := range present {
		s := stats[l]
		fmt.Fprintf(b, "| %s |", l)
		for _, t := range checkpoints {
			if cp := s.checkpoints[t]; cp != nil {
				fmt.Fprintf(b, " %.0f / %.0f |", cp[0].mean(), cp[1].mean())
			} else {
				b.WriteString(" - |")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("\n**Orders**: share of each entrant's orders by type and status (failures in bold)\n\n")
	for _, l := range present {
		s := stats[l]
		total := 0
		for _, v := range s.orders {
			total += v
		}
		if total == 0 {
			fmt.Fprintf(b, "- %s: no orders\n", l)
			continue
		}
		var keys []string
		for k := range s.orders {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return s.orders[keys[i]] > s.orders[keys[j]] })
		var parts []string
		for _, k := range keys {
			pct := 100 * float64(s.orders[k]) / float64(total)
			if pct < 0.1 {
				continue
			}
			text := fmt.Sprintf("%s %.1f%%", k, pct)
			if !strings.HasSuffix(k, "/OK") {
				text = "**" + text + "**"
			}
			parts = append(parts, text)
		}
		fmt.Fprintf(b, "- %s (%.0f orders per game): %s\n", l, float64(total)/float64(s.seats), strings.Join(parts, ", "))
	}

	hasBot := false
	for _, l := range present {
		if len(stats[l].bot) > 0 {
			hasBot = true
		}
	}
	if hasBot {
		b.WriteString("\n**Bot summaries** (mean per game)\n\n")
		for _, l := range present {
			s := stats[l]
			var keys []string
			for k := range s.bot {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var parts []string
			for _, k := range keys {
				parts = append(parts, fmt.Sprintf("%s %.1f", k, s.bot[k].mean()))
			}
			if len(parts) > 0 {
				fmt.Fprintf(b, "- %s: %s\n", l, strings.Join(parts, ", "))
			}
		}
	}
}

// SummarizeDir loads a run, writes summary.md in it and prints it
func SummarizeDir(dir string) error {
	run, err := Load(dir)
	if err != nil {
		return err
	}
	text := Summary(run)
	if err := os.WriteFile(filepath.Join(dir, "summary.md"), []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Print(text)
	return nil
}
