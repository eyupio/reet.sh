package vmegress

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

const (
	varReal = "tok_reet-marker-7f3a9c21d4-REALREALREAL"
	varNew  = "tok_reet-marker-7f3a9c21d4-NEWNEWNEWNEW"
	varFake = "tok_standinSTANDINstandinSTANDINstandin"
	varGone = "reet: TOKEN was removed or changed in reet, so this request was not sent."
)

// varsRig is a proxy for api.github.com with the machine's own GH_TOKEN and, routed there too, a project's TOKEN, whose
// value on the machine set changes. seen is each request that the site was sent, as it began.
type varsRig struct {
	p   *Proxy
	log *logBuf
	do  func(string) (*http.Response, string)
	raw io.ReadWriteCloser
	gh  Key

	mu    sync.Mutex
	value string // "" for one that has gone
	seen  []string
}

func newVarsRig(t *testing.T, site http.HandlerFunc) *varsRig {
	t.Helper()
	r := &varsRig{log: &logBuf{}, value: varReal}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.seen = append(r.seen, req.URL.Path+" "+req.Header.Get("Authorization")+" "+req.Header.Get("X-Api-Key"))
		r.mu.Unlock()
		if site != nil {
			site(w, req)
			return
		}
		io.Copy(io.Discard, req.Body)
		w.Header().Set("X-Echo", req.Header.Get("Authorization"))
	}))
	t.Cleanup(srv.Close)
	p, gh, roots := keyed(t, srv, r.log)
	r.p, r.gh = p, gh
	p.Rules.Keys = append(p.Rules.Keys, Key{Name: "TOKEN", Fake: varFake, Project: "project-00000000a", Routes: []Route{{Host: "api.github.com", Port: 443}}})
	p.Var = func(k Key) (string, bool) {
		if k.Name != "TOKEN" {
			t.Errorf("asked for %s as a project's", k.Name)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.value, r.value != ""
	}
	c, do := inner(t, p, roots, "api.github.com")
	r.raw, r.do = c, do
	return r
}

func (r *varsRig) set(value string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.value = value
}

func (r *varsRig) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seen)
}

// noValue checks what the guest was shown and what the proxy wrote down.
func (r *varsRig) noValue(t *testing.T, shown ...string) {
	t.Helper()
	r.log.mu.Lock()
	defer r.log.mu.Unlock()
	for _, s := range append(shown, r.log.b.String()) {
		if strings.Contains(s, "reet-marker") {
			t.Errorf("a value in %q", s)
		}
	}
}

const tokenGet = "GET /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: Bearer " + varFake + "\r\n\r\n"

// One connection throughout, as an agent keeps its own open.
func TestAProjectsVariableIsWhatTheMachineHasAtEachRequest(t *testing.T) {
	r := newVarsRig(t, nil)
	resp, _ := r.do(tokenGet)
	if got := r.sent(); resp.StatusCode != 200 || !slices.Equal(got, []string{"/x Bearer " + varReal + " "}) {
		t.Fatalf("%d, the site saw %q", resp.StatusCode, got)
	}
	if got := resp.Header.Get("X-Echo"); got != "Bearer "+varFake {
		t.Fatalf("the guest was shown %q", got)
	}
	r.set(varNew)
	r.do(tokenGet)
	if got := r.sent(); len(got) != 2 || got[1] != "/x Bearer "+varNew+" " {
		t.Fatalf("replaced: the site saw %q", got)
	}
	r.set("")
	basic := base64.StdEncoding.EncodeToString([]byte("x:" + varFake))
	for _, raw := range []string{tokenGet, "GET /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: Basic " + basic + "\r\n\r\n",
		"GET /x HTTP/1.1\r\nHost: api.github.com\r\nX-Api-Key: " + varFake + "\r\nAuthorization: Bearer " + r.gh.Fake + "\r\n\r\n"} {
		resp, body := r.do(raw)
		if resp.StatusCode != 403 || !strings.Contains(body, `"message":"`+varGone+`"`) {
			t.Fatalf("removed: %d %q", resp.StatusCode, body)
		}
		r.noValue(t, body)
	}
	if got := r.sent(); len(got) != 2 {
		t.Fatalf("a refused request reached the site: %q", got)
	}
	// What does not carry it goes on, the machine's own sign-in too.
	r.do("GET /plain HTTP/1.1\r\nHost: api.github.com\r\n\r\n")
	r.do("GET /own HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: token " + r.gh.Fake + "\r\n\r\n")
	if got := r.sent(); !slices.Equal(got[2:], []string{"/plain  ", "/own token " + r.gh.Real + " "}) {
		t.Fatalf("the site saw %q", got)
	}
	r.set(varReal)
	r.p.Var = nil // a proxy that cannot ask
	if resp, body := r.do(tokenGet); resp.StatusCode != 403 || len(r.sent()) != 4 {
		t.Fatalf("nobody to ask: %d %q", resp.StatusCode, body)
	}
	if !strings.Contains(r.log.b.String(), varGone) {
		t.Fatal("the refusal is not in the log")
	}
	r.noValue(t)
}

