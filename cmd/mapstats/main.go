// mapstats generates many random maps with the official generator and prints
// their statistics per number of players: size, fields, rocks, distances.
//
//	go run ./cmd/mapstats [-seeds 500]
package main

import (
	"flag"
	"fmt"
	"math"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"
)

type stat struct{ values []float64 }

func (s *stat) add(v float64) { s.values = append(s.values, v) }
func (s *stat) String() string {
	v := slices.Clone(s.values)
	slices.Sort(v)
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	q := func(p float64) float64 { return v[int(math.Round(p*float64(len(v)-1)))] }
	return fmt.Sprintf("mean %6.1f  min %5.0f  p10 %5.0f  median %5.0f  p90 %5.0f  max %5.0f",
		sum/float64(len(v)), v[0], q(0.1), q(0.5), q(0.9), v[len(v)-1])
}

func main() {
	seeds := flag.Int("seeds", 500, "maps per number of players")
	flag.Parse()

	for _, players := range []int{1, 2, 3, 4, 6} {
		names := []string{"radius", "cells", "walkable", "fields", "fields per player", "field share %", "rock share %",
			"nearest field from base", "fields within 4 of base", "fields within 8 of base", "distance between bases (min)"}
		stats := make([]*stat, len(names))
		for i := range stats {
			stats[i] = &stat{}
		}
		for seed := int64(1); seed <= int64(*seeds); seed++ {
			m, err := arena.GenerateMap(players, seed, arena.DefaultMapSettings())
			if err != nil {
				fmt.Println(err)
				continue
			}
			cells, walkable, fields, rocks := len(m.Map), 0, 0, 0
			var fieldList []arena.Coords
			for c, t := range m.Map {
				switch t {
				case arena.FIELD:
					fields++
					walkable++
					fieldList = append(fieldList, c)
				case arena.EMPTY:
					walkable++
				case arena.ROCK:
					rocks++
				}
			}
			// cells = 3r(r+1)+1
			radius := int(math.Round((-3 + math.Sqrt(9+12*float64(cells-1))) / 6))
			var bases []arena.Coords
			for _, s := range m.Spawns {
				if s.Kind == arena.HIVE {
					bases = append(bases, s.Coords)
				}
			}
			base := bases[0]
			nearest, within4, within8 := math.MaxInt, 0, 0
			for _, f := range fieldList {
				d := f.Distance(base)
				nearest = min(nearest, d)
				if d <= 4 {
					within4++
				}
				if d <= 8 {
					within8++
				}
			}
			minBase := math.MaxInt
			for i := range bases {
				for j := i + 1; j < len(bases); j++ {
					minBase = min(minBase, bases[i].Distance(bases[j]))
				}
			}
			vals := []float64{float64(radius), float64(cells), float64(walkable), float64(fields),
				float64(fields) / float64(players), 100 * float64(fields) / float64(cells), 100 * float64(rocks) / float64(cells),
				float64(nearest), float64(within4), float64(within8), float64(minBase)}
			for i, v := range vals {
				if i == len(vals)-1 && players == 1 {
					continue
				}
				stats[i].add(v)
			}
		}
		fmt.Printf("\n== %d player(s), %d maps ==\n", players, *seeds)
		for i, name := range names {
			if len(stats[i].values) > 0 {
				fmt.Printf("%-30s %s\n", name, stats[i])
			}
		}
	}
}
