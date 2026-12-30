//go:build linux || darwin

package terminalhost

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// listAs lists tool's models from a fake executable, and checks that the
// answer is one the protocol will carry.
func listAs(t *testing.T, tool, script string) terminalproto.ModelsResult {
	t.Helper()
	r := ListModels(t.Context(), tool, modelLookPath(fakeModelBinary(t, script)), shortTempDir(t))
	mustCarry(t, r)
	return r
}

func mustCarry(t *testing.T, r terminalproto.ModelsResult) {
	t.Helper()
	m := terminalproto.Message{Version: terminalproto.Version, RequestID: "11111111-1111-4111-8111-111111111111", Generation: 1, Body: r}
	if _, err := terminalproto.Encode(m); err != nil {
		t.Fatalf("the protocol refuses %+v: %v", r, err)
	}
}

// says is a script that prints text exactly.
func says(text string) string { return "cat <<'REET_EOF'\n" + text + "\nREET_EOF\n" }

func wantModels(t *testing.T, r terminalproto.ModelsResult, want ...terminalproto.ModelEntry) {
	t.Helper()
	if r.Reason != "" || !reflect.DeepEqual(r.Models, want) {
		t.Fatalf("got  %+v\nwant %+v", r, want)
	}
}

const claudeAnswer = `{"type":"system","subtype":"ui_invalidate"}
{"type":"control_response","response":{"subtype":"success","request_id":"reet-models","response":{"commands":[],"models":[` +
	`{"value":"default","resolvedModel":"claude-opus-5-6","displayName":"Default (recommended)","description":"Use the default model (currently Opus 5.6) · $4/$20 per Mtok","supportsEffort":true,"supportedEffortLevels":["low","medium","high","xhigh","max"]},` +
	`{"value":"opus","resolvedModel":"claude-opus-5-6","displayName":"Opus","description":"Opus 5.6 · For complex work and everyday tasks","supportsEffort":true,"supportedEffortLevels":["low","medium","high","xhigh","max"],"supportsAdaptiveThinking":true},` +
	`{"value":"opus[1m]","resolvedModel":"claude-opus-5-6","displayName":"Opus (1M)","description":"x"},` +
	`{"value":"custom","resolvedModel":"claude-opus-4-6","displayName":"Mine","description":"x","supportsEffort":true,"supportedEffortLevels":["low","medium","high","max"]},` +
	`{"value":"claude-haiku-4-5","resolvedModel":"claude-haiku-4-5","displayName":"claude-haiku-4-5","description":"x","supportsThinkingOff":true}` +
	`],"account":{"subscriptionType":"Claude subscription"}}}}`

func TestListModelsClaude(t *testing.T) {
	// It answers only when asked on stdin, as the real one does.
	r := listAs(t, "claude", `grep -q '"subtype":"initialize"' || exit 0`+"\n"+says(claudeAnswer))
	wantModels(t, r,
		terminalproto.ModelEntry{ID: "opus", Name: "Opus 5.6", Efforts: []string{"low", "medium", "high", "xhigh", "max"}},
		terminalproto.ModelEntry{ID: "custom", Name: "Mine (claude-opus-4-6)", Efforts: []string{"low", "medium", "high", "max"}},
		terminalproto.ModelEntry{ID: "claude-haiku-4-5", Efforts: []string{}})

	// An older CLI refuses --bare, and is not run again without it.
	ran := filepath.Join(shortTempDir(t), "ran")
	if r := listAs(t, "claude", "echo x >> '"+ran+"'\necho \"error: unknown option '--bare'\" >&2\nexit 1\n"); r.Reason != terminalproto.ModelsExited {
		t.Fatalf("result: %+v", r)
	}
	if data, _ := os.ReadFile(ran); string(data) != "x\n" {
		t.Fatalf("runs: %q", data)
	}
	refusal := `{"type":"control_response","response":{"subtype":"error","request_id":"reet-models","error":"Unsupported control request subtype: nope"}}`
	if r := listAs(t, "claude", says(refusal)); r.Reason != terminalproto.ModelsUnreadable {
		t.Fatalf("result: %+v", r)
	}
}

const codexAnswer = `{"models":[` +
	`{"slug":"gpt-5.5","display_name":"GPT-5.5","visibility":"list","priority":12,"supported_reasoning_levels":[{"effort":"low","description":"d"},{"effort":"medium","description":"d"}]},` +
	`{"slug":"codex-auto-review","display_name":"Codex Auto Review","visibility":"hide","priority":0,"supported_reasoning_levels":[]},` +
	`{"slug":"gpt-6.3-astra","display_name":"GPT-6.3-Astra","description":"Our most capable and intuitive model.","default_reasoning_level":"low","supported_reasoning_levels":[{"effort":"low","description":"Fast responses with lighter reasoning"},{"effort":"max","description":"d"},{"effort":"ultra","description":"d"},{"effort":"persistent","description":"d"}],"shell_type":"unified_exec","visibility":"list","supported_in_api":true,"priority":1}]}`

