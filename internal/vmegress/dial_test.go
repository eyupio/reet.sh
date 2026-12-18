package vmegress

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func resolvesTo(addrs ...string) func(context.Context, string) ([]netip.Addr, error) {
	return func(context.Context, string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range addrs {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
}

func TestANameResolvingToLoopbackIsRefused(t *testing.T) {
	c, refusal := Dialer{Resolve: resolvesTo("127.0.0.1")}.Dial(context.Background(), "localhost", 443)
	if c != nil {
		c.Close()
		t.Fatal("dialled a loopback address")
	}
	if want := "reet: localhost resolves to 127.0.0.1, an address of the host or its network."; refusal != want {
		t.Fatalf("refusal = %q, want %q", refusal, want)
	}
}

func TestANameResolvingToTheHostsOwnAddressIsRefused(t *testing.T) {
	d := Dialer{
		Resolve: resolvesTo("192.0.2.2"),
		Own:     func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("192.0.2.2")}, nil },
	}
	_, refusal := d.Dial(context.Background(), "example.test", 443)
	if !strings.Contains(refusal, "example.test resolves to 192.0.2.2") {
		t.Fatalf("refusal = %q", refusal)
	}
}

func TestAListedPrivateAddressIsAllowed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		if c, err := l.Accept(); err == nil {
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	d := Dialer{Resolve: resolvesTo("127.0.0.1"), Listed: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	c, refusal := d.Dial(context.Background(), "listed.test", port)
	if refusal != "" || c == nil {
		t.Fatalf("refused a listed address: %q", refusal)
	}
	c.Close()
}

func TestAnIPLiteralGetsTheSameChecks(t *testing.T) {
	_, refusal := Dialer{}.Dial(context.Background(), "10.0.0.5", 443)
	if refusal != "reet: 10.0.0.5 resolves to 10.0.0.5, an address of the host or its network." {
		t.Fatalf("refusal = %q", refusal)
	}
}

func TestAResolverErrorIsNotShownToTheGuest(t *testing.T) {
	d := Dialer{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return nil, net.UnknownNetworkError("secret detail")
	}}
	_, refusal := d.Dial(context.Background(), "nope.test", 443)
	if refusal != "reet: nope.test could not be found." {
		t.Fatalf("refusal = %q", refusal)
	}
}

