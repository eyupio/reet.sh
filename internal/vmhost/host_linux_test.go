package vmhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// standIns gives a Host whose three programs are shell scripts: none of the
// tests here needs KVM, QEMU or passt. Each script appends its arguments to
// a file named after it beside the scripts; the two that would keep running
// wait for a signal. STANDIN_QEMU_FAILS and STANDIN_IMG_FAILS make one fail.
func standIns(t *testing.T) (*Host, string) {
	t.Helper()
	bin := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(bin, name)
		text := "#!/bin/sh\necho \"$@\" >> " + path + ".args\necho $$ > " + path + ".pid\n" + body
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	wait := "sleep 60 & child=$!\ntrap 'kill $child; exit 0' TERM\nwait\n"
	h := &Host{
		Dir:     filepath.Join(t.TempDir(), "vms"),
		QEMUImg: script("qemu-img", "[ -z \"$STANDIN_IMG_FAILS\" ] || { echo 'No space left on device' >&2; exit 1; }\nfor a; do disk=$last; last=$a; done\n: > \"$disk\"\n"),
		Passt:   script("passt", wait),
		QEMU:    script("qemu", "[ -z \"$STANDIN_QEMU_FAILS\" ] || { echo 'no KVM here' >&2; exit 1; }\n"+wait),
		Accel:   "kvm",
		settle:  300 * time.Millisecond,
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), []byte("template"), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // only the processes these tests started, by their PIDs
		vms, _ := h.List()
		for _, vm := range vms {
			if r, err := h.read(vm.Name); err == nil {
				for _, p := range []struct {
					pid   int
					start uint64
				}{{r.QEMUPid, r.QEMUStart}, {r.PasstPid, r.PasstStart}} {
					if sameProcess(p.pid, p.start) {
						syscall.Kill(p.pid, syscall.SIGKILL)
					}
				}
			}
		}
	})
	return h, bin
}

