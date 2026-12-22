package vmhost

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What a VM gave back at an earlier stop must not pass for what it did since: a guest that is killed gives nothing.
func TestAStartClearsTheWorkAnEarlierStopGave(t *testing.T) {
	h, _ := standIns(t)
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "index.html"), "hello")
	if _, err := h.StartWith("a", StartOptions{CopyFrom: folder, CopyName: "site"}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(h.Dir, "a", "out.raw")
	f, err := os.OpenFile(out, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("work.json, given at an earlier stop")
	f.Close()
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 512)
	f, err = os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Read(head); err != nil || !bytes.Equal(head, make([]byte, 512)) {
		t.Fatalf("the earlier work is still there: %q, %v", bytes.TrimRight(head, "\x00"), err)
	}
	if info, _ := f.Stat(); info.Size() != MaxCopyBytes {
		t.Fatalf("out.raw is now %d bytes", info.Size())
	}
}

// A record that cannot be read may be of a VM that runs, on any template: it is not started over, deleted, or its base
// swept. One that is missing is what a start cut short leaves, and is cleared.
func TestAVMWhoseRecordCannotBeReadIsLeftAlone(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(h.Dir, "a", "vm.json")
	good, _ := os.ReadFile(record)
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(h.Dir, "template-1577836800000000000.qcow2")
	writeFile(t, old, "an earlier template")
	writeFile(t, record, "")
	for what, err := range map[string]error{"start": func() error { _, err := h.Start("a"); return err }(), "destroy": h.Destroy("a")} {
		if err == nil || !strings.Contains(err.Error(), "The record of the VM in "+filepath.Join(h.Dir, "a")+" cannot be read") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := h.Destroy("b"); err == nil {
		t.Error("a VM that was never there was destroyed")
	}
	h.sweepBases()
	if _, err := os.Stat(old); err != nil {
		t.Errorf("a template was swept while a VM's base is not known: %v", err)
	}
	writeFile(t, record, string(good))
	h.sweepBases()
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a template nothing uses is still there: %v", err)
	}
	os.Remove(record)
	if err := h.Destroy("a"); err != nil {
		t.Errorf("a VM with no record: %v", err)
	}
}

func TestAStartIsRefusedWhereTheMachineHasNoMemoryLeft(t *testing.T) {
	const pressure = "some avg10=30.00 avg60=0.00 avg300=0.00 total=1\nfull avg10=%s avg60=0.00 avg300=0.00 total=1\n"
	for name, c := range map[string]struct {
		available, stalled string
		refused            bool
	}{
		"room":            {"8000000", "0.00", false},
		"a little":        {"900000", "9.99", false},
		"a twentieth":     {"800000", "0.00", true},
		"stalled":         {"8000000", "10.00", true},
		"nothing is said": {"", "", false},
	} {
		meminfo, stalls := "MemTotal:       16000000 kB\nMemFree:          100000 kB\nMemAvailable:   "+c.available+" kB\n", strings.Replace(pressure, "%s", c.stalled, 1)
		if c.available == "" {
			meminfo, stalls = "", ""
		}
		if err := enoughMemory([]byte(meminfo), []byte(stalls)); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	// ZFS's own cache is given back when it is asked for, down to its least.
	low := "MemTotal: 16000000 kB\nMemAvailable: 300000 kB\n"
	for size, refused := range map[string]bool{"9000000000": false, "1000000000": true} {
		arc := arcstats([]byte("5 1 0x01 147 39984\nname type data\nc_min 4 1000000000\nc_max 4 15000000000\nsize 4 " + size + "\n"))
		if err := enoughMemory([]byte(low+arc), nil); (err != nil) != refused {
			t.Errorf("a cache of %s: %v", size, err)
		}
	}
	h, _ := standIns(t)
	was := hostMemory
	hostMemory = func() ([]byte, []byte) {
		return []byte("MemTotal: 16000000 kB\nMemAvailable: 1000 kB\n"), nil
	}
	t.Cleanup(func() { hostMemory = was })
	if _, err := h.Start("a"); err == nil || !strings.Contains(err.Error(), "almost out of memory") {
		t.Fatalf("Start = %v", err)
	}
	if left := entries(t, h.Dir); len(left) != 2 || left[0] != ".lock" {
		t.Fatalf("the refused start left %v", left)
	}
}

// A guest can write to its console without end, onto this machine's disk.
func TestAConsoleIsCutWhenItHasGrownTooLong(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	console := filepath.Join(h.Dir, "a", "console.log")
	size := func() int64 {
		if _, err := h.List(); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(console)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	writeFile(t, console, "login:")
	if n := size(); n != 6 {
		t.Fatalf("a short console is now %d bytes", n)
	}
	if err := os.Truncate(console, maxConsole+1); err != nil {
		t.Fatal(err)
	}
	if n := size(); n != 0 {
		t.Fatalf("a console over the cap is still %d bytes", n)
	}
}

// A folder takes minutes to pack: the machine's other VMs are not held meanwhile, and what a pack leaves is cleared.
func TestAFolderIsPackedBeforeTheMachinesVMsAreHeld(t *testing.T) {
	h, _ := standIns(t)
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "index.html"), "hello")
	left := filepath.Join(h.Dir, ".copy-left")
	writeFile(t, filepath.Join(left, "in.tar"), "half a copy")
	recent := filepath.Join(h.Dir, ".copy-now")
	writeFile(t, filepath.Join(recent, "in.tar"), "another's copy")
	then := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(left, then, then); err != nil {
		t.Fatal(err)
	}
	// Refuse is asked with the VMs held: by then the folder is packed.
	h.Refuse = func() error {
		packed, _ := filepath.Glob(filepath.Join(h.Dir, ".copy-*", "out.raw"))
		if len(packed) != 1 {
			t.Errorf("the VMs were held before the folder was packed: %v", packed)
		}
		return nil
	}
	if _, err := h.StartWith("a", StartOptions{CopyFrom: folder, CopyName: "site"}); err != nil {
		t.Fatal(err)
	}
	if copies, _ := filepath.Glob(filepath.Join(h.Dir, ".copy-*")); len(copies) != 1 || copies[0] != recent {
		t.Fatalf("left beside the VMs: %v", copies)
	}
	if vms, err := h.List(); err != nil || len(vms) != 1 {
		t.Fatalf("listed: %+v, %v", vms, err)
	}
	// One that is refused leaves none of its own.
	h.Refuse = func() error { return errors.New("no") }
	if _, err := h.StartWith("b", StartOptions{CopyFrom: folder, CopyName: "site"}); err == nil {
		t.Fatal("started")
	}
	if copies, _ := filepath.Glob(filepath.Join(h.Dir, ".copy-*")); len(copies) != 1 {
		t.Fatalf("a refused start left %v", copies)
	}
}

