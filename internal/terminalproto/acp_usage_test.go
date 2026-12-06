package terminalproto

import (
	"strings"
	"testing"
)

func usageEvent(u ACPUsage) *ACPEvent { return &ACPEvent{Kind: "usage", Usage: &u} }

// acp-usage-v2 adds reasoning tokens and the agent's own cost to a usage report. A cost of zero the agent did report
// is a currency with no amount, which is not the same as no cost.
func TestACPUsageV2CarriesReasoningTokensAndCost(t *testing.T) {
	if ACPUsageV2Feature != "acp-usage-v2" || ACPUsageV2Feature == ACPUsageFeature {
		t.Fatalf("feature name %q", ACPUsageV2Feature)
	}
	for name, u := range map[string]ACPUsage{
		"reasoning":       {ThoughtTokens: 40},
		"cost":            {CostMicros: 41250, CostCurrency: "USD"},
		"zero cost":       {CostCurrency: "GBP"},
		"everything":      {InputTokens: 10, OutputTokens: 5, CachedTokens: 2, ThoughtTokens: 40, ContextUsed: 100, ContextSize: 1000, CostMicros: 1, CostCurrency: "EUR"},
		"cost and tokens": {InputTokens: 1, CostMicros: 7, CostCurrency: "USD"},
	} {
		data, err := Encode(acpMessage(usageEvent(u)))
		if err != nil {
			t.Fatalf("%s: encode: %v", name, err)
		}
		got, err := Decode(data)
		if err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		if event, ok := got.Body.(*ACPEvent); !ok || event.Usage == nil || *event.Usage != u {
			t.Fatalf("%s: round trip gave %+v", name, got.Body)
		}
	}
}

func TestACPUsageV2RefusesWhatIsNotAReportedCost(t *testing.T) {
	for name, u := range map[string]ACPUsage{
		"negative reasoning":     {InputTokens: 1, ThoughtTokens: -1},
		"huge reasoning":         {ThoughtTokens: maxACPUsageTokens + 1},
		"negative cost":          {CostMicros: -1, CostCurrency: "USD"},
		"huge cost":              {CostMicros: MaxACPUsageCostMicros + 1, CostCurrency: "USD"},
		"an amount with no unit": {CostMicros: 5},
		"lower case currency":    {CostMicros: 5, CostCurrency: "usd"},
		"short currency":         {CostMicros: 5, CostCurrency: "US"},
		"long currency":          {CostMicros: 5, CostCurrency: "DOLLARS"},
		"currency with a digit":  {CostCurrency: "U5D"},
		"currency with markup":   {CostCurrency: strings.Repeat("<", 3)},
	} {
		if _, err := Encode(acpMessage(usageEvent(u))); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// The v1 wire shape is unchanged: a report with none of the new fields encodes exactly as before.
func TestACPUsageWithoutV2FieldsEncodesAsBefore(t *testing.T) {
	data, err := Encode(acpMessage(usageEvent(ACPUsage{InputTokens: 1200, OutputTokens: 300, CachedTokens: 9000})))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"thoughtTokens", "costMicros", "costCurrency"} {
		if strings.Contains(string(data), key) {
			t.Fatalf("%s on a v1 report: %s", key, data)
		}
	}
}
