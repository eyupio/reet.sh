package scan

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// vmMachine is an enrolled machine whose VM programs are shell scripts that
// wait for a signal, and whose check finds what missing says. No test here
// needs KVM, QEMU or passt.
func vmMachine(t *testing.T, missing ...string) (string, *vmhost.Host) {
	t.Helper()
	config := enrolledMachine(t, "https://example.invalid")
	// A VM needs the machine's own credential, so these machines have no personal token.
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Token = ""; return nil }); err != nil {
		t.Fatal(err)
	}
	// The agents of the machine the tests run on are not the machine's in a test.
	old, oldKey, oldModels := vmMachineAgents, vmOpenCodeKey, vmOpenCodeModels
	t.Cleanup(func() { vmMachineAgents, vmOpenCodeKey, vmOpenCodeModels = old, oldKey, oldModels })
	vmMachineAgents = func() []string { return nil }
	vmOpenCodeKey = func(agentaccounts.OpenCodeProvider) string { return "" }
	vmOpenCodeModels = func() string { return "" }
	return config, vmStubs(t, missing...)
}

// vmStubs makes VM hosting local to the test: shell scripts for the programs, and a check that says missing.
func vmStubs(t *testing.T, missing ...string) *vmhost.Host {
	t.Helper()
	bin := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	wait := "sleep 60 & child=$!\ntrap 'kill $child; exit 0' TERM\nwait\n"
	h := &vmhost.Host{
		Dir:     filepath.Join(t.TempDir(), "vms"),
		QEMUImg: script("qemu-img", "for a; do disk=$last; last=$a; done\n: > \"$disk\"\n"),
		Passt:   script("passt", wait),
		QEMU:    script("qemu", wait),
		Accel:   "kvm",
	}
	oldHost, oldCheck, oldServe := vmHostFor, vmCheck, vmServe
	// These guests are shell scripts: one that asks for nothing and says it is done stands for them.
	vmServe = func(context.Context, *vmhost.Host, string, map[string]string, func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		return vmhost.Served{}, nil
	}
	vmHostFor = func(c agentConfig) (*vmhost.Host, error) {
		h.Limits = c.VMs.limits()
		return h, nil
	}
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string { return missing }
	t.Cleanup(func() {
		vmHostFor, vmCheck, vmServe = oldHost, oldCheck, oldServe
		h.StopAll(0) // only what these tests started, by its recorded PIDs
	})
	return h
}

func vm(t *testing.T, config string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunAgent(append(append([]string{"vm"}, args...), "--config", config), &out, "test")
	return out.String(), err
}

func vmOK(t *testing.T, config string, args ...string) string {
	t.Helper()
	out, err := vm(t, config, args...)
	if err != nil {
		t.Fatalf("vm %v: %v", args, err)
	}
	return out
}

func onLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("a VM is started here, and VMs need Linux")
	}
}

func TestAgentVMStatusSaysWhatIsMissing(t *testing.T) {
	config, _ := vmMachine(t, "This machine has no /dev/kvm.", "passt is not installed.")
	want := "VMs on this machine: off\n" +
		"Cannot host VMs yet:\n  This machine has no /dev/kvm.\n  passt is not installed.\n" +
		"Limits: 2 VMs at once, 2 CPUs, 4096 MiB, 20 GiB disk each\nSign-ins handed to each VM: none\n" +
		"Next: reet agent vm setup turns VMs on and walks through the rest, a step at a time.\n"
	if out := vmOK(t, config, "status"); out != want {
		t.Fatalf("status:\n%s\nwant:\n%s", out, want)
	}
	config, _ = vmMachine(t)
	if out := vmOK(t, config, "status"); !strings.Contains(out, "Can host VMs: yes\n") {
		t.Fatalf("status with nothing missing: %q", out)
	}
	for _, args := range [][]string{{}, {"maybe"}, {"status", "extra"}, {"start"}, {"start", "--confirm"}, {"status", "--confirm"}, {"on", "--vms", "3"}} {
		if _, err := vm(t, config, args...); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
	var help bytes.Buffer
	if err := RunAgent([]string{"vm", "--help"}, &help, "test"); err != nil || !strings.Contains(help.String(), "reet agent vm setup|status|on|off") {
		t.Fatalf("help: %q %v", help.String(), err)
	}
}

func TestAgentVMOnAndOffArePersisted(t *testing.T) {
	config, _ := vmMachine(t, "passt is not installed.")
	out := vmOK(t, config, "on")
	if !strings.Contains(out, "VMs are on for studio.") || !strings.Contains(out, "Cannot host VMs yet:\n  passt is not installed.") {
		t.Fatalf("on: %q", out)
	}
	// What is saved is what the agent reads again after a restart.
	if c := loaded(t, config); c.VMs == nil || !c.VMs.On {
		t.Fatalf("on was not saved: %+v", c.VMs)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "VMs on this machine: on\n") {
		t.Fatalf("status: %q", out)
	}
	want := "VMs are off for studio. Running VMs keep running; stop them with reet agent vm stop.\n"
	if out := vmOK(t, config, "off"); out != want {
		t.Fatalf("off: %q", out)
	}
	if c := loaded(t, config); c.VMs == nil || c.VMs.On {
		t.Fatalf("off was not saved: %+v", c.VMs)
	}
	// Nothing else in the enrolment moved.
	if c := loaded(t, config); c.Secret != testMachineSecret || !c.TerminalEnabled || !c.BrowseOff {
		t.Fatalf("the enrolment changed: %+v", c)
	}
}

func TestAgentVMLimitsRefuseAValueOutOfRange(t *testing.T) {
	config, _ := vmMachine(t)
	want := "Limits: 3 VMs at once, 4 CPUs, 8192 MiB, 40 GiB disk each\n" +
		"A VM takes its CPUs and memory from them each time it starts, and its disk size when it is made. Running VMs keep what they have.\n"
	if out := vmOK(t, config, "limits", "--vms", "3", "--cpus", "4", "--memory-mib", "8192", "--disk-gib", "40"); out != want {
		t.Fatalf("limits: %q", out)
	}
	if _, err := vm(t, config, "limits", "--vms", "99"); err == nil || !strings.Contains(err.Error(), "VMs at once") {
		t.Fatalf("--vms 99: %v", err)
	}
	if _, err := vm(t, config, "limits", "--cpus", "0"); err == nil {
		t.Fatal("--cpus 0 was taken for a limit")
	}
	for flag, over := range map[string]string{"--cpus": "9", "--memory-mib": "16385"} { // main_test.go's machine
		if _, err := vm(t, config, "limits", flag, over); err == nil || !strings.HasPrefix(err.Error(), "this machine has ") {
			t.Fatalf("%s %s: %v", flag, over, err)
		}
	}
	if out := vmOK(t, config, "limits"); !strings.HasPrefix(want, out) || out == "" {
		t.Fatalf("limits after a refusal: %q", out)
	}
	// One limit changes alone, and turning VMs on keeps them all.
	vmOK(t, config, "limits", "--cpus", "2")
	vmOK(t, config, "on")
	if c := loaded(t, config); !reflect.DeepEqual(*c.VMs, vmSettings{On: true, MaxVMs: 3, CPUs: 2, MemoryMiB: 8192, DiskGiB: 40}) {
		t.Fatalf("saved: %+v", c.VMs.limits())
	}
}

func TestAgentVMStartIsRefusedWhenOffOrLocked(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	none := func(after string) {
		t.Helper()
		if vms, _ := h.List(); len(vms) != 0 {
			t.Fatalf("%s, and a VM was made all the same: %+v", after, vms)
		}
	}
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != "VMs are off on this machine. Turn them on with reet agent vm on." {
		t.Fatalf("start while off: %v", err)
	}
	none("off")
	vmOK(t, config, "on")
	if err := RunAgent([]string{"lock", "--config", config}, &bytes.Buffer{}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != "This machine is locked. Run reet agent unlock first." {
		t.Fatalf("start while locked: %v", err)
	}
	none("locked")
	if err := RunAgent([]string{"unlock", "--config", config}, &bytes.Buffer{}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, config, "start", "../a"); err == nil {
		t.Fatal("a path was taken for a name")
	}
	none("a bad name")
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na did not ask to enrol, so reet will not list it. Its template was made before this reet could enrol VMs; reet agent vm prepare makes a new one.\n" {
		t.Fatalf("start: %q", out)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "\na  running since ") {
		t.Fatalf("status: %q", out)
	}
	if out := vmOK(t, config, "stop", "a"); out != "Stopped a. Its disk is kept.\n" {
		t.Fatalf("stop: %q", out)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "\na  stopped  ") {
		t.Fatalf("status: %q", out)
	}
}

func TestAgentVMStartIsRefusedWhenTheMachineCannotHostOne(t *testing.T) {
	config, h := vmMachine(t, "This machine has no /dev/kvm.")
	vmOK(t, config, "on")
	if _, err := vm(t, config, "start", "a"); err == nil || !strings.Contains(err.Error(), "This machine has no /dev/kvm.") {
		t.Fatalf("start: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("a VM was made all the same: %+v", vms)
	}
}

func TestAgentVMDestroyNeedsConfirm(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "a")
	want := "destroy deletes the VM's disk and whatever on it exists nowhere else; add --confirm"
	if _, err := vm(t, config, "destroy", "a"); err == nil || err.Error() != want {
		t.Fatalf("destroy without --confirm: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("it was touched without --confirm: %+v", vms)
	}
	if _, err := vm(t, config, "destroy", "nope", "--confirm"); err == nil || err.Error() != "There is no VM named nope." {
		t.Fatalf("destroying a VM that does not exist: %v", err)
	}
	if out := vmOK(t, config, "destroy", "a", "--confirm"); out != "Destroyed a.\n" {
		t.Fatalf("destroy: %q", out)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("still there: %+v", vms)
	}
}

func TestLockEndSessionsShutsVMsDown(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	withSessions(t, config, 0)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "a")
	vmOK(t, config, "start", "b")
	// Off stops new VMs only, so a lock that ends everything still ends these.
	vmOK(t, config, "off")
	var out bytes.Buffer
	if err := RunAgent([]string{"lock", "--end-sessions", "--config", config}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Shut down 2 VMs on this machine. Their disks are kept.\n") {
		t.Fatalf("lock --end-sessions: %q", out.String())
	}
	vms, _ := h.List()
	if len(vms) != 2 || vms[0].Running || vms[1].Running {
		t.Fatalf("after the lock: %+v", vms)
	}
	// A lock alone leaves VMs as they are, as it leaves sessions.
	if err := RunAgent([]string{"unlock", "--config", config}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "on")
	vmOK(t, config, "start", "a")
	out.Reset()
	if err := RunAgent([]string{"lock", "--config", config}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); !vms[0].Running || strings.Contains(out.String(), "Shut down") {
		t.Fatalf("a plain lock stopped a VM: %+v %q", vms, out.String())
	}
}

// A lock taken while a start waits its turn still refuses that start: the
// lock is read again once the start holds the machine's VMs to itself.
func TestAgentVMStartSeesALockTakenWhileItWaited(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string {
		if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
			t.Error(err)
		}
		return nil
	}
	if _, err := vm(t, config, "start", "a"); err == nil || err.Error() != "This machine is locked. Run reet agent unlock first." {
		t.Fatalf("start after the lock went on: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("a VM was made on a locked machine: %+v", vms)
	}
}

// An older reet that rewrote the enrolment drops the VM settings; the VMs
// are still there, and a lock that ends everything still ends them.
func TestLockEndSessionsShutsDownVMsTheEnrolmentDoesNotMention(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	withSessions(t, config, 0)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := RunAgent([]string{"lock", "--end-sessions", "--config", config}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); vms[0].Running || !strings.Contains(out.String(), "Shut down 1 VMs on this machine.") {
		t.Fatalf("after the lock: %+v %q", vms, out.String())
	}
}

// preparing replaces the fetch and the prepare, and says what each was asked.
func preparing(t *testing.T) (fetched *int, asked *[]vmhost.PrepareOptions) {
	t.Helper()
	oldFetch, oldPrepare := vmFetchImage, vmPrepare
	t.Cleanup(func() { vmFetchImage, vmPrepare = oldFetch, oldPrepare })
	fetched, asked = new(int), &[]vmhost.PrepareOptions{}
	vmFetchImage = func(_ context.Context, dir string, image vmhost.Image, _ io.Writer) (string, error) {
		*fetched++
		if image != vmhost.StockImage {
			t.Errorf("fetched %+v, not the stock image", image)
		}
		return filepath.Join(dir, "fetched.img"), nil
	}
	vmPrepare = func(_ context.Context, _ *vmhost.Host, o vmhost.PrepareOptions) error {
		*asked = append(*asked, o)
		fmt.Fprintln(o.Progress, "installed reet test")
		return nil
	}
	return fetched, asked
}

func TestAgentVMPrepareRefusals(t *testing.T) {
	config, _ := vmMachine(t)
	fetched, asked := preparing(t)
	dir := t.TempDir()
	big := filepath.Join(dir, "big.sh")
	if err := os.WriteFile(big, make([]byte, 1<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "none")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"prepare", "--agent", "antigravity"}, "reet cannot install antigravity in a VM; it installs claude, codex, opencode, cline, copilot. Install anything else with --setup FILE."},
		{[]string{"prepare", "--setup", missing}, "--setup " + missing + " is not a file."},
		{[]string{"prepare", "--setup", dir}, "--setup " + dir + " is not a file."},
		{[]string{"prepare", "--setup", big}, "--setup " + big + " is larger than 1 MiB."},
		{[]string{"prepare", "--image", missing}, "--image " + missing + " is not a file."},
		{[]string{"prepare", "--image", dir}, "--image " + dir + " is not a file."},
		{[]string{"prepare", "extra"}, "usage: " + agentVMUsage},
		{[]string{"status", "--agent", "claude"}, "usage: " + agentVMUsage},
		{[]string{"start", "a", "--image", big}, "usage: " + agentVMUsage},
	} {
		if _, err := vm(t, config, c.args...); err == nil || err.Error() != c.want {
			t.Fatalf("%v: %v, want %q", c.args, err, c.want)
		}
	}
	if err := RunAgent([]string{"lock", "--config", config}, &bytes.Buffer{}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, config, "prepare"); err == nil || err.Error() != "This machine is locked. Run reet agent unlock first." {
		t.Fatalf("prepare while locked: %v", err)
	}
	// A missing template is what prepare is for; anything else stops it.
	config, _ = vmMachine(t, "passt is not installed.")
	_, err := vm(t, config, "prepare")
	if err == nil || err.Error() != "This machine cannot make a template yet. passt is not installed." {
		t.Fatalf("prepare without passt: %v", err)
	}
	if *fetched != 0 || len(*asked) != 0 {
		t.Fatalf("a refused prepare still fetched %d times and prepared %d times", *fetched, len(*asked))
	}
}

