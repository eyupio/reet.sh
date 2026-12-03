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
		uid     int64
		session string
	}
	var told []change
	b.OnChatChange(func(uid int64, session string) { told = append(told, change{uid, session}) })

	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "working"})
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "status", State: "idle"})
	if len(told) != 2 || told[1] != (change{uid, s.ID}) {
		t.Fatal("a status change was not told", told)
	}
	// Streamed text is not a change of state and must not wake anybody.
	b.publishChat(uid, s.ID, terminalproto.ACPEvent{Kind: "agent", Text: "typing"})
	if len(told) != 2 {
		t.Fatal("streamed text woke the watcher", told)
	}
}
