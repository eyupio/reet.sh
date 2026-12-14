package vmhost

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A real guest, for a machine that has QEMU and passt: it is not run in CI.
// REET_VM_DEVICE_IMAGE names a stock cloud image to use as the template, and
// REET_VM_DEVICE_ACCEL may be tcg where there is no KVM.
func TestDeviceARealGuestBootsStopsAndStartsAgain(t *testing.T) {
	image := os.Getenv("REET_VM_DEVICE_IMAGE")
	if image == "" {
		t.Skip("set REET_VM_DEVICE_IMAGE to a stock cloud image to boot a real guest")
	}
	h := New(t.TempDir(), Limits{})
	if accel := os.Getenv("REET_VM_DEVICE_ACCEL"); accel != "" {
		h.Accel = accel
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	from, err := os.Open(image)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	to, err := os.OpenFile(h.Template(), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o400)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Destroy("d") })
	console := filepath.Join(h.Dir, "d", "console.log")
	// QEMU starts the console's file afresh at each boot.
	boot := func(which string) {
		t.Helper()
		began := time.Now()
		if _, err := h.Start("d"); err != nil {
			t.Fatalf("the %s start: %v", which, err)
		}
		for !time.Now().After(began.Add(5 * time.Minute)) {
			if b, _ := os.ReadFile(console); bytes.Contains(b, []byte("login:")) {
				t.Logf("the %s boot reached login: in %s", which, time.Since(began).Round(time.Second))
				return
			}
			time.Sleep(time.Second)
		}
		b, _ := os.ReadFile(console)
		t.Fatalf("the %s boot showed no login: in 5 minutes; the console ends:\n%s", which, b[max(0, len(b)-2000):])
	}
	boot("first")
	r, err := h.read("d")
	if err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		status, _ := os.ReadFile("/proc/" + strconv.Itoa(r.QEMUPid) + "/status")
		if !bytes.Contains(status, []byte("\nUid:\t65534\t65534\t")) {
			t.Errorf("QEMU is not running as nobody on a root agent:\n%s", status)
		}
	}
	grace := 90 * time.Second
	began := time.Now()
	if err := h.Stop("d", grace); err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	b, _ := os.ReadFile(console)
	if took >= grace || !bytes.Contains(b, []byte("Power down")) {
		t.Fatalf("the guest did not shut itself down (Stop took %s); the console ends:\n%s", took.Round(time.Second), b[max(0, len(b)-2000):])
	}
	t.Logf("the guest shut itself down in %s", took.Round(time.Second))
	if sameProcess(r.QEMUPid, r.QEMUStart) || sameProcess(r.PasstPid, r.PasstStart) {
		t.Fatal("QEMU or passt is still running after Stop")
	}
	boot("second")
	if err := h.Destroy("d"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, "d")); !os.IsNotExist(err) {
		t.Fatalf("the VM's directory after Destroy: %v", err)
	}
}

