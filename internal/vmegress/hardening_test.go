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
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// inner opens host through p, and gives a function that sends a raw request on the connection.
func inner(t *testing.T, p *Proxy, roots *x509.CertPool, host string) (net.Conn, func(string) (*http.Response, string)) {
	resp, tun := connect(t, guest(t, p), host+":443")
	if resp.StatusCode != 200 {
		t.Fatalf("connect %d", resp.StatusCode)
	}
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: host, NextProtos: []string{"http/1.1"}})
	br := bufio.NewReader(tc)
	return tc, func(raw string) (*http.Response, string) {
		io.WriteString(tc, raw)
		r, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		return r, string(b)
	}
}

func TestARequestReachesTheServiceAsTheGuestWroteIt(t *testing.T) {
	var query, encoding string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, encoding = r.URL.RawQuery, r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Length", "5")
		io.WriteString(w, "hello")
	}))
	defer srv.Close()
	p, _, roots := keyed(t, srv, io.Discard)
	_, do := inner(t, p, roots, "api.github.com")
	r, _ := do("GET /x?a=1;b=2&sig=50%&z=1 HTTP/1.1\r\nHost: api.github.com\r\n\r\n")
	if query != "a=1;b=2&sig=50%&z=1" || encoding != "" || r.ContentLength != 5 {
		t.Fatalf("query %q, accept-encoding %q, length %d", query, encoding, r.ContentLength)
	}
}

func TestADroppedTunnelLeavesNothingBehind(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept() // never read
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	p := &Proxy{Rules: Rules{Allow: []string{"example.org"}}, Dial: (&dialTo{addr: l.Addr().String()}).Dial, Log: io.Discard}
	cc := guest(t, p)
	base := runtime.NumGoroutine()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			_, tun := connect(t, cc, "example.org:443")
			done := make(chan struct{})
			go func() {
				b := make([]byte, 64<<10)
				for {
					if _, err := tun.Write(b); err != nil {
						break
					}
				}
				close(done)
			}()
			time.Sleep(300 * time.Millisecond) // the upstream's buffers are full
			tun.r.Close()
			tun.w.CloseWithError(io.ErrClosedPipe)
			<-done
		})
	}
	wg.Wait()
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > base+3; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d goroutines, was %d", runtime.NumGoroutine(), base)
		}
	}
}

// The upstream answers one request, then ends the connection without having taken the next one.
func TestARequestTheServiceNeverTookIsSentAgain(t *testing.T) {
	for _, body := range []string{"", "{}"} {
		srv := httptest.NewUnstartedServer(nil)
		srv.StartTLS()
		cert := srv.TLS.Certificates[0]
		x := srv.Certificate()
		srv.Close()
		l, _ := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"h2"}})
		var conns, answered atomic.Int32
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				first := conns.Add(1) == 1
				go func() {
					io.ReadFull(c, make([]byte, len(http2.ClientPreface)))
					fr := http2.NewFramer(c, c)
					fr.WriteSettings()
					reply := func(id uint32) {
						var hb bytes.Buffer
						hpack.NewEncoder(&hb).WriteField(hpack.HeaderField{Name: ":status", Value: "200"})
						fr.WriteHeaders(http2.HeadersFrameParam{StreamID: id, BlockFragment: hb.Bytes(), EndHeaders: true, EndStream: true})
						answered.Add(1)
					}
					n := 0
					for {
						f, err := fr.ReadFrame()
						if err != nil {
							return
						}
						switch f := f.(type) {
						case *http2.SettingsFrame:
							if !f.IsAck() {
								fr.WriteSettingsAck()
							}
						case *http2.PingFrame:
							if !f.IsAck() {
								fr.WritePing(true, f.Data)
							}
						case *http2.HeadersFrame:
							if f.StreamEnded() {
								n++
								if n == 2 && first {
									fr.WriteGoAway(1, http2.ErrCodeNo, nil)
								} else {
									reply(f.StreamID)
								}
							}
						case *http2.DataFrame:
							if f.StreamEnded() {
								n++
								if n == 2 && first {
									fr.WriteGoAway(1, http2.ErrCodeNo, nil)
								} else {
									reply(f.StreamID)
								}
							}
						}
					}
				}()
			}
		}()
		p, k, _ := keyed(t, srvLike(t), io.Discard)
		up := x509.NewCertPool()
		up.AddCert(x)
		p.Upstream = &tls.Config{RootCAs: up, ServerName: "example.com"}
		p.Dial = (&dialTo{addr: l.Addr().String()}).Dial
		roots := x509.NewCertPool()
		roots.AppendCertsFromPEM(Anchors(p.CAs, time.Now()))
		_, do := inner(t, p, roots, "api.github.com")
		req := fmt.Sprintf("POST /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: token %s\r\nContent-Length: %d\r\n\r\n%s", k.Fake, len(body), body)
		do(req)
		b, line := do(req)
		if b.StatusCode != 200 || conns.Load() != 2 {
			t.Errorf("body %q: %d %q on %d connections", body, b.StatusCode, line, conns.Load())
		}
		l.Close()
	}
}

