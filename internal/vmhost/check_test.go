package vmhost

import (
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLimitsDefaultsAndRanges(t *testing.T) {
	if got, want := (Limits{}).WithDefaults(), (Limits{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}); got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
	if err := (Limits{}).Valid(); err != nil {
		t.Fatalf("the defaults are refused: %v", err)
	}
	if err := (Limits{MaxVMs: 16, CPUs: 32, MemoryMiB: 65536, DiskGiB: 500}).Valid(); err != nil {
		t.Fatalf("the top of every range is refused: %v", err)
	}
	for field, l := range map[string]Limits{
		"VMs":    {MaxVMs: 17},
		"CPUs":   {CPUs: -1},
		"memory": {MemoryMiB: 100},
		"disk":   {DiskGiB: 501},
	} {
		if err := l.Valid(); err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("%+v: error %v does not name %s", l, err, field)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"a", "vm-a41f", "0", strings.Repeat("a", 31)} {
		if err := ValidName(name); err != nil {
			t.Errorf("%q refused: %v", name, err)
		}
	}
	for _, name := range []string{"", "-a", "A", "a/b", "../x", "a.b", "a b", strings.Repeat("a", 32)} {
		if err := ValidName(name); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

// able is a machine that can host VMs; each case breaks one thing.
func able() Env {
	return Env{
		GOOS: "linux", GOARCH: "amd64",
		OpenKVM:  func() error { return nil },
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Template: "/home/u/.reet/vms/template.qcow2",
		Stat:     func(string) (os.FileInfo, error) { return nil, nil },
		Server:   "https://reet.example",
		Resolve:  func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("203.0.113.9")}, nil },
		OwnAddrs: func() ([]net.IP, error) { return []net.IP{net.ParseIP("192.0.2.4")}, nil },
		ReadFile: resolvers("nameserver 192.0.2.53\n", ""),
	}
}

// resolvers is a machine with these two resolver lists.
func resolvers(etc, upstream string) func(string) ([]byte, error) {
	return func(file string) ([]byte, error) {
		if file == "/etc/resolv.conf" {
			return []byte(etc), nil
		}
		return []byte(upstream), nil
	}
}

func TestAGuestGetsNameServersItCanReach(t *testing.T) {
	stub := "# stub\nnameserver 127.0.0.53\nnameserver ::1\noptions edns0\n"
	for name, c := range map[string]struct {
		etc, upstream string
		dns           string
		ok            bool
	}{
		"a reachable server is left to passt":   {"nameserver 127.0.0.53\nnameserver 192.0.2.53\n", "nameserver 198.51.100.1\n", "", true},
		"a stub gives way to what is behind it": {stub, "nameserver 198.51.100.1\nnameserver fe80::1%eth0\nnameserver 127.0.0.1\n", "198.51.100.1 fe80::1", true},
		"a stub with nothing behind it":         {stub, "", "", false},
		"no list at all":                        {"", "", "", false},
	} {
		dns, ok := guestDNS(resolvers(c.etc, c.upstream))
		if got := strings.Join(dns, " "); got != c.dns || ok != c.ok {
			t.Errorf("%s: got %q %v, want %q %v", name, got, ok, c.dns, c.ok)
		}
	}
	e := able()
	e.ReadFile = resolvers(stub, "")
	if missing := Check(e); len(missing) != 1 || !strings.Contains(missing[0], "loopback") {
		t.Errorf("a host with only a loopback stub: Check said %q", missing)
	}
}

func TestCheckSaysWhatIsMissing(t *testing.T) {
	missing := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, n := range names {
				if n == name {
					return "", errors.New("not found")
				}
			}
			return "/usr/bin/" + name, nil
		}
	}
	for name, c := range map[string]struct {
		edit func(*Env)
		want []string
	}{
		"able":      {func(*Env) {}, nil},
		"not Linux": {func(e *Env) { e.GOOS = "darwin"; e.Server = "" }, []string{"VMs need Linux; this machine runs darwin."}},
		"not x86-64": {func(e *Env) { e.GOARCH = "arm64"; e.Server = "" },
			[]string{"VMs need an x86-64 machine for now; this one is arm64."}},
		"no KVM": {func(e *Env) { e.OpenKVM = func() error { return os.ErrPermission } },
			[]string{"This user cannot open /dev/kvm. Root must add the user to the group that owns it once (usually: usermod -aG kvm USER), then log in again."}},
		// A rented machine without nested virtualisation: no group fixes that.
		"no KVM at all": {func(e *Env) {
			e.OpenKVM = func() error { return &os.PathError{Op: "open", Path: "/dev/kvm", Err: os.ErrNotExist} }
		},
			[]string{"This machine has no /dev/kvm: its processor, or the host it runs on itself, does not offer KVM."}},
		"no programs": {func(e *Env) { e.LookPath = missing("qemu-system-x86_64", "qemu-img", "passt") },
			[]string{"qemu-system-x86_64 is not installed.", "qemu-img is not installed.", "passt is not installed."}},
		"no passt": {func(e *Env) { e.LookPath = missing("passt") }, []string{"passt is not installed."}},
		"no template": {func(e *Env) { e.Stat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist } },
			[]string{"There is no template yet at /home/u/.reet/vms/template.qcow2. reet agent vm prepare makes one."}},
		"not enrolled": {func(e *Env) { e.Server = "" }, []string{"This machine is not enrolled with a controller."}},
		"everything": {func(e *Env) {
			e.OpenKVM = func() error { return os.ErrPermission }
			e.LookPath = missing("qemu-img")
			e.Stat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
			e.Server = "http://localhost:8080"
		}, []string{
			"This user cannot open /dev/kvm. Root must add the user to the group that owns it once (usually: usermod -aG kvm USER), then log in again.",
			"qemu-img is not installed.",
			"There is no template yet at /home/u/.reet/vms/template.qcow2. reet agent vm prepare makes one.",
			"The controller at http://localhost:8080 is on this machine, and a VM cannot reach its own host. Give the controller an address that is not this machine's.",
		}},
	} {
		e := able()
		c.edit(&e)
		if got := Check(e); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}

