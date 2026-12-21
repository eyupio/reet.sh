package vmegress

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
	"golang.org/x/net/http2"
)

// Proxy is the host end of one fenced VM's channel. The guest is untrusted: each stream is refused, spliced unread,
// or opened with a leaf from CAs so fake keys can be swapped for real ones.
type Proxy struct {
	Rules    Rules
	CAs      []CA
	Dial     func(ctx context.Context, host string, port int) (net.Conn, string)
	Upstream *tls.Config
	Log      io.Writer
	Now      func() time.Time

	mu     sync.Mutex
	leaves map[string]*tls.Certificate
	live   map[string]*claudesignin.Store
	logMu  sync.Mutex
	// liveTokenURL is where a live sign-in is renewed; tests replace it.
	liveTokenURL string

	inFlight    atomic.Int64
	inFlightCap int64 // maxInFlight unless a test lowers it
}

type logLine struct {
	At      string   `json:"at"`
	Host    string   `json:"host"`
	Port    int      `json:"port"`
	Verdict string   `json:"verdict"`
	Keys    []string `json:"keys"`
	Refusal string   `json:"refusal"`
}

// Bounds on what a hostile guest can make the proxy hold. None limits how long a stream lives: the agent's own
// streams and git pushes are long.
const (
	maxStreams             = 100              // streams at once on an opened HTTP/2 connection
	maxLeaves              = 1024             // hosts whose certificates are kept at once for one VM
	maxInFlight            = 256              // tunnels and requests at once for one VM, so its keys' rate limits are not all spent
	channelStreams         = maxInFlight + 16 // above maxInFlight: the bridge waits for a stream, so the one past the cap must reach take
	maxHeaderBytes         = 64 << 10         // a request's headers; real ones are a few KiB
	readHeaderTimeout      = 10 * time.Second // an opened HTTP/1.1 connection's next request's headers
	idleTimeout            = 5 * time.Minute  // an opened connection with nothing in flight
	maxResponseHeaderBytes = 1 << 20          // an upstream's headers, as the guest may control the upstream
	responseHeaderTimeout  = 10 * time.Minute // a model's answer that is not streamed can take minutes to start
	tlsHandshakeTimeout    = 10 * time.Second // an upstream that never finishes its handshake
)

const tooMany = "reet: this VM has too many connections open at once."

// quiet keeps a guest's broken connections out of the egress process's output. It is the channel's base config.
// The channel has no idle timeout: closing it only makes the guest's bridge open it again.
var quiet = &http.Server{ErrorLog: log.New(io.Discard, "", 0), MaxHeaderBytes: maxHeaderBytes}

// opened serves an opened connection's requests over HTTP/1.1, and is the base config of its HTTP/2 server.
func opened(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ErrorLog: quiet.ErrorLog, ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout: idleTimeout, MaxHeaderBytes: maxHeaderBytes}
}

// take is one of the VM's maxInFlight places for a tunnel or request, or false when none is free. release gives it back.
func (p *Proxy) take() bool {
	limit := p.inFlightCap
	if limit == 0 {
		limit = maxInFlight
	}
	if p.inFlight.Add(1) > limit {
		p.inFlight.Add(-1)
		return false
	}
	return true
}

func (p *Proxy) release() { p.inFlight.Add(-1) }

var verdictNames = [...]string{Refuse: "refuse", Splice: "splice", Open: "open"}

// stream is one guest stream's log line; an opened CONNECT's inner requests add the names they swap to it.
type stream struct {
	mu   sync.Mutex
	line logLine
}

func (s *stream) addKeys(keys []Key) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		if !slices.Contains(s.line.Keys, k.Name) {
			s.line.Keys = append(s.line.Keys, k.Name)
		}
	}
}

// dialError carries the dialler's line, which names only the host, to the guest.
type dialError string

func (e dialError) Error() string { return string(e) }

