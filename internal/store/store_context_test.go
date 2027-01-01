package store

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestContextGrantOwnershipRevisionAndConversationRemoval(t *testing.T) {
	s, uid, c := chatStoreFixture(t)
	other, err := s.CreateUser("other-context@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	g := ContextGrant{ContextFlags: ContextFlags{Status: true}}
	if _, err = s.SetContextGrantFor(other.ID, "gaffer", c.ID, 0, g); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign grant", err)
	}
	g, err = s.SetContextGrantFor(uid, "gaffer", c.ID, 0, g)
	if err != nil || g.Revision != 1 {
		t.Fatal(g, err)
	}
	if _, err = s.SetContextGrantFor(uid, "gaffer", c.ID, 0, g); !errors.Is(err, ErrGafferConflict) {
		t.Fatal("stale grant", err)
	}
	current, err := s.GafferConversationFor(uid, c.ID)
	if err != nil || current.Revision != c.Revision+1 {
		t.Fatal("sharing did not invalidate stale sends", current, err)
	}
	if err = s.DeleteGafferConversationFor(uid, c.ID, current.Revision); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM context_grants WHERE subject=?`, c.ID).Scan(&n); err != nil || n != 0 {
		t.Fatal("orphan grant", n, err)
	}
}

func TestContextMCPGrantsDoNotInheritShelfScope(t *testing.T) {
	s, uid, _ := chatStoreFixture(t)
	c, err := s.CreateMCPConnection(uid, "Read client", "write", "context-test-hash", time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(c.ID, 10)
	g, err := s.ContextGrantFor(uid, "mcp", id, "")
	if err != nil || g.Any() || g.Revision != 0 {
		t.Fatal("implicit context access", g, err)
	}
	if err = s.CheckContextSubject(uid, "mcp", id, "", true); !errors.Is(err, ErrNotFound) {
		t.Fatal("paused master allowed context", err)
	}
	if err = s.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	if err = s.CheckContextSubject(uid, "mcp", id, "", true); err != nil {
		t.Fatal(err)
	}
	g, err = s.SetContextGrantFor(uid, "mcp", id, 0, ContextGrant{ContextFlags: ContextFlags{Status: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RotateMCPConnection(uid, c.ID, "context-rotated-hash"); err != nil {
		t.Fatal(err)
	}
	again, err := s.ContextGrantFor(uid, "mcp", id, "")
	if err != nil || again.Revision != g.Revision {
		t.Fatal("rotation changed client-bound grant", again, err)
	}
	if err = s.RevokeMCPConnection(uid, c.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.CheckContextSubject(uid, "mcp", id, "", true); !errors.Is(err, ErrNotFound) {
		t.Fatal("revoked client allowed context", err)
	}
	if err = s.CheckContextSubject(uid, "browser", "browser", "", true); !errors.Is(err, ErrNotFound) {
		t.Fatal("implicit browser access", err)
	}
}

func TestContextGrantCannotEnableGlobalHistoryOrPlainTextWithoutHistory(t *testing.T) {
	s, uid, c := chatStoreFixture(t)
	for _, flags := range []ContextFlags{{History: true}, {Text: true}, {History: true, Text: true}} {
		if _, err := s.SetContextGrantFor(uid, "gaffer", c.ID, 0, ContextGrant{ContextFlags: flags}); !errors.Is(err, ErrGafferConflict) {
			t.Fatal(flags, err)
		}
	}
	if err := s.CheckContextSubject(uid, "gaffer", strings.Repeat("e", 32), "", false); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE users SET role='viewer' WHERE id=?`, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckContextSubject(uid, "gaffer", c.ID, "", false); !errors.Is(err, ErrNotFound) {
		t.Fatal("demoted account retained access", err)
	}
}

func TestContextSessionChoicesListRunningSessionsFirstWithTheirState(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("choices@example.test", "Choices", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := s.EnrollSyncAgent(u.ID, "choices-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := s.BeginRemoteConnectionFor(u.ID, a.ID, strings.Repeat("1", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready, ACP: true})
	if err != nil {
		t.Fatal(err)
	}
	session := func(id, title string) TerminalSession {
		row, _, err := s.ReserveTerminalCreateFor(u.ID, a.ID, strings.Repeat(id, 32), caps.Generation, terminalproto.Create{Title: title, Tool: "opencode", Model: "worker", Dir: "/work", Structured: true, Cols: 80, Rows: 24})
		if err != nil {
			t.Fatal(err)
		}
		if err = s.ObserveTerminalStateFor(u.ID, a.ID, row.ID, caps.Generation, terminalproto.Running, nil); err != nil {
			t.Fatal(err)
		}
		return row
	}
	running := session("2", "Still going")
	ended := session("3", "Finished later")
	// The ended session is the more recently updated, so only the ordering by state puts the running one first.
	if err = s.ObserveTerminalStateFor(u.ID, a.ID, ended.ID, caps.Generation, terminalproto.Exited, new(int)); err != nil {
		t.Fatal(err)
	}
	got, err := s.ContextSessionChoicesFor(u.ID)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	if got[0].ID != running.ID || got[0].State != "running" || got[1].ID != ended.ID || got[1].State != "exited" {
		t.Fatal("running session not first, or states not reported", got)
	}
}

func TestMCPStartedSessionHonoursSharingChangesDuringLaunch(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "opencode", "example-model", "Test").ID
	client, err := s.CreateMCPConnection(uid, "Harness", "write", "start-test", time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	subject := strconv.FormatInt(client.ID, 10)
	if err = s.GrantMCPStartedSession(uid, client.ID, session); !errors.Is(err, ErrNotFound) {
		t.Fatalf("paused account: %v", err)
	}
	if err = s.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetContextGrantFor(uid, "mcp", subject, 0, ContextGrant{SessionID: session, ContextFlags: ContextFlags{Status: true}}); err != nil {
		t.Fatal(err)
	}
	if err = s.GrantMCPStartedSession(uid, client.ID, session); !errors.Is(err, ErrGafferConflict) {
		t.Fatalf("expected conflict with manual sharing: %v", err)
	}
	if g, err := s.WorkerGrantFor(uid, "mcp", subject, session); err != nil || g.Enabled || g.Revision != 0 {
		t.Fatal("partial worker grant", g, err)
	}
	if err = s.UpdateMCPConnection(uid, client.ID, "Harness", "read", true, client.ExpiresAt); err != nil {
		t.Fatal(err)
	}
	if g, err := s.ContextGrantFor(uid, "mcp", subject, session); err != nil || !g.Status || g.History || g.Text {
		t.Fatal("changed manual sharing", g, err)
	}
}
