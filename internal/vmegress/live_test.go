package vmegress

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
)

const (
	liveOld  = "sk-ant-oat01-OLDOLDOLDOLDOLDOLDOLDOLDOLDOLDOLDOLD"
	liveNew  = "sk-ant-oat01-NEWNEWNEWNEWNEWNEWNEWNEWNEWNEWNEWNEW"
	liveFake = "sk-ant-oat01-FAKEFAKEFAKEFAKEFAKEFAKEFAKEFAKEFAK"
)

// liveSetup is a proxy for api.anthropic.com whose one key is live, read from a sign-in file that holds access with
// expires, and renewed at a token endpoint that answers liveNew, or refuses while refuse is set.
type liveSetup struct {
	p      *Proxy
	file   string
	renews atomic.Int32
	refuse atomic.Bool

	mu   sync.Mutex
	seen []string // what the upstream was sent: path, Authorization and body
}

func newLive(t *testing.T, access string, expires time.Time, upstream http.HandlerFunc) (*liveSetup, func(*http.Request) *http.Response) {
	t.Helper()
	l := &liveSetup{file: filepath.Join(t.TempDir(), "claude-signin.json")}
	l.write(t, access, expires)
	tokens := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.renews.Add(1)
		if l.refuse.Load() {
			http.Error(w, "{}", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": liveNew, "refresh_token": "refresh-2", "expires_in": 28800})
	}))
	t.Cleanup(tokens.Close)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		l.mu.Lock()
		l.seen = append(l.seen, r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		l.mu.Unlock()
		w.Header().Set("X-Echo", r.Header.Get("Authorization"))
		upstream(w, r)
	}))
	t.Cleanup(srv.Close)
	p, _, roots := keyed(t, srv, io.Discard)
	p.Rules.Keys = []Key{{Name: "CLAUDE_CODE_OAUTH_TOKEN", Fake: liveFake, Live: l.file, Routes: []Route{{Host: "api.anthropic.com"}}}}
	p.liveTokenURL = tokens.URL
	l.p = p
	resp, tun := connect(t, guest(t, p), "api.anthropic.com:443")
	if resp.StatusCode != 200 {
		t.Fatalf("connect: %d", resp.StatusCode)
	}
	tc := tls.Client(tun, &tls.Config{RootCAs: roots, ServerName: "api.anthropic.com", NextProtos: []string{"http/1.1"}})
	t.Cleanup(func() { tc.Close() })
	br := bufio.NewReader(tc)
	return l, func(req *http.Request) *http.Response {
		t.Helper()
		if err := req.Write(tc); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(br, req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body = io.NopCloser(strings.NewReader(string(body)))
		return resp
	}
}

func (l *liveSetup) write(t *testing.T, access string, expires time.Time) {
	t.Helper()
	b, _ := json.Marshal(claudesignin.Login{Access: access, Refresh: "refresh-1", Expires: expires.UnixMilli()})
	if err := os.WriteFile(l.file, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (l *liveSetup) sent() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.seen...)
}

func liveRequest(method, path, body string) *http.Request {
	req, _ := http.NewRequest(method, "https://api.anthropic.com"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+liveFake)
	return req
}

func ok(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }

func TestALiveKeyIsSwappedForTheSignInAsItIsNow(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Hour), ok)
	if r := send(liveRequest("GET", "/v1/models", "")); r.StatusCode != 200 || r.Header.Get("X-Echo") != "Bearer "+liveFake {
		t.Fatalf("status %d, echo %q", r.StatusCode, r.Header.Get("X-Echo"))
	}
	l.write(t, liveNew, time.Now().Add(time.Hour)) // signed in again, or renewed by another VM's proxy
	send(liveRequest("GET", "/v1/models", ""))
	if got := l.sent(); len(got) != 2 || got[0] != "/v1/models Bearer "+liveOld+" " || got[1] != "/v1/models Bearer "+liveNew+" " {
		t.Fatalf("upstream saw %q", got)
	}
	if l.renews.Load() != 0 {
		t.Fatal("renewed a token with an hour left")
	}
}

func TestALiveKeyNearExpiryIsRenewedBeforeItIsSent(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Minute), ok)
	send(liveRequest("GET", "/v1/models", ""))
	if got := l.sent(); len(got) != 1 || got[0] != "/v1/models Bearer "+liveNew+" " || l.renews.Load() != 1 {
		t.Fatalf("upstream saw %q after %d renewals", got, l.renews.Load())
	}
}