func (p *Proxy) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Proxy) newStream(host string, port int, v Verdict, refusal string) *stream {
	return &stream{line: logLine{At: p.now().UTC().Format(time.RFC3339), Host: host, Port: port,
		Verdict: verdictNames[v], Keys: []string{}, Refusal: refusal}}
}

func (p *Proxy) end(s *stream) {
	s.mu.Lock()
	l := s.line
	l.Keys = slices.Clone(l.Keys)
	s.mu.Unlock()
	p.log(l)
}

func (p *Proxy) log(l logLine) {
	if p.Log == nil {
		return
	}
	b, _ := json.Marshal(l)
	p.logMu.Lock()
	defer p.logMu.Unlock()
	p.Log.Write(append(b, '\n'))
}

// ServeConn serves one channel connection with a fresh HTTP/2 server until it or ctx ends.
func (p *Proxy) ServeConn(ctx context.Context, c net.Conn) {
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	// Each transport adjusts the config it is given, so connections must not share one.
	var upstream *tls.Config
	if p.Upstream != nil {
		upstream = p.Upstream.Clone()
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			h, ps, _ := net.SplitHostPort(addr)
			port, _ := strconv.Atoi(ps)
			c, line := p.Dial(ctx, h, port)
			if c == nil {
				return nil, dialError(line)
			}
			return c, nil
		},
		TLSClientConfig:        upstream,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    tlsHandshakeTimeout,
		ResponseHeaderTimeout:  responseHeaderTimeout,
		MaxResponseHeaderBytes: maxResponseHeaderBytes,
	}
	defer tr.CloseIdleConnections()
	(&http2.Server{MaxConcurrentStreams: channelStreams}).ServeConn(c, &http2.ServeConnOpts{Context: ctx, BaseConfig: quiet, Handler: http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect {
				p.connect(w, r, tr)
			} else {
				p.plain(w, r, tr)
			}
		})})
}

// parseAuthority normalises host[:port]; defPort 0 means the port is required.
func parseAuthority(a string, defPort int) (string, int, bool) {
	h, ps, err := net.SplitHostPort(a)
	if err != nil {
		if defPort == 0 {
			return "", 0, false
		}
		h, ps = a, strconv.Itoa(defPort)
	}
	port, err := strconv.Atoi(ps)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	if h, err = ParseHost(h, false); err != nil || strings.HasPrefix(h, "*") {
		return "", 0, false
	}
	return h, port, true
}

func (p *Proxy) decide(authority string, defPort int) (string, int, *stream) {
	host, port, ok := parseAuthority(authority, defPort)
	if !ok {
		return authority, port, p.newStream(authority, port, Refuse, refusal(authority))
	}
	v, line := p.Rules.Decide(host, port)
	return host, port, p.newStream(host, port, v, line)
}

func text(w http.ResponseWriter, code int, line string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	io.WriteString(w, line+"\n")
}

