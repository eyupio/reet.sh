package scan

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// vmMachine is an enrolled machine whose VM programs are shell scripts that
// wait for a signal, and whose check finds what missing says. No test here
// needs KVM, QEMU or passt.
func vmMachine(t *testing.T, missing ...string) (string, *vmhost.Host) {
	t.Helper()
	config := enrolledMachine(t, "https://example.invalid")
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
	oldHost, oldCheck := vmHostFor, vmCheck
	vmHostFor = func(c agentConfig) (*vmhost.Host, error) {
		h.Limits = c.VMs.limits()
		return h, nil
	}
	vmCheck = func(*vmhost.Host, agentConfig) []string { return missing }
	t.Cleanup(func() {
		vmHostFor, vmCheck = oldHost, oldCheck
		h.StopAll(0) // only what these tests started, by its recorded PIDs
	})
	return config, h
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
		"Limits: 2 VMs at once, 2 CPUs, 4096 MiB, 20 GiB disk each\n"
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
	if err := RunAgent([]string{"vm", "--help"}, &help, "test"); err != nil || !strings.Contains(help.String(), "reet agent vm status|on|off") {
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
	want := "Limits: 3 VMs at once, 4 CPUs, 8192 MiB, 40 GiB disk each\n"
	if out := vmOK(t, config, "limits", "--vms", "3", "--cpus", "4", "--memory-mib", "8192", "--disk-gib", "40"); out != want {
		t.Fatalf("limits: %q", out)
	}
	if _, err := vm(t, config, "limits", "--vms", "99"); err == nil || !strings.Contains(err.Error(), "VMs at once") {
		t.Fatalf("--vms 99: %v", err)
	}
	if _, err := vm(t, config, "limits", "--cpus", "0"); err == nil {
		t.Fatal("--cpus 0 was taken for a limit")
	}
	if out := vmOK(t, config, "limits"); out != want {
		t.Fatalf("limits after a refusal: %q", out)
	}
	// One limit changes alone, and turning VMs on keeps them all.
	vmOK(t, config, "limits", "--cpus", "2")
	vmOK(t, config, "on")
	if c := loaded(t, config); *c.VMs != (vmSettings{On: true, MaxVMs: 3, CPUs: 2, MemoryMiB: 8192, DiskGiB: 40}) {
		t.Fatalf("saved: %+v", *c.VMs)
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
	if out := vmOK(t, config, "start", "a"); out != "Started a.\n" {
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
	vmCheck = func(*vmhost.Host, agentConfig) []string {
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