func TestAgentVMPrepareHandsOverWhatTheOwnerAsked(t *testing.T) {
	config, h := vmMachine(t)
	var needed []bool
	vmCheck = func(_ *vmhost.Host, _ agentConfig, needTemplate bool) []string {
		needed = append(needed, needTemplate)
		return nil
	}
	fetched, asked := preparing(t)
	setup := filepath.Join(t.TempDir(), "setup.sh")
	if err := os.WriteFile(setup, []byte("#!/bin/sh\nnpm install -g something\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := vmOK(t, config, "prepare", "--agent", "claude", "--setup", setup)
	want := "Installing Claude Code in it.\nFetching the stock image.\nStarting the build VM. This takes several minutes.\ninstalled reet test\n" +
		"The template is ready. VMs started from now on are made from it.\n" +
		"Next: reet agent vm setup turns VMs on and walks through the rest, a step at a time.\n"
	if out != want {
		t.Fatalf("prepare said:\n%s\nwant:\n%s", out, want)
	}
	// Before it builds, no template is needed; once it has built one, what is next is read with one.
	if len(needed) != 2 || needed[0] || !needed[1] {
		t.Fatalf("prepare asked for a template to exist before it made one: %v", needed)
	}
	self, _ := os.Executable()
	o := (*asked)[0]
	if *fetched != 1 || o.Image != filepath.Join(h.Dir, "fetched.img") || o.Reet != self {
		t.Fatalf("image %q (fetched %d times), reet %q", o.Image, *fetched, o.Reet)
	}
	if got := strings.Join(o.Packages, " "); got != "tmux git git-lfs gh curl ca-certificates" {
		t.Fatalf("packages: %q", got)
	}
	// Node.js, then Claude Code, then the owner's script.
	if len(o.Setup) != 3 || string(o.Setup[2]) != "#!/bin/sh\nnpm install -g something\n" {
		t.Fatalf("setup: %q", o.Setup)
	}
	if c, err := loadAgentConfig(config); err != nil || !c.VMs.TemplateSetup || c.VMs.TemplateAgent != "claude" || !slices.Equal(c.VMs.TemplateAgents, []string{"claude"}) {
		t.Fatalf("what the template holds was not kept: %+v %v", c.VMs, err)
	}
	// The installer is fetched to a file and then run, never piped into a shell half-read.
	node, claude := string(o.Setup[0]), string(o.Setup[1])
	for _, line := range []string{"#!/bin/sh\nset -eu\n", "curl -fsSL https://claude.ai/install.sh -o ", "\nbash ", "\nsudo ln -sf \"$HOME/.local/bin/claude\" /usr/local/bin/claude\n"} {
		if !strings.Contains(claude, line) {
			t.Fatalf("the Claude Code script lacks %q:\n%s", line, claude)
		}
	}
	if strings.Contains(claude, "| bash") || strings.Contains(claude, "|bash") {
		t.Fatalf("the installer is piped into a shell:\n%s", claude)
	}
	// A session's Claude is a chat, which runs through the adapter: a template without it starts no Claude session.
	// The adapter needs Node.js 22, newer than Ubuntu's, so Node comes from nodejs.org and is checked against its sums.
	for _, line := range []string{"https://nodejs.org/dist/latest-v22.x", "sha256sum -c"} {
		if !strings.Contains(node, line) {
			t.Fatalf("the Node.js script lacks %q:\n%s", line, node)
		}
	}
	for _, line := range []string{"npm install --global @agentclientprotocol/claude-agent-acp@" + acpagent.ClaudeCandidate.MinVersion, "\ncommand -v claude claude-agent-acp\n"} {
		if !strings.Contains(claude, line) {
			t.Fatalf("the Claude Code script lacks %q:\n%s", line, claude)
		}
	}

	// With an image of the owner's, nothing is fetched. With no --agent, the agents the machine has are put in, and
	// those the template had are kept.
	image := filepath.Join(t.TempDir(), "own.img")
	if err := os.WriteFile(image, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	vmMachineAgents = func() []string { return []string{"codex"} }
	out = vmOK(t, config, "prepare", "--image", image)
	if strings.Contains(out, "Fetching") || *fetched != 1 {
		t.Fatalf("an image was fetched though one was given: %q", out)
	}
	if c, err := loadAgentConfig(config); err != nil || c.VMs.TemplateSetup || c.VMs.TemplateReet != "test (abc123)" {
		t.Fatalf("a template made without --setup is kept as having one, or its reet is not kept: %+v %v", c.VMs, err)
	}
	if o := (*asked)[1]; o.Image != image || len(o.Setup) != 3 || !strings.Contains(string(o.Setup[2]), "@openai/codex @agentclientprotocol/codex-acp@"+acpagent.CodexAdapterVersion) {
		t.Fatalf("with --image: %+v", o)
	}
	if !strings.HasPrefix(out, "Installing Claude Code and Codex in it.\n") || !slices.Equal(loaded(t, config).VMs.TemplateAgents, []string{"claude", "codex"}) {
		t.Fatalf("the machine's agent and the template's were not both put in: %q %+v", out, loaded(t, config).VMs)
	}
}

func TestAgentVMStatusSaysWhenTheTemplateWasMade(t *testing.T) {
	config, h := vmMachine(t)
	if out := vmOK(t, config, "status"); strings.Contains(out, "Template:") {
		t.Fatalf("status names a template that is not there: %q", out)
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o400); err != nil {
		t.Fatal(err)
	}
	made := time.Date(2026, 12, 14, 9, 30, 0, 0, time.Local)
	if err := os.Chtimes(h.Template(), made, made); err != nil {
		t.Fatal(err)
	}
	want := "Limits: 2 VMs at once, 2 CPUs, 4096 MiB, 20 GiB disk each\nTemplate: made 2026-12-14 09:30, before reet kept what it holds. reet agent vm prepare makes a new one.\n"
	if out := vmOK(t, config, "status"); !strings.Contains(out, want) {
		t.Fatalf("status: %q", out)
	}
	// What prepare recorded is said: the agent, a --setup script, and whether a folder can be copied in.
	for _, c := range []struct {
		vms  vmSettings
		want string
	}{
		{vmSettings{TemplateAgent: "claude", TemplateSetup: true}, "Template: made 2026-12-14 09:30, with Claude Code and a --setup script. A folder cannot be copied into its VMs: reet agent vm prepare makes a template that can.\n"},
		{vmSettings{TemplateAgent: "none", TemplateCopies: true}, "Template: made 2026-12-14 09:30, with no agent reet installed and no --setup script.\n"},
		// The reet in it, and that it is not this machine's: "dev" alone names no build, so the commit is said too.
		{vmSettings{TemplateAgent: "claude", TemplateCopies: true, TemplateReet: "test (abc123)"}, "Template: made 2026-12-14 09:30, with reet test (abc123), Claude Code and no --setup script.\n"},
		{vmSettings{TemplateAgent: "claude", TemplateReet: "test (0ld)"}, "Template: made 2026-12-14 09:30, with reet test (0ld), Claude Code and no --setup script. This machine runs reet test (abc123): reet agent vm prepare makes a template with it. A folder cannot be copied into its VMs: reet agent vm prepare makes a template that can.\n"},
		// The command keeps what the owner put in it.
		{vmSettings{TemplateAgent: "claude", TemplateCopies: true, TemplateSetup: true, TemplateImage: new(true), TemplateReet: "test (0ld)"}, "with reet test (0ld), Claude Code and a --setup script. This machine runs reet test (abc123): reet agent vm prepare --setup FILE --image FILE makes a template with it.\n"},
	} {
		if err := editAgentConfig(config, func(a *agentConfig) error {
			if a.VMs == nil {
				a.VMs = &vmSettings{}
			}
			a.VMs.TemplateAgent, a.VMs.TemplateSetup, a.VMs.TemplateCopies = c.vms.TemplateAgent, c.vms.TemplateSetup, c.vms.TemplateCopies
			a.VMs.TemplateReet, a.VMs.TemplateImage = c.vms.TemplateReet, c.vms.TemplateImage
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if out := vmOK(t, config, "status"); !strings.Contains(out, c.want) {
			t.Fatalf("status: %q\nwant %q", out, c.want)
		}
	}
}

// A lock taken while the image was fetched still refuses the build VM: the
// host is handed a question that reads the lock afresh.
func TestAgentVMPrepareSeesALockTakenWhileItFetched(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmFetchImage = func(context.Context, string, vmhost.Image, io.Writer) (string, error) {
		return "fetched.img", editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil })
	}
	vmPrepare = func(_ context.Context, h *vmhost.Host, _ vmhost.PrepareOptions) error {
		if h.Refuse == nil {
			return nil // nothing would stop the boot
		}
		return h.Refuse()
	}
	if _, err := vm(t, config, "prepare"); err == nil || err.Error() != "This machine is locked. Run reet agent unlock first." {
		t.Fatalf("prepare after the lock went on: %v", err)
	}
}

// typed stands for what the owner types or pipes when a value is asked for.
func typed(t *testing.T, value string) {
	t.Helper()
	old := vmSecretIn
	vmSecretIn = strings.NewReader(value)
	t.Cleanup(func() { vmSecretIn = old })
}

func TestAgentVMSignInsAreSetAndRemoved(t *testing.T) {
	config, _ := vmMachine(t)
	if out := vmOK(t, config, "status"); !strings.Contains(out, "Sign-ins handed to each VM: none\n") {
		t.Fatalf("status before any is named: %q", out)
	}
	typed(t, "ghp_hidden-value\n")
	if out := vmOK(t, config, "signin", "set", "GH_TOKEN"); out != "Each VM started from now on is handed GH_TOKEN.\nGH_TOKEN goes to github.com, api.github.com, uploads.github.com.\n" {
		t.Fatalf("set: %q", out)
	}
	typed(t, "sk-hidden-value")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	c := loaded(t, config)
	if c.VMs.SignIns["GH_TOKEN"] != "ghp_hidden-value" || c.VMs.SignIns["ANTHROPIC_API_KEY"] != "sk-hidden-value" {
		t.Fatalf("what was stored is not what was typed, less its line ending")
	}
	if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the enrolment file holds sign-ins with mode %v: %v", info.Mode().Perm(), err)
	}
	out := vmOK(t, config, "status")
	if !strings.Contains(out, "Sign-ins handed to each VM: ANTHROPIC_API_KEY, GH_TOKEN\n") || strings.Contains(out, "hidden-value") {
		t.Fatalf("status: %q", out)
	}
	for _, refused := range []struct {
		args  []string
		value string
	}{
		{[]string{"signin", "set", "gh_token"}, "hidden-value"},
		{[]string{"signin", "set", "GH_TOKEN"}, "hidden-value\nand more"},
		{[]string{"signin", "set", "GH_TOKEN"}, "\n"},
		{[]string{"signin", "set", "GH_TOKEN"}, ""},
		{[]string{"signin", "set", "GH_TOKEN"}, strings.Repeat("hidden-value", 700)},
		{[]string{"signin", "remove", "NOT_SET"}, ""},
		{[]string{"signin", "set"}, "hidden-value"},
		{[]string{"signin", "show", "GH_TOKEN"}, ""},
		{[]string{"signin", "set", "GH_TOKEN", "hidden-value"}, ""},
		{[]string{"signin", "set", "GH_TOKEN", "--confirm"}, "hidden-value"},
		{[]string{"signin", "set", "GH_TOKEN=ghp_hidden-value"}, ""},
		{[]string{"signin", "remove", "GH_TOKEN=ghp_hidden-value"}, ""},
	} {
		typed(t, refused.value)
		out, err := vm(t, config, refused.args...)
		if err == nil || strings.Contains(err.Error()+out, "hidden-value") {
			t.Fatalf("%v with %d bytes: %v %q", refused.args, len(refused.value), err, out)
		}
	}
	if c := loaded(t, config); len(c.VMs.SignIns) != 2 || c.VMs.SignIns["GH_TOKEN"] != "ghp_hidden-value" {
		t.Fatalf("a refused change still changed what is stored: %d sign-ins", len(c.VMs.SignIns))
	}
	want := "GH_TOKEN is no longer handed to VMs. VMs that are running keep it until they stop.\n"
	if out := vmOK(t, config, "signin", "remove", "GH_TOKEN"); out != want {
		t.Fatalf("remove: %q", out)
	}
	if c := loaded(t, config); len(c.VMs.SignIns) != 1 || c.Secret != testMachineSecret || !c.TerminalEnabled {
		t.Fatalf("after the remove: %d sign-ins, and the enrolment changed", len(c.VMs.SignIns))
	}
	// A seventeenth name is one too many; a new value for a name already there is not.
	if err := editAgentConfig(config, func(c *agentConfig) error {
		for i := range 15 {
			c.VMs.SignIns[fmt.Sprintf("N%d", i)] = "v"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	typed(t, "hidden-value")
	if _, err := vm(t, config, "signin", "set", "ONE_MORE"); err == nil || strings.Contains(err.Error(), "hidden-value") {
		t.Fatalf("a seventeenth sign-in: %v", err)
	}
	typed(t, "a-new-value")
	vmOK(t, config, "signin", "set", "N3")
	if c := loaded(t, config); len(c.VMs.SignIns) != 16 || c.VMs.SignIns["N3"] != "a-new-value" {
		t.Fatalf("a new value for a name that is there: %d sign-ins", len(c.VMs.SignIns))
	}
}

// handing replaces the hand-over, and says what it was asked to hand to which VM.
func handing(t *testing.T, give func(ctx context.Context) error) *[]string {
	t.Helper()
	old, oldWait := vmServe, vmSignInWait
	t.Cleanup(func() { vmServe, vmSignInWait = old, oldWait })
	var asked []string
	vmServe = func(ctx context.Context, _ *vmhost.Host, name string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		asked = append(asked, fmt.Sprintf("%s %s=%s %s=%s", name, "A_KEY", values["A_KEY"], "B_TOKEN", values["B_TOKEN"]))
		return vmhost.Served{}, give(ctx)
	}
	return &asked
}

func TestAgentVMStartHandsOverWhatIsNamed(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	asked := handing(t, func(context.Context) error { return nil })
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na did not ask to enrol, so reet will not list it. Its template was made before this reet could enrol VMs; reet agent vm prepare makes a new one.\n" || len(*asked) != 1 || (*asked)[0] != "a A_KEY= B_TOKEN=" {
		t.Fatalf("with nothing named: %q, asked %v", out, *asked)
	}
	*asked = nil
	typed(t, "one")
	vmOK(t, config, "signin", "set", "B_TOKEN")
	typed(t, "two")
	vmOK(t, config, "signin", "set", "A_KEY")
	if out := vmOK(t, config, "start", "b"); out != "Started b.\nb did not ask to enrol, so reet will not list it. Its template was made before this reet could enrol VMs; reet agent vm prepare makes a new one.\nHanded over: A_KEY, B_TOKEN.\n" {
		t.Fatalf("start: %q", out)
	}
	if len(*asked) != 1 || (*asked)[0] != "b A_KEY=two B_TOKEN=one" {
		t.Fatalf("the hand-over was asked for %v", *asked)
	}
}

func TestAgentVMStartSaysWhenSignInsWereNotTaken(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "hidden-value")
	vmOK(t, config, "signin", "set", "A_KEY")
	handing(t, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	vmSignInWait = 50 * time.Millisecond
	want := "Started a.\na did not take its sign-ins in 50ms. It is running without them; was its template made before this reet?\n"
	if out := vmOK(t, config, "start", "a"); out != want {
		t.Fatalf("start: %q", out)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("the VM after a hand-over that was not taken: %+v", vms)
	}
	// Any other failure is said too, and is not start's own failure.
	handing(t, func(context.Context) error { return errors.New("the channel closed") })
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	want = "Started a.\na was not handed its sign-ins: the channel closed. It is running without them.\n"
	if out := vmOK(t, config, "start", "a"); out != want {
		t.Fatalf("start: %q", out)
	}
}

// vmController stands for the machine's controller: it answers a VM's
// enrolment with status and body, and says what it was asked.
func vmController(t *testing.T, config string, status int, body string) *[]string {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = append(asked, fmt.Sprintf("%s %s %s %s %s", r.Method, r.URL.Path, strings.TrimSpace(string(b)), r.Header.Get("X-Reet-Agent"), r.Header.Get("X-Reet-Agent-Key")))
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Server, c.Token, c.YoloOff = srv.URL, "", true; return nil }); err != nil {
		t.Fatal(err)
	}
	return &asked
}

// asking stands for a guest that asks to enrol; said is what it then says of
// itself: "ok", "unfinished" or "failed". It gives what it was handed.
func asking(t *testing.T, said string) *vmhost.Enrolment {
	t.Helper()
	old := vmServe
	t.Cleanup(func() { vmServe = old })
	var got vmhost.Enrolment
	vmServe = func(_ context.Context, _ *vmhost.Host, _ string, _ map[string]string, enrol func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		e, err := enrol()
		got = e
		return vmhost.Served{Asked: true, Enrolled: err == nil && said != "failed", Unfinished: err == nil && said == "unfinished", Refused: err}, nil
	}
	return &got
}

const aChildCode = "reet_enrol_not-a-real-code"

func TestAgentVMStartEnrolsTheVMWhenItAsks(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	asked := vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"a.studio"}`)
	got := asking(t, "ok")
	out := vmOK(t, config, "start", "a")
	if out != "Started a.\na is enrolled as a.studio.\n" {
		t.Fatalf("start: %q", out)
	}
	if len(*asked) != 1 || (*asked)[0] != `POST /api/v2/sync/vm-enrolments {"name":"a"} `+testMachineID+" "+testMachineSecret {
		t.Fatalf("the controller was asked %v", *asked)
	}
	c := loaded(t, config)
	if *got != (vmhost.Enrolment{Server: c.Server, Code: aChildCode, AllowApply: true, YoloOff: true}) {
		t.Fatalf("the guest was handed server %q, allowApply %v, yoloOff %v", got.Server, got.AllowApply, got.YoloOff)
	}
}

func TestAgentVMStartSaysWhyAVMWasNotEnrolled(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	running := func(after string) {
		t.Helper()
		if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
			t.Fatalf("%s: the VM is %+v", after, vms)
		}
		if err := h.Stop("a", 0); err != nil {
			t.Fatal(err)
		}
	}
	asking(t, "ok")
	vmController(t, config, 403, `{"error":"Only a machine enrolled with a code can have VMs."}`)
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na was not enrolled: Only a machine enrolled with a code can have VMs.\n" {
		t.Fatalf("a refusal: %q", out)
	}
	running("after a refusal")
	vmController(t, config, 500, `oops`)
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na was not enrolled: the controller answered 500.\n" {
		t.Fatalf("an answer that is no refusal: %q", out)
	}
	running("after a 500")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Server = "http://127.0.0.1:1"; return nil }); err != nil {
		t.Fatal(err)
	}
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na was not enrolled: the controller could not be reached.\n" {
		t.Fatalf("no controller: %q", out)
	}
	running("with no controller")
	// Handed one, the guest says it could not use it.
	vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"a.studio"}`)
	asking(t, "failed")
	console := filepath.Join(h.Dir, "a", "console.log")
	want := "Started a.\na was handed an enrolment and did not enrol. Its console says why: " + console + "\n"
	if out := vmOK(t, config, "start", "a"); out != want {
		t.Fatalf("a guest that could not enrol: %q", out)
	}
	running("after a guest that could not enrol")
	// Enrolled, and a later step failed: it is said to be enrolled, which it is.
	asking(t, "unfinished")
	want = "Started a.\na is enrolled as a.studio, and did not finish setting itself up: its agent may not be running. Its console says why: " + console + "\n"
	if out := vmOK(t, config, "start", "a"); out != want {
		t.Fatalf("a guest that enrolled and did not finish: %q", out)
	}
	running("after a guest that did not finish")
}

