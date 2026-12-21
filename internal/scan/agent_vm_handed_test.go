package scan

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/claudesignin"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// takes runs the guest's half of a start for a VM handed values, and gives the file it wrote and what it said.
func takes(t *testing.T, values map[string]string) (file, said string) {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file = filepath.Join(dir, "signins.json")
	enrolled := filepath.Join(dir, "agent.json")
	if err := os.WriteFile(enrolled, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	port, _ := enrollingHost(t, values, nil)
	var out strings.Builder
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", file, "--for", me.Username, "--enrolment", enrolled}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	return file, out.String()
}

// The scopes go with the token all the way: from the host, through the guest's file, to Claude Code's own.
func TestAClaudeSignInsScopesReachClaudeCodeInTheGuest(t *testing.T) {
	file, said := takes(t, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "sk-ant-oat01-stand-in",
		"REET_CLAUDE_SCOPES": "user:inference user:sessions:claude_code", "REET_EGRESS_CA": "x"})
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), "user:sessions:claude_code") || strings.Contains(string(b), "REET_EGRESS_CA") {
		t.Fatalf("the guest's file: %s %v", b, err)
	}
	if said != "REET-VM: sign-ins CLAUDE_CODE_OAUTH_TOKEN\n" {
		t.Fatalf("the guest said %q", said)
	}
	if slices.ContainsFunc(terminalhost.HandedEnv(nil), func(e string) bool { return strings.HasPrefix(e, "REET_") }) {
		t.Fatal("a session is handed reet's own values")
	}
}

func TestAGuestsGitTakesTheHostsIdentityOnlyWhereItHasNone(t *testing.T) {
	old := vmGuestGit
	t.Cleanup(func() { vmGuestGit = old })
	has := map[string]string{"user.email": "set-in-the-vm@example.com"}
	vmGuestGit = func(_ *user.User, args ...string) ([]byte, error) {
		if args[1] == "--get" {
			if has[args[2]] == "" {
				return nil, errors.New("exit status 1")
			}
			return []byte(has[args[2]] + "\n"), nil
		}
		has[args[2]] = args[3]
		return nil, nil
	}
	file, _ := takes(t, map[string]string{"GH_TOKEN": "g", vmGitName: "Ada Example", vmGitEmail: "ada@example.com"})
	if has["user.name"] != "Ada Example" || has["user.email"] != "set-in-the-vm@example.com" {
		t.Fatalf("the guest's git has %v", has)
	}
	if b, _ := os.ReadFile(file); strings.Contains(string(b), "Ada") {
		t.Fatalf("the identity was handed to sessions: %s", b)
	}
}

func TestAStartHandsTheMachinesGitIdentity(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	old, oldServe := vmGitIdentity, vmServe
	t.Cleanup(func() { vmGitIdentity, vmServe = old, oldServe })
	vmGitIdentity = func() (string, string) { return "Ada Example", "" }
	var handed map[string]string
	vmServe = func(_ context.Context, _ *vmhost.Host, _ string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		handed = values
		return vmhost.Served{Asked: true}, nil
	}
	vmOK(t, config, "start", "work")
	if _, has := handed[vmGitEmail]; handed[vmGitName] != "Ada Example" || has {
		t.Fatalf("handed %v", handed)
	}
	if s := vmSettingsOf(t, config); len(s.SignIns) != 0 {
		t.Fatalf("the identity was kept as a sign-in: %v", s.SignIns)
	}
}

