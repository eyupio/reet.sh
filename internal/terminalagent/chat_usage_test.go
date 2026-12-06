package terminalagent

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// usageWire runs one chat on a connection whose controller advertised exactly features, has its agent report each
// usage in turn and returns the usage events that went out, as the JSON an older controller would have to decode.
func usageWire(t *testing.T, features string, reports ...acpagent.Usage) []string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	home := t.TempDir()
	opts := terminalhost.ManagerOptions{Home: home, Consent: func() error { return nil }}
	sup := newChatSupervisor(ctx, opts)
	proc := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		proc.onEvent = opts.OnEvent
		return proc, nil
	}
	out := &sent{}
	header := terminalproto.LaunchFeature + "," + terminalproto.ACPFeature + "," + terminalproto.ACPHistoryFeature + "," + features
	handle, cleanup := FactoryWithChats(opts, &ChatSupervisor{s: sup})(ctx, http.DefaultClient, http.Header{terminalproto.FeatureHeader: {header}}, 1, out.send)
	defer cleanup()
	create := terminalproto.Message{Version: terminalproto.Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1,
		Body: &terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: home}}
	if err := handle(ctx, create); err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, func(m terminalproto.Message) bool {
		changed, ok := m.Body.(terminalproto.SessionChanged)
		return ok && changed.State == terminalproto.Running
	})
	for _, u := range reports {
		u := u
		proc.onEvent(acpagent.Event{Kind: "usage", Usage: &u})
	}
	// An event the chat holds back is not sent later, so a short wait is enough to see nothing arrive.
	time.Sleep(100 * time.Millisecond)
	var wire []string
	out.mu.Lock()
	defer out.mu.Unlock()
	for _, m := range out.msgs {
		if ev, ok := m.Body.(*terminalproto.ACPEvent); ok && ev.Kind == "usage" {
			data, err := terminalproto.Encode(m)
			if err != nil {
				t.Fatalf("a usage event that cannot be encoded was sent: %v", err)
			}
			wire = append(wire, string(data))
		}
	}
	return wire
}

var reasoningAndCost = acpagent.Usage{InputTokens: 1200, OutputTokens: 340, ThoughtTokens: 75, ContextUsed: 53000, ContextSize: 200000, CostMicros: 41_200, CostCurrency: "USD"}

func TestUsageCarriesReasoningAndCostOnlyToAControllerWithAcpUsageV2(t *testing.T) {
	both := terminalproto.ACPUsageFeature + "," + terminalproto.ACPUsageV2Feature
	wire := usageWire(t, both, reasoningAndCost)
	if len(wire) != 1 || !strings.Contains(wire[0], `"thoughtTokens":75`) || !strings.Contains(wire[0], `"costMicros":41200`) || !strings.Contains(wire[0], `"costCurrency":"USD"`) {
		t.Fatalf("a v2 controller was sent %v", wire)
	}

	// An older controller's strict decoder refuses the new keys, so none may reach it; it still gets the rest.
	wire = usageWire(t, terminalproto.ACPUsageFeature, reasoningAndCost)
	if len(wire) != 1 || !strings.Contains(wire[0], `"inputTokens":1200`) || !strings.Contains(wire[0], `"contextSize":200000`) {
		t.Fatalf("a v1 controller was sent %v", wire)
	}
	for _, key := range []string{"thoughtTokens", "costMicros", "costCurrency"} {
		if strings.Contains(wire[0], key) {
			t.Fatalf("a v1 controller was sent %s: %s", key, wire[0])
		}
	}

	// v2 stands on v1: a header that names it alone makes no report, and neither does one with neither.
	for _, features := range []string{terminalproto.ACPUsageV2Feature, ""} {
		if wire := usageWire(t, features, reasoningAndCost); len(wire) != 0 {
			t.Fatalf("features %q: usage was sent: %v", features, wire)
		}
	}
}

// A report that is all cost and reasoning has nothing left for a v1 controller, and an empty usage event is invalid.
func TestUsageThatIsOnlyV2FiguresIsNotSentToAV1Controller(t *testing.T) {
	onlyV2 := acpagent.Usage{ThoughtTokens: 9, CostMicros: 5, CostCurrency: "USD"}
	if wire := usageWire(t, terminalproto.ACPUsageFeature, onlyV2); len(wire) != 0 {
		t.Fatalf("an empty report was sent: %v", wire)
	}
	// A cost of zero the agent reported is still a report for a v2 controller.
	free := acpagent.Usage{CostCurrency: "GBP"}
	if wire := usageWire(t, terminalproto.ACPUsageFeature+","+terminalproto.ACPUsageV2Feature, free); len(wire) != 1 || !strings.Contains(wire[0], `"costCurrency":"GBP"`) {
		t.Fatalf("a reported zero cost was not sent: %v", wire)
	}
}
