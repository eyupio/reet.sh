package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestMCPMachineInventory(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	m := crewMachineOn(t, s, user, mcpAccess{User: user})
	token, _ := mcpManual(t, owner, srv, "write")
	read, _ := mcpManual(t, owner, srv, "read")
	args := map[string]any{"machine": m.agent}
	const path = "/mcp/v1/tools/" + inventoryTool
	mcpJSON(t, &http.Client{Transport: mcpBearerTransport{read}}, srv, "POST", path, args, 404)
	mcpJSON(t, &http.Client{Transport: mcpBearerTransport{token}}, srv, "POST", path, map[string]any{"machine": "unowned"}, 422)
	session := mcpSession(t, srv, token)
	summary := mcpData(t, session, inventoryTool, args)
	raw, _ := json.Marshal(summary)
	if strings.Contains(string(raw), "person@example.test") || strings.Contains(string(raw), "subscription") || !strings.Contains(string(raw), "model-14") || len(summary["agents"].([]any)) != 3 {
		t.Fatal(string(raw))
	}
	window := summary["plans"].([]any)[0].(map[string]any)["windows"].([]any)[0].(map[string]any)
	if window["remaining_percent"] != 60.0 {
		t.Fatal(window)
	}
	args["agent"] = "claude"
	args["limit"] = 2
	page := mcpData(t, session, inventoryTool, args)
	if page["total_count"] != 15.0 || page["next_offset"] != 2.0 {
		t.Fatal(page)
	}

	machine, _, err := s.st.EnrollSyncAgent(user.ID, "terminal-only", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps := launchCaps("copilot")
	caps.AgentsV2 = true
	if _, err = s.st.BeginRemoteConnectionFor(user.ID, machine.ID, strings.Repeat("3", 32), caps); err != nil {
		t.Fatal(err)
	}
	if err = s.st.UpsertMachineModelsFor(user.ID, store.MachineModels{AgentID: machine.ID, Tool: "copilot", State: store.MachineModelsListed, Models: []terminalproto.ModelEntry{{ID: "auto", Efforts: []string{}}}, FetchedAt: 1, CheckedAt: 1}); err != nil {
		t.Fatal(err)
	}
	got := mcpData(t, session, inventoryTool, map[string]any{"machine": machine.ID, "agent": "copilot"})
	if len(got["agent"].(map[string]any)["terminal_efforts"].([]any)) != 3 || got["agent"].(map[string]any)["chat"] != false || got["items"].([]any)[0].(map[string]any)["model"] != "auto" {
		t.Fatal(got)
	}
}