func TestListModelsCodex(t *testing.T) {
	want := []terminalproto.ModelEntry{
		{ID: "gpt-6.3-astra", Name: "GPT-6.3-Astra", Efforts: []string{"low", "max", "ultra"}},
		{ID: "gpt-5.5", Name: "GPT-5.5", Efforts: []string{"low", "medium"}},
	}
	wantModels(t, listAs(t, "codex", says(codexAnswer)), want...)
	// A broken config.toml, or output that will not parse, leaves the built-in list.
	for name, first := range map[string]string{"exit": "exit 1", "unreadable": "echo '{\"models\":[{'; exit 0"} {
		t.Run(name, func(t *testing.T) {
			wantModels(t, listAs(t, "codex", `if [ "$*" != "debug models --bundled" ]; then `+first+"; fi\n"+says(codexAnswer)), want...)
		})
	}
	if r := listAs(t, "codex", "echo \"error: unrecognized subcommand 'models'\" >&2\nexit 2\n"); r.Reason != terminalproto.ModelsExited {
		t.Fatalf("result: %+v", r)
	}
}

// The first run may be replacing the person's sign-in when it is stopped, so a timeout never starts another.
func TestListModelsDoesNotRetryAfterATimeout(t *testing.T) {
	original := modelListTimeout
	modelListTimeout = 300 * time.Millisecond
	t.Cleanup(func() { modelListTimeout = original })
	ran := filepath.Join(shortTempDir(t), "ran")
	r := listAs(t, "codex", "echo x >> '"+ran+"'\nsleep 30\n")
	if data, _ := os.ReadFile(ran); r.Reason != terminalproto.ModelsTimedOut || string(data) != "x\n" {
		t.Fatalf("result: %+v, runs %q", r, data)
	}
}

const openCodeAnswer = `opencode/beam-free
{
  "id": "beam-free",
  "providerID": "opencode",
  "name": "Beam Free",
  "headers": {
    "X-Secret": "marker"
  },
  "capabilities": {
    "reasoning": true
  },
  "variants": {
    "none": {
      "reasoningEffort": "none"
    },
    "xhigh": {
      "reasoningEffort": "xhigh"
    },
    "low": {
      "reasoningEffort": "low"
    }
  }
}
openrouter/anthropic/claude-x
{
  "id": "anthropic/claude-x",
  "name": "Claude X",
  "variants": {}
}`

func TestListModelsOpenCodeVerbose(t *testing.T) {
	want := []terminalproto.ModelEntry{
		{ID: "opencode/beam-free", Provider: "opencode", Name: "Beam Free", Efforts: []string{"low", "xhigh"}},
		{ID: "openrouter/anthropic/claude-x", Provider: "openrouter", Name: "Claude X", Efforts: []string{}},
	}
	verbose := "[ \"$*\" = 'models --verbose' ] || exit 1\n"
	wantModels(t, listAs(t, "opencode", verbose+says(openCodeAnswer)), want...)

	// Cut inside an object, and just after an id: exit code 0 does not make either a list.
	lines := strings.Split(openCodeAnswer, "\n")
	for _, cut := range []int{len(lines) - 1, len(lines) - 5} {
		if r := listAs(t, "opencode", verbose+says(strings.Join(lines[:cut], "\n"))); r.Reason != terminalproto.ModelsExited && r.Reason != terminalproto.ModelsUnreadable {
			t.Fatalf("cut at %d: %+v", cut, r)
		}
		if _, ok := parseOpenCodeModels([]byte(strings.Join(lines[:cut], "\n") + "\n")); ok {
			t.Fatalf("cut at %d was read", cut)
		}
	}
	// An older version has no --verbose; its ids say nothing about effort.
	wantModels(t, listAs(t, "opencode", "[ \"$*\" = models ] || exit 1\necho anthropic/a\n"), terminalproto.ModelEntry{ID: "anthropic/a", Provider: "anthropic"})
}

const clineAnswer = `[{"provider":"cline-pass","models":[` +
	`{"id":"cline-pass/kimi-k3.1-pro","name":"Kimi K3.1 Pro","reasoningOptions":[{"type":"effort","values":["none","low","high","max"]}]},` +
	`{"id":"cline-free/nemotron-3.5-super-vl","name":"Nemotron 3.5 Super VL","reasoningOptions":[{"type":"toggle"}]}]},` +
	`{"provider":"cline","models":[` +
	`{"id":"scaledown/toolcall-fast:free","name":"Toolcall Fast (free)"},` +
	`{"id":"~anthropic/claude-fable-latest","name":"Claude Fable Latest"},` +
	`{"id":"cline-free/nemotron-3.5-super-vl","name":"Nemotron 3.5 Super VL","reasoningOptions":[{"type":"toggle"}]},` +
	`{"id":"openai/gpt-6.3-astra","name":"GPT-6.3 Astra","reasoningOptions":[{"type":"budget_tokens","min":1},{"type":"effort","values":[null,"low","medium","high","xhigh","max"]}]}]}]`

