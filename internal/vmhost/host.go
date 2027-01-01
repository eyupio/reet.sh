package vmhost

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/eyupio/reet.sh/internal/vmegress"
)

// Host makes and runs the VMs of one machine agent's user.
type Host struct {
	// Dir holds the template and one directory for each VM, all private.
	Dir    string
	Limits Limits
	// The programs to run. Tests point them at stand-ins.
	QEMU, QEMUImg, Passt string
	// Reet is this program, run again as a fenced VM's proxy.
	Reet string
	// RunAs is the user QEMU changes to before the guest runs. It is set
	// where the agent is root, so that no guest runs under a root QEMU.
	RunAs string
	// Accel is always kvm, except in a device check on a machine without it.
	Accel string
	// Refuse, when set, is asked once a start holds the machine's VMs to
	// itself, and its error refuses the start. A lock taken while the start
	// waited its turn is seen there and nowhere earlier.
	Refuse func() error
	// scope, when set, gives the command that runs a program in a systemd scope of its own, or nothing. A VM's
	// programs then live outside the agent's control group, so a restart of the agent's unit does not end them.
	scope func() []string
	// settle is how long a started QEMU is watched for an early exit.
	settle time.Duration
	// readFile reads the machine's resolver lists; unset, they are read
	// from the machine. Tests give their own.
	readFile func(string) ([]byte, error)
}

// New is the host for the agent whose home folder is home.
func New(home string, limits Limits) *Host {
	h := &Host{Dir: filepath.Join(home, ".reet", "vms"), Limits: limits, Accel: "kvm", settle: 3 * time.Second,
		QEMU: "qemu-system-x86_64", QEMUImg: "qemu-img", Passt: "passt", scope: systemdScope}
	for _, program := range []*string{&h.QEMU, &h.QEMUImg, &h.Passt} {
		// A program that is not installed keeps its bare name, and starting
		// a VM then fails with that name in the error; Check says it first.
		if path, err := exec.LookPath(*program); err == nil {
			*program = path
		}
	}
	h.Reet, _ = os.Executable()
	if os.Geteuid() == 0 {
		// shortcut: every root agent's VM shares the user nobody, give each VM a user of its own before VMs hold sign-ins.
		h.RunAs = "nobody"
	}
	return h
}

// Template is the read-only disk every new VM is an overlay on.
func (h *Host) Template() string { return filepath.Join(h.Dir, "template.qcow2") }

// VM is one VM as the host sees it now.
type VM struct {
	Name    string
	Running bool
	Fenced  bool
	// Fenceable is whether the VM's disk can run fenced.
	Fenceable bool
	// PID is QEMU's while the VM runs, and 0 otherwise.
	PID       int
	StartedAt time.Time
	// DiskBytes is what the VM's own disk takes on the host so far.
	DiskBytes int64
}

// StartOptions says how a VM is started.
type StartOptions struct {
	// Fence, when set, boots the VM with no network device and hands this to
	// its proxy. It holds real keys.
	Fence *vmegress.Config
	// Fenceable is whether the template a new VM's disk is made from can run
	// fenced. It is recorded with the disk; a kept disk keeps its own.
	Fenceable bool
	// CopyFrom, on a new VM, is a folder packed into the VM's in.tar under the name CopyName, with an out.raw for its
	// work beside it. A kept VM has both disks it was made with.
	CopyFrom, CopyName string
	// Project is the project whose variables the VM is handed, and VarNames which of them, joined by commas: names, never
	// a value. Both are recorded with the VM. A kept VM started with no Project keeps the one it has, and is handed none.
	Project, VarNames string
	// SharedVars requires the same guest support without persisting defaults as project names on a kept disk.
	SharedVars bool
	// VarsTemplate is the template (TemplateID) whose reet is known to give a project's variables to its sessions and hide
	// them in chats, or "". Whether a new VM's disk is made from that one is recorded with the disk; a kept disk keeps its own.
	VarsTemplate string
	takesVars    bool
	// Ctx, when set, ends the packing of CopyFrom, so a pack that outlives its asker frees the start lock.
	Ctx context.Context
}

var (
	// ErrNotFenceable refuses a kept VM whose disk was made from a template that cannot run fenced.
	ErrNotFenceable = errors.New("This VM was made from a template from before VMs could be fenced, and cannot run fenced.")
	// ErrTemplateNotFenceable refuses a new VM fenced while the template cannot run fenced.
	ErrTemplateNotFenceable = errors.New("This machine's template was made before VMs could be fenced. Make a new one with reet agent vm prepare.")
	// ErrNoVars refuses a kept VM a project's variables where the reet in its disk does not know what they are, and
	// ErrTemplateNoVars a new one.
	ErrNoVars         = errors.New("The reet in this microVM is too old to be given a project's variables. Make a new template with reet agent vm prepare, and then a new microVM.")
	ErrTemplateNoVars = errors.New("The reet in this machine's microVM template is too old to be given a project's variables. Make a new template with reet agent vm prepare.")
	// ErrOtherProject refuses a kept VM the variables of a project that it was not made for.
	ErrOtherProject = errors.New("This microVM was made for another project, so it was not started with this one's variables.")
)
