package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestControlAPIUsesConnectionAndToolContracts(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	m := crewMachineOn(t, s, user, mcpAccess{User: user})
	token, _ := mcpManual(t, owner, srv, "write")
	read, _ := mcpManual(t, owner, srv, "read")
	client := func(token string) *http.Client { return &http.Client{Transport: mcpBearerTransport{token}} }
	const path = "/mcp/v1/tools"
	mcpJSON(t, owner, srv, "GET", path, nil, 401)
	for _, tc := range []struct {
		token string
		write bool
	}{{read, false}, {token, true}} {
		c := client(tc.token)
		list := mcpJSON(t, c, srv, "GET", path, nil, 200)
		names := map[string]bool{}
		for _, v := range list["tools"].([]any) {
			tool := v.(map[string]any)
			names[tool["name"].(string)] = tool["inputSchema"] != nil
		}
		if !names["reet_list_crew_options"] || names["reet_start_outcome"] != tc.write || names["reet_start_agent_session"] != tc.write || names[sessionYoloTool] != tc.write || names["reet_send_worker_message"] != tc.write || names["reet_remove_skill"] {
			t.Fatal(names)
		}
		args := map[string]any{"machine": m.agent}
		result := mcpJSON(t, c, srv, "POST", path+"/reet_list_crew_options", args, 200)["data"].(map[string]any)
		if (result["preferences"] != nil) != tc.write {
			t.Fatal(result)
		}
		agent := result["agents"].([]any)[0].(map[string]any)
		if (agent["balance"] != nil) != tc.write {
			t.Fatal(agent)
		}
		if tc.write {
			if agent["balance"].(map[string]any)["remaining_percent"] != 60.0 {
				t.Fatal(agent)
			}
			raw, _ := json.Marshal(result)
			if strings.Contains(string(raw), "person@example.test") || strings.Contains(string(raw), "subscription") {
				t.Fatal("identity in choices")
			}
			session := mcpSession(t, srv, token)
			call, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "reet_list_crew_options", Arguments: args})
			if err != nil || call.IsError {
				t.Fatalf("%v %v", call, err)
			}
			got := call.StructuredContent.(map[string]any)["data"].(map[string]any)
			delete(got, "read_at")
			delete(result, "read_at")
			if !reflect.DeepEqual(got, result) {
				t.Fatalf("MCP disagrees: %v vs %v", got, result)
			}
		}
	}
	c := client(token)
	mcpJSON(t, c, srv, "POST", path+"/reet_start_agent_session", nil, 400)
	mcpJSON(t, c, srv, "POST", path+"/reet_start_agent_session", map[string]any{"machine": m.agent, "agent": "claude", "request_id": "bad"}, 400)
	refusal := mcpJSON(t, c, srv, "POST", path+"/reet_start_agent_session", map[string]any{"machine": m.agent, "agent": "claude", "request_id": strings.Repeat("d", 32)}, 422)
	if !strings.Contains(refusal["error"].(string), "confirm=true") {
		t.Fatal(refusal)
	}
	mcpJSON(t, client(read), srv, "POST", path+"/reet_start_agent_session", map[string]any{}, 404)
	mcpJSON(t, c, srv, "POST", path+"/reet_list_crew_options", map[string]any{"machine": m.agent, "project_id": m.project}, 422)
	mcpJSON(t, c, srv, "POST", path+"/reet_list_crew_options", map[string]any{"machine": "unowned"}, 422)
	page := mcpJSON(t, c, srv, "POST", path+"/reet_list_crew_options", map[string]any{"project_id": m.project, "agent": "claude", "limit": 2}, 200)["data"].(map[string]any)
	items := page["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["model"] != "model-14" || items[0].(map[string]any)["balance"] == nil || page["preferences"].(map[string]any)["project"] == nil {
		t.Fatal(page)
	}
}

func TestControlAPIStartsAndFollowsOneSession(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	srv := httptest.NewServer(f.srv)
	defer srv.Close()
	project := f.savedLike(t, "acme/site")
	token := "reet_mcp_" + strings.Repeat("a", 32)
	if err := f.st.SetMCPEnabled(f.uid, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateMCPConnection(f.uid, "Harness", "write", auth.HashToken(token), time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Transport: mcpBearerTransport{token}}
	const path = "/mcp/v1/tools/reet_start_agent_session"
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": project.ID, "prompt": "Hi", "request_id": strings.Repeat("c", 32), "confirm": true}
	start := mcpJSON(t, c, srv, "POST", path, args, 200)["data"].(map[string]any)
	if start["state"] != "starting" || start["where"] != "vm" {
		t.Fatal(start)
	}
	delete(args, "confirm")
	read := mcpJSON(t, c, srv, "POST", path, args, 200)["data"].(map[string]any)
	if read["request_id"] != start["request_id"] {
		t.Fatal(read)
	}
	if err := f.st.SetMCPEnabled(f.uid, false); err != nil {
		t.Fatal(err)
	}
	mcpJSON(t, c, srv, "POST", path, args, 401)
}

func TestControlAPIFactorySwitchAndReplay(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	if _, err := s.gafferProviders.Save(gaffer.Principal{UserID: user.ID, CanUseLocal: true}, gaffer.Input{Name: "Test", Kind: "openai_compatible", BaseURL: srv.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "test"}); err != nil {
		t.Fatal(err)
	}
	m := crewMachineOn(t, s, user, mcpAccess{User: user})
	token, id := mcpManual(t, owner, srv, "write")
	client := &http.Client{Transport: mcpBearerTransport{token}}
	args := pathwayStartArgs(m.project, "", nil)
	delete(args, "pathway")
	args["control"] = true
	const path = "/mcp/v1/tools/reet_start_outcome"
	refused := mcpJSON(t, client, srv, "POST", path, args, 422)
	if !strings.Contains(refused["error"].(string), "May control Factory outcomes") {
		t.Fatal(refused)
	}
	if err := s.st.SetMCPFactoryAccess(user.ID, store.FactoryAccess{ControlFactory: true}); err != nil {
		t.Fatal(err)
	}
	for _, applied := range []bool{true, false} {
		got := mcpJSON(t, client, srv, "POST", path, args, 200)["data"].(map[string]any)
		if got["applied"] != applied {
			t.Fatal(got)
		}
	}
	rows, err := s.st.GafferOutcomesFor(user.ID)
	if err != nil || len(rows) != 1 || rows[0].ControllerID != id {
		t.Fatalf("outcomes %v: %v", rows, err)
	}
}

func TestControlAPIFencedReads(t *testing.T) {
	s, srv, owner, _ := factoryMCPServer(t)
	token, _ := mcpManual(t, owner, srv, "write")
	client := &http.Client{Transport: mcpBearerTransport{token}}
	if _, err := s.st.SetFence("https://new.example"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"reet_list_factory", "reet_list_events"} {
		mcpJSON(t, client, srv, "POST", "/mcp/v1/tools/"+name, map[string]any{}, 200)
	}
	for _, name := range []string{"reet_start_agent_session", "reet_start_outcome", "reet_send_worker_message"} {
		mcpJSON(t, client, srv, "POST", "/mcp/v1/tools/"+name, map[string]any{}, 423)
	}
}
