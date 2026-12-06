package terminalproto

// ACPUsageFeature lets a machine report what a chat's agent says it used: the
// tokens of a finished turn and how full its context window is. A machine
// sends it only to a controller that advertises the feature, because an older
// controller refuses an event kind it does not know.
const ACPUsageFeature = "acp-usage-v1"

// ACPUsageV2Feature adds the agent's reasoning tokens and its own cost to a
// usage report. It stands on acp-usage-v1. An older controller's strict decoder
// refuses the fields, so a machine sends them only to a controller that
// advertises it and drops them for any other.
const ACPUsageV2Feature = "acp-usage-v2"

// ACPUsage is the agent's own report, passed on as numbers only. The token
// counts are for one finished turn and are added up by the controller; the
// context figures are the agent's current state and replace the last ones. A
// zero ContextSize means the agent did not say.
//
// The cost is the agent's running total for the session, in millionths of
// CostCurrency, and replaces the last one; it is never added. An empty
// CostCurrency means the report carries no cost, which is not a cost of zero.
type ACPUsage struct {
	InputTokens   int64  `json:"inputTokens,omitempty"`
	OutputTokens  int64  `json:"outputTokens,omitempty"`
	CachedTokens  int64  `json:"cachedTokens,omitempty"`
	ContextUsed   int64  `json:"contextUsed,omitempty"`
	ContextSize   int64  `json:"contextSize,omitempty"`
	ThoughtTokens int64  `json:"thoughtTokens,omitempty"`
	CostMicros    int64  `json:"costMicros,omitempty"`
	CostCurrency  string `json:"costCurrency,omitempty"`
}

const (
	maxACPUsageTokens = 1 << 40
	// MaxACPUsageCostMicros is a bound, not a price: a million units of the currency.
	MaxACPUsageCostMicros = 1_000_000 * 1_000_000
)

// ValidUsageCurrency reports whether s is an ISO 4217 code: three capital letters.
func ValidUsageCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

func (u ACPUsage) valid() bool {
	for _, n := range []int64{u.InputTokens, u.OutputTokens, u.CachedTokens, u.ContextUsed, u.ContextSize, u.ThoughtTokens} {
		if n < 0 || n > maxACPUsageTokens {
			return false
		}
	}
	if u.CostMicros < 0 || u.CostMicros > MaxACPUsageCostMicros || (u.CostCurrency != "" || u.CostMicros > 0) && !ValidUsageCurrency(u.CostCurrency) {
		return false
	}
	// A reported cost of zero says something, so a currency alone is a report.
	return u.InputTokens+u.OutputTokens+u.CachedTokens+u.ContextUsed+u.ContextSize+u.ThoughtTokens > 0 || u.CostCurrency != ""
}
