package terminalhost

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Captured help travels with standalone test binaries used by the tmux matrix.
//
//go:embed testdata/help/*.txt testdata/help/sources.json
var catalogueHelp embed.FS

func TestCatalogueListsEveryAgent(t *testing.T) {
	var ids []string
	for _, p := range Catalogue {
		ids = append(ids, p.ID)
	}
	if !reflect.DeepEqual(ids, []string{"claude", "codex", "opencode", "pi", "cursor", "cline", "antigravity", "copilot"}) {
		t.Fatal(ids)
	}
}

// A machine may still have the retired agent's binary on its PATH; it is never reported.
func TestOldControllerSeesOnlyThreeTools(t *testing.T) {
	look := fakeLookPath("claude", "codex", "opencode", "gemini", "pi", "cursor-agent", "cline", "agy", "copilot")
	want := []string{"claude", "codex", "opencode"}
	if got := InstalledTools(look, false); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	// New launch modes remain unavailable until captured CLI help establishes
	// their prompt, model, and permission arguments.
	if got := InstalledTools(look, true); !reflect.DeepEqual(got, []string{"antigravity", "claude", "cline", "codex", "copilot", "opencode"}) {
		t.Fatal("unconfirmed preset advertised", got)
	}
}

func TestAntigravityUsesOnlyAGYBinary(t *testing.T) {
	if got := InstalledTools(fakeLookPath("agy"), true); !reflect.DeepEqual(got, []string{"antigravity"}) {
		t.Fatal(got)
	}
	// The desktop app also uses this name; it is not the terminal CLI alias.
	if got := InstalledTools(fakeLookPath("antigravity"), true); len(got) != 0 {
		t.Fatal("desktop binary advertised as CLI", got)
	}
	if argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity"}, fakeLookPath("antigravity")); argv != nil || !errors.Is(err, ErrLaunchUnavailable) {
		t.Fatal(argv, err)
	}
}

func TestLaunchArgvAntigravityOptions(t *testing.T) {
	for _, yolo := range []bool{false, true} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "antigravity", Model: "custom-model", Effort: "high", Prompt: "update", Yolo: yolo}
		want := []string{"/opt/fake/bin/agy"}
		if yolo {
			want = append(want, "--dangerously-skip-permissions")
		}
		want = append(want, "--effort", "high", "--model", in.Model, "--prompt-interactive", in.Prompt)
		got, err := LaunchArgv(in, fakeLookPath("agy"))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(got, err)
		}
	}
}

// GitHub Copilot CLI 1.0.112: the npm package's bin is `copilot`. The model,
// effort and prompt flags and the single allow-all argument are the ones its
// captured help describes.
func TestLaunchArgvCopilotOptions(t *testing.T) {
	look := fakeLookPath("copilot")
	if got := InstalledTools(look, true); !reflect.DeepEqual(got, []string{"copilot"}) {
		t.Fatal(got)
	}
	// An older controller's three-tool contract never gains the id.
	if got := InstalledTools(look, false); len(got) != 0 {
		t.Fatal("copilot reported without agents-v2", got)
	}
	for _, yolo := range []bool{false, true} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "copilot", Model: "custom-model", Effort: "high", Prompt: "update", Yolo: yolo}
		want := []string{"/opt/fake/bin/copilot"}
		if yolo {
			want = append(want, "--allow-all")
		}
		want = append(want, "--no-auto-update", "--reasoning-effort", "high", "--model", in.Model, "--interactive", in.Prompt)
		got, err := LaunchArgv(in, look)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(got, err)
		}
	}
	for _, level := range []string{"low", "medium", "high"} {
		got, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Effort: level}, look)
		if want := []string{"/opt/fake/bin/copilot", "--no-auto-update", "--reasoning-effort", level}; err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("effort %s: got %q, %v; want %q", level, got, err, want)
		}
	}
	// With nothing chosen the CLI starts bare: its own interactive session.
	if got, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot"}, look); err != nil || !reflect.DeepEqual(got, []string{"/opt/fake/bin/copilot", "--no-auto-update"}) {
		t.Fatal(got, err)
	}
}