func (p *Proxy) connect(w http.ResponseWriter, r *http.Request, tr http.RoundTripper) {
	host, port, s := p.decide(r.Host, 0)
	defer p.end(s)
	if !p.take() {
		s.line.Verdict, s.line.Refusal = "refuse", tooMany
		text(w, http.StatusTooManyRequests, tooMany)
		return
	}
	defer p.release()
	switch s.line.Verdict {
	case "refuse":
		text(w, http.StatusForbidden, s.line.Refusal)
	case "splice":
		// Dialled before the 200, so a refused address reaches the guest as its line rather than a dropped tunnel.
		up, line := p.Dial(r.Context(), host, port)
		if up == nil {
			s.line.Refusal = line
			text(w, http.StatusBadGateway, line)
			return
		}
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		serveStream(w, r, func(c net.Conn) {
			go func() { io.Copy(up, c); up.Close() }()
			io.Copy(c, up)
			c.Close()
		})
	case "open":
		leaf, err := p.leaf(host)
		if err != nil {
			text(w, http.StatusBadGateway, "reet: "+host+" could not be opened.")
			return
		}
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		cfg := &tls.Config{Certificates: []tls.Certificate{*leaf}, NextProtos: []string{"h2", "http/1.1"}}
		h := p.forward("https", host, port, s, tr, func(line string) {
			p.log(p.newStream(host, port, Refuse, line).line)
		})
		serveStream(w, r, func(c net.Conn) {
			tc := tls.Server(c, cfg)
			if tc.HandshakeContext(r.Context()) != nil {
				tc.Close()
				return
			}
			srv := opened(h)
			if tc.ConnectionState().NegotiatedProtocol == "h2" {
				(&http2.Server{MaxConcurrentStreams: maxStreams, IdleTimeout: idleTimeout}).ServeConn(tc,
					&http2.ServeConnOpts{Context: r.Context(), BaseConfig: srv, Handler: h})
				return
			}
			// The server closes tc when the guest is done with it, which ends the stream.
			srv.Serve(&oneConn{c: tc})
		})
	}
}

func (p *Proxy) plain(w http.ResponseWriter, r *http.Request, tr http.RoundTripper) {
	host, port, s := p.decide(r.Host, 80)
	defer p.end(s)
	if !p.take() {
		s.line.Verdict, s.line.Refusal = "refuse", tooMany
		text(w, http.StatusTooManyRequests, tooMany)
		return
	}
	defer p.release()
	if s.line.Verdict == "refuse" {
		text(w, http.StatusForbidden, s.line.Refusal)
		return
	}
	p.forward("http", host, port, s, tr, func(line string) {
		s.line.Verdict, s.line.Refusal = "refuse", line
	})(w, r)
}

// forward swaps a request's fake keys and sends it to host:port, whatever the request names, and puts the fakes
// back in the response's headers and trailers. Over https the request must name that host, as a browser's would.
// Over plain http no key is routed, whatever the port, so a fake there is refused and never swapped.
func (p *Proxy) forward(scheme, host string, port int, s *stream, tr http.RoundTripper, refused func(string)) http.HandlerFunc {
	hostport := net.JoinHostPort(host, strconv.Itoa(port))
	return func(w http.ResponseWriter, r *http.Request) {
		if scheme == "https" {
			if h, pt, ok := parseAuthority(r.Host, 443); !ok || h != host || pt != port {
				text(w, http.StatusMisdirectedRequest, "reet: this connection is for "+host+".")
				return
			}
			// An opened connection's requests each take a place: its tunnel's own counts only once.
			if !p.take() {
				refused(tooMany)
				text(w, http.StatusTooManyRequests, tooMany)
				return
			}
			defer p.release()
		}
		keys := p.Rules.Keys
		if scheme == "http" {
			keys = slices.Clone(keys)
			for i := range keys {
				keys[i].Routes = nil
			}
		}
		keys = p.resolve(r.Context(), keys)
		swapped, line := Swap(r, hostport, keys)
		if line != "" {
			refused(line)
			text(w, http.StatusForbidden, line)
			return
		}
		for _, k := range swapped {
			if k.Live != "" && k.Real == "" {
				refused(signedOut)
				text(w, http.StatusServiceUnavailable, signedOut)
				return
			}
		}
		s.addKeys(swapped)
		tr := tr
		if slices.ContainsFunc(swapped, func(k Key) bool { return k.Live != "" }) {
			tr = &liveRetry{p: p, base: tr, host: host, swapped: swapped}
		}
		(&httputil.ReverseProxy{
			Rewrite:   func(pr *httputil.ProxyRequest) { pr.Out.URL.Scheme, pr.Out.URL.Host = scheme, hostport },
			Transport: tr,
			ModifyResponse: func(resp *http.Response) error {
				Unswap(resp.Header, swapped)
				if resp.StatusCode != http.StatusSwitchingProtocols { // an upgrade's body must stay a ReadWriteCloser
					resp.Body = &unswapTrailer{ReadCloser: resp.Body, resp: resp, swapped: swapped}
				}
				return nil
			},
			ErrorLog: quiet.ErrorLog,
			// Never the transport's error: it can quote the request, real key and all.
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				line := "reet: " + host + " did not answer."
				var d dialError
				if errors.As(err, &d) {
					line = string(d)
				}
				text(w, http.StatusBadGateway, line)
			},
		}).ServeHTTP(&unswap1xx{ResponseWriter: w, swapped: swapped}, r)
	}
}

