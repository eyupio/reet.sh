package terminalbroker

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func ringEvents(t *testing.T, l *chatLog) ([]ChatEvent, bool) {
	t.Helper()
	snapshot, truncated, _, cancel := l.subscribe()
	cancel()
	for i := range snapshot {
		if i > 0 && snapshot[i].Seq <= snapshot[i-1].Seq {
			t.Fatalf("event %d has seq %d after %d: a browser drops it", i, snapshot[i].Seq, snapshot[i-1].Seq)
		}
	}
	return snapshot, truncated
}

// One command that prints a lot reports its whole output again with every line. Those reports are states of one tool
// call, so they must not push the conversation out of the history.
func TestAChattyCommandDoesNotPushOutTheConversation(t *testing.T) {
	l := newChatLog()
	for i := range 20 {
		l.publish(terminalproto.ACPEvent{Kind: "user", Text: fmt.Sprintf("question %d", i)})
		l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: fmt.Sprintf("msg_%d", i), Text: "answer"})
	}
	_, _, live, cancel := l.subscribe()
	defer cancel()
	first := l.seq + 1
	l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "Run the tests", ToolKind: "execute", Status: "pending", Command: "make test"})
	l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_after", Text: "Running them now."})
	for i := range 180 {
		l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", Status: "in_progress", Text: strings.Repeat("x", 8<<10-4) + fmt.Sprint(i)})
	}
	l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", Status: "completed", DurationMs: 8000})

	snapshot, truncated := ringEvents(t, l)
	if truncated || len(snapshot) != 42 {
		t.Fatalf("the history holds %d events, truncated=%v; want all 42", len(snapshot), truncated)
	}
	tool := snapshot[40]
	if tool.Seq != first || tool.Title != "Run the tests" || tool.Command != "make test" || tool.ToolKind != "execute" ||
		tool.Status != "completed" || tool.DurationMs != 8000 || !strings.HasSuffix(tool.Text, "179") {
		t.Fatalf("the tool call's last state was not kept in its place: %+v", tool.Seq)
	}
	if snapshot[41].Text != "Running them now." {
		t.Fatal("the text after the tool call moved")
	}
	// An open page still gets each report as it comes, numbered after everything it has.
	for want := first; want <= l.seq; want++ {
		if got := <-live; got.Seq != want {
			t.Fatalf("live event %d, want %d", got.Seq, want)
		}
	}
}

func TestALongReplyIsKeptWhole(t *testing.T) {
	l := newChatLog()
	l.publish(terminalproto.ACPEvent{Kind: "user", Text: "Write the plan"})
	want := ""
	for i := range 6000 {
		token := fmt.Sprintf("tok%d ", i)
		want += token
		l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_long", Text: token})
	}
	snapshot, truncated := ringEvents(t, l)
	got := ""
	for _, event := range snapshot[1:] {
		if len(event.Text) > maxFoldedText {
			t.Fatalf("one event holds %d bytes of text", len(event.Text))
		}
		got += event.Text
	}
	if truncated || snapshot[0].Kind != "user" || got != want {
		t.Fatalf("kept %d of %d bytes, truncated=%v", len(got), len(want), truncated)
	}
	bytes := 0
	for _, event := range l.events {
		bytes += event.size
	}
	if bytes != l.bytes {
		t.Fatalf("the ring counts %d bytes and holds %d", l.bytes, bytes)
	}
}

// Thinking streams as deltas under one tool call id; a tool's output is its latest state. The two are never mixed.
func TestThinkingIsAppendedAndOnlyWhileItIsTheLastEvent(t *testing.T) {
	l := newChatLog()
	think := func(text, status string) {
		l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "think_1", ToolKind: "think", Status: status, Text: text})
	}
	think("Look at ", "in_progress")
	think("the store.", "in_progress")
	l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", ToolKind: "read", Status: "completed"})
	think(" Then the ring.", "completed")
	snapshot, _ := ringEvents(t, l)
	if len(snapshot) != 3 || snapshot[0].Text != "Look at the store." || snapshot[2].Text != " Then the ring." {
		t.Fatalf("thinking was not kept in order: %+v", snapshot)
	}
}

// Work that goes on after its turn ended is not folded back into the turn: the status that ended it would then stop the
// tool on a reload, and its end would not raise the seq that Gaffer's goals read as progress.
func TestAReportAfterTheTurnEndedStaysAfterIt(t *testing.T) {
	l := newChatLog()
	report := func(status, text string) {
		l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", ToolKind: "execute", Status: status, Text: text})
	}
	l.publish(terminalproto.ACPEvent{Kind: "user", Text: "Start the server"})
	report("in_progress", "one")
	l.publish(terminalproto.ACPEvent{Kind: "status", State: "idle", Background: 1})
	for i := range 50 {
		report("in_progress", fmt.Sprintf("line %d", i))
	}
	if snapshot, _ := ringEvents(t, l); len(snapshot) != 4 || snapshot[1].Text != "one" || snapshot[3].Text != "line 49" {
		t.Fatalf("late output is not one event after the idle status: %d events", len(snapshot))
	}
	report("completed", "")
	report("completed", "")
	snapshot, _ := ringEvents(t, l)
	if len(snapshot) != 5 || snapshot[4].Status != "completed" || snapshot[4].Seq != l.seq-1 {
		t.Fatalf("the late end is not one new event: %d events", len(snapshot))
	}
}

// What a restarted controller reads back is what the ring held, also for a row that was stored and then grew.
func TestFoldedEventsAreStoredAsTheRingHoldsThem(t *testing.T) {
	l, st := batchedChatLog(t)
	l.publish(terminalproto.ACPEvent{Kind: "user", Text: "Go"})
	var stop atomic.Bool
	var flushing sync.WaitGroup
	for range 4 {
		flushing.Go(func() {
			for !stop.Load() {
				l.flush()
			}
		})
	}
	for i := range 400 {
		l.publish(terminalproto.ACPEvent{Kind: "tool", ToolCallID: "call_1", ToolKind: "execute", Status: "in_progress", Text: fmt.Sprintf("line %d", i)})
		l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg_1", Text: fmt.Sprintf("%d,", i)})
	}
	stop.Store(true)
	flushing.Wait()
	want, _ := ringEvents(t, l)
	l.close()
	again := newChatLog()
	again.st, again.uid, again.sessionID = st, l.uid, l.sessionID
	got, truncated := ringEvents(t, again)
	if truncated || !reflect.DeepEqual(got, want) {
		t.Fatalf("read back %d events, truncated=%v; want the ring's %d", len(got), truncated, len(want))
	}
	if len(got) != 3 || got[1].Text != "line 399" || !strings.HasSuffix(got[2].Text, "398,399,") {
		t.Fatalf("the stored transcript lost the newest state: %d events", len(got))
	}
}
