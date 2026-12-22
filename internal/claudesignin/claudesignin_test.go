package claudesignin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
)

// provider is a token endpoint that answers each renewal with a new pair, and counts what it was asked.
type provider struct {
	asked   atomic.Int32
	refuse  atomic.Bool
	lastReq atomic.Pointer[map[string]string]
}

func (p *provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := p.asked.Add(1)
	var got map[string]string
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&got) != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	p.lastReq.Store(&got)
	if p.refuse.Load() {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	suffix := string(rune('A' + n))
	json.NewEncoder(w).Encode(map[string]any{"access_token": "access-" + suffix, "refresh_token": "refresh-" + suffix,
		"expires_in": 28800, "scope": "user:inference user:profile"})
}

func newStore(t *testing.T, now *time.Time) (*Store, *provider) {
	t.Helper()
	p := &provider{}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return &Store{Path: filepath.Join(t.TempDir(), "claude-signin.json"), TokenURL: srv.URL, Now: func() time.Time { return *now }}, p
}

func TestStartAsksForClaudeCodesOwnSignInWithAChallenge(t *testing.T) {
	page, p, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(page)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != authorizeURL {
		t.Fatalf("page = %q", page)
	}
	q := u.Query()
	if q.Get("client_id") != clientID || q.Get("redirect_uri") != redirectURI || q.Get("code_challenge_method") != "S256" ||
		q.Get("scope") != scopes || q.Get("state") != p.state || q.Get("code_challenge") == "" || q.Get("code_challenge") == p.verifier {
		t.Fatalf("query = %v", q)
	}
	if len(p.verifier) < 43 || p.verifier == p.state {
		t.Fatal("the verifier and state must each be 32 random bytes")
	}
}

func TestExchangeKeepsTheSignInReadableByThisUserOnly(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, p := newStore(t, &now)
	_, pending, _ := Start()
	l, err := s.Exchange(context.Background(), pending, " the-code#"+pending.state+"\n")
	if err != nil {
		t.Fatal(err)
	}
	got := *p.lastReq.Load()
	if got["grant_type"] != "authorization_code" || got["code"] != "the-code" || got["code_verifier"] != pending.verifier ||
		got["client_id"] != clientID || got["redirect_uri"] != redirectURI || got["state"] != pending.state {
		t.Fatalf("asked %v", got)
	}
	if l.Expires != now.Add(8*time.Hour).UnixMilli() || !slices.Equal(l.Scopes, []string{"user:inference", "user:profile"}) {
		t.Fatalf("login = %+v", l)
	}
	info, err := os.Stat(s.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", info, err)
	}
	if kept, err := s.Load(); err != nil || kept.Refresh != l.Refresh {
		t.Fatalf("kept %+v, %v", kept, err)
	}
}

func TestExchangeRefusesACodeFromAnotherSignIn(t *testing.T) {
	now := time.Now()
	s, p := newStore(t, &now)
	_, pending, _ := Start()
	if _, err := s.Exchange(context.Background(), pending, "code#another-state"); err == nil || p.asked.Load() != 0 {
		t.Fatalf("err = %v, asked %d", err, p.asked.Load())
	}
}

func TestCurrentRenewsOnlyNearExpiryAndKeepsTheNewRenewalToken(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, p := newStore(t, &now)
	s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(time.Hour).UnixMilli(), Scopes: []string{"user:inference"}})
	if v, err := s.Current(context.Background(), ""); err != nil || v != "access-0" || p.asked.Load() != 0 {
		t.Fatalf("an hour left: %q %v, asked %d", v, err, p.asked.Load())
	}
	now = now.Add(56 * time.Minute)
	v, err := s.Current(context.Background(), "")
	if err != nil || v == "access-0" || p.asked.Load() != 1 || (*p.lastReq.Load())["refresh_token"] != "refresh-0" {
		t.Fatalf("four minutes left: %q %v, asked %d", v, err, p.asked.Load())
	}
	kept, _ := s.Load()
	if kept.Access != v || kept.Refresh == "refresh-0" {
		t.Fatalf("kept %+v", kept)
	}
	if again, _ := s.Current(context.Background(), ""); again != v || p.asked.Load() != 1 {
		t.Fatal("a renewed token was renewed again")
	}
}

