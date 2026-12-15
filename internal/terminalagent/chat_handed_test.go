package terminalagent

import (
	"slices"
	"testing"

	"github.com/eyupio/reet.sh/internal/acpagent"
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
