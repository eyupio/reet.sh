package terminalhost

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// fakeLookPath resolves only the named binaries, each to /opt/fake/bin/<name>.
func fakeLookPath(installed ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range installed {
			if n == name {
				return "/opt/fake/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestLaunchArgvPresets(t *testing.T) {
	look := fakeLookPath("claude", "codex", "opencode", "cline", "agy", "copilot")
	const model, prompt = "sonnet-4.5", "fix the failing tests"
	// Each row: neither, model, prompt, both.
	cases := map[string][][]string{
		"claude": {
			{"/opt/fake/bin/claude"},
			{"/opt/fake/bin/claude", "--model", model},
			{"/opt/fake/bin/claude", "--", prompt},
			{"/opt/fake/bin/claude", "--model", model, "--", prompt},
		},
		"codex": {
			{"/opt/fake/bin/codex"},
			{"/opt/fake/bin/codex", "--model", model},
			{"/opt/fake/bin/codex", "--", prompt},
			{"/opt/fake/bin/codex", "--model", model, "--", prompt},
		},
		"opencode": {
			{"/opt/fake/bin/opencode"},
			{"/opt/fake/bin/opencode", "--model", model},
			{"/opt/fake/bin/opencode", "--prompt", prompt},
			{"/opt/fake/bin/opencode", "--model", model, "--prompt", prompt},
		},
		"cline": {
			{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui"},
			{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--model", model},
			{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--", prompt},
			{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--model", model, "--", prompt},
		},
		"antigravity": {
			{"/opt/fake/bin/agy"},
			{"/opt/fake/bin/agy", "--model", model},
			{"/opt/fake/bin/agy", "--prompt-interactive", prompt},
			{"/opt/fake/bin/agy", "--model", model, "--prompt-interactive", prompt},
		},
		"copilot": {
			{"/opt/fake/bin/copilot", "--no-auto-update"},
			{"/opt/fake/bin/copilot", "--no-auto-update", "--model", model},
			{"/opt/fake/bin/copilot", "--no-auto-update", "--interactive", prompt},
			{"/opt/fake/bin/copilot", "--no-auto-update", "--model", model, "--interactive", prompt},
		},
	}
	if len(cases) != len(launchPresets) {
		t.Fatal("every shipped preset needs an exact argv table", len(launchPresets))
	}
	for tool, want := range cases {
		inputs := []terminalproto.Create{
			{Title: "a", Cols: 80, Rows: 24, Tool: tool},
			{Title: "a", Cols: 80, Rows: 24, Tool: tool, Model: model},
			{Title: "a", Cols: 80, Rows: 24, Tool: tool, Prompt: prompt},
			{Title: "a", Cols: 80, Rows: 24, Tool: tool, Model: model, Prompt: prompt},
		}
		for i, in := range inputs {
			got, err := LaunchArgv(in, look)
			if err != nil || !reflect.DeepEqual(got, want[i]) {
				t.Fatalf("%s case %d: got %q, %v; want %q", tool, i, got, err, want[i])
			}
		}
	}
}

func TestLaunchArgvResumeOnlyForAReviewedPreset(t *testing.T) {
	look := fakeLookPath("claude", "codex", "opencode", "cline", "agy", "copilot")
	for _, tc := range []struct {
		in   terminalproto.Create
		want []string
	}{
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", Resume: true}, []string{"/opt/fake/bin/opencode", "--continue"}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", Model: "m", Resume: true}, []string{"/opt/fake/bin/opencode", "--continue", "--model", "m"}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Resume: true}, []string{"/opt/fake/bin/claude", "--continue"}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Model: "m", Resume: true}, []string{"/opt/fake/bin/claude", "--continue", "--model", "m"}},
	} {
		got, err := LaunchArgv(tc.in, look)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("resume %q: got %q, %v; want %q", tc.in.Model, got, err, tc.want)
		}
	}
	for _, tool := range []string{"cline", "antigravity", "copilot"} {
		if _, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tool, Resume: true}, look); !errors.Is(err, ErrLaunchOptionUnsupported) {
			t.Fatal(tool, "resume without a reviewed command", err)
		}
	}
	if !SupportsResume("claude") || !SupportsResume("opencode") || !SupportsResume("codex") || SupportsResume("cline") || SupportsResume("copilot") {
		t.Fatal("resume advertised for the wrong presets")
	}
}

