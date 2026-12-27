package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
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
	vmRebuildRun = func(_ context.Context, c string) error { runs <- c; return <-release }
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

// rebuilds stands in for prepare as the agent runs it. Each run says the reet it was given, and lasts until it is
// released or stopped.
func rebuilds(t *testing.T, config string) (runs chan string, release chan error) {
	t.Helper()
	oldRebuilder, oldRun, oldVersion := vmRebuilder, vmRebuildRun, vmReetVersion
	t.Cleanup(func() { vmRebuilder, vmRebuildRun, vmReetVersion = oldRebuilder, oldRun, oldVersion })
	vmRebuilder = &vmRebuild{}
	runs, release = make(chan string, 8), make(chan error)
	vmRebuildRun = func(ctx context.Context, _ string) error {
		reet := vmReetVersion()
		runs <- reet
		select {
		case <-ctx.Done():
			return errors.New("The template could not be made again: it was stopped.")
		case err := <-release:
			if err != nil {
				return err
			}
			return editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateReet = reet; return nil })
		}
	}
	return runs, release
}

// rebuildRuns is the reet the rebuild that starts now was given.
func rebuildRuns(t *testing.T, runs chan string) string {
	t.Helper()
	select {
	case reet := <-runs:
		return reet
	case <-time.After(2 * time.Second):
		t.Fatal("no rebuild started")
		return ""
	}
}

