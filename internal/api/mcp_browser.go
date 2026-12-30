package api

import (
	"net/http"
	"slices"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var mcpInputSchemas = func() map[string]*jsonschema.Resolved {
	out := map[string]*jsonschema.Resolved{}
	for _, tool := range mcpToolDefinitions {
		resolved, err := tool.InputSchema.(*jsonschema.Schema).Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true})
		if err != nil {
			panic(err)
		}
		out[tool.Name] = resolved
	}
	return out
}()

func (s *server) browserAccess(w http.ResponseWriter, r *http.Request) (mcpAccess, bool) {
	enabled, err := s.st.MCPEnabled(s.uid(r))
	if err != nil || !enabled {
		writeErr(w, 403, "MCP access is paused")
		return mcpAccess{}, false
	}
	browser, scope, err := s.st.MCPBrowser(s.uid(r))
	if err != nil || !browser {
		writeErr(w, 403, "browser WebMCP is not enabled")
		return mcpAccess{}, false
	}
	return mcpAccess{User: s.currentUser(r), Connection: store.MCPConnection{Name: "Browser WebMCP", Scope: scope, Kind: "browser"}}, true
}

func (s *server) mcpBrowserTools(w http.ResponseWriter, r *http.Request) {
	access, ok := s.browserAccess(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"tools": mcpToolsFor(access)})
}

func (s *server) mcpBrowserCall(w http.ResponseWriter, r *http.Request, api http.Handler) {
	access, ok := s.browserAccess(w, r)
	if !ok {
		return
	}
	var in struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if in.Arguments == nil {
		in.Arguments = map[string]any{}
	}
	schema, ok := mcpInputSchemas[in.Name]
	if !ok {
		writeErr(w, 400, "unknown tool")
		return
	}
	tools := mcpToolsFor(access)
	at := slices.IndexFunc(tools, func(tool *mcp.Tool) bool { return tool.Name == in.Name })
	if at < 0 {
		writeErr(w, 400, "That tool is not offered to this browser: its access only reads, or this account is read-only.")
		return
	}
	if err := schema.ApplyDefaults(&in.Arguments); err != nil {
		writeErr(w, 400, "invalid tool arguments")
		return
	}
	if err := schema.Validate(in.Arguments); err != nil {
		writeErr(w, 400, "arguments do not match the tool schema")
		return
	}
	data, err := s.executeMCP(r.Context(), api, access, s.oauthBase(r), in.Name, in.Arguments)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	out := map[string]any{"data": data}
	raw, err := mcpResultJSON(data, !tools[at].Annotations.ReadOnlyHint)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"content": []map[string]string{{"type": "text", "text": string(raw)}}, "structuredContent": out})
}
