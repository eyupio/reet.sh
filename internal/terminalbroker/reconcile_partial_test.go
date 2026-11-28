package terminalbroker

import (
	"context"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine with more live sessions than a snapshot holds lists the 32 that
// fit as incomplete. It connects, stays connected, and none of its sessions,
// listed or not, is marked lost.
func TestAMachineWithThirtyThreeLiveSessionsStaysConnectedAndLosesNone(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	a, _, err := st.EnrollSyncAgent(uid, "fixture", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", HealthEnabled: true, TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready}
	connect := func(b *Broker, sessions *[]terminalproto.SessionSnapshot, mu *sync.Mutex) *Peer {
		record, err := st.BeginRemoteConnectionFor(uid, a.ID, ID(), caps)
		if err != nil {
			t.Fatal(err)
		}
		var p *Peer
		p, err = b.Connect(uid, a.ID, record.Generation, true, func(ctx context.Context, m terminalproto.Message) error {
			mu.Lock()
			defer mu.Unlock()
			reply := m
			switch op := m.Body.(type) {
			case terminalproto.Reconcile:
				// What the machine sends: live first, the 32 that fit, and
				// incomplete when a live one had to be left out.
				list := *sessions
				complete := len(list) <= 32
				if !complete {
					list = list[:32]
				}
				reply.Body = terminalproto.Reconcile{Complete: complete, Sessions: list}
			case terminalproto.Create:
				*sessions = append(*sessions, terminalproto.SessionSnapshot{ID: m.SessionID, Title: op.Title, State: terminalproto.Running})
				reply.Body = terminalproto.SessionChanged{State: terminalproto.Running}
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
		return p
	}
	var mu sync.Mutex
	var sessions []terminalproto.SessionSnapshot
	b := New(st)
	t.Cleanup(b.Close)
	p := connect(b, &sessions, &mu)
	if err = p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	for range 33 {
		if _, err := b.Create(t.Context(), uid, a.ID, ID(), terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}); err != nil {
			t.Fatal(err)
		}
	}
	// The machine connects afresh, as after a controller restart: the first
	// reconcile of a connection is the one that used to fail and close it.
	p = connect(b, &sessions, &mu)
	if err = p.Synchronize(t.Context()); err != nil {
		t.Fatalf("a machine with 33 live sessions could not synchronise: %v", err)
	}
	select {
	case <-p.Done():
		t.Fatal("the connection was closed")
	default:
	}
	if !p.isReady() {
		t.Fatal("the connection is not usable")
	}
	rows, err := st.TerminalSessionsFor(uid)
	if err != nil || len(rows) != 33 {
		t.Fatal(len(rows), err)
	}
	for _, s := range rows {
		if s.State != terminalproto.Running {
			t.Fatalf("session %s is %s, not running", s.ID, s.State)
		}
	}
}