func TestAgentVMStartSpendsNoCodeForAGuestThatDoesNotAsk(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	asked := vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"a.studio"}`)
	// A new VM that asks for nothing came from a template that cannot enrol, and the owner is told.
	if out := vmOK(t, config, "start", "a"); out != "Started a.\na did not ask to enrol, so reet will not list it. Its template was made before this reet could enrol VMs; reet agent vm prepare makes a new one.\n" || len(*asked) != 0 {
		t.Fatalf("start: %q, the controller was asked %v", out, *asked)
	}
	// A VM started again is enrolled already, and nothing is said of it.
	vmOK(t, config, "stop", "a")
	if out := vmOK(t, config, "start", "a"); out != "Started a.\n" || len(*asked) != 0 {
		t.Fatalf("started again: %q, the controller was asked %v", out, *asked)
	}
	// A guest that says nothing at all, with no sign-ins to wait for either.
	handing(t, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	vmSignInWait = 50 * time.Millisecond
	want := "Started b.\nb did not answer in 50ms. It is running, not enrolled; was its template made before this reet?\n"
	if out := vmOK(t, config, "start", "b"); out != want || len(*asked) != 0 {
		t.Fatalf("a silent guest: %q, the controller was asked %v", out, *asked)
	}
}

// A guest that could not unpack its folder says so to its host, and neither enrols nor takes sign-ins: it would be a
// VM whose agent works in an empty folder, and whose bring finds nothing.
func TestAGuestWithoutTheFolderItWasGivenSaysSo(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	was, state := vmhost.BlockDevices, vmWorkState
	vmhost.BlockDevices, vmWorkState = filepath.Join(dir, "block"), filepath.Join(dir, "work.json")
	t.Cleanup(func() { vmhost.BlockDevices, vmWorkState = was, state })
	if err := os.MkdirAll(filepath.Join(vmhost.BlockDevices, "vdb"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmhost.BlockDevices, "vdb", "serial"), []byte("reet-in"), 0o600); err != nil {
		t.Fatal(err)
	}
	host, guest := net.Pipe()
	defer host.Close()
	old := vmOpenPort
	vmOpenPort = func(string) (io.ReadWriteCloser, error) { return guest, nil }
	t.Cleanup(func() { vmOpenPort = old })
	said := make(chan error, 1)
	go func() {
		_, err := vmhost.Serve(context.Background(), host, nil, func() (vmhost.Enrolment, error) {
			t.Error("it asked to enrol")
			return vmhost.Enrolment{}, errors.New("no")
		})
		said <- err
		host.Close()
	}()
	err = RunAgent([]string{"vm", "take-signins", "--port", "p", "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, io.Discard, "test")
	if err == nil || !strings.Contains(err.Error(), "could not unpack the folder") {
		t.Fatalf("take-signins = %v", err)
	}
	if err := <-said; !errors.Is(err, vmhost.ErrNoFolder) {
		t.Fatalf("the host heard %v", err)
	}
}

// A Unix socket stands for the guest's port, and the test is the host at its other end.
func guestPort(t *testing.T, give map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "port")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		if give == nil {
			io.Copy(io.Discard, conn) // a host with nothing to hand over
			return
		}
		vmhost.GiveSignIns(context.Background(), conn, give)
	}()
	old := vmOpenPort
	vmOpenPort = func(path string) (io.ReadWriteCloser, error) { return net.Dial("unix", path) }
	t.Cleanup(func() { vmOpenPort = old })
	return path
}

func TestAgentVMTakeSignInsWritesThemForTheGuestsUser(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "reet", "signins.json")
	enrolled := filepath.Join(t.TempDir(), "agent.json") // this guest is enrolled, and asks for its sign-ins alone
	if err := os.WriteFile(enrolled, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	take := func(port string, more ...string) (string, error) {
		var out bytes.Buffer
		// No enrolment file of root's: the unit that runs this has none.
		err := RunAgent(append([]string{"vm", "take-signins", "--port", port, "--to", to, "--for", me.Username, "--enrolment", enrolled}, more...), &out, "test")
		return out.String(), err
	}
	out, err := take(guestPort(t, nil), "--wait", "200ms")
	if err != nil || out != "REET-VM: no sign-ins came\n" {
		t.Fatalf("a host that hands nothing over: %q %v", out, err)
	}
	if _, err := os.Stat(to); !os.IsNotExist(err) {
		t.Fatalf("a file was written though nothing came: %v", err)
	}
	out, err = take(guestPort(t, map[string]string{"B_TOKEN": "hidden-one", "A_KEY": "hidden-two"}))
	if err != nil || out != "REET-VM: sign-ins A_KEY B_TOKEN\n" {
		t.Fatalf("take-signins: %q %v", out, err)
	}
	b, err := os.ReadFile(to)
	var got map[string]string
	if err != nil || json.Unmarshal(b, &got) != nil || len(got) != 2 || got["A_KEY"] != "hidden-two" || got["B_TOKEN"] != "hidden-one" {
		t.Fatalf("the file does not hold the two values: %v", err)
	}
	if info, _ := os.Stat(to); info.Mode().Perm() != 0o600 {
		t.Fatalf("the file's mode is %v", info.Mode().Perm())
	}
	if left, _ := os.ReadDir(filepath.Dir(to)); len(left) != 1 {
		t.Fatalf("beside the file: %d entries", len(left))
	}
	// Handed again at the next start, the new values replace the old whole.
	if out, err = take(guestPort(t, map[string]string{"A_KEY": "hidden-three"})); err != nil || out != "REET-VM: sign-ins A_KEY\n" {
		t.Fatalf("a second take: %q %v", out, err)
	}
	b, _ = os.ReadFile(to)
	if got = nil; json.Unmarshal(b, &got) != nil || len(got) != 1 || got["A_KEY"] != "hidden-three" {
		t.Fatalf("the second hand-over did not replace the first")
	}
	for _, bad := range [][]string{{"--for", "no-such-user-here"}, {"extra"}} {
		if out, err := take(guestPort(t, map[string]string{"A_KEY": "hidden-four"}), bad...); err == nil || strings.Contains(out+err.Error(), "hidden") {
			t.Fatalf("%v: %q %v", bad, out, err)
		}
	}
	if out, err := take(filepath.Join(t.TempDir(), "no-port"), "--wait", "200ms"); err == nil || out != "" {
		t.Fatalf("no port at all: %q %v", out, err)
	}
}

// enrollingHost is the host's end of a guest's port: it hands over give and,
// when asked, what enrol gives. It gives how the conversation went.
func enrollingHost(t *testing.T, give map[string]string, enrol func() (vmhost.Enrolment, error)) (string, func() vmhost.Served) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "port")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	done := make(chan vmhost.Served, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		served, _ := vmhost.Serve(ctx, conn, give, enrol)
		done <- served
	}()
	old := vmOpenPort
	vmOpenPort = func(path string) (io.ReadWriteCloser, error) { return net.Dial("unix", path) }
	t.Cleanup(func() { vmOpenPort = old })
	return path, func() vmhost.Served { return <-done }
}

// guestRuns replaces what a guest runs as its user, and says what it was
// asked to run and with which environment. The command that starts with
// fail fails.
func guestRuns(t *testing.T, fail string) *[]string {
	t.Helper()
	old := vmGuestRun
	t.Cleanup(func() { vmGuestRun = old })
	var ran []string
	vmGuestRun = func(_ context.Context, u *user.User, env []string, args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		ran = append(ran, u.Username+": "+command+" ["+strings.Join(env, " ")+"]")
		if fail != "" && strings.HasPrefix(command, fail) {
			// Long, with the code across where a long answer is cut: no part of it may be printed.
			return []byte(strings.Repeat("x", 3000) + aChildCode + strings.Repeat("y", 1980) + "\nit said why\n"), errors.New("exit status 1")
		}
		return nil, nil
	}
	return &ran
}

func TestAGuestEnrolsAtItsFirstBoot(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	port, served := enrollingHost(t, map[string]string{"A_KEY": "hidden"}, func() (vmhost.Enrolment, error) {
		return vmhost.Enrolment{Server: "https://reet.example", Code: aChildCode, AllowApply: true, YoloOff: true}, nil
	})
	ran := guestRuns(t, "")
	// The services a VM installs keep the shell and the locale they were installed with.
	passwd := filepath.Join(dir, "passwd")
	if err := os.WriteFile(passwd, []byte("other:x:1:1::/home/other:/bin/sh\n"+me.Username+":x:"+me.Uid+":"+me.Gid+"::"+me.HomeDir+":/usr/bin/zsh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldPasswd := vmPasswd
	vmPasswd = passwd
	t.Cleanup(func() { vmPasswd = oldPasswd })
	var out bytes.Buffer
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "REET-VM: enrolled\nREET-VM: sign-ins A_KEY\n" {
		t.Fatalf("the guest said %q", out.String())
	}
	env := "HOME=" + me.HomeDir + " USER=" + me.Username + " LOGNAME=" + me.Username + " SHELL=/usr/bin/zsh LANG=C.UTF-8 PATH=/usr/local/bin:/usr/bin:/bin XDG_RUNTIME_DIR=/run/user/" + me.Uid + " DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/" + me.Uid + "/bus"
	want := []string{
		me.Username + ": agent enroll --server https://reet.example --skip-terminal-setup --allow-apply [" + env + " REET_ENROL_CODE=" + aChildCode + "]",
		me.Username + ": agent terminal enable [" + env + "]",
		me.Username + ": agent terminal yolo off [" + env + "]",
		me.Username + ": agent service install [" + env + "]",
	}
	if !reflect.DeepEqual(*ran, want) {
		t.Fatalf("the guest ran:\n%s", strings.ReplaceAll(strings.Join(*ran, "\n"), aChildCode, "(the code)"))
	}
	if s := served(); !s.Asked || !s.Enrolled {
		t.Fatalf("the host heard %+v", s)
	}
	// A host that allows neither: no consent to file changes, and YOLO left as it is.
	port, _ = enrollingHost(t, nil, func() (vmhost.Enrolment, error) {
		return vmhost.Enrolment{Server: "https://reet.example", Code: aChildCode}, nil
	})
	*ran = nil
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &bytes.Buffer{}, "test"); err != nil {
		t.Fatal(err)
	}
	if len(*ran) != 3 || strings.Contains((*ran)[0], "--allow-apply") || strings.Contains(strings.Join(*ran, "\n"), "yolo") {
		t.Fatalf("with neither setting the guest ran %d commands", len(*ran))
	}
}

func TestAGuestThatIsEnrolledAsksForNoEnrolment(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	port, served := enrollingHost(t, map[string]string{"A_KEY": "hidden"}, func() (vmhost.Enrolment, error) {
		asked.Add(1)
		return vmhost.Enrolment{Server: "https://reet.example", Code: aChildCode}, nil
	})
	ran := guestRuns(t, "")
	var out bytes.Buffer
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if s := served(); out.String() != "REET-VM: sign-ins A_KEY\n" || len(*ran) != 0 || asked.Load() != 0 || s.Asked {
		t.Fatalf("an enrolled guest said %q, ran %d commands, and its host was asked %d times", out.String(), len(*ran), asked.Load())
	}
}

func TestAGuestSaysWhenItCouldNotEnrol(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	take := func(port string, more ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := RunAgent(append([]string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, more...), &out, "test"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), aChildCode) {
			t.Fatal("the guest printed its code")
		}
		return out.String()
	}
	// A step fails: the later ones do not run, the host is told, and sign-ins are taken all the same.
	hand := func() (vmhost.Enrolment, error) {
		return vmhost.Enrolment{Server: "https://reet.example", Code: aChildCode}, nil
	}
	said := func(out, first string) {
		t.Helper()
		if !strings.HasPrefix(out, first+"\n") || !strings.HasSuffix(out, "y\nit said why\nREET-VM: sign-ins A_KEY\n") || len(out) > 2200 {
			t.Fatalf("a failed step: %d bytes, starting %.80q", len(out), out)
		}
		for cut := 4; cut < len(aChildCode); cut++ {
			if strings.Contains(out, aChildCode[cut:]+"y") {
				t.Fatal("the guest printed the end of its code")
			}
		}
	}
	port, served := enrollingHost(t, map[string]string{"A_KEY": "hidden"}, hand)
	ran := guestRuns(t, "agent enroll")
	said(take(port), "REET-VM: not enrolled: enrolling failed")
	if s := served(); len(*ran) != 1 || !s.Asked || s.Enrolled || s.Unfinished {
		t.Fatalf("after enrolling failed the guest ran %d commands and its host heard %+v", len(*ran), s)
	}
	// A later step fails: the VM is enrolled, and says so.
	port, served = enrollingHost(t, map[string]string{"A_KEY": "hidden"}, hand)
	ran = guestRuns(t, "agent terminal enable")
	said(take(port), "REET-VM: enrolled, and not set up: turning terminal access on failed")
	if s := served(); len(*ran) != 2 || !s.Enrolled || !s.Unfinished {
		t.Fatalf("after a later step failed the guest ran %d commands and its host heard %+v", len(*ran), s)
	}
	// A host with none to hand over.
	port, _ = enrollingHost(t, map[string]string{"A_KEY": "hidden"}, nil)
	*ran = nil
	if out := take(port); out != "REET-VM: no enrolment came\nREET-VM: sign-ins A_KEY\n" || len(*ran) != 0 {
		t.Fatalf("a host with no enrolment: %q, %d commands", out, len(*ran))
	}
	// A host that says nothing at all: the guest stops asking and goes on.
	if out := take(guestPort(t, nil), "--wait", "200ms"); out != "REET-VM: no enrolment came\nREET-VM: no sign-ins came\n" || len(*ran) != 0 {
		t.Fatalf("a silent host: %q, %d commands", out, len(*ran))
	}
}

// reported waits for the report's first check, which runs apart from the read.
func reported(t *testing.T, report func() *terminalproto.VMHost) *terminalproto.VMHost {
	t.Helper()
	for range 400 {
		if r := report(); r != nil && !(len(r.Missing) == 1 && r.Missing[0] == vmChecking) {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no report")
	return nil
}

func TestTheVMReportSaysWhatStatusSays(t *testing.T) {
	config, h := vmMachine(t, "passt is not installed.", "There is no template yet.")
	report := vmHostReport(config)
	if r := report(); r != nil {
		t.Fatalf("a machine with VMs off reports %+v", r)
	}
	time.Sleep(50 * time.Millisecond)
	if r := report(); r != nil {
		t.Fatalf("a machine with VMs off reports %+v", r)
	}
	vmOK(t, config, "on")
	vmOK(t, config, "limits", "--cpus", "4", "--vms", "3")
	for _, name := range []string{"B_TOKEN", "A_KEY"} {
		typed(t, "hidden-value")
		vmOK(t, config, "signin", "set", name)
	}
	r := reported(t, report)
	if !reflect.DeepEqual(r.Missing, []string{"passt is not installed.", "There is no template yet."}) || !reflect.DeepEqual(r.SignIns, []string{"A_KEY", "B_TOKEN"}) {
		t.Fatalf("the report: %+v", r)
	}
	if r.MaxVMs != 3 || r.CPUs != 4 || r.MemoryMiB != 4096 || r.DiskGiB != 20 || r.TemplateAt != 0 || !r.Valid() {
		t.Fatalf("the report: %+v", r)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "hidden-value") {
		t.Fatalf("the report holds a value: %s", b)
	}
	// Settings are read at each call; the template's time is its file's.
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	made := time.Unix(1795000000, 0)
	if err := os.Chtimes(h.Template(), made, made); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "signin", "remove", "B_TOKEN")
	if r := reported(t, report); r.TemplateAt != 1795000000 || !reflect.DeepEqual(r.SignIns, []string{"A_KEY"}) {
		t.Fatalf("after a template and a removal: %+v", r)
	}
	vmOK(t, config, "off")
	if r := report(); r != nil {
		t.Fatalf("VMs turned off: %+v", r)
	}
}

// The check resolves the controller's name, which can take seconds; the
// machine's other switches are read in the same loop and must not wait.
func TestTheVMReportDoesNotWaitForItsCheck(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	release := make(chan struct{})
	var checks atomic.Int64
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string {
		checks.Add(1)
		<-release
		return []string{"qemu-img is not installed."}
	}
	report := vmHostReport(config)
	began := time.Now()
	// Until it answers the machine says that it is checking, and its limits: saying nothing would read as
	// VMs being off.
	for range 3 {
		if r := report(); r == nil || len(r.Missing) != 1 || r.Missing[0] != "It is still checking whether it can run VMs." || !r.Valid() {
			t.Fatalf("a report before its check answered: %+v", r)
		}
	}
	if took := time.Since(began); took > 500*time.Millisecond {
		t.Fatalf("the report waited %s for its check", took)
	}
	close(release)
	if r := reported(t, report); len(r.Missing) != 1 || r.Missing[0] != "qemu-img is not installed." {
		t.Fatalf("after the check: %+v", r)
	}
	if checks.Load() != 1 {
		t.Fatalf("%d checks ran for one answer", checks.Load())
	}
}

// An answer from before VMs were turned off says nothing about the machine
// they are turned on again on.
func TestTheVMReportForgetsItsAnswerWhileVMsAreOff(t *testing.T) {
	config, _ := vmMachine(t, "passt is not installed.")
	vmOK(t, config, "on")
	report := vmHostReport(config)
	if r := reported(t, report); len(r.Missing) != 1 {
		t.Fatalf("the first report: %+v", r)
	}
	vmOK(t, config, "off")
	if r := report(); r != nil {
		t.Fatalf("VMs turned off: %+v", r)
	}
	vmOK(t, config, "on")
	release := make(chan struct{})
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string { <-release; return nil }
	for range 3 {
		if r := report(); r == nil || len(r.Missing) != 1 || r.Missing[0] != vmChecking {
			t.Fatalf("an answer from before VMs were off: %+v", r)
		}
	}
	close(release)
	if r := reported(t, report); len(r.Missing) != 0 {
		t.Fatalf("after the new check: %+v", r)
	}
}

// A template made while an answer is kept is checked at once: the report
// never holds a template's time beside "there is no template".
func TestTheVMReportChecksAgainWhenTheTemplateChanges(t *testing.T) {
	config, h := vmMachine(t, "There is no template yet.")
	vmOK(t, config, "on")
	report := vmHostReport(config)
	if r := reported(t, report); len(r.Missing) != 1 || r.TemplateAt != 0 {
		t.Fatalf("the first report: %+v", r)
	}
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string { return nil }
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 400 {
		r := report()
		checking := r != nil && len(r.Missing) == 1 && r.Missing[0] == vmChecking
		if r != nil && r.TemplateAt != 0 && len(r.Missing) != 0 && !checking {
			t.Fatalf("a template's time beside a missing template: %+v", r)
		}
		if r != nil && r.TemplateAt != 0 && !checking {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no report of the new template")
}

// makeVM is a controller asking this machine for a VM, as the terminal
// connection hands the request over.
func makeVM(t *testing.T, ctx context.Context, config, name string) terminalproto.VMMakeResult {
	t.Helper()
	r := vmMake(config, "test")(ctx, terminalproto.VMMake{Name: name})
	// Whatever it says must be an answer the controller takes: one it refuses ends the machine's connection.
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-0000001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("an answer the controller would refuse: %+v", r)
	}
	return r
}

func vmFailed(detail string) terminalproto.VMMakeResult {
	return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: detail}
}

func TestAControllerMakesAVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "one")
	vmOK(t, config, "signin", "set", "A_KEY")
	asked := vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"vm-a.studio"}`)
	var handed []string
	var got vmhost.Enrolment
	vmServe = func(_ context.Context, _ *vmhost.Host, name string, values map[string]string, enrol func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		handed = append(handed, name+" A_KEY="+values["A_KEY"])
		e, err := enrol()
		got = e
		return vmhost.Served{Asked: true, Enrolled: err == nil, Refused: err}, nil
	}
	if r := makeVM(t, t.Context(), config, "vm-a"); r != (terminalproto.VMMakeResult{}) {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || !vms[0].Running {
		t.Fatalf("the VM: %+v", vms)
	}
	if len(*asked) != 1 || (*asked)[0] != `POST /api/v2/sync/vm-enrolments {"name":"vm-a"} `+testMachineID+" "+testMachineSecret {
		t.Fatalf("the controller was asked %v", *asked)
	}
	c := loaded(t, config)
	if got != (vmhost.Enrolment{Server: c.Server, Code: aChildCode, AllowApply: true, YoloOff: true}) || len(handed) != 1 || handed[0] != "vm-a A_KEY=one" {
		t.Fatalf("the guest was handed server %q, allowApply %v, yoloOff %v and %v", got.Server, got.AllowApply, got.YoloOff, handed)
	}
}

