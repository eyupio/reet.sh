package terminalagent

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// A chat agent's environment is cut down to what its kind allows. What a VM
// was handed is added to that, whatever the kind: Codex allows no key at all.
func TestAChatAgentOnAVMIsAllowedWhatItWasHanded(t *testing.T) {
	spec, ok := acpagent.Lookup("claude")
	if !ok {
		t.Fatal("no claude")
	}
	before := slices.Clone(spec.EnvAllowlist)
	env := []string{"PATH=/bin"}
	got, base := withHanded(spec, env, []string{"GH_TOKEN=g", "GIT_CONFIG_COUNT=1"})
	if !slices.Equal(base, []string{"PATH=/bin", "GH_TOKEN=g", "GIT_CONFIG_COUNT=1"}) {
		t.Fatalf("environment %q", base)
	}
	if want := append(slices.Clone(before), "GH_TOKEN", "GIT_CONFIG_COUNT"); !slices.Equal(got.EnvAllowlist, want) {
		t.Fatalf("allowed %q, want %q", got.EnvAllowlist, want)
	}
	// The kind itself is shared by every session: it must not grow.
	if again, _ := acpagent.Lookup("claude"); !slices.Equal(again.EnvAllowlist, before) || !slices.Equal(spec.EnvAllowlist, before) {
		t.Fatalf("the agent's own list changed: %q", again.EnvAllowlist)
	}
	codex, _ := acpagent.Lookup("codex")
	if got, _ := withHanded(codex, nil, []string{"OPENAI_API_KEY=k"}); !slices.Equal(got.EnvAllowlist, []string{"OPENAI_API_KEY"}) {
		t.Fatalf("codex allowed %q", got.EnvAllowlist)
	}
	// An ordinary machine: nothing handed, nothing changed.
	if got, base := withHanded(spec, env, nil); !slices.Equal(got.EnvAllowlist, before) || !slices.Equal(base, env) {
		t.Fatalf("with nothing handed: %q %q", got.EnvAllowlist, base)
	}
}

// A fenced guest's agent has the proxy in its own environment (it restarts itself with it), so HandedEnv no longer
// hands it, and the kind's list kept it out: the adapter went direct, where there is no network device, and no chat
// reached its provider. Its names are let through whether they came handed or were the agent's own.
func TestAChatAgentInAFencedGuestIsAllowedTheProxy(t *testing.T) {
	port := filepath.Join(t.TempDir(), "reet.1")
	if err := os.WriteFile(port, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := vmhost.FencePort
	vmhost.FencePort = port
	t.Cleanup(func() { vmhost.FencePort = old })
	spec, _ := acpagent.Lookup("claude")
	env := append([]string{"PATH=/bin"}, vmhost.FenceEnv...)
	for name, handed := range map[string][]string{"a sign-in handed": {"CLAUDE_CODE_OAUTH_TOKEN=t"}, "nothing handed": nil} {
		got, base := withHanded(spec, env, handed)
		for _, entry := range vmhost.FenceEnv {
			key, _, _ := strings.Cut(entry, "=")
			if !slices.Contains(got.EnvAllowlist, key) || !slices.Contains(base, entry) {
				t.Fatalf("%s: %s is kept out: allowed %q", name, key, got.EnvAllowlist)
			}
		}
	}
}

// A Codex chat on a VM that was handed a key is told to sign in with it, from a login folder in memory (acpagent.WithKeyLogin).
func TestACodexChatOnAVMSignsInWithItsHandedKey(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a VM's guest is Linux: nothing is in memory elsewhere")
	}
	shm, err := os.MkdirTemp("/dev/shm", "reet-handed-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(shm) })
	codex, _ := acpagent.Lookup("codex")
	got, base := withHanded(codex, []string{"HOME=" + t.TempDir(), "XDG_RUNTIME_DIR=" + shm}, []string{"OPENAI_API_KEY=made-up"})
	if !slices.Contains(base, "CODEX_HOME="+shm+"/reet-codex") || !slices.Contains(got.EnvAllowlist, "DEFAULT_AUTH_REQUEST") {
		t.Fatalf("environment %q, allowed %q", base, got.EnvAllowlist)
	}
}
