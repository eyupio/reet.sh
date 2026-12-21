package vmegress

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/netguard"
)

// Dialer connects on a fenced VM's behalf, so it refuses what the VM must not
// reach: the host and its network, unless the machine lists that exact address.
type Dialer struct {
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	Own     func() ([]netip.Addr, error)
	Listed  []netip.Addr
	// Private are "host:port" entries from the machine's enrolment, never the guest: the controller, and relays on
	// its host. A private, tailnet or host address they resolve to may be dialled, on that port only (controllerAddr).
	Private []string
}

// MaxRelays is how many of the controller's relays a fenced VM uses.
const MaxRelays = 8

// Dial returns a connection, or a nil one and the line to show the guest.
func (d Dialer) Dial(ctx context.Context, host string, port int) (net.Conn, string) {
	ok, line, _ := d.addrs(ctx, host, port)
	if len(ok) == 0 {
		return nil, line
	}
	if c := race(ctx, ok, port); c != nil {
		return c, ""
	}
	return nil, fmt.Sprintf("reet: %s did not answer.", host)
}

// race dials addrs in order, each once the one before it has failed or has had 300 ms, and gives the first to
// connect: on a network where one family of addresses goes nowhere, each would otherwise cost its whole timeout.
func race(ctx context.Context, addrs []netip.Addr, port int) net.Conn {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	got := make(chan net.Conn, len(addrs))
	started := 0
	next := func() {
		a := addrs[started]
		started++
		go func() {
			c, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(a.String(), strconv.Itoa(port)))
			if err != nil {
				c = nil
			}
			got <- c
		}()
	}
	next()
	for done := 0; done < len(addrs); {
		var late <-chan time.Time
		if started < len(addrs) {
			late = time.After(300 * time.Millisecond)
		}
		select {
		case <-late:
			next()
		case c := <-got:
			done++
			if c != nil {
				go func(others int) {
					for range others {
						if c := <-got; c != nil {
							c.Close()
						}
					}
				}(started - done)
				return c
			}
			if started < len(addrs) {
				next()
			}
		}
	}
	return nil
}

// addrs are host's addresses d may dial on port, or none and the line saying why. found is whether host resolved.
func (d Dialer) addrs(ctx context.Context, host string, port int) (ok []netip.Addr, line string, found bool) {
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		resolve := d.Resolve
		if resolve == nil {
			resolve = func(ctx context.Context, h string) ([]netip.Addr, error) {
				return net.DefaultResolver.LookupNetIP(ctx, "ip", h)
			}
		}
		// The resolver's error is not passed on: it may quote the lookup.
		if addrs, err = resolve(ctx, host); err != nil || len(addrs) == 0 {
			return nil, fmt.Sprintf("reet: %s could not be found.", host), false
		}
	}
	private := slices.Contains(d.Private, net.JoinHostPort(host, strconv.Itoa(port)))
	loopback := strings.EqualFold(host, "localhost")
	if a, err := netip.ParseAddr(host); err == nil {
		loopback = a.Unmap().IsLoopback()
	}
	own := d.Own
	if own == nil {
		own = interfaceAddrs
	}
	// When the host's addresses cannot be read, only a listed address passes.
	ownAddrs, ownErr := own()
	listed := make([]netip.Addr, len(d.Listed))
	for i, a := range d.Listed {
		listed[i] = a.Unmap()
	}
	first := ""
	for _, a := range addrs {
		a = a.Unmap()
		if (private && controllerAddr(a, loopback)) || slices.Contains(listed, a) || (ownErr == nil && netguard.Public(net.IP(a.AsSlice())) && !slices.Contains(ownAddrs, a)) {
			ok = append(ok, a)
		} else if first == "" {
			first = a.String()
		}
	}
	if len(ok) == 0 {
		return nil, fmt.Sprintf("reet: %s resolves to %s, an address of the host or its network.", host, first), true
	}
	return ok, "", true
}

// controllerAddr is whether a is an address a controller can have. Its name's DNS answers could say anything, so
// unspecified (which connects to the host), link-local (the metadata service) and multicast are refused, and loopback
// is taken only from a controller enrolled as loopback.
func controllerAddr(a netip.Addr, loopback bool) bool {
	return !a.IsUnspecified() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() && !a.IsMulticast() &&
		(!a.IsLoopback() || loopback)
}

// Spliced is what of splice a fenced VM's proxy splices: the controller, and at most MaxRelays relays. A relay that
// resolves to an address of the host or its network is used only on the controller's own host. private is the
// entries d may dial whatever they resolve to: the controller and the relays on its host. drop is told each relay
// left out, with the line saying why. A relay that does not resolve now is kept: it is checked again when dialled.
func (d Dialer) Spliced(ctx context.Context, controller string, splice []string, drop func(host string, port int, line string)) (kept, private []string) {
	ctlHost, ctlPort, _ := parseAuthority(controller, 0)
	ctl := net.JoinHostPort(ctlHost, strconv.Itoa(ctlPort))
	relays := 0
	for _, s := range splice {
		h, port, ok := parseAuthority(s, 0)
		e := net.JoinHostPort(h, strconv.Itoa(port))
		switch {
		case !ok:
			drop(s, 0, "reet: the relay "+s+" is not used: it is not a host and port.")
		case e == ctl && ctlHost != "":
			kept, private = append(kept, e), append(private, e)
		case relays == MaxRelays:
			drop(h, port, "reet: the relay "+h+" is not used: a fenced VM uses at most "+strconv.Itoa(MaxRelays)+" relays.")
		case h == ctlHost:
			relays++
			kept, private = append(kept, e), append(private, e)
		default:
			if _, line, found := d.addrs(ctx, h, port); found && line != "" {
				drop(h, port, "reet: the relay "+h+" is not used: it "+strings.TrimPrefix(line, "reet: "+h+" "))
				continue
			}
			relays++
			kept = append(kept, e)
		}
	}
	return kept, private
}

func interfaceAddrs() ([]netip.Addr, error) {
	ifaddrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, ia := range ifaddrs {
		if p, err := netip.ParsePrefix(ia.String()); err == nil {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out, nil
}