// clineInstall lays out what npm installs: a package folder and a link to its launcher.
func clineInstall(t *testing.T, name, node string) func(string) (string, error) {
	t.Helper()
	root := shortTempDir(t)
	pkg := filepath.Join(root, "node_modules", "cline")
	for path, text := range map[string]string{
		filepath.Join(pkg, "package.json"): `{"name":"` + name + `"}`,
		filepath.Join(pkg, "bin", "cline"): "#!/bin/sh\nexit 1\n",
		filepath.Join(root, "node"):        "#!/bin/sh\n" + node,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(pkg, "bin", "cline"), filepath.Join(root, "cline")); err != nil {
		t.Fatal(err)
	}
	return func(binary string) (string, error) {
		if path := filepath.Join(root, binary); binary == "cline" || node != "" {
			return path, nil
		}
		return "", exec.ErrNotFound
	}
}

func TestListModelsCline(t *testing.T) {
	// node runs in the package folder, where the catalogue it imports resolves.
	node := "grep -q '\"cline\"' package.json || exit 1\n" + says(clineAnswer)
	r := ListModels(t.Context(), "cline", clineInstall(t, "cline", node), shortTempDir(t))
	mustCarry(t, r)
	wantModels(t, r,
		terminalproto.ModelEntry{ID: "cline-pass/kimi-k3.1-pro", Provider: "cline-pass", Name: "Kimi K3.1 Pro", Efforts: []string{"low", "high"}, Sources: []string{"cline-pass"}},
		terminalproto.ModelEntry{ID: "cline-free/nemotron-3.5-super-vl", Provider: "cline-free", Name: "Nemotron 3.5 Super VL", Efforts: []string{}, Sources: []string{"cline-pass", "cline"}},
		terminalproto.ModelEntry{ID: "scaledown/toolcall-fast:free", Provider: "scaledown", Name: "Toolcall Fast (free)", Efforts: []string{}, Sources: []string{"cline"}},
		terminalproto.ModelEntry{ID: "openai/gpt-6.3-astra", Provider: "openai", Name: "GPT-6.3 Astra", Efforts: []string{"low", "medium", "high", "xhigh"}, Sources: []string{"cline"}})

	for name, look := range map[string]func(string) (string, error){"not the npm package": clineInstall(t, "other", node), "no node": clineInstall(t, "cline", "")} {
		if r := ListModels(t.Context(), "cline", look, shortTempDir(t)); r.Reason != terminalproto.ModelsUnsupported {
			t.Fatalf("%s: %+v", name, r)
		}
	}
}

func TestListModelsAntigravity(t *testing.T) {
	rows := strings.Join([]string{
		"gemini-4-neon-high\tGemini 4 Neon (High)", "gemini-4-neon-xhigh\tGemini 4 Neon (XHigh)", "gemini-4-neon-medium\tGemini 4 Neon (Medium)", "gemini-4-neon-low\tGemini 4 Neon (Low)",
		"gemini-3.1-pro-high\tGemini 3.1 Pro (High)", "gemini-3.1-pro-low\tGemini 3.1 Pro (Low)",
		"plain-max\tPlain Max",
	}, "\n")
	wantModels(t, listAs(t, "antigravity", says(rows)),
		terminalproto.ModelEntry{ID: "gemini-4-neon", Name: "Gemini 4 Neon", Efforts: []string{"low", "medium", "high", "xhigh"}},
		terminalproto.ModelEntry{ID: "gemini-3.1-pro", Name: "Gemini 3.1 Pro", Efforts: []string{"low", "high"}},
		terminalproto.ModelEntry{ID: "plain-max", Name: "Plain Max", Efforts: []string{}})

	signedOut := "printf 'Fetching available models...\\nError: Please sign in to view available models. Launch the CLI without arguments to sign in.\\n' >&2\nexit 1\n"
	if r := listAs(t, "antigravity", signedOut); r.Reason != terminalproto.ModelsSignedOut {
		t.Fatalf("result: %+v", r)
	}
	if r := listAs(t, "antigravity", "echo 'something else'\n"); r.Reason != terminalproto.ModelsUnreadable {
		t.Fatalf("result: %+v", r)
	}
}