func TestAControllerIsDeniedAVMWhileVMsAreOff(t *testing.T) {
	config, h := vmMachine(t)
	denied := terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
	if r := makeVM(t, t.Context(), config, "vm-a"); r != denied {
		t.Fatalf("never turned on: %+v", r)
	}
	vmOK(t, config, "on")
	vmOK(t, config, "off")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != denied {
		t.Fatalf("turned off: %+v", r)
	}
	if r := makeVM(t, t.Context(), filepath.Join(t.TempDir(), "none.json"), "vm-a"); r != denied {
		t.Fatalf("with no enrolment to read: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("a VM was made: %+v", vms)
	}
}

func TestAVMIsNotMadeWhereOneCannotBeHosted(t *testing.T) {
	config, h := vmMachine(t, "This machine has no /dev/kvm.", "passt is not installed.")
	vmOK(t, config, "on")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != vmFailed("This machine cannot host VMs yet. This machine has no /dev/kvm. passt is not installed.") {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("a VM was made: %+v", vms)
	}
}

// What a machine says of a failure is its own words, and they are made fit to send.
func TestAFailureSentenceIsOneTheControllerAccepts(t *testing.T) {
	config, _ := vmMachine(t, "one\ntwo\x00\u2028", strings.Repeat("é", 400))
	vmOK(t, config, "on")
	r := makeVM(t, t.Context(), config, "vm-a")
	if r.Reason != terminalproto.VMMakeFailed || !strings.HasPrefix(r.Detail, "This machine cannot host VMs yet. one two") || len([]rune(r.Detail)) != terminalproto.MaxVMMakeDetail {
		t.Fatalf("the answer: %q, %d characters", r.Detail, len([]rune(r.Detail)))
	}
}

// A name the host already has is a VM somebody else made: a kept one may
// hold work. It is neither started nor, when this fails, removed.
func TestAControllerCannotRemakeAVMTheHostHas(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	want := vmFailed("This machine already has a VM called vm-a.")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != want {
		t.Fatalf("while it runs: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("the running VM: %+v", vms)
	}
	vmOK(t, config, "stop", "vm-a")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != want {
		t.Fatalf("while it is kept: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("the kept VM: %+v", vms)
	}
}

func TestALockedMachineMakesNoVM(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	// The lock goes on while the request waits its turn: the gate that refuses a locked machine has let it by.
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string {
		if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
			t.Error(err)
		}
		return nil
	}
	if r := makeVM(t, t.Context(), config, "vm-a"); r != vmFailed("This machine is locked. Run reet agent unlock first.") {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("a VM was made on a locked machine: %+v", vms)
	}
}

// A VM its controller cannot use is no use to anybody, and nobody else
// would remove it: whatever went wrong after it started, it is destroyed.
func TestAVMThatDoesNotEnrolIsDestroyed(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "one")
	vmOK(t, config, "signin", "set", "A_KEY")
	code := `{"code":"` + aChildCode + `","expiresAt":1,"host":"vm-a.studio"}`
	guest := func(said string, err error) {
		vmServe = func(_ context.Context, _ *vmhost.Host, _ string, _ map[string]string, enrol func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
			if said == "nothing" {
				return vmhost.Served{}, err
			}
			_, refused := enrol()
			return vmhost.Served{Asked: true, Enrolled: refused == nil && said != "failed", Unfinished: refused == nil && said == "unfinished", Refused: refused}, err
		}
	}
	for _, tc := range []struct {
		name       string
		status     int
		controller string
		said       string
		err        error
		want       string
	}{
		{"refused by the controller", 403, `{"error":"Only a machine enrolled with a code can have VMs."}`, "ok", nil, "vm-a was not enrolled: Only a machine enrolled with a code can have VMs."},
		{"handed one and could not use it", 200, code, "failed", nil, "vm-a was handed an enrolment and did not enrol."},
		{"enrolled and not set up", 200, code, "unfinished", nil, "vm-a enrolled and did not finish setting itself up."},
		{"enrolled and without its sign-ins", 200, code, "ok", context.DeadlineExceeded, "vm-a enrolled and did not take its sign-ins."},
		{"asked for nothing", 200, code, "nothing", nil, "vm-a did not ask to enrol. Its template was made before this reet could enrol VMs."},
		{"said nothing", 200, code, "nothing", context.DeadlineExceeded, "vm-a did not answer. Was its template made before this reet could enrol VMs?"},
	} {
		vmController(t, config, tc.status, tc.controller)
		guest(tc.said, tc.err)
		if r := makeVM(t, t.Context(), config, "vm-a"); r != vmFailed(tc.want) {
			t.Fatalf("%s: %+v", tc.name, r)
		}
		if vms, _ := h.List(); len(vms) != 0 {
			t.Fatalf("%s: the VM is still there: %+v", tc.name, vms)
		}
		if _, err := os.Stat(filepath.Join(h.Dir, "vm-a")); !os.IsNotExist(err) {
			t.Fatalf("%s: its disk is still there: %v", tc.name, err)
		}
	}
}

// The controller's connection ends, or its patience does, while the guest
// is still starting: the request's context is done, and so is the VM.
func TestAVMIsDestroyedWhenItsControllerStopsListening(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	ctx, cancel := context.WithCancel(t.Context())
	vmServe = func(ctx context.Context, _ *vmhost.Host, _ string, _ map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
			t.Errorf("the VM was not running while its guest was waited for: %+v", vms)
		}
		cancel()
		<-ctx.Done()
		return vmhost.Served{}, ctx.Err()
	}
	if r := makeVM(t, ctx, config, "vm-a"); r.Reason != terminalproto.VMMakeFailed {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("the VM is still there: %+v", vms)
	}
}

