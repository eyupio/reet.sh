// Package claudesignin is a Claude subscription sign-in made on a machine for its VMs, and kept there: the person
// signs in once, the machine keeps the renewal token, and each fenced VM's proxy puts the current access token in
// place of the stand-in its guest holds. The renewal token never enters a VM.
//
// A renewal token is spent once and the answer replaces it, so it is never held in two places: every renewal is
// made under one lock beside the file, and the file is read again under it.
package claudesignin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
)

// What Claude Code's own client signs in with. The code is pasted back from the callback page.
const (
	authorizeURL = "https://claude.ai/oauth/authorize"
	tokenURL     = "https://platform.claude.com/v1/oauth/token"
	clientID     = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	redirectURI  = "https://platform.claude.com/oauth/code/callback"
	scopes       = "user:profile user:inference user:sessions:claude_code user:mcp_servers"

	// renewWithin is how long before it expires an access token is renewed.
	renewWithin = 5 * time.Minute
	// renewPause is how long after a renewal that failed none is tried again, so a dead renewal token is not sent
	// with every request. After one the service refused it is refusedPause: trying again soon cannot mend that.
	renewPause   = 5 * time.Second
	refusedPause = time.Minute
	// refusalPause is how long after a renewal made for a provider's refusal the next refusal makes no other. A lapsed
	// plan refuses every request, whatever the token.
	refusalPause = 10 * time.Minute
	// renewTime is the most a renewal takes, whatever becomes of the request that needed it.
	renewTime = 30 * time.Second
)

var (
	// ErrSignedOut is Current's error when there is no sign-in, or its access token has expired and Claude's sign-in
	// service refuses to renew it: only signing in again helps.
	ErrSignedOut = errors.New("the Claude sign-in made on this machine has expired and could not be renewed")
	// ErrNotRenewed is Current's error when the access token has expired and the service could not be asked for
	// another: the sign-in may be good, and a later request tries again.
	ErrNotRenewed = errors.New("Claude's sign-in service could not be reached to renew the sign-in made on this machine")

	// errRefused is ask's error when the service refuses what it was sent, rather than failing to answer.
	errRefused = errors.New("Claude's sign-in service refused it")
)

// Login is the sign-in as the file keeps it. Expires is in milliseconds, as Claude Code keeps it.
type Login struct {
	Access  string   `json:"accessToken"`
	Refresh string   `json:"refreshToken"`
	Expires int64    `json:"expiresAt"`
	Scopes  []string `json:"scopes,omitempty"`
	// Refused is when the service refused to renew this sign-in, and RenewedFor when it was last renewed because a
	// provider refused its access token. Both in milliseconds, 0 for never.
	Refused    int64 `json:"refused,omitempty"`
	RenewedFor int64 `json:"renewedFor,omitempty"`
}

// Pending is a sign-in that was started and waits for its code.
type Pending struct{ verifier, state string }

// Start gives the page the person signs in at, and what Exchange needs once they paste the code it shows.
func Start() (string, Pending, error) {
	var p Pending
	for _, s := range []*string{&p.verifier, &p.state} {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return "", Pending{}, err
		}
		*s = base64.RawURLEncoding.EncodeToString(b)
	}
	sum := sha256.Sum256([]byte(p.verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {scopes},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"state":                 {p.state},
	}
	return authorizeURL + "?" + q.Encode(), p, nil
}

// Store is the sign-in kept at Path. One Store serves one process; the lock serves them all.
type Store struct {
	Path     string
	Client   *http.Client     // nil is http.DefaultClient
	TokenURL string           // "" is Claude's own
	Now      func() time.Time // nil is time.Now

	lockWait time.Duration // 0 is 15 seconds, for the lock every process renews under; tests set it

	renewing sync.Mutex // held for as long as a renewal takes
	mu       sync.Mutex
	pausedTo time.Time
	// unsaved is a renewal the file could not take, as on a full disk, and spent the access token the file has then:
	// its renewal token is worth nothing any more.
	unsaved *Login
	spent   string
}

// Settle waits for a renewal under way to be saved: the token it spends is worth nothing once spent.
func (s *Store) Settle() {
	s.renewing.Lock()
	defer s.renewing.Unlock()
	s.saveAgain()
}

// latest is the sign-in as it is now: the file's, or the one this process renewed that to and could not save.
func (s *Store) latest() (l Login, unsaved bool, err error) {
	if l, err = s.Load(); err != nil {
		return l, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unsaved != nil && l.Access == s.spent {
		return *s.unsaved, true, nil
	}
	s.unsaved = nil // saved, or someone signed in again
	return l, false, nil
}

// saveAgain saves a renewal that could not be saved, unless another process has the lock now.
func (s *Store) saveAgain() {
	s.mu.Lock()
	none := s.unsaved == nil
	s.mu.Unlock()
	if none {
		return
	}
	if f, err := filelock.Acquire(s.Path + ".lock"); err == nil {
		defer f.Close()
		if l, unsaved, err := s.latest(); err == nil && unsaved {
			s.save(l)
		}
	}
}

func (s *Store) paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Before(s.pausedTo)
}