// Copilot's -p/--prompt answers once and exits, so a terminal session would
// end under the person. The opening prompt goes through --interactive only,
// and no argument that runs without a person is ever part of an ordinary launch.
func TestCopilotLaunchStaysInteractive(t *testing.T) {
	look := fakeLookPath("copilot")
	raw, err := catalogueHelp.ReadFile("testdata/help/copilot.txt")
	if err != nil {
		t.Fatal(err)
	}
	help := string(raw)
	if block := flagBlock(help, "--interactive"); !strings.Contains(block, "Start interactive mode") {
		t.Fatalf("captured help no longer describes --interactive as interactive: %q", block)
	}
	if block := flagBlock(help, "--prompt"); !strings.Contains(block, "non-interactive") {
		t.Fatalf("captured help no longer describes --prompt as non-interactive: %q", block)
	}
	if block := flagBlock(help, "--allow-all"); !strings.Contains(block, "Enable all permissions") {
		t.Fatalf("captured help no longer describes --allow-all: %q", block)
	}
	for _, in := range []terminalproto.Create{
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Prompt: "fix the failing tests"},
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Prompt: "hello", Model: "m", Effort: "low"},
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Prompt: "fix the failing tests", Yolo: true},
	} {
		argv, err := LaunchArgv(in, look)
		if err != nil || len(argv) < 3 || argv[len(argv)-2] != "--interactive" || argv[len(argv)-1] != in.Prompt {
			t.Fatal("the prompt did not follow --interactive", argv, err)
		}
		for _, arg := range argv[1 : len(argv)-1] {
			switch arg {
			case "-p", "--prompt", "--autopilot", "--yolo", "--allow-all-tools", "--trust-folder", "--acp":
				t.Fatal("unreviewed copilot argument", arg, argv)
			}
			if arg == "--allow-all" && !in.Yolo {
				t.Fatal("allow-all without YOLO", argv)
			}
		}
	}
}

// The captured help says --continue resumes "the most recent session,
// preferring one from the current branch, repository or directory" and that a
// resumed session keeps its allow-all state. Neither a continue nor a session
// id is therefore mapped: both are refused before anything starts.
func TestCopilotHasNoResumeArguments(t *testing.T) {
	look := fakeLookPath("copilot")
	if SupportsResume("copilot") {
		t.Fatal("copilot resume advertised")
	}
	if argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Resume: true}, look); argv != nil || !errors.Is(err, ErrLaunchOptionUnsupported) {
		t.Fatal("copilot continue reached argv", argv, err)
	}
	in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", LaunchSession: "11111111-2222-3333-4444-555555555555"}
	if argv, err := LaunchArgv(in, look); argv != nil || err == nil {
		t.Fatal("copilot session id reached argv", argv, err)
	}
	for _, p := range Catalogue {
		if p.ID == "copilot" && (len(p.ResumeArgs) > 0 || len(p.SessionArgs) > 0 || p.PromptPositional || len(p.SafeArgs) != 1 || p.SafeArgs[0] != "--no-auto-update") {
			t.Fatalf("copilot preset gained an unmeasured argument: %#v", p)
		}
	}
	raw, err := catalogueHelp.ReadFile("testdata/help/copilot.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"preferring one from the current", "A resumed session keeps its conversation, model, agent mode and allow-all state."} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("the reason resume is off is no longer in the captured help: %q", want)
		}
	}
}

func TestInstalledToolsForHomeCountsAManagedCopy(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".reet", "software", "opencode")
	dir := filepath.Join(root, "versions", "1.19.5")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte("binary")
	if err := os.WriteFile(filepath.Join(dir, "opencode"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	receipt := agentsoftware.Receipt{Tool: "opencode", Version: "1.19.5", Tarball: agentsoftware.OpenCodeLinuxX64.URL,
		SHA512: "x", BinarySHA256: "y", BinarySize: int64(len(body)), InstalledAt: 1}
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "receipt.json"), filepath.Join(root, "receipt.json")} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := InstalledToolsForHome(home, fakeLookPath(), true)
	if !reflect.DeepEqual(got, []string{"opencode"}) {
		t.Fatalf("managed copy not launchable: %v", got)
	}
	if got := InstalledTools(fakeLookPath(), true); len(got) != 0 {
		t.Fatalf("PATH-only listing changed: %v", got)
	}
}

