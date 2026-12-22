package vmegress

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// lines waits for n log lines, which an opened or spliced stream writes when it ends.
func (l *logBuf) lines(t *testing.T, n int) []map[string]any {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		l.mu.Lock()
		raw := l.b.String()
		l.mu.Unlock()
		if got := strings.Count(raw, "\n"); got >= n || time.Now().After(end) {
			var out []map[string]any
			for _, s := range strings.Split(strings.TrimSpace(raw), "\n") {
				if s == "" {
					continue
				}
				var m map[string]any
				if err := json.Unmarshal([]byte(s), &m); err != nil {
					t.Fatalf("log line %q: %v", s, err)
				}
				out = append(out, m)
			}
			if len(out) != n {
				t.Fatalf("log has %d lines, want %d:\n%s", len(out), n, raw)
			}
			return out
		}
	}
}

func checkLine(t *testing.T, m map[string]any, host string, port int, verdict string, keys []string, refusal string) {
	t.Helper()
	if len(m) != 6 {
		t.Errorf("log line has fields %v", m)
	}
	if at, _ := m["at"].(string); !strings.HasSuffix(at, "Z") {
		t.Errorf("at = %v, want RFC 3339 UTC", m["at"])
	} else if _, err := time.Parse(time.RFC3339, at); err != nil {
		t.Errorf("at: %v", err)
	}
	gotKeys, ok := m["keys"].([]any)
	if !ok {
		t.Errorf("keys = %#v, want an array", m["keys"])
	}
	var names []string
	for _, k := range gotKeys {
		names = append(names, k.(string))
	}
	if m["host"] != host || m["port"] != float64(port) || m["verdict"] != verdict || m["refusal"] != refusal ||
		strings.Join(names, ",") != strings.Join(keys, ",") {
		t.Errorf("log line %v, want %s:%d %s %v %q", m, host, port, verdict, keys, refusal)
	}
}

// dialTo stands in for the host's dialler: it records where the proxy asked to go and dials addr instead.
type dialTo struct {
	addr string
	mu   sync.Mutex
	asks []string
}

func (d *dialTo) Dial(ctx context.Context, host string, port int) (net.Conn, string) {
	d.mu.Lock()
	d.asks = append(d.asks, net.JoinHostPort(host, strconv.Itoa(port)))
	d.mu.Unlock()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return nil, "reet: " + host + " did not answer."
	}
	return c, ""
}

// guest starts p on one end of a pipe and returns an HTTP/2 client on the other, as the guest bridge has.
func guest(t *testing.T, p *Proxy) *http2.ClientConn {
	t.Helper()
	g, h := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.ServeConn(ctx, h); close(done) }()
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(g)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close(); cancel(); <-done })
	return cc
}

// tunnel is the guest's end of a CONNECT stream.
type tunnel struct {
	r io.ReadCloser
	w *io.PipeWriter
}

func (c *tunnel) Read(b []byte) (int, error)       { return c.r.Read(b) }
func (c *tunnel) Write(b []byte) (int, error)      { return c.w.Write(b) }
func (c *tunnel) Close() error                     { c.w.Close(); return c.r.Close() }
func (c *tunnel) LocalAddr() net.Addr              { return &net.UnixAddr{Name: "guest"} }
func (c *tunnel) RemoteAddr() net.Addr             { return &net.UnixAddr{Name: "host"} }
func (c *tunnel) SetDeadline(time.Time) error      { return nil }
func (c *tunnel) SetReadDeadline(time.Time) error  { return nil }
func (c *tunnel) SetWriteDeadline(time.Time) error { return nil }

func connect(t *testing.T, cc *http2.ClientConn, authority string) (*http.Response, *tunnel) {
	t.Helper()
	pr, pw := io.Pipe()
	req := &http.Request{Method: http.MethodConnect, Host: authority, URL: &url.URL{Host: authority}, Header: http.Header{}, Body: pr}
	resp, err := cc.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp, &tunnel{r: resp.Body, w: pw}
}

func echoServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return l.Addr().String()
}

