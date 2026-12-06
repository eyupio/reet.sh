package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// sessionMCPFixture is a launch fixture on a machine that negotiated
// session-mcp (unless old is set), with Claude Code chats on and MCP access on.
func sessionMCPFixture(t *testing.T, old bool) *launchAPI {
	t.Helper()
	caps := startCaps()
	caps.SessionMCP = !old
	f := launchAPIFixture(t, caps)
	profile, err := f.st.ProfileFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"claude": true}
	if err = f.st.SaveProfileFor(f.uid, profile); err != nil {
		t.Fatal(err)
	}
	if err = f.st.SetMCPEnabled(f.uid, true); err != nil {
		t.Fatal(err)
	}
	return f
}

// startStage starts a Factory stage's chat on the fixture's machine and
// returns its session id and request id.
func startStage(t *testing.T, f *launchAPI) (string, string) {
	t.Helper()
	launch := gaffer.OutcomeLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "claude", Dir: "/tmp", Trust: true, Prompt: "Add the CSV export endpoint with tests."}
	session, _, err := outcomeStarter{f.srv.s}.StartOutcomeSession(t.Context(), f.uid, launch)
	if err != nil || session == "" {
		t.Fatalf("start: %q %v", session, err)
	}
	return session, launch.RequestID
}

// mcpStatus posts a tools/list with token and returns the status code.
func mcpStatus(t *testing.T, ts *httptest.Server, token string) int {
	t.Helper()
	r, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestASessionConnectionSeesTwoTools(t *testing.T) {
	f := sessionMCPFixture(t, false)
	ts := httptest.NewServer(f.srv)
	defer ts.Close()
	session, request := startStage(t, f)
	sent := f.sent()
	if len(sent) != 1 || sent[0].MCP == nil {
		t.Fatalf("the stage was not given reet's MCP server: %+v", sent)
	}
	entry := *sent[0].MCP
	if entry.URL != f.srv.s.publicOrigin()+"/mcp" || !entry.Valid() {
		t.Fatalf("entry %s", entry)
	}
	// The token is sent once and kept nowhere: not with the create, not in the audit.
	op, err := f.st.TerminalOperationFor(f.uid, f.agent.ID, "create", request)
	if err != nil || op.Create == nil || op.Create.MCP != nil || op.Create.Tool != "claude" {
		t.Fatalf("stored create: %+v %v", op.Create, err)
	}
	events, err := f.st.ListEvents(0, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if strings.Contains(ev.Detail, entry.Token) || strings.Contains(ev.Detail, strings.TrimPrefix(entry.Token, terminalproto.SessionMCPTokenPrefix)) {
			t.Fatalf("the token is in an event: %+v", ev)
		}
	}
	if printed := strings.Join([]string{entry.String(), (&entry).GoString()}, " "); strings.Contains(printed, entry.Token) {
		t.Fatalf("printed: %s", printed)
	}
	// It is reet's, not the person's: Account → MCP access does not list it.
	if listed, err := f.st.MCPConnections(f.uid); err != nil || len(listed) != 0 {
		t.Fatalf("listed: %+v %v", listed, err)
	}

	client := mcpSession(t, ts, entry.Token)
	tools, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"reet_load_skill", "reet_recommend_skills"}) {
		t.Fatalf("tools: %v", names)
	}
	for _, name := range []string{"reet_list_skills", "reet_get_context", "reet_choose_stage_skill", "reet_send_worker_message"} {
		if res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: map[string]any{}}); err == nil && !res.IsError {
			t.Fatalf("%s was answered", name)
		}
	}
	// The executor refuses them too, whatever reaches it.
	if _, err := f.srv.s.executeMCP(context.Background(), f.srv.s.mcpAPI, mcpAccess{Connection: sessionConnection(t, f, entry.Token)}, "", "reet_list_skills", map[string]any{}); err == nil {
		t.Fatal("the executor ran reet_list_skills for a session connection")
	}
	res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_load_skill", Arguments: map[string]any{"id": "builtin:review"}})
	if err != nil || res.IsError {
		t.Fatalf("load: %+v %v", res, err)
	}
	res, err = client.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_recommend_skills", Arguments: map[string]any{"task": "review the export endpoint", "stage": "review"}})
	if err != nil || res.IsError {
		t.Fatalf("recommend: %+v %v", res, err)
	}

	// Only this account's skills: another account's library skill is not found.
	other, err := f.st.CreateUser("session-mcp-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	theirs := librarySkillWithFiles(t, f.st, other.ID, "their-audit", "Audit their ledger.")
	mine := librarySkillWithFiles(t, f.st, f.uid, "my-audit", "Audit my ledger.")
	if res, err = client.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_load_skill", Arguments: map[string]any{"id": theirs}}); err == nil && !res.IsError {
		t.Fatalf("another account's skill was loaded: %+v", res)
	}
	if res, err = client.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_load_skill", Arguments: map[string]any{"id": mine}}); err != nil || res.IsError {
		t.Fatalf("own skill: %+v %v", res, err)
	}
	// The same load rules as any connection: a skill over 12,000 bytes is refused.
	big := librarySkillWithFiles(t, f.st, f.uid, "big-audit", bigBody)
	if res, err = client.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_load_skill", Arguments: map[string]any{"id": big}}); err == nil && !res.IsError {
		t.Fatalf("a large skill was loaded: %+v", res)
	}

	// It ends with its session.
	if _, err := f.srv.s.terminals.End(t.Context(), f.uid, session, terminalbroker.ID()); err != nil {
		t.Fatal(err)
	}
	if code := mcpStatus(t, ts, entry.Token); code != 401 {
		t.Fatalf("after its session ended: %d", code)
	}

	// And after 24 hours, while its session still runs.
	startStage(t, f)
	sent = f.sent()
	second := sent[len(sent)-1].MCP
	if second == nil || second.Token == entry.Token {
		t.Fatalf("second stage: %v", second)
	}
	if code := mcpStatus(t, ts, second.Token); code != 200 {
		t.Fatalf("a running stage's connection: %d", code)
	}
	if _, _, ok, _ := f.st.MCPUser(auth.HashToken(second.Token), time.Now().Add(24*time.Hour+time.Minute).UnixMilli()); ok {
		t.Fatal("the connection outlived 24 hours")
	}
	// The account's MCP switch pauses it too.
	if err := f.st.SetMCPEnabled(f.uid, false); err != nil {
		t.Fatal(err)
	}
	if code := mcpStatus(t, ts, second.Token); code != 401 {
		t.Fatalf("with MCP access paused: %d", code)
	}
}