// The value a key was given at the start is never used for a project's.
func TestAProjectsVariableHasNoValueToFallBackOn(t *testing.T) {
	r := newVarsRig(t, nil)
	r.p.Rules.Keys[1].Real = varReal
	r.set("")
	if resp, _ := r.do(tokenGet); resp.StatusCode != 403 || len(r.sent()) != 0 {
		t.Fatalf("%d, the site saw %q", resp.StatusCode, r.sent())
	}
}

// waitSent waits for the site to have been sent n requests.
func (r *varsRig) waitSent(t *testing.T, n int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); len(r.sent()) < n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the site saw %q, want %d", r.sent(), n)
		}
	}
}

// answer reads the answer to a request that was written by hand, or gives 0 where the connection ended instead.
func (r *varsRig) answer(t *testing.T) (int, string) {
	t.Helper()
	resp, err := http.ReadResponse(bufio.NewReader(r.raw), nil)
	if err != nil {
		return 0, ""
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// removeOnceAsked waits until the proxy has read the variable for a request whose body is still to come, and then removes it.
func (r *varsRig) removeOnceAsked(t *testing.T) func() {
	t.Helper()
	ask, asked := r.p.Var, make(chan struct{})
	var once sync.Once
	r.p.Var = func(k Key) (string, bool) {
		defer once.Do(func() { close(asked) })
		return ask(k)
	}
	return func() {
		t.Helper()
		select {
		case <-asked:
		case <-time.After(20 * time.Second):
			t.Fatal("the proxy did not take the request")
		}
		r.set("")
	}
}

// A guest that leaves a request's body unfinished must not hold on to a value by it.
func TestAVariableRemovedWhileABodyIsComingIsNotSent(t *testing.T) {
	head := "POST /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: Bearer " + varFake + "\r\n"
	t.Run("kept to be sent again", func(t *testing.T) {
		r := newVarsRig(t, nil)
		remove := r.removeOnceAsked(t)
		io.WriteString(r.raw, head+"Content-Length: 5\r\n\r\n")
		remove()
		io.WriteString(r.raw, "first")
		code, body := r.answer(t)
		if code != 403 || !strings.Contains(body, varGone) {
			t.Errorf("answered %d %q", code, body)
		}
		if got := r.sent(); len(got) != 0 {
			t.Errorf("the site saw %q", got)
		}
		r.noValue(t, body)
	})
	// One that is not kept goes to the site as it comes, sign-in first. It is cut off soon, and never finishes.
	for what, body := range map[string][4]string{
		"streamed":         {"Transfer-Encoding: chunked", "5\r\nfirst\r\n", "4\r\nmore\r\n", ""},
		"its end":          {"Transfer-Encoding: chunked", "5\r\nfirst\r\n", "", "0\r\n\r\n"},
		"too long to keep": {fmt.Sprint("Content-Length: ", maxRetryBody+1), "first", "more", ""},
	} {
		t.Run(what, func(t *testing.T) {
			read := make(chan error, 1)
			r := newVarsRig(t, func(w http.ResponseWriter, req *http.Request) {
				_, err := io.Copy(io.Discard, req.Body)
				read <- err
			})
			io.WriteString(r.raw, head+body[0]+"\r\n\r\n"+body[1])
			r.waitSent(t, 1)
			r.set("")
			io.WriteString(r.raw, body[3])
			tick := time.NewTicker(10 * time.Millisecond) // too slow to send all of the long one
			defer tick.Stop()
			for end := time.After(20 * time.Second); ; {
				select {
				case err := <-read:
					if err == nil {
						t.Error("the site had the whole body")
					}
					r.noValue(t)
					return
				case <-tick.C:
					io.WriteString(r.raw, body[2])
				case <-end:
					t.Fatal("the body goes on")
				}
			}
		})
	}
}

// A request that a service refused is sent again with a machine's sign-in as it is now. That is a new sending of the
// variable beside it, and takes nothing of the one for the other, though both have the same value.
func TestARequestIsSentAgainWithItsOwnVariable(t *testing.T) {
	const renewed = "gho_RENEWEDRENEWEDRENEWEDRENEWED1234"
	both := "GET /x HTTP/1.1\r\nHost: api.github.com\r\nX-Api-Key: " + varFake + "\r\nAuthorization: %s\r\n\r\n"
	for _, tc := range []struct {
		what, value string
		remove      bool
		want        []string
	}{
		{"still there", varReal, false, []string{varReal, varReal}},
		{"removed meanwhile", varReal, true, []string{varReal}},
		{"with the sign-in's value", "the sign-in's", false, []string{"the sign-in's"}},
	} {
		t.Run(tc.what, func(t *testing.T) {
			r := newVarsRig(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("X-Echo", req.Header.Get("Authorization"))
				w.WriteHeader(http.StatusUnauthorized)
			})
			value := strings.ReplaceAll(tc.value, "the sign-in's", r.gh.Real)
			r.set(value)
			r.p.Fresh = func(k Key, refused string) string {
				if k.Name != r.gh.Name {
					t.Errorf("asked for %s as the machine's", k.Name)
				}
				if refused == "" {
					return ""
				}
				if tc.remove {
					r.set("")
				}
				return renewed
			}
			resp, _ := r.do(fmt.Sprintf(both, r.gh.Fake))
			got := r.sent()
			if resp.StatusCode != 401 || len(got) != len(tc.want) {
				t.Fatalf("%d, the site saw %q", resp.StatusCode, got)
			}
			if echo := resp.Header.Get("X-Echo"); echo != r.gh.Fake {
				t.Errorf("the guest was shown %q", echo)
			}
			for i, seen := range got {
				if !strings.HasSuffix(seen, " "+strings.ReplaceAll(tc.want[i], "the sign-in's", r.gh.Real)) {
					t.Errorf("the variable was sent as %q", seen)
				}
			}
		})
	}
}

// Refused by a service, a variable is not renewed: what the machine has was read just before.
func TestARefusedVariableIsSentOnce(t *testing.T) {
	r := newVarsRig(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	r.p.Fresh = func(k Key, _ string) string { t.Errorf("asked for %s as the machine's", k.Name); return varNew }
	if resp, _ := r.do(tokenGet); resp.StatusCode != 401 || len(r.sent()) != 1 {
		t.Fatalf("%d, the site saw %q", resp.StatusCode, r.sent())
	}
}

// A site that shows both back: what is left of the longer once the other is taken out of it would be told.
func TestAValueThatHoldsASignInIsPutBackWhole(t *testing.T) {
	r := newVarsRig(t, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Echo", req.Header.Get("Authorization")+" "+req.Header.Get("X-Api-Key"))
	})
	r.set(r.gh.Real + "-and-more")
	resp, _ := r.do("GET /x HTTP/1.1\r\nHost: api.github.com\r\nX-Api-Key: " + varFake + "\r\nAuthorization: " + r.gh.Fake + "\r\n\r\n")
	if got := resp.Header.Get("X-Echo"); got != r.gh.Fake+" "+varFake {
		t.Fatalf("the guest was shown %q", got)
	}
}

// Each kind of answer whose headers a guest gets, over the wire: a machine's sign-in and a project's variable alike.
func TestAnEscapedValueIsPutBackInEveryKindOfHeader(t *testing.T) {
	const value = "tok_x9reet-marker+dE6/gH9=jK2lM5"
	shown := func(req *http.Request) string {
		return "/next?key=" + url.QueryEscape(req.URL.Query().Get("key")) + "#" + req.Header.Get("Authorization")
	}
	for what, site := range map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Location", shown(req))
			w.WriteHeader(http.StatusMovedPermanently)
		},
		"early": func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Link", shown(req))
			w.WriteHeader(http.StatusEarlyHints)
			w.Header().Del("Link")
		},
		"trailer": func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Trailer", "X-Echo")
			io.WriteString(w, "body")
			w.Header().Set("X-Echo", shown(req))
		},
	} {
		for _, own := range []bool{false, true} {
			r := newVarsRig(t, site)
			r.set(value)
			fake, i := varFake, 1
			if own {
				fake, i = r.gh.Fake, 0
				r.p.Rules.Keys[0].Real = value
			}
			r.p.Rules.Keys[i].Routes = []Route{{Host: "api.github.com", Port: 443, Query: []string{"key"}}}
			fmt.Fprintf(r.raw, "GET /x?key=%s HTTP/1.1\r\nHost: api.github.com\r\nConnection: close\r\nTE: trailers\r\nAuthorization: Basic %s\r\n\r\n",
				fake, base64.StdEncoding.EncodeToString([]byte("me:"+fake)))
			raw, _ := io.ReadAll(r.raw)
			if len(r.sent()) != 1 || !strings.Contains(string(raw), "/next?key="+fake+"#Basic "+base64.StdEncoding.EncodeToString([]byte("me:"+fake))) {
				t.Errorf("%s, a machine's %v: the guest got %q", what, own, raw)
			}
		}
	}
}