// QEMU says when its guest runs: a start waits for that, not for the whole time it is given to fail in.
func TestAStartEndsWhenQEMUSaysItsGuestRuns(t *testing.T) {
	h, _ := standIns(t)
	h.settle = 10 * time.Second
	was := qmpStatus
	qmpStatus = func(string) (string, error) { return "running", nil }
	t.Cleanup(func() { qmpStatus = was })
	began := time.Now()
	if _, err := h.Start("a"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("the start took %s", took)
	}
	if h.Stuck("a") {
		t.Fatal("a VM that runs is stuck")
	}
	qmpStatus = func(string) (string, error) { return "io-error", nil }
	if !h.Stuck("a") {
		t.Fatal("a VM QEMU paused is not stuck")
	}
}

// Locking the machine stops every VM, the build's too: that is what is said, not that the guest gave up.
func TestAPrepareCutShortByALockSaysSo(t *testing.T) {
	h, _ := standIns(t)
	t.Setenv("STANDIN_CONSOLE", "the kernel was going down")
	asked := 0
	h.Refuse = func() error {
		if asked++; asked > 1 {
			return errors.New("This machine is locked.")
		}
		return nil
	}
	err := h.Prepare(context.Background(), preparing(t, &bytes.Buffer{}))
	if err == nil || !strings.HasPrefix(err.Error(), "The template was not made: This machine is locked. The guest's console") {
		t.Fatalf("Prepare = %v", err)
	}
}

// A proxy that is renewing a sign-in finishes before it goes, and one that never stops is killed.
func TestEndWaitsForWhatAProgramFinishesFirst(t *testing.T) {
	for name, c := range map[string]struct {
		grace    time.Duration
		finishes bool
	}{"given time": {10 * time.Second, true}, "out of time": {200 * time.Millisecond, false}} {
		dir := t.TempDir()
		ready, done := filepath.Join(dir, "ready"), filepath.Join(dir, "done")
		cmd := exec.Command("sh", "-c", `trap 'sleep 1; : > "$2"; exit' TERM; : > "$1"; while :; do sleep 0.05; done`, "sh", ready, done)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go cmd.Wait()
		for _, err := os.Stat(ready); err != nil; _, err = os.Stat(ready) {
			time.Sleep(10 * time.Millisecond)
		}
		start, _ := processStart(cmd.Process.Pid)
		if err := end(cmd.Process.Pid, start, c.grace); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(done); (err == nil) != c.finishes {
			t.Errorf("%s: finished %v, want %v", name, err == nil, c.finishes)
		}
	}
}