// A tool with no effort mapping refuses an effort rather than dropping it. Cline's maps three levels; Pi and Cursor are disabled.
func TestLaunchArgvEffortMapping(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "opencode", Effort: "high"}
	argv, err := LaunchArgv(in, fakeLookPath("opencode"))
	if argv != nil || !errors.Is(err, ErrLaunchOptionUnsupported) || LaunchResultCode(err) != terminalproto.LaunchOptionUnsupported {
		t.Fatal(argv, err)
	}
}

// Codex has no effort flag: the level is a config override, which the CLI passes to the provider (measured with codex-cli 0.156.1 and
// 0.166.0, probe report "Codex terminal probes"). Only the three levels a terminal launch carries are mapped.
func TestLaunchArgvCodexEffort(t *testing.T) {
	look := fakeLookPath("codex")
	for _, level := range []string{"low", "medium", "high"} {
		got, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", Effort: level}, look)
		want := []string{"/opt/fake/bin/codex", "-c", "model_reasoning_effort=" + level}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("effort %s: got %q, %v; want %q", level, got, err, want)
		}
	}
	if argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", Effort: "ultra"}, look); argv != nil || err == nil {
		t.Fatalf("an effort outside the three launch levels reached argv: %q %v", argv, err)
	}
}

func TestLaunchArgvYoloOption(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "codex", Yolo: true}
	argv, err := LaunchArgv(in, fakeLookPath("codex"))
	want := []string{"/opt/fake/bin/codex", "--ask-for-approval", "never", "--sandbox", "danger-full-access"}
	if err != nil || !reflect.DeepEqual(argv, want) {
		t.Fatal(argv, err)
	}
	in.Tool = "claude"
	argv, err = LaunchArgv(in, fakeLookPath("claude"))
	want = []string{"/opt/fake/bin/claude", "--dangerously-skip-permissions"}
	if err != nil || !reflect.DeepEqual(argv, want) {
		t.Fatal(argv, err)
	}
}

func TestUnconfirmedPresetsNeverLaunch(t *testing.T) {
	for _, tool := range []string{"pi", "cursor"} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: tool}
		argv, err := LaunchArgv(in, fakeLookPath("pi", "cursor-agent", "cline"))
		if argv != nil || !errors.Is(err, ErrLaunchUnavailable) {
			t.Fatal(tool, argv, err)
		}
	}
}

func TestPresetFlagsAppearInHelpText(t *testing.T) {
	// A standalone test binary must not depend on its launch directory.
	t.Chdir(t.TempDir())
	for _, p := range Catalogue {
		help, err := catalogueHelp.ReadFile("testdata/help/" + p.Binary + ".txt")
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			// The four shipped commands retain their pre-catalogue reviewed flags.
			// A new command without captured help must have no executable options.
			if !terminalproto.ValidTool(p.ID) && (p.DisabledReason == "" || p.ModelFlag != "" || p.PromptFlag != "" || len(p.SafeArgs) > 0 || len(p.EffortArgs) > 0 || len(p.YoloArgs) > 0) {
				t.Fatal("uncaptured preset enabled", p.ID)
			}
			continue
		}
		checkCapturedVersion(t, p, string(help))
		flags := []string{p.ModelFlag, p.PromptFlag, p.ProviderFlag}
		flags = append(flags, p.SafeArgs...)
		flags = append(flags, p.YoloArgs...)
		flags = append(flags, p.ResumeArgs...)
		flags = append(flags, p.SessionArgs...)
		for _, args := range p.EffortArgs {
			flags = append(flags, args...)
		}
		for _, flag := range flags {
			if strings.HasPrefix(flag, "-") && !strings.Contains(string(help), flag) {
				t.Fatal(p.ID, "flag absent from captured help", flag)
			}
		}
	}
}

