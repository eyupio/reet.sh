package terminalbroker

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Gaffer follows a working chat by looking at it on a timer. The broker therefore says at once when a chat's turn
// ends or a question or approval is asked or answered, so the look is not left to the timer.
func TestAChatsStateChangeIsToldToWhoWatchesIt(t *testing.T) {
	b, _, uid, agent := chatFixtureScript(t, nil, nil, nil, nil)
	s := chatSession(t, b, uid, agent)
	type change struct {
		uid            int64
		session, state string
	}
	var told []change
	b.OnChatChange(func(uid int64, session, state string) { told = append(told, change{uid, session, state}) })

	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "working"})
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "idle"})
	if len(told) != 2 || told[0] != (change{uid, s.ID, "working"}) || told[1] != (change{uid, s.ID, "finished"}) {
		t.Fatal("a status change was not told with its new state", told)
	}
	// Streamed text, and a state that did not change, are not told.
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "agent", Text: "typing"})
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "idle"})
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "permission_resolved", PermissionID: "unknown"})
	if len(told) != 2 {
		t.Fatal("an event that changed nothing woke the watcher", told)
	}
}
