package vmhost

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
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
