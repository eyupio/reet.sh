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

// startHost runs RunHost on a socket in a temporary directory, with tune applied to its proxy.
func startHost(t *testing.T, cfg Config, log io.Writer, tune func(*Proxy)) (socket string, stop func() error) {
	t.Helper()
	socket = filepath.Join(t.TempDir(), "egress.sock")
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runHost(ctx, socket, bytes.NewReader(raw), log, tune) }()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if c, err := net.Dial("unix", socket); err == nil {
			c.Close()
			break
		} else if time.Now().After(end) {
			t.Fatal(err)
		}
	}
	var once bool
	stop = func() error {
		if !once {
			once = true
			cancel()
		}
		return <-done
	}
	t.Cleanup(func() { cancel() })
	return socket, stop
}

func guestOn(t *testing.T, socket string) *http2.ClientConn {
	t.Helper()
	c, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close() })
	return cc
}

func TestTheEgressProcessServesEachConnectionAfresh(t *testing.T) {
	echo := echoServer(t)
	socket, stop := startHost(t, Config{Rules: Rules{Allow: []string{"echo.test"}}}, io.Discard,
		func(p *Proxy) { p.Dial = (&dialTo{addr: echo}).Dial })
	if fi, err := os.Stat(socket); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket %v %v, want mode 0600", fi, err)
	}
	for i := 0; i < 2; i++ {
		cc := guestOn(t, socket)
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
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Errorf("the socket file is left behind: %v", err)
	}
}

func TestTheEgressProcessReplacesAStaleSocketFile(t *testing.T) {
	dir := t.TempDir()
	socket := filepath.Join(dir, "egress.sock")
	os.WriteFile(socket, []byte("old"), 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunHost(ctx, socket, strings.NewReader(`{}`), io.Discard) }()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if c, err := net.Dial("unix", socket); err == nil {
			c.Close()
			break
		} else if time.Now().After(end) {
			t.Fatal(err)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAnUnreadableConfigIsReportedWithoutQuotingIt(t *testing.T) {
	secret := "gho_NEVERQUOTEDNEVERQUOTEDNEVERQUOTED99"
	err := RunHost(context.Background(), filepath.Join(t.TempDir(), "s"), strings.NewReader(`{"Rules": `+secret), io.Discard)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("error %v", err)
	}
	err = RunHost(context.Background(), filepath.Join(t.TempDir(), "s"), strings.NewReader(`{"Listed":["not-an-address"]}`), io.Discard)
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
		{Name: "GH_TOKEN", Real: realGH, Fake: fakeGH, Routes: []Route{{Host: "api.github.com", Path: "/repos/"}}},
		{Name: "ANTHROPIC_API_KEY", Real: realAnt, Fake: fakeAnt, Routes: []Route{{Host: "api.anthropic.com"}}},
	}}}
	log := &logBuf{}
	socket, stop := startHost(t, cfg, log, func(p *Proxy) {
		p.Dial = (&dialTo{addr: srv.Listener.Addr().String()}).Dial
		p.Upstream = &tls.Config{RootCAs: up, ServerName: "example.com"}
	})
	cc := guestOn(t, socket)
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
	if !strings.Contains(received.String(), "not routed") || !strings.Contains(received.String(), "not allowed") {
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