func TestALiveKeyThatHasRunOutIsAnswered503AndNeverSent(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(-time.Minute), ok)
	l.refuse.Store(true)
	r := send(liveRequest("GET", "/v1/models", ""))
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), `"message":"`+signedOut+`"`) {
		t.Fatalf("status %d body %q", r.StatusCode, body)
	}
	if got := l.sent(); len(got) != 0 {
		t.Fatalf("upstream saw %q", got)
	}
	// A request that carries no stand-in is not the sign-in's to stop.
	plain, _ := http.NewRequest("GET", "https://api.anthropic.com/v1/models", nil)
	if r := send(plain); r.StatusCode != 200 {
		t.Fatalf("a request with no key: %d", r.StatusCode)
	}
}

// refusesOld answers 401 to the old token, as Anthropic does to one revoked or renewed elsewhere, and code to path.
func refusesOld(code int, path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), liveOld) {
			if r.URL.Path == path {
				http.Error(w, "{}", code)
				return
			}
			if code == http.StatusUnauthorized {
				http.Error(w, "{}", code)
				return
			}
		}
		io.WriteString(w, "ok")
	}
}

func TestARefusedLiveKeyIsRenewedAndTheRequestSentOnceMore(t *testing.T) {
	for _, c := range []struct {
		name string
		code int
		path string
	}{{"401", http.StatusUnauthorized, "/v1/models"}, {"403 on messages", http.StatusForbidden, "/v1/messages"}} {
		t.Run(c.name, func(t *testing.T) {
			l, send := newLive(t, liveOld, time.Now().Add(time.Hour), refusesOld(c.code, c.path))
			r := send(liveRequest("POST", c.path, `{"model":"m"}`))
			body, _ := io.ReadAll(r.Body)
			if r.StatusCode != 200 || string(body) != "ok" || r.Header.Get("X-Echo") != "Bearer "+liveFake {
				t.Fatalf("status %d body %q echo %q", r.StatusCode, body, r.Header.Get("X-Echo"))
			}
			want := []string{c.path + " Bearer " + liveOld + ` {"model":"m"}`, c.path + " Bearer " + liveNew + ` {"model":"m"}`}
			if got := l.sent(); strings.Join(got, "\n") != strings.Join(want, "\n") || l.renews.Load() != 1 {
				t.Fatalf("upstream saw %q after %d renewals", got, l.renews.Load())
			}
		})
	}
}

func TestARefusalIsPassedOnWhenRenewingGivesNothingNew(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Hour), refusesOld(http.StatusUnauthorized, "/v1/models"))
	l.refuse.Store(true)
	if r := send(liveRequest("GET", "/v1/models", "")); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", r.StatusCode)
	}
	if got := l.sent(); len(got) != 1 {
		t.Fatalf("upstream saw %q", got)
	}
}

func TestA403ElsewhereIsNotTakenForARefusedSignIn(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Hour), refusesOld(http.StatusForbidden, "/api/organizations"))
	if r := send(liveRequest("GET", "/api/organizations", "")); r.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", r.StatusCode)
	}
	if got := l.sent(); len(got) != 1 || l.renews.Load() != 0 {
		t.Fatalf("upstream saw %q after %d renewals", got, l.renews.Load())
	}
}

func TestABodyTooLargeToKeepIsSentOnceAndNotRetried(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Hour), refusesOld(http.StatusUnauthorized, "/v1/messages"))
	big := strings.Repeat("x", maxRetryBody+1)
	if r := send(liveRequest("POST", "/v1/messages", big)); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", r.StatusCode)
	}
	if got := l.sent(); len(got) != 1 || len(got[0]) < maxRetryBody {
		t.Fatalf("upstream saw %d requests", len(got))
	}
}

// Renewing waits on Claude's sign-in service: a request that does not carry the stand-in must not wait with it.
func TestOnlyARequestCarryingTheStandInRenewsIt(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(time.Minute), ok)
	plain, _ := http.NewRequest("GET", "https://api.anthropic.com/v1/models", nil)
	if r := send(plain); r.StatusCode != 200 || l.renews.Load() != 0 {
		t.Fatalf("status %d after %d renewals", r.StatusCode, l.renews.Load())
	}
	send(liveRequest("GET", "/v1/models", ""))
	if l.renews.Load() != 1 {
		t.Fatalf("%d renewals for a request that carries it", l.renews.Load())
	}
}

func TestAnOutageIsNotCalledADeadSignIn(t *testing.T) {
	l, send := newLive(t, liveOld, time.Now().Add(-time.Minute), ok)
	l.p.liveTokenURL = "http://127.0.0.1:1"
	r := send(liveRequest("GET", "/v1/models", ""))
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "Try again shortly") || r.Header.Get("Retry-After") == "" {
		t.Fatalf("status %d body %q", r.StatusCode, body)
	}
}
