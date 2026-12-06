package terminalagent

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agenthealth"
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

// usageConn attaches a control connection that took usage (and, with v2, reasoning and cost) and sends through send.
func usageConn(sup *chatSupervisor, generation int64, send func(context.Context, terminalproto.Message) error, v2 bool) *chatHost {
	return sup.attach(sup.ctx, generation, send, true, true, false, false, false, false, true, false, v2)
}

// usageChatHost runs one chat on a first connection, so a test can end that connection and make the chat report.
func usageChatHost(t *testing.T, send func(context.Context, terminalproto.Message) error) (*chatHost, *fakeChat) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: t.TempDir()})
	proc := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		proc.onEvent = opts.OnEvent
		return proc, nil
	}
	h := usageConn(sup, 1, send, true)
	if _, err := h.open("request-0123456789", "session-0123456789", terminalproto.Create{
		Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: sup.opts.Home,
	}, true); err != nil {
		t.Fatal(err)
	}
	return h, proc
}

func (s *sent) usage() []terminalproto.ACPUsage {
	var found []terminalproto.ACPUsage
	for _, e := range s.events("usage") {
		found = append(found, *e.Usage)
	}
	return found
}

func report(proc *fakeChat, input int64) {
	proc.onEvent(acpagent.Event{Kind: "usage", Usage: &acpagent.Usage{InputTokens: input, ContextUsed: input * 10, ContextSize: 200000, CostMicros: input, CostCurrency: "USD"}})
}

// A report made while no connection is attached never reached the controller, so it can wait and be sent, once and in
// order, when the next one comes; the figures its controller cannot take are left off as they are for any report.
func TestUsageMadeWhileDisconnectedIsSentInOrderAfterTheNextConnection(t *testing.T) {
	first := &sent{}
	h, proc := usageChatHost(t, first.send)
	h.close()
	for _, n := range []int64{100, 200, 300} {
		report(proc, n)
	}
	if got := first.usage(); len(got) != 0 {
		t.Fatalf("usage went to a connection that had ended: %+v", got)
	}

	next := &sent{}
	later := usageConn(h.sup, 2, next.send, false)
	defer later.close()
	report(proc, 400)
	got := next.usage()
	if len(got) != 4 {
		t.Fatalf("the next connection was sent %d reports, want the three made while it was away and the new one: %+v", len(got), got)
	}
	for i, want := range []int64{100, 200, 300, 400} {
		if got[i].InputTokens != want || got[i].ContextUsed != want*10 {
			t.Fatalf("report %d = %+v, want input %d", i, got[i], want)
		}
		if got[i].CostMicros != 0 || got[i].CostCurrency != "" || got[i].ThoughtTokens != 0 {
			t.Fatalf("a v1 controller was sent v2 figures: %+v", got[i])
		}
	}
}

// A controller that does not take usage is sent none of what waited, and a later one that does is not sent it either.
func TestWaitingUsageIsDroppedForAControllerThatDoesNotTakeIt(t *testing.T) {
	h, proc := usageChatHost(t, (&sent{}).send)
	h.close()
	report(proc, 100)
	old := &sent{}
	older := h.sup.attach(h.sup.ctx, 2, old.send, true, true)
	older.close()
	newer := &sent{}
	h2 := usageConn(h.sup, 3, newer.send, true)
	defer h2.close()
	if got := old.usage(); len(got) != 0 {
		t.Fatalf("an older controller was sent usage: %+v", got)
	}
	if got := newer.usage(); len(got) != 0 {
		t.Fatalf("a report made for no controller that could take it was sent later: %+v", got)
	}
}

// A send that fails may have reached the controller, and a usage report adds to its totals, so it is never sent again.
// What was made after the connection failed was never sent, so that waits.
func TestUsageWhoseSendFailedIsNotSentAgain(t *testing.T) {
	broken := &sent{}
	failing := func(ctx context.Context, m terminalproto.Message) error {
		if e, ok := m.Body.(*terminalproto.ACPEvent); ok && e.Kind == "usage" {
			return errors.New("write failed: connection reset")
		}
		return broken.send(ctx, m)
	}
	h, proc := usageChatHost(t, failing)
	report(proc, 100)
	report(proc, 200)
	h.close()
	report(proc, 300)

	next := &sent{}
	later := usageConn(h.sup, 2, next.send, true)
	defer later.close()
	got := next.usage()
	if len(got) != 2 || got[0].InputTokens != 200 || got[1].InputTokens != 300 {
		t.Fatalf("after the reconnect: %+v, want only the reports that were never sent (200, 300)", got)
	}
}

// A locked machine refuses the send before anything is written, so the report is certain not to have been received.
func TestUsageHeldWhileTheMachineIsLockedIsSentAfterwards(t *testing.T) {
	locked := &sent{}
	hold := func(ctx context.Context, m terminalproto.Message) error {
		if e, ok := m.Body.(*terminalproto.ACPEvent); ok && e.Kind == "usage" {
			return agenthealth.ErrChatsHeld
		}
		return locked.send(ctx, m)
	}
	h, proc := usageChatHost(t, hold)
	report(proc, 100)
	report(proc, 200)
	h.close()

	next := &sent{}
	later := usageConn(h.sup, 2, next.send, true)
	defer later.close()
	got := next.usage()
	if len(got) != 2 || got[0].InputTokens != 100 || got[1].InputTokens != 200 {
		t.Fatalf("after the machine was unlocked: %+v, want 100 then 200", got)
	}
}

// What waits is bounded and in memory: the oldest reports go first, the loss is logged once with its count.
func TestOnlyTheNewestTwoHundredWaitingUsageReportsAreKept(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h, proc := usageChatHost(t, (&sent{}).send)
	h.close()
	for n := int64(1); n <= 250; n++ {
		report(proc, n)
	}
	if logged.Len() != 0 {
		t.Fatalf("logged before anything could be told: %q", logged.String())
	}
	next := &sent{}
	later := usageConn(h.sup, 2, next.send, true)
	defer later.close()
	got := next.usage()
	if len(got) != 200 {
		t.Fatalf("kept %d reports, want the newest 200", len(got))
	}
	if got[0].InputTokens != 51 || got[199].InputTokens != 250 {
		t.Fatalf("kept reports from %d to %d, want 51 to 250", got[0].InputTokens, got[199].InputTokens)
	}
	if n := strings.Count(logged.String(), "usage"); n != 1 || !strings.Contains(logged.String(), "50") {
		t.Fatalf("the loss was logged %d times: %q", n, logged.String())
	}
}
