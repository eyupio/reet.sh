package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (f *browseAPI) mcpStart(t *testing.T, access mcpAccess, args map[string]any) (map[string]any, error) {
	t.Helper()
	return f.srv.s.executeMCP(t.Context(), nil, access, "http://localhost", gafferStartSessionTool, args)
}

func (f *browseAPI) mcpAccess(t *testing.T, scope string) mcpAccess {
	t.Helper()
	user, ok, err := f.st.UserByID(f.uid)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return mcpAccess{User: user, Connection: store.MCPConnection{ID: 7, Name: "Claude", Scope: scope}}
}

func TestTheMCPStartDefaultsToTheVMAndNeedsConfirm(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like := f.savedLike(t, "acme/site")
	access := f.mcpAccess(t, "write")
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi", "request_id": strings.Repeat("a", 32)}
	if _, err := f.mcpStart(t, access, args); err == nil || !strings.Contains(err.Error(), "confirm=true") || !strings.HasSuffix(err.Error(), "Nothing was started.") {
		t.Fatalf("without confirm: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("a refusal asked the machines %+v", sent)
	}
	args["confirm"] = true
	out, err := f.mcpStart(t, access, args)
	if err != nil || out["state"] != "starting" || out["where"] != "vm" || out["request_id"] != strings.Repeat("a", 32) {
		t.Fatalf("the answer: %v %v", out, err)
	}
}

func TestTheMCPStartRefusesAReadOnlyConnection(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	_, err := f.mcpStart(t, f.mcpAccess(t, "read"), map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "request_id": strings.Repeat("b", 32), "confirm": true})
	if err == nil || !strings.Contains(err.Error(), "management access") {
		t.Fatalf("a read-only connection: %v", err)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
}

func TestGafferStartWithoutARequestIDGetsOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	user, _, _ := f.st.UserByID(f.uid)
	gaffer := mcpAccess{User: user, Connection: store.MCPConnection{Name: "Gaffer", Scope: "write", Kind: "gaffer"}}
	args := map[string]any{"machine": f.agent, "agent": "opencode", "project_id": like.ID, "prompt": "Hi"}
	first, err := f.mcpStart(t, gaffer, args)
	if err != nil || !startRequestID.MatchString(first["request_id"].(string)) {
		t.Fatalf("the first: %v %v", first, err)
	}
	second, err := f.mcpStart(t, gaffer, args)
	if err != nil || second["request_id"] == first["request_id"] {
		t.Fatalf("asking again made the same start: %v %v", second, err)
	}
}

func TestGafferHasOneStartSessionTool(t *testing.T) {
	n := 0
	for _, tool := range gafferToolDefinitions() {
		if tool.Name != gafferStartSessionTool {
			continue
		}
		n++
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Required   []string
			Properties map[string]any
		}
		if json.Unmarshal(raw, &schema) != nil || schema.Properties["where"] == nil || schema.Properties["from"] == nil || schema.Properties["request_id"] == nil {
			t.Fatalf("the schema: %s", raw)
		}
		for _, r := range schema.Required {
			if r == "request_id" {
				t.Fatal("Gaffer must not be made to name a request id")
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d start tools", n)
	}
	// MCP clients still must name one.
	for _, tool := range mcpToolDefinitions {
		if tool.Name == gafferStartSessionTool && !strings.Contains(mustJSON(tool.InputSchema), `"required":["machine","agent","request_id"`) {
			t.Fatalf("MCP's required: %s", mustJSON(tool.InputSchema))
		}
	}
}
