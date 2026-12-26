package terminalbroker

import (
	"context"
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// lockMachine records what a locked machine reports: terminal access off,
// with machine-lock-v1's Locked set.
func lockMachine(t *testing.T, b *Broker, p *Peer, uid int64, agent string) {
	t.Helper()
	rec, err := b.st.RemoteCapabilitiesRawFor(uid, agent)
	if err != nil {
		t.Fatal(err)
	}
	caps := rec.Capabilities
	caps.TerminalEnabled, caps.Readiness, caps.Locked = false, terminalproto.DisabledLocally, true
	if err = b.st.UpdateRemoteCapabilitiesFor(uid, agent, rec.InstanceID, rec.Generation, caps); err != nil {
		t.Fatal(err)
	}
	p.Capabilities(false)
}

func TestALockedMachineIsRefusedAsLockedBeforeAnythingIsReserved(t *testing.T) {
	b, p, uid, agent := fixture(t)
	if b.Locked(uid, agent) {
		t.Fatal("an unlocked machine read as locked")
	}
	lockMachine(t, b, p, uid, agent)
	if !b.Locked(uid, agent) || b.Ready(uid, agent) {
		t.Fatal("a locked machine read as ready")
	}
	_, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Work", Cols: 80, Rows: 24})
	if !errors.Is(err, ErrLocked) || err.Error() != terminalproto.LockedSentence {
		t.Fatalf("create on a locked machine: %v", err)
	}
	// Callers that treat a machine that is not ready keep doing so.
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("a locked machine stopped reading as not ready: %v", err)
	}
	if sessions, _ := b.st.TerminalSessionsFor(uid); len(sessions) != 0 {
		t.Fatalf("a locked machine had work reserved: %+v", sessions)
	}
	if ErrLocked != store.ErrMachineLocked {
		t.Fatal("the broker and the store disagree on the lock")
	}
}

// Whatever the request, a locked answer from the machine is ErrLocked.
func TestALockedAnswerIsErrLocked(t *testing.T) {
	_, p, _, _ := fixture(t)
	p.send = func(_ context.Context, m terminalproto.Message) error {
		m.Body = terminalproto.Result{Code: terminalproto.Locked}
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		decoded, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return p.Receive(decoded)
	}
	if _, err := p.call(t.Context(), terminalproto.Message{Body: terminalproto.Browse{Path: "~"}}); !errors.Is(err, ErrLocked) {
		t.Fatalf("a locked answer read as %v", err)
	}
}

// A log that runs on a machine that was then locked can still be stopped from
// here; starting one or reading where it is does not reach the machine.
func TestALockedMachineStillStopsAPaneLog(t *testing.T) {
	b, p, uid, agent := fixture(t)
	rec, err := b.st.RemoteCapabilitiesRawFor(uid, agent)
	if err != nil {
		t.Fatal(err)
	}
	rec.Capabilities.PaneLog = true
	if err = b.st.UpdateRemoteCapabilitiesFor(uid, agent, rec.InstanceID, rec.Generation, rec.Capabilities); err != nil {
		t.Fatal(err)
	}
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Work", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	lockMachine(t, b, p, uid, agent)
	asked := ""
	p.send = func(_ context.Context, m terminalproto.Message) error {
		asked = m.Body.(terminalproto.PaneLog).Action
		m.Body = terminalproto.PaneLogState{}
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		reply, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return p.Receive(reply)
	}
	for _, action := range []string{terminalproto.PaneLogOn, terminalproto.PaneLogStatus} {
		if _, _, err := b.PaneLog(t.Context(), uid, s.ID, action); err == nil || asked != "" {
			t.Fatalf("%s reached a locked machine: %v", action, err)
		}
	}
	if _, state, err := b.PaneLog(t.Context(), uid, s.ID, terminalproto.PaneLogOff); err != nil || asked != terminalproto.PaneLogOff || state.On {
		t.Fatalf("stopping a log on a locked machine: %+v %v (asked %q)", state, err, asked)
	}
}

// A create that the machine refused as locked, or that never left because the connection had no room for it, started
// nothing: its record is closed at once and not left as one that may have started an agent.
func TestACreateThatStartedNothingIsNotLeftOpen(t *testing.T) {
	for name, want := range map[string]error{"locked": ErrLocked, "no room": ErrNoRoom} {
		f := launchFixture(t, launchCapabilities("claude"))
		f.reply = func(terminalproto.Create) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Locked} }
		p, err := f.b.peer(f.uid, f.agent, true)
		if err != nil {
			t.Fatal(name, err)
		}
		if name == "no room" {
			p.mu.Lock()
			for range 32 {
				p.calls[ID()] = make(chan terminalproto.Message, 1)
			}
			p.mu.Unlock()
		}
		request, in := ID(), terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/test/site"}
		s, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in)
		if !errors.Is(err, want) || started {
			t.Fatalf("%s: started %v, %v", name, started, err)
		}
		if open, err := f.st.TerminalCreateOpenFor(f.uid, f.agent, request); err != nil || open {
			t.Fatalf("%s: the create is still open: %v %v", name, open, err)
		}
		again, started, err := f.b.CreateSession(t.Context(), f.uid, f.agent, request, in)
		if again.ID != s.ID || started || err != nil || again.State != terminalproto.Lost {
			t.Fatalf("%s: asked again: %+v, started %v, %v", name, again, started, err)
		}
	}
}
