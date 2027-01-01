package vmhost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/vmegress"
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
	// Fenced is whether this run has no network device and a proxy, the
	// egress process. Fenceable is the disk's mark, made with it.
	Fenced      bool   `json:"fenced,omitempty"`
	Fenceable   bool   `json:"fenceable,omitempty"`
	EgressPid   int    `json:"egressPid,omitempty"`
	EgressStart uint64 `json:"egressStart,omitempty"`
	// Fakes are the stand-ins a fenced start handed, by vmegress.Key.KeptAs, so the next one hands the same. Never a real value.
	Fakes map[string]string `json:"fakes,omitempty"`
	// Project is the project the VM was made for, and VarNames the variables of it that this run was handed, joined by
	// commas. Never a value. VarsHanded is whether this run's guest has said that it has them. TakesVars is the disk's
	// mark, made with it: see StartOptions.VarsTemplate. An older reet reads the record all the same and writes it without
	// the four, so its VM is then refused variables.
	Project    string `json:"project,omitempty"`
	VarNames   string `json:"varNames,omitempty"`
	VarsHanded bool   `json:"varsHanded,omitempty"`
	TakesVars  bool   `json:"takesVars,omitempty"`
}

// VarsOf is the project that the VM name was made for, the names of the variables it was last started with and whether its
// guest then said that it has them, or nothing for a VM that is not there.
func (h *Host) VarsOf(name string) (project, varNames string, handed bool, err error) {
	r, err := h.read(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, unreadable(filepath.Join(h.Dir, name))
	}
	return r.Project, r.VarNames, r.VarsHanded, nil
}

// noteVarsHanded records that the guest of this run has its project's variables. Destroying another VM can hold the lock for
// longer than lockWait, and a hand-over that is not recorded ends the VM, so it waits for as long as ctx lasts: whoever
// serves a VM bounds that (vmSignInWait in internal/scan).
func (h *Host) noteVarsHanded(ctx context.Context, run record) error {
	unlock, err := h.lockUntil(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	r, err := h.read(run.Name)
	if err != nil {
		return err
	}
	if r.QEMUPid != run.QEMUPid || r.QEMUStart != run.QEMUStart {
		return fmt.Errorf("%s was started again meanwhile.", run.Name)
	}
	r.VarsHanded = true
	return h.write(r)
}

// TemplateID tells the file that new VMs are made from now from any other that takes its place or is written into it. It
// is "" where there is none.
func (h *Host) TemplateID() string {
	base := h.base()
	info, err := os.Stat(base)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s %d %d %d", filepath.Base(base), info.Sys().(*syscall.Stat_t).Ino, info.Size(), info.ModTime().UnixNano())
}

// Fakes are the stand-ins name's last fenced start handed, by vmegress.Key.KeptAs, or none.
func (h *Host) Fakes(name string) map[string]string {
	r, _ := h.read(name)
	return r.Fakes
}

func (h *Host) read(name string) (record, error) {
	var r record
	b, err := os.ReadFile(filepath.Join(h.Dir, name, "vm.json"))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

// write keeps r as its VM's record, on the disk by the time it returns: one lost with the machine's power would leave
// a VM that nothing knows the base of.
func (h *Host) write(r record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	dir := filepath.Join(h.Dir, r.Name)
	path := filepath.Join(dir, "vm.json")
	f, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(path+".new", path)
	}
	if err != nil {
		return err
	}
	return syncFile(dir)
}

// unreadable is a VM whose record is there and cannot be read.
func unreadable(dir string) error {
	return fmt.Errorf("The record of the VM in %s cannot be read, so reet leaves it alone. If it is not running and you do not need it, delete that folder.", dir)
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
// record is not a VM and is left out. A fenced VM half gone is stopped.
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
		// The directory a template is built in holds a record too, and is no VM.
		if !e.IsDir() || err != nil || r.Name != e.Name() || ValidName(r.Name) != nil {
			continue
		}
		vm := VM{Name: r.Name, Fenced: r.Fenced, Fenceable: r.Fenceable}
		// A fenced VM's QEMU and proxy run together: whichever has gone, the other is stopped. QEMU has no way out
		// without its proxy, and the proxy holds the real keys.
		if r.Fenced && sameProcess(r.QEMUPid, r.QEMUStart) != sameProcess(r.EgressPid, r.EgressStart) {
			h.stop(r, 0)
		}
		if sameProcess(r.QEMUPid, r.QEMUStart) && (!r.Fenced || sameProcess(r.EgressPid, r.EgressStart)) {
			vm.Running, vm.PID, vm.StartedAt = true, r.QEMUPid, r.StartedAt
		}
		vm.DiskBytes = takes(filepath.Join(h.Dir, r.Name))
		// QEMU appends to the console, and the guest can write without end.
		if console := filepath.Join(h.Dir, r.Name, "console.log"); tooLong(console) {
			os.Truncate(console, 0)
		}
		vms = append(vms, vm)
	}
	sort.Slice(vms, func(i, j int) bool { return vms[i].Name < vms[j].Name })
	return vms, nil
}

