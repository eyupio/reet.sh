package vmhost

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// standIns gives a Host whose three programs are shell scripts: none of the
// tests here needs KVM, QEMU or passt. Each script appends its arguments to
// a file named after it beside the scripts; the two that would keep running
// wait for a signal. STANDIN_QEMU_FAILS, STANDIN_PASST_FAILS and
// STANDIN_IMG_FAILS make one fail, and STANDIN_IMG_SLOW makes that one slow.
// STANDIN_CONSOLE makes QEMU a guest that says those lines and powers off.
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
		QEMUImg: script("qemu-img", "[ -z \"$STANDIN_IMG_SLOW\" ] || sleep 1\n[ -z \"$STANDIN_IMG_FAILS\" ] || { echo 'No space left on device' >&2; exit 1; }\ncase \"$1\" in\nconvert) for a; do last=$a; done; : > \"$last\" ;;\nresize) ;;\n*) for a; do disk=$last; last=$a; done; : > \"$disk\" ;;\nesac\n"),
		Passt:   script("passt", "[ -z \"$STANDIN_PASST_FAILS\" ] || { echo 'no such option' >&2; exit 1; }\n"+wait),
		// A QEMU that fails does so once passt has said it is running, as a real one is slower than passt: a
		// test of what such a start leaves would otherwise race the passt stand-in's own first lines.
		QEMU: script("qemu", "if [ -n \"$STANDIN_QEMU_FAILS\" ]; then\nn=0; while [ ! -s \"$(dirname \"$0\")/passt.pid\" ] && [ $n -lt 200 ]; do sleep 0.01; n=$((n+1)); done\necho 'no KVM here' >&2; exit 1\nfi\n"+
			// A guest that says STANDIN_CONSOLE on its console and powers off.
			"if [ -n \"$STANDIN_CONSOLE\" ]; then\nfor a; do case \"$a\" in\nfile,id=con,*) f=${a#*path=}; printf '%s\\n' \"$STANDIN_CONSOLE\" > \"${f%%,*}\" ;;\n"+
			// The first-boot disc is gone once a template is made: keep a copy for the test.
			"file=*seed.iso,*) f=${a#file=}; cp \"${f%%,*}\" \"$(dirname \"$0\")/seed.iso\" ;;\nesac; done\nsleep 0.6\nexit 0\nfi\n"+wait),
		// The VM's proxy: it keeps what it reads on file 3 beside the scripts. STANDIN_EGRESS_FAILS makes it exit at
		// once, and STANDIN_EGRESS_DEAF makes it never read file 3.
		Reet: script("reet", "[ -n \"$STANDIN_EGRESS_DEAF\" ] || cat <&3 > \"$(dirname \"$0\")/reet.config\"\n"+
			"[ -z \"$STANDIN_EGRESS_FAILS\" ] || { echo 'no such command' >&2; exit 1; }\n"+wait),
		Accel:  "kvm",
		settle: 300 * time.Millisecond,
		// Only a loopback stub, with one name server behind it.
		readFile: resolvers("nameserver 127.0.0.53\n", "nameserver 198.51.100.1\n"),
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
				}{{r.QEMUPid, r.QEMUStart}, {r.PasstPid, r.PasstStart}, {r.EgressPid, r.EgressStart}} {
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
	if got := strings.TrimSpace(args(t, bin, "passt")); got != "-f -F 3 --no-map-gw -D 198.51.100.1" {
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
	if err == nil || err.Error() != "This machine runs at most 1 VMs at once and 1 are running. End one, or raise the limit: on Machines in reet, or here with reet agent vm limits." {
		t.Fatalf("Start = %v", err)
	}
	// What is reported is what a start is refused by, less the VM asked about.
	for except, want := range map[string]int{"": 1, "a": 0} {
		if n, err := h.Running(except); err != nil || n != want {
			t.Fatalf("Running(%q) = %d, %v", except, n, err)
		}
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

func TestPowerDownSpeaksQMP(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "qmp.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan []string, 1)
	go func() {
		var said []string
		defer func() { got <- said }()
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		lines := bufio.NewScanner(c)
		fmt.Fprintln(c, `{"QMP": {"version": {}, "capabilities": []}}`)
		for range 2 {
			if !lines.Scan() {
				return
			}
			said = append(said, lines.Text())
			fmt.Fprintln(c, `{"return": {}}`)
		}
	}()
	if err := powerDown(socket); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"execute":"qmp_capabilities"}`, `{"execute":"system_powerdown"}`}
	if said := <-got; !reflect.DeepEqual(said, want) {
		t.Fatalf("QEMU was told %q, want %q", said, want)
	}
	if err := powerDown(filepath.Join(t.TempDir(), "none.sock")); err == nil {
		t.Fatal("no socket, and no error")
	}
}

func TestQMPStatusReadsAPausedGuest(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "qmp.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		lines := bufio.NewScanner(c)
		fmt.Fprintln(c, `{"QMP": {"version": {}, "capabilities": []}}`)
		for _, answer := range []string{`{"return": {}}`,
			// An event can come first, as QEMU's does when it pauses a guest.
			`{"event": "BLOCK_IO_ERROR", "data": {"reason": "No space left on device"}}` + "\n" +
				`{"return": {"running": false, "singlestep": false, "status": "io-error"}}`} {
			if !lines.Scan() {
				return
			}
			fmt.Fprintln(c, answer)
		}
	}()
	if status, err := qmpStatus(socket); err != nil || status != "io-error" {
		t.Fatalf("qmpStatus = %q, %v; want io-error", status, err)
	}
	if _, err := qmpStatus(filepath.Join(t.TempDir(), "none.sock")); err == nil {
		t.Fatal("no socket, and no error")
	}
}

func TestStopFallsBackToASignalAndKeepsTheDisk(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	if err := h.Stop("a", 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !gone(r.QEMUPid, r.QEMUStart) || !gone(r.PasstPid, r.PasstStart) {
		t.Fatal("a stand-in is still running after Stop")
	}
	if _, err := os.Stat(filepath.Join(h.Dir, "a", "disk.qcow2")); err != nil {
		t.Fatalf("the disk was not kept: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("List = %+v, want a stopped", vms)
	}
	if err := h.Stop("a", 0); err != nil {
		t.Fatalf("stopping a stopped VM: %v", err)
	}
	if err := h.Stop("nope", 0); err == nil || err.Error() != "There is no VM named nope." {
		t.Fatalf("stopping a VM that does not exist: %v", err)
	}
}

func TestStopNeverSignalsAProcessThatIsNotTheVMs(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	real := r
	t.Cleanup(func() {
		syscall.Kill(real.QEMUPid, syscall.SIGKILL)
		syscall.Kill(real.PasstPid, syscall.SIGKILL)
	})
	other := exec.Command("sleep", "30")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Process.Kill(); other.Wait() })
	// After a host restart the recorded numbers can belong to anything.
	r.QEMUPid, r.PasstPid = other.Process.Pid, other.Process.Pid
	b, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(h.Dir, "a", "vm.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, act := range []func() error{
		func() error { return h.Stop("a", 100*time.Millisecond) },
		func() error { return h.Destroy("a") },
	} {
		if err := act(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		if _, alive := processStart(other.Process.Pid); !alive {
			t.Fatal("a process that is not the VM's was signalled")
		}
	}
}

// A destroy that waited its turn asks once more whether it may, with the
// machine's VMs to itself: what was true before it waited may not be now.
func TestDestroyUnlessAsksOnceItHasItsTurn(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	asked, hadItsTurn := 0, false
	err := h.DestroyUnless("a", func() error {
		asked++
		_, taken := filelock.Acquire(filepath.Join(h.Dir, ".lock"))
		hadItsTurn = errors.Is(taken, filelock.ErrLocked)
		return errors.New("kept")
	})
	if err == nil || err.Error() != "kept" || asked != 1 || !hadItsTurn {
		t.Fatalf("err %v, asked %d, had its turn %v", err, asked, hadItsTurn)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running {
		t.Fatalf("a refused destroy touched the VM: %+v", vms)
	}
	if err := h.DestroyUnless("a", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); len(vms) != 0 {
		t.Fatalf("still there: %+v", vms)
	}
}

func TestDestroyRemovesOnlyTheVMsDirectory(t *testing.T) {
	h, _ := standIns(t)
	for _, name := range []string{"a", "b"} {
		if _, err := h.Start(name); err != nil {
			t.Fatal(err)
		}
	}
	r, _ := h.read("a")
	if err := h.Destroy("a"); err != nil {
		t.Fatal(err)
	}
	if !gone(r.QEMUPid, r.QEMUStart) || !gone(r.PasstPid, r.PasstStart) {
		t.Fatal("the destroyed VM's programs are still running")
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "a")); !os.IsNotExist(err) {
		t.Fatalf("the destroyed VM's directory: %v", err)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Name != "b" || !vms[0].Running {
		t.Fatalf("List = %+v, want b still running", vms)
	}
	if _, err := os.Stat(h.Template()); err != nil {
		t.Fatalf("the template: %v", err)
	}
	if err := h.Destroy("nope"); err == nil || err.Error() != "There is no VM named nope." {
		t.Fatalf("destroying a VM that does not exist: %v", err)
	}
	if err := h.Destroy("../b"); err == nil {
		t.Fatal("a path was taken for a name")
	}
	elsewhere := t.TempDir()
	if err := os.WriteFile(filepath.Join(elsewhere, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(h.Dir, "evil")); err != nil {
		t.Fatal(err)
	}
	if err := h.Destroy("evil"); err == nil {
		t.Fatal("a link to another directory was destroyed as a VM")
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "keep")); err != nil {
		t.Fatalf("what the link points at was touched: %v", err)
	}
}

func TestStopAllStopsEveryRunningVM(t *testing.T) {
	h, _ := standIns(t)
	for _, name := range []string{"a", "b"} {
		if _, err := h.Start(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	if n, err := h.StopAll(100 * time.Millisecond); n != 1 || err != nil {
		t.Fatalf("StopAll = %d, %v, want the one still running", n, err)
	}
	if vms, _ := h.List(); len(vms) != 2 || vms[0].Running || vms[1].Running {
		t.Fatalf("List = %+v, want both stopped and kept", vms)
	}
}

// Ctrl-C or a closed terminal during a start ends the command, not the two
// programs: the record has to be there already, or nothing could stop them.
func TestAVMIsRecordedBeforeItsStartHasFinished(t *testing.T) {
	h, _ := standIns(t)
	h.settle = 2 * time.Second
	done := make(chan error, 1)
	go func() { _, err := h.Start("a"); done <- err }()
	recorded := false
	for range 50 {
		if r, err := h.read("a"); err == nil && sameProcess(r.QEMUPid, r.QEMUStart) && sameProcess(r.PasstPid, r.PasstStart) {
			recorded = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case err := <-done:
		t.Fatalf("the start had finished before the record was looked for: %v", err)
	default:
	}
	if !recorded {
		t.Error("a second into its start, the VM's programs run and nothing records them")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStartFailsWithPasstsOwnErrorAndLeavesNothing(t *testing.T) {
	h, bin := standIns(t)
	t.Setenv("STANDIN_PASST_FAILS", "1")
	_, err := h.Start("a")
	if err == nil || err.Error() != "passt did not start: no such option" {
		t.Fatalf("Start with a passt that exits at once: %v", err)
	}
	if left := entries(t, h.Dir); len(left) != 2 { // the template and the lock
		t.Fatalf("left behind: %v", left)
	}
	b, err := os.ReadFile(filepath.Join(bin, "qemu.pid"))
	if err == nil { // QEMU may never have been started at all
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		start, _ := processStart(pid)
		if !gone(pid, start) {
			t.Fatal("QEMU was left running with no network")
		}
	}
}

func TestStartAsksUnderItsLockWhetherItMay(t *testing.T) {
	h, _ := standIns(t)
	h.Refuse = func() error { return errors.New("not now") }
	if _, err := h.Start("a"); err == nil || err.Error() != "not now" {
		t.Fatalf("Start: %v", err)
	}
	if left := entries(t, h.Dir); len(left) != 2 { // the template and the lock
		t.Fatalf("left behind: %v", left)
	}
}

func TestStopAllWaitsForAStartUnderWay(t *testing.T) {
	h, _ := standIns(t)
	t.Setenv("STANDIN_IMG_SLOW", "1")
	done := make(chan error, 1)
	go func() { _, err := h.Start("a"); done <- err }()
	time.Sleep(300 * time.Millisecond) // the disk is being made: no record yet
	n, err := h.StopAll(0)
	if n != 1 || err != nil {
		t.Errorf("StopAll during a start = %d, %v, want the VM that was starting", n, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
		t.Fatalf("after StopAll: %+v", vms)
	}
}

// A start killed while the disk was being made leaves a directory with no
// record: destroy has to be able to clear it, or nothing in reet can.
func TestDestroyClearsAHalfMadeVM(t *testing.T) {
	h, _ := standIns(t)
	half := filepath.Join(h.Dir, "a")
	if err := os.Mkdir(half, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop("a", 0); err == nil || err.Error() != "There is no VM named a." {
		t.Fatalf("stopping what never became a VM: %v", err)
	}
	if err := h.Destroy("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(half); !os.IsNotExist(err) {
		t.Fatalf("the half-made directory: %v", err)
	}
}

// newTemplate stands for what a prepare hands over: a finished disk.
func newTemplate(t *testing.T, h *Host, content string) {
	t.Helper()
	disk := filepath.Join(h.Dir, "built.qcow2")
	if err := os.WriteFile(disk, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.setTemplate(disk); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(disk); !os.IsNotExist(err) {
		t.Fatalf("the built disk was copied, not moved: %v", err)
	}
}

func bases(t *testing.T, h *Host) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(h.Dir, "template-*.qcow2"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAVMIsMadeOnTheFileTheTemplatePointsTo(t *testing.T) {
	h, bin := standIns(t)
	newTemplate(t, h, "first")
	dated := bases(t, h)
	if info, err := os.Lstat(h.Template()); err != nil || info.Mode()&os.ModeSymlink == 0 || len(dated) != 1 {
		t.Fatalf("the template is not a link to one dated file: %v, %v", err, dated)
	}
	if info, _ := os.Stat(dated[0]); info.Mode().Perm() != 0o400 {
		t.Errorf("the template's mode is %v, and it is to be read only", info.Mode().Perm())
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "first" {
		t.Fatalf("the template reads %q", b)
	}
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	// The link's name in an overlay would follow the link to the next template.
	if got := args(t, bin, "qemu-img"); !strings.Contains(got, "-b "+dated[0]+" -F") {
		t.Errorf("the overlay was made with\n %s\nand not on %s", got, dated[0])
	}
	if r, _ := h.read("a"); r.Base != dated[0] {
		t.Errorf("the VM's recorded base is %s", r.Base)
	}
}

func TestANewTemplateLeavesEarlierVMsTheirBase(t *testing.T) {
	h, bin := standIns(t)
	newTemplate(t, h, "first")
	first := bases(t, h)[0]
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	newTemplate(t, h, "second")
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("a running VM's base was removed: %v", err)
	}
	if _, err := h.Start("b"); err != nil {
		t.Fatal(err)
	}
	a, _ := h.read("a")
	b, _ := h.read("b")
	if a.Base != first || b.Base == first || len(bases(t, h)) != 2 {
		t.Fatalf("a is on %s, b on %s, bases %v", a.Base, b.Base, bases(t, h))
	}
	if got := args(t, bin, "qemu-img"); !strings.Contains(got, "-b "+b.Base+" -F") {
		t.Errorf("b's overlay was made with\n %s", got)
	}
	// A stopped VM's kept disk still stands on its base, and starts from it.
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	newTemplate(t, h, "third")
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("a stopped VM's base was removed: %v", err)
	}
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if again, _ := h.read("a"); again.Base != first {
		t.Fatalf("started again, a's base became %s", again.Base)
	}
	if err := h.Destroy("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("a base no VM uses was kept: %v", err)
	}
	if _, err := os.Stat(b.Base); err != nil {
		t.Fatalf("b's base went with a: %v", err)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "third" {
		t.Fatalf("the template reads %q", b)
	}
}

// The first slice's notes told the owner to put an image at template.qcow2
// by hand. An overlay made on it names that path, so a link put there
// instead would stand it on another disk.
func TestAHandPlacedTemplateInUseIsNotReplaced(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(h.Dir, "built.qcow2")
	if err := os.WriteFile(disk, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := h.setTemplate(disk)
	want := "These VMs were made from a template put there by hand and would lose it: a. Destroy them first."
	if err == nil || err.Error() != want {
		t.Fatalf("setTemplate: %v", err)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "template" {
		t.Fatalf("the hand-placed template now reads %q", b)
	}
	if _, err := os.Stat(disk); err != nil {
		t.Fatalf("the built disk was lost with the refusal: %v", err)
	}
	if err := h.Destroy("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.Template()); err != nil {
		t.Fatalf("destroying its VM removed a hand-placed template: %v", err)
	}
	if err := h.setTemplate(disk); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "new" || len(bases(t, h)) != 1 {
		t.Fatalf("the template reads %q, bases %v", b, bases(t, h))
	}
}

// standInsGone fails unless the QEMU and passt stand-ins that were started
// have both ended: a test that never started them proves nothing.
func standInsGone(t *testing.T, bin, when string) {
	t.Helper()
	for _, program := range []string{"qemu", "passt"} {
		b, err := os.ReadFile(filepath.Join(bin, program+".pid"))
		if err != nil {
			t.Fatalf("%s: %s was never started: %v", when, program, err)
		}
		proc := "/proc/" + strings.TrimSpace(string(b))
		left := true
		for range 100 {
			if _, err := os.Stat(proc); err != nil {
				left = false
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if left {
			t.Fatalf("%s: %s is still running (%s)", when, program, proc)
		}
	}
}

// A VM of the first slice names the template's own path as its base, and an
// owner may have put a link there as well as a file.
func TestALinkedTemplatePutThereByHandIsNotReplaced(t *testing.T) {
	h, _ := standIns(t)
	own := filepath.Join(t.TempDir(), "own.qcow2")
	if err := os.WriteFile(own, []byte("own"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(h.Template()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(own, h.Template()); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(h.Dir, "old")
	if err := os.Mkdir(old, 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(record{Name: "old", Base: h.Template()})
	if err := os.WriteFile(filepath.Join(old, "vm.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(h.Dir, "built.qcow2")
	if err := os.WriteFile(disk, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := h.setTemplate(disk)
	want := "These VMs were made from a template put there by hand and would lose it: old. Destroy them first."
	if err == nil || err.Error() != want {
		t.Fatalf("setTemplate: %v", err)
	}
	if b, _ := os.ReadFile(h.Template()); string(b) != "own" {
		t.Fatalf("the path old's disk stands on now reads %q", b)
	}
}

func TestOnlyBasesReetMadeAreSwept(t *testing.T) {
	h, _ := standIns(t)
	kept := filepath.Join(h.Dir, "template-backup.qcow2")
	if err := os.WriteFile(kept, []byte("the owner's own"), 0o600); err != nil {
		t.Fatal(err)
	}
	newTemplate(t, h, "first")
	newTemplate(t, h, "second")
	if b, _ := os.ReadFile(kept); string(b) != "the owner's own" {
		t.Fatalf("a file of the owner's was swept with the earlier templates: %q", b)
	}
	if left := bases(t, h); len(left) != 2 { // the owner's file and the template in use
		t.Fatalf("bases left: %v", left)
	}
}

// qcow2 writes a file that says it is a qcow2 disk of that many GiB.
func qcow2(t *testing.T, path string, gib uint64) {
	t.Helper()
	header := make([]byte, 32)
	copy(header, "QFI\xfb")
	binary.BigEndian.PutUint64(header[24:], gib<<30)
	os.Remove(path)
	if err := os.WriteFile(path, header, 0o400); err != nil {
		t.Fatal(err)
	}
}

// A disk smaller than its template's cuts the guest's filesystem short.
func TestAVMIsNotMadeSmallerThanItsTemplate(t *testing.T) {
	h, bin := standIns(t)
	qcow2(t, h.Template(), 20)
	h.Limits.DiskGiB = 10
	_, err := h.Start("a")
	want := "The template's disk is 20 GiB and a VM's disk on this machine may be 10 GiB at most. " +
		"Raise the limit with reet agent vm limits --disk-gib 20, or make the template again."
	if err == nil || err.Error() != want {
		t.Fatalf("Start: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "a")); !os.IsNotExist(err) {
		t.Fatalf("a refused VM left its directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bin, "qemu-img.args")); err == nil {
		t.Fatalf("a disk was made for a refused VM: %s", args(t, bin, "qemu-img"))
	}
	h.Limits.DiskGiB = 20
	if _, err := h.Start("a"); err != nil {
		t.Fatalf("a VM as large as its template: %v", err)
	}
}

func TestSignInsAreGivenOverTheVMsOwnSocket(t *testing.T) {
	h, _ := standIns(t)
	values := map[string]string{"A_KEY": "one", "B_TOKEN": "two"}
	if err := h.GiveSignIns(context.Background(), "a", values); err == nil || err.Error() != "There is no VM named a." {
		t.Fatalf("a VM that was never made: %v", err)
	}
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	// QEMU makes this socket and the guest is at its other end; here the test is both.
	type taken struct {
		values map[string]string
		err    error
	}
	guest := make(chan taken, 1)
	go func() {
		time.Sleep(300 * time.Millisecond) // the host is already trying: QEMU has not made the socket yet
		l, err := net.Listen("unix", filepath.Join(h.Dir, "a", "chan.sock"))
		if err != nil {
			guest <- taken{nil, err}
			return
		}
		defer l.Close()
		conn, err := l.Accept()
		if err != nil {
			guest <- taken{nil, err}
			return
		}
		defer conn.Close()
		got, err := takeSignIns(context.Background(), conn)
		guest <- taken{got, err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.GiveSignIns(ctx, "a", values); err != nil {
		t.Fatal(err)
	}
	if got := <-guest; got.err != nil || len(got.values) != 2 || got.values["A_KEY"] != "one" || got.values["B_TOKEN"] != "two" {
		t.Fatalf("the guest took %d values: %v", len(got.values), got.err)
	}
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	if err := h.GiveSignIns(context.Background(), "a", values); err == nil || err.Error() != "a is not running." {
		t.Fatalf("a stopped VM: %v", err)
	}
}

// fenced is a fenced start whose config holds a real key, so a test can look for it.
func fenced() StartOptions {
	return StartOptions{Fenceable: true, Fence: &vmegress.Config{
		Rules: vmegress.Rules{Keys: []vmegress.Key{{Name: "GH_TOKEN", Real: "ghp_realrealrealreal", Fake: "ghp_fakefakefakefake"}}}}}
}

func TestAFencedVMHasNoNetworkDevice(t *testing.T) {
	h, bin := standIns(t)
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(h.Dir, "a")
	qemu := args(t, bin, "qemu")
	for _, want := range []string{"-nodefaults", "-chardev file,id=con,path=" + filepath.Join(dir, "console.log") + ",append=on -serial chardev:con",
		"-device virtio-blk-pci,drive=d0", "-device virtio-serial-pci", "name=reet.0",
		"-chardev socket,id=egress,path=" + filepath.Join(dir, "egress.sock") + ",server=on,wait=off",
		"-device virtserialport,chardev=egress,name=reet.1"} {
		if !strings.Contains(qemu, want) {
			t.Errorf("QEMU's arguments lack %q:\n%s", want, qemu)
		}
	}
	for _, arg := range strings.Fields(qemu) {
		if arg == "-netdev" || arg == "-nic" || arg == "-net" || strings.Contains(arg, "virtio-net") {
			t.Errorf("a fenced VM was given a network device (%s):\n%s", arg, qemu)
		}
	}
	if got := args(t, bin, "passt"); got != "" {
		t.Errorf("passt was started for a fenced VM: %q", got)
	}
	if vms, _ := h.List(); len(vms) != 1 || !vms[0].Running || !vms[0].Fenced {
		t.Fatalf("List = %+v, want a running fenced VM", vms)
	}
}

func TestTheEgressProcessStartsBeforeQEMUAndGetsItsConfigOnAPipe(t *testing.T) {
	h, bin := standIns(t)
	o := fenced()
	if _, err := h.StartWith("a", o); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(h.Dir, "a")
	if got, want := strings.TrimSpace(args(t, bin, "reet")), "agent vm egress --socket "+filepath.Join(dir, "egress.sock"); got != want {
		t.Errorf("the proxy ran with %q, want %q", got, want)
	}
	if r, _ := h.read("a"); r.EgressStart == 0 || r.EgressStart > r.QEMUStart {
		t.Errorf("record = %+v: the proxy must start before QEMU", r)
	}
	var got vmegress.Config
	b, _ := os.ReadFile(filepath.Join(bin, "reet.config"))
	if err := json.Unmarshal(b, &got); err != nil || !reflect.DeepEqual(got, *o.Fence) {
		t.Fatalf("the proxy read %q (%v), want its config", b, err)
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if b, err := os.ReadFile(filepath.Join(dir, f.Name())); err == nil && strings.Contains(string(b), "ghp_realrealrealreal") {
			t.Errorf("%s holds the real key", f.Name())
		}
	}
}

func TestStoppingAFencedVMEndsItsEgressProcess(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	if !r.Fenced || !sameProcess(r.EgressPid, r.EgressStart) {
		t.Fatalf("record = %+v, want a fenced VM with its proxy running", r)
	}
	os.WriteFile(filepath.Join(h.Dir, "a", "egress.sock"), nil, 0o600) // QEMU leaves its socket behind
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	if !gone(r.EgressPid, r.EgressStart) || !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("the VM's proxy or QEMU is still running")
	}
	// A stop leaves the socket: a start that began meanwhile may have made its own there. The next start clears it.
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "a", "egress.sock")); !os.IsNotExist(err) {
		t.Fatalf("the last run's socket is still there: %v", err)
	}
}

// A fenced VM's QEMU and proxy run together: whichever has gone, the other is stopped when the VMs are next listed.
func TestAFencedVMWhoseEgressDiedIsStopped(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	syscall.Kill(r.EgressPid, syscall.SIGKILL)
	if !gone(r.EgressPid, r.EgressStart) {
		t.Fatal("the stand-in did not die")
	}
	if vms, _ := h.List(); len(vms) != 1 || vms[0].Running || vms[0].PID != 0 {
		t.Fatalf("List = %+v, want a VM that is not running", vms)
	}
	if !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("QEMU is still running without its proxy")
	}
}

func TestAFencedVMWhoseQEMUExitedHasItsProxyStopped(t *testing.T) {
	for _, how := range []string{"List", "StopAll"} {
		t.Run(how, func(t *testing.T) {
			h, _ := standIns(t)
			if _, err := h.StartWith("a", fenced()); err != nil {
				t.Fatal(err)
			}
			r, _ := h.read("a")
			syscall.Kill(r.QEMUPid, syscall.SIGKILL) // a guest that powered itself off
			if !gone(r.QEMUPid, r.QEMUStart) {
				t.Fatal("the stand-in did not die")
			}
			if how == "List" {
				if vms, _ := h.List(); len(vms) != 1 || vms[0].Running {
					t.Fatalf("List = %+v, want a VM that is not running", vms)
				}
			} else if _, err := h.StopAll(0); err != nil {
				t.Fatal(err)
			}
			if !gone(r.EgressPid, r.EgressStart) {
				t.Fatal("the proxy, which holds the real keys, outlived QEMU")
			}
		})
	}
}

func TestAKeptDiskMadeUnfencedIsRefusedFenced(t *testing.T) {
	h, bin := standIns(t)
	if _, err := h.StartWith("a", StartOptions{Fenceable: false}); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	before := args(t, bin, "qemu")
	o := fenced()
	o.Fenceable = true // only the disk's own mark counts
	if _, err := h.StartWith("a", o); !errors.Is(err, ErrNotFenceable) ||
		err.Error() != "This VM was made from a template from before VMs could be fenced, and cannot run fenced." {
		t.Fatalf("StartWith = %v, want ErrNotFenceable", err)
	}
	if args(t, bin, "qemu") != before || args(t, bin, "reet") != "" {
		t.Fatal("something was started for a refused VM")
	}
	if r, _ := h.read("a"); r.Fenceable {
		t.Fatal("the disk's mark changed")
	}
}

func TestANewVMFromATemplateThatCannotRunFencedIsRefused(t *testing.T) {
	h, bin := standIns(t)
	o := fenced()
	o.Fenceable = false
	if _, err := h.StartWith("a", o); !errors.Is(err, ErrTemplateNotFenceable) ||
		err.Error() != "This machine's template was made before VMs could be fenced. Make a new one with reet agent vm prepare." {
		t.Fatalf("StartWith = %v, want ErrTemplateNotFenceable", err)
	}
	if args(t, bin, "qemu-img") != "" || args(t, bin, "reet") != "" {
		t.Fatal("something was made for a refused VM")
	}
}

func TestAKeptFenceableDiskStaysFenceableUnfenced(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	h.Stop("a", 0)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if r, _ := h.read("a"); !r.Fenceable || r.Fenced {
		t.Fatalf("record = %+v, want a fenceable disk running unfenced", r)
	}
}

func TestAProxyThatDoesNotStartLeavesNothingRunning(t *testing.T) {
	for _, env := range []string{"STANDIN_EGRESS_FAILS", "STANDIN_EGRESS_DEAF"} {
		t.Run(env, func(t *testing.T) {
			h, bin := standIns(t)
			t.Setenv(env, "1")
			o := fenced()
			// More than a pipe holds, so a proxy that never reads it would block the write.
			o.Fence.Rules.Allow = []string{strings.Repeat("a", 128<<10)}
			_, err := h.StartWith("a", o)
			if err == nil || !strings.HasPrefix(err.Error(), "the VM's proxy did not start") || strings.Contains(err.Error(), "ghp_") {
				t.Fatalf("StartWith = %v", err)
			}
			if pid, err := os.ReadFile(filepath.Join(bin, "qemu.pid")); err == nil {
				if n, _ := strconv.Atoi(strings.TrimSpace(string(pid))); !gone(n, mustStart(n)) {
					t.Fatal("QEMU is still running without its proxy")
				}
			}
			pid, _ := os.ReadFile(filepath.Join(bin, "reet.pid"))
			if n, _ := strconv.Atoi(strings.TrimSpace(string(pid))); n == 0 || !gone(n, mustStart(n)) {
				t.Fatalf("the proxy (%d) is still running", n)
			}
			if _, err := os.Lstat(filepath.Join(h.Dir, "a")); !os.IsNotExist(err) {
				t.Fatalf("the half-made VM is still there: %v", err)
			}
		})
	}
}

// mustStart is pid's start time, or 0 once it has gone.
func mustStart(pid int) uint64 {
	start, _ := processStart(pid)
	return start
}

func TestAFencedStartNeedsTheReetProgram(t *testing.T) {
	h, bin := standIns(t)
	h.Reet = ""
	if _, err := h.StartWith("a", fenced()); err == nil {
		t.Fatal("a fenced VM was started with no program for its proxy")
	}
	if args(t, bin, "qemu-img") != "" {
		t.Fatal("a disk was made for a start that could not happen")
	}
}

func TestStartingAgainEndsAQEMULeftWithoutItsProxy(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	syscall.Kill(r.EgressPid, syscall.SIGKILL)
	if !gone(r.EgressPid, r.EgressStart) {
		t.Fatal("the stand-in did not die")
	}
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	if !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("the earlier QEMU still runs on the same disk")
	}
}

func TestAQEMUWhoseProxyDiedIsStoppedBeforeTheLimitIsCounted(t *testing.T) {
	h, _ := standIns(t)
	h.Limits.MaxVMs = 1
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	r, _ := h.read("a")
	syscall.Kill(r.EgressPid, syscall.SIGKILL)
	if !gone(r.EgressPid, r.EgressStart) {
		t.Fatal("the stand-in did not die")
	}
	if _, err := h.Start("b"); err != nil {
		t.Fatalf("Start = %v", err)
	}
	if !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("QEMU is still running without its proxy")
	}
}

// A kept VM's saved logins hold the fakes it was handed, so they are handed again at the next start, even after an
// unfenced one. Only fakes are kept, never a real value.
func TestAKeptVMKeepsItsFakesAcrossStarts(t *testing.T) {
	h, _ := standIns(t)
	if got := h.Fakes("a"); len(got) != 0 {
		t.Fatalf("a VM never started has fakes %v", got)
	}
	if _, err := h.StartWith("a", fenced()); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"GH_TOKEN": "ghp_fakefakefakefake"}
	if got := h.Fakes("a"); !reflect.DeepEqual(got, want) {
		t.Fatalf("fenced: Fakes = %v, want %v", got, want)
	}
	if b, _ := os.ReadFile(filepath.Join(h.Dir, "a", "vm.json")); strings.Contains(string(b), "ghp_realrealrealreal") {
		t.Fatal("the record holds the real key")
	}
	for _, o := range []StartOptions{{}, fenced()} {
		if err := h.Stop("a", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := h.StartWith("a", o); err != nil {
			t.Fatal(err)
		}
		if got := h.Fakes("a"); !reflect.DeepEqual(got, want) {
			t.Fatalf("fenced %v: Fakes = %v, want %v", o.Fence != nil, got, want)
		}
	}
}

func TestEveryProgramOfAVMRunsInAScopeOfItsOwn(t *testing.T) {
	h, bin := standIns(t)
	wrapper := filepath.Join(bin, "scope")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\necho \"$@\" >> "+wrapper+".args\nshift\nexec \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	h.scope = func() []string { return []string{wrapper, "--scope"} }
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.StartWith("b", fenced()); err != nil {
		t.Fatal(err)
	}
	ran := args(t, bin, "scope")
	for _, program := range []string{h.Passt, h.QEMU, h.Reet} {
		if !strings.Contains(ran, "--scope "+program+" ") {
			t.Errorf("%s was not started in a scope:\n%s", program, ran)
		}
	}
	// The scope's program becomes the VM's own, so the PIDs recorded are still the VM's.
	pid := func(program string) int {
		b, _ := os.ReadFile(filepath.Join(bin, program+".pid"))
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return n
	}
	if r, _ := h.read("b"); r.QEMUPid != pid("qemu") || r.EgressPid != pid("reet") {
		t.Errorf("record = %+v, want QEMU %d and proxy %d", r, pid("qemu"), pid("reet"))
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "reet.config")); len(b) == 0 {
		t.Error("the proxy started in a scope did not get its config")
	}
	if vms, _ := h.List(); len(vms) != 2 || !vms[0].Running || !vms[1].Running {
		t.Fatalf("List = %+v, want both running", vms)
	}
}

// A copied folder goes in as a read-only disk and the work comes back on a second, and a kept VM started again keeps
// both. A folder over the cap makes nothing.
func TestACopiedVMBootsWithBothDrives(t *testing.T) {
	h, bin := standIns(t)
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	vm, err := h.StartWith("a", StartOptions{CopyFrom: folder, CopyName: "site"})
	if err != nil {
		t.Fatal(err)
	}
	in, out := filepath.Join(h.Dir, "a", "in.tar"), filepath.Join(h.Dir, "a", "out.raw")
	drives := []string{
		"-drive file=" + in + ",if=none,id=din,format=raw,readonly=on -device virtio-blk-pci,drive=din,serial=reet-in",
		"-drive file=" + out + ",if=none,id=dout,format=raw -device virtio-blk-pci,drive=dout,serial=reet-out",
	}
	for _, want := range drives {
		if qemu := args(t, bin, "qemu"); !strings.Contains(qemu, want) {
			t.Errorf("QEMU's arguments lack %q:\n%s", want, qemu)
		}
	}
	if info, err := os.Stat(in); err != nil || info.Size() == 0 {
		t.Fatalf("in.tar: %v", err)
	}
	if info, err := os.Stat(out); err != nil || info.Size() != MaxCopyBytes {
		t.Fatalf("out.raw: %v, want %d bytes", err, MaxCopyBytes)
	}
	r, _ := h.read("a")
	syscall.Kill(vm.PID, syscall.SIGKILL)
	if !gone(r.QEMUPid, r.QEMUStart) {
		t.Fatal("the stand-in did not die")
	}
	os.Remove(filepath.Join(bin, "qemu.args"))
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if qemu := args(t, bin, "qemu"); !strings.Contains(qemu, drives[0]) || !strings.Contains(qemu, drives[1]) {
		t.Errorf("the kept VM started again without its disks:\n%s", qemu)
	}
	old := MaxCopyBytes
	MaxCopyBytes = 2
	t.Cleanup(func() { MaxCopyBytes = old })
	_, err = h.StartWith("c", StartOptions{CopyFrom: folder, CopyName: "site"})
	if large := (ErrTooLarge{}); !errors.As(err, &large) || large.Bytes != 5 {
		t.Fatalf("a folder over the cap: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "c")); !os.IsNotExist(err) {
		t.Fatalf("a VM refused its folder left its directory: %v", err)
	}
	MaxCopyBytes = old
	// A pack whose asker has gone stops, and leaves nothing.
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = h.StartWith("c", StartOptions{CopyFrom: folder, CopyName: "site", Ctx: ended}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a pack whose asker had gone: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "c")); !os.IsNotExist(err) {
		t.Fatalf("a pack whose asker had gone left its directory: %v", err)
	}
	// A VM given no folder has neither disk.
	os.Remove(filepath.Join(bin, "qemu.args"))
	if _, err := h.Start("b"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.Dir, "b", "in.tar")); !os.IsNotExist(err) {
		t.Fatalf("a VM with no folder has in.tar: %v", err)
	}
	if qemu := args(t, bin, "qemu"); qemu == "" || strings.Contains(qemu, "serial=reet-") {
		t.Errorf("a VM with no folder was given a copy's disks:\n%s", qemu)
	}
}