// unswap1xx puts the fakes back in an informational response's headers, which ReverseProxy writes as they come,
// never through ModifyResponse.
type unswap1xx struct {
	http.ResponseWriter
	swapped []Key
}

func (u *unswap1xx) WriteHeader(code int) {
	if code < 200 {
		Unswap(u.Header(), u.swapped)
	}
	u.ResponseWriter.WriteHeader(code)
}

func (u *unswap1xx) Unwrap() http.ResponseWriter { return u.ResponseWriter }

// unswapTrailer puts the fakes back in a response's trailers, which are filled in once its body is read.
type unswapTrailer struct {
	io.ReadCloser
	resp    *http.Response
	swapped []Key
}

func (u *unswapTrailer) Read(b []byte) (int, error) {
	n, err := u.ReadCloser.Read(b)
	if err == io.EOF {
		Unswap(u.resp.Trailer, u.swapped)
	}
	return n, err
}

// serveStream hands serve one end of a pipe whose other end carries the stream's bytes, and returns when either is
// done. A pipe rather than the stream itself, because net/http's server interrupts reads with a deadline.
// shortcut: the guest ending its side ends both (no half close); TLS clients do not half close.
func serveStream(w http.ResponseWriter, r *http.Request, serve func(net.Conn)) {
	c, s := net.Pipe()
	stop := context.AfterFunc(r.Context(), func() { c.Close() })
	defer stop()
	go func() { io.Copy(s, r.Body); s.Close() }()
	go serve(c)
	f := http.NewResponseController(w)
	buf := make([]byte, 32<<10)
	for {
		n, err := s.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil || f.Flush() != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	c.Close()
	s.Close()
}

// oneConn is a listener that yields one connection, so net/http can serve HTTP/1.1 on it.
type oneConn struct{ c net.Conn }

func (l *oneConn) Accept() (net.Conn, error) {
	c := l.c
	if c == nil {
		return nil, net.ErrClosed
	}
	l.c = nil
	return c, nil
}

func (l *oneConn) Close() error   { return nil }
func (l *oneConn) Addr() net.Addr { return &net.UnixAddr{Name: "reet.1", Net: "unix"} }

// leaf returns host's certificate, signed by the newest authority in date and reused until an hour before it ends.
func (p *Proxy) leaf(host string) (*tls.Certificate, error) {
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.leaves[host]; c != nil && c.Leaf.NotAfter.Sub(now) > time.Hour {
		return c, nil
	}
	var ca *CA
	for i := range p.CAs {
		if e := p.CAs[i].Expires(); e.After(now) && (ca == nil || e.After(ca.Expires())) {
			ca = &p.CAs[i]
		}
	}
	if ca == nil {
		return nil, errors.New("no certificate authority is in date")
	}
	c, err := ca.Leaf(host, now)
	if err != nil {
		return nil, err
	}
	if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
		return nil, err
	}
	if p.leaves == nil {
		p.leaves = map[string]*tls.Certificate{}
	}
	if _, ok := p.leaves[host]; !ok && len(p.leaves) >= maxLeaves {
		// A wildcard route lets a guest name hosts without end: one goes, whichever, so the cache stays bounded.
		for h := range p.leaves {
			delete(p.leaves, h)
			break
		}
	}
	p.leaves[host] = c
	return c, nil
}
