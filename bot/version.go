package bot

import "encoding/json"

// The bot the ladder agent plays by default: updated when a new winner is
// promoted from the lab (see CLAUDE.md).
const (
	Version         = "0.0-tools"
	DefaultStrategy = "greedy"
)

// DefaultParams are the parameters of the default strategy (nil: its defaults)
var DefaultParams json.RawMessage = nil
