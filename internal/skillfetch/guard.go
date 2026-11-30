package skillfetch

// The address guard and the client that enforces it: skills are public, so
// nothing on this machine or a private network is a legitimate source.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/netguard"
)

var errAddress = errors.New("skill source address is not one this server may connect to")

// refuseAddress is the dial-time guard. Skills are public, so unlike an
// identity provider nothing internal is a legitimate source.
func refuseAddress(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return errors.New("skill source address is not an IP address")
	}
	if !netguard.Public(ip) {
		return errAddress
	}
	return nil
}

func lookupIPs(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	ips := make([]net.IP, len(addrs))
	for i, a := range addrs {
		ips[i] = a.IP
	}
	return ips, err
}

// defaultClient honours the proxy settings of the environment, as the rest of
// reet does. Without a proxy the dial guard refuses non-public addresses. With
// one, the proxy itself is operator configuration and may be private, but the
// destination is resolved here first and refused unless every address is public;
// that runs for each redirect hop too, since each hop is a request of its own.
func defaultClient(proxy func(*http.Request) (*url.URL, error), lookup func(context.Context, string) ([]net.IP, error)) *http.Client {
	if proxy == nil {
		proxy = http.ProxyFromEnvironment
	}
	if lookup == nil {
		lookup = lookupIPs
	}
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &guardedTransport{
			proxy:   proxy,
			lookup:  lookup,
			direct:  newTransport(&net.Dialer{Timeout: 5 * time.Second, Control: refuseAddress}, nil),
			proxied: map[string]*http.Transport{},
		},
	}
}

func newTransport(d *net.Dialer, proxy func(*http.Request) (*url.URL, error)) *http.Transport {
	return &http.Transport{
		Proxy:                 proxy,
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
}

// guardedTransport sends each request either directly, through the dial guard,
// or through the proxy the environment names for it. The proxy is dialled by a
// transport that can reach nothing else (its proxy is fixed and its dialer is
// not guarded), so the exemption never applies to a direct connection, even to
// the same address.
type guardedTransport struct {
	proxy  func(*http.Request) (*url.URL, error)
	lookup func(context.Context, string) ([]net.IP, error)
	direct *http.Transport

	mu      sync.Mutex
	proxied map[string]*http.Transport
}

func (g *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	p, err := g.proxy(req)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return g.direct.RoundTrip(req)
	}
	if err := g.checkDestination(req); err != nil {
		return nil, err
	}
	return g.viaProxy(p).RoundTrip(req)
}

// checkDestination refuses a request that would go through a proxy to an
// address this server may not connect to, or to a name that has none.
func (g *guardedTransport) checkDestination(req *http.Request) error {
	host := req.URL.Hostname()
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		var err error
		if ips, err = g.lookup(req.Context(), host); err != nil {
			return fmt.Errorf("resolve skill source: %w", err)
		}
	}
	if len(ips) == 0 {
		return errAddress
	}
	for _, ip := range ips {
		if !netguard.Public(ip) {
			return errAddress
		}
	}
	return nil
}

func (g *guardedTransport) viaProxy(p *url.URL) *http.Transport {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := p.String()
	t := g.proxied[key]
	if t == nil {
		t = newTransport(&net.Dialer{Timeout: 5 * time.Second}, http.ProxyURL(p))
		g.proxied[key] = t
	}
	return t
}

func (g *guardedTransport) CloseIdleConnections() {
	g.direct.CloseIdleConnections()
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, t := range g.proxied {
		t.CloseIdleConnections()
	}
}