// An agent that is restarted, updated or killed while it makes a VM tells
// nobody, and QEMU outlives it. The VM carries a mark while it is being
// made, and the agent removes marked VMs when it next starts.
func TestAnAgentThatStartsRemovesTheVMItWasStillMaking(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "kept")
	mark := filepath.Join(h.Dir, "vm-a.making")
	// The agent's process ends while the guest is waited for: nothing after that line runs.
	vmServe = func(context.Context, *vmhost.Host, string, map[string]string, func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		if _, err := os.Stat(mark); err != nil {
			t.Errorf("the VM carries no mark while it is being made: %v", err)
		}
		runtime.Goexit()
		return vmhost.Served{}, nil
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		vmMake(config, "test")(context.Background(), terminalproto.VMMake{Name: "vm-a"})
	}()
	<-gone
	if vms, _ := h.List(); len(vms) != 2 || !vms[1].Running {
		t.Fatalf("before the agent starts again: %+v", vms)
	}
	// What starts with the agent: its terminal control.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Cleanup(func() { onAgentRestart(nil) })
	if terminalControl(ctx, config, loaded(t, config), "test") == nil {
		t.Fatal("no terminal control for a valid enrolment")
	}
	vms, _ := h.List()
	if len(vms) != 1 || vms[0].Name != "kept" || !vms[0].Running {
		t.Fatalf("after the agent started again: %+v", vms)
	}
	if _, err := os.Stat(mark); !os.IsNotExist(err) {
		t.Fatalf("the mark is still there: %v", err)
	}
}

