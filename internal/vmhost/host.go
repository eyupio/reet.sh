package vmhost

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Host makes and runs the VMs of one machine agent's user.
type Host struct {
	// Dir holds the template and one directory for each VM, all private.
	Dir    string
	Limits Limits
	// The programs to run. Tests point them at stand-ins.
	QEMU, QEMUImg, Passt string
	// RunAs is the user QEMU changes to before the guest runs. It is set
	// where the agent is root, so that no guest runs under a root QEMU.
	RunAs string
	// Accel is always kvm, except in a device check on a machine without it.
	Accel string
	// Refuse, when set, is asked once a start holds the machine's VMs to
	// itself, and its error refuses the start. A lock taken while the start
	// waited its turn is seen there and nowhere earlier.
	Refuse func() error
	// settle is how long a started QEMU is watched for an early exit.
	settle time.Duration
	// readFile reads the machine's resolver lists; unset, they are read
	// from the machine. Tests give their own.
	readFile func(string) ([]byte, error)
}

// New is the host for the agent whose home folder is home.
func New(home string, limits Limits) *Host {
	h := &Host{Dir: filepath.Join(home, ".reet", "vms"), Limits: limits, Accel: "kvm", settle: 3 * time.Second,
		QEMU: "qemu-system-x86_64", QEMUImg: "qemu-img", Passt: "passt"}
	for _, program := range []*string{&h.QEMU, &h.QEMUImg, &h.Passt} {
		// A program that is not installed keeps its bare name, and starting
		// a VM then fails with that name in the error; Check says it first.
		if path, err := exec.LookPath(*program); err == nil {
			*program = path
		}
	}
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
	// PID is QEMU's while the VM runs, and 0 otherwise.
	PID       int
	StartedAt time.Time
	// DiskBytes is what the VM's own disk takes on the host so far.
	DiskBytes int64
}