// capturedVersions maps a captured binary to the version recorded in
// sources.json.
func capturedVersions(t *testing.T) map[string]string {
	t.Helper()
	raw, err := catalogueHelp.ReadFile("testdata/help/sources.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Sources []struct{ Capture, Version string }
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, s := range doc.Sources {
		out[s.Capture] = s.Version
	}
	return out
}

// checkCapturedVersion requires the capture's first line (the CLI's own
// version output) to carry the version its source record pins.
func checkCapturedVersion(t *testing.T, p Preset, help string) {
	t.Helper()
	want := capturedVersions(t)[p.Binary]
	if want == "" {
		t.Fatal(p.ID, "capture has no pinned version in sources.json")
	}
	first, _, _ := strings.Cut(help, "\n")
	if !strings.Contains(first, want) {
		t.Fatalf("%s: captured version line %q does not match pinned %s", p.ID, first, want)
	}
}

// flagBlock returns the help text describing flag: from the flag to the next
// option line.
func isFlagRune(r byte) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

func flagBlock(help, flag string) string {
	for from := 0; ; {
		i := strings.Index(help[from:], flag)
		if i < 0 {
			return ""
		}
		i += from
		end := i + len(flag)
		from = end
		// Whole-token match only: "--thinking" is not "--thinking-budget".
		if i > 0 && isFlagRune(help[i-1]) || end < len(help) && isFlagRune(help[end]) {
			continue
		}
		rest := help[end:]
		for _, sep := range []string{"\n  -", "\n      --", "\n\nCommands:"} {
			if j := strings.Index(rest, sep); j >= 0 {
				rest = rest[:j]
			}
		}
		return rest
	}
}

// blockHasToken reports whether value appears in block as a whole token.
func blockHasToken(block, value string) bool {
	for _, tok := range strings.FieldsFunc(block, func(r rune) bool { return r > 127 || !isFlagRune(byte(r)) && r != '.' }) {
		if strings.TrimSuffix(tok, ".") == value {
			return true
		}
	}
	return false
}

func TestHelpTokenMatching(t *testing.T) {
	help := "  --thinking-budget <n>   tokens: hig\n  --thinking <level>      none|low|medium|high|xhigh\n  -c, --cwd <path>\n"
	block := flagBlock(help, "--thinking")
	if !blockHasToken(block, "high") || blockHasToken(block, "hig") || blockHasToken(block, "hi") {
		t.Fatalf("token match wrong for %q", block)
	}
	if !blockHasToken("values: low|xhigh. Bare", "xhigh") || blockHasToken("values: xhigh.", "xhig") || blockHasToken("xhigh..", "xhigh") {
		t.Fatal("a trailing full stop matched wrongly")
	}
	if blockHasToken(flagBlock(help, "--thinking-budget"), "high") || flagBlock("  --thinking-budget x", "--thinking") != "" {
		t.Fatal("prefix flag matched")
	}
}

func TestPresetFlagValuesAppearInHelpText(t *testing.T) {
	for _, p := range Catalogue {
		if p.DisabledReason != "" {
			continue
		}
		raw, err := catalogueHelp.ReadFile("testdata/help/" + p.Binary + ".txt")
		if err != nil {
			continue
		}
		help := string(raw)
		check := func(args []string) {
			for i := 0; i+1 < len(args); i++ {
				if !strings.HasPrefix(args[i], "-") || strings.HasPrefix(args[i+1], "-") {
					continue
				}
				block, value := flagBlock(help, args[i]), args[i+1]
				// Codex has no effort flag. Its effort is a -c override whose key the help does not list; the key is proved by the probe
				// (probe report, "Codex terminal probes": the provider's request carries the effort) and the help must still describe -c as a
				// key=value override.
				if p.ID == "codex" && args[i] == "-c" && strings.HasPrefix(value, "model_reasoning_effort=") && strings.Contains(block, "key=value") {
					continue
				}
				boolean := (value == "true" || value == "false") && strings.Contains(block, "<boolean>")
				if !boolean && !blockHasToken(block, value) {
					t.Fatalf("%s: value %q for %s not described by captured help", p.ID, value, args[i])
				}
			}
		}
		check(p.SafeArgs)
		check(p.YoloArgs)
		for _, args := range p.EffortArgs {
			check(args)
		}
	}
}

// bypassPair reports flag/value pairs that disable approval or sandboxing.
func bypassPair(flag, value string) bool {
	switch flag {
	case "--approval-mode":
		return value == "yolo" || value == "auto_edit" || value == "auto-edit"
	case "--ask-for-approval", "-a":
		return value == "never"
	case "--sandbox", "-s":
		return value == "danger-full-access"
	case "--permission-mode":
		return value == "acceptedits" || value == "bypasspermissions" || value == "dontask"
	}
	return false
}

// approvalBypass reports why args could switch off tool approval, or "".
func approvalBypass(args []string) string {
	for i, arg := range args {
		lower := strings.ToLower(arg)
		switch {
		case lower == "-y", lower == "--yolo", lower == "--auto", lower == "--full-auto", lower == "--force", lower == "-f":
			return arg
		case strings.HasPrefix(lower, "--dangerously"), strings.Contains(lower, "bypass"), strings.Contains(lower, "skip-permission"), strings.HasPrefix(lower, "--allow-all"), strings.HasPrefix(lower, "--trust-all"):
			return arg
		case i+1 < len(args) && bypassPair(lower, strings.ToLower(args[i+1])):
			return arg + " " + args[i+1]
		case lower == "--auto-approve" || strings.HasPrefix(lower, "--auto-approve="):
			value := strings.TrimPrefix(lower, "--auto-approve=")
			if lower == "--auto-approve" {
				value = ""
				if i+1 < len(args) {
					value = strings.ToLower(args[i+1])
				}
			}
			if value != "false" {
				return arg + " " + value
			}
		}
	}
	return ""
}

func TestApprovalBypassDenylist(t *testing.T) {
	for _, bad := range [][]string{{"--yolo"}, {"-y"}, {"--auto-approve", "true"}, {"--auto-approve"}, {"--auto-approve=true"}, {"--dangerously-skip-permissions"}, {"--full-auto"}, {"--approval-mode", "yolo"}, {"--ask-for-approval", "never"}, {"--sandbox", "danger-full-access"}, {"--permission-mode", "acceptEdits"}} {
		if approvalBypass(bad) == "" {
			t.Fatal("denylist missed", bad)
		}
	}
	if approvalBypass([]string{"--auto-approve", "false", "--tui", "--thinking", "high", "--approval-mode", "default", "--sandbox", "workspace-write"}) != "" {
		t.Fatal("safe cline defaults denied")
	}
}

func TestCatalogueKeepsApprovalBypassBehindYolo(t *testing.T) {
	for _, p := range Catalogue {
		if p.DisabledReason != "" {
			continue
		}
		groups := map[string][]string{"SafeArgs": p.SafeArgs}
		for level, args := range p.EffortArgs {
			groups["EffortArgs["+level+"]"] = args
		}
		for name, args := range groups {
			if hit := approvalBypass(args); hit != "" {
				t.Fatalf("%s %s enables approval bypass: %s", p.ID, name, hit)
			}
		}
		if len(p.YoloArgs) > 0 && approvalBypass(p.YoloArgs) == "" {
			t.Fatalf("%s YoloArgs do not bypass approvals", p.ID)
		}
	}
}

func TestLaunchArgvConfirmedOptionMapping(t *testing.T) {
	original := launchPresets["codex"]
	defer func() { launchPresets["codex"] = original }()
	preset := original
	preset.safeArgs = []string{"--test-safe", "ask"}
	preset.effortArgs = map[string][]string{"high": {"--test-effort", "strong"}}
	launchPresets["codex"] = preset
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "codex", Effort: "high", Model: "m", Prompt: "run tests"}
	got, err := LaunchArgv(in, fakeLookPath("codex"))
	want := []string{"/opt/fake/bin/codex", "--test-safe", "ask", "--test-effort", "strong", "--model", "m", "--", "run tests"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
}

func TestClineAlwaysPassesAutoApproveFalse(t *testing.T) {
	for _, prompt := range []string{"", "fix the tests"} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "cline", Prompt: prompt}
		argv, err := LaunchArgv(in, fakeLookPath("cline"))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for i, arg := range argv {
			if arg == "--auto-approve" {
				count++
				if i+1 >= len(argv) || argv[i+1] != "false" {
					t.Fatal(argv)
				}
			}
		}
		if count != 1 || !slicesContains(argv, "--tui") {
			t.Fatal("safe interactive defaults missing", argv)
		}
	}
}

