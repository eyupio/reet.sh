//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// An approval raised while the machine is away reaches the controller late, and must still say when the machine closes it.
func TestAnApprovalRaisedWhileAwayStillSaysWhenItCloses(t *testing.T) {
	const away = 2 * time.Minute
	for _, lostFrame := range []bool{false, true} {
		st, err := storetest.Open(t)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		uid, _ := st.DefaultOwner()
		a, _, err := st.EnrollSyncAgent(uid, "chat", "test")
		if err != nil {
			t.Fatal(err)
		}
		caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", HealthEnabled: true, TerminalEnabled: true, TerminalControl: true, Launch: true, Tools: []string{"opencode"}, Readiness: terminalproto.Ready, ACP: true, ACPHistory: true}
		rec, err := st.BeginRemoteConnectionFor(uid, a.ID, terminalbroker.ID(), caps)
		if err != nil {
			t.Fatal(err)
		}
		b := terminalbroker.New(st)
		defer b.Close()
		var p *terminalbroker.Peer
		p, err = b.Connect(uid, a.ID, rec.Generation, true, func(ctx context.Context, m terminalproto.Message) error {
			reply := m
			switch m.Body.(type) {
			case terminalproto.Reconcile:
				reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
			case terminalproto.Create:
				reply.Body = terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: "ses_fake000000000000000000000001"}
			default:
				return nil
			}
			data, err := terminalproto.Encode(reply)
			if err != nil {
				return err
			}
			if reply, err = terminalproto.Decode(data); err != nil {
				return err
			}
			return p.Receive(reply)
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Synchronize(t.Context()); err != nil {
			t.Fatal(err)
		}
		row, err := b.Create(t.Context(), uid, a.ID, terminalbroker.ID(), terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: "/tmp"})
		if err != nil {
			t.Fatal(err)
		}

		h, proc, _ := testChatHost(t)
		defer h.sup.Close()
		if _, err := h.open("request-0123456789", row.ID, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: h.sup.opts.Home}, true); err != nil {
			t.Fatal(err)
		}
		if !lostFrame {
			h.close() // otherwise the dead link still takes the frame, and it goes nowhere
		}
		raised := time.Now().Add(-away) // it has waited that long by the time the machine is back
		proc.onEvent(acpagent.Event{Kind: "permission", PermissionID: "permission-0123456789", Title: "Run", ToolKind: "execute", Command: "ls", Asked: raised})
		h.close()
		next := h.sup.attach(t.Context(), rec.Generation, func(_ context.Context, m terminalproto.Message) error {
			data, err := terminalproto.Encode(m)
			if err != nil {
				return err
			}
			if m, err = terminalproto.Decode(data); err != nil {
				return err
			}
			return p.Receive(m)
		}, true, true, true, true, true, true, true, true, true, true)
		defer next.close()
		got, err := st.TerminalSessionFor(uid, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		b.ApplyChatAttention(uid, &got)
		if got.PendingPermission == nil {
			t.Fatal("no approval")
		}
		off := got.PendingPermission.ClosesAt - raised.Add(terminalproto.RequestAnswerLimit).UnixMilli()
		if off > 5000 || off < -5 {
			t.Errorf("lost frame %v: the shown time is %d ms after the machine's", lostFrame, off)
		}
	}
}

// Older controller: the field is not on the wire; a replay of a long-answered request stays encodable.
func TestARequestsAgeIsSentOnlyWhereItWasAgreed(t *testing.T) {
	e := terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Command: "ls", Asked: time.Now().Add(-72 * time.Hour), WaitingMs: 9}
	if got := withRequestAge(e, false); got.WaitingMs != 0 {
		t.Fatal(got.WaitingMs)
	}
	e = withRequestAge(e, true)
	if e.WaitingMs != 300000 || !terminalproto.ACPEventSize(e) {
		t.Fatal(e.WaitingMs)
	}
	if e = withRequestAge(terminalproto.ACPEvent{Kind: "status"}, true); e.WaitingMs != 0 {
		t.Fatal(e.WaitingMs)
	}
}

// A send that fails puts the request back with the age it had. The next controller may be an older one, which must not
// see the age, and the one after that is told the right one.
func TestARequestSentAgainCarriesItsAgeOnlyToAControllerThatAgreed(t *testing.T) {
	h, proc, _ := testChatHost(t)
	defer h.sup.Close()
	if _, err := h.open("request-0123456789", "session-0123456789", terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: h.sup.opts.Home}, true); err != nil {
		t.Fatal(err)
	}
	h.close()
	proc.onEvent(acpagent.Event{Kind: "permission", PermissionID: "permission-0123456789", Title: "Run", ToolKind: "execute", Command: "ls", Asked: time.Now().Add(-2 * time.Minute)})
	for _, link := range []struct{ fails, agreed bool }{{true, true}, {false, false}, {false, true}} {
		sent := 0
		next := h.sup.attach(t.Context(), 1, func(_ context.Context, m terminalproto.Message) error {
			raw, err := terminalproto.Encode(m)
			if err != nil {
				return err
			}
			if e, ok := m.Body.(*terminalproto.ACPEvent); ok && e.Kind == "permission" {
				sent++
				if (e.WaitingMs >= 120_000) != link.agreed || strings.Contains(string(raw), "waitingMs") != link.agreed {
					t.Errorf("%+v: %s", link, raw)
				}
				if link.fails {
					return errors.New("the link is dead")
				}
			}
			return nil
		}, true, true, true, true, true, true, true, true, true, link.agreed)
		next.close()
		if sent == 0 {
			t.Errorf("%+v: the approval was not sent", link)
		}
	}
}