func srvLike(t *testing.T) *httptest.Server {
	s := httptest.NewTLSServer(http.HandlerFunc(ok))
	t.Cleanup(s.Close)
	return s
}

// mute is a connection whose other end is gone, though nothing has said so.
type mute struct {
	net.Conn
	dead *atomic.Bool
}

func (m mute) Write(b []byte) (int, error) {
	if m.dead.Load() {
		return len(b), nil
	}
	return m.Conn.Write(b)
}

func TestAnUpstreamThatWentSilentIsDialledAgain(t *testing.T) {
	old := upstreamPing
	upstreamPing = 100 * time.Millisecond
	t.Cleanup(func() { upstreamPing = old })
	srv := httptest.NewUnstartedServer(http.HandlerFunc(ok))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	p, _, roots := keyed(t, srv, io.Discard)
	var dead atomic.Bool
	var dials atomic.Int32
	p.Dial = func(context.Context, string, int) (net.Conn, string) {
		c, _ := net.Dial("tcp", srv.Listener.Addr().String())
		if dials.Add(1) == 1 {
			return mute{c, &dead}, ""
		}
		return c, ""
	}
	_, do := inner(t, p, roots, "api.github.com")
	do("GET /x HTTP/1.1\r\nHost: api.github.com\r\n\r\n")
	dead.Store(true)
	answered := make(chan struct{})
	go func() { do("GET /x HTTP/1.1\r\nHost: api.github.com\r\n\r\n"); close(answered) }()
	select {
	case <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("the request still waits on a dead connection")
	}
}

func TestOneAddressThatGoesNowhereDoesNotHoldUpTheNext(t *testing.T) {
	good, _ := net.Listen("tcp", "127.0.0.1:0")
	defer good.Close()
	port := good.Addr().(*net.TCPAddr).Port
	fd, _ := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Port: port, Addr: [4]byte{127, 0, 0, 2}}); err != nil {
		t.Skip("this system has no second loopback address")
	}
	syscall.Listen(fd, 0)
	for range 3 { // its queue is full, so a further connection is never answered
		go net.DialTimeout("tcp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.2"), uint16(port)).String(), 20*time.Second)
	}
	time.Sleep(300 * time.Millisecond)
	d := Dialer{Listed: []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.2")},
		Resolve: resolvesTo("127.0.0.2", "127.0.0.2", "127.0.0.1")}
	start := time.Now()
	c, line := d.Dial(context.Background(), "x.example", port)
	if c == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("%v %q after %s", c, line, time.Since(start))
	}
	c.Close()
}