func slicesContains(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func TestLaunchArgvClineConfirmedOptions(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "cline", Model: "m", Effort: "high", Prompt: "fix the tests"}
	got, err := LaunchArgv(in, fakeLookPath("cline"))
	want := []string{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--thinking", "high", "--model", "m", "--", "fix the tests"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	for _, prompt := range []string{"config", "update", "skill"} {
		in.Prompt = prompt
		if got, err := LaunchArgv(in, fakeLookPath("cline")); got != nil || !errors.Is(err, ErrLaunchUnavailable) {
			t.Fatal("subcommand-shaped prompt accepted", got, err)
		}
	}
}

// The captured Cline help has -P, --provider <id> ("Provider id (default: cline)"), the same ids a Cline chat reports as its
// source. The source goes before the model, which Cline reads as a model of that provider, and no other agent takes one.
func TestLaunchArgvClineProvider(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "cline", Provider: "cline-pass", Model: "m", Effort: "high", Prompt: "fix the tests"}
	got, err := LaunchArgv(in, fakeLookPath("cline"))
	want := []string{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--thinking", "high", "--provider", "cline-pass", "--model", "m", "--", "fix the tests"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	in.Provider = ""
	if got, err := LaunchArgv(in, fakeLookPath("cline")); err != nil || slicesContains(got, "--provider") {
		t.Fatal("a launch with no source named one", got, err)
	}
	for _, tool := range []string{"claude", "codex", "opencode", "antigravity", "copilot"} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: tool, Provider: "cline"}
		if got, err := LaunchArgv(in, fakeLookPath(tool)); got != nil || !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatal(tool, "took a provider", got, err)
		}
	}
	// A preset that maps no provider refuses one even when the request passes the protocol's own check.
	orig := launchPresets["cline"]
	stripped := orig
	stripped.providerFlag = ""
	launchPresets["cline"] = stripped
	defer func() { launchPresets["cline"] = orig }()
	in.Provider = "cline"
	if got, err := LaunchArgv(in, fakeLookPath("cline")); got != nil || !errors.Is(err, ErrLaunchOptionUnsupported) {
		t.Fatal("a provider was dropped rather than refused", got, err)
	}
}