// copilotSays reads the one request, checks its frame, sends a notification and then body, and ends when stdin closes.
func copilotSays(body string) string {
	frame := func(s string) string { return fmt.Sprintf("Content-Length: %d\\r\\n\\r\\n%%s", len(s)) }
	note := `{"jsonrpc":"2.0","method":"log","params":{}}`
	return "IFS= read -r header; IFS= read -r blank\n" +
		"n=$(printf '%s' \"$header\" | tr -dc 0-9)\n" +
		"case \"$(dd bs=1 count=$n 2>/dev/null)\" in *'\"models.list\"'*) ;; *) exit 3;; esac\n" +
		"printf '" + frame(note) + "' '" + note + "'\n" +
		"printf '" + frame(body) + "' '" + body + "'\ncat >/dev/null\n"
}

func TestListModelsCopilot(t *testing.T) {
	listed := `{"jsonrpc":"2.0","id":1,"result":{"models":[` +
		`{"id":"claude-sonnet-5.5","name":"Claude Sonnet 5.5","policy":{"state":"enabled","terms":"t"},"defaultReasoningEffort":"medium","supportedReasoningEfforts":["none","low","medium","high","max"],"vendor":"Test"},` +
		`{"id":"blocked","name":"Blocked","policy":{"state":"disabled","terms":"t"}},` +
		`{"id":"plain-model","name":"Plain Model","policy":{"state":"enabled","terms":"t"},"vendor":"Test"}` +
		`],"imageModels":[{"id":"gpt-image-2.5-flare","name":"GPT Image 2.5 Flare"}],"decisionModels":[]}}`
	wantModels(t, listAs(t, "copilot", copilotSays(listed)),
		terminalproto.ModelEntry{ID: "auto", Name: "Auto", Efforts: []string{}},
		terminalproto.ModelEntry{ID: "claude-sonnet-5.5", Name: "Claude Sonnet 5.5", Efforts: []string{"low", "medium", "high", "max"}},
		terminalproto.ModelEntry{ID: "plain-model", Name: "Plain Model", Efforts: []string{}})

	for want, script := range map[terminalproto.ModelsReason]string{
		terminalproto.ModelsSignedOut:  copilotSays(`{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"Request models.list failed with message: Not authenticated. Please authenticate first."}}`),
		terminalproto.ModelsExited:     "echo 'unknown option' >&2\nexit 1\n",
		terminalproto.ModelsUnreadable: "printf 'Content-Length: x\\r\\n\\r\\n'\ncat >/dev/null\n",
		terminalproto.ModelsTooLarge:   "printf 'Content-Length: 999999999\\r\\n\\r\\n'\ncat >/dev/null\n",
	} {
		if r := listAs(t, "copilot", script); r.Reason != want {
			t.Errorf("want %s, got %+v", want, r)
		}
	}
	original := modelListTimeout
	modelListTimeout = 300 * time.Millisecond
	t.Cleanup(func() { modelListTimeout = original })
	if r := listAs(t, "copilot", "sleep 30\n"); r.Reason != terminalproto.ModelsTimedOut {
		t.Fatalf("result: %+v", r)
	}
}

func TestModelsAnswerDropsANameTheProtocolRefuses(t *testing.T) {
	r := modelsAnswer("codex", []terminalproto.ModelEntry{{ID: "a", Name: strings.Repeat("n", 129)}, {ID: "b", Name: "B\u202e"}, {ID: "c", Name: "\xff"}, {ID: "d", Name: " Dee "}})
	mustCarry(t, r)
	wantModels(t, r, terminalproto.ModelEntry{ID: "a"}, terminalproto.ModelEntry{ID: "b"}, terminalproto.ModelEntry{ID: "c"}, terminalproto.ModelEntry{ID: "d", Name: "Dee"})
}

// A process the listing leaves behind does not hold the answer up, and does not outlive it.
func TestListModelsDoesNotWaitForALeftProcess(t *testing.T) {
	start := time.Now()
	r := listAs(t, "antigravity", "sleep 30 &\nprintf 'a-low\\tA (Low)\\n'\n")
	if r.Reason != "" || len(r.Models) != 1 || time.Since(start) > 5*time.Second {
		t.Fatalf("after %s: %+v", time.Since(start), r)
	}
}

// On a VM the listing sees what a session there does, or it would look signed out and have no way out.
func TestListModelsOnAVMGetsWhatASessionIsHanded(t *testing.T) {
	ghOnPath(t)
	handed(t, `{"GEMINI_API_KEY":"g","ANTHROPIC_API_KEY":"a"}`, 0o600)
	fenced(t)
	env := modelListEnvironment("antigravity", "/home/x", nil)
	for _, want := range []string{"GEMINI_API_KEY=g", "HTTPS_PROXY=http://127.0.0.1:3128"} {
		if !slices.Contains(env, want) {
			t.Fatalf("lacks %s: %q", want, env)
		}
	}
	if slices.Contains(modelListEnvironment("claude", "/home/x", nil), "ANTHROPIC_API_KEY=a") {
		t.Fatal("Claude Code is never given its key as a variable")
	}
}
