package vmegress

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"golang.org/x/net/http2"
)

const channelDown = "reet: the VM's channel to its host is down."

// Bridge serves the guest's HTTP proxy on listen. It carries each CONNECT and absolute-form request as one stream
// on an HTTP/2 connection over a channel from open, and opens the channel again when it fails. It returns nil once
// ctx ends. It logs nothing: what it carries is the guest's.
func Bridge(ctx context.Context, listen string, open func() (net.Conn, error)) error {
	l, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	b := &bridge{open: open, ready: make(chan struct{}), drop: make(chan struct{}, 1)}
	b.forward = &httputil.ReverseProxy{
		// The URL is already http://host/path; the h2 transport refuses an Upgrade header, so it goes too.
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.Header.Del("Upgrade")
			pr.Out.Header.Del("Connection")
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery // ReverseProxy drops the parameters it cannot parse
		},
		Transport:    b,
		ErrorLog:     quiet.ErrorLog,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { text(w, http.StatusBadGateway, channelDown) },
	}
	inner, cancel := context.WithCancel(ctx)
	kept := make(chan struct{})
	go func() { b.keep(inner); close(kept) }()
	srv := &http.Server{Handler: b, ErrorLog: quiet.ErrorLog, BaseContext: func(net.Listener) context.Context { return inner }}
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	err = srv.Serve(l)
	cancel()
	<-kept
	if ctx.Err() != nil {
		return nil
	}
	return err
}

type bridge struct {
	open    func() (net.Conn, error)
	forward *httputil.ReverseProxy

	mu    sync.Mutex
	cc    *http2.ClientConn // nil until a PING is answered on it
	ready chan struct{}     // closed once cc is set
	drop  chan struct{}     // tells keep that cc was dropped
}

// keep opens the channel, every 500 ms until a PING is answered, and again each time it is dropped.
func (b *bridge) keep(ctx context.Context) {
	for {
		cc, err := b.dial(ctx)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
				continue
			}
		}
		b.mu.Lock()
		b.cc = cc
		close(b.ready)
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			cc.Close()
			return
		case <-b.drop:
		}
	}
}

func (b *bridge) dial(ctx context.Context) (*http2.ClientConn, error) {
	c, err := b.open()
	if err != nil {
		return nil, err
	}
	// A channel nobody reads would hold the handshake forever.
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(pctx, func() { c.Close() })
	cc, err := (&http2.Transport{AllowHTTP: true, StrictMaxConcurrentStreams: true}).NewClientConn(c)
	if err == nil {
		err = cc.Ping(pctx)
	}
	if !stop() && err == nil {
		err = pctx.Err()
	}
	if err != nil {
		if cc != nil {
			cc.Close()
		}
		c.Close()
		return nil, err
	}
	return cc, nil
}

// usable is false once cc is closed or going away. StrictMaxConcurrentStreams keeps a full cc usable: its
// requests wait for a stream instead.
func usable(cc *http2.ClientConn) bool { return cc.CanTakeNewRequest() && !cc.State().Closed }

// channel waits, as long as ctx lets it, for a connection that can take a request.
func (b *bridge) channel(ctx context.Context) (*http2.ClientConn, error) {
	for {
		b.mu.Lock()
		cc, ready := b.cc, b.ready
		b.mu.Unlock()
		if cc != nil {
			if usable(cc) {
				return cc, nil
			}
			b.dropConn(cc)
			continue
		}
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (b *bridge) dropConn(cc *http2.ClientConn) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cc != cc {
		return
	}
	cc.Close()
	b.cc, b.ready = nil, make(chan struct{})
	b.drop <- struct{}{}
}

func (b *bridge) RoundTrip(req *http.Request) (*http.Response, error) {
	cc, err := b.channel(req.Context())
	if err != nil {
		return nil, err
	}
	resp, err := cc.RoundTrip(req)
	if err != nil && !usable(cc) {
		b.dropConn(cc)
	}
	return resp, err
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		b.connect(w, r)
	case r.URL.Scheme == "http" && r.URL.Host != "":
		b.forward.ServeHTTP(w, r)
	default:
		text(w, http.StatusBadRequest, "reet: this is the VM's proxy; send requests through it.")
	}
}

func (b *bridge) connect(w http.ResponseWriter, r *http.Request) {
	pr, pw := io.Pipe()
	defer pw.Close()
	req := (&http.Request{Method: http.MethodConnect, Host: r.Host, URL: &url.URL{Host: r.Host}, Header: http.Header{},
		Body: pr}).WithContext(r.Context())
	resp, err := b.RoundTrip(req)
	if err != nil {
		text(w, http.StatusBadGateway, channelDown)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Connection", "close")
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
		return
	}
	c, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer c.Close()
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	// rw.Reader holds any bytes the tool sent before it saw the 200.
	go func() { io.Copy(pw, rw.Reader); pw.Close() }()
	io.Copy(c, resp.Body)
}
