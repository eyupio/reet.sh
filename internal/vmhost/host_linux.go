package vmhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
)

// record is a VM's vm.json: what the host needs to find it again after the
// agent, or the host itself, has restarted.
type record struct {
	Name string `json:"name"`
	Base string `json:"base"`
	// A PID is the VM's only together with its start time: see sameProcess.
	QEMUPid    int       `json:"qemuPid"`
	QEMUStart  uint64    `json:"qemuStart"`
	PasstPid   int       `json:"passtPid"`
	PasstStart uint64    `json:"passtStart"`
	StartedAt  time.Time `json:"startedAt"`
}

func (h *Host) read(name string) (record, error) {
	var r record
	b, err := os.ReadFile(filepath.Join(h.Dir, name, "vm.json"))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

// processStart is when the kernel says pid started, in its own ticks: field
// 22 of /proc/<pid>/stat. A process that has exited and waits to be reaped
// does not count as there.
func processStart(pid int) (uint64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, false
	}
	// The second field is the program's name in brackets and may hold spaces.
	fields := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" {
		return 0, false
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	return start, err == nil
}

// sameProcess reports whether pid is still the process that was recorded
// with that start time. It is the only way this package decides a process
// is a VM's, so a number the kernel has given to another program since is
// never signalled.
func sameProcess(pid int, start uint64) bool {
	now, ok := processStart(pid)
	return ok && pid > 0 && now == start
}

// List gives the machine's VMs by name. A directory that holds no readable
// record is not a VM and is left out.
func (h *Host) List() ([]VM, error) {
	entries, err := os.ReadDir(h.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var vms []VM
	for _, e := range entries {
		r, err := h.read(e.Name())
		if !e.IsDir() || err != nil || r.Name != e.Name() {
			continue
		}
		vm := VM{Name: r.Name}
		if sameProcess(r.QEMUPid, r.QEMUStart) {
			vm.Running, vm.PID, vm.StartedAt = true, r.QEMUPid, r.StartedAt
		}
		if info, err := os.Stat(filepath.Join(h.Dir, r.Name, "disk.qcow2")); err == nil {
			vm.DiskBytes = info.Size()
		}
		vms = append(vms, vm)
	}
	sort.Slice(vms, func(i, j int) bool { return vms[i].Name < vms[j].Name })
	return vms, nil
}

// lock keeps two starts from both taking the last place, or the same name.
func (h *Host) lock() (func(), error) {
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		f, err := filelock.Acquire(filepath.Join(h.Dir, ".lock"))
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, filelock.ErrLocked) || time.Now().After(end) {
			return nil, fmt.Errorf("another VM is being started on this machine: %w", err)
		}
	}
}

// Start makes a VM as an overlay on the template and boots it, or boots the
// kept disk of a VM that is stopped. It never falls back to anything else: a
// start that cannot use KVM fails with QEMU's own error.
func (h *Host) Start(name string) (VM, error) {
	if err := ValidName(name); err != nil {
		return VM{}, err
	}
	limits := h.Limits.WithDefaults()
	if err := limits.Valid(); err != nil {
		return VM{}, err
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		return VM{}, err
	}
	unlock, err := h.lock()
	if err != nil {
		return VM{}, err
	}
	defer unlock()
	vms, err := h.List()
	if err != nil {
		return VM{}, err
	}
	running := 0
	for _, vm := range vms {
		if vm.Running && vm.Name == name {
			return VM{}, fmt.Errorf("%s is already running", name)
		}
		if vm.Running {
			running++
		}
	}
	if running >= limits.MaxVMs {
		return VM{}, fmt.Errorf("This machine runs at most %d VMs at once and %d are running.", limits.MaxVMs, running)
	}
	dir := filepath.Join(h.Dir, name)
	disk := filepath.Join(dir, "disk.qcow2")
	made := false
	switch info, err := os.Lstat(dir); {
	case errors.Is(err, os.ErrNotExist):
		if err := os.Mkdir(dir, 0o700); err != nil {
			return VM{}, err
		}
		made = true
		out, err := exec.Command(h.QEMUImg, "create", "-q", "-f", "qcow2", "-b", h.Template(), "-F", "qcow2", disk,
			fmt.Sprintf("%dG", limits.DiskGiB)).CombinedOutput()
		if err != nil {
			os.RemoveAll(dir)
			return VM{}, fmt.Errorf("making the VM's disk: %s", said(out, err))
		}
	case err != nil:
		return VM{}, err
	case !info.IsDir():
		return VM{}, fmt.Errorf("%s is not a VM's directory", dir)
	default:
		if _, err := os.Stat(disk); err != nil {
			return VM{}, fmt.Errorf("%s has no disk to start again", name)
		}
	}
	vm, err := h.boot(name, dir, disk, limits)
	if err != nil && made {
		os.RemoveAll(dir)
	}
	return vm, err
}

