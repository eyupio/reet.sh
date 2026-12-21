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
	// with every request.
	renewPause = time.Minute
)

// ErrSignedOut is Current's error when there is no sign-in, or its access token has expired and could not be renewed.
var ErrSignedOut = errors.New("the Claude sign-in made on this machine has expired and could not be renewed")

// Login is the sign-in as the file keeps it. Expires is in milliseconds, as Claude Code keeps it.
type Login struct {
	Access  string   `json:"accessToken"`
	Refresh string   `json:"refreshToken"`
	Expires int64    `json:"expiresAt"`
	Scopes  []string `json:"scopes,omitempty"`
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

	mu       sync.Mutex
	failedAt time.Time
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
	l, err := s.Load()
	if err != nil {
		return "", ErrSignedOut
	}
	if !s.due(l, refused) {
		return l.Access, nil
	}
	unlock, err := s.lock()
	if err != nil {
		return s.lasting(l)
	}
	defer unlock()
	if l, err = s.Load(); err != nil {
		return "", ErrSignedOut
	}
	if !s.due(l, refused) { // another process renewed it meanwhile
		return l.Access, nil
	}
	s.mu.Lock()
	paused := !s.failedAt.IsZero() && s.now().Sub(s.failedAt) < renewPause
	s.mu.Unlock()
	if paused || l.Refresh == "" {
		return s.lasting(l)
	}
	renewed, err := s.ask(ctx, map[string]string{"grant_type": "refresh_token", "refresh_token": l.Refresh})
	if err == nil {
		if len(renewed.Scopes) == 0 {
			renewed.Scopes = l.Scopes
		}
		err = s.save(renewed)
	}
	if err != nil {
		s.mu.Lock()
		s.failedAt = s.now()
		s.mu.Unlock()
		return s.lasting(l)
	}
	return renewed.Access, nil
}

func (s *Store) due(l Login, refused string) bool {
	return refused != "" && refused == l.Access || s.now().Add(renewWithin).UnixMilli() >= l.Expires
}

func (s *Store) lasting(l Login) (string, error) {
	if s.now().UnixMilli() < l.Expires {
		return l.Access, nil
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
	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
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
	if resp.StatusCode != http.StatusOK || json.Unmarshal(raw, &got) != nil || got.Access == "" || got.Expires <= 0 {
		return Login{}, fmt.Errorf("Claude's sign-in service refused it (%d)", resp.StatusCode)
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
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.Path) // CreateTemp makes it 0600
}

// lock waits up to 15 seconds for the lock every process renews under.
func (s *Store) lock() (func(), error) {
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		f, err := filelock.Acquire(s.Path + ".lock")
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, filelock.ErrLocked) || time.Now().After(end) {
			return nil, err
		}
	}
}
