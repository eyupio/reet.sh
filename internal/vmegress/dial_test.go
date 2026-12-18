package vmegress

import (
	"context"
	"errors"
	"net"
	"net/netip"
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
