//go:build linux || darwin

package acpagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCodexUsesOnlyItsOwnLoginFolder(t *testing.T) {
	for _, tc := range []struct{ name, override, want string }{
		{"default", "", "/person/.codex"},
		{"custom", "/person/custom-codex", "/person/custom-codex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := []string{"HOME=/person", "CODEX_HOME=" + tc.override, "PATH=/bin", "XDG_CONFIG_HOME=/person/.config", "XDG_DATA_HOME=/person/.local/share", "OPENAI_API_KEY=private", "GH_TOKEN=private", "SSH_AUTH_SOCK=/person/ssh"}
			for name, env := range map[string][]string{
				"probe": minimalEnvironment(CodexCandidate, "/reet/private", base),
				"agent": agentEnvironment(CodexCandidate, "/reet/private", base, LaunchEnv{}),
			} {
				joined := "\n" + strings.Join(env, "\n") + "\n"
				for _, want := range []string{"HOME=/reet/private", "CODEX_HOME=" + tc.want, "PATH=/bin"} {
					if !strings.Contains(joined, "\n"+want+"\n") {
						t.Errorf("%s missing %s: %s", name, want, joined)
					}
				}
				for _, bad := range []string{"HOME=/person", "XDG_CONFIG_HOME=", "XDG_DATA_HOME=", "OPENAI_API_KEY=", "GH_TOKEN=", "SSH_AUTH_SOCK="} {
					if strings.Contains(joined, "\n"+bad) {
						t.Errorf("%s inherited %s", name, bad)
					}
				}
			}
			// The same folder must not leak into another agent's environment.
			if strings.Contains(strings.Join(agentEnvironment(ClaudeCandidate, "/reet/private", base, LaunchEnv{}), "\n"), "CODEX_HOME=") {
				t.Fatal("Codex login leaked to Claude")
			}
		})
	}
}

// codexFolderHome is a throwaway HOME that has a Codex folder, as a machine that has used Codex does; what is in the folder is the test's business.
func codexFolderHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	return "HOME=" + home
}

func TestCodexStartUsesExistingLoginWithoutAuthenticating(t *testing.T) {
	opts, got := options(t, "codex-login", "2.13.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.Mode() != "read-only" {
		t.Fatalf("mode %q", session.Mode())
	}
	got.mu.Lock()
	defer got.mu.Unlock()
	found := false
	for _, e := range got.all {
		if strings.Contains(e.Text, "private@example.test") {
			t.Fatal("email escaped")
		}
		if e.Kind == "notice" && e.Text == "Codex sign-in: ChatGPT Pro" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no login notice: %+v", got.all)
	}
}

func TestCodexMissingLoginHasActionableStartError(t *testing.T) {
	for _, scenario := range []string{"codex-auth-required", "codex-other-error", "other-auth-required"} {
		version := "2.13.0"
		if scenario == "other-auth-required" {
			version = testVersion
		}
		opts, _ := options(t, scenario, version)
		if strings.HasPrefix(scenario, "codex-") {
			opts.Agent = CodexCandidate
		}
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
			t.Fatal(err)
		}
		opts.BaseEnv = append(opts.BaseEnv, "HOME="+home)
		session, err := Start(context.Background(), opts)
		if session != nil {
			session.Close()
			t.Fatal("failed start returned a chat")
		}
		if err == nil {
			t.Fatal("missing startup error")
		}
		actionable := err.Error() == "Sign in to Codex on that machine first."
		if actionable != (scenario == "codex-auth-required") {
			t.Fatalf("%s: %v", scenario, err)
		}
	}
}

