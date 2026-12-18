package vmegress

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"

	"github.com/eyupio/reet.sh/internal/netguard"
)

// Dialer connects on a fenced VM's behalf, so it refuses what the VM must not
// reach: the host and its network, unless the machine lists that exact address.
type Dialer struct {
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	Own     func() []netip.Addr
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
		own = ownAddrs
	}
	var ok []netip.Addr
	first := ""
	for _, a := range addrs {
		a = a.Unmap()
		if slices.Contains(d.Listed, a) || (netguard.Public(net.IP(a.AsSlice())) && !slices.Contains(own(), a)) {
			ok = append(ok, a)
		} else if first == "" {
			first = a.String()
		}
	}
	if len(ok) == 0 {
		return nil, fmt.Sprintf("reet: %s resolves to %s, an address of the host or its network.", host, first)
	}
	var nd net.Dialer
	for _, a := range ok {
		if c, err := nd.DialContext(ctx, "tcp", net.JoinHostPort(a.String(), strconv.Itoa(port))); err == nil {
			return c, ""
		}
	}
	return nil, fmt.Sprintf("reet: %s did not answer.", host)
}

func ownAddrs() []netip.Addr {
	var out []netip.Addr
	ifaddrs, _ := net.InterfaceAddrs()
	for _, ia := range ifaddrs {
		if p, err := netip.ParsePrefix(ia.String()); err == nil {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out
}
