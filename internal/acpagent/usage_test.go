package acpagent

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestTurnUsageReadsWhatTheAgentReportsAndNothingElse(t *testing.T) {
	got := turnUsage(json.RawMessage(`{"stopReason":"end_turn","usage":{"inputTokens":1200,"outputTokens":340,"cachedReadTokens":9000,"cachedWriteTokens":100,"totalTokens":10640}}`))
	if got == nil || *got != (Usage{InputTokens: 1200, OutputTokens: 340, CachedTokens: 9100}) {
		t.Fatalf("camelCase: %+v", got)
	}
	got = turnUsage(json.RawMessage(`{"usage":{"input_tokens":5,"output_tokens":7}}`))
	if got == nil || *got != (Usage{InputTokens: 5, OutputTokens: 7}) {
		t.Fatalf("snake_case: %+v", got)
	}
	for name, raw := range map[string]string{
		"no usage":   `{"stopReason":"end_turn"}`,
		"all zero":   `{"usage":{"inputTokens":0,"outputTokens":0}}`,
		"negative":   `{"usage":{"inputTokens":-4,"outputTokens":-1}}`,
		"too large":  `{"usage":{"inputTokens":99999999999999999}}`,
		"not json":   `{"usage":`,
		"wrong type": `{"usage":{"inputTokens":"many"}}`,
	} {
		if got := turnUsage(json.RawMessage(raw)); got != nil {
			t.Fatalf("%s reported %+v", name, got)
		}
	}
}

func TestContextUsageNeedsAWindowSizeAndNeverExceedsIt(t *testing.T) {
	got := contextUsage(json.RawMessage(`{"sessionId":"s","update":{"sessionUpdate":"usage_update","used":53000,"size":200000}}`))
	if got == nil || *got != (Usage{ContextUsed: 53000, ContextSize: 200000}) {
		t.Fatalf("usage_update: %+v", got)
	}
	if got := contextUsage(json.RawMessage(`{"update":{"used":300000,"size":200000}}`)); got == nil || got.ContextUsed != 200000 {
		t.Fatalf("over the window: %+v", got)
	}
	for name, raw := range map[string]string{"no size": `{"update":{"used":10}}`, "zero size": `{"update":{"used":10,"size":0}}`, "negative": `{"update":{"used":1,"size":-5}}`} {
		if got := contextUsage(json.RawMessage(raw)); got != nil {
			t.Fatalf("%s reported %+v", name, got)
		}
	}
}

func TestTurnUsageReadsReasoningTokensAsTheirOwnFigure(t *testing.T) {
	got := turnUsage(json.RawMessage(`{"stopReason":"end_turn","usage":{"inputTokens":1200,"outputTokens":340,"thoughtTokens":75,"totalTokens":1615}}`))
	if got == nil || *got != (Usage{InputTokens: 1200, OutputTokens: 340, ThoughtTokens: 75}) {
		t.Fatalf("camelCase: %+v", got)
	}
	got = turnUsage(json.RawMessage(`{"usage":{"input_tokens":5,"output_tokens":7,"thought_tokens":3}}`))
	if got == nil || *got != (Usage{InputTokens: 5, OutputTokens: 7, ThoughtTokens: 3}) {
		t.Fatalf("snake_case: %+v", got)
	}
	// Reasoning alone is still a report, and a bad figure is dropped rather than guessed.
	if got := turnUsage(json.RawMessage(`{"usage":{"thoughtTokens":9}}`)); got == nil || got.ThoughtTokens != 9 {
		t.Fatalf("reasoning alone: %+v", got)
	}
	for name, raw := range map[string]string{"negative": `{"usage":{"thoughtTokens":-2}}`, "too large": `{"usage":{"thoughtTokens":99999999999999999}}`, "wrong type": `{"usage":{"thoughtTokens":"many"}}`} {
		if got := turnUsage(json.RawMessage(raw)); got != nil {
			t.Fatalf("%s reported %+v", name, got)
		}
	}
}

