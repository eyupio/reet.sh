package scan

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

const agentVMUsage = "reet agent vm status|on|off|limits|start NAME|stop NAME|destroy NAME --confirm [--config PATH]; limits [--vms N] [--cpus N] [--memory-mib N] [--disk-gib N]"

// vmStopGrace is how long a guest gets to shut itself down before its VM is
// ended as a power cut would end it.
const vmStopGrace = 60 * time.Second

// vmSettings is what this machine's owner decided about VMs here. Only a
// command on the machine changes it. A limit of zero means the default.
type vmSettings struct {
	On        bool `json:"on"`
	MaxVMs    int  `json:"maxVMs,omitempty"`
	CPUs      int  `json:"cpus,omitempty"`
	MemoryMiB int  `json:"memoryMiB,omitempty"`
	DiskGiB   int  `json:"diskGiB,omitempty"`
}

func (s *vmSettings) limits() vmhost.Limits {
	if s == nil {
		return vmhost.Limits{}.WithDefaults()
	}
	return vmhost.Limits{MaxVMs: s.MaxVMs, CPUs: s.CPUs, MemoryMiB: s.MemoryMiB, DiskGiB: s.DiskGiB}.WithDefaults()
}

// vmHostFor is the machine's own VMs; tests replace it.
var vmHostFor = func(c agentConfig) (*vmhost.Host, error) {
	home := c.Home
	if home == "" {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			return nil, err
		}
	}
	return vmhost.New(home, c.VMs.limits()), nil
}

// vmCheck is why this machine cannot host a VM yet, nothing when it can;
// tests replace it.
var vmCheck = func(h *vmhost.Host, c agentConfig) []string {
	return vmhost.Check(vmhost.LocalEnv(h.Template(), c.Server))
}

func printVMCheck(out io.Writer, missing []string) {
	if len(missing) == 0 {
		fmt.Fprintln(out, "Can host VMs: yes")
		return
	}
	fmt.Fprintln(out, "Cannot host VMs yet:")
	for _, line := range missing {
		fmt.Fprintln(out, "  "+line)
	}
}

func vmLimitsLine(l vmhost.Limits) string {
	return fmt.Sprintf("Limits: %d VMs at once, %d CPUs, %d MiB, %d GiB disk each", l.MaxVMs, l.CPUs, l.MemoryMiB, l.DiskGiB)
}

