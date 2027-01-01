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
