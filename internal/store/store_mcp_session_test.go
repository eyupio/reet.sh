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
		"update": func() error { return s.UpdateMCPConnection(uid, conn.ID, "x", "write", true, soon) },
		"rotate": func() error { return s.RotateMCPConnection(uid, conn.ID, "other-hash") },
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

// Every MCP request asks whose its token is, and a connection's row is kept after it is revoked, one for each Factory
// stage. Finding the row by reading them all makes each request slower for every stage ever run.
func TestAnMCPTokenIsLookedUpByItsHashAndNotByReadingEveryConnection(t *testing.T) {
	s, _, _, _ := terminalFixture(t)
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+mcpUserSQL, "h", "h", "h", "h", "h", "h", 0, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var steps []string
	for rows.Next() {
		var detail string
		if err := rows.Scan(new(int), new(int), new(int), &detail); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(steps, " | ")
	if strings.Contains(plan, "SCAN") || !strings.Contains(plan, "SEARCH c USING INTEGER PRIMARY KEY") {
		t.Errorf("plan is %q, want the connection found by its hash and no table read whole", plan)
	}
}

func BenchmarkMCPUserPastRevokedConnections(b *testing.B) {
	s, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	u, err := s.CreateUser("mcp@example.com", "MCP", "member", "hash")
	if err != nil {
		b.Fatal(err)
	}
	if err := s.SetMCPEnabled(u.ID, true); err != nil {
		b.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<5000)
		INSERT INTO mcp_connections(user_id,name,hash,scope,kind,created_at,expires_at,revoked_at) SELECT ?,'Stage','old-'||i,'read','session',0,1,1 FROM n`, u.ID); err != nil {
		b.Fatal(err)
	}
	if _, err := s.CreateMCPConnection(u.ID, "Laptop", "write", "live", time.Now().Add(time.Hour).UnixMilli()); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, _, ok, err := s.MCPUser("live", time.Now().UnixMilli()); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}
