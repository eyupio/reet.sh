package acpagent

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Usage is what an agent reports about its own consumption. Tokens are for
// one finished turn; the context figures are the agent's current state. The
// cost is the agent's running total for the session in millionths of its
// currency; no currency means the agent reported none, which is not a zero.
type Usage struct {
	InputTokens, OutputTokens, CachedTokens int64
	ContextUsed, ContextSize                int64
	// ThoughtTokens are the reasoning tokens of the turn, kept apart from the output.
	ThoughtTokens int64
	CostMicros    int64
	CostCurrency  string
}

const maxUsageTokens = 1 << 40

func usageNumber(values ...*int64) int64 {
	for _, v := range values {
		if v != nil && *v > 0 && *v <= maxUsageTokens {
			return *v
		}
	}
	return 0
}

// turnUsage reads the optional usage a prompt result carries. Agents name the
// fields in camelCase; some adapters pass their provider's snake_case through.
// A result without usage, or with nothing but zeros, reports nothing.
func turnUsage(result json.RawMessage) *Usage {
	var in struct {
		Usage *struct {
			InputTokens       *int64 `json:"inputTokens"`
			OutputTokens      *int64 `json:"outputTokens"`
			CachedReadTokens  *int64 `json:"cachedReadTokens"`
			CachedWriteTokens *int64 `json:"cachedWriteTokens"`
			ThoughtTokens     *int64 `json:"thoughtTokens"`
			InputSnake        *int64 `json:"input_tokens"`
			OutputSnake       *int64 `json:"output_tokens"`
			CachedReadSnake   *int64 `json:"cached_read_tokens"`
			CachedWriteSnake  *int64 `json:"cached_write_tokens"`
			ThoughtSnake      *int64 `json:"thought_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(result, &in) != nil || in.Usage == nil {
		return nil
	}
	u := in.Usage
	out := &Usage{InputTokens: usageNumber(u.InputTokens, u.InputSnake), OutputTokens: usageNumber(u.OutputTokens, u.OutputSnake)}
	out.CachedTokens = usageNumber(u.CachedReadTokens, u.CachedReadSnake) + usageNumber(u.CachedWriteTokens, u.CachedWriteSnake)
	out.ThoughtTokens = usageNumber(u.ThoughtTokens, u.ThoughtSnake)
	if out.InputTokens+out.OutputTokens+out.CachedTokens+out.ThoughtTokens == 0 {
		return nil
	}
	return out
}

// costMicros reads an ACP cost amount (a JSON number of whole currency units)
// as millionths, rounded to the nearest, with exact arithmetic and no floating
// point. A string, a negative number and anything past the bound are no cost.
func costMicros(amount json.RawMessage) (int64, bool) {
	s := string(amount)
	if s == "" || len(s) > 32 || s[0] < '0' || s[0] > '9' {
		return 0, false
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		// A real amount needs no exponent beyond this; refusing the rest keeps a hostile one cheap to read.
		if exp, err := strconv.Atoi(strings.TrimPrefix(s[i+1:], "+")); err != nil || exp < -30 || exp > 30 {
			return 0, false
		}
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, false
	}
	r.Mul(r, big.NewRat(1_000_000, 1))
	// Half up: floor((2n+d) / 2d).
	n := new(big.Int).Mul(r.Num(), big.NewInt(2))
	n.Add(n, r.Denom()).Quo(n, new(big.Int).Lsh(r.Denom(), 1))
	if !n.IsInt64() || n.Int64() > terminalproto.MaxACPUsageCostMicros {
		return 0, false
	}
	return n.Int64(), true
}

// contextUsage reads a usage_update: how many tokens are in the agent's
// context and how large the window is, and the cost of the session so far when
// the agent says one (the update's cost is a running total, so each replaces
// the last). An update with neither reports nothing.
func contextUsage(update json.RawMessage) *Usage {
	var in struct {
		Update struct {
			Used *int64          `json:"used"`
			Size *int64          `json:"size"`
			Cost json.RawMessage `json:"cost"`
		} `json:"update"`
	}
	if json.Unmarshal(update, &in) != nil {
		return nil
	}
	out := &Usage{}
	if size := usageNumber(in.Update.Size); size > 0 {
		out.ContextSize = size
		out.ContextUsed = min(usageNumber(in.Update.Used), size)
	}
	var cost struct {
		Amount   json.RawMessage `json:"amount"`
		Currency string          `json:"currency"`
	}
	if json.Unmarshal(in.Update.Cost, &cost) == nil && terminalproto.ValidUsageCurrency(cost.Currency) {
		if micros, ok := costMicros(cost.Amount); ok {
			out.CostMicros, out.CostCurrency = micros, cost.Currency
		}
	}
	if *out == (Usage{}) {
		return nil
	}
	return out
}
