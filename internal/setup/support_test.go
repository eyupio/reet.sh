package setup

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSupportMatrixCLI(t *testing.T) {
	var out bytes.Buffer
	if err := Run([]string{"support", "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var matrix SupportMatrix
	if err := json.Unmarshal(out.Bytes(), &matrix); err != nil {
		t.Fatal(err)
	}
	if matrix.SchemaVersion != setupSupportSchemaVersion || len(matrix.Agents) != 8 || matrix.OS == "" || matrix.Architecture == "" {
		t.Fatalf("incomplete support matrix: %+v", matrix)
	}
	byID := map[string]SupportRow{}
	for _, row := range matrix.Agents {
		byID[row.AgentID] = row
	}
	if byID["claude"].Settings != "supported" || byID["pi"].MCP != "unsupported" || byID["cursor"].Settings != "unsupported" || byID["codex"].Memory != "supported" {
		t.Fatalf("wrong support rows: %+v", byID)
	}
	if byID["claude"].FleetCopy != "supported" || byID["cursor"].FleetCopy != "unsupported" {
		t.Fatalf("wrong fleet copy rows: %+v", byID)
	}
	for _, id := range []string{"cline", "antigravity", "copilot"} {
		row, ok := byID[id]
		if !ok || row.Settings != "unsupported" || row.MCP != "unsupported" || row.Instructions != "unsupported" || row.FleetCopy != "unsupported" || row.Restore != "unsupported" {
			t.Fatalf("%s should be unsupported everywhere: %+v", id, row)
		}
	}
	if byID["copilot"].Notes != "Not covered: reet setup does not read or write this agent's settings." {
		t.Fatalf("copilot notes: %q", byID["copilot"].Notes)
	}
	for _, row := range matrix.Agents {
		if row.Skills != "library" || strings.Contains(row.Notes, "skill folders") {
			t.Fatalf("a Setup still claims skill folders for %s: %+v", row.AgentID, row)
		}
	}
	if len(matrix.Limitations) == 0 || !strings.Contains(strings.Join(matrix.Limitations, " "), "not runtime verification") {
		t.Fatalf("limitations missing: %+v", matrix)
	}
	if !strings.Contains(strings.Join(matrix.Limitations, " "), "A fleet setup copy needs Linux or macOS on both machines.") {
		t.Fatalf("platform limitation missing: %+v", matrix.Limitations)
	}
	var text bytes.Buffer
	if err := Run([]string{"support"}, &text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "Claude Code") || !strings.Contains(text.String(), "restore=files_and_fields") || !strings.Contains(text.String(), "AI agent setup support") {
		t.Fatalf("bad support text: %s", text.String())
	}
	for _, output := range []string{out.String(), text.String()} {
		if strings.Contains(output, "password") || strings.Contains(output, "token=") {
			t.Fatal("support matrix exposed a secret")
		}
	}
}
