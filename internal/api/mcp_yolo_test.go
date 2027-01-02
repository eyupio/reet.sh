package api

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

func TestMCPYoloConnectionAndChatApproval(t *testing.T) {
	caps := chatCaps()
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions, caps.Yolo = true, true, true, true
	f := launchAPIFixture(t, caps)
	if err := f.st.SetMCPEnabled(f.uid, true); err != nil {
		t.Fatal(err)
	}
	user, _, _ := f.st.UserByID(f.uid)
	client := func(mode string) mcpAccess {
		c, err := f.st.CreateMCPWithPermission(f.uid, mode, "write", "test-"+mode, time.Now().Add(time.Hour).UnixMilli(), mode)
		if err != nil {
			t.Fatal(err)
		}
		return mcpAccess{User: user, Connection: c}
	}
	ask, allow, off := client("ask"), client("allow"), client("off")
	s := f.srv.s
	args := map[string]any{"machine": f.agent.ID, "agent": "opencode", "where": "machine", "request_id": strings.Repeat("c", 32), "confirm": true, "yolo": true}
	if _, err := s.executeMCPStartSession(t.Context(), allow, args); err == nil {
		t.Fatal("ignored account gate")
	}
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.executeMCPStartSession(t.Context(), ask, args); err == nil || !strings.Contains(err.Error(), "chat_approved") {
		t.Fatal(err)
	}
	args["chat_approved"] = true
	if _, err := s.executeMCPStartSession(t.Context(), off, args); err == nil {
		t.Fatal("off accepted chat assertion")
	}
	if _, err := s.executeMCPStartSession(t.Context(), ask, args); err != nil {
		t.Fatal(err)
	}
	s.sessionStarts.active.Wait()
	out, err := s.executeMCPStartSession(t.Context(), ask, args)
	if err != nil || out["state"] != "started" {
		t.Fatal(out, err)
	}
	id := out["session"].(map[string]any)["id"].(string)
	f.mu.Lock()
	sent := f.creates[0]
	f.mu.Unlock()
	if !sent.Yolo || sent.Trust {
		t.Fatal("wrong mode")
	}
	change := func(a mcpAccess, on, approved bool) error {
		_, err := s.executeMCP(t.Context(), nil, a, "", sessionYoloTool, map[string]any{"session_id": id, "yolo": on, "chat_approved": approved})
		return err
	}
	if err = change(ask, false, false); err != nil {
		t.Fatal(err)
	}
	if err = change(ask, true, false); err == nil {
		t.Fatal("switched without asking")
	}
	if _, err = f.st.SetWorkerGrantFor(f.uid, "mcp", strconv.FormatInt(allow.Connection.ID, 10), 0, store.WorkerGrant{SessionID: id, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err = change(allow, true, true); err == nil {
		t.Fatal("another client switched the session")
	}
	if err = change(ask, true, true); err != nil {
		t.Fatal(err)
	}
	if err = f.st.UpdateMCPConnection(f.uid, ask.Connection.ID, "ask", "read", true, ask.Connection.ExpiresAt); err != nil {
		t.Fatal(err)
	}
	if err = change(ask, true, true); err == nil {
		t.Fatal("downgraded connection switched the session")
	}
}

func TestMCPYoloConsentIsBoundToTheConnection(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	_, q, _ := oauthClientAndQuery(t, ts)
	consent := map[string]any{"query": q.Encode(), "approve": true, "scope": "read", "yoloPermission": "allow"}
	mcpJSON(t, browser, ts, "POST", "/api/v2/mcp/authorization", consent, 400)
	consent["scope"] = "write"
	consent["yoloPermission"] = "ask"
	mcpJSON(t, browser, ts, "POST", "/api/v2/mcp/authorization", consent, 200)
	list, err := st.MCPConnections(uid)
	if err != nil || len(list) != 1 || list[0].Kind != "oauth" || list[0].YoloPermission != "ask" {
		t.Fatal(list, err)
	}
	_, id := mcpManual(t, browser, ts, "write")
	path := "/api/v2/mcp/connections/" + strconv.FormatInt(id, 10)
	check := func(want string) {
		t.Helper()
		c, err := st.MCPConnectionFor(uid, id)
		if err != nil || c.YoloPermission != want {
			t.Fatal(c, err)
		}
	}
	check("off")
	mcpJSON(t, browser, ts, "PATCH", path, map[string]any{"yoloPermission": "allow"}, 200)
	check("allow")
	mcpJSON(t, browser, ts, "PATCH", path, map[string]any{"scope": "read"}, 200)
	check("off")
	mcpJSON(t, browser, ts, "PATCH", path, map[string]any{"yoloPermission": "allow"}, 403)
	mcpJSON(t, browser, ts, "PATCH", path, map[string]any{"scope": "write"}, 200)
	check("off")
}

func TestMCPFullControlConnection(t *testing.T) {
	ts, st, browser, uid := mcpAccounts(t)
	_, query, _ := oauthClientAndQuery(t, ts)
	consent := map[string]any{"query": query.Encode(), "approve": true, "scope": "read", "yoloPermission": "full"}
	mcpJSON(t, browser, ts, "POST", "/api/v2/mcp/authorization", consent, 400)
	consent["scope"] = "write"
	mcpJSON(t, browser, ts, "POST", "/api/v2/mcp/authorization", consent, 200)
	list, err := st.MCPConnections(uid)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	c := list[0]
	if !c.FullControl() || !c.ControlFactory || !c.StopWorkers || !c.ApproveMerges || !c.ChooseCrew || !c.FactoryDecisions {
		t.Fatalf("missing control: %+v", c)
	}
	_, id := mcpManual(t, browser, ts, "write")
	other, err := st.MCPConnectionFor(uid, id)
	if err != nil || other.ControlFactory || other.StopWorkers || other.FullControl() {
		t.Fatal(other, err)
	}
	path := "/api/v2/mcp/connections/" + strconv.FormatInt(c.ID, 10)
	mcpJSON(t, browser, ts, "PATCH", path, map[string]any{"scope": "read"}, 200)
	c, err = st.MCPConnectionFor(uid, c.ID)
	if err != nil || c.FullControl() || c.YoloPermission != "off" || c.StopWorkers || c.ControlFactory {
		t.Fatal(c, err)
	}
}

func TestMCPFullControlledFactoryLaunch(t *testing.T) {
	m := newCrewMachine(t)
	s, uid := m.s, m.user.ID
	if err := s.st.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	c, err := s.st.CreateMCPWithPermission(uid, "owner", "write", "full-hash", time.Now().Add(time.Hour).UnixMilli(), "full")
	if err != nil {
		t.Fatal(err)
	}
	a := mcpAccess{Connection: c, User: m.user}
	args := mcpOrderArgs(m.project, crewOrder(""))
	args["control"] = true
	if _, err := s.executeMCPFactory(t.Context(), a, "reet_start_outcome", args); err == nil {
		t.Fatal("ignored account YOLO policy")
	}
	if err := s.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	check := map[string]any{"project_id": m.project, "agent": "opencode", "work_order": args["work_order"], "control": true}
	for _, mode := range []string{"ask", "yolo"} {
		if mode == "ask" {
			check["yolo"] = false
		} else {
			delete(check, "yolo")
		}
		got, err := s.executeMCPFactory(t.Context(), a, "reet_check_work_order", check)
		if err != nil || got["would_start"] != true || got["environment"].(map[string]any)["approvals"] != mode {
			t.Fatalf("%s: %v %v", mode, got, err)
		}
	}
	if _, err := s.executeMCPFactory(t.Context(), a, "reet_start_outcome", args); err != nil {
		t.Fatal(err)
	}
	o := crewOutcomes(t, m)[0]
	if !o.Yolo || o.ControllerID != c.ID || o.Automation || o.Trust || o.Sessions[0].AutoMerge {
		t.Fatalf("bad launch %+v", o)
	}
}

func TestMCPFullStandaloneChat(t *testing.T) {
	caps := chatCaps()
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions, caps.Yolo = true, true, true, true
	f := launchAPIFixture(t, caps)
	s := f.srv.s
	if err := f.st.SetMCPEnabled(f.uid, true); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	u, _, _ := f.st.UserByID(f.uid)
	client := func(key, mode string) mcpAccess {
		c, err := f.st.CreateMCPWithPermission(f.uid, key, "write", key, time.Now().Add(time.Hour).UnixMilli(), mode)
		if err != nil {
			t.Fatal(err)
		}
		return mcpAccess{Connection: c, User: u}
	}
	owner, other, legacy := client("owner", "full"), client("other", "full"), client("legacy", "allow")
	args := map[string]any{"machine": f.agent.ID, "agent": "opencode", "where": "machine", "request_id": strings.Repeat("7", 32), "confirm": true}
	if _, err := s.executeMCPStartSession(t.Context(), owner, args); err != nil {
		t.Fatal(err)
	}
	s.sessionStarts.active.Wait()
	out, err := s.executeMCPStartSession(t.Context(), owner, args)
	if err != nil || out["state"] != "started" {
		t.Fatal(out, err)
	}
	id := out["session"].(map[string]any)["id"].(string)
	f.mu.Lock()
	sent := f.creates[0]
	f.mu.Unlock()
	if !sent.Yolo || sent.Trust {
		t.Fatal("wrong launch approvals")
	}
	call := func(a mcpAccess, name string, args map[string]any) (map[string]any, error) {
		return s.executeMCP(t.Context(), nil, a, "", name, args)
	}
	list, err := call(other, listAgentSessions, nil)
	if err != nil || len(list["items"].([]store.ContextSessionChoice)) != 1 {
		t.Fatal(list, err)
	}
	if _, err := call(legacy, listAgentSessions, nil); err == nil {
		t.Fatal("upgraded legacy permission")
	}
	if _, err := call(other, sessionYoloTool, map[string]any{"session_id": id, "yolo": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := call(other, "reet_get_context", map[string]any{"session_id": id}); err != nil {
		t.Fatal(err)
	}
	subject := strconv.FormatInt(other.Connection.ID, 10)
	g, err := f.st.WorkerGrantFor(f.uid, "mcp", subject, id)
	if err != nil || !g.Enabled || f.st.CheckWorkerGrant(f.uid, "mcp", subject, id, g.Revision) != nil {
		t.Fatal(g, err)
	}
	if f.st.FullMCPChat(f.uid+1, other.Connection.ID, id) {
		t.Fatal("cross-account access")
	}
	for _, name := range []string{stopAgentSession, closeAgentSession, archiveAgentSession} {
		if _, err := call(other, name, map[string]any{"session_id": id}); err == nil {
			t.Fatal("missing confirm", name)
		}
	}
	if err := f.st.RevokeMCPConnection(f.uid, other.Connection.ID); err != nil {
		t.Fatal(err)
	}
	if f.st.CheckWorkerGrant(f.uid, "mcp", subject, id, g.Revision) == nil || f.st.FullMCPChat(f.uid, other.Connection.ID, id) {
		t.Fatal("revoked access")
	}
	if _, err := call(owner, closeAgentSession, map[string]any{"session_id": id, "request_id": strings.Repeat("a", 32), "confirm": true}); err != nil {
		t.Fatal(err)
	}
}