func (s *Store) pause(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pausedTo = s.now().Add(d)
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Exchange spends the pasted code, which the callback page shows as code#state, and keeps the sign-in.
func (s *Store) Exchange(ctx context.Context, p Pending, pasted string) (Login, error) {
	code, state, _ := strings.Cut(strings.TrimSpace(pasted), "#")
	if code == "" {
		return Login{}, errors.New("nothing was pasted")
	}
	if state != "" && state != p.state {
		return Login{}, errors.New("that code is from another sign-in; start again and paste the code this one shows")
	}
	l, err := s.ask(ctx, map[string]string{"grant_type": "authorization_code", "code": code, "redirect_uri": redirectURI,
		"code_verifier": p.verifier, "state": p.state})
	if err != nil {
		return Login{}, err
	}
	unlock, err := s.lock()
	if err != nil {
		return Login{}, err
	}
	defer unlock()
	return l, s.save(l)
}

// Load reads the sign-in as it is now.
func (s *Store) Load() (Login, error) {
	var l Login
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return l, err
	}
	if json.Unmarshal(b, &l) != nil || l.Access == "" {
		return Login{}, errors.New("the Claude sign-in made on this machine cannot be read; sign in again")
	}
	return l, nil
}

// Remove signs out: the sign-in is no longer kept.
func (s *Store) Remove() error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.Remove(s.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Current is the access token to send now, renewed first when it is within renewWithin of expiring, or when it is
// refused, the token a provider just refused. A token that could not be renewed is still given while it lasts.
func (s *Store) Current(ctx context.Context, refused string) (string, error) {
	s.saveAgain()
	l, _, err := s.latest()
	if err != nil {
		return "", ErrSignedOut
	}
	if !s.due(l, refused) {
		return l.Access, nil
	}
	s.renewing.Lock()
	defer s.renewing.Unlock()
	if s.paused() { // the renewal this waited for failed, or never got the lock
		if l, _, err = s.latest(); err != nil {
			return "", ErrSignedOut
		}
		return s.lasting(l)
	}
	unlock, err := s.lock()
	if err != nil {
		s.pause(renewPause)
		return s.lasting(l)
	}
	defer unlock()
	if l, _, err = s.latest(); err != nil {
		return "", ErrSignedOut
	}
	if !s.due(l, refused) { // another process renewed it meanwhile
		return l.Access, nil
	}
	if l.Refresh == "" {
		return s.lasting(l)
	}
	// The renewal token is spent the moment it is sent, so a request given up half way must not lose the answer.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renewTime)
	defer cancel()
	renewed, err := s.ask(ctx, map[string]string{"grant_type": "refresh_token", "refresh_token": l.Refresh})
	if err != nil {
		pause := renewPause
		if errors.Is(err, errRefused) {
			pause = refusedPause
		}
		s.pause(pause)
		if errors.Is(err, errRefused) {
			l.Refused = s.now().UnixMilli()
			s.save(l) // only what status says of it is lost with a save that fails
		}
		return s.lasting(l)
	}
	if len(renewed.Scopes) == 0 {
		renewed.Scopes = l.Scopes
	}
	if renewed.Refresh == "" { // the service may keep the one it was sent
		renewed.Refresh = l.Refresh
	}
	if !s.expiring(l) { // so it was the refusal that asked for it
		renewed.RenewedFor = s.now().UnixMilli()
	}
	if s.save(renewed) != nil {
		s.mu.Lock()
		if s.unsaved == nil {
			s.spent = l.Access
		}
		s.unsaved = &renewed
		s.mu.Unlock()
	}
	return renewed.Access, nil
}

func (s *Store) expiring(l Login) bool { return s.now().Add(renewWithin).UnixMilli() >= l.Expires }

func (s *Store) due(l Login, refused string) bool {
	return s.expiring(l) ||
		refused != "" && refused == l.Access && s.now().UnixMilli()-l.RenewedFor >= refusalPause.Milliseconds()
}

func (s *Store) lasting(l Login) (string, error) {
	if s.now().UnixMilli() < l.Expires {
		return l.Access, nil
	}
	if l.Refused == 0 && l.Refresh != "" {
		return "", ErrNotRenewed
	}
	return "", ErrSignedOut
}

// ask posts fields to the token endpoint and reads the sign-in it answers with. No error quotes the answer: it may
// hold a token.
func (s *Store) ask(ctx context.Context, fields map[string]string) (Login, error) {
	fields["client_id"] = clientID
	body, _ := json.Marshal(fields)
	u := s.TokenURL
	if u == "" {
		u = tokenURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return Login{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{}
	if s.Client != nil {
		client = *s.Client
	}
	// The body holds the renewal token, which goes nowhere but the address asked.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return Login{}, errors.New("Claude's sign-in service did not answer")
	}
	defer resp.Body.Close()
	var got struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if c := resp.StatusCode; c >= 400 && c < 500 && c != http.StatusRequestTimeout && c != http.StatusTooManyRequests {
		return Login{}, fmt.Errorf("%w (%d)", errRefused, c)
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(raw, &got) != nil || got.Access == "" || got.Expires <= 0 {
		return Login{}, fmt.Errorf("Claude's sign-in service gave no sign-in (%d)", resp.StatusCode)
	}
	return Login{Access: got.Access, Refresh: got.Refresh, Scopes: strings.Fields(got.Scope),
		Expires: s.now().Add(time.Duration(got.Expires) * time.Second).UnixMilli()}, nil
}

// save replaces the file whole, by rename, readable by this user only.
func (s *Store) save(l Login) error {
	b, _ := json.Marshal(l)
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".claude-signin-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.Path) // CreateTemp makes it 0600
}

// lock waits for the lock every process renews under.
func (s *Store) lock() (func(), error) {
	wait := s.lockWait
	if wait == 0 {
		wait = 15 * time.Second
	}
	for end := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		f, err := filelock.Acquire(s.Path + ".lock")
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, filelock.ErrLocked) || time.Now().After(end) {
			return nil, err
		}
	}
}
