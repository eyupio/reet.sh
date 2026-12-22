// Package vmhost runs throwaway virtual machines on the machine a reet agent
// runs on: QEMU with KVM, a qcow2 overlay on a read-only template, and passt
// for the network. Nothing of the host's filesystem is shared into a VM.
package vmhost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Limits are the owner's local caps. A zero field means its default.
type Limits struct {
	MaxVMs, CPUs, MemoryMiB, DiskGiB int
}

// WithDefaults fills each zero field: 2 VMs at once, and 2 CPUs, 4 GiB of
// memory and a 20 GiB thin disk for each.
func (l Limits) WithDefaults() Limits {
	for _, f := range []struct {
		v   *int
		def int
	}{{&l.MaxVMs, 2}, {&l.CPUs, 2}, {&l.MemoryMiB, 4096}, {&l.DiskGiB, 20}} {
		if *f.v == 0 {
			*f.v = f.def
		}
	}
	return l
}

// Valid reports the first limit that is out of range, after defaults.
func (l Limits) Valid() error {
	l = l.WithDefaults()
	for _, f := range []struct {
		name         string
		v, low, high int
	}{
		{"VMs at once", l.MaxVMs, 1, 16},
		{"CPUs", l.CPUs, 1, 32},
		{"memory in MiB", l.MemoryMiB, 512, 65536},
		{"disk in GiB", l.DiskGiB, 5, 500},
	} {
		if f.v < f.low || f.v > f.high {
			return fmt.Errorf("%s must be from %d to %d, not %d", f.name, f.low, f.high, f.v)
		}
	}
	return nil
}

// HostSize is this machine's CPUs, and its memory where that is known.
func HostSize() (cpus, memoryMiB int) {
	b, _ := os.ReadFile("/proc/meminfo")
	var kib int
	fmt.Sscanf(string(b), "MemTotal: %d", &kib)
	return runtime.NumCPU(), kib / 1024
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// ValidName refuses a VM name that could be anything but one plain directory
// name. Every path this package builds from a name goes through it first.
func ValidName(name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("a VM name is 1 to 31 lower-case letters, digits and hyphens, starting with a letter or digit; %q is not", name)
	}
	return nil
}

// Env is what Check looks at. LocalEnv fills it for this machine.
type Env struct {
	GOOS, GOARCH string
	OpenKVM      func() error
	LookPath     func(string) (string, error)
	Template     string
	Stat         func(string) (os.FileInfo, error)
	// Server is the controller's address as the agent's enrolment holds it.
	Server string
	// Resolve gives a host name's addresses and OwnAddrs this machine's.
	Resolve  func(host string) ([]net.IP, error)
	OwnAddrs func() ([]net.IP, error)
	// ReadFile reads this machine's resolver lists.
	ReadFile func(string) ([]byte, error)
}

// LocalEnv describes this machine.
func LocalEnv(template, server string) Env {
	return Env{
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		OpenKVM: func() error {
			f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
			if err != nil {
				return err
			}
			return f.Close()
		},
		LookPath: exec.LookPath,
		Template: template,
		Stat:     os.Stat,
		Server:   server,
		Resolve: func(host string) ([]net.IP, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			ips := make([]net.IP, 0, len(addrs))
			for _, a := range addrs {
				ips = append(ips, a.IP)
			}
			return ips, err
		},
		ReadFile: os.ReadFile,
		OwnAddrs: func() ([]net.IP, error) {
			addrs, err := net.InterfaceAddrs()
			var ips []net.IP
			for _, a := range addrs {
				if n, ok := a.(*net.IPNet); ok {
					ips = append(ips, n.IP)
				}
			}
			return ips, err
		},
	}
}

// CheckWithin is Check, but a check that has not finished in wait answers with
// that, so a machine's report never stays at "still checking". The check goes
// on in the background and its answer is dropped.
func CheckWithin(e Env, wait time.Duration) []string {
	done := make(chan []string, 1)
	go func() { done <- Check(e) }()
	select {
	case missing := <-done:
		return missing
	case <-time.After(wait):
		return []string{fmt.Sprintf("The check did not finish in %d seconds, so reet cannot say whether this machine can host VMs. reet agent vm status runs it again and shows where it stops.", int(wait.Seconds()))}
	}
}