func TestCurrentRenewsARefusedTokenButNotOneAlreadyReplaced(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, p := newStore(t, &now)
	s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(time.Hour).UnixMilli()})
	v, err := s.Current(context.Background(), "access-0")
	if err != nil || v == "access-0" || p.asked.Load() != 1 {
		t.Fatalf("refused: %q %v", v, err)
	}
	// Another VM's proxy was refused the old token too: the new one is its answer, with no second renewal.
	if again, _ := s.Current(context.Background(), "access-0"); again != v || p.asked.Load() != 1 {
		t.Fatal("a token already replaced was renewed again")
	}
}

func TestATokenThatCouldNotBeRenewedServesUntilItExpiresAndIsNotAskedAgainAtOnce(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, p := newStore(t, &now)
	p.refuse.Store(true)
	s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(2 * time.Minute).UnixMilli()})
	if v, err := s.Current(context.Background(), ""); err != nil || v != "access-0" {
		t.Fatalf("still valid: %q %v", v, err)
	}
	s.Current(context.Background(), "")
	if p.asked.Load() != 1 {
		t.Fatalf("asked %d times within a minute", p.asked.Load())
	}
	now = now.Add(3 * time.Minute)
	if _, err := s.Current(context.Background(), ""); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("expired: %v", err)
	}
}

func TestRemoveSignsOut(t *testing.T) {
	now := time.Now()
	s, _ := newStore(t, &now)
	s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(time.Hour).UnixMilli()})
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Current(context.Background(), ""); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
	if err := s.Remove(); err != nil {
		t.Fatal("signing out twice:", err)
	}
}