func TestAConnectToAnAllowedHostIsSplicedUnread(t *testing.T) {
	log := &logBuf{}
	d := &dialTo{addr: echoServer(t)}
	p := &Proxy{Rules: Rules{Allow: []string{"example.org"}}, Dial: d.Dial, Log: log}
	resp, tun := connect(t, guest(t, p), "Example.ORG:443")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if _, err := tun.Write([]byte("hello, unread")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len("hello, unread"))
	if _, err := io.ReadFull(tun, got); err != nil || string(got) != "hello, unread" {
		t.Fatalf("read %q, %v", got, err)
	}
	tun.Close()
	checkLine(t, log.lines(t, 1)[0], "example.org", 443, "splice", nil, "")
	if strings.Join(d.asks, " ") != "example.org:443" {
		t.Errorf("dialled %v", d.asks)
	}
}

// An upload to a server that stops reading waits alone: everything else in the VM shares its one channel.
func TestAStuckUploadDoesNotHoldUpOtherHosts(t *testing.T) {
	stuck, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stuck.Close() })
	echo := echoServer(t)
	p := &Proxy{Rules: Rules{Allow: []string{"stuck.example", "echo.example"}}, Log: &logBuf{},
		Dial: func(ctx context.Context, host string, port int) (net.Conn, string) {
			to := echo
			if host == "stuck.example" {
				to = stuck.Addr().String()
			}
			return (&dialTo{addr: to}).Dial(ctx, host, port)
		}}
	cc := guest(t, p)
	_, up := connect(t, cc, "stuck.example:443")
	var sent atomic.Int64
	go func() {
		for b := make([]byte, 64<<10); ; {
			n, err := up.Write(b)
			sent.Add(int64(n))
			if err != nil {
				return
			}
		}
	}()
	for last := int64(-1); last < 1<<20 || last != sent.Load(); time.Sleep(200 * time.Millisecond) {
		last = sent.Load() // until nothing more goes
	}
	_, tun := connect(t, cc, "echo.example:443")
	answered := make(chan error, 1)
	go func() {
		if _, err := tun.Write([]byte("hello")); err != nil {
			answered <- err
			return
		}
		_, err := io.ReadFull(tun, make([]byte, 5))
		answered <- err
	}()
	select {
	case err := <-answered:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("another host waited on the stuck upload")
	}
}

func TestARefusedConnectGets403WithTheLine(t *testing.T) {
	log := &logBuf{}
	d := &dialTo{addr: echoServer(t)}
	p := &Proxy{Dial: d.Dial, Log: log}
	resp, tun := connect(t, guest(t, p), "pypi.example.org:443")
	defer tun.Close()
	body, _ := io.ReadAll(resp.Body)
	line := "reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet."
	if resp.StatusCode != 403 || string(body) != line+"\n" || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("status %d body %q type %q", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}
	checkLine(t, log.lines(t, 1)[0], "pypi.example.org", 443, "refuse", nil, line)
	if len(d.asks) != 0 {
		t.Errorf("dialled %v", d.asks)
	}
}

