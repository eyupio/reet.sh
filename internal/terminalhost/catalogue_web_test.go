package terminalhost

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type webAgent struct {
	ID          string   `json:"id"`
	Effort      bool     `json:"effort"`
	ChatEffort  *bool    `json:"chatEffort"`
	MoreEfforts []string `json:"moreEfforts"`
	Enabled     bool     `json:"enabled"`
}

// webCatalogue reads CATALOGUE from web/src/lib/catalogue.ts by transpiling
// it with the web client's own TypeScript and running it under node.
func webCatalogue(t *testing.T) []webAgent {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	src, err := filepath.Abs("../../web/src/lib/catalogue.ts")
	if err != nil {
		t.Fatal(err)
	}
	web := filepath.Dir(filepath.Dir(filepath.Dir(src)))
	// A runner that has not run npm ci in web/ cannot transpile; the main suite has it.
	if _, err := os.Stat(filepath.Join(web, "node_modules", "typescript", "package.json")); err != nil {
		t.Skip("web/node_modules/typescript is not installed (run npm ci in web/)")
	}
	dir := t.TempDir()
	script := `const ts = require(process.argv[2] + '/node_modules/typescript');
const fs = require('fs');
const out = ts.transpileModule(fs.readFileSync(process.argv[3], 'utf8'), { compilerOptions: { module: ts.ModuleKind.ES2022, target: ts.ScriptTarget.ES2022 } }).outputText;
fs.writeFileSync(process.argv[4], out);
import(process.argv[4]).then(m => console.log(JSON.stringify(m.CATALOGUE)));`
	js := filepath.Join(dir, "catalogue.mjs")
	if err := os.WriteFile(filepath.Join(dir, "run.cjs"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "run.cjs"), web, src, js).Output()
	if err != nil {
		t.Fatalf("transpiling catalogue.ts (run npm ci in web/): %v", err)
	}
	var out []webAgent
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err, string(raw))
	}
	return out
}

func TestWebCatalogueMatchesTheLaunchTable(t *testing.T) {
	web := webCatalogue(t)
	var webIDs []string
	byID := map[string]int{}
	for i, a := range web {
		byID[a.ID] = i
		if a.Enabled {
			webIDs = append(webIDs, a.ID)
		}
	}
	launch := terminalproto.LaunchTools()
	if !slices.Equal(webIDs, launch) {
		t.Fatalf("web enabled agents %v, launch table %v", webIDs, launch)
	}
	for _, id := range launch {
		a := web[byID[id]]
		var levels []string
		if a.Effort {
			levels = append([]string{"low", "medium", "high"}, a.MoreEfforts...)
		}
		if got := terminalproto.ToolEfforts(id); !slices.Equal(levels, got) && (len(levels)+len(got) > 0) {
			t.Errorf("%s: web offers terminal efforts %v, launch table has %v", id, levels, got)
		}
		// An agent with no chat (Copilot) has no chat effort to compare.
		if terminalproto.ReviewedChatTool(id) {
			if chat := a.ChatEffort == nil || *a.ChatEffort; chat != terminalproto.ChatTakesEffort(id) {
				t.Errorf("%s: web chatEffort %v, ChatTakesEffort %v", id, chat, terminalproto.ChatTakesEffort(id))
			}
		}
	}
}

func TestEveryLaunchEffortHasArguments(t *testing.T) {
	byID := map[string]Preset{}
	for _, p := range Catalogue {
		byID[p.ID] = p
	}
	for _, id := range terminalproto.LaunchTools() {
		for _, level := range []string{"minimal", "low", "medium", "high", "xhigh", "max", "ultra"} {
			if terminalproto.ToolTakesEffortLevel(id, level) {
				if _, ok := byID[id].EffortArgs[level]; !ok {
					t.Errorf("%s accepts effort %s but has no arguments for it", id, level)
				}
			}
		}
	}
	for _, level := range []string{"xhigh", "max"} {
		if got := byID["claude"].EffortArgs[level]; !slices.Equal(got, []string{"--effort", level}) {
			t.Errorf("claude %s: %v", level, got)
		}
	}
}