func TestClinePromptCannotChangeApprovalMode(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "cline", Prompt: "--auto-approve true"}
	if argv, err := LaunchArgv(in, fakeLookPath("cline")); argv != nil || !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal("leading flag prompt accepted", argv, err)
	}
	in.Prompt = "explain --auto-approve true"
	argv, err := LaunchArgv(in, fakeLookPath("cline"))
	want := []string{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--", in.Prompt}
	if err != nil || !reflect.DeepEqual(argv, want) {
		t.Fatal("prompt changed safe defaults", argv, err)
	}
}

func TestClineYoloReplacesAutoApproveFalse(t *testing.T) {
	in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "cline", Yolo: true, Prompt: "fix the tests"}
	got, err := LaunchArgv(in, fakeLookPath("cline"))
	want := []string{"/opt/fake/bin/cline", "--yolo", "--tui", "--", "fix the tests"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if slicesContains(got, "--auto-approve") {
		t.Fatal("safe flag kept beside YOLO", got)
	}
}

func TestYoloNeverWithoutFlag(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args []string
	}{
		{"codex", []string{"--ask-for-approval", "never", "--sandbox", "danger-full-access"}},
		{"opencode", []string{"--auto"}},
		{"cline", []string{"--yolo"}},
		{"antigravity", []string{"--dangerously-skip-permissions"}},
		{"claude", []string{"--dangerously-skip-permissions"}},
		{"copilot", []string{"--allow-all", "--yolo", "--allow-all-tools", "--allow-all-paths", "--allow-all-urls"}},
	} {
		in := terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: tc.tool}
		got, err := LaunchArgv(in, fakeLookPath(tc.tool, "agy"))
		if err != nil {
			t.Fatal(tc.tool, err)
		}
		for _, arg := range tc.args {
			if slicesContains(got, arg) {
				t.Fatalf("%s emitted %s without YOLO: %v", tc.tool, arg, got)
			}
		}
	}
}

// TestControllerOptionTableMatchesCatalogue keeps the controller's pre-reservation
// checks in step with the presets this connector actually starts.
func TestControllerOptionTableMatchesCatalogue(t *testing.T) {
	for _, p := range Catalogue {
		enabled := p.DisabledReason == ""
		if terminalproto.ValidToolV2(p.ID) != enabled {
			t.Fatal(p.ID, "agents-v2 acceptance differs from the catalogue")
		}
		if !enabled {
			continue
		}
		levels := terminalproto.ToolEfforts(p.ID)
		mapped := len(levels) == len(p.EffortArgs)
		for _, level := range levels {
			mapped = mapped && len(p.EffortArgs[level]) > 0
		}
		if !mapped || terminalproto.ToolTakesModel(p.ID) != (p.ModelFlag != "") || terminalproto.ToolTakesYolo(p.ID) != (len(p.YoloArgs) > 0) || terminalproto.ToolTakesTerminalProvider(p.ID) != (p.ProviderFlag != "") {
			t.Fatal(p.ID, "controller option table differs from the catalogue")
		}
	}
}

