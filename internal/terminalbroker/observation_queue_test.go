package terminalbroker

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestAFullObservationQueueDropsRepeatsAndNeverAStateChange(t *testing.T) {
	p := &Peer{done: make(chan struct{}), wake: make(chan struct{}, 1), observed: map[string]observedState{}}
	change := func(session string, state terminalproto.SessionState, at int64) bool {
		s := &terminalproto.SessionChanged{State: state, ActivityAt: at}
		return p.queueObservation(terminalproto.Message{SessionID: session, Body: s}, p.repeats(session, s))
	}
	// One state change, then activity reports until the queue is full.
	for at := int64(1); at <= maxObservations; at++ {
		if !change("session-a", terminalproto.Running, at) {
			t.Fatal("refused with room left")
		}
	}
	// More activity and another session's state changes still fit: the oldest
	// repeats go, the state changes stay in the order they came.
	if !change("session-a", terminalproto.Running, 100) || !change("session-b", terminalproto.Running, 1) || !change("session-a", terminalproto.Exited, 101) {
		t.Fatal("a full queue with repeats to drop refused an observation")
	}
	if len(p.observations) != maxObservations {
		t.Fatal(len(p.observations))
	}
	var order []string
	latest := int64(0)
	for _, q := range p.observations {
		s := q.m.Body.(*terminalproto.SessionChanged)
		if !q.repeat {
			order = append(order, q.m.SessionID+":"+string(s.State))
		} else if s.ActivityAt > latest {
			latest = s.ActivityAt
		}
	}
	if len(order) != 3 || order[0] != "session-a:running" || order[1] != "session-b:running" || order[2] != "session-a:exited" {
		t.Fatalf("state changes lost or reordered: %v", order)
	}
	if latest != 100 {
		t.Fatalf("the newest activity report was dropped, not the oldest: %d", latest)
	}
	if first := p.observations[1].m.Body.(*terminalproto.SessionChanged); first.ActivityAt != 5 {
		t.Fatalf("the oldest repeats were not the ones dropped: %d", first.ActivityAt)
	}
	// With only state changes waiting, a repeat is dropped without ending the
	// connection, and a state change with no room is refused.
	p.observations = p.observations[:0]
	for i := 0; i < maxObservations; i++ {
		if !p.queueObservation(terminalproto.Message{SessionID: "session-c"}, false) {
			t.Fatal("refused with room left")
		}
	}
	if !change("session-b", terminalproto.Running, 2) || len(p.observations) != maxObservations {
		t.Fatal("a repeat with nothing to drop was not dropped quietly")
	}
	if change("session-b", terminalproto.Exited, 3) {
		t.Fatal("a state change was accepted with no room")
	}
}