// A template made from the same stock image, and a VM from it. The guest has
// no packages installed unless REET_VM_DEVICE_ONLINE is set: where this runs
// without a network, apt would only fail.
func TestDeviceATemplateIsPreparedAndAVMBootsFromIt(t *testing.T) {
	image := os.Getenv("REET_VM_DEVICE_IMAGE")
	if image == "" {
		t.Skip("set REET_VM_DEVICE_IMAGE to a stock cloud image to prepare a real template")
	}
	reet := filepath.Join(t.TempDir(), "reet")
	build := exec.Command("go", "build", "-o", reet, "github.com/eyupio/reet.sh/cmd/reet")
	build.Env = append(os.Environ(), "CGO_ENABLED=0") // as a release is built: it must run in a guest as it is
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building reet: %v\n%s", err, out)
	}
	h := New(t.TempDir(), Limits{})
	if accel := os.Getenv("REET_VM_DEVICE_ACCEL"); accel != "" {
		h.Accel = accel
	}
	var progress bytes.Buffer
	o := PrepareOptions{
		Image: image, Reet: reet, Timeout: 25 * time.Minute, Progress: &progress,
		Setup: [][]byte{[]byte("#!/bin/sh\necho \"REET-PREPARE: setup ran as $(id -un) in $HOME\"\n")},
	}
	if os.Getenv("REET_VM_DEVICE_ONLINE") != "" {
		o.Packages = []string{"tmux", "git", "gh", "curl", "ca-certificates"}
	}
	began := time.Now()
	if err := h.Prepare(context.Background(), o); err != nil {
		b, _ := os.ReadFile(filepath.Join(h.Dir, buildVM, "console.log"))
		t.Fatalf("%v\nprogress:\n%s\nthe console ends:\n%s", err, progress.String(), b[max(0, len(b)-3000):])
	}
	t.Logf("the template was made in %s; the guest said:\n%s", time.Since(began).Round(time.Second), progress.String())
	for _, line := range []string{"installed reet ", "setup ran as ubuntu in /home/ubuntu\n", "ran setup script 1 of 1\n", "done\n"} {
		if !strings.Contains(progress.String(), line) {
			t.Errorf("the guest never said %q", line)
		}
	}
	if to, err := os.Readlink(h.Template()); err != nil || !strings.HasPrefix(to, "template-") {
		t.Fatalf("the template is not a link to a dated file: %q %v", to, err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, buildVM)); !os.IsNotExist(err) {
		t.Fatalf("the build directory after a prepare that worked: %v", err)
	}

	// A VM's disk may be larger than its template's, and the guest takes the room.
	h.Limits.DiskGiB = 24
	t.Cleanup(func() { h.Destroy("d") })
	began = time.Now()
	if _, err := h.Start("d"); err != nil {
		t.Fatal(err)
	}
	// Handed over as a start hands them: at once, while the guest boots.
	gave := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		gave <- h.GiveSignIns(ctx, "d", map[string]string{"B_TOKEN": "not-a-real-token", "A_KEY": "not a real key, with $ and \"quotes\""})
	}()
	console := filepath.Join(h.Dir, "d", "console.log")
	grew := regexp.MustCompile(`REET-VM: root (\d+)G`)
	for !time.Now().After(began.Add(8 * time.Minute)) {
		b, _ := os.ReadFile(console)
		if m := grew.FindSubmatch(b); m != nil && bytes.Contains(b, []byte("login:")) {
			if size, _ := strconv.Atoi(string(m[1])); size <= 20 {
				t.Fatalf("the VM's root is %dG on a 24 GiB disk: it did not grow", size)
			}
			t.Logf("a VM from the template reached login: in %s with a root of %sG", time.Since(began).Round(time.Second), m[1])
			if err := <-gave; err != nil {
				b, _ = os.ReadFile(console)
				// The unit ran long before the console's end: show what it and reet said.
				said := regexp.MustCompile(`(?m)^.*(REET-VM|signins|defaults|reet\[).*$`).FindAll(b, -1)
				t.Fatalf("the guest did not take its sign-ins: %v; the console says of it:\n%s", err, bytes.Join(said, []byte("\n")))
			}
			t.Logf("the guest had its sign-ins %s after the start", time.Since(began).Round(time.Second))
			// The guest says it has them before it has written them down and said so on its console.
			for named := time.Now(); ; time.Sleep(time.Second) {
				b, _ = os.ReadFile(console)
				if bytes.Contains(b, []byte("REET-VM: sign-ins A_KEY B_TOKEN")) {
					break
				}
				if time.Since(named) > time.Minute {
					t.Fatalf("the console does not name the sign-ins a minute after the guest took them; it ends:\n%s", b[max(0, len(b)-1500):])
				}
			}
			if bytes.Contains(b, []byte("not-a-real")) || bytes.Contains(b, []byte("not a real")) {
				t.Fatalf("the console shows a sign-in's value; it ends:\n%s", b[max(0, len(b)-3000):])
			}
			return
		}
		time.Sleep(time.Second)
	}
	b, _ := os.ReadFile(console)
	t.Fatalf("the VM showed no login: and root size in 8 minutes; the console ends:\n%s", b[max(0, len(b)-3000):])
}