// The measured commands. An argument that starts a session, sends a prompt or runs the person's hooks must not slip in.
func TestModelListingCommands(t *testing.T) {
	want := map[string][]string{
		"claude":      {"--bare", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence"},
		"codex":       {"debug", "models"},
		"opencode":    {"models", "--verbose"},
		"cline":       {"--input-type=module", "-e", clineModelScript},
		"antigravity": {"models"},
		"copilot":     {"--headless", "--stdio", "--no-auto-update"},
	}
	fallback := map[string][]string{"codex": {"debug", "models", "--bundled"}, "opencode": {"models"}}
	env := map[string]string{"claude": "DISABLE_AUTOUPDATER=1", "opencode": "OPENCODE_DISABLE_AUTOUPDATE=1", "antigravity": "AGY_CLI_DISABLE_AUTO_UPDATE=true", "copilot": "COPILOT_AUTO_UPDATE=false"}
	for _, p := range Catalogue {
		if ListsModels(p.ID) != (p.DisabledReason == "") {
			t.Fatalf("%s: lists models %v, disabled %q", p.ID, ListsModels(p.ID), p.DisabledReason)
		}
		if p.DisabledReason != "" {
			continue
		}
		if !reflect.DeepEqual(p.ModelList.Argv, want[p.ID]) || !reflect.DeepEqual(p.ModelList.Fallback, fallback[p.ID]) {
			t.Errorf("%s listing drifted: %#v", p.ID, p.ModelList)
		}
		if e := env[p.ID]; e != "" && !slices.Contains(p.ModelList.Env, e) {
			t.Errorf("%s listing env lacks %s: %q", p.ID, e, p.ModelList.Env)
		}
	}
	if ListsModels("unknown") {
		t.Fatal("an unknown tool lists models")
	}
}

func TestLaunchArgvPrefersAManagedBinary(t *testing.T) {
	in := terminalproto.Create{Tool: "opencode", Title: "run", Cols: 80, Rows: 24}
	managed := "/home/me/.reet/software/opencode/versions/1.19.5/opencode"
	argv, err := launchArgv(in, fakeLookPath("opencode"), managed)
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) == 0 || argv[0] != managed {
		t.Fatalf("launch did not use the managed binary: %v", argv)
	}
}

// TestLaunchToolsFollowTheCatalogue keeps the controller's ordered list of
// agents (the Usage page lists one block per agent, in this order) equal to the
// presets this connector starts, and its "reports tokens in a chat" rule equal
// to the presets that have a chat adapter.
func TestLaunchToolsFollowTheCatalogue(t *testing.T) {
	var want []string
	for _, p := range Catalogue {
		if p.DisabledReason != "" {
			continue
		}
		want = append(want, p.ID)
		if terminalproto.ReviewedChatTool(p.ID) != (p.ACP != "") {
			t.Fatalf("%s: chat adapter %q but reviewed chat %v", p.ID, p.ACP, terminalproto.ReviewedChatTool(p.ID))
		}
	}
	got := terminalproto.LaunchTools()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("launch tools %v, catalogue %v", got, want)
	}
	got[0] = "changed"
	if terminalproto.LaunchTools()[0] == "changed" {
		t.Fatal("LaunchTools hands out its own slice")
	}
}

// ToolListsModels is a literal table in terminalproto (which terminalhost
// imports), so this is where both are visible to pin them together.
func TestToolListsModelsMatchesTheCatalogue(t *testing.T) {
	for _, p := range Catalogue {
		if got, want := terminalproto.ToolListsModels(p.ID), p.ModelList != nil; got != want {
			t.Errorf("%s: ToolListsModels = %v, catalogue has a ModelList: %v", p.ID, got, want)
		}
	}
	if terminalproto.ToolListsModels("no-such-agent") {
		t.Error("an unknown tool lists models")
	}
}