func TestAPermittedAddressThatDoesNotAnswerIsReported(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	d := Dialer{Resolve: resolvesTo("127.0.0.1"), Listed: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	c, refusal := d.Dial(context.Background(), "down.test", port)
	if c != nil || refusal != "reet: down.test did not answer." {
		t.Fatalf("got %v, %q", c, refusal)
	}
}

func TestTheHostsOwnAddressesUnreadableRefuses(t *testing.T) {
	d := Dialer{
		Resolve: resolvesTo("192.0.2.10"),
		Own:     func() ([]netip.Addr, error) { return nil, errors.New("no interfaces") },
	}
	c, refusal := d.Dial(context.Background(), "example.test", 443)
	if c != nil || refusal != "reet: example.test resolves to 192.0.2.10, an address of the host or its network." {
		t.Fatalf("got %v, %q", c, refusal)
	}
}

func TestAListedFourInSixAddressMatches(t *testing.T) {
	d := Dialer{
		Resolve: resolvesTo("10.0.0.5"),
		Listed:  []netip.Addr{netip.MustParseAddr("::ffff:10.0.0.5")},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, refusal := d.Dial(ctx, "mapped.test", 443); strings.Contains(refusal, "resolves to") {
		t.Fatalf("refused a listed address: %q", refusal)
	}
}

func TestOnlyPermittedAddressesOfANameAreDialled(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		if c, err := l.Accept(); err == nil {
			c.Close()
			accepted <- struct{}{}
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	c, refusal := Dialer{Resolve: resolvesTo("127.0.0.1", "192.0.2.10")}.Dial(ctx, "mixed.test", port)
	if c != nil {
		c.Close()
	}
	if c != nil || refusal != "reet: mixed.test did not answer." {
		t.Fatalf("got %v, %q", c, refusal)
	}
	select {
	case <-accepted:
		t.Fatal("dialled the loopback address")
	case <-time.After(100 * time.Millisecond):
	}
}

// The controller's own host and port come from the machine's enrolment, never the guest, and may be on the LAN, a
// tailnet or this host. Nothing else of that address or name is reachable.
func TestTheControllersOwnHostAndPortMayBePrivate(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	d := Dialer{Resolve: resolvesTo("127.0.0.1"), Private: []string{net.JoinHostPort("localhost", strconv.Itoa(port))}}
	c, refusal := d.Dial(context.Background(), "localhost", port)
	if c == nil {
		t.Fatalf("the controller was refused: %q", refusal)
	}
	c.Close()
	for host, p := range map[string]int{"localhost": port + 1, "other.test": port} {
		if c, refusal := d.Dial(context.Background(), host, p); c != nil || !strings.Contains(refusal, "an address of the host or its network") {
			t.Errorf("%s:%d: got %v, %q", host, p, c, refusal)
		}
	}
}

func TestRelaysAreCappedAndPrivateOnesLeftOut(t *testing.T) {
	d := Dialer{Resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "lan.test" || host == "ctl.test" {
			return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
		}
		if host == "gone.test" {
			return nil, errors.New("no such host")
		}
		return []netip.Addr{netip.MustParseAddr("192.0.2.7")}, nil
	}, Own: func() ([]netip.Addr, error) { return nil, nil }}
	splice := []string{"ctl.test:443", "lan.test:443", "CTL.test:8443", "gone.test:443"}
	for i := range 9 {
		splice = append(splice, "r"+strconv.Itoa(i)+".test:443")
	}
	dropped := map[string]string{}
	kept, private := d.Spliced(context.Background(), "ctl.test:443", splice, func(host string, _ int, line string) { dropped[host] = line })
	want := []string{"ctl.test:443", "ctl.test:8443", "gone.test:443", "r0.test:443", "r1.test:443", "r2.test:443",
		"r3.test:443", "r4.test:443", "r5.test:443"}
	if strings.Join(kept, ",") != strings.Join(want, ",") || strings.Join(private, ",") != "ctl.test:443,ctl.test:8443" {
		t.Fatalf("kept %v private %v", kept, private)
	}
	if len(dropped) != 4 || dropped["lan.test"] != "reet: the relay lan.test is not used: it resolves to 10.0.0.5, an address of the host or its network." ||
		dropped["r8.test"] != "reet: the relay r8.test is not used: a fenced VM uses at most 8 relays." || dropped["r6.test"] == "" || dropped["r7.test"] == "" {
		t.Fatalf("dropped %v", dropped)
	}
}

// Whoever answers for the controller's name could point it anywhere, so the exemption covers only addresses a
// controller can have: the LAN, a tailnet, the host's own LAN address, and loopback when it was enrolled as loopback.
func TestTheControllersExemptionStillRefusesAddressesNoControllerHas(t *testing.T) {
	own := func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("192.168.1.2")}, nil }
	for _, tc := range []struct {
		host, addr string
		ok         bool
	}{
		{"ctl.test", "10.0.0.5", true},
		{"ctl.test", "100.64.1.1", true},
		{"ctl.test", "fd7a:115c:a1e0::1", true},
		{"ctl.test", "192.168.1.2", true},
		{"ctl.test", "127.0.0.1", false},
		{"ctl.test", "::1", false},
		{"ctl.test", "0.0.0.0", false},
		{"ctl.test", "::", false},
		{"ctl.test", "169.254.169.254", false},
		{"ctl.test", "fe80::1", false},
		{"ctl.test", "224.0.0.1", false},
		{"ctl.test", "ff02::1", false},
		{"localhost", "127.0.0.1", true},
		{"LOCALHOST", "::1", true},
		{"127.0.0.1", "127.0.0.1", true},
		{"::1", "::1", true},
		{"localhost", "0.0.0.0", false},
		{"localhost", "169.254.169.254", false},
	} {
		d := Dialer{Resolve: resolvesTo(tc.addr), Own: own, Private: []string{net.JoinHostPort(tc.host, "443")}}
		ok, line, _ := d.addrs(context.Background(), tc.host, 443)
		if (len(ok) == 1) != tc.ok {
			t.Errorf("%s at %s: allowed %v, want %v (%q)", tc.host, tc.addr, ok, tc.ok, line)
		}
	}
}