func TestAConnectWithoutAPortIsRefused(t *testing.T) {
	p := &Proxy{Rules: Rules{Allow: []string{"*"}}, Dial: (&dialTo{addr: echoServer(t)}).Dial}
	resp, tun := connect(t, guest(t, p), "example.org")
	defer tun.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestADialRefusalIsShownWithItsLine(t *testing.T) {
	log := &logBuf{}
	line := "reet: inside.example resolves to 10.0.0.1, an address of the host or its network."
	p := &Proxy{Rules: Rules{Allow: []string{"inside.example"}}, Log: log,
		Dial: func(context.Context, string, int) (net.Conn, string) { return nil, line }}
	resp, tun := connect(t, guest(t, p), "inside.example:443")
	defer tun.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 502 || string(body) != line+"\n" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
	checkLine(t, log.lines(t, 1)[0], "inside.example", 443, "splice", nil, line)
}

// keyed is a proxy with GH_TOKEN routed to api.github.com, whose upstream is srv.
func keyed(t *testing.T, srv *httptest.Server, log io.Writer) (*Proxy, Key, *x509.CertPool) {
	t.Helper()
	now := time.Now()
	ca, err := NewCA(now)
	if err != nil {
		t.Fatal(err)
	}
	k := Key{Name: "GH_TOKEN", Real: "gho_REALREALREALREALREALREALREAL1234", Fake: "gho_FAKEFAKEFAKEFAKEFAKEFAKEFAKE5678",
		Routes: []Route{{Host: "api.github.com"}}}
	up := x509.NewCertPool()
	up.AddCert(srv.Certificate())
	p := &Proxy{
		Rules:    Rules{Keys: []Key{k}},
		CAs:      []CA{ca},
		Dial:     (&dialTo{addr: srv.Listener.Addr().String()}).Dial,
		Upstream: &tls.Config{RootCAs: up, ServerName: "example.com"},
		Log:      log,
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(Anchors(p.CAs, now)) {
		t.Fatal("no anchors")
	}
	return p, k, roots
}

func TestARequestToAHostWithAKeyIsOpenedAndSwapped(t *testing.T) {
	for _, proto := range []string{"h2", "http/1.1"} {
		t.Run(proto, func(t *testing.T) {
			var mu sync.Mutex
			var seen []string
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				seen = append(seen, r.Host+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
				mu.Unlock()
				w.Header().Set("X-Echo", r.Header.Get("Authorization"))
				w.Header().Set("Trailer", "X-Echo-Trailer")
				io.WriteString(w, "ok")
				w.Header().Set("X-Echo-Trailer", r.Header.Get("Authorization"))
			}))
			defer srv.Close()
			log := &logBuf{}
			p, k, roots := keyed(t, srv, log)
			resp, tun := connect(t, guest(t, p), "api.github.com:443")
			if resp.StatusCode != 200 {
				t.Fatalf("status %d", resp.StatusCode)
			}
			tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com", NextProtos: []string{proto}})
			if err := tc.Handshake(); err != nil {
				t.Fatal(err)
			}
			if got := tc.ConnectionState().NegotiatedProtocol; got != proto {
				t.Fatalf("negotiated %q", got)
			}
			roundTrip := func(req *http.Request) *http.Response {
				t.Helper()
				if proto == "h2" {
					icc, err := (&http2.Transport{}).NewClientConn(tc)
					if err != nil {
						t.Fatal(err)
					}
					resp, err := icc.RoundTrip(req)
					if err != nil {
						t.Fatal(err)
					}
					return resp
				}
				if err := req.Write(tc); err != nil {
					t.Fatal(err)
				}
				resp, err := http.ReadResponse(bufio.NewReader(tc), req)
				if err != nil {
					t.Fatal(err)
				}
				return resp
			}
			req, _ := http.NewRequest("GET", "https://api.github.com/user", nil)
			req.Header.Set("Authorization", "Bearer "+k.Fake)
			r := roundTrip(req)
			body, _ := io.ReadAll(r.Body)
			if r.StatusCode != 200 || string(body) != "ok" {
				t.Fatalf("status %d body %q", r.StatusCode, body)
			}
			if got := r.Header.Get("X-Echo"); got != "Bearer "+k.Fake {
				t.Errorf("response header %q, want the fake put back", got)
			}
			if got := r.Trailer.Get("X-Echo-Trailer"); got != "Bearer "+k.Fake {
				t.Errorf("response trailer %q, want the fake put back", got)
			}
			mu.Lock()
			if len(seen) != 1 || seen[0] != "api.github.com /user Bearer "+k.Real {
				t.Errorf("upstream saw %q", seen)
			}
			mu.Unlock()
			tc.Close()
			lines := log.lines(t, 1)
			checkLine(t, lines[0], "api.github.com", 443, "open", []string{"GH_TOKEN"}, "")
			if raw := log.b.String(); strings.Contains(raw, k.Real) || strings.Contains(raw, k.Fake) {
				t.Errorf("log holds a key value: %s", raw)
			}
		})
	}
}

