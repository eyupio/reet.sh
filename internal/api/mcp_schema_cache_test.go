package api

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A server is built for every MCP request, and the SDK's schema cache holds only *jsonschema.Schema values. A tool with
// any other kind of schema has it parsed and resolved again on every request.
func TestMCPToolSchemasAreTheKindTheSDKCachesAndSayWhatTheFileSays(t *testing.T) {
	var file []*mcp.Tool
	if err := json.Unmarshal(mcpToolJSON, &file); err != nil {
		t.Fatal(err)
	}
	if len(file) == 0 || len(file) != len(mcpToolDefinitions) {
		t.Fatalf("%d tools in the file, %d defined", len(file), len(mcpToolDefinitions))
	}
	for i, tool := range mcpToolDefinitions {
		for _, schema := range []struct {
			kind       string
			got, wants any
		}{{"input", tool.InputSchema, file[i].InputSchema}, {"output", tool.OutputSchema, file[i].OutputSchema}} {
			if schema.got == nil && schema.wants == nil {
				continue
			}
			if _, ok := schema.got.(*jsonschema.Schema); !ok {
				t.Errorf("%s: its %s schema is a %T, which the SDK does not cache", tool.Name, schema.kind, schema.got)
			}
			raw, err := json.Marshal(schema.got)
			if err != nil {
				t.Fatal(err)
			}
			var sent any
			if err := json.Unmarshal(raw, &sent); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sent, anythingAsTrue(schema.wants)) {
				t.Errorf("%s: clients are sent another %s schema than the file's: %s", tool.Name, schema.kind, raw)
			}
		}
	}
}

// anythingAsTrue is a schema with each empty subschema written as true, which is how the library writes one. Both say
// that anything is allowed.
func anythingAsTrue(schema any) any {
	switch v := schema.(type) {
	case map[string]any:
		for key, value := range v {
			if inner, ok := value.(map[string]any); ok && len(inner) == 0 && key != "properties" {
				v[key] = true
			} else {
				v[key] = anythingAsTrue(value)
			}
		}
	case []any:
		for i := range v {
			v[i] = anythingAsTrue(v[i])
		}
	}
	return schema
}