// answers is a store whose token endpoint is h, with a sign-in that is about to expire.
func answers(t *testing.T, now *time.Time, h http.HandlerFunc) *Store {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s := &Store{Path: filepath.Join(t.TempDir(), "claude-signin.json"), TokenURL: srv.URL, Now: func() time.Time { return *now }}
	if err := s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(time.Minute).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestARenewalOutlivesTheRequestThatNeededIt(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ctx, cancel := context.WithCancel(context.Background())
	settled := make(chan struct{})
	var s *Store
	s = answers(t, &now, func(w http.ResponseWriter, _ *http.Request) {
		cancel() // Esc, with the renewal token spent and the answer on its way
		go func() { s.Settle(); close(settled) }()
		time.Sleep(50 * time.Millisecond)
		select {
		case <-settled:
			t.Error("Settle did not wait for the renewal")
		default:
		}
		io.WriteString(w, `{"access_token":"access-1","refresh_token":"refresh-1","expires_in":28800}`)
	})
	if v, err := s.Current(ctx, ""); err != nil || v != "access-1" {
		t.Fatalf("%q %v", v, err)
	}
	<-settled
	if l, err := s.Load(); err != nil || l.Refresh != "refresh-1" {
		t.Fatalf("the file still holds the spent token: %v %v", l.Refresh, err)
	}
}

func TestARenewalAnsweredWithNoNewRenewalTokenKeepsTheOneItHas(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := answers(t, &now, func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"access_token":"access-1","expires_in":28800}`)
	})
	if v, err := s.Current(context.Background(), ""); err != nil || v != "access-1" {
		t.Fatalf("%q %v", v, err)
	}
	if l, err := s.Load(); err != nil || l.Refresh != "refresh-0" {
		t.Fatalf("kept %q, %v", l.Refresh, err)
	}
}

// A renewal the disk had no room for is the only one that still works: the one in the file is spent.
func TestARenewalThatCouldNotBeSavedIsKeptAndSavedLater(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	renews := 0
	s := answers(t, &now, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if want := fmt.Sprintf("refresh-%d", renews); !strings.Contains(string(b), want) {
			t.Errorf("sent %s, want %s", b, want)
		}
		renews++
		fmt.Fprintf(w, `{"access_token":"access-%d","refresh_token":"refresh-%d","expires_in":28800}`, renews, renews)
	})
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	full := func(yes bool) {
		t.Helper()
		limit := was
		if yes {
			limit.Cur = 0
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
	}
	defer full(false)
	current := func(want, inFile string) {
		t.Helper()
		if v, err := s.Current(context.Background(), ""); err != nil || v != want {
			t.Errorf("%q %v, want %s", v, err, want)
		}
		if l, err := s.Load(); err != nil || l.Refresh != inFile {
			t.Errorf("the file holds %q, %v, want %s", l.Refresh, err, inFile)
		}
	}
	full(true)
	current("access-1", "refresh-0")
	current("access-1", "refresh-0")
	now = now.Add(8 * time.Hour)
	current("access-2", "refresh-0")
	full(false)
	current("access-2", "refresh-2")
	if renews != 2 {
		t.Errorf("renewed %d times", renews)
	}
	// Someone who signs in again is not signed back in as before.
	full(true)
	now = now.Add(8 * time.Hour)
	current("access-3", "refresh-2")
	full(false)
	if err := s.save(Login{Access: "another", Refresh: "refresh-another", Expires: now.Add(time.Hour).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	current("another", "refresh-another")
}

// One stuck renewal in another process holds the lock: only the first request waits for it, and a good token serves.
func TestRequestsDoNotQueueBehindAnotherProcesssRenewal(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := answers(t, &now, func(http.ResponseWriter, *http.Request) { t.Error("renewed without the lock") })
	s.lockWait = 200 * time.Millisecond
	f, err := filelock.Acquire(s.Path + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	start := time.Now()
	var all sync.WaitGroup
	for range 10 {
		all.Go(func() {
			if v, err := s.Current(context.Background(), ""); err != nil || v != "access-0" {
				t.Errorf("%q %v", v, err)
			}
		})
	}
	all.Wait()
	if took := time.Since(start); took > time.Second {
		t.Fatalf("ten requests took %s", took)
	}
}

func TestARenewalTokenIsNotSentOnToAnotherAddress(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the renewal token was sent on") }))
	defer other.Close()
	now := time.Unix(1_800_000_000, 0)
	s := answers(t, &now, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	if v, err := s.Current(context.Background(), ""); err != nil || v != "access-0" {
		t.Fatalf("%q %v", v, err) // still good for a minute
	}
	if l, err := s.Load(); err != nil || l.Refresh != "refresh-0" {
		t.Fatalf("kept %q, %v", l.Refresh, err)
	}
}

func TestAServiceThatCannotBeReachedIsNotASignOut(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for name, h := range map[string]http.HandlerFunc{
		"unavailable":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
		"rate limited": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"cut off":      func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	} {
		t.Run(name, func(t *testing.T) {
			at := now
			s := answers(t, &at, h)
			at = at.Add(time.Hour)
			if _, err := s.Current(context.Background(), ""); !errors.Is(err, ErrNotRenewed) {
				t.Fatalf("err = %v", err)
			}
			if l, _ := s.Load(); l.Refused != 0 {
				t.Fatal("the sign-in is marked refused")
			}
		})
	}
	s := answers(t, &now, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) })
	if v, err := s.Current(context.Background(), ""); err != nil || v != "access-0" {
		t.Fatalf("a refused sign-in serves while it lasts: %q %v", v, err)
	}
	if l, err := s.Load(); err != nil || l.Refused == 0 || l.Refresh != "refresh-0" {
		t.Fatalf("the refusal is not kept for status: %+v %v", l.Refused, err)
	}
}

func TestAProviderThatGoesOnRefusingIsNotRenewedForAgainAtOnce(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s, p := newStore(t, &now)
	s.save(Login{Access: "access-0", Refresh: "refresh-0", Expires: now.Add(8 * time.Hour).UnixMilli()})
	v := "access-0"
	for range 10 {
		var err error
		if v, err = s.Current(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	if p.asked.Load() != 1 {
		t.Fatalf("%d renewals for 10 refused requests", p.asked.Load())
	}
	now = now.Add(refusalPause)
	if again, _ := s.Current(context.Background(), v); again == v || p.asked.Load() != 2 {
		t.Fatalf("ten minutes on, asked %d", p.asked.Load())
	}
}