// The cost on a usage_update is the agent's running total. It is read as whole millionths, exactly, with no
// floating point, and only with a currency it names.
func TestContextUsageReadsTheAgentsCostInMicros(t *testing.T) {
	update := func(cost string) json.RawMessage {
		return json.RawMessage(`{"update":{"sessionUpdate":"usage_update","used":53000,"size":200000,"cost":` + cost + `}}`)
	}
	for cost, want := range map[string]int64{
		`{"amount":0.04,"currency":"USD"}`:                40_000,
		`{"amount":0.0412,"currency":"USD"}`:              41_200,
		`{"amount":12,"currency":"USD"}`:                  12_000_000,
		`{"amount":1.5e-3,"currency":"USD"}`:              1_500,
		`{"amount":0.0000015,"currency":"USD"}`:           2,
		`{"amount":0.0000014,"currency":"USD"}`:           1,
		`{"amount":0.1,"currency":"USD"}`:                 100_000,
		`{"amount":0.30000000000000004,"currency":"USD"}`: 300_000,
	} {
		got := contextUsage(update(cost))
		if got == nil || got.CostMicros != want || got.CostCurrency != "USD" || got.ContextUsed != 53000 || got.ContextSize != 200000 {
			t.Errorf("%s: %+v, want %d micros", cost, got, want)
		}
	}
	// A cost of zero is a report: the agent said the session has cost nothing.
	if got := contextUsage(update(`{"amount":0,"currency":"GBP"}`)); got == nil || got.CostMicros != 0 || got.CostCurrency != "GBP" {
		t.Errorf("zero cost: %+v", got)
	}
	// Without a usable cost the context is still read, with no currency to say a cost was reported.
	for name, cost := range map[string]string{
		"no currency":     `{"amount":0.04}`,
		"lower case":      `{"amount":0.04,"currency":"usd"}`,
		"a symbol":        `{"amount":0.04,"currency":"$"}`,
		"negative":        `{"amount":-0.04,"currency":"USD"}`,
		"a string":        `{"amount":"0.04","currency":"USD"}`,
		"too large":       `{"amount":1e30,"currency":"USD"}`,
		"absurd exponent": `{"amount":1e999999999,"currency":"USD"}`,
		"not a number":    `{"amount":null,"currency":"USD"}`,
		"not an object":   `0.04`,
	} {
		got := contextUsage(update(cost))
		if got == nil || *got != (Usage{ContextUsed: 53000, ContextSize: 200000}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A cost on an update that says nothing of the window is still kept.
	if got := contextUsage(json.RawMessage(`{"update":{"cost":{"amount":0.5,"currency":"EUR"}}}`)); got == nil || *got != (Usage{CostMicros: 500_000, CostCurrency: "EUR"}) {
		t.Errorf("cost without a window: %+v", got)
	}
}

// A prompt against the fake adapter's usage-cost scenario produces what the page needs: the session's cost so far
// from the usage_update, and the turn's tokens with the reasoning kept apart from the output.
func TestAPromptReportsTheAdaptersCostAndReasoningTokens(t *testing.T) {
	opts, got := options(t, "usage-cost", testVersion)
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Prompt(context.Background(), "count the files"); err != nil {
		t.Fatal(err)
	}
	var cost, turn *Usage
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && (cost == nil || turn == nil); time.Sleep(10 * time.Millisecond) {
		got.mu.Lock()
		for _, event := range got.all {
			switch {
			case event.Kind != "usage" || event.Usage == nil:
			case event.Usage.CostCurrency != "":
				cost = event.Usage
			case event.Usage.InputTokens > 0:
				turn = event.Usage
			}
		}
		got.mu.Unlock()
	}
	if cost == nil || *cost != (Usage{ContextUsed: 53000, ContextSize: 200000, CostMicros: 41_200, CostCurrency: "USD"}) {
		t.Fatalf("the usage_update's cost: %+v", cost)
	}
	if turn == nil || *turn != (Usage{InputTokens: 1200, OutputTokens: 340, ThoughtTokens: 75}) {
		t.Fatalf("the turn's tokens: %+v", turn)
	}
}
