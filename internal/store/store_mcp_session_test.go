package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A session connection is reet's, for one Factory stage's chat: read only, at
// most 24 hours, not listed or changeable under Account → MCP access, working
// only while its session starts or runs, and revoked when it ends.
func TestASessionConnectionLivesWithItsSession(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	if err := s.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	soon := time.Now().Add(time.Hour).UnixMilli()
	if _, err := s.CreateMCPConnectionOfKind(uid, MCPSessionKind, "Stage", "write", "session-write", soon); err == nil {
		t.Fatal("a writing session connection was made")
	}
	if _, err := s.CreateMCPConnectionOfKind(uid, MCPSessionKind, "Stage", "read", "session-long", time.Now().Add(25*time.Hour).UnixMilli()); err == nil {
		t.Fatal("a session connection over 24 hours was made")
	}
	conn, err := s.CreateMCPConnectionOfKind(uid, MCPSessionKind, "Factory stage: Export", "read", "session-hash", soon)
	if err != nil || conn.Kind != MCPSessionKind {
		t.Fatalf("created %+v %v", conn, err)
	}
	works := func() bool {
		t.Helper()
		_, got, ok, err := s.MCPUser("session-hash", time.Now().UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		return ok && got.ID == conn.ID
	}
	if works() {
		t.Fatal("a connection with no session works")
	}
	// Its token is never stored with the create.
	token := "reet_mcp_" + strings.Repeat("z", 43)
	in := terminalproto.Create{Title: "Stage", Cols: 80, Rows: 24, Tool: "claude", Structured: true, Dir: "/tmp", MCP: &terminalproto.SessionMCP{URL: "https://reet.example/mcp", Token: token}}
	request := syncID()
	sess, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, in)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	var stored string
	if err := s.db.QueryRow(`SELECT parameters FROM terminal_operations WHERE request_id=?`, request).Scan(&stored); err != nil || strings.Contains(stored, token) || strings.Contains(stored, `"mcp"`) {
		t.Fatalf("stored %s %v", stored, err)
	}
	// A retry with a new token is the same request.
	again := in
	again.MCP = &terminalproto.SessionMCP{URL: "https://reet.example/mcp", Token: "reet_mcp_" + strings.Repeat("y", 43)}
	if _, created, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, again); err != nil || created {
		t.Fatal("retry", created, err)
	}
	if err := s.BindMCPConnectionSession(uid, conn.ID, sess.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.BindMCPConnectionSession(uid, conn.ID, "another"); err == nil {
		t.Fatal("bound twice")
	}
	if !works() {
		t.Fatal("a starting session's connection does not work")
	}
	if listed, err := s.MCPConnections(uid); err != nil || len(listed) != 0 {
		t.Fatalf("listed %+v %v", listed, err)
	}
	for name, change := range map[string]func() error{
		"update":    func() error { return s.UpdateMCPConnection(uid, conn.ID, "x", "write", true, soon) },
		"merges":    func() error { return s.SetMCPConnectionApproveMerges(uid, conn.ID, true) },
		"crew":      func() error { return s.SetMCPConnectionChooseCrew(uid, conn.ID, true) },
		"decisions": func() error { return s.SetMCPConnectionFactoryDecisions(uid, conn.ID, true) },
		"control":   func() error { return s.SetMCPConnectionControlFactory(uid, conn.ID, true) },
		"rotate":    func() error { return s.RotateMCPConnection(uid, conn.ID, "other-hash") },
	} {
		if err := change(); err == nil {
			t.Fatalf("%s changed a session connection", name)
		}
	}
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	if !works() {
		t.Fatal("a running session's connection does not work")
	}
	if _, _, ok, _ := s.MCPUser("session-hash", time.Now().Add(2*time.Hour).UnixMilli()); ok {
		t.Fatal("it outlived its expiry")
	}
	zero := 0
	if err := s.ObserveTerminalStateFor(uid, a.ID, sess.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
		t.Fatal(err)
	}
	if works() {
		t.Fatal("an exited session's connection works")
	}
	var revoked int64
	if err := s.db.QueryRow(`SELECT revoked_at FROM mcp_connections WHERE id=?`, conn.ID).Scan(&revoked); err != nil || revoked == 0 {
		t.Fatalf("not revoked at the session's end: %d %v", revoked, err)
	}
	if got, err := s.MCPConnectionFor(uid, conn.ID); err != nil || got.RevokedAt != revoked || got.Kind != "session" {
		t.Fatalf("a revoked session connection reads as %+v %v", got, err)
	}
	if _, err := s.MCPConnectionFor(uid+1, conn.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another account's connection: %v", err)
	}
}