func TestLaunchArgvNeverUsesBypassOrPrintFlags(t *testing.T) {
	// The ordinary flags a preset may emit. YOLO arguments are separate and only
	// sent after the person confirms; print and one-shot modes need a reviewed
	// change here.
	allowed := map[string]bool{"--model": true, "--prompt-interactive": true, "--prompt": true, "--interactive": true, "": true}
	for tool, p := range launchPresets {
		binary := tool
		if tool == "antigravity" {
			binary = "agy"
		}
		if p.modelFlag != "--model" || !allowed[p.promptFlag] || p.binary != binary {
			t.Fatal("unreviewed preset flag", tool, p)
		}
		if tool == "opencode" && p.promptFlag != "--prompt" || tool == "antigravity" && p.promptFlag != "--prompt-interactive" {
			t.Fatal("AGY needs --prompt-interactive; only opencode's --prompt is its TUI prompt", tool, p)
		}
		if tool == "copilot" && p.promptFlag != "--interactive" {
			t.Fatal("copilot's --prompt exits after one answer; its interactive prompt is --interactive", p)
		}
	}
}

func TestLaunchArgvPlainShellAndRefusals(t *testing.T) {
	look := fakeLookPath("claude")
	if argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24}, look); argv != nil || err != nil {
		t.Fatal("plain shell must have no argv", argv, err)
	}
	for _, in := range []terminalproto.Create{
		{Title: "a", Cols: 80, Rows: 24, Tool: "codex"},  // binary missing
		{Title: "a", Cols: 80, Rows: 24, Tool: "pi"},     // not an allowlisted tool
		{Title: "a", Cols: 80, Rows: 24, Tool: "Claude"}, // ids are exact
	} {
		if argv, err := LaunchArgv(in, look); argv != nil || !errors.Is(err, ErrLaunchUnavailable) {
			t.Fatal("unknown or missing tool must be unavailable", in.Tool, argv, err)
		}
	}
	relative := func(string) (string, error) { return "bin/claude", nil }
	if _, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, relative); !errors.Is(err, ErrLaunchUnavailable) {
		t.Fatal("a relative binary path must be refused", err)
	}
	unsafe := func(string) (string, error) { return "/opt/my tools/claude;x", nil }
	if _, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, unsafe); !errors.Is(err, ErrLaunchUnavailable) {
		t.Fatal("a binary path tmux could hand to a shell must be refused", err)
	}
	if _, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, nil); !errors.Is(err, ErrLaunchUnavailable) {
		t.Fatal("nil lookPath must be unavailable", err)
	}
}

func TestLaunchArgvPromptIsOneArgumentNeverAFlag(t *testing.T) {
	look := fakeLookPath("claude", "codex", "opencode", "cline", "agy", "copilot")
	for tool := range launchPresets {
		// A leading '-' is refused outright, so it can never be read as a flag.
		for _, prompt := range []string{"-rf", "--help", "--dangerously-skip-permissions now"} {
			argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tool, Prompt: prompt}, look)
			if argv != nil || !errors.Is(err, terminalproto.ErrInvalid) {
				t.Fatal("leading dash prompt reached argv", tool, prompt, argv, err)
			}
		}
		for _, prompt := range []string{`a b "c"`, "run it -- --help please", "two\nlines; rm -rf ~", "it's $(whoami) `id`"} {
			argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tool, Model: "m", Prompt: prompt}, look)
			if err != nil || argv[len(argv)-1] != prompt {
				t.Fatal("prompt was not the final single argument", tool, prompt, argv, err)
			}
			count := 0
			for _, a := range argv {
				if strings.Contains(a, prompt) {
					count++
				}
			}
			if count != 1 || len(argv) != 5+len(launchPresets[tool].safeArgs) {
				t.Fatal("prompt was split or duplicated", tool, argv)
			}
			if p := launchPresets[tool]; p.promptFlag == "" && argv[len(argv)-2] != "--" || p.promptFlag != "" && argv[len(argv)-2] != p.promptFlag {
				t.Fatal("prompt is not guarded by its separator or flag", tool, argv)
			}
		}
	}
}

func TestLaunchArgvRefusesSubcommandShapedPositionalPrompt(t *testing.T) {
	look := fakeLookPath("claude", "codex", "opencode", "cline", "agy", "copilot")
	// claude's parser dispatches a subcommand from the first operand even after
	// "--", so a one-word positional prompt such as "purge" or "update" would run
	// that subcommand instead of starting the TUI.
	for _, tool := range []string{"claude", "codex", "cline"} {
		for _, prompt := range []string{"purge", "update", "hello"} {
			if argv, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tool, Prompt: prompt}, look); argv != nil || !errors.Is(err, ErrLaunchUnavailable) {
				t.Fatal("single-word positional prompt must be refused", tool, prompt, argv, err)
			}
		}
	}
	// Flag-form prompts are never parsed as a subcommand.
	for _, tool := range []string{"opencode", "antigravity", "copilot"} {
		if _, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tool, Prompt: "hello"}, look); err != nil {
			t.Fatal("flag-form single word prompt refused", tool, err)
		}
	}
}