// sessionConnection reads the connection a session token stands for.
func sessionConnection(t *testing.T, f *launchAPI, token string) store.MCPConnection {
	t.Helper()
	_, c, ok, err := f.st.MCPUser(auth.HashToken(token), time.Now().UnixMilli())
	if !ok || err != nil || c.Kind != "session" || c.Scope != "read" {
		t.Fatalf("connection: %+v %v %v", c, ok, err)
	}
	return c
}

// A machine that did not negotiate session-mcp is never sent the server, and
// neither is a stage whose account has MCP access off: the chat starts as before.
func TestASessionConnectionIsMadeOnlyWhereItCanBeUsed(t *testing.T) {
	old := sessionMCPFixture(t, true)
	startStage(t, old)
	if sent := old.sent(); len(sent) != 1 || sent[0].MCP != nil {
		t.Fatalf("an older machine was sent reet's MCP server: %+v", sent)
	}
	off := sessionMCPFixture(t, false)
	if err := off.st.SetMCPEnabled(off.uid, false); err != nil {
		t.Fatal(err)
	}
	startStage(t, off)
	if sent := off.sent(); len(sent) != 1 || sent[0].MCP != nil {
		t.Fatalf("a stage with MCP access off was sent reet's MCP server: %+v", sent)
	}
	// A controller whose public origin is plain HTTP, loopback included, gives
	// no stage a connection: a machine that reaches it another way would send
	// the token to its own localhost, where another program may listen.
	for _, origin := range []string{"http://localhost:8080", "http://127.0.0.1:8080"} {
		plain := sessionMCPFixture(t, false)
		if err := plain.srv.ConfigureTerminalOrigin(origin); err != nil {
			t.Fatal(err)
		}
		startStage(t, plain)
		if sent := plain.sent(); len(sent) != 1 || sent[0].MCP != nil {
			t.Fatalf("a stage on a controller at %s was sent reet's MCP server: %+v", origin, sent)
		}
	}
	// A create the machine refuses leaves no connection that works.
	refused := sessionMCPFixture(t, false)
	refused.mu.Lock()
	refused.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.LaunchFailed}
	}
	refused.mu.Unlock()
	launch := gaffer.OutcomeLaunch{AgentID: refused.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "claude", Dir: "/tmp", Trust: true, Prompt: "Add the CSV export endpoint."}
	if _, _, err := (outcomeStarter{refused.srv.s}).StartOutcomeSession(t.Context(), refused.uid, launch); err == nil {
		t.Fatal("a refused create started")
	}
	sent := refused.sent()
	if len(sent) != 1 || sent[0].MCP == nil {
		t.Fatalf("sent: %+v", sent)
	}
	if _, _, ok, _ := refused.st.MCPUser(auth.HashToken(sent[0].MCP.Token), time.Now().UnixMilli()); ok {
		t.Fatal("a refused create's connection still works")
	}
	raw, _ := json.Marshal(sent[0])
	if !strings.Contains(string(raw), `"mcp":{"url":`) {
		t.Fatalf("wire shape: %s", raw)
	}
}
