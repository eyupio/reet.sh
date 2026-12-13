package store

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A session is driven by an outside agent once an MCP connection has sent it an instruction, not when it merely may.
func TestTerminalSessionsForListingNamesTheAgentThatSentAnInstruction(t *testing.T) {
	st, uid, agent, caps := terminalFixture(t)
	n := 0
	session := func() string {
		t.Helper()
		n++
		s, created, err := st.ReserveTerminalCreateFor(uid, agent.ID, fmt.Sprintf("%032x", n), caps.Generation, terminalproto.Create{Title: "Session", Cols: 80, Rows: 24})
		if err != nil || !created {
			t.Fatal(created, err)
		}
		if _, err = st.db.Exec(`UPDATE terminal_sessions SET structured=1,state='running' WHERE id=?`, s.ID); err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	connection := func(name, client string) string {
		t.Helper()
		c, err := st.CreateMCPConnection(uid, name, "write", "hash-"+name, time.Now().Add(time.Hour).UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		if err = st.SetMCPConnectionClient(uid, c.ID, client); err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(c.ID, 10)
	}
	if err := st.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	send := func(subject, sessionID, id string) {
		t.Helper()
		grant, err := st.SetWorkerGrantFor(uid, "mcp", subject, 0, WorkerGrant{Enabled: true, SessionID: sessionID})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = st.AdmitWorkerMessageFor(uid, "mcp", subject, WorkerMessage{ID: strings.Repeat(id, 32), SessionID: sessionID, Text: "Raise the PR.", GrantRevision: grant.Revision}, ""); err != nil {
			t.Fatal(err)
		}
	}
	driven, allowed, plain := session(), session(), session()
	night, day := connection("Night agent", "claude-code 2.1"), connection("Day agent", "codex 0.9")
	send(night, driven, "a")
	send(day, driven, "b") // the newest sender is the one named
	if _, err := st.SetWorkerGrantFor(uid, "mcp", night, 0, WorkerGrant{Enabled: true, SessionID: allowed}); err != nil {
		t.Fatal(err) // access alone drives nothing
	}
	list, err := st.TerminalSessionsForListing(uid, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]string{}
	for _, s := range list {
		got[s.ID] = [2]string{s.DrivenBy, s.DrivenByClient}
	}
	if got[driven] != [2]string{"Day agent", "codex 0.9"} {
		t.Fatalf("driven session: %v", got[driven])
	}
	if got[allowed] != [2]string{} || got[plain] != [2]string{} {
		t.Fatalf("a session nothing was sent to is not driven: allowed=%v plain=%v", got[allowed], got[plain])
	}
	// Revoking the connection that sent the newest message hands the name back to the one before it.
	id, _ := strconv.ParseInt(day, 10, 64)
	if err = st.RevokeMCPConnection(uid, id); err != nil {
		t.Fatal(err)
	}
	if list, err = st.TerminalSessionsForListing(uid, ""); err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.ID == driven && s.DrivenBy != "Night agent" {
			t.Fatalf("after revoking Day agent: %q", s.DrivenBy)
		}
	}
}