// takes is what a VM's files take of the disk: they are sparse, and shrink inside.
func takes(dir string) (bytes int64) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if info, err := f.Info(); err == nil && info.Mode().IsRegular() {
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				bytes += st.Blocks * 512
			}
		}
	}
	return bytes
}

// maxConsole is the most of a guest's console that is kept.
const maxConsole = 8 << 20

func tooLong(console string) bool {
	info, err := os.Lstat(console)
	return err == nil && info.Mode().IsRegular() && info.Size() > maxConsole
}

// Stuck is whether QEMU paused a running VM because this machine's disk could not take what it wrote.
func (h *Host) Stuck(name string) bool {
	status, err := qmpStatus(filepath.Join(h.Dir, name, "qmp.sock"))
	return err == nil && status == "io-error"
}

// base is the file a new VM's disk is made on: what the template points to
// once a prepare has made it a link, or the template itself where it is a
// plain file put there by hand. The link's own name must never go into an
// overlay, which would then follow it to the next template.
func (h *Host) base() string {
	target, err := os.Readlink(h.Template())
	if err != nil {
		return h.Template()
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(h.Dir, target)
	}
	return target
}

// inUse is the bases the machine's VMs stand on, each with its VMs' names.
func (h *Host) inUse() map[string][]string {
	used := map[string][]string{}
	entries, _ := os.ReadDir(h.Dir)
	for _, e := range entries {
		if r, err := h.read(e.Name()); err == nil && e.IsDir() && r.Name == e.Name() && r.Base != "" {
			used[r.Base] = append(used[r.Base], r.Name)
		}
	}
	return used
}

var datedRE = regexp.MustCompile(`^template-\d+\.qcow2$`)

// sweepBases removes each earlier template that no VM stands on any more.
// The caller holds the lock.
func (h *Host) sweepBases() {
	entries, _ := os.ReadDir(h.Dir)
	for _, e := range entries {
		// A VM whose record cannot be read may stand on any of them.
		if _, err := h.read(e.Name()); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return
		}
	}
	dated, _ := filepath.Glob(filepath.Join(h.Dir, "template-*.qcow2"))
	used, current := h.inUse(), h.base()
	for _, file := range dated {
		// Only names reet gives: a template-backup.qcow2 is the owner's own.
		if datedRE.MatchString(filepath.Base(file)) && file != current && len(used[file]) == 0 {
			os.Remove(file)
		}
	}
}

// setTemplate makes disk the machine's template. VMs made before keep the
// base they stand on. The caller holds the lock.
func (h *Host) setTemplate(disk string) error {
	if err := h.handPlaced(); err != nil {
		return err
	}
	link := h.Template()
	dated := fmt.Sprintf("template-%d.qcow2", time.Now().UnixNano())
	if err := os.Chmod(disk, 0o400); err != nil {
		return err
	}
	if err := os.Rename(disk, filepath.Join(h.Dir, dated)); err != nil {
		return err
	}
	// Made under another name and moved over, so there is never a moment
	// with no template.
	os.Remove(link + ".new")
	err := os.Symlink(dated, link+".new")
	if err == nil {
		err = os.Rename(link+".new", link)
	}
	if err != nil {
		os.Remove(filepath.Join(h.Dir, dated)) // no template names it, and nothing else would
		return err
	}
	h.sweepBases()
	return nil
}

// handPlaced refuses a new template while a VM's disk names the template's
// own path, as every VM made before templates were links does, whether a
// file or a link was put there: that path is about to hold another disk.
func (h *Host) handPlaced() error {
	names := h.inUse()[h.Template()]
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return fmt.Errorf("These VMs were made from a template put there by hand and would lose it: %s. Destroy them first.",
		strings.Join(names, ", "))
}

// virtualGiB is the size a qcow2 file says its disk is, rounded up, or zero
// for a file that is no qcow2.
func virtualGiB(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	header := make([]byte, 32)
	if _, err := io.ReadFull(f, header); err != nil || string(header[:4]) != "QFI\xfb" {
		return 0
	}
	return int((binary.BigEndian.Uint64(header[24:]) + 1<<30 - 1) >> 30)
}

// lockWait bounds a wait for the VMs' lock. Tests replace it.
var lockWait = 15 * time.Second

// lock keeps two starts from both taking the last place, or the same name.
func (h *Host) lock() (func(), error) {
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	return h.lockUntil(ctx)
}

// lockUntil is lock with a wait that ends with ctx.
func (h *Host) lockUntil(ctx context.Context) (func(), error) {
	for ; ; time.Sleep(100 * time.Millisecond) {
		f, err := filelock.Acquire(filepath.Join(h.Dir, ".lock"))
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, filelock.ErrLocked) || ctx.Err() != nil {
			return nil, errors.New("this machine is busy with another VM. Try again in a moment.")
		}
	}
}