// said is what a program printed, or failing that how it ended.
func said(out []byte, err error) string {
	if text := strings.TrimSpace(string(out)); text != "" {
		return text
	}
	return err.Error()
}

// boot starts passt and QEMU for a disk that exists, each in a session of
// its own so that neither ends with the agent, and records them.
func (h *Host) boot(name, dir, disk string, limits Limits) (VM, error) {
	in := func(file string) string { return filepath.Join(dir, file) }
	for _, socket := range []string{"chan.sock", "qmp.sock"} {
		os.Remove(in(socket)) // left by an earlier run of this VM
	}
	// passt and QEMU get one end each of a connected pair, so there is no
	// socket file for another user of the host to connect to.
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return VM{}, err
	}
	ends := [2]*os.File{os.NewFile(uintptr(pair[0]), "passt"), os.NewFile(uintptr(pair[1]), "qemu")}
	defer ends[0].Close()
	defer ends[1].Close()
	start := func(log string, end *os.File, program string, args ...string) (*exec.Cmd, chan struct{}, error) {
		out, err := os.OpenFile(in(log), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return nil, nil, err
		}
		defer out.Close()
		cmd := exec.Command(program, args...)
		cmd.Stdout, cmd.Stderr = out, out
		cmd.ExtraFiles = []*os.File{end} // file 3 in the program
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		exited := make(chan struct{})
		go func() { cmd.Wait(); close(exited) }()
		return cmd, exited, nil
	}
	// --no-map-gw: the guest must not reach the host through the gateway's address.
	passt, _, err := start("passt.log", ends[0], h.Passt, "-f", "-F", "3", "--no-map-gw")
	if err != nil {
		return VM{}, fmt.Errorf("passt did not start: %w", err)
	}
	cpu := "host"
	if h.Accel != "kvm" {
		cpu = "max"
	}
	args := []string{"-M", "q35", "-accel", h.Accel, "-cpu", cpu, "-smp", strconv.Itoa(limits.CPUs),
		"-m", strconv.Itoa(limits.MemoryMiB), "-display", "none", "-no-reboot",
		"-serial", "file:" + in("console.log"),
		"-drive", "file=" + disk + ",if=none,id=d0,format=qcow2", "-device", "virtio-blk-pci,drive=d0",
		"-netdev", "socket,id=n0,fd=3", "-device", "virtio-net-pci,netdev=n0",
		"-device", "virtio-serial-pci", "-chardev", "socket,id=c0,path=" + in("chan.sock") + ",server=on,wait=off",
		"-device", "virtserialport,chardev=c0,name=reet.0",
		"-qmp", "unix:" + in("qmp.sock") + ",server=on,wait=off"}
	if h.RunAs != "" {
		// QEMU changes user once it has opened what it needs: a flaw in the
		// hypervisor must not be root on the host.
		args = append(args, "-runas", h.RunAs)
	}
	qemu, exited, err := start("qemu.log", ends[1], h.QEMU, args...)
	if err != nil {
		passt.Process.Signal(syscall.SIGTERM)
		return VM{}, fmt.Errorf("QEMU did not start: %w", err)
	}
	select {
	case <-exited:
		passt.Process.Signal(syscall.SIGTERM)
		out, _ := os.ReadFile(in("qemu.log"))
		return VM{}, fmt.Errorf("QEMU did not start: %s", said(out, errors.New("it exited at once and said nothing")))
	case <-time.After(h.settle):
	}
	r := record{Name: name, Base: h.Template(), QEMUPid: qemu.Process.Pid, PasstPid: passt.Process.Pid,
		StartedAt: time.Now().UTC().Truncate(time.Second)}
	r.QEMUStart, _ = processStart(r.QEMUPid)
	r.PasstStart, _ = processStart(r.PasstPid)
	b, err := json.Marshal(r)
	if err == nil {
		if err = os.WriteFile(in("vm.json.new"), b, 0o600); err == nil {
			err = os.Rename(in("vm.json.new"), in("vm.json"))
		}
	}
	if err != nil {
		qemu.Process.Signal(syscall.SIGTERM)
		passt.Process.Signal(syscall.SIGTERM)
		return VM{}, err
	}
	return VM{Name: name, Running: true, PID: r.QEMUPid, StartedAt: r.StartedAt}, nil
}
