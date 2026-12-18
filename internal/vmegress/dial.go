package vmegress

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/netguard"
)

// Dialer connects on a fenced VM's behalf, so it refuses what the VM must not
// reach: the host and its network, unless the machine lists that exact address.
type Dialer struct {
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	Own     func() ([]netip.Addr, error)
	Listed  []netip.Addr
}

// Dial returns a connection, or a nil one and the line to show the guest.
func (d Dialer) Dial(ctx context.Context, host string, port int) (net.Conn, string) {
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
			return nil, fmt.Sprintf("reet: %s could not be found.", host)
		}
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
	var ok []netip.Addr
	first := ""
	for _, a := range addrs {
		a = a.Unmap()
		if slices.Contains(listed, a) || (ownErr == nil && netguard.Public(net.IP(a.AsSlice())) && !slices.Contains(ownAddrs, a)) {
			ok = append(ok, a)
		} else if first == "" {
			first = a.String()
		}
	}
	if len(ok) == 0 {
		return nil, fmt.Sprintf("reet: %s resolves to %s, an address of the host or its network.", host, first)
	}
	nd := net.Dialer{Timeout: 10 * time.Second}
	for _, a := range ok {
		if c, err := nd.DialContext(ctx, "tcp", net.JoinHostPort(a.String(), strconv.Itoa(port))); err == nil {
			return c, ""
		}
	}
	return nil, fmt.Sprintf("reet: %s did not answer.", host)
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
