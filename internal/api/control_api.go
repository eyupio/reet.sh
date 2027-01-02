package api

import (
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The JSON interface is part of the same protected resource as /mcp.
// Only expose operations needed to plan, run and follow work.
func controlTool(name string) bool {
	switch name {
	case inventoryTool, startAgentSessionTool, sessionYoloTool, "reet_list_machines", "reet_list_events":
		return true
	}
	return mcpSessionControl(name) || mcpFactoryTool(name) || mcpWorkerTool(name) || mcpContextTool(name)
}

func (s *server) controlAPI(api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access := r.Context().Value(mcpAccessKey{}).(mcpAccess)
		tools := slices.DeleteFunc(mcpToolsFor(access), func(t *mcp.Tool) bool { return !controlTool(t.Name) })
		name := r.PathValue("name")
		if name == "" {
			writeJSON(w, 200, map[string]any{"tools": tools})
			return
		}
		if !slices.ContainsFunc(tools, func(t *mcp.Tool) bool { return t.Name == name }) {
			writeErr(w, 404, "Tool unavailable to this connection.")
			return
		}
		var args map[string]any
		if !decodeStrictJSON(w, r, 1<<20, &args, "Expected a JSON object of at most 1 MiB.") {
			return
		}
		schema := mcpInputSchemas[name]
		if args == nil || schema.ApplyDefaults(&args) != nil || schema.Validate(args) != nil {
			writeErr(w, 400, "Pass an object matching the tool inputSchema.")
			return
		}
		data, err := s.executeMCP(r.Context(), api, access, s.oauthBase(r), name, args)
		if err != nil {
			writeErr(w, 422, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"data": data})
	})
}