func TestAPathRouteStopsAtItsOwnPath(t *testing.T) {
	k := Key{Name: "GH_TOKEN", Real: "ghp_REALREALREALREAL", Fake: "ghp_FAKEFAKEFAKEFAKE",
		Routes: []Route{{Host: "api.github.com", Path: "/repos/me/app"}}}
	for path, want := range map[string]bool{
		"/repos/me/app": true, "/repos/me/app/pulls": true, "/repos/me/app.git/info/refs": true, "/repos/me/app/a%20b": true, "/repos/me/app/caf%C3%A9.md": true,
		"/repos/me/app-secret/x": false, "/repos/me/app.github/x": false, "/repos/me/app/..;/x": false,
		"/repos/me/app/%252e%252e/x": false, "/repos/me/app/..%00/x": false, "/repos/me/app/.../x": false,
		"/repos/me/app/%c0%ae%c0%ae/x": false, "/repos/me/app/%EF%BC%8E%EF%BC%8E/x": false, "/repos/me/app/%20..%20/x": false,
	} {
		req := newReq("https://api.github.com" + path)
		req.Header.Set("Authorization", "token "+k.Fake)
		_, line := Swap(req, "api.github.com:443", []Key{k})
		if sent := strings.Contains(req.Header.Get("Authorization"), k.Real); sent != want {
			t.Errorf("%s: sent %v, want %v (%s)", path, sent, want, line)
		} else if !want && !strings.HasPrefix(line, "reet: the key GH_TOKEN may be sent to api.github.com only under /repos/me/app") {
			t.Errorf("%s: line %q", path, line)
		}
	}
}

// A key in the query is there escaped, and the new value takes its place there too.
func TestAKeySetAgainWhileAQueryCarriesIt(t *testing.T) {
	var sent []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, r.URL.Query().Get("key")+" "+r.URL.Query().Get("q"))
		w.Header().Set("X-Echo", r.URL.Query().Get("key"))
		if r.URL.Query().Get("key") != "new+REAL/VALUE==" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	p, k, roots := keyed(t, srv, io.Discard)
	k.Real, k.Routes = "old+REAL/VALUE==", []Route{{Host: "api.github.com", Query: []string{"key"}}}
	p.Rules.Keys = []Key{k}
	p.Fresh = func(_ Key, refused string) string {
		if refused == "" {
			return ""
		}
		return "new+REAL/VALUE=="
	}
	_, do := inner(t, p, roots, "api.github.com")
	r, _ := do("GET /x?q=a%20b&key=" + k.Fake + " HTTP/1.1\r\nHost: api.github.com\r\n\r\n")
	if r.StatusCode != 200 || !slices.Equal(sent, []string{"old+REAL/VALUE== a b", "new+REAL/VALUE== a b"}) {
		t.Fatalf("%d, sent %q", r.StatusCode, sent)
	}
	if got := r.Header.Get("X-Echo"); got != k.Fake {
		t.Fatalf("the guest was shown %q", got)
	}
}

func TestHostNamesOutsideTheRulesForInternationalOnesAreTaken(t *testing.T) {
	for _, h := range []string{"my_bucket.s3.amazonaws.com", "r3---sn-abc.googlevideo.com", "v2--site.netlify.app"} {
		if n, err := ParseHost(h, true); err != nil || n != h {
			t.Errorf("%s: %q %v", h, n, err)
		}
	}
	for _, h := range []string{"-a_b.example", "a_b..example", "xn--_.example", "a_b.example/x", strings.Repeat("a", 64) + "_.example"} {
		if n, err := ParseHost(h, true); err == nil {
			t.Errorf("%s was taken as %q", h, n)
		}
	}
}

func TestACertificateThatCannotBeVerifiedIsSaid(t *testing.T) {
	p, _, roots := keyed(t, srvLike(t), io.Discard)
	p.Upstream = nil
	_, do := inner(t, p, roots, "api.github.com")
	r, body := do("GET /x HTTP/1.1\r\nHost: api.github.com\r\n\r\n")
	var said struct {
		Message string
		Error   struct{ Message string }
	}
	if err := json.Unmarshal([]byte(body), &said); err != nil || r.StatusCode != http.StatusBadGateway ||
		!strings.Contains(said.Message, "the certificate of api.github.com could not be verified") || said.Error.Message != said.Message {
		t.Fatalf("%d %q", r.StatusCode, body)
	}
}

func TestAGuestCannotPushALineOutOfTheLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "egress.log")
	f, err := OpenLog(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p := &Proxy{Log: f, Dial: (&dialTo{}).Dial}
	p.log(p.newStream("sent-here.example", 443, Splice, "").line)
	cc := guest(t, p)
	for i := range 300 {
		_, tun := connect(t, cc, fmt.Sprint(i)+strings.Repeat("a", 60000)+":443")
		tun.Close()
	}
	b, _ := os.ReadFile(path)
	if !bytes.Contains(b, []byte("sent-here.example")) || len(b) > 200<<10 {
		t.Fatalf("the log is %d bytes, and has the line: %v", len(b), bytes.Contains(b, []byte("sent-here.example")))
	}
	now := time.Now().Add(2 * time.Minute)
	p.Now = func() time.Time { return now }
	p.log(p.newStream("next.example", 443, Refuse, "reet: no.").line)
	if b, _ = os.ReadFile(path); !bytes.Contains(b, []byte(`"times":`)) {
		t.Fatal("the lines left out are not counted")
	}
}