func args(t *testing.T, bin, program string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bin, program+".args"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func gone(pid int, start uint64) bool {
	for range 50 {
		if !sameProcess(pid, start) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

func TestStartMakesAnOverlayAndRunsBothPrograms(t *testing.T) {
	h, bin := standIns(t)
	vm, err := h.Start("a")
	if err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(h.Dir, "a", "disk.qcow2")
	if got, want := strings.TrimSpace(args(t, bin, "qemu-img")), "create -q -f qcow2 -b "+h.Template()+" -F qcow2 "+disk+" 20G"; got != want {
		t.Errorf("qemu-img ran with\n %s\nwant\n %s", got, want)
	}
	qemu := args(t, bin, "qemu")
	for _, want := range []string{"-M q35", "-accel kvm", "-cpu host", "-smp 2", "-m 4096", "-display none", "-no-reboot",
		"file=" + disk + ",if=none,id=d0,format=qcow2", "-netdev socket,id=n0,fd=3", "name=reet.0",
		"-qmp unix:" + filepath.Join(h.Dir, "a", "qmp.sock") + ",server=on,wait=off"} {
		if !strings.Contains(qemu, want) {
			t.Errorf("QEMU's arguments lack %q:\n%s", want, qemu)
		}
	}
	if strings.Contains(qemu, "-runas") {
		t.Errorf("an ordinary user's QEMU was told to change user:\n%s", qemu)
	}
	if got := strings.TrimSpace(args(t, bin, "passt")); got != "-f -F 3 --no-map-gw" {
		t.Errorf("passt ran with %q", got)
	}
	for path, mode := range map[string]os.FileMode{
		filepath.Join(h.Dir, "a"):            0o700,
		filepath.Join(h.Dir, "a", "vm.json"): 0o600,
	} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v, mode %v, want %v", path, err, info.Mode().Perm(), mode)
		}
	}
	vms, err := h.List()
	if err != nil || len(vms) != 1 || vms[0].Name != "a" || !vms[0].Running || vms[0].PID != vm.PID || vm.PID == 0 {
		t.Fatalf("List = %+v, %v; Start gave %+v", vms, err, vm)
	}
	if _, err := h.Start("a"); err == nil || !strings.Contains(err.Error(), "a is already running") {
		t.Fatalf("a second start of a running VM: %v", err)
	}
}

func TestStartAsRootTellsQEMUToChangeUser(t *testing.T) {
	h, bin := standIns(t)
	h.RunAs = "nobody"
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if qemu := strings.TrimSpace(args(t, bin, "qemu")); !strings.HasSuffix(qemu, " -runas nobody") {
		t.Fatalf("QEMU's arguments do not end with -runas nobody:\n%s", qemu)
	}
}

func TestStartFailsWithQEMUsOwnErrorAndLeavesNothing(t *testing.T) {
	h, bin := standIns(t)
	t.Setenv("STANDIN_QEMU_FAILS", "1")
	_, err := h.Start("a")
	if err == nil || !strings.Contains(err.Error(), "no KVM here") {
		t.Fatalf("Start = %v, want QEMU's own error", err)
	}
	if got := entries(t, h.Dir); len(got) != 2 { // the template and the lock
		t.Fatalf("left behind: %v", got)
	}
	// passt has no VM to serve: nothing of this start may still be running.
	pid, err := os.ReadFile(filepath.Join(bin, "passt.pid"))
	if err != nil {
		t.Fatalf("passt was never started, so this did not test that it is stopped: %v", err)
	}
	proc := "/proc/" + strings.TrimSpace(string(pid))
	for range 50 {
		if _, err := os.Stat(proc); err != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("passt is still running (%s)", proc)
}

func TestStartRefusesOneMoreThanTheLimit(t *testing.T) {
	h, _ := standIns(t)
	h.Limits.MaxVMs = 1
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	_, err := h.Start("b")
	if err == nil || err.Error() != "This machine runs at most 1 VMs at once and 1 are running." {
		t.Fatalf("Start = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "b")); !os.IsNotExist(err) {
		t.Fatalf("a directory was made for the refused VM: %v", err)
	}
}

func TestStartRefusesABadNameBeforeTouchingTheDisk(t *testing.T) {
	h, bin := standIns(t)
	before := entries(t, filepath.Dir(h.Dir))
	for _, name := range []string{"../x", "a/b", "", strings.Repeat("a", 200)} {
		if _, err := h.Start(name); err == nil {
			t.Errorf("%q was started", name)
		}
	}
	if after := entries(t, filepath.Dir(h.Dir)); len(after) != len(before) || args(t, bin, "qemu-img") != "" {
		t.Fatalf("something was made: %v, then %v", before, after)
	}
}

func TestAStoppedVMStartsAgainFromItsKeptDisk(t *testing.T) {
	h, bin := standIns(t)
	vm, err := h.Start("a")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	syscall.Kill(vm.PID, syscall.SIGKILL)
	if !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("the stand-in did not die")
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running || vms[0].PID != 0 {
		t.Fatalf("List = %+v, want a stopped", vms)
	}
	again, err := h.Start("a")
	if err != nil || again.PID == vm.PID {
		t.Fatalf("second start: %+v, %v", again, err)
	}
	if n := strings.Count(args(t, bin, "qemu-img"), "create"); n != 1 {
		t.Fatalf("an overlay was made %d times; the kept disk must be booted as it is", n)
	}
}

func TestAReusedPIDIsNotTakenForTheVM(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	real := r.QEMUPid
	t.Cleanup(func() { syscall.Kill(real, syscall.SIGKILL) })
	r.QEMUPid = os.Getpid() // some other program now has the recorded number
	b, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(h.Dir, "a", "vm.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("List = %+v: another program's PID was taken for the VM", vms)
	}
}

func TestAFailedOverlayLeavesNoDirectory(t *testing.T) {
	h, _ := standIns(t)
	t.Setenv("STANDIN_IMG_FAILS", "1")
	_, err := h.Start("a")
	if err == nil || !strings.Contains(err.Error(), "No space left on device") {
		t.Fatalf("Start = %v, want qemu-img's own error", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "a")); !os.IsNotExist(err) {
		t.Fatalf("the half-made VM is still there: %v", err)
	}
}

func TestListSkipsWhatIsNotAVM(t *testing.T) {
	h, _ := standIns(t)
	if err := os.Mkdir(filepath.Join(h.Dir, "stray"), 0o700); err != nil {
		t.Fatal(err)
	}
	if vms, err := h.List(); err != nil || len(vms) != 0 {
		t.Fatalf("List = %+v, %v", vms, err)
	}
	if vms, err := (&Host{Dir: filepath.Join(t.TempDir(), "none")}).List(); err != nil || len(vms) != 0 {
		t.Fatalf("List with no directory yet = %+v, %v", vms, err)
	}
}
