package store

import (
	"errors"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestAnUnchangedRunningObservationWritesNothing(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	first, err := s.TerminalSessionFor(uid, sess.ID)
	if err != nil || first.State != terminalproto.Running {
		t.Fatal(first.State, err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.TerminalSessionFor(uid, sess.ID); again.UpdatedAt != first.UpdatedAt {
		t.Fatalf("a repeat of running moved updated_at from %d to %d", first.UpdatedAt, again.UpdatedAt)
	}
	// The short path still refuses what the full one does, and a change is still recorded.
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation+1, terminalproto.Running, nil); !errors.Is(err, ErrTerminalConflict) {
		t.Fatalf("a stale generation: %v", err)
	}
	zero := 0
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
		t.Fatal(err)
	}
	if exited, _ := s.TerminalSessionFor(uid, sess.ID); exited.State != terminalproto.Exited {
		t.Fatal(exited.State)
	}
}