// runAgentVM is reet agent vm: whether this machine hosts VMs, within which
// limits, and its VMs. No controller message reaches any of it yet.
func runAgentVM(args []string, out io.Writer) error {
	usage := errors.New("usage: " + agentVMUsage)
	if len(args) == 0 {
		return usage
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, agentVMUsage)
		fmt.Fprintln(out, "Virtual machines on this machine, each a copy of its template that reet starts and stops. Off until reet agent vm on.\nstop keeps the VM's disk, so start boots it again as it was; destroy deletes the disk.")
		return nil
	}
	mode, name, rest := args[0], "", args[1:]
	switch mode {
	case "status", "on", "off", "limits":
	case "start", "stop", "destroy":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return usage
		}
		name, rest = rest[0], rest[1:]
	default:
		return usage
	}
	f := flag.NewFlagSet("agent vm "+mode, flag.ContinueOnError)
	f.SetOutput(out)
	config := f.String("config", agentConfigPath(), "private machine enrolment file")
	confirm := f.Bool("confirm", false, "with destroy: delete the VM's disk")
	var given vmhost.Limits
	f.IntVar(&given.MaxVMs, "vms", 0, "with limits: VMs running at once (1–16)")
	f.IntVar(&given.CPUs, "cpus", 0, "with limits: CPUs for each VM (1–32)")
	f.IntVar(&given.MemoryMiB, "memory-mib", 0, "with limits: memory for each VM, in MiB (512–65536)")
	f.IntVar(&given.DiskGiB, "disk-gib", 0, "with limits: the most a new VM's disk can grow to, in GiB (5–500)")
	if err := f.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	set := map[string]bool{}
	f.Visit(func(v *flag.Flag) { set[v.Name] = true })
	limitGiven := set["vms"] || set["cpus"] || set["memory-mib"] || set["disk-gib"]
	if f.NArg() != 0 || (set["confirm"] && mode != "destroy") || (limitGiven && mode != "limits") {
		return usage
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	switch mode {
	case "on", "off":
		if err := editAgentConfig(path, func(s *agentConfig) error {
			if s.VMs == nil {
				s.VMs = &vmSettings{}
			}
			s.VMs.On = mode == "on"
			return nil
		}); err != nil {
			return err
		}
	case "limits":
		if err := editAgentConfig(path, func(s *agentConfig) error {
			next := s.VMs.limits()
			for flag, to := range map[string]struct{ limit, value *int }{
				"vms": {&next.MaxVMs, &given.MaxVMs}, "cpus": {&next.CPUs, &given.CPUs},
				"memory-mib": {&next.MemoryMiB, &given.MemoryMiB}, "disk-gib": {&next.DiskGiB, &given.DiskGiB},
			} {
				if !set[flag] {
					continue
				}
				if *to.value == 0 { // stored, a zero would quietly mean the default
					return fmt.Errorf("--%s 0 is not a limit; leave the flag out to keep the limit as it is", flag)
				}
				*to.limit = *to.value
			}
			if err := next.Valid(); err != nil {
				return err
			}
			if s.VMs == nil {
				s.VMs = &vmSettings{}
			}
			s.VMs.MaxVMs, s.VMs.CPUs, s.VMs.MemoryMiB, s.VMs.DiskGiB = next.MaxVMs, next.CPUs, next.MemoryMiB, next.DiskGiB
			return nil
		}); err != nil {
			return err
		}
	}
	c, err := loadAgentConfig(path)
	if err != nil {
		return err
	}
	h, err := vmHostFor(c)
	if err != nil {
		return err
	}
	on := c.VMs != nil && c.VMs.On
	switch mode {
	case "status":
		fmt.Fprintf(out, "VMs on this machine: %s\n", onOff(on))
		printVMCheck(out, vmCheck(h, c))
		fmt.Fprintln(out, vmLimitsLine(c.VMs.limits()))
		vms, err := h.List()
		if err != nil {
			return err
		}
		for _, vm := range vms {
			state := "stopped"
			if vm.Running {
				state = "running since " + vm.StartedAt.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintf(out, "%s  %s  %d MiB\n", vm.Name, state, vm.DiskBytes>>20)
		}
	case "on":
		fmt.Fprintf(out, "VMs are on for %s.\n", c.Host)
		if missing := vmCheck(h, c); len(missing) > 0 {
			printVMCheck(out, missing)
		}
	case "off":
		fmt.Fprintf(out, "VMs are off for %s. Running VMs keep running; stop them with reet agent vm stop.\n", c.Host)
	case "limits":
		fmt.Fprintln(out, vmLimitsLine(c.VMs.limits()))
	case "start":
		if !on {
			return errors.New("VMs are off on this machine. Turn them on with reet agent vm on.")
		}
		if missing := vmCheck(h, c); len(missing) > 0 {
			return errors.New("This machine cannot host VMs yet. " + strings.Join(missing, " "))
		}
		// Asked when the start has its turn, not now: a lock taken while it
		// waited behind another start or a destroy still refuses it.
		h.Refuse = func() error {
			if lockedNow(path)() {
				return errors.New("This machine is locked. Run reet agent unlock first.")
			}
			return nil
		}
		if _, err := h.Start(name); err != nil {
			return err
		}
		fmt.Fprintf(out, "Started %s.\n", name)
	case "stop":
		if err := h.Stop(name, vmStopGrace); err != nil {
			return err
		}
		fmt.Fprintf(out, "Stopped %s. Its disk is kept.\n", name)
	case "destroy":
		if !*confirm {
			return errors.New("destroy deletes the VM's disk and whatever on it exists nowhere else; add --confirm")
		}
		if err := h.Destroy(name); err != nil {
			return err
		}
		fmt.Fprintf(out, "Destroyed %s.\n", name)
	}
	return nil
}