// Check lists what keeps this machine from hosting VMs, in a fixed order.
// An empty list means it can.
func Check(e Env) []string {
	if e.GOOS != "linux" {
		return []string{fmt.Sprintf("VMs need Linux; this machine runs %s.", e.GOOS)}
	}
	if e.GOARCH != "amd64" {
		// shortcut: arm64 has KVM but the spike never ran on it, lift this once a guest has booted there.
		return []string{fmt.Sprintf("VMs need an x86-64 machine for now; this one is %s.", e.GOARCH)}
	}
	var missing []string
	if err := e.OpenKVM(); errors.Is(err, os.ErrNotExist) {
		missing = append(missing, "This machine has no /dev/kvm: its processor, or the host it runs on itself, does not offer KVM.")
	} else if err != nil {
		missing = append(missing, "This user cannot open /dev/kvm. Root must add the user to the group that owns it once (usually: usermod -aG kvm USER), then log in again.")
	}
	for _, program := range []string{"qemu-system-x86_64", "qemu-img", "passt"} {
		if _, err := e.LookPath(program); err != nil {
			missing = append(missing, program+" is not installed.")
		}
	}
	if _, err := e.Stat(e.Template); err != nil {
		missing = append(missing, fmt.Sprintf("There is no template yet at %s. reet agent vm prepare makes one.", e.Template))
	}
	switch own, err := controllerOnThisMachine(e); {
	case e.Server == "":
		missing = append(missing, "This machine is not enrolled with a controller.")
	case err == nil && own:
		// A guest must not reach its host, and under passt it has the host's
		// own addresses itself, so no opening is made for such a controller.
		missing = append(missing, fmt.Sprintf("The controller at %s is on this machine, and a VM cannot reach its own host. Give the controller an address that is not this machine's.", e.Server))
	}
	if _, ok := guestDNS(e.ReadFile); !ok {
		missing = append(missing, "This machine's only name servers are on its own loopback, which a VM cannot reach, and no other was found in "+upstreamResolvers+". Add a name server that is not on this machine to /etc/resolv.conf.")
	}
	return missing
}

// upstreamResolvers is where systemd-resolved lists the name servers its
// loopback stub asks.
const upstreamResolvers = "/run/systemd/resolve/resolv.conf"

// guestDNS is what to tell passt about name servers. A guest cannot reach its
// host's loopback, and the usual host lists only a stub there: its guests
// then get the name servers behind the stub (seen on a host: without them a
// template build installs nothing). No list means passt's own choice is
// right; ok is false when a guest would have no name server at all.
func guestDNS(read func(string) ([]byte, error)) (dns []string, ok bool) {
	reachable := func(file string) (found []string) {
		data, _ := read(file)
		for line := range strings.Lines(string(data)) {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "nameserver" {
				addr, _, _ := strings.Cut(f[1], "%")
				if ip := net.ParseIP(addr); ip != nil && !ip.IsLoopback() {
					found = append(found, ip.String())
				}
			}
		}
		return found
	}
	if len(reachable("/etc/resolv.conf")) > 0 {
		return nil, true
	}
	dns = reachable(upstreamResolvers)
	return dns, len(dns) > 0
}

// controllerOnThisMachine reports whether the controller's host is loopback
// or one of this machine's own addresses. A name that does not resolve is
// not on this machine as far as it can tell.
func controllerOnThisMachine(e Env) (bool, error) {
	u, err := url.Parse(e.Server)
	if err != nil || u.Hostname() == "" {
		return false, errors.New("no host in the controller's address")
	}
	host := u.Hostname()
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		if host == "localhost" {
			return true, nil
		}
		if ips, err = e.Resolve(host); err != nil {
			return false, err
		}
	}
	own, _ := e.OwnAddrs()
	for _, ip := range ips {
		if ip.IsLoopback() {
			return true, nil
		}
		for _, o := range own {
			if o.Equal(ip) {
				return true, nil
			}
		}
	}
	return false, nil
}
