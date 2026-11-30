// Package sim plays games between bots in-process, with the official engine
// (gameHostRepo/arena), as fast as the bots think: maps, rules and turn
// processing are exactly the server's. It emulates the ladder's limits (2 s
// per turn, a total time budget, the order cap, crashes) and records results,
// metrics and logs for analysis.
package sim

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/harivii123/HiveAreena26/bot"
)

// Entrant is one bot configuration taking part in a run
type Entrant struct {
	Label     string          `json:"label"`
	Strategy  string          `json:"strategy"`
	Params    json.RawMessage `json:"params,omitempty"`
	Effective any             `json:"effective"`
	Hash      string          `json:"hash"`
}

// ParseEntrant reads "label=strategy", "label=strategy:params.json",
// "label=strategy:{...json...}" or just "strategy"
func ParseEntrant(s string) (Entrant, error) {
	var e Entrant
	label, rest, hasLabel := strings.Cut(s, "=")
	if !hasLabel {
		rest = s
	}
	strategy, params, hasParams := strings.Cut(rest, ":")
	e.Strategy = strings.TrimSpace(strategy)
	e.Label = strings.TrimSpace(label)
	if !hasLabel {
		e.Label = e.Strategy
	}
	if hasParams {
		params = strings.TrimSpace(params)
		if strings.HasPrefix(params, "{") {
			e.Params = json.RawMessage(params)
		} else {
			data, err := os.ReadFile(params)
			if err != nil {
				return e, fmt.Errorf("entrant %q: %w", s, err)
			}
			e.Params = json.RawMessage(data)
		}
	}
	return e, e.Validate()
}

// Validate creates the bot once, to check the strategy and parameters, and
// records the effective parameters and their hash
func (e *Entrant) Validate() error {
	if e.Label == "" || e.Strategy == "" {
		return fmt.Errorf("entrant needs a label and a strategy")
	}
	_, eff, err := bot.New(e.Strategy, e.Params, bot.Env{Seed: 1})
	if err != nil {
		return fmt.Errorf("entrant %s: %w", e.Label, err)
	}
	e.Effective = eff
	e.Hash = bot.Hash(eff)
	return nil
}
