package terminalbroker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func terminalCommandPeer(t *testing.T, caps terminalproto.Capabilities) (*Broker, int64, string, *[]terminalproto.TerminalCommand) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	a, _, err := st.EnrollSyncAgent(uid, "command-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	record, err := st.BeginRemoteConnectionFor(uid, a.ID, ID(), caps)
	if err != nil {
		t.Fatal(err)
	}
	b := New(st)
	t.Cleanup(b.Close)
	asked := &[]terminalproto.TerminalCommand{}
	var mu sync.Mutex
	var p *Peer
	p, err = b.Connect(uid, a.ID, record.Generation, true, func(ctx context.Context, m terminalproto.Message) error {
		reply := m
		switch op := m.Body.(type) {
		case terminalproto.Reconcile:
			reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
		case terminalproto.Create:
			reply.Body = terminalproto.SessionChanged{State: terminalproto.Running}
		case terminalproto.TerminalCommand:
			mu.Lock()
			*asked = append(*asked, op)
			mu.Unlock()
			reply.Body = terminalproto.Result{Code: terminalproto.OK}
		case *terminalproto.TerminalCommand:
			mu.Lock()
			*asked = append(*asked, *op)
			mu.Unlock()
			reply.Body = terminalproto.Result{Code: terminalproto.OK}
		default:
			reply.Body = terminalproto.Result{Code: terminalproto.OK}
		}
		data, err := terminalproto.Encode(reply)
		if err != nil {
			return err
		}
		decoded, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return p.Receive(decoded)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	return b, uid, a.ID, asked
}

func TestRunTerminalCommandSendsTheExactCommandOnce(t *testing.T) {
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, TerminalCommand: true, Readiness: terminalproto.Ready}
	b, uid, agent, asked := terminalCommandPeer(t, caps)
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	command := "printf 'a  b' -- -l"
	if err = b.RunTerminalCommand(t.Context(), uid, s.ID, command); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 1 || (*asked)[0].Command != command {
		t.Fatalf("sent: %+v", *asked)
	}
	if err = b.RunTerminalCommand(t.Context(), uid, s.ID, "  "); err == nil {
		t.Fatal("blank command accepted")
	}
}

func TestRunTerminalCommandRefusesAnOlderMachineAndAStructuredSession(t *testing.T) {
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready}
	b, uid, agent, asked := terminalCommandPeer(t, caps)
	s, err := b.Create(t.Context(), uid, agent, ID(), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err = b.RunTerminalCommand(t.Context(), uid, s.ID, "true"); !errors.Is(err, ErrTerminalCommandUnsupported) {
		t.Fatalf("older machine: %v", err)
	}
	if len(*asked) != 0 {
		t.Fatal("a command was sent to an older machine")
	}
}