// Start makes a VM as an overlay on the template and boots it, or boots the
// kept disk of a VM that is stopped. It never falls back to anything else: a
// start that cannot use KVM fails with QEMU's own error.
func (h *Host) Start(name string) (VM, error) { return h.StartWith(name, StartOptions{}) }

// StartWith is Start, fenced where o says so.
func (h *Host) StartWith(name string, o StartOptions) (VM, error) {
	if err := ValidName(name); err != nil {
		return VM{}, err
	}
	if o.Fence != nil && h.Reet == "" {
		return VM{}, errors.New("this program's own path is not known, so a fenced VM's proxy cannot start")
	}
	limits := h.Limits.WithDefaults()
	if err := limits.Valid(); err != nil {
		return VM{}, err
	}
	if err := os.MkdirAll(h.Dir, 0o700); err != nil {
		return VM{}, err
	}
	// Packed before the machine's VMs are held: a large folder takes minutes, and every other VM would wait for it.
	packed := ""
	if _, err := os.Lstat(filepath.Join(h.Dir, name)); o.CopyFrom != "" && errors.Is(err, os.ErrNotExist) {
		if err := h.room(name, limits, false); err != nil { // the pack says itself what it needs of the disk
			return VM{}, err
		}
		if packed, err = h.packing(); err != nil {
			return VM{}, err
		}
		defer os.RemoveAll(packed)
		if err := copyIn(packed, name, o); err != nil {
			return VM{}, err
		}
	}
	unlock, err := h.lock()
	if err != nil {
		return VM{}, err
	}
	defer unlock()
	if h.Refuse != nil {
		if err := h.Refuse(); err != nil {
			return VM{}, err
		}
	}
	dir := filepath.Join(h.Dir, name)
	disk := filepath.Join(dir, "disk.qcow2")
	base, made := h.base(), false
	info, err := os.Lstat(dir)
	// A kept VM may start on a disk that is nearly full: it may be the way to get its work back.
	if err := h.room(name, limits, errors.Is(err, os.ErrNotExist)); err != nil {
		return VM{}, err
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		if o.Fence != nil && !o.Fenceable {
			return VM{}, ErrTemplateNotFenceable
		}
		if o.takesVars = o.VarsTemplate != "" && o.VarsTemplate == h.TemplateID(); (o.SharedVars || o.VarNames != "") && !o.takesVars {
			return VM{}, ErrTemplateNoVars
		}
		// qemu-img would make the smaller disk without a word, and the guest
		// would find its filesystem cut short.
		if needs := virtualGiB(base); needs > limits.DiskGiB {
			return VM{}, fmt.Errorf("The template's disk is %d GiB and a VM's disk on this machine may be %d GiB at most. "+
				"Raise the limit with reet agent vm limits --disk-gib %d, or make the template again.", needs, limits.DiskGiB, needs)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return VM{}, err
		}
		made = true
		if o.CopyFrom != "" {
			err := errors.Join(os.Rename(filepath.Join(packed, "in.tar"), filepath.Join(dir, "in.tar")),
				os.Rename(filepath.Join(packed, "out.raw"), filepath.Join(dir, "out.raw")))
			if err != nil {
				os.RemoveAll(dir)
				return VM{}, err
			}
		}
		out, err := exec.Command(h.QEMUImg, "create", "-q", "-f", "qcow2", "-b", base, "-F", "qcow2", disk,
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
		// A kept disk stands on the base it was made from, whatever the
		// template has become since.
		earlier, err := h.read(name)
		if err != nil {
			return VM{}, unreadable(dir)
		}
		base, o.Fenceable = earlier.Base, earlier.Fenceable
		if o.Fence != nil && !o.Fenceable {
			return VM{}, ErrNotFenceable
		}
		// A VM belongs to the project it was made for. One with none on record was made before that had variables.
		if o.Project == "" {
			o.Project = earlier.Project
		} else if earlier.Project != "" && o.Project != earlier.Project {
			return VM{}, ErrOtherProject
		}
		if o.takesVars = earlier.TakesVars; (o.SharedVars || o.VarNames != "") && !o.takesVars {
			return VM{}, ErrNoVars
		}
		// A QEMU left without its proxy is not running, and must not share the disk with the next.
		if err := h.stop(earlier, 0); err != nil {
			return VM{}, err
		}
	}
	vm, err := h.boot(name, dir, disk, base, limits, o)
	if err != nil && made {
		os.RemoveAll(dir)
	}
	return vm, err
}

// Running is how many VMs besides except hold a place under the limit. It changes nothing.
func (h *Host) Running(except string) (int, error) {
	entries, err := os.ReadDir(h.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	running := 0
	for _, e := range entries {
		r, err := h.read(e.Name())
		// The directory a template is built in holds a record too, and is no VM. A QEMU whose proxy has gone is not
		// running, but holds its share of the machine until it is stopped.
		if err == nil && r.Name == e.Name() && ValidName(r.Name) == nil && r.Name != except && sameProcess(r.QEMUPid, r.QEMUStart) {
			running++
		}
	}
	return running, err
}

// room refuses one more VM than the machine may run, one that runs already, and one the machine has no memory for or,
// for a new one, no disk.
func (h *Host) room(name string, limits Limits, fresh bool) error {
	vms, err := h.List()
	if err != nil {
		return err
	}
	for _, vm := range vms {
		if vm.Running && vm.Name == name {
			return fmt.Errorf("%s is already running", name)
		}
	}
	running, err := h.Running(name)
	if err != nil {
		return err
	}
	if running >= limits.MaxVMs {
		return fmt.Errorf("This machine runs at most %d VMs at once and %d are running. End one, or raise the limit: on Machines in reet, or here with reet agent vm limits.", limits.MaxVMs, running)
	}
	if err := enoughMemory(hostMemory()); err != nil {
		return err
	}
	if fresh {
		return enoughDisk(h.Dir)
	}
	return nil
}

// hostMemory is what the kernel says of this machine's memory, and of what waits on it; a var so a test can say.
var hostMemory = func() (meminfo, pressure []byte) {
	meminfo, _ = os.ReadFile("/proc/meminfo")
	pressure, _ = os.ReadFile("/proc/pressure/memory") // not every kernel has it
	if arc, err := os.ReadFile("/proc/spl/kstat/zfs/arcstats"); err == nil {
		meminfo = append(meminfo, arcstats(arc)...)
	}
	return meminfo, pressure
}

// arcstats is ZFS's own cache as a line of meminfo: the kernel does not count it as available, though ZFS gives back
// what is over its minimum when memory is asked for, and by default it takes most of a machine.
func arcstats(arc []byte) string {
	var size, least int64
	for line := range strings.Lines(string(arc)) {
		fmt.Sscanf(line, "size %d %d", new(int), &size)
		fmt.Sscanf(line, "c_min %d %d", new(int), &least)
	}
	return fmt.Sprintf("\nZFSCache: %d kB\n", max(0, size-least)/1024)
}

// enoughMemory refuses a start on a machine about to run out: at most a twentieth of its memory is left, or
// everything waited on memory for a tenth of the last 10 seconds. The kernel would end some program for the VM's sake.
func enoughMemory(meminfo, pressure []byte) error {
	var total, available, cache, stalled float64
	for line := range strings.Lines(string(meminfo)) {
		fmt.Sscanf(line, "MemTotal: %f", &total)
		fmt.Sscanf(line, "MemAvailable: %f", &available)
		fmt.Sscanf(line, "ZFSCache: %f", &cache)
	}
	available += cache
	for line := range strings.Lines(string(pressure)) {
		fmt.Sscanf(line, "full avg10=%f", &stalled)
	}
	if total > 0 && (available <= total/20 || stalled >= 10) {
		return fmt.Errorf("This machine is almost out of memory (%.1f of %.1f GB free), so no VM was started. Stop something on it first.",
			available*1024/1e9, total*1024/1e9)
	}
	return nil
}

// enoughDisk refuses to make a disk where less than 5 GiB, or a twentieth of the whole where that is less, is free.
// QEMU pauses a VM whose disk it cannot write.
func enoughDisk(dir string) error {
	var st syscall.Statfs_t
	free, err := FreeBytes(dir)
	if err != nil || syscall.Statfs(dir, &st) != nil {
		return nil // it is not known: the start itself will say
	}
	if free < min(5<<30, int64(st.Blocks)*int64(st.Bsize)/20) {
		return fmt.Errorf("This machine's disk has only %.1f GB free for VMs, in %s. Free some room first.", float64(free)/1e9, dir)
	}
	return nil
}

// packing is a new folder to pack a copy in, beside the VMs so that it moves into one at once. One left by an agent
// that was stopped part way is removed a day later.
func (h *Host) packing() (string, error) {
	old, _ := filepath.Glob(filepath.Join(h.Dir, ".copy-*"))
	for _, dir := range old {
		if info, err := os.Lstat(dir); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(dir)
		}
	}
	return os.MkdirTemp(h.Dir, ".copy-")
}

// copyIn packs o.CopyFrom into dir's in.tar, and makes the empty out.raw the guest writes its work to.
func copyIn(dir, name string, o StartOptions) error {
	ctx := o.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := PackFolder(ctx, o.CopyFrom, o.CopyName, name, filepath.Join(dir, "in.tar")); err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(dir, "out.raw"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	return out.Truncate(MaxCopyBytes) // sparse: it takes room only as the guest writes
}

// systemdScope is the command that starts a program in a transient scope of its own: systemd-run, which runs
// the program in its own place, so its PID is the program's. It is nothing where systemd-run cannot make one,
// as for an agent with no service manager to ask, and a VM's programs then share the agent's control group.
// shortcut: a non-root agent in a system unit has no user manager and gets no scope, use the system manager
// with polkit if such agents appear.
var systemdScope = sync.OnceValue(func() []string {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return nil
	}
	run, err := exec.LookPath("systemd-run")
	if err != nil {
		return nil
	}
	prefix := []string{run, "--scope", "--quiet", "--collect"}
	if os.Geteuid() != 0 {
		prefix = append(prefix, "--user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, prefix[0], append(prefix[1:len(prefix):len(prefix)], "true")...).Run() != nil {
		return nil
	}
	return prefix
})

// said is what a program printed, or failing that how it ended.
func said(out []byte, err error) string {
	if text := strings.TrimSpace(string(out)); text != "" {
		return text
	}
	return err.Error()
}

// boot starts passt and QEMU for a disk that exists, each in a session of
// its own so that neither ends with the agent, and records them. A fenced
// VM gets its proxy in passt's place. base is the file the disk is an
// overlay on, and extra is more arguments for QEMU.
func (h *Host) boot(name, dir, disk, base string, limits Limits, o StartOptions, extra ...string) (VM, error) {
	in := func(file string) string { return filepath.Join(dir, file) }
	for _, socket := range []string{"chan.sock", "qmp.sock", "egress.sock"} {
		os.Remove(in(socket)) // left by an earlier run of this VM
	}
	os.Remove(in("console.log")) // QEMU appends to it
	// What an earlier run gave back is older than what this one will hold: read after a run that gave nothing, it
	// would pass for this run's work.
	if out, err := os.OpenFile(in("out.raw"), os.O_WRONLY, 0); err == nil {
		_, err = out.WriteAt(make([]byte, 512), 0)
		if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
			return VM{}, fmt.Errorf("the VM's last work could not be cleared: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return VM{}, err
	}
	start := func(log string, end *os.File, program string, args ...string) (*exec.Cmd, chan struct{}, error) {
		out, err := os.OpenFile(in(log), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return nil, nil, err
		}
		defer out.Close()
		cmd := exec.Command(program, args...)
		if h.scope != nil {
			if prefix := h.scope(); len(prefix) > 0 {
				// A program that is not there is said here, not in a log after the scope has started.
				if _, err := exec.LookPath(program); err != nil {
					return nil, nil, err
				}
				cmd = exec.Command(prefix[0], append(append(prefix[1:len(prefix):len(prefix)], program), args...)...)
			}
		}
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
	r := record{Name: name, Base: base, Fenced: o.Fence != nil, Fenceable: o.Fenceable,
		Project: o.Project, VarNames: o.VarNames, TakesVars: o.takesVars}
	var helper *exec.Cmd
	var passtExited, egressExited chan struct{}
	var ends [2]*os.File // a fenced QEMU gets no file 3
	var err error
	if o.Fence != nil {
		helper, egressExited, err = h.startEgress(in("egress.sock"), o.Fence, start)
		if err != nil {
			return VM{}, err
		}
		r.EgressPid = helper.Process.Pid
		r.EgressStart, _ = processStart(r.EgressPid)
		r.Fakes = map[string]string{}
		for _, k := range o.Fence.Rules.Keys {
			r.Fakes[k.KeptAs()] = k.Fake
		}
	} else {
		// An unfenced start hands real values, and keeps the fakes for the next fenced one.
		r.Fakes = h.Fakes(name)
		// passt and QEMU get one end each of a connected pair, so there is no
		// socket file for another user of the host to connect to.
		pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
		if err != nil {
			return VM{}, err
		}
		ends = [2]*os.File{os.NewFile(uintptr(pair[0]), "passt"), os.NewFile(uintptr(pair[1]), "qemu")}
		defer ends[0].Close()
		defer ends[1].Close()
		// --no-map-gw: the guest must not reach the host through the gateway's address.
		passtArgs := []string{"-f", "-F", "3", "--no-map-gw"}
		read := h.readFile
		if read == nil {
			read = os.ReadFile
		}
		dns, _ := guestDNS(read)
		for _, addr := range dns {
			passtArgs = append(passtArgs, "-D", addr)
		}
		helper, passtExited, err = start("passt.log", ends[0], h.Passt, passtArgs...)
		if err != nil {
			return VM{}, fmt.Errorf("passt did not start: %w", err)
		}
		r.PasstPid = helper.Process.Pid
		r.PasstStart, _ = processStart(r.PasstPid)
	}
	cpu := "host"
	if h.Accel != "kvm" {
		cpu = "max"
	}
	drive := "file=" + disk + ",if=none,id=d0,format=qcow2,discard=unmap,detect-zeroes=unmap"
	if name == buildVM {
		drive += ",cache=unsafe" // nothing keeps a build cut short, and its end puts the disk down (Prepare)
	}
	// -nodefaults keeps QEMU from adding a NIC of its own, which would be a fenced VM's way out. What it also drops (a
	// display, a monitor, a parallel port, a CD drive) no VM uses.
	args := []string{"-nodefaults", "-M", "q35", "-accel", h.Accel, "-cpu", cpu, "-smp", strconv.Itoa(min(limits.CPUs, runtime.NumCPU())),
		"-m", strconv.Itoa(limits.MemoryMiB), "-display", "none", "-no-reboot",
		"-chardev", "file,id=con,path=" + in("console.log") + ",append=on", "-serial", "chardev:con",
		"-drive", drive, "-device", "virtio-blk-pci,drive=d0",
		"-device", "virtio-serial-pci", "-chardev", "socket,id=c0,path=" + in("chan.sock") + ",server=on,wait=off",
		"-device", "virtserialport,chardev=c0,name=reet.0",
		"-qmp", "unix:" + in("qmp.sock") + ",server=on,wait=off"}
	if o.SharedVars || o.VarNames != "" {
		args = append(args, "-chardev", "null,id=vars", "-device", "virtserialport,chardev=vars,name=reet.2")
	}
	// A copied VM's folder and work disks, which the guest finds by their serials. A kept one keeps both.
	if _, err := os.Stat(in("in.tar")); err == nil {
		args = append(args, "-drive", "file="+in("in.tar")+",if=none,id=din,format=raw,readonly=on",
			"-device", "virtio-blk-pci,drive=din,serial=reet-in")
	}
	if _, err := os.Stat(in("out.raw")); err == nil {
		args = append(args, "-drive", "file="+in("out.raw")+",if=none,id=dout,format=raw",
			"-device", "virtio-blk-pci,drive=dout,serial=reet-out")
	}
	if o.Fence != nil {
		args = append(args,
			// QEMU makes the socket before it changes user, in the VM's private directory, so only this user's proxy
			// reaches it.
			"-chardev", "socket,id=egress,path="+in("egress.sock")+",server=on,wait=off",
			"-device", "virtserialport,chardev=egress,name=reet.1")
	} else {
		args = append(args, "-netdev", "socket,id=n0,fd=3", "-device", "virtio-net-pci,netdev=n0")
	}
	if h.RunAs != "" {
		// QEMU changes user once it has opened what it needs: a flaw in the
		// hypervisor must not be root on the host.
		args = append(args, "-runas", h.RunAs)
	}
	args = append(args, extra...)
	qemu, qemuExited, err := start("qemu.log", ends[1], h.QEMU, args...)
	if err != nil {
		helper.Process.Signal(syscall.SIGTERM)
		return VM{}, fmt.Errorf("QEMU did not start: %w", err)
	}
	r.QEMUPid, r.StartedAt = qemu.Process.Pid, time.Now().UTC().Truncate(time.Second)
	r.QEMUStart, _ = processStart(r.QEMUPid)
	// Recorded before the wait below. Both programs outlive this command, so
	// one cut short while it waits (Ctrl-C, a closed terminal) must leave a
	// VM that stop, destroy and the limit still know about.
	if err := h.write(r); err != nil {
		h.stop(r, 0)
		return VM{}, err
	}
	failed := func(program, log string) (VM, error) {
		h.stop(r, 0)
		out, _ := os.ReadFile(in(log))
		return VM{}, fmt.Errorf("%s did not start: %s", program, said(out, errors.New("it exited at once and said nothing")))
	}
	select {
	case <-ready(in("qmp.sock"), h.settle):
	case <-qemuExited:
		return failed("QEMU", "qemu.log")
	case <-passtExited:
		// passt leaves when QEMU does, so wait a moment to see which went first.
		select {
		case <-qemuExited:
			return failed("QEMU", "qemu.log")
		case <-time.After(200 * time.Millisecond):
			return failed("passt", "passt.log") // a guest with no network is not a start
		}
	case <-egressExited:
		return failed("the VM's proxy", "egress.out")
	}
	return VM{Name: name, Running: true, Fenced: r.Fenced, Fenceable: r.Fenceable, PID: r.QEMUPid, StartedAt: r.StartedAt}, nil
}

// ready is closed once QEMU says its guest runs, or after settle where it says nothing.
func ready(qmpSocket string, settle time.Duration) <-chan struct{} {
	up := make(chan struct{})
	go func() {
		defer close(up)
		for end := time.Now().Add(settle); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if status, err := qmpStatus(qmpSocket); err == nil && status == "running" {
				return
			}
		}
	}()
	return up
}

// startEgress starts a fenced VM's proxy as this user and hands it fence on
// a pipe. The proxy dials QEMU's end of socket, and dials again whenever
// that connection ends. A proxy that does not take its config is ended.
func (h *Host) startEgress(socket string, fence *vmegress.Config,
	start func(string, *os.File, string, ...string) (*exec.Cmd, chan struct{}, error)) (*exec.Cmd, chan struct{}, error) {
	failed := func(why string) error {
		return fmt.Errorf("the VM's proxy did not start: %s", why) // never with the config: it holds real keys
	}
	config, err := json.Marshal(fence)
	if err != nil {
		return nil, nil, failed("its configuration could not be written")
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, nil, failed(err.Error())
	}
	cmd, exited, err := start("egress.out", read, h.Reet, "agent", "vm", "egress", "--socket", socket)
	read.Close()
	if err != nil {
		write.Close()
		return nil, nil, failed(err.Error())
	}
	// Written aside: a proxy that never reads would hold the start, and the machine's lock, for good.
	written := make(chan error, 1)
	go func() {
		_, err := write.Write(config)
		write.Close()
		written <- err
	}()
	select {
	case err = <-written:
	case <-time.After(5 * time.Second):
		err = errors.New("it did not read its configuration within 5 seconds")
	}
	if err != nil {
		cmd.Process.Kill() // which ends the write above too
		<-exited
		out, _ := os.ReadFile(filepath.Join(filepath.Dir(socket), "egress.out"))
		return nil, nil, failed(said(out, err))
	}
	return cmd, exited, nil
}

// place is the directory of the VM called name, once it is sure that name
// is one plain directory among the VMs.
func (h *Host) place(name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	dir := filepath.Join(h.Dir, name)
	switch info, err := os.Lstat(dir); {
	case errors.Is(err, os.ErrNotExist):
		return "", fmt.Errorf("There is no VM named %s.", name)
	case err != nil:
		return "", err
	case !info.IsDir(): // a link among them could point anywhere
		return "", fmt.Errorf("%s is not a VM's directory", dir)
	}
	return dir, nil
}

// find gives the record of the VM called name. It waits for a start that is
// under way, until ctx ends, so a VM that is still being made is found and not missed.
func (h *Host) find(ctx context.Context, name string) (record, error) {
	if _, err := h.place(name); err != nil {
		return record{}, err
	}
	unlock, err := h.lockUntil(ctx)
	if err != nil {
		return record{}, err
	}
	defer unlock()
	r, err := h.read(name)
	if err != nil || r.Name != name {
		return record{}, fmt.Errorf("There is no VM named %s.", name)
	}
	return r, nil
}

// GiveSignIns is Serve for a VM that is handed no enrolment.
func (h *Host) GiveSignIns(ctx context.Context, name string, values map[string]string) error {
	_, err := h.Serve(ctx, name, values, nil)
	return err
}

// Serve answers a running VM over its own channel (see Serve), and returns
// once its guest says it has its sign-ins. The socket is in the VM's private
// directory, so only this user reaches it.
func (h *Host) Serve(ctx context.Context, name string, values map[string]string, enrol func() (Enrolment, error)) (Served, error) {
	r, err := h.find(ctx, name)
	if err != nil {
		return Served{}, err
	}
	socket := filepath.Join(h.Dir, name, "chan.sock")
	for {
		if !sameProcess(r.QEMUPid, r.QEMUStart) {
			return Served{}, fmt.Errorf("%s is not running.", name)
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
		if err == nil {
			defer conn.Close()
			served, err := Serve(ctx, conn, values, enrol)
			if err == nil {
				// The guest has its folder before it asks for anything, so the copy of it here only takes room.
				keepManifest(filepath.Join(h.Dir, name, "in.tar"))
				if r.VarNames != "" {
					err = h.noteVarsHanded(ctx, r)
				}
			}
			return served, err
		}
		select { // QEMU has not made the socket yet
		case <-ctx.Done():
			return Served{}, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// wait reports whether the process went away within d.
func wait(pid int, start uint64, d time.Duration) bool {
	for end := time.Now().Add(d); sameProcess(pid, start); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

// egressGrace is how long a VM's proxy may take to stop. It stops at once, but for a sign-in it is renewing: the
// token that spends is lost if the answer is, and the proxy waits up to 15 seconds for the lock and 30 for the answer.
const egressGrace = 50 * time.Second

// end stops one of a VM's programs, killing it after grace, and returns once it has gone.
func end(pid int, start uint64, grace time.Duration) error {
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if !sameProcess(pid, start) {
			return nil
		}
		syscall.Kill(pid, signal)
		if wait(pid, start, grace) {
			return nil
		}
		grace = 5 * time.Second
	}
	return fmt.Errorf("process %d did not stop", pid)
}

// powerDown asks the guest, through QEMU's control socket, to shut itself
// down as it would for a press of the power button.
func powerDown(qmpSocket string) error {
	_, err := qmp(qmpSocket, "qmp_capabilities", "system_powerdown")
	return err
}

// qmpStatus is QEMU's run state for a guest, such as "running", or "io-error" for one it paused because its disk
// could not be written; a var so a test can stand for a QEMU.
var qmpStatus = func(qmpSocket string) (string, error) {
	said, err := qmp(qmpSocket, "qmp_capabilities", "query-status")
	if err != nil {
		return "", err
	}
	var state struct{ Status string }
	if err := json.Unmarshal(said, &state); err != nil {
		return "", err
	}
	return state.Status, nil
}

// qmp gives QEMU's control socket each command in turn, and returns its answer to the last.
func qmp(qmpSocket string, commands ...string) (json.RawMessage, error) {
	c, err := net.DialTimeout("unix", qmpSocket, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	replies := bufio.NewScanner(c)
	if !replies.Scan() { // QEMU speaks first
		return nil, errors.New("QEMU's control socket said nothing")
	}
	var answer json.RawMessage
	for _, command := range commands {
		if _, err := fmt.Fprintf(c, "{\"execute\":%q}\n", command); err != nil {
			return nil, err
		}
		for answered := false; !answered; { // events may come before the answer
			if !replies.Scan() {
				return nil, fmt.Errorf("QEMU did not answer %s", command)
			}
			var reply map[string]json.RawMessage
			if err := json.Unmarshal(replies.Bytes(), &reply); err != nil {
				return nil, fmt.Errorf("QEMU answered %s with %q", command, replies.Text())
			}
			if said, failed := reply["error"]; failed {
				return nil, fmt.Errorf("QEMU refused %s: %s", command, said)
			}
			answer, answered = reply["return"]
		}
	}
	return answer, nil
}

func (h *Host) stop(r record, grace time.Duration) error {
	if grace > 0 && sameProcess(r.QEMUPid, r.QEMUStart) &&
		powerDown(filepath.Join(h.Dir, r.Name, "qmp.sock")) == nil {
		wait(r.QEMUPid, r.QEMUStart, grace)
	}
	// QEMU first: passt or the proxy going first would cut a guest that is still writing.
	// Their sockets stay for the next start to clear: by now one may have made its own.
	return errors.Join(end(r.QEMUPid, r.QEMUStart, 5*time.Second), end(r.PasstPid, r.PasstStart, 5*time.Second), end(r.EgressPid, r.EgressStart, egressGrace))
}

// Stop shuts a VM down and keeps its disk. The guest gets grace to shut
// itself down; after that, or with no grace, QEMU is ended as a power cut
// would end it. Stopping a VM that is not running is not an error.
func (h *Host) Stop(name string, grace time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	r, err := h.find(ctx, name)
	if err != nil {
		return err
	}
	return h.stop(r, grace)
}

// StopAll stops every running VM at once and says how many there were.
func (h *Host) StopAll(grace time.Duration) (int, error) {
	if _, err := os.Stat(h.Dir); errors.Is(err, os.ErrNotExist) {
		return 0, nil // this machine never had a VM
	}
	// Listed behind any start under way, so the VM it is making is stopped too.
	unlock, err := h.lock()
	if err != nil {
		return 0, err
	}
	vms, err := h.List()
	build, building := h.read(buildVM)
	unlock()
	if err != nil {
		return 0, err
	}
	var stops sync.WaitGroup
	errs := make([]error, len(vms)+1)
	running := 0
	// A template being prepared is a guest running on this machine too.
	if building == nil && sameProcess(build.QEMUPid, build.QEMUStart) {
		running++
		errs[len(vms)] = h.stop(build, 0)
	}
	for i, vm := range vms {
		if !vm.Running {
			continue
		}
		running++
		stops.Add(1)
		go func() {
			defer stops.Done()
			errs[i] = h.Stop(vm.Name, grace)
		}()
	}
	stops.Wait()
	return running, errors.Join(errs...)
}

// Destroy ends a VM without waiting for its guest and deletes its disk and
// everything else in its directory. A directory that a start cut short left
// without a record is cleared the same way: nothing else could remove it.
func (h *Host) Destroy(name string) error {
	return h.DestroyUnless(name, nil)
}

// DestroyUnless is Destroy for a caller that may be refused: refuse, when
// set, is asked once the destroy holds the machine's VMs to itself, and its
// error keeps the VM. A destroy can wait its turn behind a start, and what
// allowed it before the wait (the machine was not locked) is read again there.
func (h *Host) DestroyUnless(name string, refuse func() error) error {
	dir, err := h.place(name)
	if err != nil {
		return err
	}
	unlock, err := h.lock() // held to the end: no start may boot what is being removed
	if err != nil {
		return err
	}
	defer unlock()
	if refuse != nil {
		if err := refuse(); err != nil {
			return err
		}
	}
	r, err := h.read(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return unreadable(dir) // it may be running
	}
	if err == nil && r.Name == name {
		if err := h.stop(r, 0); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	h.sweepBases()
	return nil
}
