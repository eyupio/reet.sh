package store

import (
	"encoding/json"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func chatEventJSON(text string) []byte {
	data, _ := json.Marshal(terminalproto.ACPEvent{Kind: "user", Text: text})
	return data
}

func TestTerminalChatTranscriptIsBoundedAndOrdered(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	const session = "session-0123456789"

	for i := int64(1); i <= 3; i++ {
		if err := s.AppendTerminalChatEventFor(uid, session, i, i, chatEventJSON("one")); err != nil {
			t.Fatal(err)
		}
	}
	// A retried sequence is idempotent.
	if err := s.AppendTerminalChatEventFor(uid, session, 3, 3, chatEventJSON("one")); err != nil {
		t.Fatal(err)
	}
	events, err := s.TerminalChatEventsFor(uid, session)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Seq != 1 || events[2].Seq != 3 {
		t.Fatalf("transcript: %+v", events)
	}

	if err := s.DeleteTerminalChatEventsFor(uid, session); err != nil {
		t.Fatal(err)
	}
	events, err = s.TerminalChatEventsFor(uid, session)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("transcript after delete: %+v", events)
	}
}

func TestTerminalChatTranscriptRefusesInvalidEvents(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	const session = "session-0123456789"
	if err := s.AppendTerminalChatEventFor(uid, session, 1, 1, []byte("not json")); err == nil {
		t.Fatal("invalid event accepted")
	}
	if err := s.AppendTerminalChatEventFor(uid, session, 0, 1, chatEventJSON("one")); err == nil {
		t.Fatal("zero sequence accepted")
	}
	if err := s.AppendTerminalChatEventFor(uid, "short", 1, 1, chatEventJSON("one")); err == nil {
		t.Fatal("invalid session accepted")
	}
}

// The ring folds the later states of one message or tool call into the event that started it, so that event's row is
// stored again as it grows. A row for anything else is never replaced.
func TestAppendTerminalChatEventsRewritesOnlyTheSameMessageOrToolCall(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	const session = "chat-session-0001"
	for _, step := range []struct{ event, want string }{
		{`{"kind":"tool","toolCallId":"call_1","status":"pending"}`, `{"kind":"tool","toolCallId":"call_1","status":"pending"}`},
		{`{"kind":"tool","toolCallId":"call_1","status":"completed"}`, `{"kind":"tool","toolCallId":"call_1","status":"completed"}`},
		{`{"kind":"tool","toolCallId":"call_2","status":"pending"}`, `{"kind":"tool","toolCallId":"call_1","status":"completed"}`},
		{`{"kind":"user","text":"hello"}`, `{"kind":"tool","toolCallId":"call_1","status":"completed"}`},
	} {
		if err := s.AppendTerminalChatEventFor(uid, session, 1, 1, []byte(step.event)); err != nil {
			t.Fatal(err)
		}
		events, err := s.TerminalChatEventsFor(uid, session)
		if err != nil || len(events) != 1 || string(events[0].Event) != step.want {
			t.Fatalf("after %s: %d events, %v", step.event, len(events), err)
		}
	}
	for _, text := range []string{"first", "second"} {
		if err := s.AppendTerminalChatEventFor(uid, session, 2, 1, []byte(`{"kind":"user","text":"`+text+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if events, err := s.TerminalChatEventsFor(uid, session); err != nil || len(events) != 2 || string(events[1].Event) != `{"kind":"user","text":"first"}` {
		t.Fatalf("a message was replaced: %v", err)
	}
}
