package scan

import (
	"slices"
	"strings"
	"testing"
)

func TestStatusSaysWhichOfTheMachinesAgentsTheTemplateLacks(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare", "--agent", "claude")
	vmMachineAgents = func() []string { return []string{"claude", "codex", "opencode"} }
	lacks := "The template lacks Codex and OpenCode, which this machine has. reet agent vm prepare puts them in it, keeping those it has.\n"
	if out := vmOK(t, config, "status"); !strings.Contains(out, lacks) {
		t.Fatalf("status did not say what the template lacks: %q", out)
	}
	vmOK(t, config, "prepare")
	if out := vmOK(t, config, "status"); strings.Contains(out, "lacks") {
		t.Fatalf("status said a template with every agent lacks one: %q", out)
	}
	if got := loaded(t, config).VMs.TemplateAgents; !slices.Equal(got, []string{"claude", "codex", "opencode"}) {
		t.Fatalf("kept %v", got)
	}
}

func TestATemplateReetKnowsNothingOfLacksNothing(t *testing.T) {
	// Made before reet kept its agents: what it holds is not known, so nothing is said to be missing.
	if got := vmMissingAgents(&vmSettings{}, []string{"codex"}); got != nil {
		t.Fatalf("missing %v", got)
	}
	// Made when reet kept only whether Claude Code was in it.
	if got := vmMissingAgents(&vmSettings{TemplateAgent: "claude"}, []string{"claude", "codex"}); !slices.Equal(got, []string{"codex"}) {
		t.Fatalf("missing %v", got)
	}
}

func TestEveryAgentScriptChecksWhatReetStarts(t *testing.T) {
	for _, a := range vmAgentSetups {
		if !strings.HasPrefix(a.script, "#!/bin/sh\nset -eu\n") || !strings.Contains(a.script, "\ncommand -v "+a.id) {
			t.Fatalf("%s's script does not stop on a failure, or does not check its command:\n%s", a.id, a.script)
		}
	}
}