func TestAnOpenedConnectionServesOnlyItsHost(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	log := &logBuf{}
	p, k, roots := keyed(t, srv, log)
	_, tun := connect(t, guest(t, p), "api.github.com:443")
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com"})
	br := bufio.NewReader(tc)
	send := func(target string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", target, nil)
		req.Header.Set("Authorization", "Bearer "+k.Fake)
		if err := req.Write(tc); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(br, req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if code, body := send("https://evil.example/x"); code != 421 || !strings.Contains(body, `"reet: this connection is for api.github.com."`) {
		t.Errorf("another host: %d %q", code, body)
	}
	p.Rules.Keys[0].Routes[0].Path = "/repos/"
	line := "reet: the key GH_TOKEN may be sent to api.github.com only under /repos/."
	if code, body := send("https://api.github.com/user/info/refs"); code != 403 || body != line+"\n" { // git shows text only
		t.Errorf("unrouted path: %d %q", code, body)
	}
	if code, body := send("https://api.github.com/user"); code != 403 || !strings.Contains(body, `"message":"`+line+`"`) {
		t.Errorf("unrouted path: %d %q", code, body)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("upstream got %d requests", n)
	}
	tc.Close()
	lines := log.lines(t, 2)
	checkLine(t, lines[0], "api.github.com", 443, "refuse", nil, line)
	checkLine(t, lines[1], "api.github.com", 443, "open", nil, "")
}

func TestNoRealValueReachesAnUpstreamThatWouldKeepIt(t *testing.T) {
	var seen atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.URL.RawQuery + " " + r.Header.Get("Content-Type") + " " + r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	p, k, roots := keyed(t, srv, &logBuf{})
	_, tun := connect(t, guest(t, p), "api.github.com:443")
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com"})
	defer tc.Close()
	req, _ := http.NewRequest("POST", "https://api.github.com/repos/o/r/releases/1/assets?name="+k.Fake+".txt&label="+k.Fake, nil)
	req.Header.Set("Authorization", "Bearer "+k.Fake)
	req.Header.Set("Content-Type", "text/"+k.Fake)
	if err := req.Write(tc); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tc), req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 403 || !strings.Contains(string(body), `"reet: the key GH_TOKEN may only be sent to api.github.com where a sign-in goes."`) {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
	if got, _ := seen.Load().(string); got != "" {
		t.Fatalf("upstream got %q", got)
	}
}

func TestAPlainRequestIsRebuiltFromItsAuthority(t *testing.T) {
	var seen atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.Method + " " + r.Host + " " + r.URL.String())
		io.WriteString(w, "archived")
	}))
	defer srv.Close()
	log := &logBuf{}
	d := &dialTo{addr: srv.Listener.Addr().String()}
	p := &Proxy{Rules: Rules{Allow: []string{"archive.example"}}, Dial: d.Dial, Log: log}
	cc := guest(t, p)
	req, _ := http.NewRequest("GET", "http://archive.example/x", nil)
	resp, err := cc.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "archived" || seen.Load() != "GET archive.example /x" {
		t.Fatalf("status %d body %q upstream saw %q", resp.StatusCode, body, seen.Load())
	}
	if strings.Join(d.asks, " ") != "archive.example:80" {
		t.Errorf("dialled %v", d.asks)
	}
	req, _ = http.NewRequest("GET", "http://elsewhere.example/y", nil)
	resp, err = cc.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	line := "reet: elsewhere.example is not allowed for this VM. It is waiting for you in reet."
	if resp.StatusCode != 403 || string(body) != line+"\n" {
		t.Errorf("refused: %d %q", resp.StatusCode, body)
	}
	lines := log.lines(t, 2)
	checkLine(t, lines[0], "archive.example", 80, "splice", nil, "")
	checkLine(t, lines[1], "elsewhere.example", 80, "refuse", nil, line)
}

func TestAPlainRequestNeverCarriesARealKey(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	k := Key{Name: "GH_TOKEN", Real: "gho_REALREALREALREALREALREALREAL1234", Fake: "gho_FAKEFAKEFAKEFAKEFAKEFAKEFAKE5678",
		Routes: []Route{{Host: "api.github.com"}, {Host: "api.github.com", Port: 80}}}
	d := &dialTo{addr: srv.Listener.Addr().String()}
	p := &Proxy{Rules: Rules{Allow: []string{"api.github.com"}, Keys: []Key{k}}, Dial: d.Dial}
	cc := guest(t, p)
	for _, target := range []string{"http://api.github.com:443/user", "http://api.github.com/user"} {
		req, _ := http.NewRequest("GET", target, nil)
		req.Header.Set("Authorization", "Bearer "+k.Fake)
		resp, err := cc.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		if line := "reet: the key GH_TOKEN is never sent over plain http. Use https."; resp.StatusCode != 403 || string(body) != line+"\n" {
			t.Errorf("%s: %d %q", target, resp.StatusCode, body)
		}
	}
	if len(d.asks) != 0 || hits.Load() != 0 {
		t.Errorf("dialled %v, upstream got %d requests", d.asks, hits.Load())
	}
}