// Its answer is the request, in a body.
func TestATraceNeverCarriesAValue(t *testing.T) {
	r := newVarsRig(t, nil)
	for _, method := range []string{"TRACE", "trace", "Trace", "TRACK", "track"} {
		for _, fake := range []string{varFake, r.gh.Fake} {
			resp, body := r.do(method + " /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: Bearer " + fake + "\r\n\r\n")
			if resp.StatusCode != 403 || !strings.Contains(body, strings.ToUpper(method)) || len(r.sent()) != 0 {
				t.Fatalf("%s: %d %q, the site saw %q", method, resp.StatusCode, body, r.sent())
			}
		}
	}
	if resp, _ := r.do("TRACE /x HTTP/1.1\r\nHost: api.github.com\r\n\r\n"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
}

// A guest that sends a body in tiny pieces must not have the machine's file read for each.
func TestABodyInPiecesAsksForItsVariableNowAndThen(t *testing.T) {
	r := newVarsRig(t, nil)
	var asks atomic.Int32
	ask := r.p.Var
	r.p.Var = func(k Key) (string, bool) { asks.Add(1); return ask(k) }
	start := time.Now()
	raw := "POST /x HTTP/1.1\r\nHost: api.github.com\r\nAuthorization: Bearer " + varFake + "\r\nTransfer-Encoding: chunked\r\n\r\n"
	io.WriteString(r.raw, raw)
	for range 2000 {
		io.WriteString(r.raw, "1\r\nb\r\n")
	}
	if resp, _ := r.do("0\r\n\r\n"); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	// The request, its first piece and its end, and one for each time that has passed.
	if got, most := int(asks.Load()), 4+int(time.Since(start)/bodyCheck); got > most {
		t.Fatalf("asked %d times, want %d at most", got, most)
	}
}

// Everywhere that a stand-in may be put, and what becomes of it. Only its own site, port and places have the value.
func TestAVariablesValueGoesNowhereElse(t *testing.T) {
	k := Key{Name: "TOKEN", Fake: varFake, Real: varReal, Project: "project-00000000a", Routes: []Route{{Host: "api.example.com", Port: 443}}}
	for _, tc := range []struct {
		what, host, path, header string
		goes                     bool
	}{
		{"its site", "api.example.com:443", "/", "Authorization", true},
		{"its site in capitals and with a dot", "API.Example.COM.:443", "/", "Authorization", true},
		{"another port", "api.example.com:8443", "/", "Authorization", false},
		{"port 80", "api.example.com:80", "/", "Authorization", false},
		{"a name below it", "x.api.example.com:443", "/", "Authorization", false},
		{"a name above it", "example.com:443", "/", "Authorization", false},
		{"a name it ends", "evil-api.example.com:443", "/", "Authorization", false},
		{"a name it starts", "api.example.com.evil.net:443", "/", "Authorization", false},
		{"a cookie", "api.example.com:443", "/", "Cookie", false},
		{"another header", "api.example.com:443", "/", "X-Note", false},
		{"the path", "api.example.com:443", "/" + varFake, "", false},
		{"the query", "api.example.com:443", "/?q=" + varFake, "", false},
	} {
		req, err := http.NewRequest("GET", "https://api.example.com"+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.header != "" {
			req.Header.Set(tc.header, varFake)
		}
		swapped, line := Swap(req, tc.host, []Key{k})
		if held := strings.Contains(fmt.Sprint(req.Header, req.URL), varReal); held != tc.goes || (line == "") != tc.goes || (len(swapped) == 1) != tc.goes {
			t.Errorf("%s: sent %v, %q", tc.what, held, line)
		}
	}
	// A stand-in that is not this VM's is only text.
	req, _ := http.NewRequest("GET", "https://api.example.com/", nil)
	other := "tok_anotherANOTHERanotherANOTHERanother"
	req.Header.Set("Authorization", other)
	if swapped, line := Swap(req, "api.example.com:443", []Key{k}); len(swapped) != 0 || line != "" || req.Header.Get("Authorization") != other {
		t.Errorf("another VM's: %v %q", swapped, line)
	}
}

func TestAVariableIsNeverSentOverPlainHTTP(t *testing.T) {
	r := newVarsRig(t, nil)
	r.p.Rules.Keys[1].Routes = []Route{{Host: "api.github.com", Port: 80}}
	req, _ := http.NewRequest("GET", "http://api.github.com/x", nil)
	req.URL = &url.URL{Scheme: "http", Host: "api.github.com", Path: "/x"}
	req.Header.Set("Authorization", varFake)
	resp, err := guest(t, r.p).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 403 || !strings.Contains(string(b), "never sent over plain http") || len(r.sent()) != 0 {
		t.Fatalf("%d %q, the site saw %q", resp.StatusCode, b, r.sent())
	}
}

// Over HTTP/2 many requests share the connection, and one is answered while another's body is still open.
func TestAVariableRemovedStopsTheNextRequestOverHTTP2(t *testing.T) {
	r := newVarsRig(t, nil)
	_, tun := connect(t, guest(t, r.p), "api.github.com:443")
	cc, err := (&http2.Transport{}).NewClientConn(tls.Client(tun, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}}))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	send := func() int {
		req, _ := http.NewRequest("GET", "https://api.github.com/x", nil)
		req.Header.Set("Authorization", "Bearer "+varFake)
		resp, err := cc.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := send(); got != 200 {
		t.Fatal(got)
	}
	r.set("")
	if got := send(); got != 403 || len(r.sent()) != 1 {
		t.Fatalf("%d, the site saw %q", got, r.sent())
	}
}
