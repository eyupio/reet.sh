package vmegress

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

// startHost listens on a socket in a temporary directory, as QEMU does, and runs RunHost against it with tune applied
// to its proxy.
func startHost(t *testing.T, cfg Config, log io.Writer, tune func(*Proxy)) (l net.Listener, stop func() error) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "egress.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runHost(ctx, socket, bytes.NewReader(raw), log, Keys{}, tune) }()
	var once bool
	stop = func() error {
		if !once {
			once = true
			cancel()
		}
		return <-done
	}
	t.Cleanup(func() { cancel() })
	return l, stop
}

// guestOn waits for the egress process to dial the listener, and is the guest's end of that connection.
func guestOn(t *testing.T, l net.Listener) *http2.ClientConn {
	t.Helper()
	l.(*net.UnixListener).SetDeadline(time.Now().Add(5 * time.Second))
	c, err := l.Accept()
	if err != nil {
		t.Fatalf("the egress process did not dial: %v", err)
	}
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close() })
	return cc
}

func TestTheEgressProcessDialsAgainAndServesEachConnectionAfresh(t *testing.T) {
	echo := echoServer(t)
	l, stop := startHost(t, Config{Rules: Rules{Allow: []string{"echo.test"}}}, io.Discard,
		func(p *Proxy) { p.Dial = (&dialTo{addr: echo}).Dial })
	for i := 0; i < 2; i++ {
		cc := guestOn(t, l) // the second is a dial made after QEMU's end closed the first
		resp, tun := connect(t, cc, "echo.test:80")
		if resp.StatusCode != 200 {
			t.Fatalf("connection %d: status %d", i, resp.StatusCode)
		}
		io.WriteString(tun, "hello")
		got := make([]byte, 5)
		if _, err := io.ReadFull(tun, got); err != nil || string(got) != "hello" {
			t.Fatalf("connection %d: %q %v", i, got, err)
		}
		tun.Close()
		cc.Close()
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.Addr().String()); err != nil {
		t.Errorf("the egress process removed QEMU's socket: %v", err)
	}
}

func TestTheEgressProcessDialsUntilTheSocketIsThere(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "egress.sock")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunHost(ctx, socket, strings.NewReader(`{}`), io.Discard, Keys{}) }()
	time.Sleep(300 * time.Millisecond) // QEMU has not made its socket yet
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	guestOn(t, l)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// QEMU keeps its socket listening while the VM runs, so once it has been reached, a socket gone or refusing means QEMU
// has gone, and the proxy, which holds the real keys, ends with it.
func TestTheEgressProcessEndsOnceQEMUHasGone(t *testing.T) {
	for name, unlink := range map[string]bool{"socket removed": true, "socket left behind": false} {
		t.Run(name, func(t *testing.T) {
			socket := filepath.Join(t.TempDir(), "egress.sock")
			l, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			l.(*net.UnixListener).SetUnlinkOnClose(unlink)
			done := make(chan error, 1)
			go func() { done <- RunHost(t.Context(), socket, strings.NewReader(`{}`), io.Discard, Keys{}) }()
			cc := guestOn(t, l)
			l.Close()
			cc.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the egress process outlived QEMU")
			}
		})
	}
}

// A controller on this host is reached through the proxy's own dialler; a relay on the host's network is not, and the
// log says so.
func TestTheEgressProcessReachesAControllerOnThisHost(t *testing.T) {
	echo := echoServer(t)
	log := &logBuf{}
	l, stop := startHost(t, Config{Controller: echo, Rules: Rules{Splice: []string{echo, "10.255.255.1:443"}}}, log, nil)
	cc := guestOn(t, l)
	resp, tun := connect(t, cc, echo)
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d %q", resp.StatusCode, b)
	}
	io.WriteString(tun, "hello")
	got := make([]byte, 5)
	if _, err := io.ReadFull(tun, got); err != nil || string(got) != "hello" {
		t.Fatalf("%q %v", got, err)
	}
	tun.Close()
	if resp, _ := connect(t, cc, "10.255.255.1:443"); resp.StatusCode != 403 {
		t.Fatalf("a relay on the host's network: status %d", resp.StatusCode)
	}
	cc.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	lines := log.lines(t, 3)
	checkLine(t, lines[0], "10.255.255.1", 443, "refuse", nil, "reet: the relay 10.255.255.1 is not used: it resolves to 10.255.255.1, an address of the host or its network.")
}

func TestAnUnreadableConfigIsReportedWithoutQuotingIt(t *testing.T) {
	secret := "gho_NEVERQUOTEDNEVERQUOTEDNEVERQUOTED99"
	err := RunHost(context.Background(), filepath.Join(t.TempDir(), "s"), strings.NewReader(`{"Rules": `+secret), io.Discard, Keys{})
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("error %v", err)
	}
	err = RunHost(context.Background(), filepath.Join(t.TempDir(), "s"), strings.NewReader(`{"Listed":["not-an-address"]}`), io.Discard, Keys{})
	if err == nil || !strings.Contains(err.Error(), "not-an-address") {
		t.Errorf("error %v, want the bad entry named", err)
	}
}

