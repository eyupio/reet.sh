package terminalhost

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("%s has mode %v", path, info.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func writeJSON(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestASubscriptionSignInIsGivenToClaudeCodeAsItsCredentialsFile(t *testing.T) {
	asVM(t)
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"sk-ant-oat01-stand-in","REET_CLAUDE_SCOPES":"user:inference user:profile","REET_CLAUDE_PLAN":"max"}`, 0o600)
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude.json"), `{"theme":"dark","primaryApiKey":"sk-ant-api03-old"}`)
	writeJSON(t, filepath.Join(home, ".claude", ".credentials.json"), `{"other":1}`)
	PrepareClaude(home, "/work/app")

	creds := readJSON(t, filepath.Join(home, ".claude", ".credentials.json"))
	oauth, _ := creds["claudeAiOauth"].(map[string]any)
	if oauth["accessToken"] != "sk-ant-oat01-stand-in" || oauth["expiresAt"] != float64(claudeNever) || oauth["subscriptionType"] != "max" || creds["other"] != float64(1) {
		t.Fatalf("credentials %v", creds)
	}
	if scopes, _ := oauth["scopes"].([]any); !slices.Equal(scopes, []any{"user:inference", "user:profile"}) {
		t.Fatalf("scopes %v", oauth["scopes"])
	}
	if refresh, _ := oauth["refreshToken"].(string); refresh == "" || strings.HasPrefix(refresh, "sk-ant-") {
		t.Fatalf("refresh token %q: Claude Code needs one there, and it must never be a real one", refresh)
	}
	state := readJSON(t, filepath.Join(home, ".claude.json"))
	project, _ := state["projects"].(map[string]any)["/work/app"].(map[string]any)
	if _, has := state["primaryApiKey"]; has || state["theme"] != "dark" || state["hasCompletedOnboarding"] != true || project["hasTrustDialogAccepted"] != true {
		t.Fatalf("state %v", state)
	}
}

func TestASubscriptionTokenWithNoScopesIsForInference(t *testing.T) {
	asVM(t)
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"sk-ant-oat01-stand-in"}`, 0o600)
	home := t.TempDir()
	PrepareClaude(home, "")
	oauth, _ := readJSON(t, filepath.Join(home, ".claude", ".credentials.json"))["claudeAiOauth"].(map[string]any)
	if scopes, _ := oauth["scopes"].([]any); !slices.Equal(scopes, []any{"user:inference"}) {
		t.Fatalf("scopes %v", oauth["scopes"])
	}
	if _, has := oauth["subscriptionType"]; has {
		t.Fatalf("a plan nobody knows was written: %v", oauth)
	}
}

func TestAnAPIKeyIsGivenToClaudeCodeAsItsPrimaryKey(t *testing.T) {
	asVM(t)
	handed(t, `{"ANTHROPIC_API_KEY":"sk-ant-api03-stand-in"}`, 0o600)
	home := t.TempDir()
	writeJSON(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"x"},"other":1}`)
	PrepareClaude(home, "/w")
	if state := readJSON(t, filepath.Join(home, ".claude.json")); state["primaryApiKey"] != "sk-ant-api03-stand-in" || state["hasCompletedOnboarding"] != true {
		t.Fatalf("state %v", state)
	}
	if creds := readJSON(t, filepath.Join(home, ".claude", ".credentials.json")); creds["claudeAiOauth"] != nil || creds["other"] != float64(1) {
		t.Fatalf("credentials %v", creds)
	}
}

func TestClaudeCodeIsLeftAloneOffAVMOrWhenHandedNoSignIn(t *testing.T) {
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"sk-ant-oat01-stand-in"}`, 0o600)
	home := t.TempDir()
	PrepareClaude(home, "/w") // not a VM
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("wrote %v on an ordinary machine", entries)
	}
	asVM(t)
	handed(t, `{"GH_TOKEN":"g"}`, 0o600)
	writeJSON(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"signed-in-in-the-vm"}}`)
	PrepareClaude(home, "/w")
	if oauth, _ := readJSON(t, filepath.Join(home, ".claude", ".credentials.json"))["claudeAiOauth"].(map[string]any); oauth["accessToken"] != "signed-in-in-the-vm" {
		t.Fatalf("a sign-in made in the VM was replaced: %v", oauth)
	}
}

func TestHandedEnvNeverHandsTheSubscriptionToken(t *testing.T) {
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"t","GH_TOKEN":"g"}`, 0o600)
	if got := HandedEnv(nil); slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, "CLAUDE_CODE_OAUTH_TOKEN=") }) {
		t.Fatalf("handed %q", got)
	}
}