func TestStatusSaysWhichClaudeSignInVMsReallyGet(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	vmOK(t, config, "on")
	vmOK(t, config, "fence", "on")
	typed(t, "the-code\n")
	vmOK(t, config, "signin", "claude")
	if names := vmHostReport(config)().SignIns; !slices.Equal(names, []string{"CLAUDE_CODE_OAUTH_TOKEN"}) {
		t.Fatalf("the machine's card lists %v", names)
	}
	l, _ := vmClaudeLogin(config).Load()
	l.Refused = 1
	writeLogin(t, vmClaudeLogin(config), l)
	if err := editAgentConfig(config, func(c *agentConfig) error {
		c.VMs.TemplateAgents, c.TerminalEnabled = []string{"claude"}, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "Claude refused to renew the sign-in") {
		t.Fatalf("status hides a dead sign-in:\n%s", out)
	}
	out := vmOK(t, config, "fence", "off")
	if !strings.Contains(out, vmClaudeUnfenced) {
		t.Fatalf("fence off said %q", out)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "Sign-ins handed to each VM: none\n") || !strings.Contains(out, vmClaudeUnfenced) {
		t.Fatalf("status unfenced:\n%s", out)
	}
	if names := vmHostReport(config)().SignIns; len(names) != 0 {
		t.Fatalf("the machine's card lists %v", names)
	}
}

func writeLogin(t *testing.T, s *claudesignin.Store, l claudesignin.Login) {
	t.Helper()
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSetupRunAgainKeepsAClaudeSignInMadeHere(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	preparing(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare", "--agent", "claude")
	vmOK(t, config, "fence", "on")
	typed(t, "the-code\n")
	vmOK(t, config, "signin", "claude")
	atATerminal(t)
	out, err := vmSetupRun(t, config, "no\nno\nno\n")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "Anthropic API key") || !vmClaudeSignedIn(config) {
		t.Fatalf("set-up asked for another Claude sign-in:\n%s", out)
	}
}

func TestAFencedMachineRefusesAValueThatWouldStopEveryVM(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "fence", "on")
	typed(t, "short\n")
	_, err := vm(t, config, "signin", "set", "OTHER", "--to", "api.example.com")
	if err == nil || !strings.Contains(err.Error(), "--plain") || strings.Contains(err.Error(), "short\n") || len(vmSettingsOf(t, config).SignIns) != 0 {
		t.Fatalf("err %v, kept %v", err, vmSettingsOf(t, config).SignIns)
	}
	typed(t, "short\n")
	vmOK(t, config, "signin", "set", "OTHER", "--plain")
	vmOK(t, config, "fence", "off")
	typed(t, "short\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	if _, err := vm(t, config, "fence", "on"); err == nil || !strings.Contains(err.Error(), "GH_TOKEN") || vmSettingsOf(t, config).Fence {
		t.Fatalf("fenced with a value no VM can start with: %v", err)
	}
}

func TestAFenceWithNoTemplateToRunItSaysSo(t *testing.T) {
	config, h := vmMachine(t)
	preparing(t)
	vmPrepare = func(context.Context, *vmhost.Host, vmhost.PrepareOptions) error {
		return errors.New("the disk is full")
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, config, "fence", "on"); err == nil || !strings.Contains(err.Error(), "the disk is full") || !strings.Contains(err.Error(), "no new VM can start until a template is made") {
		t.Fatalf("err %v", err)
	}
}

func TestRemovingTheClaudeSignInDoesNotSayRunningVMsKeepIt(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	vmOK(t, config, "fence", "on")
	typed(t, "the-code\n")
	vmOK(t, config, "signin", "claude")
	out := vmOK(t, config, "signin", "remove", "CLAUDE_CODE_OAUTH_TOKEN")
	if strings.Contains(out, "keep it until they stop") || !strings.Contains(out, "so is Claude Code in each VM that runs with it") {
		t.Fatalf("said %q", out)
	}
}

func TestAllowSaysWhichVMsItIsFor(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "fence", "on")
	if out := vmOK(t, config, "allow", "add", "Example.org"); out != "VMs started from now on may reach Example.org. Running VMs keep the list they started with.\n" {
		t.Fatalf("add said %q", out)
	}
	if out := vmOK(t, config, "allow", "--project-cap", "5"); !strings.Contains(out, "it changes nothing for now") {
		t.Fatalf("the cap said %q", out)
	}
}

func TestATemplateWithCodexAloneHasAnAgent(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.TerminalEnabled = true; return nil }); err != nil {
		t.Fatal(err)
	}
	out := vmOK(t, config, "prepare", "--agent", "codex")
	if strings.Contains(out, "has no agent that reet installed") || !strings.Contains(out, "Codex chats in a VM are not signed in. reet agent vm signin set OPENAI_API_KEY hands it a key.\n") {
		t.Fatalf("said %q", out)
	}
	vmOK(t, config, "fence", "on")
	typed(t, "sk-proj-hiddenValue0123456789abcdef\n")
	if out := vmOK(t, config, "signin", "set", "OPENAI_API_KEY"); !strings.Contains(out, "OPENAI_API_KEY goes to api.openai.com.\n") {
		t.Fatalf("said %q", out)
	}
}

func TestGhIsAskedForItsOwnSignInNotTheShellsToken(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho \"${GH_TOKEN:-${GITHUB_TOKEN:-the-sign-in}}\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("GH_TOKEN", "from-the-shell")
	t.Setenv("GITHUB_TOKEN", "from-the-shell-too")
	if got := vmGHToken(); got != "the-sign-in" {
		t.Fatalf("got %q", got)
	}
}