func TestInstalledTools(t *testing.T) {
	if got := InstalledTools(fakeLookPath()); len(got) != 0 {
		t.Fatal("nothing installed", got)
	}
	if got := InstalledTools(fakeLookPath("gemini", "claude", "pi", "cursor")); !reflect.DeepEqual(got, []string{"claude"}) {
		t.Fatal("installed tools", got)
	}
	got := InstalledTools(fakeLookPath("opencode", "gemini", "codex", "claude"))
	if !reflect.DeepEqual(got, []string{"claude", "codex", "opencode"}) {
		t.Fatal("installed tools must be sorted", got)
	}
	if err := (terminalproto.Capabilities{ProtocolVersion: terminalproto.Version, OS: "linux", OSUser: "dev", Readiness: terminalproto.Ready, TerminalEnabled: true, TerminalControl: true, Launch: true, Tools: got}).Validate(); err != nil {
		t.Fatal("installed tools must be valid capabilities", err)
	}
	if got := InstalledTools(func(string) (string, error) { return "relative/claude", nil }); len(got) != 0 {
		t.Fatal("a relative binary is not installed", got)
	}
	if got := InstalledTools(nil); len(got) != 0 {
		t.Fatal("nil lookPath", got)
	}
}

func TestResolveDir(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	sub := filepath.Join(home, "work", "site")
	outside := filepath.Join(root, "outside")
	for _, d := range []string{sub, outside} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub, filepath.Join(home, "inside-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "escape-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(home, "parent-link")); err != nil {
		t.Fatal(err)
	}
	// A sibling sharing the home's prefix must not count as inside it.
	if err := os.MkdirAll(home+"-other", 0o700); err != nil {
		t.Fatal(err)
	}
	realHome, _ := filepath.EvalSymlinks(home)
	realSub, _ := filepath.EvalSymlinks(sub)

	ok := map[string]string{
		"":                                 home,
		home:                               realHome,
		home + "/":                         realHome,
		sub:                                realSub,
		sub + "/":                          realSub,
		filepath.Join(home, "inside-link"): realSub,
		home + "/work/../work/site":        realSub,
	}
	for dir, want := range ok {
		got, err := ResolveDir(home, dir)
		if err != nil || got != want {
			t.Fatalf("ResolveDir(%q) = %q, %v; want %q", dir, got, err, want)
		}
	}
	for _, dir := range []string{
		filepath.Join(home, "escape-link"),
		filepath.Join(home, "escape-link") + "/",
		filepath.Join(home, "parent-link"),
		filepath.Join(home, "notes.txt"),
		filepath.Join(home, "missing"),
		"work/site",
		"./work",
		outside,
		root,
		home + "-other",
		"/",
	} {
		if got, err := ResolveDir(home, dir); err == nil || !errors.Is(err, ErrLaunchUnavailable) {
			t.Fatalf("ResolveDir(%q) = %q, %v; want ErrLaunchUnavailable", dir, got, err)
		}
	}
	if _, err := ResolveDir("relative-home", ""); !errors.Is(err, ErrLaunchUnavailable) {
		t.Fatal("relative home must be refused", err)
	}
}

func TestLaunchResultCode(t *testing.T) {
	for _, err := range []error{ErrLaunchUnavailable, launchUnavailable("folder"), errors.Join(errors.New("x"), ErrLaunchUnavailable)} {
		if LaunchResultCode(err) != terminalproto.LaunchFailed {
			t.Fatal("launch errors map to launch_failed", err)
		}
	}
	if LaunchResultCode(ErrNotRunning) != "" || LaunchResultCode(nil) != "" {
		t.Fatal("other errors are not launch failures")
	}
}

