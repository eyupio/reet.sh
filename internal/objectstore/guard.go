package objectstore

// The address guard for a destination a member described. The operator's own
// destination may be MinIO on the same machine; a member's may not be a way
// to reach this machine or the network behind it.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/netguard"
)

// ErrAddress is a destination at an address a member's copy may not go to.
var ErrAddress = errors.New("the destination is on this machine or a private network; only the instance's own destinations may be")

// refuseAddress runs as a connection is made, on the address the name
// resolved to, so a name that points inward is refused as an address would be.
func refuseAddress(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !netguard.Public(ip) {
		return ErrAddress
	}
	return nil
}

// publicTransport dials through the guard and uses no proxy.
var publicTransport = &http.Transport{
	DialContext: (&net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   refuseAddress,
	}).DialContext,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 60 * time.Second,
	MaxIdleConnsPerHost:   2,
}

// guarded sends a request straight out through the dial guard, or, when the
// environment names a proxy for it, through that proxy once every address the
// destination resolves to is public. The proxy is the operator's and may be
// private; the destination may not.
type guarded struct {
	proxy  func(*http.Request) (*url.URL, error)
	lookup func(context.Context, string) ([]net.IPAddr, error)
}

func (g guarded) RoundTrip(req *http.Request) (*http.Response, error) {
	p, err := g.proxy(req)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return publicTransport.RoundTrip(req)
	}
	host := req.URL.Hostname()
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		addrs, err := g.lookup(req.Context(), host)
		if err != nil {
			return nil, fmt.Errorf("resolve the destination: %w", err)
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, ErrAddress
	}
	for _, ip := range ips {
		if !netguard.Public(ip) {
			return nil, ErrAddress
		}
	}
	return s3Transport.RoundTrip(req)
}

func httpClient(publicOnly bool) *http.Client {
	if !publicOnly {
		return &http.Client{Transport: s3Transport}
	}
	return &http.Client{
		Transport: guarded{proxy: http.ProxyFromEnvironment, lookup: net.DefaultResolver.LookupIPAddr},
		// A redirect could name an address the guard was never asked about
		// when a proxy is in the way, and S3 has no use for one.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
