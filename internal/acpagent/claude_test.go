//go:build linux || darwin

package acpagent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Claude creates a session without a login and answers "Authentication required"
// at the first prompt (measured with claude-agent-acp 0.99.1, 4 November 2026).
// That refusal has to reach the person as the sign-in step, not as a generic
// failure that looks like the agent broke.
func TestClaudeMissingLoginAtTheFirstPromptIsActionable(t *testing.T) {
	opts, got := options(t, "claude-prompt-auth-required", ClaudeCandidate.MinVersion)
	opts.Agent = ClaudeCandidate
	opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir())
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer session.Close()
	if err := session.Prompt(context.Background(), "say hello"); !errors.Is(err, ErrClaudeLogin) {
		t.Fatalf("prompt: %v", err)
	}
	// The browser reads the status event, not the returned error, so the sentence
	// and the reason it stands for have to travel with the event.
	for {
		select {
		case event := <-got.wait:
			if event.Kind != "status" || event.State != "error" {
				continue
			}
			if event.Code != "login" || event.Detail != ErrClaudeLogin.Error() {
				t.Fatalf("login status event: %+v", event)
			}
			return
		case <-time.After(3 * time.Second):
			t.Fatal("no login status event reached the browser")
		}
	}
}

// Codex normally refuses at session/new, but the same refusal can arrive at the
// first prompt; it names Codex wherever it is seen.
func TestCodexMissingLoginAtTheFirstPromptIsActionable(t *testing.T) {
	opts, _ := options(t, "codex-prompt-auth-required", "2.13.0")
	opts.Agent = CodexCandidate
	opts.BaseEnv = append(opts.BaseEnv, codexFolderHome(t))
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer session.Close()
	if err := session.Prompt(context.Background(), "say hello"); !errors.Is(err, ErrCodexLogin) {
		t.Fatalf("prompt: %v", err)
	}
}

// An agent without a reviewed chat login keeps its own words: reet must not
// invent a sign-in instruction for a tool it cannot start a chat with anyway.
func TestOtherAgentLoginRefusalIsNotRewritten(t *testing.T) {
	opts, _ := options(t, "prompt-auth-required", testVersion)
	opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir())
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer session.Close()
	err = session.Prompt(context.Background(), "say hello")
	if err == nil || errors.Is(err, ErrClaudeLogin) || errors.Is(err, ErrCodexLogin) {
		t.Fatalf("prompt: %v", err)
	}
	if !strings.Contains(err.Error(), "Authentication required") {
		t.Fatalf("prompt: %v", err)
	}
}

// claudeOptions is the fake Claude Code adapter with Claude's profile and a home that holds no login.
func claudeOptions(t *testing.T, scenario string) (Options, *events) {
	t.Helper()
	opts, got := options(t, scenario, ClaudeCandidate.MinVersion)
	opts.Agent = ClaudeCandidate
	opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir())
	return opts, got
}

// session/load reopens the stored conversation under the same reet session id, which is what an in-place reconnect
// asks for. The adapter's replay is dropped: the controller keeps its own transcript.
func TestClaudeReattachesInPlace(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode")
	opts.Resume = "5d0a3b57-7c2e-4f58-9d1b-3b8a2c1e9f40"
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.SessionID() != opts.Resume || session.Mode() != "default" {
		t.Fatalf("reattached %q in mode %q", session.SessionID(), session.Mode())
	}
}

// A conversation the adapter never stored cannot be loaded: the refusal names that case, not a generic start failure.
func TestClaudeReattachWithoutAStoredConversationIsRefused(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-no-store")
	opts.Resume = "5d0a3b57-7c2e-4f58-9d1b-3b8a2c1e9f40"
	if session, err := Start(context.Background(), opts); !errors.Is(err, ErrNoStoredConversation) {
		if session != nil {
			session.Close()
		}
		t.Fatalf("no stored conversation: %v", err)
	}
}

// A launch naming only a thinking level applies it and reads it back before any prompt.
func TestClaudeStartsWithAConfirmedEffort(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode")
	opts.Effort = "high"
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if got := settingOf(t, session.Controls(), "thought_level").Current; got != "high" {
		t.Fatalf("effort after the launch: %q", got)
	}
}

// An adapter that answers with the old value has not applied the level: the chat refuses to start rather than claim it.
func TestClaudeRefusesAnEffortTheAdapterDoesNotConfirm(t *testing.T) {
	for _, model := range []string{"", "sonnet"} {
		t.Run("model="+model, func(t *testing.T) {
			opts, got := claudeOptions(t, "claudecode-effort-stuck")
			opts.Model, opts.Effort = model, "high"
			session, err := Start(context.Background(), opts)
			if err == nil {
				session.Close()
				t.Fatal("a chat started on a thinking level the adapter did not confirm")
			}
			if !errors.Is(err, ErrControl) {
				t.Fatalf("start: %v", err)
			}
			got.mu.Lock()
			defer got.mu.Unlock()
			for _, event := range got.all {
				if event.Kind == "status" && event.State == "idle" {
					t.Fatalf("a chat whose thinking level was refused announced itself idle: %+v", event)
				}
			}
		})
	}
}