func TestCodexAuthNoticeDiscardsPrivateAndMalformedFields(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"authStatus":{"kind":"none","label":"Not logged in","account":{"email":"private@example.test"}}}`, "Codex sign-in: Not logged in"},
		{`{"authStatus":{"kind":"api_key","label":"OpenAI API key","account":{"email":"private@example.test"}}}`, "Codex sign-in: OpenAI API key"},
		{`{"authStatus":{"kind":"account","label":"ChatGPT Pro","account":{"email":"private@example.test"}}}`, "Codex sign-in: ChatGPT Pro"},
		{`{"authStatus":{"kind":"account","label":"private@example.test"}}`, ""},
		{`{"authStatus":{"kind":"account","label":"bad\nlabel"}}`, ""},
		{`{"authStatus":{"label":"missing kind"}}`, ""},
		{`{"authStatus":{"kind":"account","label":42}}`, ""},
		{`{"authStatus":{"kind":"unknown","label":"unknown"}}`, ""},
		{`{"authStatus":{"kind":"account","label":"` + strings.Repeat("x", 257) + `"}}`, ""},
	} {
		opts, got := options(t, "", "2.13.0")
		opts.Agent = CodexCandidate
		s := &Session{opts: opts}
		s.handle(rpcMessage{Method: "_auth/status_update", Params: json.RawMessage(tc.raw)})
		got.mu.Lock()
		events := append([]Event(nil), got.all...)
		got.mu.Unlock()
		if tc.want == "" {
			if len(events) != 0 {
				t.Fatalf("unexpected event: %+v", events)
			}
			continue
		}
		if len(events) != 1 || events[0].Kind != "notice" || events[0].Text != tc.want {
			t.Fatalf("got %+v want %s", events, tc.want)
		}
	}
}

func TestCodexRefusesInvalidLoginPathsBeforeLaunch(t *testing.T) {
	for _, base := range [][]string{
		{"HOME=/person", "CODEX_HOME=relative"},
		{"HOME=/person", "CODEX_HOME=/bad\npath"},
		{"HOME=relative"},
		nil,
	} {
		opts, _ := options(t, "codex-login", "2.13.0")
		opts.Agent = CodexCandidate
		opts.BaseEnv = base
		session, err := Start(context.Background(), opts)
		if session != nil {
			session.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "absolute CODEX_HOME") {
			t.Fatalf("bad path was not refused: %v", err)
		}
	}
}

func TestOtherAgentsIgnoreCodexAuthNotifications(t *testing.T) {
	opts, got := options(t, "", testVersion)
	s := &Session{opts: opts}
	s.handle(rpcMessage{Method: "_auth/status_update", Params: json.RawMessage(`{"authStatus":{"kind":"account","label":"ChatGPT Pro"}}`)})
	if len(got.all) != 0 {
		t.Fatalf("non-Codex notice: %+v", got.all)
	}
}

// Someone who has never used Codex has no ~/.codex, and codex refuses to start when CODEX_HOME names a folder that is not there. That is a
// missing sign-in, so the person is told to sign in, and the adapter is not started to find it out.
func TestCodexWithNoLoginFolderAsksForSignIn(t *testing.T) {
	for _, scenario := range []string{"codex-login", "codex-other-error"} {
		opts, _ := options(t, scenario, "2.13.0")
		opts.Agent = CodexCandidate
		opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir())
		session, err := Start(context.Background(), opts)
		if session != nil {
			session.Close()
			t.Fatalf("%s: started a chat with no Codex folder", scenario)
		}
		if !errors.Is(err, ErrCodexLogin) {
			t.Fatalf("%s: no Codex folder: %v", scenario, err)
		}
	}
	// An explicit CODEX_HOME that is not there is the same.
	opts, _ := options(t, "codex-login", "2.13.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir(), "CODEX_HOME="+filepath.Join(t.TempDir(), "missing"))
	if session, err := Start(context.Background(), opts); !errors.Is(err, ErrCodexLogin) {
		if session != nil {
			session.Close()
		}
		t.Fatalf("a CODEX_HOME that does not exist: %v", err)
	}
}

// Codex answers a conversation it never stored with a generic internal error that names the missing thread. That is the missing
// stored conversation; an internal error that names anything else is not.
func TestCodexUnstoredLoadIsTheMissingConversation(t *testing.T) {
	for scenario, want := range map[string]bool{"codex-no-store": true, "codex-load-error": false} {
		opts, _ := options(t, scenario, "2.13.0")
		opts.Agent = CodexCandidate
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
			t.Fatal(err)
		}
		opts.BaseEnv = append(opts.BaseEnv, "HOME="+home)
		opts.Resume = "6f1c2c3a-0b4d-4f6e-8a2b-9d3e5f7a1b2c"
		session, err := Start(context.Background(), opts)
		if session != nil {
			session.Close()
			t.Fatalf("%s: opened a conversation", scenario)
		}
		if errors.Is(err, ErrNoStoredConversation) != want {
			t.Fatalf("%s: stored-conversation refusal=%v, want %v (%v)", scenario, errors.Is(err, ErrNoStoredConversation), want, err)
		}
	}
}

// A stored Codex conversation reopens under its own id, and the chat still starts in read-only: the adapter loads it in its default
// mode, which asks less, so the profile switches it and confirms the switch before the chat is offered.
func TestCodexLoadsAStoredConversationInReadOnly(t *testing.T) {
	opts, _ := options(t, "codex-load", "2.13.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
	opts.Resume = "6f1c2c3a-0b4d-4f6e-8a2b-9d3e5f7a1b2c"
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.SessionID() != opts.Resume || session.Mode() != "read-only" {
		t.Fatalf("reopened %q in mode %q", session.SessionID(), session.Mode())
	}
}

// 1.13.1 and 2.6.0 answer a session they have no record of with a -32603 naming the thread (measured), and the Claude Code adapter with
// -32002 "Resource not found" (probe report, "Claude parity probes"; Cline does the same, docs/research/cline-acp-probe.md). The codex-acp
// 2.13.0 source also has -32002 "Session not found: <id>" (read, not run). All of them are the missing stored conversation, which is
// refused as such so the person is told to start a new chat. An error that only looks like one is not.
func TestCodexRefusesAsUnstoredOnSessionNotFound(t *testing.T) {
	opts, _ := options(t, "codex-session-not-found", "2.13.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
	opts.Resume = "6f1c2c3a-0b4d-4f6e-8a2b-9d3e5f7a1b2c"
	session, err := Start(context.Background(), opts)
	if session != nil {
		session.Close()
		t.Fatal("opened a conversation the adapter does not have")
	}
	if !errors.Is(err, ErrNoStoredConversation) {
		t.Fatalf("Session not found was read as %v, want the missing stored conversation", err)
	}
	for name, tc := range map[string]struct {
		err  rpcError
		want bool
	}{
		"session not found":             {rpcError{Code: -32002, Message: "Session not found: 6f1c"}, true},
		"resource not found":            {rpcError{Code: -32002, Message: "Resource not found: 6f1c"}, true},
		"no rollout":                    {rpcError{Code: -32603, Message: "Internal error", Data: json.RawMessage(`{"details":"no rollout found for thread id 6f1c"}`)}, true},
		"another -32002":                {rpcError{Code: -32002, Message: "Another Codex client holds this thread"}, false},
		"session not found, wrong code": {rpcError{Code: -32603, Message: "Session not found: 6f1c"}, false},
		"internal error elsewhere":      {rpcError{Code: -32603, Message: "Internal error", Data: json.RawMessage(`{"details":"database is locked"}`)}, false},
	} {
		if got := noStoredConversation(&tc.err); got != tc.want {
			t.Errorf("%s: noStoredConversation=%v, want %v", name, got, tc.want)
		}
	}
}

// codex-acp 2.x moved the mode ids: "read-only" became a real read-only sandbox and the 1.x behaviour is "workspace-write". A chat opens
// in "read-only" (the mode that asks the most), and a person may move it to the other two. "agent-full-access" never asks and is never
// offered. The descriptor lists the modes with the start mode first, because the controller opens a chat in the first one.
func TestCodexOffersWorkspaceWriteAsAChoice(t *testing.T) {
	want := []string{"read-only", "workspace-write", "agent"}
	if !slices.Equal(CodexCandidate.ChoosableModes, want) {
		t.Fatalf("choosable modes %v, want %v", CodexCandidate.ChoosableModes, want)
	}
	if CodexCandidate.StartMode != "read-only" || CodexCandidate.RequireMode != "read-only" {
		t.Fatalf("a chat must open in read-only: start %q, require %q", CodexCandidate.StartMode, CodexCandidate.RequireMode)
	}
	got := Describe("codex", true, "2.13.0")
	if got.State != "available" || !got.Valid() || !slices.Equal(got.Modes, want) {
		t.Fatalf("descriptor %+v", got)
	}
	if slices.Contains(got.Modes, "agent-full-access") {
		t.Fatal("agent-full-access was offered")
	}
}

// The adapter's 1.x line answers a steer that finds no running turn by starting one, and counts only a turn's last model request, so the
// floor is the first 2.x that reet probed. A refusal says which adapter and how to update it, because "Codex 2.6.0 is required" alone
// reads like the Codex CLI.
func TestCodexRefusesAnAdapterBelowTwoSix(t *testing.T) {
	for _, version := range []string{"1.13.1", "2.5.9"} {
		opts, _ := options(t, "codex-login", version)
		opts.Agent = CodexCandidate
		opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
		session, err := Start(context.Background(), opts)
		if session != nil {
			session.Close()
			t.Fatalf("%s: started a chat", version)
		}
		var refusal *VersionError
		if !errors.Is(err, ErrVersion) || !errors.As(err, &refusal) || refusal.Found != version || refusal.Required != "2.6.0" {
			t.Fatalf("%s: %v", version, err)
		}
		for _, want := range []string{"codex-acp", "npm install --global @agentclientprotocol/codex-acp@2.13.0"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: the refusal %q does not say %q", version, err, want)
			}
		}
		if old := Describe("codex", true, version); old.State != "incompatible" || !old.Valid() {
			t.Fatalf("%s: descriptor %+v", version, old)
		}
	}
	opts, _ := options(t, "codex-login", "2.6.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("2.6.0 is the floor and must start: %v", err)
	}
	session.Close()
	// Another agent's refusal does not carry Codex's command.
	var other *VersionError
	if err := checkVersion(Cline, "0.0.1"); !errors.As(err, &other) || strings.Contains(err.Error(), "codex-acp") {
		t.Fatalf("Cline's refusal: %v", err)
	}
}

// keyLoginEnv is the environment of a Codex chat on a VM that was handed a key: no Codex folder, a runtime folder, and the key, which the
// spec allows because it was handed.
func keyLoginEnv(t *testing.T, memory bool) (Spec, []string, string) {
	t.Helper()
	was := inMemory
	inMemory = func(string) bool { return memory }
	t.Cleanup(func() { inMemory = was })
	spec, runtime := CodexCandidate, t.TempDir()
	spec.EnvAllowlist = []string{"OPENAI_API_KEY"}
	return spec, []string{"HOME=" + t.TempDir(), "XDG_RUNTIME_DIR=" + runtime, "OPENAI_API_KEY=made-up"}, filepath.Join(runtime, "reet-codex")
}

// Codex takes a key only when its adapter is told to sign in with it, and then keeps the key in its login folder. A handed key is never
// written to the VM's disk, so the chat is given a login folder in memory and the adapter the request to sign in.
func TestCodexHandedAKeySignsInFromAFolderInMemory(t *testing.T) {
	spec, env, folder := keyLoginEnv(t, true)
	got, base := WithKeyLogin(spec, env)
	if info, err := os.Stat(folder); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("login folder %v %v", info, err)
	}
	child := "\n" + strings.Join(agentEnvironment(got, "/reet/private", base, LaunchEnv{}), "\n") + "\n"
	for _, want := range []string{"CODEX_HOME=" + folder, `DEFAULT_AUTH_REQUEST={"methodId":"api-key"}`, "OPENAI_API_KEY=made-up"} {
		if !strings.Contains(child, "\n"+want+"\n") {
			t.Errorf("the adapter is not given %s: %s", want, child)
		}
	}
	if len(CodexCandidate.EnvAllowlist) != 0 || len(spec.EnvAllowlist) != 1 {
		t.Fatalf("the shared lists grew: %q %q", CodexCandidate.EnvAllowlist, spec.EnvAllowlist)
	}
	// The chat starts, with no ~/.codex on the machine.
	opts, _ := options(t, "codex-login", "2.13.0")
	opts.Agent, opts.BaseEnv = got, append(opts.BaseEnv, base...)
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("a chat with a handed key and no Codex folder: %v", err)
	}
	session.Close()
	// A second chat finds the folder already there.
	if _, again := WithKeyLogin(spec, env); !slices.Equal(again, base) {
		t.Fatalf("a second chat: %q", again)
	}
}

// Without a handed key, a folder in memory or Codex itself, nothing changes: the person is still told to sign in.
func TestCodexKeyLoginNeedsAHandedKeyAndMemory(t *testing.T) {
	for name, change := range map[string]func(spec *Spec, env *[]string){
		"the key is the machine's own, not handed": func(spec *Spec, _ *[]string) { spec.EnvAllowlist = nil },
		"the key is empty":                         func(_ *Spec, env *[]string) { (*env)[2] = "OPENAI_API_KEY=" },
		"no runtime folder":                        func(_ *Spec, env *[]string) { (*env)[1] = "XDG_RUNTIME_DIR=" },
		"another agent":                            func(spec *Spec, _ *[]string) { spec.Key = "claude" },
	} {
		spec, env, folder := keyLoginEnv(t, true)
		change(&spec, &env)
		got, base := WithKeyLogin(spec, env)
		if _, err := os.Stat(folder); err == nil || !slices.Equal(base, env) || !slices.Equal(got.EnvAllowlist, spec.EnvAllowlist) {
			t.Errorf("%s: changed to %q, allowed %q, folder %v", name, base, got.EnvAllowlist, err)
		}
	}
	// A runtime folder on a disk would keep the key there.
	spec, env, folder := keyLoginEnv(t, false)
	got, base := WithKeyLogin(spec, env)
	if _, err := os.Stat(folder); err == nil || !slices.Equal(base, env) {
		t.Fatalf("a runtime folder on disk: %q %v", base, err)
	}
	opts, _ := options(t, "codex-login", "2.13.0")
	opts.Agent, opts.BaseEnv = got, append(opts.BaseEnv, base...)
	if session, err := Start(context.Background(), opts); !errors.Is(err, ErrCodexLogin) {
		if session != nil {
			session.Close()
		}
		t.Fatalf("with nowhere in memory: %v", err)
	}
}