func TestAWebSocketUpgradeOnAKeyedHostIsSwappedAtTheHandshake(t *testing.T) {
	var auth atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		c, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		rw.Flush()
		io.Copy(c, rw)
	}))
	defer srv.Close()
	p, k, roots := keyed(t, srv, nil)
	_, tun := connect(t, guest(t, p), "api.github.com:443")
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com", NextProtos: []string{"http/1.1"}})
	defer tc.Close()
	req, _ := http.NewRequest("GET", "https://api.github.com/socket", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Authorization", "Bearer "+k.Fake)
	if err := req.Write(tc); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(tc)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 101 || auth.Load() != "Bearer "+k.Real {
		t.Fatalf("status %d, upstream saw %q", resp.StatusCode, auth.Load())
	}
	if _, err := tc.Write([]byte("frame")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(br, got); err != nil || string(got) != "frame" {
		t.Fatalf("read %q, %v", got, err)
	}
}

func TestLeafCertificatesAreCachedPerHost(t *testing.T) {
	now := time.Now()
	ca, _ := NewCA(now)
	p := &Proxy{CAs: []CA{ca}, Now: func() time.Time { return now }}
	a, err := p.leaf("api.github.com")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := p.leaf("api.github.com"); again != a {
		t.Error("a second stream to the same host got a new leaf")
	}
	if other, _ := p.leaf("github.com"); other == a {
		t.Error("another host got the same leaf")
	}
	now = now.Add(23*time.Hour + 30*time.Minute)
	if later, _ := p.leaf("api.github.com"); later == a {
		t.Error("a leaf within an hour of expiry was kept")
	}
}

func TestTheLeafCacheHoldsAFixedNumberOfHosts(t *testing.T) {
	ca, _ := NewCA(time.Now())
	p := &Proxy{CAs: []CA{ca}}
	// A wildcard route lets a guest name hosts without end; each must not cost the host memory for good.
	for i := range maxLeaves + 10 {
		if _, err := p.leaf(fmt.Sprintf("h%d.example.com", i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.leaves) > maxLeaves {
		t.Fatalf("%d leaves kept, want at most %d", len(p.leaves), maxLeaves)
	}
	if again, _ := p.leaf(fmt.Sprintf("h%d.example.com", maxLeaves+9)); again != p.leaves[fmt.Sprintf("h%d.example.com", maxLeaves+9)] {
		t.Error("the newest host's leaf was not kept")
	}
}

func TestTheNewestAuthoritySignsLeaves(t *testing.T) {
	now := time.Now()
	old, _ := NewCA(now.Add(-340 * 24 * time.Hour))
	young, _ := NewCA(now)
	p := &Proxy{CAs: []CA{old, young}}
	leaf, err := p.leaf("api.github.com")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(leaf.Leaf.RawIssuer, parseCert(t, young.CertPEM).RawSubject) ||
		leaf.Leaf.CheckSignatureFrom(parseCert(t, young.CertPEM)) != nil {
		t.Error("the leaf is not signed by the newer authority")
	}
}

func TestCancellingTheContextEndsTheConnection(t *testing.T) {
	g, h := net.Pipe()
	defer g.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { (&Proxy{}).ServeConn(ctx, h); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ServeConn still running after its context ended")
	}
}

// An informational response is passed to the guest before the final one, and must not carry a real value either.
func TestAnInformationalResponseCarriesNoRealValue(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", "</a>; rel=preload; x="+r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Del("Link")
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	p, k, roots := keyed(t, srv, &logBuf{})
	_, tun := connect(t, guest(t, p), "api.github.com:443")
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com", NextProtos: []string{"http/1.1"}})
	defer tc.Close()
	req, _ := http.NewRequest("GET", "https://api.github.com/user", nil)
	req.Header.Set("Authorization", "Bearer "+k.Fake)
	if err := req.Write(tc); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(tc)
	hints, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatal(err)
	}
	if hints.StatusCode != http.StatusEarlyHints || hints.Header.Get("Link") != "</a>; rel=preload; x=Bearer "+k.Fake {
		t.Fatalf("the 103 was %d with Link %q", hints.StatusCode, hints.Header.Get("Link"))
	}
	final, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(final.Body); final.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("then %d %q", final.StatusCode, body)
	}
}

// A hostile guest's requests are bounded in size and number, so it cannot run the proxy out of memory or hold
// thousands of requests open against a host with a key.
func TestAGuestsRequestsAreBounded(t *testing.T) {
	// The bridge waits for a free stream on the channel, so the channel must let through more than the VM's cap:
	// the one past the cap is then refused and logged, not left waiting.
	t.Run("the channel's streams", func(t *testing.T) {
		log := &logBuf{}
		p := &Proxy{Rules: Rules{Allow: []string{"example.org"}}, Dial: (&dialTo{addr: echoServer(t)}).Dial, Log: log}
		cc := guest(t, p)
		for i := range maxInFlight {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			pr, pw := io.Pipe()
			t.Cleanup(func() { pw.Close() })
			req := (&http.Request{Method: http.MethodConnect, Host: "example.org:443", URL: &url.URL{Host: "example.org:443"},
				Header: http.Header{}, Body: pr}).WithContext(ctx)
			resp, err := cc.RoundTrip(req)
			cancel()
			if err != nil || resp.StatusCode != 200 {
				t.Fatalf("tunnel %d: %v %v", i+1, resp, err)
			}
			t.Cleanup(func() { resp.Body.Close() })
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req := (&http.Request{Method: http.MethodConnect, Host: "example.org:443", URL: &url.URL{Host: "example.org:443"},
			Header: http.Header{}, Body: http.NoBody}).WithContext(ctx)
		resp, err := cc.RoundTrip(req)
		if err != nil {
			t.Fatalf("tunnel %d was left waiting: %v", maxInFlight+1, err)
		}
		body, _ := io.ReadAll(resp.Body)
		line := "reet: this VM has too many connections open at once."
		if resp.StatusCode != http.StatusTooManyRequests || string(body) != line+"\n" {
			t.Fatalf("tunnel %d: %d %q", maxInFlight+1, resp.StatusCode, body)
		}
		checkLine(t, log.lines(t, maxInFlight+1)[maxInFlight], "example.org", 443, "refuse", nil, line)
	})
	t.Run("request headers", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
		defer srv.Close()
		p, k, roots := keyed(t, srv, &logBuf{})
		_, tun := connect(t, guest(t, p), "api.github.com:443")
		tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com", NextProtos: []string{"http/1.1"}})
		defer tc.Close()
		req, _ := http.NewRequest("GET", "https://api.github.com/user", nil)
		req.Header.Set("Authorization", "Bearer "+k.Fake)
		req.Header.Set("X-Big", strings.Repeat("a", 100<<10))
		if err := req.Write(tc); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(tc), req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge || hits.Load() != 0 {
			t.Fatalf("status %d, upstream hit %d times", resp.StatusCode, hits.Load())
		}
	})
	t.Run("response headers", func(t *testing.T) {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Big", strings.Repeat("a", 2<<20))
		}))
		srv.Config.MaxHeaderBytes = 4 << 20
		srv.StartTLS()
		defer srv.Close()
		p, k, roots := keyed(t, srv, &logBuf{})
		_, tun := connect(t, guest(t, p), "api.github.com:443")
		tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.github.com", NextProtos: []string{"http/1.1"}})
		defer tc.Close()
		req, _ := http.NewRequest("GET", "https://api.github.com/user", nil)
		req.Header.Set("Authorization", "Bearer "+k.Fake)
		if err := req.Write(tc); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(tc), req)
		if err != nil {
			t.Fatal(err)
		}
		if body, _ := io.ReadAll(resp.Body); resp.StatusCode != 502 || !strings.Contains(string(body), `"reet: api.github.com did not answer."`) {
			t.Fatalf("status %d body %q", resp.StatusCode, body)
		}
	})
	t.Run("streams at once", func(t *testing.T) {
		log := &logBuf{}
		p := &Proxy{Rules: Rules{Allow: []string{"example.org"}}, Dial: (&dialTo{addr: echoServer(t)}).Dial, Log: log, inFlightCap: 1}
		cc := guest(t, p)
		resp, held := connect(t, cc, "example.org:443")
		if resp.StatusCode != 200 {
			t.Fatalf("the first: %d", resp.StatusCode)
		}
		line := "reet: this VM has too many connections open at once."
		resp, tun := connect(t, cc, "example.org:443")
		if resp.StatusCode != http.StatusTooManyRequests {
			tun.Close()
			t.Fatalf("one too many: %d", resp.StatusCode)
		}
		body, _ := io.ReadAll(resp.Body)
		tun.Close()
		if string(body) != line+"\n" {
			t.Fatalf("one too many: %d %q", resp.StatusCode, body)
		}
		checkLine(t, log.lines(t, 2)[1], "example.org", 443, "refuse", nil, line)
		held.Close()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			resp, tun = connect(t, cc, "example.org:443")
			tun.Close()
			if resp.StatusCode == 200 {
				break
			} else if time.Now().After(end) {
				t.Fatalf("once the first ended: %d", resp.StatusCode)
			}
		}
	})
}