func TestTmuxLiteral(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"/home/dev/site":         "/home/dev/site",
		"/h/a#(touch x)#S":       "/h/a##(touch x)##S",
		"##":                     "####",
		"/h/#{session_name} é$x": "/h/##{session_name} é$x",
	} {
		if got := tmuxLiteral(in); got != want {
			t.Fatalf("tmuxLiteral(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveDirRelativeThatExistsFromCwd(t *testing.T) {
	// "." always exists relative to the cwd; a cwd-relative folder inside home
	// must still be refused for being relative.
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	for _, dir := range []string{".", "work", "./work"} {
		if got, err := ResolveDir(home, dir); !errors.Is(err, ErrLaunchUnavailable) {
			t.Fatalf("relative %q resolved to %q, %v", dir, got, err)
		}
	}
}

func TestResolveDirHomeIsASymlink(t *testing.T) {
	root := t.TempDir()
	realHome := filepath.Join(root, "real-home")
	if err := os.MkdirAll(filepath.Join(realHome, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home-link")
	if err := os.Symlink(realHome, home); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(realHome, "work"))
	for _, dir := range []string{filepath.Join(home, "work"), filepath.Join(realHome, "work")} {
		if got, err := ResolveDir(home, dir); err != nil || got != want {
			t.Fatalf("ResolveDir(%q, %q) = %q, %v; want %q", home, dir, got, err, want)
		}
	}
}

// The controller refuses single-word prompts with the shared rule before they
// are sent; it must cover exactly the presets whose prompt is positional.
func TestPromptNeedsWordsMatchesPositionalPresets(t *testing.T) {
	for tool, p := range launchPresets {
		if terminalproto.PromptNeedsWords(tool, "purge") != (p.promptFlag == "") {
			t.Fatal("shared single-word rule disagrees with the preset", tool)
		}
	}
}

func TestTmuxArgument(t *testing.T) {
	for in, want := range map[string]string{
		"":              "",
		"new-session":   "new-session",
		"a;b c":         "a;b c",
		";a":            ";a",
		"a;":            `a\;`,
		";":             `\;`,
		`a\;`:           "a\\\\;", // a, two backslashes, ';' reaches the program as `a\;`
		"x;;":           `x;\;`,
		`a\`:            `a\`,
		"/home/d/work;": `/home/d/work\;`,
	} {
		if got := tmuxArgument(in); got != want {
			t.Fatalf("tmuxArgument(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLaunchArgvOpenCodeSession(t *testing.T) {
	look := fakeLookPath("opencode")
	const id = "ses_abc123XYZ"
	in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", LaunchSession: id, Model: "m", Yolo: true}
	got, err := LaunchArgv(in, look)
	want := []string{"/opt/fake/bin/opencode", "--auto", "--session", id, "--model", "m"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	in.Yolo, in.Model = false, ""
	got, err = LaunchArgv(in, look)
	want = []string{"/opt/fake/bin/opencode", "--session", id}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

// Claude Code opens its terminal on a stored conversation with --resume <id>; YOLO and the model come before and after it.
func TestLaunchArgvClaudeSession(t *testing.T) {
	look := fakeLookPath("claude")
	const id = "0b9f6a1c-3d2e-4f5a-8b7c-1234567890ab"
	in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", LaunchSession: id, Model: "m", Yolo: true}
	got, err := LaunchArgv(in, look)
	want := []string{"/opt/fake/bin/claude", "--dangerously-skip-permissions", "--resume", id, "--model", "m"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	in.Yolo, in.Model = false, ""
	got, err = LaunchArgv(in, look)
	want = []string{"/opt/fake/bin/claude", "--resume", id}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

// Codex resumes with a subcommand, not a flag: `resume --last` continues the latest interactive session in the folder and `resume <id>`
// opens a stored one, a chat's id included. The approval flag stays before the subcommand and the effort and model follow it; this
// exact shape was run through the real TUI against a stand-in provider (probe report, "Codex terminal probes").
func TestLaunchArgvCodexResumeAndSession(t *testing.T) {
	look := fakeLookPath("codex")
	const id = "0b9f6a1c-3d2e-4f5a-8b7c-1234567890ab"
	for _, tc := range []struct {
		in   terminalproto.Create
		want []string
	}{
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", Resume: true}, []string{"/opt/fake/bin/codex", "resume", "--last"}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", Resume: true, Yolo: true, Effort: "low", Model: "m", Prompt: "go on"},
			[]string{"/opt/fake/bin/codex", "--ask-for-approval", "never", "--sandbox", "danger-full-access", "resume", "--last", "-c", "model_reasoning_effort=low", "--model", "m", "--", "go on"}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", LaunchSession: id}, []string{"/opt/fake/bin/codex", "resume", id}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "codex", LaunchSession: id, Yolo: true, Effort: "high", Model: "m"},
			[]string{"/opt/fake/bin/codex", "--ask-for-approval", "never", "--sandbox", "danger-full-access", "resume", id, "-c", "model_reasoning_effort=high", "--model", "m"}},
	} {
		got, err := LaunchArgv(tc.in, look)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("got %q, %v; want %q", got, err, tc.want)
		}
	}
}

// Claude Code's thinking level maps only the three levels a terminal launch carries.
func TestLaunchArgvClaudeEffort(t *testing.T) {
	look := fakeLookPath("claude")
	for _, level := range []string{"low", "medium", "high"} {
		got, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Effort: level}, look)
		want := []string{"/opt/fake/bin/claude", "--effort", level}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("effort %s: got %q, %v; want %q", level, got, err, want)
		}
	}
}

// The levels beyond high each agent's CLI takes map to that agent's own flag.
func TestLaunchArgvHigherEffortLevels(t *testing.T) {
	for _, tc := range []struct {
		tool, bin, level string
		want             []string
	}{
		{"codex", "codex", "xhigh", []string{"/opt/fake/bin/codex", "-c", "model_reasoning_effort=xhigh"}},
		{"codex", "codex", "max", []string{"/opt/fake/bin/codex", "-c", "model_reasoning_effort=max"}},
		{"cline", "cline", "xhigh", []string{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--thinking", "xhigh"}},
		{"copilot", "copilot", "xhigh", []string{"/opt/fake/bin/copilot", "--no-auto-update", "--reasoning-effort", "xhigh"}},
		{"copilot", "copilot", "max", []string{"/opt/fake/bin/copilot", "--no-auto-update", "--reasoning-effort", "max"}},
		{"antigravity", "agy", "xhigh", []string{"/opt/fake/bin/agy", "--effort", "xhigh"}},
		{"antigravity", "agy", "max", []string{"/opt/fake/bin/agy", "--effort", "max"}},
	} {
		got, err := LaunchArgv(terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: tc.tool, Effort: tc.level}, fakeLookPath(tc.bin))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s %s: got %q, %v; want %q", tc.tool, tc.level, got, err, tc.want)
		}
	}
}

func TestLaunchArgvSessionRefusesResumeAndStructured(t *testing.T) {
	look := fakeLookPath("opencode")
	base := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", LaunchSession: "ses_abc123XYZ"}
	r, s := base, base
	r.Resume, s.Structured = true, true
	for name, in := range map[string]terminalproto.Create{"resume": r, "structured": s} {
		if argv, err := LaunchArgv(in, look); argv != nil || !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatal(name, argv, err)
		}
	}
	bad := base
	bad.LaunchSession = "not-a-session"
	if _, err := LaunchArgv(bad, look); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal("bad id", err)
	}
}

// Antigravity and Cline open their TUI on a chat's conversation id, with the
// launch's own approval arguments in front of the session arguments.
func TestLaunchArgvSessionForAntigravityAndCline(t *testing.T) {
	const agy = "11111111-2222-3333-4444-555555555555"
	const cline = "1793848855723_8zvJS_cli"
	cases := []struct {
		in   terminalproto.Create
		want []string
	}{
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity", LaunchSession: agy}, []string{"/opt/fake/bin/agy", "--conversation", agy}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity", LaunchSession: agy, Yolo: true}, []string{"/opt/fake/bin/agy", "--dangerously-skip-permissions", "--conversation", agy}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", LaunchSession: cline}, []string{"/opt/fake/bin/cline", "--auto-approve", "false", "--tui", "--id", cline}},
		{terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", LaunchSession: cline, Yolo: true}, []string{"/opt/fake/bin/cline", "--yolo", "--tui", "--id", cline}},
	}
	for _, c := range cases {
		got, err := LaunchArgv(c.in, fakeLookPath("agy", "cline"))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Fatal(c.in.Tool, c.in.Yolo, got, err)
		}
	}
}

func TestLaunchArgvOpenCodeSessionWithPrompt(t *testing.T) {
	look := fakeLookPath("opencode")
	const id = "ses_abc123XYZ"
	in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", LaunchSession: id, Prompt: "p"}
	got, err := LaunchArgv(in, look)
	want := []string{"/opt/fake/bin/opencode", "--session", id, "--prompt", "p"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

// Copilot never downloads a newer CLI in a launch, with or without YOLO, a
// model or an effort. It has no resume arguments, so there is no resume launch.
func TestLaunchArgvCopilotNeverAutoUpdates(t *testing.T) {
	look := fakeLookPath("copilot")
	for _, in := range []terminalproto.Create{
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Yolo: true},
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Yolo: true, Model: "m", Effort: "high"},
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Effort: "low"},
		{Title: "a", Cols: 80, Rows: 24, Tool: "copilot", Model: "m", Effort: "medium", Prompt: "go"},
	} {
		got, err := LaunchArgv(in, look)
		if err != nil || !slices.Contains(got, "--no-auto-update") {
			t.Fatalf("%+v: %q, %v", in, got, err)
		}
		if in.Yolo && !slices.Contains(got, "--allow-all") {
			t.Fatalf("yolo lost --allow-all: %q", got)
		}
	}
}