func TestCheckRefusesAControllerOnThisMachine(t *testing.T) {
	own := "The controller at %s is on this machine"
	for server, refused := range map[string]bool{
		"https://localhost:8080":    true,
		"http://127.0.0.1":          true,
		"https://[::1]":             true,
		"https://127.8.9.10:3000":   true,
		"https://192.0.2.4":         true, // one of this machine's own addresses
		"https://own.example":       true, // resolves to one
		"https://elsewhere.example": false,
		"https://203.0.113.9":       false,
		"https://nowhere.example":   false, // does not resolve: the machine cannot tell
	} {
		e := able()
		e.Server = server
		e.Resolve = func(host string) ([]net.IP, error) {
			switch host {
			case "own.example":
				return []net.IP{net.ParseIP("203.0.113.1"), net.ParseIP("192.0.2.4")}, nil
			case "elsewhere.example":
				return []net.IP{net.ParseIP("203.0.113.9")}, nil
			}
			return nil, errors.New("no such host")
		}
		got := Check(e)
		want := strings.Replace(own, "%s", server, 1)
		if is := len(got) == 1 && strings.HasPrefix(got[0], want); is != refused {
			t.Errorf("%s: refused = %v, want %v (%q)", server, is, refused, got)
		}
	}
}

func TestLocalEnvDescribesThisMachine(t *testing.T) {
	e := LocalEnv("/nonexistent/template.qcow2", "https://reet.example")
	if e.GOOS == "" || e.GOARCH == "" || e.OpenKVM == nil || e.LookPath == nil || e.Stat == nil ||
		e.Resolve == nil || e.OwnAddrs == nil {
		t.Fatalf("an empty field: %+v", e)
	}
	if _, err := e.Stat(e.Template); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Stat of a missing template: %v", err)
	}
}

// A check that does not finish says so, instead of leaving a report that "still checks" for ever.
func TestCheckWithinGivesAReasonWhenTheCheckHangs(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	e := able()
	e.Server = "https://controller.example"
	e.Resolve = func(string) ([]net.IP, error) { <-release; return nil, nil }
	missing := CheckWithin(e, 50*time.Millisecond)
	if len(missing) != 1 || !strings.Contains(missing[0], "did not finish") || !strings.Contains(missing[0], "reet agent vm status") {
		t.Fatalf("a hung check: %q", missing)
	}
	if got := CheckWithin(able(), time.Second); len(got) != 0 {
		t.Fatalf("a quick check on a machine that can: %q", got)
	}
}
