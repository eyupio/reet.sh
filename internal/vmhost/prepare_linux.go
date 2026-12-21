package vmhost

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
)

var packageRE = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*$`)

// clearBuild ends a build VM an earlier prepare left running and removes
// what it left. The caller holds the prepare lock.
func (h *Host) clearBuild() error {
	if r, err := h.read(buildVM); err == nil {
		if err := h.stop(r, 0); err != nil {
			return err
		}
	}
	return os.RemoveAll(filepath.Join(h.Dir, buildVM))
}

// Prepare makes the machine's template: a copy of a stock image, booted once
// with a first-boot disc that installs reet, the packages and whatever the
// setup scripts install, and kept when the guest says it is done. Until then
// the template the machine has is untouched, and VMs made from it keep it.
func (h *Host) Prepare(ctx context.Context, o PrepareOptions) error {
	limits := h.Limits.WithDefaults()
	if err := limits.Valid(); err != nil {
		return err
	}
	for _, p := range o.Packages {
		if !packageRE.MatchString(p) {
			return fmt.Errorf("%q is not a package's name", p)
		}
	}
	for _, file := range []string{o.Image, o.Reet} {
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file this machine can read", file)
		}
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Minute
	}
	// Known now, so said now: not after the download and the build.
	if err := h.handPlaced(); err != nil {
		return err
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		return err
	}
	only, err := filelock.Acquire(filepath.Join(h.Dir, ".prepare.lock"))
	if errors.Is(err, filelock.ErrLocked) {
		return errors.New("Another prepare is running on this machine.")
	}
	if err != nil {
		return err
	}
	defer only.Close()
	if err := h.clearBuild(); err != nil {
		return err
	}
	if err := errors.Join(enoughMemory(hostMemory()), enoughDisk(h.Dir)); err != nil {
		return err
	}
	dir := filepath.Join(h.Dir, buildVM)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	disk, seed, console := filepath.Join(dir, "disk.qcow2"), filepath.Join(dir, "seed.iso"), filepath.Join(dir, "console.log")
	// A copy, not an overlay: the template must not need the image kept.
	for _, args := range [][]string{
		{"convert", "-O", "qcow2", o.Image, disk},
		{"resize", "-q", disk, fmt.Sprintf("%dG", limits.DiskGiB)},
	} {
		if out, err := exec.CommandContext(ctx, h.QEMUImg, args...).CombinedOutput(); err != nil {
			os.RemoveAll(dir)
			return fmt.Errorf("making the template's disk: %s", said(out, err))
		}
	}
	files := []seedFile{
		{Name: "user-data", Data: prepareUserData(o.Packages, len(o.Setup))},
		{Name: "meta-data", Data: []byte("instance-id: reet-template\nlocal-hostname: reet-vm\ndsmode: local\n")},
		// The spike's guest with KVM needed this before it asked for an address.
		{Name: "network-config", Data: []byte("version: 2\nethernets:\n  nics:\n    match: {name: \"en*\"}\n    dhcp4: true\n")},
		{Name: "reet", Path: o.Reet},
	}
	for i, script := range o.Setup {
		files = append(files, seedFile{Name: fmt.Sprintf("setup-%d", i), Data: script})
	}
	if err := writeSeed(seed, files); err != nil {
		os.RemoveAll(dir)
		return err
	}
	// From here the console is kept when the prepare fails: it says why.
	notMade := func(why string) error {
		if r, err := h.read(buildVM); err == nil {
			h.stop(r, 0)
		}
		for _, file := range []string{disk, seed, "vm.json", "qmp.sock", "chan.sock", "qemu.log", "passt.log"} {
			os.Remove(filepath.Join(dir, filepath.Base(file)))
		}
		return fmt.Errorf("The template was not made: %s. The guest's console is at %s.", why, console)
	}
	// Booted as a VM is: with the machine's VMs held, so that a stop of
	// everything either finds this guest's record or is over before the
	// question below is asked, and a machine locked meanwhile boots nothing.
	unlock, err := h.lock()
	if err == nil && h.Refuse != nil {
		if err = h.Refuse(); err != nil {
			unlock()
		}
	}
	if err != nil {
		os.RemoveAll(dir)
		return err
	}
	_, err = h.boot(buildVM, dir, disk, "", limits, StartOptions{},
		"-drive", "file="+seed+",if=none,id=s0,format=raw,readonly=on", "-device", "virtio-blk-pci,drive=s0")
	unlock()
	if err != nil {
		os.WriteFile(console, nil, 0o600)
		return notMade(err.Error())
	}
	r, err := h.read(buildVM)
	if err != nil {
		return notMade(err.Error())
	}
	// What the guest has said so far, a marked line at a time.
	shown, last, done := 0, "", false
	follow := func() {
		b, _ := os.ReadFile(console)
		for shown < len(b) {
			end := bytes.IndexByte(b[shown:], '\n')
			if end < 0 {
				return // a line still being written
			}
			line := strings.TrimRight(string(b[shown:shown+end]), "\r")
			shown += end + 1
			if at := strings.Index(line, prepareMark); at >= 0 {
				last = line[at+len(prepareMark):]
				done = done || last == "done"
				if o.Progress != nil {
					fmt.Fprintln(o.Progress, last)
				}
			}
		}
	}
	timeout := time.After(o.Timeout)
	for tick, running := 0, true; running; tick++ {
		select {
		case <-ctx.Done():
			return notMade("it was stopped")
		case <-timeout:
			return notMade(fmt.Sprintf("the guest was not done after %s", o.Timeout))
		case <-time.After(250 * time.Millisecond):
		}
		running = sameProcess(r.QEMUPid, r.QEMUStart)
		follow()
		// QEMU pauses a guest whose disk it cannot write, as when this machine's disk is full, and says nothing:
		// ask it, about once a second, rather than wait out the timeout.
		if running && tick%4 == 3 {
			if status, err := qmpStatus(filepath.Join(dir, "qmp.sock")); err == nil && status == "io-error" {
				free := ""
				if n, err := FreeBytes(h.Dir); err == nil {
					free = fmt.Sprintf(", which has %.1f GB free", float64(n)/1e9)
				}
				return notMade(fmt.Sprintf("QEMU paused the build VM because it could not write the VM's disk. "+
					"This machine's disk is most likely full: free some room for %s%s, then run reet agent vm prepare again",
					h.Dir, free))
			}
		}
	}
	// The guest has powered off; its last line may have ended without a newline.
	if b, _ := os.ReadFile(console); shown < len(b) {
		os.WriteFile(console, append(b, '\n'), 0o600)
		follow()
	}
	switch {
	case done:
	case strings.HasPrefix(last, "failed: "):
		return notMade("the guest failed at " + strings.TrimPrefix(last, "failed: "))
	default:
		if h.Refuse != nil {
			if err := h.Refuse(); err != nil { // locked meanwhile, which stops every VM
				return notMade(strings.TrimSuffix(err.Error(), "."))
			}
		}
		return notMade("the guest shut down before it was done")
	}
	end(r.PasstPid, r.PasstStart, 5*time.Second)
	if err := syncFile(disk); err != nil { // the build ran without waiting for the disk
		return notMade(err.Error())
	}
	unlock, err = h.lock()
	if err != nil {
		return notMade(strings.TrimSuffix(err.Error(), "."))
	}
	defer unlock()
	if err := h.setTemplate(disk); err != nil {
		return notMade(strings.TrimSuffix(err.Error(), "."))
	}
	return os.RemoveAll(dir)
}
