package terminalhost

import (
	"sort"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ModelList is the connector-owned command that lists a preset's models.
// Argv is appended to the resolved binary; Env adds fixed opt-outs to the
// minimal listing environment. No controller-supplied argument is ever used.
type ModelList struct {
	Argv []string
	Env  []string
}

// Preset is connector-owned data. No controller-supplied command line is used.
// DisabledReason keeps unconfirmed commands unavailable even when installed.
type Preset struct {
	ID, Name, Binary string
	ModelFlag        string
	// ProviderFlag takes a provider id (a Cline source), when the CLI has one.
	ProviderFlag       string
	PromptPositional   bool
	PromptFlag         string
	EffortArgs         map[string][]string
	YoloArgs, SafeArgs []string
	// ResumeArgs continues the tool's last conversation in the launch folder.
	// A preset without them is never offered or sent a resume.
	ResumeArgs []string
	// AddDirFlag, repeated once per folder, gives the agent access to more
	// folders (Claude Code 2.1 --help: --add-dir <directories...>). A preset
	// without one is told the folders in its opening prompt instead.
	AddDirFlag string
	// SessionArgs precede a native session id to open the terminal on that
	// session. A preset without them refuses a LaunchSession.
	SessionArgs []string
	// OptionsFloor is the oldest CLI version the resume, session-id and effort arguments were measured against. An older machine CLI is
	// refused those options as launch_option_unsupported. Empty means the options are never version-checked.
	OptionsFloor   string
	ACP            string
	DisabledReason string
	ModelList      *ModelList
}

// Existing argument evidence predates this refactor: Claude Code 2.1.310
// --help (re-captured at 2.1.319, which shows -c/--continue, --resume,
// --dangerously-skip-permissions and --effort); Codex CLI 0.166.0 --help and
// `resume --help` (a resume subcommand, -c/--config overrides and no effort flag,
// so the effort is a model_reasoning_effort override); opencode.ai/docs/cli/.
// Claude Code's captured --help lists --effort low, medium, high, xhigh and max;
// the last two are sent only under effort-levels-v1. So are the
// higher levels of Codex (xhigh, max; no help line, the published binary's model
// catalogue lists them), Cline 3.0.74 (xhigh), Copilot 1.0.112 and Antigravity 1.5.0
// (xhigh, max), which their help names. None was run in a TUI.
// Those rows preserve exact argv.
//
// Catalogue preserves the three shipped presets' previously reviewed arguments.
// New commands require captured help and safest permission defaults; a matching
// binary name alone never enables them. Cline 3.0.74 requires explicit approval
// denial and interactive mode; its default otherwise auto-approves tools.
// Antigravity CLI 1.5.0 help confirms interactive prompts, model, effort and
// explicit permission bypass. Use its agy alias, not the desktop app's binary.
// GitHub Copilot CLI 1.0.112 help confirms --interactive (an opening prompt that
// keeps the session interactive), --model, --reasoning-effort and --allow-all.
// Its -p/--prompt exits after one answer and is never used. It has no resume
// arguments: its --continue only prefers the launch folder's session, and a
// resumed session keeps the allow-all state it had, which a machine with YOLO
// switched off must not be handed.
var Catalogue = []Preset{
	{ID: "claude", Name: "Claude Code", Binary: "claude", AddDirFlag: "--add-dir", ModelFlag: "--model", PromptPositional: true, YoloArgs: []string{"--dangerously-skip-permissions"}, ResumeArgs: []string{"--continue"}, SessionArgs: []string{"--resume"}, EffortArgs: map[string][]string{"low": {"--effort", "low"}, "medium": {"--effort", "medium"}, "high": {"--effort", "high"}, "xhigh": {"--effort", "xhigh"}, "max": {"--effort", "max"}}, ACP: "adapter"},
	{ID: "codex", Name: "Codex", Binary: "codex", ModelFlag: "--model", PromptPositional: true, YoloArgs: []string{"--ask-for-approval", "never", "--sandbox", "danger-full-access"}, ResumeArgs: []string{"resume", "--last"}, SessionArgs: []string{"resume"}, EffortArgs: map[string][]string{"low": {"-c", "model_reasoning_effort=low"}, "medium": {"-c", "model_reasoning_effort=medium"}, "high": {"-c", "model_reasoning_effort=high"}, "xhigh": {"-c", "model_reasoning_effort=xhigh"}, "max": {"-c", "model_reasoning_effort=max"}}, OptionsFloor: "0.156.1", ACP: "adapter"},
	{ID: "opencode", Name: "OpenCode", Binary: "opencode", ModelFlag: "--model", PromptFlag: "--prompt", YoloArgs: []string{"--auto"}, ResumeArgs: []string{"--continue"}, SessionArgs: []string{"--session"}, ACP: "native", ModelList: &ModelList{Argv: []string{"models"}, Env: []string{"OPENCODE_DISABLE_AUTOUPDATE=1", "NO_COLOR=1", "LANG=C.UTF-8", "CI=1"}}},
	{ID: "pi", Name: "Pi", Binary: "pi", DisabledReason: "This CLI has no built-in approval policy for tool execution."},
	{ID: "cursor", Name: "Cursor Agent", Binary: "cursor-agent", DisabledReason: "CLI help and permission defaults have not been confirmed."},
	{ID: "cline", Name: "Cline", Binary: "cline", ModelFlag: "--model", ProviderFlag: "--provider", PromptPositional: true, YoloArgs: []string{"--yolo", "--tui"}, SafeArgs: []string{"--auto-approve", "false", "--tui"}, SessionArgs: []string{"--id"}, EffortArgs: map[string][]string{"low": {"--thinking", "low"}, "medium": {"--thinking", "medium"}, "high": {"--thinking", "high"}, "xhigh": {"--thinking", "xhigh"}}, ACP: "native"},
	{ID: "antigravity", Name: "Google Antigravity (AGY)", Binary: "agy", ModelFlag: "--model", PromptFlag: "--prompt-interactive", YoloArgs: []string{"--dangerously-skip-permissions"}, SessionArgs: []string{"--conversation"}, EffortArgs: map[string][]string{"low": {"--effort", "low"}, "medium": {"--effort", "medium"}, "high": {"--effort", "high"}, "xhigh": {"--effort", "xhigh"}, "max": {"--effort", "max"}}, ACP: "native"},
	{ID: "copilot", Name: "GitHub Copilot", Binary: "copilot", ModelFlag: "--model", PromptFlag: "--interactive", SafeArgs: []string{"--no-auto-update"}, YoloArgs: []string{"--allow-all", "--no-auto-update"}, EffortArgs: map[string][]string{"low": {"--reasoning-effort", "low"}, "medium": {"--reasoning-effort", "medium"}, "high": {"--reasoning-effort", "high"}, "xhigh": {"--reasoning-effort", "xhigh"}, "max": {"--reasoning-effort", "max"}}},
}

// launchPreset is a private execution view of the confirmed catalogue rows.
type launchPreset struct {
	binary, modelFlag, promptFlag  string
	addDirFlag                     string
	providerFlag                   string
	effortArgs                     map[string][]string
	safeArgs, yoloArgs, resumeArgs []string
	sessionArgs                    []string
	optionsFloor                   string
	modelList                      *ModelList
}

var launchPresets = func() map[string]launchPreset {
	out := make(map[string]launchPreset)
	for _, p := range Catalogue {
		if p.DisabledReason != "" {
			continue
		}
		out[p.ID] = launchPreset{addDirFlag: p.AddDirFlag, binary: p.Binary, modelFlag: p.ModelFlag, providerFlag: p.ProviderFlag, promptFlag: p.PromptFlag, effortArgs: p.EffortArgs, safeArgs: p.SafeArgs, yoloArgs: p.YoloArgs, resumeArgs: p.ResumeArgs, sessionArgs: p.SessionArgs, optionsFloor: p.OptionsFloor, modelList: p.ModelList}
	}
	return out
}()

// SupportsResume reports whether a preset has a reviewed command that
// continues its last conversation.
func SupportsResume(tool string) bool {
	p, ok := launchPresets[tool]
	return ok && len(p.resumeArgs) > 0
}

// ListsModels reports whether an enabled preset has a connector-owned
// listing. A disabled or unknown tool never has one, and nothing runs for it.
func ListsModels(tool string) bool {
	p, ok := launchPresets[tool]
	return ok && p.modelList != nil && len(p.modelList.Argv) > 0
}

// InstalledTools lists sorted, confirmed preset ids found on PATH. With no v2
// argument it retains the old three-tool contract for existing callers.
func InstalledTools(lookPath func(string) (string, error), v2 ...bool) []string {
	return installedTools("", lookPath, v2...)
}

// InstalledToolsForHome lists the same preset ids, also counting a
// reet-managed copy under home that is not on PATH. A managed installation is
// launchable even when the system has no copy.
func InstalledToolsForHome(home string, lookPath func(string) (string, error), v2 ...bool) []string {
	return installedTools(home, lookPath, v2...)
}

func installedTools(home string, lookPath func(string) (string, error), v2 ...bool) []string {
	extended := len(v2) > 0 && v2[0]
	out := []string{}
	for id, p := range launchPresets {
		if !extended && !terminalproto.ValidTool(id) {
			continue
		}
		if _, ok := resolveBinary(p, lookPath); ok {
			out = append(out, id)
			continue
		}
		if home != "" {
			if _, found, err := agentsoftware.ManagedBinary(home, id); err == nil && found {
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return out
}
