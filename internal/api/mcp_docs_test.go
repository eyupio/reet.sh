package api

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// The pages that describe the tools are written by hand, so they are held to the tools there are.
func TestMCPDocsNameEveryToolAndCountThem(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(b)), " ")
	}
	readme := read("../../mcp/README.md")
	for _, tool := range mcpToolDefinitions {
		if !strings.Contains(readme, "`"+strings.TrimPrefix(tool.Name, "reet_")+"`") {
			t.Errorf("mcp/README.md does not name %s", tool.Name)
		}
	}
	offered := func(role, scope string) int {
		return len(mcpToolsFor(mcpAccess{User: store.User{Role: role}, Connection: store.MCPConnection{Scope: scope}}))
	}
	want := fmt.Sprintf("The %d tool definitions are shared with the optional stdio package. For accounts with write access, "+
		"read-only connections discover %d tools and management connections all %d, including the two separately granted context reads, "+
		"three management-only worker messaging tools and the %d Factory tools (%d reads and %d management-only controls). "+
		"Viewer accounts retain %d read tools.",
		len(mcpToolDefinitions), offered("member", "read"), offered("member", "write"),
		len(mcpFactoryReads)+len(mcpFactoryWrites), len(mcpFactoryReads), len(mcpFactoryWrites), offered("viewer", "read"))
	if !strings.Contains(read("../../docs/mcp.md"), want) {
		t.Errorf("docs/mcp.md should say: %s", want)
	}
}

// A tool missing from the Factory's lists would change work without the checks those lists stand for.
func TestEveryMCPToolIsClassifiedOnceAndAsItsAnnotationSays(t *testing.T) {
	known := map[string]bool{}
	for _, tool := range mcpToolDefinitions {
		name := tool.Name
		known[name] = true
		if mcpFactoryReads[name] && mcpFactoryWrites[name] {
			t.Errorf("%s is both a Factory read and a Factory control", name)
		}
		if mcpFactoryTool(name) && mcpFactoryReads[name] != tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: a Factory read is %v, its annotation says read only %v", name, mcpFactoryReads[name], tool.Annotations.ReadOnlyHint)
		}
		about := strings.Contains(name, "pipeline") || strings.Contains(name, "outcome") || strings.Contains(name, "factory") || strings.Contains(name, "stage")
		if about && !mcpFactoryTool(name) {
			t.Errorf("%s is about the Factory and is in neither of its lists", name)
		}
	}
	for list, names := range map[string]map[string]bool{"mcpFactoryReads": mcpFactoryReads, "mcpFactoryWrites": mcpFactoryWrites, "mcpControllerActs": mcpControllerActs, "mcpFactoryDecisions": mcpFactoryDecisions} {
		for name := range names {
			if !known[name] {
				t.Errorf("%s names %s, which is not a tool", list, name)
			}
			if list != "mcpFactoryReads" && !mcpFactoryWrites[name] {
				t.Errorf("%s names %s, which is not a Factory control", list, name)
			}
		}
	}
	for name := range mcpCrewChanges {
		if !known[name] || !mcpFactoryWrites[name] {
			t.Errorf("mcpCrewChanges names %s, which is not a Factory control", name)
		}
	}
}
