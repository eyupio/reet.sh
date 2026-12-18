package vmegress

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// channel stands in for the VM's serial port: each open is a fresh pipe that p serves, as the egress process serves
// each connection afresh.
func channel(t *testing.T, p *Proxy) (func() (net.Conn, error), *atomic.Int32) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	opens := &atomic.Int32{}
	return func() (net.Conn, error) {
		opens.Add(1)
		g, h := net.Pipe()
		wg.Go(func() { p.ServeConn(ctx, h) })
		return g, nil
	}, opens
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// startBridge runs a bridge on addr until the returned stop, which waits for it to return, and until it is listening.
func startBridge(t *testing.T, addr string, open func() (net.Conn, error)) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Bridge(ctx, addr, open) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			if err := <-done; err != nil {
				t.Errorf("Bridge returned %v", err)
			}
		})
	}
	t.Cleanup(stop)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if c, err := net.Dial("tcp", addr); err == nil {
			c.Close()
			return stop
		}
		if time.Now().After(end) {
			t.Fatal("the bridge is not listening")
		}
	}
}

func through(addr string, tlsConf *tls.Config) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:             http.ProxyURL(&url.URL{Scheme: "http", Host: addr}),
		TLSClientConfig:   tlsConf,
		DisableKeepAlives: true,
	}}
}

// plainUpstream is an http server reached as archive.example, through a proxy that allows it.
func plainUpstream(t *testing.T, h http.HandlerFunc) *Proxy {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Proxy{Rules: Rules{Allow: []string{"archive.example"}}, Dial: (&dialTo{addr: srv.Listener.Addr().String()}).Dial}
}

func TestCurlLikeConnectsCrossTheBridge(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "through "+r.URL.Path)
	}))
	defer srv.Close()
	p := &Proxy{Rules: Rules{Allow: []string{"example.com"}}, Dial: (&dialTo{addr: srv.Listener.Addr().String()}).Dial}
	open, _ := channel(t, p)
	addr := freeAddr(t)
	startBridge(t, addr, open)
	resp, err := through(addr, srv.Client().Transport.(*http.Transport).TLSClientConfig).Get("https://example.com/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "through /hello" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestAPlainRequestCrossesTheBridgeWithoutHopHeaders(t *testing.T) {
	var got http.Header
	var uri string
	p := plainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		got, uri = r.Header.Clone(), r.RequestURI
		w.Header().Set("X-Back", "yes")
		w.WriteHeader(http.StatusTeapot)
		io.WriteString(w, "plain")
	})
	open, _ := channel(t, p)
	addr := freeAddr(t)
	startBridge(t, addr, open)
	req, _ := http.NewRequest("GET", "http://archive.example/x?y=1", nil)
	req.Header.Set("Connection", "X-Hop")
	req.Header.Set("X-Hop", "1")
	req.Header.Set("Keep-Alive", "timeout=5")
	req.Header.Set("Proxy-Authorization", "Basic Zm9vOmJhcg==")
	req.Header.Set("X-Kept", "1")
	resp, err := through(addr, nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusTeapot || string(body) != "plain" || resp.Header.Get("X-Back") != "yes" {
		t.Fatalf("status %d body %q headers %v", resp.StatusCode, body, resp.Header)
	}
	if uri != "/x?y=1" || got.Get("X-Kept") != "1" {
		t.Errorf("upstream saw %q with %v", uri, got)
	}
	for _, h := range []string{"X-Hop", "Keep-Alive", "Proxy-Authorization", "Connection"} {
		if got.Get(h) != "" {
			t.Errorf("upstream saw %s: %q", h, got.Get(h))
		}
	}
}

func TestAnOriginFormRequestIsTurnedAway(t *testing.T) {
	open, _ := channel(t, &Proxy{})
	addr := freeAddr(t)
	startBridge(t, addr, open)
	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 400 || string(body) != "reet: this is the VM's proxy; send requests through it.\n" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestManyConnectionsShareOneChannel(t *testing.T) {
	p := plainUpstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path) })
	open, opens := channel(t, p)
	addr := freeAddr(t)
	startBridge(t, addr, open)
	c := through(addr, nil)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			resp, err := c.Get(fmt.Sprintf("http://archive.example/%d", i))
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != 200 || string(body) != fmt.Sprintf("/%d", i) {
				t.Errorf("request %d: status %d body %q", i, resp.StatusCode, body)
			}
		})
	}
	wg.Wait()
	if n := opens.Load(); n != 1 {
		t.Errorf("the channel was opened %d times, want 1", n)
	}
}

func TestARestartedBridgeIsTakenAgain(t *testing.T) {
	p := plainUpstream(t, func(w http.ResponseWriter, r *http.Request) {})
	open, _ := channel(t, p)
	addr := freeAddr(t)
	stop := startBridge(t, addr, open)
	if resp, err := through(addr, nil).Get("http://archive.example/"); err != nil || resp.StatusCode != 200 {
		t.Fatalf("before the restart: %v %v", resp, err)
	}
	stop()
	// The host drops the new bridge's first channel, as the old server did in the spike.
	var dropped atomic.Bool
	start := time.Now()
	startBridge(t, addr, func() (net.Conn, error) {
		if dropped.CompareAndSwap(false, true) {
			g, h := net.Pipe()
			h.Close()
			return g, nil
		}
		return open()
	})
	for {
		resp, err := through(addr, nil).Get("http://archive.example/")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
			t.Fatalf("status %d after the restart", resp.StatusCode)
		}
		if time.Since(start) > 5*time.Second {
			t.Fatalf("no 200 within 5 seconds: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !dropped.Load() {
		t.Error("the dropped channel was never opened")
	}
}

func TestARefusalReachesTheTool(t *testing.T) {
	open, _ := channel(t, &Proxy{Dial: (&dialTo{addr: echoServer(t)}).Dial})
	addr := freeAddr(t)
	startBridge(t, addr, open)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "CONNECT pypi.example.org:443 HTTP/1.1\r\nHost: pypi.example.org:443\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	line := "reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet.\n"
	if resp.StatusCode != 403 || string(body) != line || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("status %d body %q type %q", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}
}

func TestABrokenChannelIsOpenedAgain(t *testing.T) {
	p := plainUpstream(t, func(w http.ResponseWriter, r *http.Request) {})
	open, opens := channel(t, p)
	var mu sync.Mutex
	var last net.Conn
	addr := freeAddr(t)
	startBridge(t, addr, func() (net.Conn, error) {
		c, err := open()
		mu.Lock()
		last = c
		mu.Unlock()
		return c, err
	})
	if resp, err := through(addr, nil).Get("http://archive.example/"); err != nil || resp.StatusCode != 200 {
		t.Fatalf("before the break: %v %v", resp, err)
	}
	mu.Lock()
	last.Close()
	mu.Unlock()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		resp, err := through(addr, nil).Get("http://archive.example/")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(end) {
			t.Fatalf("no 200 within 5 seconds of the break: %v", err)
		}
	}
	if n := opens.Load(); n != 2 {
		t.Errorf("the channel was opened %d times, want 2", n)
	}
}
