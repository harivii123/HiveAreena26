// Package bot is the shared core of every strategy: the interface the
// simulator and the ladder agent call, the registry of strategies, parameter
// handling, logging, world memory, path finding and order planning.
package bot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/hivehelsinki/hive-arena/arena"
)

// Bot plays one seat of one game. A new Bot is created for every game.
type Bot interface {
	// Think receives the player's view of the current turn and returns the
	// orders for the turn, in the order they must be applied.
	Think(view *arena.GameState, player int) []arena.Order
}

// Summarizer is implemented by bots that report statistics about their game
// (decisions taken, modes...), recorded with the game's result.
type Summarizer interface {
	Summary() map[string]any
}

// Logger receives the events a bot wants to record (decisions, modes,
// per-turn metrics). The simulator writes them to JSON lines when asked to;
// the agent prints a compact version.
type Logger interface {
	Event(turn uint, kind string, fields map[string]any)
}

type NopLogger struct{}

func (NopLogger) Event(uint, string, map[string]any) {}

// Env is what a bot gets besides its parameters
type Env struct {
	// Seed for the bot's own random choices: bots must not use the global
	// generator, so that games can be replayed exactly
	Seed int64
	Log  Logger
	// Map name as the server reports it (e.g. "random:<seed>"); empty when unknown
	Map string
}

// Constructor creates a bot from raw JSON parameters (nil: defaults). It
// returns the bot and its effective parameters (defaults applied), which are
// recorded with every game.
type Constructor func(params json.RawMessage, env Env) (Bot, any, error)

type Strategy struct {
	Name string
	Doc  string
	New  Constructor
}

var (
	registryMu sync.Mutex
	registry   = map[string]Strategy{}
)

// Register makes a strategy available to the simulator and the agent
func Register(s Strategy) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[s.Name]; dup {
		panic("bot: strategy registered twice: " + s.Name)
	}
	registry[s.Name] = s
}

func Lookup(name string) (Strategy, bool) {
	registryMu.Lock()
	defer registryMu.Unlock()
	s, ok := registry[name]
	return s, ok
}

func Strategies() []Strategy {
	registryMu.Lock()
	defer registryMu.Unlock()
	var list []Strategy
	for _, s := range registry {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// New creates a bot of a registered strategy
func New(strategy string, params json.RawMessage, env Env) (Bot, any, error) {
	s, ok := Lookup(strategy)
	if !ok {
		var names []string
		for _, s := range Strategies() {
			names = append(names, s.Name)
		}
		return nil, nil, fmt.Errorf("unknown strategy %q (known: %v)", strategy, names)
	}
	if env.Log == nil {
		env.Log = NopLogger{}
	}
	return s.New(params, env)
}

// DecodeParams decodes raw JSON parameters over the defaults already in dst,
// refusing unknown fields (typos in configs must not pass silently)
func DecodeParams(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// Hash identifies a set of effective parameters: 8 hex digits of the SHA-256
// of their JSON encoding
func Hash(params any) string {
	data, err := json.Marshal(params)
	if err != nil {
		return "invalid"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

// SortedCoords returns the keys of a map of coordinates in a fixed order
// (map iteration is random in Go: bots must not depend on it)
func SortedCoords[V any](m map[arena.Coords]V) []arena.Coords {
	keys := make([]arena.Coords, 0, len(m))
	for c := range m {
		keys = append(keys, c)
	}
	slices.SortFunc(keys, CompareCoords)
	return keys
}

func CompareCoords(a, b arena.Coords) int {
	if a.Row != b.Row {
		return a.Row - b.Row
	}
	return a.Col - b.Col
}