// A chosen model is applied by switching to it and reading the switch back, with the level applied afterwards.
func TestClaudeStartsOnAChosenModelAndEffort(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode")
	opts.Model, opts.Effort = "sonnet", "medium"
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("a chosen model: %v", err)
	}
	defer session.Close()
	if session.Model() != "sonnet" {
		t.Fatalf("model %q", session.Model())
	}
	if got := settingOf(t, session.Controls(), "thought_level").Current; got != "medium" {
		t.Fatalf("effort %q", got)
	}
}

// Which options exist depends on the model: if the chosen model does not offer a thinking level, the launch is refused.
func TestClaudeRefusesAnEffortTheChosenModelDoesNotOffer(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-effort-dropped")
	opts.Model, opts.Effort = "sonnet", "high"
	session, err := Start(context.Background(), opts)
	if err == nil {
		session.Close()
		t.Fatal("a chat started on a thinking level its model does not offer")
	}
	if !errors.Is(err, ErrControl) {
		t.Fatalf("start: %v", err)
	}
}

// The adapter advertises image prompts, and an attachment reaches it as an image block. Whether the real model accepts the
// image is not measured here.
func TestClaudePromptCarriesImages(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n")
	opts, got := claudeOptions(t, "claudecode-image")
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if !session.ImagesSupported() {
		t.Fatal("the adapter's image capability was not read")
	}
	if err := session.PromptWithAttachments(context.Background(), "what is wrong?", []Attachment{{MIME: "image/png", Data: png}}); err != nil {
		t.Fatal(err)
	}
	if !got.text("image ok") {
		t.Fatal("the image block did not reach the adapter")
	}
}

// The adapter answers an unknown model by resetting to "default" and saying so. That start fails, and the chat that never
// opened must not announce itself as idle on the way out.
func TestClaudeStartOnAnUnknownModelFailsQuietly(t *testing.T) {
	opts, got := claudeOptions(t, "claudecode-model-reset")
	opts.Model = "ghost"
	session, err := Start(context.Background(), opts)
	if session != nil {
		session.Close()
		t.Fatal("a chat started on a model the adapter reset to its default")
	}
	if !errors.Is(err, ErrModel) || !strings.Contains(err.Error(), "it started on default instead") {
		t.Fatalf("start: %v", err)
	}
	got.mu.Lock()
	defer got.mu.Unlock()
	for _, event := range got.all {
		if event.Kind == "status" && event.State == "idle" {
			t.Fatalf("a chat that never opened announced itself idle: %+v", event)
		}
	}
}

func TestClaudeSwitchesToDefaultWhenTheAdapterStartsInAuto(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-auto")
	session, err := Start(context.Background(), opts)
	if err != nil {
		t.Fatalf("a chat on an adapter that starts in auto: %v", err)
	}
	defer session.Close()
	if session.Mode() != "default" {
		t.Fatalf("mode %q, want default", session.Mode())
	}
}

func TestClaudeRefusedWhenTheSwitchToDefaultIsNotConfirmed(t *testing.T) {
	opts, _ := claudeOptions(t, "claudecode-auto-stuck")
	if _, err := Start(context.Background(), opts); err == nil || !strings.Contains(err.Error(), "did not start in default mode") {
		t.Fatalf("err = %v, want the start-mode refusal", err)
	}
}

// A Claude Code adapter below the floor is refused with the adapter's own name, the minimum and the one command that updates it,
// because "Claude Code 0.99.1 is required" alone reads like the Claude CLI, whose versions are far higher.
func TestClaudeRefusesAnOldAdapterWithItsInstallCommand(t *testing.T) {
	opts, _ := options(t, "claudecode", "0.99.0")
	opts.Agent = ClaudeCandidate
	opts.BaseEnv = append(opts.BaseEnv, "HOME="+t.TempDir())
	session, err := Start(context.Background(), opts)
	if session != nil {
		session.Close()
		t.Fatal("started a chat on an adapter below the floor")
	}
	var refusal *VersionError
	if !errors.As(err, &refusal) || refusal.Found != "0.99.0" || refusal.Required != "0.99.1" {
		t.Fatalf("refusal: %v", err)
	}
	for _, want := range []string{"0.99.1 is required", "claude-agent-acp", "npm install --global @agentclientprotocol/claude-agent-acp@0.99.1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal %q does not say %q", err, want)
		}
	}
}
