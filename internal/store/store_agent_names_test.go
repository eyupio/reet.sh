package store

import (
	"os"
	"regexp"
	"testing"

	"github.com/eyupio/reet.sh/internal/setup"
	"github.com/eyupio/reet.sh/internal/terminalhost"
)

// Cursor has one name wherever a person reads it, and the launch table's
// decides it: the setup reports, the skills pages and the web client's tables.
func TestCursorHasOneNameEverywhere(t *testing.T) {
	want := ""
	for _, p := range terminalhost.Catalogue {
		if p.ID == "cursor" {
			want = p.Name
		}
	}
	if want == "" {
		t.Fatal("the launch table has no cursor row")
	}
	got := map[string]string{"AgentLabel": AgentLabel("cursor")}
	for _, r := range skillReachTools {
		if r.tool == "cursor" {
			got["skill reach"] = r.label
		}
	}
	for _, r := range setup.BuildSupportMatrix().Agents {
		if r.AgentID == "cursor" {
			got["support matrix"] = r.Name
		}
	}
	report, err := setup.Discover(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range report.Agents {
		if a.ID == "cursor" {
			got["setup discovery"] = a.Name
		}
	}
	// The web client names it in four tables: the catalogue as {id, name}, the others as cursor: 'name'.
	for file, pattern := range map[string]string{
		"../../web/src/lib/catalogue.ts":               `id: 'cursor', name: '([^']+)'`,
		"../../web/src/lib/terminal/api.ts":            `\bcursor: '([^']+)'`,
		"../../web/src/lib/machines.ts":                `\bcursor: '([^']+)'`,
		"../../web/src/lib/MachineSkillImports.svelte": `\bcursor: '([^']+)'`,
	} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s names no cursor", file)
		}
		got[file] = string(m[1])
	}
	for place, name := range got {
		if name != want {
			t.Errorf("%s calls Cursor %q, the launch table %q", place, name, want)
		}
	}
	if len(got) != 8 {
		t.Errorf("checked %d places, want 8: %v", len(got), got)
	}
}
