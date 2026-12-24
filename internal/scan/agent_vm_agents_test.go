package scan

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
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

// reet puts skills in OpenCode's folder only where OpenCode has a folder, and OpenCode makes it when it first runs. In a
// template it runs only as root, under sudo, so the script makes the user's: without it a new VM's OpenCode has no skills.
func TestATemplatesOpenCodeHasAFolderForItsSkills(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	bin, home := t.TempDir(), t.TempDir()
	for _, name := range []string{"sudo", "opencode"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range vmAgentSetups {
		if a.id != "opencode" {
			continue
		}
		cmd := exec.Command("sh", "-c", a.script)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	for i, root := range managedRoots(home, nil) {
		if managedFolders[i].Agent == "opencode" && !root.agentHome {
			t.Fatal("a VM made from the template gets no skills for OpenCode")
		}
	}
}

func TestAMachineRebuildsItsTemplateForAnAgentItLacks(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare", "--agent", "claude")
	oldRebuilder, oldRun := vmRebuilder, vmRebuildRun
	t.Cleanup(func() { vmRebuilder, vmRebuildRun = oldRebuilder, oldRun })
	vmRebuilder = &vmRebuild{}
	runs, release := make(chan string, 4), make(chan error)
	vmRebuildRun = func(c string) error { runs <- c; return <-release }
	ran := func() bool {
		select {
		case c := <-runs:
			if c != config {
				t.Fatalf("rebuilt with %q", c)
			}
			return true
		case <-time.After(2 * time.Second):
			return false
		}
	}
	idle := func() {
		for range 200 {
			if running, _ := vmRebuilder.state(); !running {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("the rebuild did not end")
	}
	report := vmHostReport(config)
	vmMachineAgents = func() []string { return []string{"claude", "codex"} }
	r := reported(t, report)
	if !slices.Equal(r.Agents, []string{"claude"}) || !slices.Equal(r.Lacks, []string{"codex"}) || !r.Valid() {
		t.Fatalf("the report: %+v", r)
	}
	if !ran() {
		t.Fatal("a template lacking the machine's agent was not made again")
	}
	if r := report(); !r.Rebuilding {
		t.Fatalf("a rebuild that runs is not reported: %+v", r)
	}
	report()
	release <- errors.New("The template could not be made again: no disk")
	idle()
	// One at a time, and after a failure not again by itself for a while.
	if r := report(); r.Rebuilding || r.RebuildFailed != "The template could not be made again: no disk" {
		t.Fatalf("after a failure: %+v", r)
	}
	report()
	select {
	case <-runs:
		t.Fatal("made again by itself straight after a failure, or twice at once")
	default:
	}
	// The owner's ask from reet does not wait.
	if got := vmRebuildTemplate(config)(); got != (terminalproto.VMTemplateResult{}) || !ran() {
		t.Fatalf("asked from reet: %+v", got)
	}
	release <- nil
	idle()
	if _, failed := vmRebuilder.state(); failed != "" {
		t.Fatalf("a rebuild that worked still says %q", failed)
	}
	// A template made with a --setup script is not made again without it, by itself or from reet.
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateSetup = true; return nil }); err != nil {
		t.Fatal(err)
	}
	vmRebuilder = &vmRebuild{}
	report()
	if got := vmRebuildTemplate(config)(); got.Reason != terminalproto.VMMakeFailed || got.Detail != vmSetupKept {
		t.Fatalf("asked from reet with a --setup script: %+v", got)
	}
	select {
	case <-runs:
		t.Fatal("a template made with a --setup script was made again")
	case <-time.After(50 * time.Millisecond):
	}
	vmOK(t, config, "off")
	if got := vmRebuildTemplate(config)(); got.Reason != terminalproto.VMMakeDenied {
		t.Fatalf("asked with VMs off: %+v", got)
	}
}

func TestAFailedRebuildSaysPreparesLastLine(t *testing.T) {
	err := vmRebuildError("Fetching the stock image.\nThis machine cannot make a template yet. KVM is off.\n", errors.New("exit status 1"))
	if err.Error() != "The template could not be made again: This machine cannot make a template yet. KVM is off." {
		t.Fatal(err)
	}
	if err := vmRebuildError("", errors.New("exit status 1")); err.Error() != "The template could not be made again: exit status 1" {
		t.Fatal(err)
	}
}