func TestNoRealValueReachesTheLogOrAnError(t *testing.T) {
	const realGH = "gho_Zq8Lm3Vx9TnR2bYc7HsKd4WpJf6GaE1u0Ni5OtB"
	const fakeGH = "gho_Qa1Ws2Ed3Rf4Tg5Yh6Uj7Ik8Ol9Pz0XcVbNmLkJ"
	const realAnt = "sk-ant-Hy7Tr5Ew3Qa1Zx9Cv8Bn6Mk4Jl2Pd0Of-secretTAIL"
	const fakeAnt = "sk-ant-Nb1Vc2Xz3Lk4Jh5Gf6Ds7Aq8We9Rt0Yu-faketail42"
	var upstreamURLs []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamURLs = append(upstreamURLs, r.URL.String())
		if r.URL.Path == "/fail" {
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
			return
		}
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	up := x509.NewCertPool()
	up.AddCert(srv.Certificate())
	ca, err := NewCA(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(Anchors([]CA{ca}, time.Now()))
	cfg := Config{CAs: []CA{ca}, Rules: Rules{Keys: []Key{
		{Name: "GH_TOKEN", Real: realGH, Fake: fakeGH, Routes: []Route{{Host: "api.github.com", Path: "/repos/", Query: []string{"t"}}}},
		{Name: "ANTHROPIC_API_KEY", Real: realAnt, Fake: fakeAnt, Routes: []Route{{Host: "api.anthropic.com", Query: []string{"k"}}}},
	}}}
	log := &logBuf{}
	l, stop := startHost(t, cfg, log, func(p *Proxy) {
		p.Dial = (&dialTo{addr: srv.Listener.Addr().String()}).Dial
		p.Upstream = &tls.Config{RootCAs: up, ServerName: "example.com"}
	})
	cc := guestOn(t, l)
	var received strings.Builder
	var errs []error
	send := func(host, key, target string) {
		resp, tun := connect(t, cc, host+":443")
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(resp.Body)
			received.Write(b)
			return
		}
		tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: host})
		req, _ := http.NewRequest("GET", target, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		if err := req.Write(tc); err != nil {
			errs = append(errs, err)
			return
		}
		r, err := http.ReadResponse(bufio.NewReader(tc), req)
		if err != nil {
			errs = append(errs, err)
			return
		}
		b, _ := io.ReadAll(r.Body)
		received.Write(b)
		for k, v := range r.Header {
			received.WriteString(k + strings.Join(v, ","))
		}
		tc.Close()
	}
	send("api.anthropic.com", fakeAnt, "https://api.anthropic.com/v1?k="+fakeAnt) // swapped
	send("api.github.com", fakeGH, "https://api.github.com/user")                 // refused key route
	send("evil.example", fakeGH, "https://evil.example/")                         // refused host
	send("api.github.com", fakeGH, "https://api.github.com/repos/fail?t="+fakeGH) // upstream fails
	if err := stop(); err != nil {
		errs = append(errs, err)
	}
	if len(upstreamURLs) == 0 || !strings.Contains(strings.Join(upstreamURLs, " "), realAnt) {
		t.Fatalf("the swap did not happen upstream: %v", upstreamURLs)
	}
	log.lines(t, 5)
	haystack := log.b.String() + received.String()
	for _, e := range errs {
		haystack += e.Error()
	}
	for _, real := range []string{realGH, realAnt, realGH[:20], realAnt[:30]} {
		if strings.Contains(haystack, real) {
			t.Errorf("a real value reached the log, an error or the guest: %q", real)
		}
	}
	if !strings.Contains(received.String(), "only under /repos/") || !strings.Contains(received.String(), "not allowed") {
		t.Errorf("the guest was not told why: %q", received.String())
	}
}

func TestTheLogStaysUnderItsCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "egress.log")
	l, err := OpenLog(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	line := strings.Repeat("x", 99) + "\n"
	for i := 0; i < 30000; i++ {
		if _, err := l.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
		if i%1000 == 0 {
			if fi, _ := os.Stat(path); fi.Size() > 1<<20 {
				t.Fatalf("size %d after %d writes", fi.Size(), i)
			}
		}
	}
	b, _ := os.ReadFile(path)
	if len(b) > 1<<20 || len(b) < 1<<19 {
		t.Errorf("size %d, want between 512 KiB and 1 MiB", len(b))
	}
	if string(b[len(b)-100:]) != line || len(b)%100 != 0 {
		t.Errorf("the file does not hold whole lines, newest last")
	}
}
