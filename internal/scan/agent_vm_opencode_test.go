package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const ollamaKey = "0123456789abcdef0123456789abcdef.machinesOwnOllamaKey"

// withOpenCode makes this machine's OpenCode signed in to Ollama Cloud, knowing models.
func withOpenCode(t *testing.T, models string) {
	t.Helper()
	vmOpenCodeKey = func(p agentaccounts.OpenCodeProvider) string { // vmMachine puts it back
		if p.Key == "OLLAMA_API_KEY" {
			return ollamaKey
		}
		return ""
	}
	path := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(path, []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	vmOpenCodeModels = func() string { return path }
}

func TestSettingAnOpenCodeKeyOffersTheOneThisMachineUses(t *testing.T) {
	config, _ := vmMachine(t)
	atTerminal(t, "")
	withOpenCode(t, "{}")
	typed(t, "yes\n")
	out := vmOK(t, config, "signin", "set", "OLLAMA_API_KEY")
	if !strings.Contains(out, "This machine's OpenCode is signed in to Ollama Cloud. Hand each VM its key?") || strings.Contains(out, ollamaKey) {
		t.Fatal("it was not offered, or the key was shown")
	}
	if vmSettingsOf(t, config).SignIns["OLLAMA_API_KEY"] != ollamaKey {
		t.Fatal("this machine's key was not kept")
	}
}

func TestSetupHandsTheKeysThisMachinesOpenCodeUses(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	atATerminal(t)
	atTerminal(t, "")
	withOpenCode(t, "{}")
	vmMachineAgents = func() []string { return []string{"opencode"} }
	typed(t, "yes\n")
	// On, build the template, no Anthropic key, no GitHub token, yes to Ollama's, no fence.
	out, err := vmSetupRun(t, config, "yes\nyes\nno\nno\nyes\nno\n")
	if err != nil || !strings.Contains(out, "Hand each VM an API key for Ollama Cloud, so OpenCode chats are signed in to it?") {
		t.Fatalf("set-up: %v\n%s", err, out)
	}
	if vmSettingsOf(t, config).SignIns["OLLAMA_API_KEY"] != ollamaKey {
		t.Fatalf("the key was not kept:\n%s", out)
	}
	const lacks = "OpenCode in a VM is not signed in to Ollama Cloud, which this machine's is. reet agent vm signin set OLLAMA_API_KEY hands it the key."
	if strings.Contains(out, lacks) {
		t.Fatal("a key that is handed was said to be missing")
	}
	vmOK(t, config, "signin", "remove", "OLLAMA_API_KEY")
	if out := vmOK(t, config, "status"); !strings.Contains(out, lacks) {
		t.Fatalf("status did not say what is missing:\n%s", out)
	}
}

// A model this machine's OpenCode knows and the VM's was built without reaches the VM with its thinking levels, and
// without "experimental", which stops OpenCode when it is an object. What the VM's own settings say of a model stays.
func TestAVMsOpenCodeIsGivenTheModelsThisMachinesKnows(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	withOpenCode(t, `{"ollama-cloud":{"models":{"flash:1214":{"id":"flash:1214","description":"long","release_date":"2026-12-14","experimental":{"modes":{"fast":{}}},"reasoning_options":[{"type":"effort","values":["low","high"]}]}}},
		"groq":{"models":{"other":{"id":"other"}}}}`)
	typed(t, ollamaKey+"\n")
	vmOK(t, config, "signin", "set", "OLLAMA_API_KEY")
	var handed map[string]string
	vmServe = func(_ context.Context, _ *vmhost.Host, _ string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		handed = values
		return vmhost.Served{}, nil
	}
	vmOK(t, config, "start", "a")

	root, _ := fencedGuest(t)
	settings := filepath.Join(root, vmOpenCodeSettings)
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"theme":"kept","provider":{"ollama-cloud":{"options":{"kept":true},"models":{"flash:1214":{"release_date":"mine"},"own":{"name":"Own"}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	to, enrolled := filepath.Join(dir, "signins.json"), filepath.Join(dir, "agent.json")
	if err := os.WriteFile(enrolled, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	port, served := enrollingHost(t, handed, nil)
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", to, "--for", me.Username, "--enrolment", enrolled}, io.Discard, "test"); err != nil {
		t.Fatal(err)
	}
	served()
	got, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"provider":{"ollama-cloud":{"models":{"flash:1214":{"id":"flash:1214","reasoning_options":[{"type":"effort","values":["low","high"]}],"release_date":"mine"},"own":{"name":"Own"}},"options":{"kept":true}}},"theme":"kept"}`
	if string(got) != want {
		t.Fatalf("OpenCode's settings:\n%s\nwant:\n%s", got, want)
	}
	if b, err := os.ReadFile(to); err != nil || strings.Contains(string(b), vmModelsPrefix) {
		t.Fatalf("sessions are handed the models too, or nothing: %v", err)
	}
}

func TestAListTooLongForAVMKeepsItsNewestModels(t *testing.T) {
	models := map[string]map[string]any{}
	for i := range 600 {
		models[fmt.Sprintf("m%03d", i)] = map[string]any{"release_date": fmt.Sprintf("%04d-01-01", 1400+i), "name": fmt.Sprintf("%x", i*7919*7919*7919)}
	}
	packed := packModels("p", models)
	if len(packed) == 0 || len(packed) > 8192 {
		t.Fatalf("%d bytes", len(packed))
	}
	root, _ := fencedGuest(t)
	if err := vmGuestModels(map[string]string{vmModelsPrefix + "P": packed}); err != nil {
		t.Fatal(err)
	}
	var got struct{ Provider map[string]openCodeModels }
	b, _ := os.ReadFile(filepath.Join(root, vmOpenCodeSettings))
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	kept := got.Provider["p"].Models
	if kept["m599"] == nil || kept["m000"] != nil || len(kept) < 100 {
		t.Fatalf("kept %d models, newest %v", len(kept), kept["m599"] != nil)
	}
}