func rebuildEnds(t *testing.T) {
	t.Helper()
	for range 400 {
		if running, _ := vmRebuilder.state(); !running {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the rebuild did not end")
}

func TestAnUpdatedMachineMakesItsTemplateAgain(t *testing.T) {
	config, h := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	vmOK(t, config, "prepare", "--agent", "claude")
	runs, release := rebuilds(t, config)
	report := vmHostReport(config)
	reported(t, report)
	none := func(why string) {
		t.Helper()
		report()
		if running, _ := vmRebuilder.state(); running || len(runs) > 0 {
			t.Fatal(why)
		}
	}
	none("a template with this machine's reet was made again")

	version := "test (new)"
	vmReetVersion = func() string { return version }
	if r := report(); !r.Rebuilding || len(r.Lacks) > 0 || rebuildRuns(t, runs) != version {
		t.Fatalf("after an update: %+v", r)
	}
	release <- nil
	rebuildEnds(t)
	none("made again though it has this machine's reet now")

	// A failure is said until the template needs nothing, as when the owner makes it again by hand.
	version = "test (newer)"
	report()
	rebuildRuns(t, runs)
	release <- errors.New("The template could not be made again: Another prepare is running on this machine.")
	rebuildEnds(t)
	if r := report(); r.RebuildFailed == "" || r.Rebuilding {
		t.Fatalf("after a failure: %+v", r)
	}
	vmOK(t, config, "prepare")
	if r := report(); r.RebuildFailed != "" {
		t.Fatalf("a template made by hand still says %q", r.RebuildFailed)
	}
	version = "test (kept)"
	report()
	rebuildRuns(t, runs)
	release <- errors.New("The template could not be made again: no disk")
	rebuildEnds(t)
	edited := func(edit func(*agentConfig)) {
		t.Helper()
		if err := editAgentConfig(config, func(c *agentConfig) error { edit(c); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	edited(func(c *agentConfig) { c.VMs.TemplateSetup = true })
	if r := report(); r.RebuildFailed != "" {
		t.Fatalf("a template now made with a --setup script still says %q", r.RebuildFailed)
	}

	// Neither version may be unknown, and nothing of the owner's is lost.
	version = ""
	none("made again with no version to go by")
	version = "test (newest)"
	for why, edit := range map[string]func(*agentConfig){
		"a template of an unknown reet was made again":     func(c *agentConfig) { c.VMs.TemplateReet = "" },
		"a template with a --setup script was made again":  func(c *agentConfig) { c.VMs.TemplateSetup = true },
		"a template from the owner's image was made again": func(c *agentConfig) { c.VMs.TemplateImage = new(true) },
		// Made before reet kept whose image it was, on a machine that never fetched the stock one.
		"a template from an image reet never fetched was made again": func(c *agentConfig) { c.VMs.TemplateImage = nil },
		"a locked machine made its template again":                   func(c *agentConfig) { c.Locked = true },
	} {
		edited(func(c *agentConfig) {
			c.VMs.TemplateReet, c.VMs.TemplateSetup, c.VMs.TemplateImage, c.Locked = "test (old)", false, new(false), false
			edit(c)
		})
		none(why)
	}
	// The same, with the stock image there: it was made from that, as every template before this most likely was.
	// Every setting the cases above change, as any of them may have been the last.
	edited(func(c *agentConfig) {
		c.VMs.TemplateReet, c.VMs.TemplateSetup, c.VMs.TemplateImage, c.Locked = "test (old)", false, nil, false
	})
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "image-0123456789ab.img"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	report()
	rebuildRuns(t, runs)
	release <- nil
	rebuildEnds(t)
	edited(func(c *agentConfig) { c.VMs.TemplateSetup, c.VMs.TemplateImage = false, new(true) })
	if got := vmRebuildTemplate(config)(); got.Reason != terminalproto.VMMakeFailed || got.Detail != vmImageKept {
		t.Fatalf("asked from reet with the owner's image: %+v", got)
	}
}

// An update that lands while a template is being made: the build is stopped, so that the reet that starts next makes its
// own rather than finding another prepare running.
func TestARestartStopsARebuild(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	runs, release := rebuilds(t, config)
	oldExec := agentExec
	t.Cleanup(func() { agentExec = oldExec })
	vmRebuilder.start(config, false)
	rebuildRuns(t, runs)
	agentExec = func(string, []string, []string) error {
		if running, failed := vmRebuilder.state(); running || failed != "" {
			t.Errorf("at the restart: running %v, failed %q", running, failed)
		}
		if vmRebuilder.start(config, true) {
			t.Error("a rebuild started while the agent restarts")
		}
		return errors.New("no such file")
	}
	if err := restartAgent("/opt/reet"); err == nil {
		t.Fatal("no error")
	}
	// The restart did not happen, so this process goes on, and may make it again.
	if !vmRebuilder.start(config, false) {
		t.Fatal("no rebuild after a restart that failed")
	}
	rebuildRuns(t, runs)
	release <- nil
	rebuildEnds(t)
}

// What the template holds is the reet the build copied, not one an update put in its place while it ran.
func TestPrepareKeepsTheReetItBuiltWith(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	old, prepare := vmReetVersion, vmPrepare
	t.Cleanup(func() { vmReetVersion = old })
	vmPrepare = func(ctx context.Context, h *vmhost.Host, o vmhost.PrepareOptions) error {
		vmReetVersion = func() string { return "test (updated)" }
		return prepare(ctx, h, o)
	}
	image := filepath.Join(t.TempDir(), "own.img")
	if err := os.WriteFile(image, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "prepare", "--image", image)
	if v := loaded(t, config).VMs; v.TemplateReet != "test (abc123)" || v.TemplateImage == nil || !*v.TemplateImage {
		t.Fatalf("kept %+v", v)
	}
	vmOK(t, config, "prepare")
	if v := loaded(t, config).VMs; v.TemplateImage == nil || *v.TemplateImage {
		t.Fatal("a template from the stock image is kept as the owner's")
	}
}

func TestReetIsAskedItsVersionOnceForEachBuild(t *testing.T) {
	dir := t.TempDir()
	exe, asked := filepath.Join(dir, "reet"), filepath.Join(dir, "asked")
	build := func(commit string) {
		t.Helper()
		script := fmt.Sprintf("#!/bin/sh\necho x >> %s\necho 'reet dev (%s)'\n", asked, commit)
		if err := os.WriteFile(exe+".new", []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(exe+".new", exe); err != nil {
			t.Fatal(err)
		}
	}
	version := vmVersionOf(func() (string, error) { return exe, nil })
	if got := version(); got != "" {
		t.Fatalf("a program that is not there says %q", got)
	}
	for i, commit := range []string{"one", "two"} {
		build(commit)
		for range 3 {
			if got := version(); got != "dev ("+commit+")" {
				t.Fatalf("build %s says %q", commit, got)
			}
		}
		if b, _ := os.ReadFile(asked); strings.Count(string(b), "x") != i+1 {
			t.Fatalf("asked %d times after %d builds", strings.Count(string(b), "x"), i+1)
		}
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