// A mark is gone once the request is answered, made or not: only a VM
// nobody answered for is removed when the agent starts.
func TestAVMThatWasAnsweredForCarriesNoMark(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	marks := func() []string {
		found, _ := filepath.Glob(filepath.Join(h.Dir, "*.making"))
		return found
	}
	vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"vm-a.studio"}`)
	asking(t, "ok")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != (terminalproto.VMMakeResult{}) || len(marks()) != 0 {
		t.Fatalf("made: %+v, marks %v", r, marks())
	}
	asking(t, "failed")
	if r := makeVM(t, t.Context(), config, "vm-b"); r.Reason != terminalproto.VMMakeFailed || len(marks()) != 0 {
		t.Fatalf("not enrolled: %+v, marks %v", r, marks())
	}
	if r := makeVM(t, t.Context(), config, "vm-a"); r.Reason != terminalproto.VMMakeFailed || len(marks()) != 0 {
		t.Fatalf("a name the host has: %+v, marks %v", r, marks())
	}
	// And the VM that was made is not one a starting agent removes.
	vmSweepUnfinished(loaded(t, config))
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || !vms[0].Running {
		t.Fatalf("after a sweep: %+v", vms)
	}
}

// A directory the host does not list (a disk whose record is gone or cannot
// be read) is still somebody's VM: it is neither booted nor, when the
// request fails, removed. The check is made when the start has its turn.
func TestAControllerCannotTakeADirectoryTheHostDoesNotList(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	dir := filepath.Join(h.Dir, "vm-a")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "disk.qcow2"), []byte("work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("the host lists it: %+v", vms)
	}
	asking(t, "failed")
	if r := makeVM(t, t.Context(), config, "vm-a"); r != vmFailed("This machine already has a VM called vm-a.") {
		t.Fatalf("the answer: %+v", r)
	}
	if kept, err := os.ReadFile(filepath.Join(dir, "disk.qcow2")); err != nil || string(kept) != "work" {
		t.Fatalf("its disk: %q %v", kept, err)
	}
	if found, _ := filepath.Glob(filepath.Join(h.Dir, "*.making")); len(found) != 0 {
		t.Fatalf("marked for removal: %v", found)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("something was started in it: %v", entries)
	}
}

// A mark is only ever on a VM this request made: a name the host has is not
// left marked, and a VM that an earlier agent could not remove keeps its
// mark when its name is asked for again.
func TestAMarkIsOnlyOnAVMTheRequestMade(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	mark := vmMaking(h, "vm-a")
	if r := makeVM(t, t.Context(), config, "vm-a"); r.Reason != terminalproto.VMMakeFailed {
		t.Fatalf("a name the host has: %+v", r)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("a VM the host has was left marked")
	}
	// One an earlier agent left marked stays marked.
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := makeVM(t, t.Context(), config, "vm-a"); r.Reason != terminalproto.VMMakeFailed {
		t.Fatalf("a marked name: %+v", r)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("its mark was removed:", err)
	}
}

func endVM(t *testing.T, config, name string, keep bool) terminalproto.VMEndResult {
	t.Helper()
	r := vmEnd(config)(t.Context(), terminalproto.VMEnd{Name: name, Keep: keep})
	// As with making one: an answer the controller refuses ends the machine's connection.
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-0000001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("an answer the controller would refuse: %+v", r)
	}
	return r
}

func TestAControllerDestroysAVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	vmOK(t, config, "start", "vm-b")
	// A mark a make left behind goes with its VM.
	if err := os.WriteFile(vmMaking(h, "vm-a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := endVM(t, config, "vm-a", false); r != (terminalproto.VMEndResult{}) {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-b" || !vms[0].Running {
		t.Fatalf("what is left: %+v", vms)
	}
	if _, err := os.Stat(filepath.Join(h.Dir, "vm-a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("its disk is still there:", err)
	}
	if _, err := os.Stat(vmMaking(h, "vm-a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("its mark is still there:", err)
	}
}

func TestAControllerShutsAVMDownAndKeepsItsDisk(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	// The answer says what the kept disk takes, for the person who is to decide about it.
	if err := os.WriteFile(filepath.Join(h.Dir, "vm-a", "disk.qcow2"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := endVM(t, config, "vm-a", true); r.Reason != "" || r.DiskBytes < 4096 || r.DiskBytes > 64<<10 {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || vms[0].Running {
		t.Fatalf("the kept VM: %+v", vms)
	}
	// Shut down already, it is done again.
	if r := endVM(t, config, "vm-a", true); r.Reason != "" || r.DiskBytes < 4096 || r.DiskBytes > 64<<10 {
		t.Fatalf("a second time: %+v", r)
	}
	// One the machine does not have is ended already, and has no size.
	if r := endVM(t, config, "vm-none", true); r != (terminalproto.VMEndResult{}) {
		t.Fatalf("a VM that is not there: %+v", r)
	}
}

// A destroy waits its turn behind a start. A lock taken in that wait keeps
// the VM: the lock is read again once the destroy has the VMs to itself.
func TestALockTakenWhileADestroyWaitsKeepsTheVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	turn, err := filelock.Acquire(filepath.Join(h.Dir, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	answer := make(chan terminalproto.VMEndResult, 1)
	go func() { answer <- vmEnd(config)(context.Background(), terminalproto.VMEnd{Name: "vm-a"}) }()
	// Long enough for the request to have read the settings and be waiting.
	time.Sleep(500 * time.Millisecond)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	turn.Close()
	want := terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine is locked. Run reet agent unlock first."}
	if r := <-answer; r != want {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("the VM: %+v", vms)
	}
}

// A controller that asks twice, or after the owner removed it by hand, is
// told it is done: what it asked for is so.
func TestEndingAVMThatIsGoneIsDone(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	for _, keep := range []bool{false, true} {
		if r := endVM(t, config, "vm-a", keep); r != (terminalproto.VMEndResult{}) {
			t.Fatalf("keep %v: %+v", keep, r)
		}
	}
}

// The gate refuses a destroy on a locked machine; a lock taken since is
// read here. Shutting one down is what a lock itself does.
func TestALockedMachineDestroysNoVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	want := terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine is locked. Run reet agent unlock first."}
	if r := endVM(t, config, "vm-a", false); r != want {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("the VM: %+v", vms)
	}
	if r := endVM(t, config, "vm-a", true); r.Reason != "" {
		t.Fatalf("shut down while locked: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("the VM after: %+v", vms)
	}
}

// Off stops new VMs. The ones the machine has are still ended.
func TestAVMIsEndedWhileVMsAreOff(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.On = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := endVM(t, config, "vm-a", false); r != (terminalproto.VMEndResult{}) {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("what is left: %+v", vms)
	}
}

func TestAVMThatCannotBeEndedSaysWhy(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	vmHostFor = func(agentConfig) (*vmhost.Host, error) { return nil, errors.New("no\u2028home\x00 here") }
	want := terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "no home  here"}
	if r := endVM(t, config, "vm-a", false); r != want {
		t.Fatalf("the answer: %+q", r.Detail)
	}
	if r := vmEnd(filepath.Join(t.TempDir(), "none.json"))(t.Context(), terminalproto.VMEnd{Name: "vm-a"}); r != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}) {
		t.Fatalf("unreadable settings: %+v", r)
	}
}

// bringing replaces Land for a test: it records what it was asked once the VM had stopped, and answers what it is given.
func bringing(t *testing.T, h *vmhost.Host, landed vmhost.Landed, err error) *[]string {
	t.Helper()
	old := vmLand
	t.Cleanup(func() { vmLand = old })
	var asked []string
	vmLand = func(_ context.Context, out, dir, vm string) (vmhost.Landed, error) {
		if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
			t.Errorf("work was landed from a VM that had not stopped: %+v", vms)
		}
		asked = append(asked, out, dir, vm)
		return landed, err
	}
	return &asked
}

func bringVM(t *testing.T, config, name, dir string) terminalproto.VMEndResult {
	t.Helper()
	r := vmEnd(config)(t.Context(), terminalproto.VMEnd{Name: name, Bring: &terminalproto.VMBring{Dir: dir}})
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-0000001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("an answer the controller would refuse: %+v", r)
	}
	return r
}

func TestABringLandsTheWorkThenDestroysTheVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	asked := bringing(t, h, vmhost.Landed{Branch: "reet/vm-vm-a", Files: 2, Names: []string{"a.go", "b.go"}}, nil)
	want := terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: "reet/vm-vm-a", Files: 2, Names: []string{"a.go", "b.go"}}}
	if r := bringVM(t, config, "vm-a", folder); !reflect.DeepEqual(r, want) {
		t.Fatalf("the answer: %+v", r)
	}
	resolved, _ := filepath.EvalSymlinks(folder)
	if want := []string{filepath.Join(h.Dir, "vm-a", "out.raw"), resolved, "vm-a"}; !reflect.DeepEqual(*asked, want) {
		t.Fatalf("Land was asked %q, want %q", *asked, want)
	}
	if _, err := os.Stat(filepath.Join(h.Dir, "vm-a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the VM directory is still there:", err)
	}
}

func TestABringThatCannotLandKeepsTheVM(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	home := loaded(t, config).Home
	folder := filepath.Join(home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	const kept = " The VM is kept: start it again on Machines."
	sentence := "Nothing came back from reet microVM vm-a to " + folder + ", as the work could not be read."
	asked := bringing(t, h, vmhost.Landed{}, errors.New(sentence))
	if r := bringVM(t, config, "vm-a", folder); r != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: sentence + kept}) {
		t.Fatalf("the answer: %+v", r)
	}
	// A folder that has gone is said where it was looked for, and nothing is landed; nor is anything landed beside home.
	for _, dir := range []string{filepath.Join(home, "gone"), home} {
		want := dir + " is not a project folder in this machine's home, so the work of reet microVM vm-a was not brought back." + kept
		if r := bringVM(t, config, "vm-a", dir); r != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: want}) {
			t.Fatalf("%s: %+v", dir, r)
		}
	}
	if len(*asked) != 3 {
		t.Fatalf("Land was asked %d times, want once", len(*asked)/3)
	}
	// A long sentence is cut to make room for the kept one.
	asked = bringing(t, h, vmhost.Landed{}, errors.New(strings.Repeat("x", 400)))
	if r := bringVM(t, config, "vm-a", folder); len(r.Detail) != terminalproto.MaxVMMakeDetail || !strings.HasSuffix(r.Detail, kept) {
		t.Fatalf("a long sentence: %q", r.Detail)
	}
	// A lock refuses it, as a destroy is refused.
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := bringVM(t, config, "vm-a", folder); r != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine is locked. Run reet agent unlock first."}) {
		t.Fatalf("on a locked machine: %+v", r)
	}
	if len(*asked) != 3 {
		t.Fatalf("Land was asked %d times, want once", len(*asked)/3)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || vms[0].Running {
		t.Fatalf("the kept VM: %+v", vms)
	}
}

// Land's own sentence that the VM can be started again is not said twice.
func TestABringSaysStartAgainOnce(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	sentence := "Nothing came back from reet microVM vm-a to " + folder + ", as the work could not be read. Start the VM again on Machines to give its work back."
	bringing(t, h, vmhost.Landed{}, errors.New(sentence))
	if r := bringVM(t, config, "vm-a", folder); r.Detail != sentence+" The VM is kept." {
		t.Fatalf("the answer: %q", r.Detail)
	}
}

// A VM that had no work to bring back and could not be removed says so, with no empty place for the work.
func TestABringWithNoWorkThatCannotRemoveTheVMSaysSo(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	old := vmLand
	t.Cleanup(func() { vmLand = old })
	vmLand = func(context.Context, string, string, string) (vmhost.Landed, error) {
		// A lock taken while the work was landed refuses the destroy.
		if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
			t.Fatal(err)
		}
		return vmhost.Landed{}, nil
	}
	want := "reet microVM vm-a had no work to bring back, and the VM could not be removed: This machine is locked. Run reet agent unlock first."
	if r := bringVM(t, config, "vm-a", folder); r.Detail != want {
		t.Fatalf("the answer: %q", r.Detail)
	}
}

// The folder is checked before the VM is stopped: a bring to a folder that cannot take the work leaves the VM running.
func TestABringToAFolderThatCannotTakeTheWorkLeavesTheVMRunning(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	asked := bringing(t, h, vmhost.Landed{}, nil)
	gone := filepath.Join(loaded(t, config).Home, "gone")
	if r := bringVM(t, config, "vm-a", gone); !strings.HasPrefix(r.Detail, gone+" is not a project folder") {
		t.Fatalf("the answer: %q", r.Detail)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running || len(*asked) != 0 {
		t.Fatalf("the VM after a refused bring: %+v, Land asked %q", vms, *asked)
	}
}

// While a bring is under way the VM cannot be started from the machine's own command; a mark left by an agent that
// was stopped part way is cleared when it next starts.
func TestAStartIsRefusedWhileABringIsUnderWay(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	vmOK(t, config, "start", "vm-a")
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	old := vmLand
	t.Cleanup(func() { vmLand = old })
	var during error
	vmLand = func(context.Context, string, string, string) (vmhost.Landed, error) {
		_, during = vm(t, config, "start", "vm-a")
		return vmhost.Landed{}, errors.New("not landed")
	}
	bringVM(t, config, "vm-a", folder)
	if want := "vm-a is bringing its work back to its folder. Start it once that has finished."; during == nil || during.Error() != want {
		t.Fatalf("a start during the bring: %v", during)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("the kept VM: %+v", vms)
	}
	if _, err := vm(t, config, "start", "vm-a"); err != nil {
		t.Fatalf("a start after the bring: %v", err)
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "vm-a.bringing"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	vmSweepUnfinished(loaded(t, config))
	if _, err := os.Lstat(filepath.Join(h.Dir, "vm-a.bringing")); !os.IsNotExist(err) {
		t.Fatalf("a starting agent kept a bring's mark: %v", err)
	}
}

const vmReady = "Ready. In reet, choose Start an agent, then Runs: In a reet microVM.\n"

// With terminal access off the machine starts no session at all, so no command
// may call it ready.
func TestAgentVMIsNotReadyWithTerminalAccessOff(t *testing.T) {
	config, _ := vmMachine(t)
	if err := editAgentConfig(config, func(c *agentConfig) error { c.TerminalEnabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"on", "status"} {
		out := vmOK(t, config, command)
		if strings.Contains(out, "Ready.") || !strings.HasSuffix(out, "Terminal access is off, and a VM is for a session. reet agent terminal setup turns it on.\n") {
			t.Fatalf("%s with terminal access off:\n%s", command, out)
		}
	}
}

func TestAgentVMOnSaysWhatIsNext(t *testing.T) {
	config, _ := vmMachine(t, "There is no template yet.")
	if out := vmOK(t, config, "status"); !strings.HasSuffix(out, "Next: reet agent vm setup turns VMs on and walks through the rest, a step at a time.\n") {
		t.Fatalf("status while VMs are off: %q", out)
	}
	out := vmOK(t, config, "on")
	if !strings.HasSuffix(out, "Next: reet agent vm setup walks through what is missing, a step at a time.\n") || strings.Contains(out, "Ready.") {
		t.Fatalf("on with something missing: %q", out)
	}
	config, _ = vmMachine(t)
	out = vmOK(t, config, "on")
	if !strings.Contains(out, "reet agent vm signin set GH_TOKEN hands one.\n") || !strings.HasSuffix(out, vmReady) {
		t.Fatalf("on with nothing missing: %q", out)
	}
	typed(t, "ghp_hidden-value\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	if out := vmOK(t, config, "on"); out != "VMs are on for studio.\n"+vmReady {
		t.Fatalf("on with a token handed: %q", out)
	}
	if out := vmOK(t, config, "off"); strings.Contains(out, "Next:") || strings.Contains(out, "Ready.") {
		t.Fatalf("off: %q", out)
	}
}

func TestAgentVMPrepareRemembersItsAgent(t *testing.T) {
	config, _ := vmMachine(t)
	preparing(t)
	vmOK(t, config, "on")
	noAgent := "The template has no agent that reet installed. reet agent vm prepare --agent claude builds one with Claude Code.\n"
	if out := vmOK(t, config, "status"); strings.Contains(out, noAgent) {
		t.Fatalf("a template nothing is known of was called one with no agent: %q", out)
	}
	if loaded(t, config).VMs.TemplateFenceable {
		t.Fatal("a template nothing is known of was called fenceable")
	}
	if out := vmOK(t, config, "prepare"); !strings.Contains(out, noAgent) || !strings.HasSuffix(out, vmReady) {
		t.Fatalf("prepare with no agent: %q", out)
	}
	// A template reet made has the bridge a fenced VM needs; one put there by hand may not.
	if c := loaded(t, config); c.VMs.TemplateAgent != "none" || !c.VMs.TemplateFenceable || !c.VMs.TemplateCopies {
		t.Fatalf("stored %+v", c.VMs)
	}
	for _, mode := range []string{"status", "on"} {
		if out := vmOK(t, config, mode); !strings.Contains(out, noAgent) {
			t.Fatalf("%s after a template with no agent: %q", mode, out)
		}
	}
	out := vmOK(t, config, "prepare", "--agent", "claude")
	if strings.Contains(out, noAgent) || !strings.Contains(out, "reet agent vm signin set ANTHROPIC_API_KEY hands it a key.\n") {
		t.Fatalf("prepare with Claude Code: %q", out)
	}
	if c := loaded(t, config); c.VMs.TemplateAgent != "claude" || !c.VMs.On {
		t.Fatalf("stored %+v", c.VMs)
	}
	typed(t, "sk-hidden-value")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	if out := vmOK(t, config, "status"); strings.Contains(out, "ANTHROPIC_API_KEY hands") {
		t.Fatalf("status with a key handed: %q", out)
	}
}

func TestAgentVMMistypedCommandIsCorrected(t *testing.T) {
	config, _ := vmMachine(t)
	for typedMode, want := range map[string]string{
		"prep":   `reet agent vm has no "prep". Did you mean prepare? reet agent vm help lists every command.`,
		"enable": `reet agent vm has no "enable". reet agent vm help lists every command.`,
	} {
		if _, err := vm(t, config, typedMode); err == nil || err.Error() != want {
			t.Fatalf("%s: %v", typedMode, err)
		}
	}
}

// againVM is a controller asking this machine to start a VM it kept.
func againVM(t *testing.T, config, name string) terminalproto.VMMakeResult {
	t.Helper()
	r := vmMake(config, "test")(t.Context(), terminalproto.VMMake{Name: name, Again: true})
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-0000001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("an answer the controller would refuse: %+v", r)
	}
	return r
}

// keptVM is a machine with VMs on, one sign-in and a VM called vm-a that its
// controller had shut down. handed is what each later boot was served.
func keptVM(t *testing.T) (config string, h *vmhost.Host, asked, handed *[]string) {
	t.Helper()
	onLinux(t)
	config, h = vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "one")
	vmOK(t, config, "signin", "set", "A_KEY")
	vmOK(t, config, "start", "vm-a")
	if r := endVM(t, config, "vm-a", true); r.Reason != "" {
		t.Fatalf("keeping it: %+v", r)
	}
	asked = vmController(t, config, 200, `{"code":"`+aChildCode+`","expiresAt":1,"host":"vm-a.studio"}`)
	handed = &[]string{}
	// A VM that is enrolled already asks for no enrolment.
	vmServe = func(_ context.Context, _ *vmhost.Host, name string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		*handed = append(*handed, name+" A_KEY="+values["A_KEY"])
		return vmhost.Served{}, nil
	}
	return config, h, asked, handed
}

func TestAControllerStartsAKeptVMAgain(t *testing.T) {
	config, h, asked, handed := keptVM(t)
	if r := againVM(t, config, "vm-a"); r != (terminalproto.VMMakeResult{}) {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || !vms[0].Running {
		t.Fatalf("the VM: %+v", vms)
	}
	// Its sign-ins were in memory only, so it is handed them again; it spends no enrolment code.
	if len(*handed) != 1 || (*handed)[0] != "vm-a A_KEY=one" || len(*asked) != 0 {
		t.Fatalf("handed %v, the controller was asked %v", *handed, *asked)
	}
	// Running already, it is done: nothing is handed twice.
	if r := againVM(t, config, "vm-a"); r != (terminalproto.VMMakeResult{}) || len(*handed) != 1 {
		t.Fatalf("a second time: %+v, handed %v", r, *handed)
	}
	if _, err := os.Stat(vmMaking(h, "vm-a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a VM that was kept was marked as one being made:", err)
	}
}

func TestStartingAgainNeverMakesAVM(t *testing.T) {
	config, h, _, handed := keptVM(t)
	if r := againVM(t, config, "vm-b"); r != vmFailed("This machine has no VM called vm-b.") {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || vms[0].Running || len(*handed) != 0 {
		t.Fatalf("what the machine has: %+v, handed %v", vms, *handed)
	}
}

// A VM that boots and does not take its sign-ins is of no use to a session.
// It is shut down again, so that it is still what its controller calls it:
// kept. It is never destroyed for that.
func TestAKeptVMThatDoesNotTakeItsSignInsIsShutDownAgain(t *testing.T) {
	config, h, _, _ := keptVM(t)
	vmServe = func(context.Context, *vmhost.Host, string, map[string]string, func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		return vmhost.Served{}, context.DeadlineExceeded
	}
	want := vmFailed("vm-a started and did not take its sign-ins, so it was shut down again.")
	if r := againVM(t, config, "vm-a"); r != want {
		t.Fatalf("the answer: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "vm-a" || vms[0].Running {
		t.Fatalf("the VM: %+v", vms)
	}
}

func TestNoKeptVMIsStartedWhileLockedOrWithVMsOff(t *testing.T) {
	config, h, _, handed := keptVM(t)
	vmOK(t, config, "off")
	if r := againVM(t, config, "vm-a"); r != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}) {
		t.Fatalf("with VMs off: %+v", r)
	}
	vmOK(t, config, "on")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Locked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := againVM(t, config, "vm-a"); r != vmFailed("This machine is locked. Run reet agent unlock first.") {
		t.Fatalf("while locked: %+v", r)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running || len(*handed) != 0 {
		t.Fatalf("the VM: %+v, handed %v", vms, *handed)
	}
}

// VM only is the owner's switch, set on the machine: agents run in VMs there and nowhere else.
func TestAgentVMOnlyIsSetOnTheMachine(t *testing.T) {
	config, _ := vmMachine(t)
	// With VMs off it would leave the machine with nowhere to run an agent.
	if _, err := vm(t, config, "only", "on"); err == nil || !strings.Contains(err.Error(), "reet agent vm on") {
		t.Fatalf("only on with VMs off: %v", err)
	}
	vmOK(t, config, "on")
	if hostAgents(config)() != nil {
		t.Fatal("agents on the host were refused before VM only was set")
	}
	want := "studio now starts agents in VMs only. Agents already running on it keep running; shells and desks still open there.\n"
	if out := vmOK(t, config, "only", "on"); out != want {
		t.Fatalf("only on: %q", out)
	}
	if c := loaded(t, config); c.VMs == nil || !c.VMs.Only || !c.VMs.On {
		t.Fatalf("only was not saved: %+v", c.VMs)
	}
	if hostAgents(config)() == nil {
		t.Fatal("agents on the host are still allowed")
	}
	if report := vmHostReport(config)(); report == nil || !report.Only {
		t.Fatalf("the report does not say VM only: %+v", report)
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "VM only: on\n") {
		t.Fatalf("status: %q", out)
	}
	// Turning VMs off leaves the switch as it is, and says what that means.
	if out := vmOK(t, config, "off"); !strings.Contains(out, "VM only is still on, so studio starts no agent at all") {
		t.Fatalf("off with VM only: %q", out)
	}
	if hostAgents(config)() == nil {
		t.Fatal("turning VMs off let agents back on the host")
	}
	if out := vmOK(t, config, "only", "off"); out != "studio starts agents on itself again.\n" {
		t.Fatalf("only off: %q", out)
	}
	if hostAgents(config)() != nil {
		t.Fatal("agents on the host are still refused")
	}
	for _, args := range [][]string{{"only"}, {"only", "maybe"}, {"only", "on", "extra"}} {
		if _, err := vm(t, config, args...); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}

// A machine whose settings cannot be read starts no agent on itself: the switch may be on.
func TestAnUnreadableConfigRefusesAgentsOnTheHost(t *testing.T) {
	if hostAgents(filepath.Join(t.TempDir(), "missing.json"))() == nil {
		t.Fatal("an unreadable config allowed agents on the host")
	}
}

// fencedGuest makes this a fenced VM's guest whose files are under a root of
// its own, and gives that root and what was run there as root.
func fencedGuest(t *testing.T) (root string, commands *[]string) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "hosts"), []byte("127.0.0.1 localhost\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	port := filepath.Join(t.TempDir(), "reet.1")
	if err := os.WriteFile(port, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	oldPort, oldRoot, oldCommand := vmhost.FencePort, vmGuestRoot, vmGuestCommand
	t.Cleanup(func() { vmhost.FencePort, vmGuestRoot, vmGuestCommand = oldPort, oldRoot, oldCommand })
	vmhost.FencePort, vmGuestRoot = port, root
	var ran []string
	vmGuestCommand = func(name string, args ...string) error {
		ran = append(ran, strings.Join(append([]string{name}, args...), " "))
		return nil
	}
	return root, &ran
}

func TestTakeSigninsInAFencedGuestWritesTheProxyEnvironmentBeforeEnrolling(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	root, commands := fencedGuest(t)
	dropIns := []string{filepath.Join(root, "etc/systemd/system.conf.d/reet-fence.conf"), filepath.Join(root, "etc/systemd/user.conf.d/reet-fence.conf")}
	want := "[Manager]\nDefaultEnvironment=" + strings.Join(vmhost.FenceEnv, " ") + "\n"
	var atAsk []string
	port, served := enrollingHost(t, map[string]string{"A_KEY": "hidden"}, func() (vmhost.Enrolment, error) {
		for _, f := range dropIns {
			b, _ := os.ReadFile(f)
			atAsk = append(atAsk, string(b))
		}
		return vmhost.Enrolment{Server: "https://reet.example", Code: aChildCode}, nil
	})
	ran := guestRuns(t, "")
	reexecFirst := false
	inner := vmGuestRun
	vmGuestRun = func(ctx context.Context, u *user.User, env []string, args ...string) ([]byte, error) {
		reexecFirst = reexecFirst || reflect.DeepEqual(*commands, []string{"systemctl daemon-reexec"})
		return inner(ctx, u, env, args...)
	}
	dir := t.TempDir()
	take := []string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}
	var out bytes.Buffer
	if err := RunAgent(take, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if s := served(); !s.Enrolled || out.String() != "REET-VM: enrolled\nREET-VM: sign-ins A_KEY\n" {
		t.Fatalf("the guest said %q, and its host heard %+v", out.String(), s)
	}
	if !reflect.DeepEqual(atAsk, []string{want, want}) || !reexecFirst {
		t.Fatalf("when enrolment was asked for, the drop-ins held %q, and systemd was re-run: %v", atAsk, reexecFirst)
	}
	// Enrolling is the guest's first reach for its controller, which it has only by the bridge.
	if !strings.Contains((*ran)[0], " HTTPS_PROXY=http://127.0.0.1:3128 ") {
		t.Fatalf("enrolled with %s", strings.ReplaceAll((*ran)[0], aChildCode, "(the code)"))
	}
	if !reflect.DeepEqual(*commands, []string{"systemctl daemon-reexec"}) {
		t.Fatalf("ran %q", *commands)
	}
	// At the next start nothing is added twice.
	if err := os.WriteFile(filepath.Join(dir, "agent.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	port, _ = enrollingHost(t, map[string]string{"A_KEY": "hidden"}, nil)
	take[3] = port
	if err := RunAgent(take, &bytes.Buffer{}, "test"); err != nil {
		t.Fatal(err)
	}
	hosts, _ := os.ReadFile(filepath.Join(root, "etc", "hosts"))
	if string(hosts) != "127.0.0.1 localhost\n127.0.1.1 "+hostname+"\n" {
		t.Fatalf("/etc/hosts holds %q", hosts)
	}
	// sudo starts root's environment afresh and apt reads none of it, so both are told of the bridge.
	var names []string
	for _, entry := range vmhost.FenceEnv {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)
	}
	for p, want := range map[string]string{
		"etc/sudoers.d/reet-fence":        "Defaults env_keep += \"" + strings.Join(names, " ") + "\"\n",
		"etc/apt/apt.conf.d/90reet-fence": "Acquire::http::Proxy \"http://127.0.0.1:3128/\";\nAcquire::https::Proxy \"http://127.0.0.1:3128/\";\n",
	} {
		if b, err := os.ReadFile(filepath.Join(root, p)); err != nil || string(b) != want {
			t.Fatalf("%s holds %q (%v)", p, b, err)
		}
	}
	if fi, err := os.Stat(filepath.Join(root, "etc/sudoers.d/reet-fence")); err != nil || fi.Mode().Perm() != 0o440 {
		t.Fatalf("the sudoers file: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(root, "etc/sudoers.d/*")); len(left) != 1 {
		t.Fatalf("etc/sudoers.d holds %q", left)
	}
	for _, f := range dropIns {
		if b, _ := os.ReadFile(f); string(b) != want {
			t.Fatalf("%s holds %q", f, b)
		}
	}
}

func TestTheHandedAuthorityIsInstalledAndNotHandedOn(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	root, commands := fencedGuest(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(dir, "signins.json")
	take := func(give map[string]string) (string, error) {
		var out bytes.Buffer
		err := RunAgent([]string{"vm", "take-signins", "--port", guestPort(t, give), "--to", to, "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &out, "test")
		return out.String(), err
	}
	ca, err := vmegress.NewCA(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out, err := take(map[string]string{"A_KEY": "hidden", "REET_EGRESS_CA": base64.StdEncoding.EncodeToString(ca.CertPEM)})
	if err != nil || out != "REET-VM: sign-ins A_KEY\n" {
		t.Fatalf("take-signins: %q %v", out, err)
	}
	crt := filepath.Join(root, "usr/local/share/ca-certificates/reet-vm-proxy.crt")
	if b, err := os.ReadFile(crt); err != nil || !bytes.Equal(b, ca.CertPEM) {
		t.Fatalf("the authority was not installed: %v", err)
	}
	if info, _ := os.Stat(crt); info.Mode().Perm() != 0o644 {
		t.Fatalf("the authority's mode is %v", info.Mode().Perm())
	}
	if !reflect.DeepEqual(*commands, []string{"systemctl daemon-reexec", "update-ca-certificates"}) {
		t.Fatalf("ran %q", *commands)
	}
	b, _ := os.ReadFile(to)
	var got map[string]string
	if json.Unmarshal(b, &got) != nil || !reflect.DeepEqual(got, map[string]string{"A_KEY": "hidden"}) {
		t.Fatalf("the sign-ins file holds %d values", len(got))
	}
	for _, bad := range []string{"not-base64!", base64.StdEncoding.EncodeToString([]byte("not a certificate"))} {
		out, err := take(map[string]string{"A_KEY": "hidden", "REET_EGRESS_CA": bad})
		if err == nil || err.Error() != "The authority this VM was handed for its proxy is not a certificate." || out != "" {
			t.Fatalf("a bad authority: %q %v", out, err)
		}
	}
}

type roundTrips func(*http.Request) (*http.Response, error)

func (f roundTrips) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A fenced guest's reet is its template's, which follows the host's.
func TestAFencedGuestDoesNotUpdateItself(t *testing.T) {
	fencedGuest(t)
	var asked atomic.Int32
	old := longHTTPClient
	longHTTPClient = &http.Client{Transport: roundTrips(func(*http.Request) (*http.Response, error) {
		asked.Add(1)
		return nil, errors.New("no network here")
	})}
	t.Cleanup(func() { longHTTPClient = old })
	var reported []string
	_, _, err := updateAgentBinary(context.Background(), filepath.Join(t.TempDir(), "agent.json"), "job", "latest", "v1.0.0", func(stage, detail string) {
		reported = append(reported, detail)
	})
	if err == nil || err.Error() != "A fenced VM's reet follows its template and is not updated in place." || asked.Load() != 0 || len(reported) != 0 {
		t.Fatalf("updating: %v, %d requests, said %q", err, asked.Load(), reported)
	}
}

// The agent's service starts with a clean environment, and net/http reads the proxy once: a fenced guest's agent
// names its bridge before anything else is done.
func TestAFencedGuestsAgentNamesItsBridgeFirst(t *testing.T) {
	for _, entry := range vmhost.FenceEnv {
		name, _, _ := strings.Cut(entry, "=")
		t.Setenv(name, "") // restored afterwards
		os.Unsetenv(name)
	}
	run := []string{"run", "--config", filepath.Join(t.TempDir(), "none.json")}
	if err := RunAgent(run, io.Discard, "test"); err == nil || os.Getenv("HTTPS_PROXY") != "" {
		t.Fatalf("unfenced: %v, HTTPS_PROXY %q", err, os.Getenv("HTTPS_PROXY"))
	}
	fencedGuest(t)
	// It fails at once, on a machine with no enrolment: it asked to restart with the environment before that.
	before := restartsAsked
	if err := RunAgent(run, io.Discard, "test"); err == nil || restartsAsked != before+1 {
		t.Fatalf("ran with no enrolment, or asked for %d restarts: %v", restartsAsked-before, err)
	}
	for _, entry := range vmhost.FenceEnv {
		if name, value, _ := strings.Cut(entry, "="); os.Getenv(name) != value {
			t.Fatalf("%s is %q", name, os.Getenv(name))
		}
	}
}

// A VM started unfenced from a fenceable template has no port for its bridge, which then stops without failing.
func TestTheBridgeStopsCleanlyWithNoPort(t *testing.T) {
	oldPort, oldWait := vmBridgePort, vmBridgeWait
	t.Cleanup(func() { vmBridgePort, vmBridgeWait = oldPort, oldWait })
	vmBridgePort, vmBridgeWait = filepath.Join(t.TempDir(), "reet.1"), 50*time.Millisecond
	started := time.Now()
	if err := RunAgent([]string{"vm", "bridge"}, io.Discard, "test"); err != nil || time.Since(started) > 5*time.Second {
		t.Fatalf("the bridge: %v after %v", err, time.Since(started))
	}
}

// guestFiles is the authority, the drop-ins and the sudo and apt settings under root, by whether each is there.
func guestFiles(root string) []bool {
	var there []bool
	for _, p := range append(append([]string{vmFenceCA}, vmFenceDropIns...), "etc/sudoers.d/reet-fence", "etc/apt/apt.conf.d/90reet-fence") {
		_, err := os.Stat(filepath.Join(root, p))
		there = append(there, err == nil)
	}
	return there
}

// udev links the fence's port a moment into the boot, maybe after take-signins has started: the kernel's name for
// it is enough, and it is read once the guest's channel is open.
func TestAFencedGuestWhosePortIsNotLinkedYetIsStillFenced(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	root, commands := fencedGuest(t)
	if err := os.Remove(vmhost.FencePort); err != nil {
		t.Fatal(err)
	}
	oldNames := vmhost.PortNames
	t.Cleanup(func() { vmhost.PortNames = oldNames })
	vmhost.PortNames = t.TempDir()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	ca, err := vmegress.NewCA(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	port := guestPort(t, map[string]string{"A_KEY": "hidden", "REET_EGRESS_CA": base64.StdEncoding.EncodeToString(ca.CertPEM)})
	opened := vmOpenPort
	vmOpenPort = func(path string) (io.ReadWriteCloser, error) {
		channel, err := opened(path)
		if err == nil { // the kernel names the fence's port only now
			if err := os.MkdirAll(filepath.Join(vmhost.PortNames, "vport0p2"), 0o755); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(vmhost.PortNames, "vport0p2", "name"), []byte("reet.1\n"), 0o644); err != nil {
				t.Error(err)
			}
		}
		return channel, err
	}
	var out bytes.Buffer
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &out, "test"); err != nil {
		t.Fatal(err)
	}
	if there := guestFiles(root); !reflect.DeepEqual(there, []bool{true, true, true, true, true}) || !reflect.DeepEqual(*commands, []string{"systemctl daemon-reexec", "update-ca-certificates"}) {
		t.Fatalf("authority and drop-ins there: %v; ran %q; said %q", there, *commands, out.String())
	}
}

// A kept VM can be started fenced, then unfenced: nothing may still send its services to a bridge that is not there.
func TestAnUnfencedStartTakesAwayWhatAFencedOneLeft(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	root, commands := fencedGuest(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agent.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	take := func(give map[string]string) {
		t.Helper()
		if err := RunAgent([]string{"vm", "take-signins", "--port", guestPort(t, give), "--to", filepath.Join(dir, "signins.json"), "--for", me.Username, "--enrolment", filepath.Join(dir, "agent.json")}, &bytes.Buffer{}, "test"); err != nil {
			t.Fatal(err)
		}
	}
	ca, err := vmegress.NewCA(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	take(map[string]string{"REET_EGRESS_CA": base64.StdEncoding.EncodeToString(ca.CertPEM)})
	if there := guestFiles(root); !reflect.DeepEqual(there, []bool{true, true, true, true, true}) {
		t.Fatalf("fenced: authority and drop-ins there: %v", there)
	}
	if err := os.Remove(vmhost.FencePort); err != nil {
		t.Fatal(err)
	}
	*commands = nil
	take(map[string]string{"A_KEY": "hidden"})
	if there := guestFiles(root); !reflect.DeepEqual(there, []bool{false, false, false, false, false}) || !reflect.DeepEqual(*commands, []string{"systemctl daemon-reexec", "update-ca-certificates"}) {
		t.Fatalf("unfenced: authority and drop-ins there: %v; ran %q", there, *commands)
	}
	if hosts, _ := os.ReadFile(filepath.Join(root, "etc", "hosts")); !strings.Contains(string(hosts), "127.0.1.1 "+hostname+"\n") {
		t.Fatalf("/etc/hosts lost its line: %q", hosts)
	}
	// With nothing left to take away, nothing is run.
	*commands = nil
	take(map[string]string{"A_KEY": "hidden"})
	if len(*commands) != 0 {
		t.Fatalf("ran %q", *commands)
	}
}

func TestASignInIsKeptWithoutTheSpacesAroundIt(t *testing.T) {
	config, _ := vmMachine(t)
	typed(t, "  sk-ant-oat01-hidden-value \t\r\n")
	vmOK(t, config, "signin", "set", "CLAUDE_CODE_OAUTH_TOKEN")
	if got := loaded(t, config).VMs.SignIns["CLAUDE_CODE_OAUTH_TOKEN"]; got != "sk-ant-oat01-hidden-value" {
		t.Fatalf("stored %q, want the value without the spaces and line ending around it", got)
	}
}

// keptCheck writes check.json for h as a machine that last checked age ago, with the template's stamp moved by skew bytes.
func keptCheck(t *testing.T, h *vmhost.Host, age time.Duration, skew int64, missing ...string) {
	t.Helper()
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), []byte("template"), 0o600); err != nil {
		t.Fatal(err)
	}
	size, at := vmTemplateStamp(h)
	b, _ := json.Marshal(vmKeptCheck{Missing: missing, TemplateSize: size + skew, TemplateAt: at, CheckedAt: time.Now().Add(-age).UnixMilli()})
	if err := os.WriteFile(vmCheckFile(h), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// blockedCheck holds the background check until the test ends, then waits for it to keep its answer so that
// it does not write into a directory that is being removed.
func blockedCheck(t *testing.T, h *vmhost.Host) {
	t.Helper()
	release := make(chan struct{})
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string { <-release; return nil }
	t.Cleanup(func() {
		close(release)
		for range 400 {
			var k vmKeptCheck
			if b, err := os.ReadFile(vmCheckFile(h)); err == nil && json.Unmarshal(b, &k) == nil && time.Since(time.UnixMilli(k.CheckedAt)) < time.Minute {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
}

func TestTheVMReportSaysTheKeptAnswerAtOnce(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	keptCheck(t, h, time.Hour, 0, "passt is not installed.")
	blockedCheck(t, h)
	if r := vmHostReport(config)(); r == nil || len(r.Missing) != 1 || r.Missing[0] != "passt is not installed." {
		t.Fatalf("the first report: %+v", r)
	}
}

func TestTheVMReportIgnoresAKeptAnswerForAnotherTemplate(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	keptCheck(t, h, time.Hour, 1, "passt is not installed.")
	blockedCheck(t, h)
	if r := vmHostReport(config)(); r == nil || len(r.Missing) != 1 || r.Missing[0] != vmChecking {
		t.Fatalf("the first report: %+v", r)
	}
}

func TestTheVMReportIgnoresAKeptAnswerADayOld(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	keptCheck(t, h, 25*time.Hour, 0, "passt is not installed.")
	blockedCheck(t, h)
	if r := vmHostReport(config)(); r == nil || len(r.Missing) != 1 || r.Missing[0] != vmChecking {
		t.Fatalf("a day-old answer: %+v", r)
	}
	if err := os.WriteFile(vmCheckFile(h), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := vmHostReport(config)(); r == nil || len(r.Missing) != 1 || r.Missing[0] != vmChecking {
		t.Fatalf("garbage: %+v", r)
	}
}

func TestTheVMReportKeepsEachAnswer(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), []byte("template"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept := keptSignal(t)
	report := vmHostReport(config)
	report()
	<-kept
	size, at := vmTemplateStamp(h)
	var k vmKeptCheck
	if b, err := os.ReadFile(vmCheckFile(h)); err != nil || json.Unmarshal(b, &k) != nil {
		t.Fatalf("no kept check: %v", err)
	}
	if len(k.Missing) != 0 || k.TemplateSize != size || k.TemplateAt != at || k.CheckedAt == 0 {
		t.Fatalf("kept: %+v", k)
	}
	vmOK(t, config, "off")
	report()
	if _, err := os.Stat(vmCheckFile(h)); err == nil {
		t.Fatal("VMs off kept the check")
	}
}

// keptSignal says each time the report has kept an answer in check.json.
func keptSignal(t *testing.T) <-chan struct{} {
	t.Helper()
	kept, old := make(chan struct{}, 8), vmKeepCheck
	vmKeepCheck = func(h *vmhost.Host, k vmKeptCheck) { old(h, k); kept <- struct{}{} }
	t.Cleanup(func() { vmKeepCheck = old })
	return kept
}

// A machine whose settings cannot be read says nothing, and keeps its check for when they can be read again.
func TestTheVMReportKeepsItsCheckWhenTheSettingsCannotBeRead(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	keptCheck(t, h, time.Hour, 0, "passt is not installed.")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.Hostname = "another-machine"; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := vmHostReport(config)(); r != nil {
		t.Fatalf("unreadable settings reported %+v", r)
	}
	if _, err := os.Stat(vmCheckFile(h)); err != nil {
		t.Fatalf("unreadable settings removed the kept check: %v", err)
	}
}

// While VMs are off the report removes the kept check once, and does not touch the folder at each report after.
func TestTheVMReportForgetsTheKeptCheckOnce(t *testing.T) {
	config, h := vmMachine(t)
	keptCheck(t, h, time.Hour, 0, "passt is not installed.")
	report := vmHostReport(config)
	if r := report(); r != nil {
		t.Fatalf("VMs off reported %+v", r)
	}
	if _, err := os.Stat(vmCheckFile(h)); err == nil {
		t.Fatal("VMs off kept the check")
	}
	keptCheck(t, h, time.Hour, 0, "written by no report")
	report()
	if _, err := os.Stat(vmCheckFile(h)); err != nil {
		t.Fatalf("a second report while off touched the folder again: %v", err)
	}
}

// A check that answers after VMs were turned off says nothing about the machine, and is not kept.
func TestTheVMReportDropsAnAnswerThatComesAfterOff(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	asked, release := make(chan struct{}), make(chan struct{})
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string { close(asked); <-release; return []string{"late"} }
	report := vmHostReport(config)
	report()
	<-asked
	// vmSetOn, as the command's on would run a check of its own.
	if err := vmSetOn(config, false); err != nil {
		t.Fatal(err)
	}
	report()
	if err := vmSetOn(config, true); err != nil {
		t.Fatal(err)
	}
	close(release)
	// The next check starts only once the late one has finished; by then a kept late answer would be on disk.
	again := make(chan bool, 1)
	vmCheck = func(*vmhost.Host, agentConfig, bool) []string {
		_, err := os.Stat(vmCheckFile(h))
		again <- err == nil
		return nil
	}
	kept := keptSignal(t)
	for {
		if r := report(); r == nil || (len(r.Missing) == 1 && r.Missing[0] == "late") {
			t.Fatalf("a report after the late answer: %+v", r)
		}
		select {
		case late := <-again:
			<-kept
			if late {
				t.Fatal("the late answer was kept")
			}
			return
		default:
			runtime.Gosched()
		}
	}
}

// A copy is of a folder in the machine's home, never home itself: anything else is refused before a VM is made.
func TestAVMMadeWithACopyRefusesHomeAndFoldersOutsideIt(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	home := loaded(t, config).Home
	outside, missing := t.TempDir(), filepath.Join(home, "missing")
	out, in := filepath.Join(home, "out"), filepath.Join(home, "in")
	if err := os.Symlink(outside, out); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, in); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		"":      "No folder was named to copy into a reet microVM.",
		home:    "This machine's home folder cannot be copied into a reet microVM.",
		outside: outside + " is not a folder in this machine's home, so it cannot be copied into a reet microVM.",
		missing: missing + " is not a folder in this machine's home, so it cannot be copied into a reet microVM.",
		out:     out + " is not a folder in this machine's home, so it cannot be copied into a reet microVM.",
		in:      "This machine's home folder cannot be copied into a reet microVM.",
	} {
		r := vmMake(config, "test")(t.Context(), terminalproto.VMMake{Name: "vm-a", Copy: &terminalproto.VMCopy{Dir: dir, Name: "site"}})
		if r != vmFailed(want) {
			t.Fatalf("a copy of %s: %+v", dir, r)
		}
		if _, err := os.Lstat(filepath.Join(h.Dir, "vm-a")); !os.IsNotExist(err) {
			t.Fatalf("a copy of %s made a VM directory: %v", dir, err)
		}
	}
}

// A folder over the cap is said in the project's own name, offering GitHub only where it has a remote.
func TestAVMMadeWithACopyOver2GBSaysSo(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	// Sparse, so it holds 2.5 GB as git and the cap count it, and nothing on this disk.
	if err := os.WriteFile(filepath.Join(folder, "big.bin"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(folder, "big.bin"), 5<<29); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		copy terminalproto.VMCopy
		want string
	}{
		{terminalproto.VMCopy{Dir: folder, Name: "site"}, "site holds 2.5 GB, and a folder copied into a reet microVM may hold 2 GB at most. Start from GitHub instead, or add what makes it large to .gitignore."},
		{terminalproto.VMCopy{Dir: folder, Name: "site", NoRemote: true}, "site holds 2.5 GB, and a folder copied into a reet microVM may hold 2 GB at most. Add what makes it large to .gitignore."},
	} {
		r := vmMake(config, "test")(t.Context(), terminalproto.VMMake{Name: "vm-a", Copy: &c.copy})
		if r != vmFailed(c.want) {
			t.Fatalf("a copy over the cap: %+v", r)
		}
		if _, err := os.Lstat(filepath.Join(h.Dir, "vm-a")); !os.IsNotExist(err) {
			t.Fatalf("a refused copy left a VM directory: %v", err)
		}
		if _, err := os.Lstat(vmMaking(h, "vm-a")); !os.IsNotExist(err) {
			t.Fatalf("a refused copy left its mark: %v", err)
		}
	}
}

// copyFolder is a small folder in the machine's home to copy into a VM.
func copyFolder(t *testing.T, config string) string {
	t.Helper()
	folder := filepath.Join(loaded(t, config).Home, "site")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return folder
}

// A copy that takes the whole window for making a VM says so in the project's name, not that the VM did not enrol.
func TestAVMMadeWithACopyThatTookTooLongSaysSo(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	folder := copyFolder(t, config)
	for _, c := range []struct {
		copy terminalproto.VMCopy
		want string
	}{
		{terminalproto.VMCopy{Dir: folder, Name: "site"}, "Copying site into a reet microVM took too long. Start from GitHub instead, or add what makes it large to .gitignore."},
		{terminalproto.VMCopy{Dir: folder, Name: "site", NoRemote: true}, "Copying site into a reet microVM took too long. Add what makes it large to .gitignore."},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		vmServe = func(context.Context, *vmhost.Host, string, map[string]string, func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
			cancel() // the window closes while the guest is still unpacking
			return vmhost.Served{}, nil
		}
		if r := vmMake(config, "test")(ctx, terminalproto.VMMake{Name: "vm-a", Copy: &c.copy}); r != vmFailed(c.want) {
			t.Fatalf("a copy that took too long: %+v", r)
		}
		if _, err := os.Lstat(filepath.Join(h.Dir, "vm-a")); !os.IsNotExist(err) {
			t.Fatalf("a copy that took too long left its VM: %v", err)
		}
	}
}

// A copy with no room on the disk for it and for the work that comes back is refused before anything is written.
func TestAVMMadeWithACopyWithNoRoomSaysSo(t *testing.T) {
	onLinux(t)
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	folder := copyFolder(t, config)
	old := vmhost.FreeBytes
	vmhost.FreeBytes = func(string) (int64, error) { return 1 << 30, nil }
	t.Cleanup(func() { vmhost.FreeBytes = old })
	r := vmMake(config, "test")(t.Context(), terminalproto.VMMake{Name: "vm-a", Copy: &terminalproto.VMCopy{Dir: folder, Name: "site"}})
	if want := "site needs 2.1 GB free on this machine to be copied into a reet microVM, and 1.0 GB is free. Free some room, then start again."; r != vmFailed(want) {
		t.Fatalf("a copy with no room: %+v", r)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "vm-a")); !os.IsNotExist(err) {
		t.Fatalf("a copy with no room left a VM directory: %v", err)
	}
}

// A guest user whose ids are not numbers from 0 to 2^31-1 is refused, never taken as root or wrapped round.
func TestAGuestUserWithoutNumericIDsIsRefused(t *testing.T) {
	for _, u := range []user.User{{Username: "ubuntu", Uid: "x", Gid: "1000"}, {Username: "ubuntu", Uid: "1000", Gid: ""},
		{Username: "ubuntu", Uid: "-1", Gid: "1000"}, {Username: "ubuntu", Uid: "1000", Gid: "4294967296"}} {
		if _, _, err := vmGuestIDs(&u); err == nil {
			t.Fatalf("%+v was taken", u)
		}
	}
	if uid, gid, err := vmGuestIDs(&user.User{Username: "ubuntu", Uid: "1000", Gid: "1001"}); err != nil || uid != 1000 || gid != 1001 {
		t.Fatalf("1000:1001 gave %d:%d %v", uid, gid, err)
	}
}

// The size is rounded up to a tenth, so a folder just over the cap never reads as within it.
func TestTheSizeOverTheCapIsRoundedUp(t *testing.T) {
	for bytes, want := range map[int64]string{2<<30 + 1: "2.1", 2190433321: "2.1", 5 << 29: "2.5", 3 << 30: "3.0"} {
		if got := vmTooLarge(terminalproto.VMCopy{Name: "site", NoRemote: true}, bytes); !strings.HasPrefix(got, "site holds "+want+" GB,") {
			t.Errorf("%d bytes: %q", bytes, got)
		}
	}
}

// Only a template with reet-work.service can take a folder, so only one prepare made says so.
func TestTheReportSaysCopyOnlyForATemplateThatCan(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	report := vmHostReport(config)
	if r := reported(t, report); r.Copy {
		t.Fatalf("a template nothing is known of copies: %+v", r)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.TemplateCopies = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := reported(t, report); !r.Copy {
		t.Fatalf("a template prepare made does not copy: %+v", r)
	}
}

func TestAnAnthropicSignInUnderTheOtherNameIsRefusedAndNamed(t *testing.T) {
	config, _ := vmMachine(t)
	for name, c := range map[string]struct{ value, want string }{
		"CLAUDE_CODE_OAUTH_TOKEN": {"sk-ant-api03-hidden-value\n", "That value is an Anthropic API key, which Claude Code reads from ANTHROPIC_API_KEY. Hand it with reet agent vm signin set ANTHROPIC_API_KEY. Nothing was kept."},
		"ANTHROPIC_API_KEY":       {"sk-ant-oat01-hidden-value\n", "That value is a Claude subscription token, which Claude Code reads from CLAUDE_CODE_OAUTH_TOKEN. Hand it with reet agent vm signin set CLAUDE_CODE_OAUTH_TOKEN. Nothing was kept."},
	} {
		typed(t, c.value)
		if _, err := vm(t, config, "signin", "set", name); err == nil || err.Error() != c.want {
			t.Fatalf("%s: %v", name, err)
		}
		if _, kept := vmSettingsOf(t, config).SignIns[name]; kept {
			t.Fatalf("%s was kept", name)
		}
	}
	// One kept before reet refused it is named by status, without its value.
	if err := editAgentConfig(config, func(s *agentConfig) error {
		s.VMs = &vmSettings{On: true, TemplateAgent: "claude", SignIns: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "sk-ant-api03-hidden-value"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out := vmOK(t, config, "status")
	want := "CLAUDE_CODE_OAUTH_TOKEN holds an Anthropic API key, which Claude Code reads only from ANTHROPIC_API_KEY, so Anthropic refuses it. Run reet agent vm signin remove CLAUDE_CODE_OAUTH_TOKEN, then reet agent vm signin set ANTHROPIC_API_KEY.\n"
	if !strings.Contains(out, want) || strings.Contains(out, "hidden") {
		t.Fatalf("status: %q", out)
	}
}

// The host answers for a VM once its guest says it has its sign-ins, and a clone starts there at once. A guest that
// said so before it had written them cloned with no GitHub sign-in at all.
func TestAGuestSaysItHasItsSignInsOnceTheyAreWritten(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	fencedGuest(t)
	dir := t.TempDir()
	to, enrolled := filepath.Join(dir, "signins.json"), filepath.Join(dir, "agent.json")
	if err := os.WriteFile(enrolled, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	ca, err := vmegress.NewCA(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	port, served := enrollingHost(t, map[string]string{"A_KEY": "hidden", "REET_EGRESS_CA": base64.StdEncoding.EncodeToString(ca.CertPEM)}, nil)
	written := make(chan error, 1)
	go func() {
		served()
		_, err := os.Stat(to)
		written <- err
	}()
	vmGuestCommand = func(name string, _ ...string) error {
		if name == "update-ca-certificates" { // it takes a second or two in a guest
			time.Sleep(200 * time.Millisecond)
		}
		return nil
	}
	if err := RunAgent([]string{"vm", "take-signins", "--port", port, "--to", to, "--for", me.Username, "--enrolment", enrolled}, io.Discard, "test"); err != nil {
		t.Fatal(err)
	}
	if err := <-written; err != nil {
		t.Fatalf("the host was told before they were written: %v", err)
	}
}