func TestAnOpenTunnelIsInTheLogWhileItIsOpen(t *testing.T) {
	log := &logBuf{}
	p := &Proxy{Rules: Rules{Allow: []string{"echo.test"}}, Dial: (&dialTo{addr: echoServer(t)}).Dial, Log: log}
	_, tun := connect(t, guest(t, p), "echo.test:443")
	checkLine(t, log.lines(t, 1)[0], "echo.test", 443, "splice", nil, "")
	tun.Close()
	time.Sleep(50 * time.Millisecond)
	log.lines(t, 1)
}

func TestTheBodiesKeptForOneVMAreBounded(t *testing.T) {
	p, k, roots := keyed(t, srvLike(t), io.Discard)
	p.held.Store(maxHeld)
	_, do := inner(t, p, roots, "api.github.com")
	if r, _ := do("POST /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: token " + k.Fake + "\r\nContent-Length: 2\r\n\r\n{}"); r.StatusCode != 200 {
		t.Fatalf("over the bound the request was not sent: %d", r.StatusCode)
	}
	time.Sleep(50 * time.Millisecond)
	if n := p.held.Load(); n != maxHeld {
		t.Fatalf("%d bytes are held, want what others hold, %d", n, maxHeld)
	}
}

// A key set again on the machine reaches a VM that is running: at once, and where only the service can say that the
// old one is dead, once it does. Until one is taken, the machine's status can tell which key is refused.
func TestAKeySetAgainOnTheMachineReachesARunningVM(t *testing.T) {
	takes := "gho_NEWNEWNEWNEWNEWNEWNEWNEWNEWNE1234"
	var bodies []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if r.Header.Get("Authorization") != "token "+takes {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	log := &logBuf{}
	p, k, roots := keyed(t, srv, log)
	p.KeysFile = filepath.Join(t.TempDir(), "refused.json")
	var now, whenRefused atomic.Value
	now.Store("")
	whenRefused.Store("")
	p.Fresh = func(k Key, refused string) string {
		if k.Name != "GH_TOKEN" {
			t.Errorf("asked for %s", k.Name)
		}
		if refused != "" {
			return whenRefused.Load().(string)
		}
		return now.Load().(string)
	}
	_, do := inner(t, p, roots, "api.github.com")
	send := func() int {
		r, _ := do("POST /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: token " + k.Fake + "\r\nContent-Length: 2\r\n\r\n{}")
		return r.StatusCode
	}
	if got := send(); got != 401 {
		t.Fatalf("the old key: %d", got)
	}
	send() // the same refusal again is one line
	var kept []RefusedKey
	b, _ := os.ReadFile(p.KeysFile)
	if json.Unmarshal(b, &kept) != nil || len(kept) != 1 || kept[0].Key != "GH_TOKEN" || kept[0].Host != "api.github.com" || kept[0].Status != 401 || bytes.Contains(b, []byte(k.Real)) {
		t.Fatalf("kept %s", b)
	}
	checkLine(t, log.lines(t, 2)[1], "api.github.com", 443, "open", []string{"GH_TOKEN"}, "reet: GH_TOKEN was refused by api.github.com (401).")
	whenRefused.Store(takes)
	if got := send(); got != 200 || bodies[len(bodies)-1] != "{}" {
		t.Fatalf("renewed on a refusal: %d %q", got, bodies)
	}
	if b, _ := os.ReadFile(p.KeysFile); string(b) != "null" && string(b) != "[]" {
		t.Fatalf("a key that works again is still kept as refused: %s", b)
	}
	now.Store(takes)
	n := len(bodies)
	if got := send(); got != 200 || len(bodies) != n+1 {
		t.Fatalf("set again: %d after %d requests", got, len(bodies)-n)
	}
}