func TestClaudeStartedThroughReetReadsItsKeyFromItsOwnFile(t *testing.T) {
	file := handed(t, `{"ANTHROPIC_API_KEY":"a"}`, 0o600)
	claude := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(claude, []byte("#!/bin/sh\nprintf '[%s]' \"$ANTHROPIC_API_KEY\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := sessionEnv(t, file, "--", claude); err != nil || out != "[]" {
		t.Fatalf("claude was given the key as a variable: %q, %v", out, err)
	}
}

// Claude Code reads both files from the folder CLAUDE_CONFIG_DIR names, resolved where it starts.
func TestClaudeCodesOwnConfigFolderIsWhereItsSignInGoes(t *testing.T) {
	asVM(t)
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"sk-ant-oat01-stand-in"}`, 0o600)
	for _, c := range []struct{ name, value, dir string }{
		{"absolute", filepath.Join(t.TempDir(), "claude-work"), ""},
		{"relative to the session's folder", "claude-work", t.TempDir()},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CONFIG_DIR", c.value)
			home := t.TempDir()
			PrepareClaude(home, c.dir)
			folder := c.value
			if !filepath.IsAbs(folder) {
				folder = filepath.Join(c.dir, folder)
			}
			oauth, _ := readJSON(t, filepath.Join(folder, ".credentials.json"))["claudeAiOauth"].(map[string]any)
			if oauth["accessToken"] != "sk-ant-oat01-stand-in" || readJSON(t, filepath.Join(folder, ".claude.json"))["hasCompletedOnboarding"] != true {
				t.Fatalf("credentials %v", oauth)
			}
			if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
				t.Fatal("wrote beside the home's default folder too")
			}
		})
	}
}

// A kept VM started after its sign-in was removed from the host must not go on with it: what reet wrote goes, and a
// sign-in the person made in the VM stays.
func TestASignInNoLongerHandedIsTakenOutOfTheVM(t *testing.T) {
	asVM(t)
	home := t.TempDir()
	state, creds := filepath.Join(home, ".claude.json"), filepath.Join(home, ".claude", ".credentials.json")
	handed(t, `{"ANTHROPIC_API_KEY":"sk-ant-api03-real"}`, 0o600)
	PrepareClaude(home, "/w")
	handed(t, `{"GH_TOKEN":"g"}`, 0o600)
	PrepareClaude(home, "/w")
	if doc := readJSON(t, state); doc["primaryApiKey"] != nil || doc["hasCompletedOnboarding"] != true {
		t.Fatalf("the removed key is still there: %v", doc)
	}
	writeJSON(t, state, `{"primaryApiKey":"sk-ant-api03-mine"}`)
	PrepareClaude(home, "/w")
	if doc := readJSON(t, state); doc["primaryApiKey"] != "sk-ant-api03-mine" {
		t.Fatalf("a key given in the VM was taken: %v", doc)
	}
	handed(t, `{"CLAUDE_CODE_OAUTH_TOKEN":"sk-ant-oat01-stand-in"}`, 0o600)
	PrepareClaude(home, "/w")
	handed(t, `{"GH_TOKEN":"g"}`, 0o600)
	PrepareClaude(home, "/w")
	if doc := readJSON(t, creds); doc["claudeAiOauth"] != nil {
		t.Fatalf("the removed subscription is still there: %v", doc)
	}
}

// A session started with YOLO in a VM has had its yes in reet: Claude Code does not ask for another. One started
// without it still would, and so does an ordinary machine.
func TestAYoloSessionInAVMAcceptsClaudeCodesOwnWarning(t *testing.T) {
	const accepted = "skipDangerousModePermissionPrompt"
	claude := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(claude, []byte("#!/bin/sh\ncat \"$CLAUDE_CONFIG_DIR/settings.json\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(port, folder string, args ...string) string {
		cmd := exec.Command(os.Args[0], append([]string{SessionEnvCommand, "--", claude}, args...)...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "CLAUDE_CONFIG_DIR=" + folder, "REET_TEST_VMPORT=" + port}
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	asVM(t)
	vm, folder, yolo := vmGuestPort, t.TempDir(), launchPresets["claude"].yoloArgs
	writeJSON(t, filepath.Join(folder, "settings.json"), `{"theme":"dark"}`)
	if out := run(vm, folder, "--model", "m"); strings.Contains(out, accepted) {
		t.Fatalf("without YOLO: %s", out)
	}
	if out := run("", folder, yolo...); strings.Contains(out, accepted) {
		t.Fatalf("on an ordinary machine: %s", out)
	}
	run(vm, folder, yolo...)
	if doc := readJSON(t, filepath.Join(folder, "settings.json")); doc[accepted] != true || doc["theme"] != "dark" {
		t.Fatalf("settings %v", doc)
	}
}
