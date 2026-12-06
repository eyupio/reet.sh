// Package agentaccounts reads, on the machine, what an AI agent's own sign-in
// says: whether one is there, whose it is and, when asked, how much of the
// account's plan allowance is left.
//
// The rules it keeps:
//
//   - A credential is read only to be used, from this machine, against the
//     agent's own provider. It is never returned, logged or put in an error.
//   - A sign-in that has run out is renewed as its agent would renew it, and
//     saved where the agent keeps it, for the agents renew.go covers. For the
//     others it is reported as needing renewal, which the agent does itself
//     the next time it runs.
//   - A sign-in is read from where its own agent keeps it: its file, the
//     system keychain or keyring through the platform's read-only tool, or
//     the GitHub CLI's own token for Copilot. No agent is started.
//   - Without Limits nothing is sent anywhere: the answer comes from files,
//     keychain items and the CLI's own token.
package agentaccounts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// The providers' own endpoints for an account's allowance.
	claudeUsageURL   = "https://api.anthropic.com/api/oauth/usage"
	codexUsageURL    = "https://chatgpt.com/backend-api/wham/usage"
	openCodeUsageURL = "https://opencode.ai/zen/go/v1/usage"
	clineUsageURL    = "https://api.cline.bot/api/v1/users/me/plan/usage-limits"
	// Antigravity's allowance is asked of the daily endpoint first and, when
	// that fails for a reason other than the sign-in, once of the stable one.
	antigravityUsageURL         = "https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary"
	antigravityFallbackUsageURL = "https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary"
	copilotUserURL              = "https://api.github.com/copilot_internal/user"

	// maxCredentialBytes bounds a sign-in file; real ones are a few kilobytes.
	maxCredentialBytes = 256 << 10
	// maxProfileBytes bounds Claude's settings file, which also holds
	// per-project history and grows to megabytes.
	maxProfileBytes = 16 << 20
	// maxUsageBytes bounds a provider's answer.
	maxUsageBytes = 256 << 10

	// freshFor is how long read figures answer without asking again.
	freshFor = 5 * time.Minute
	// askFloor is the least time between two requests for one agent, a
	// person-pressed refresh included.
	askFloor = 30 * time.Second
	// retryAfter is how long a failure stands before an unprompted retry.
	retryAfter = time.Minute
	// tokenMargin treats a token about to run out as run out, so a request
	// is never sent with one that expires on the way.
	tokenMargin = 30 * time.Second
	// requestTimeout bounds one request to a provider, and also everything
	// one agent's allowance takes, a second endpoint or a second token
	// included, so the answer stays inside the connector's wait. The
	// providers are asked side by side, so it is also all their time.
	requestTimeout = 9 * time.Second
)

// ReadTakesAtMost is the longest a Read takes: the sign-ins are found side by
// side, OpenCode's store taking up to openCodeStoreWait (1 s) and a keychain,
// keyring or GitHub CLI tool up to toolTimeout (2 s), then the providers are
// asked side by side, for requestTimeout (9 s) at most: 2 + 9 = 11 s. The
// connector answers a read that takes longer timed out after 12 s, so this
// leaves a second for the reply.
const ReadTakesAtMost = toolTimeout + requestTimeout

// Options configure a Reader. The zero value of every field but Home works.
type Options struct {
	// Home is the enrolled user's home folder.
	Home string
	// Env is the environment the agents would run with; it may move their
	// folders (CLAUDE_CONFIG_DIR, CODEX_HOME). Nil reads none.
	Env []string
	// GOOS is the operating system; empty means this one. It chooses the
	// keychain or keyring tool a sign-in is read with.
	GOOS string
	// Client makes the allowance requests. Nil uses a client that follows no
	// redirect, so a sign-in is never sent on to another host.
	Client *http.Client
	// The URL fields replace the providers' endpoints in tests.
	ClaudeUsageURL, CodexUsageURL, OpenCodeUsageURL  string
	ClineUsageURL                                    string
	AntigravityUsageURL, AntigravityFallbackUsageURL string
	CopilotUserURL                                   string
	// OllamaLocalURL replaces the Ollama app's address and OllamaCloudURL
	// Ollama Cloud's, both without a path.
	OllamaLocalURL, OllamaCloudURL string
	// ClaudeTokenURL and CodexTokenURL are where a sign-in is renewed.
	ClaudeTokenURL, CodexTokenURL string
	// Run runs a read-only tool that holds or names a sign-in (the keychain,
	// the keyring, the GitHub CLI), returning its trimmed standard output.
	// false when it is missing, fails or takes longer than the timeout. Nil
	// runs the real tool.
	Run func(argv []string, timeout time.Duration) (string, bool)
	// Now replaces the clock in tests.
	Now func() time.Time
}

// Reader reads the agents' sign-ins and remembers the last allowance figures
// it read for each, for as long as the process lives.
type Reader struct {
	opts     Options
	mu       sync.Mutex
	last     map[string]remembered
	renewals map[string]renewal
	// clamped holds the agents whose out-of-range figure has been logged.
	clamped sync.Map
}

// remembered is the last allowance read for one agent and account.
type remembered struct {
	identity string
	// plan and account are what the provider's answer said, for agents whose
	// files do not say (an OpenCode key, a Copilot plan); empty otherwise.
	plan, account string
	limits        []terminalproto.AccountLimit
	limitsAt      time.Time // when limits were read; zero when none ever were
	state         terminalproto.AccountLimitsState
	askedAt       time.Time
	retryFrom     time.Time // a provider's own "not before", after a rate limit
}

// New returns a Reader for one machine user.
func New(opts Options) *Reader {
	if opts.Client == nil {
		opts.Client = &http.Client{
			Timeout:       requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if opts.ClaudeUsageURL == "" {
		opts.ClaudeUsageURL = claudeUsageURL
	}
	if opts.CodexUsageURL == "" {
		opts.CodexUsageURL = codexUsageURL
	}
	if opts.OpenCodeUsageURL == "" {
		opts.OpenCodeUsageURL = openCodeUsageURL
	}
	if opts.ClineUsageURL == "" {
		opts.ClineUsageURL = clineUsageURL
	}
	if opts.AntigravityUsageURL == "" {
		opts.AntigravityUsageURL = antigravityUsageURL
	}
	if opts.AntigravityFallbackUsageURL == "" {
		opts.AntigravityFallbackUsageURL = antigravityFallbackUsageURL
	}
	if opts.CopilotUserURL == "" {
		opts.CopilotUserURL = copilotUserURL
	}
	if opts.ClaudeTokenURL == "" {
		opts.ClaudeTokenURL = claudeTokenURL
	}
	if opts.CodexTokenURL == "" {
		opts.CodexTokenURL = codexTokenURL
	}
	if opts.OllamaCloudURL == "" {
		opts.OllamaCloudURL = ollamaCloudURL
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Run == nil {
		opts.Run = runTool
	}
	return &Reader{opts: opts, last: map[string]remembered{}, renewals: map[string]renewal{}}
}

// runTool runs one read-only tool (the keychain, the keyring, the GitHub CLI)
// with a time limit, and returns its trimmed standard output. Anything but a
// clean exit with a bounded answer is false, so a missing tool and a tool that
// prompts, hangs or prints too much all read as "not found".
func runTool(argv []string, timeout time.Duration) (string, bool) {
	if len(argv) == 0 {
		return "", false
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	if err := cmd.Run(); err != nil || out.Len() > maxCredentialBytes {
		return "", false
	}
	return strings.TrimSpace(out.String()), true
}

// toolTimeout bounds one read of a keychain item, a keyring item or the
// GitHub CLI: long enough for an unlocked keychain, short enough not to hold
// up the read of every other agent.
const toolTimeout = 2 * time.Second

// readTool runs argv and returns its output when it is not empty.
func (r *Reader) readTool(argv ...string) (string, bool) {
	out, ok := r.opts.Run(argv, toolTimeout)
	return out, ok && out != ""
}

// macKeychainItem reads one item's value from the macOS login keychain through
// `security`, the read-only tool the platform provides. false where it is not
// macOS, not installed, or the item is absent or locked.
func (r *Reader) macKeychainItem(service, account string) (string, bool) {
	if r.goos() != "darwin" {
		return "", false
	}
	argv := []string{"security", "find-generic-password", "-s", service}
	if account != "" {
		argv = append(argv, "-a", account)
	}
	argv = append(argv, "-w")
	return r.readTool(argv...)
}

// linuxKeyringItem reads one item's secret from the Linux Secret Service
// through `secret-tool`, the same lookup the agent's own keyring library uses.
// false where it is not Linux, not installed, or the item is absent.
func (r *Reader) linuxKeyringItem(service, username string) (string, bool) {
	if r.goos() != "linux" {
		return "", false
	}
	return r.readTool("secret-tool", "lookup", "service", service, "username", username)
}

// signIn is one agent's sign-in as its files give it. token and expires are
// used only to ask for the allowance and never leave this package.
type signIn struct {
	account terminalproto.AgentAccount
	token   string
	// alternates are further tokens for the same account, tried in order
	// when the provider says the one before has no plan (Copilot).
	alternates []string
	expires    time.Time // zero when the sign-in does not say
	// identity tells one account from another, so figures read for one are
	// never shown for the next.
	identity string
	// accountID is the provider's own id for the account, sent with the
	// request where the provider wants it.
	accountID string
	// renew, where the agent's sign-in can be renewed here, renews one that
	// has run out and returns the sign-in as it then stands.
	renew func(ctx context.Context, r *Reader, s signIn) (signIn, bool)
	// ask reads the allowance with token.
	ask func(ctx context.Context, r *Reader, s signIn) allowance
}

// allowance is what asking a provider came to. limits are set only when state
// is read. plan and account are set only by a provider whose answer names
// them; they replace what the files said.
type allowance struct {
	limits        []terminalproto.AccountLimit
	state         terminalproto.AccountLimitsState
	wait          time.Duration // a provider's own "not before", after a rate limit
	plan, account string
}

// Read answers for every agent with a reviewed reader, in a fixed order. With
// limits it also reads each signed-in plan's allowance from its provider, the
// providers side by side; refresh asks again instead of answering figures
// read in the last few minutes. It never returns an error: what could not be
// read is a state.
func (r *Reader) Read(ctx context.Context, limits, refresh bool) []terminalproto.AgentAccount {
	readers := []func() signIn{r.claude, r.codex, r.openCode, r.antigravity, r.copilot, r.cline, r.ollama}
	signIns := make([]signIn, len(readers))
	var found sync.WaitGroup
	for i, read := range readers {
		found.Add(1)
		go func() { defer found.Done(); signIns[i] = read() }()
	}
	found.Wait()
	out := make([]terminalproto.AgentAccount, len(readers))
	var wg sync.WaitGroup
	for i, s := range signIns {
		a := s.account
		a.LimitsState = terminalproto.AccountLimitsNotAsked
		switch {
		case a.State != terminalproto.AccountSignedIn:
		case a.Method != terminalproto.AccountSubscription:
			a.LimitsState = terminalproto.AccountLimitsUnsupported
		case limits:
			wg.Add(1)
			go func() { defer wg.Done(); out[i] = r.withLimits(ctx, s, refresh) }()
			continue
		}
		out[i] = a
	}
	wg.Wait()
	return out
}

// withLimits fills in the allowance for a signed-in plan: from memory while
// the figures are fresh, otherwise from the provider. A failure keeps the last
// figures read for the same account and says what went wrong.
func (r *Reader) withLimits(ctx context.Context, s signIn, refresh bool) terminalproto.AgentAccount {
	a, now := s.account, r.opts.Now()
	r.mu.Lock()
	kept, known := r.last[a.Tool]
	if known && kept.identity != s.identity {
		// Another account signed in: the old figures are not this one's.
		kept, known = remembered{}, false
		delete(r.last, a.Tool)
	}
	r.mu.Unlock()

	answer := func(k remembered) terminalproto.AgentAccount {
		a.LimitsState = k.state
		if k.plan != "" {
			a.Plan = k.plan
		}
		if k.account != "" {
			a.Account = k.account
		}
		if k.state == terminalproto.AccountLimitsUnsupported {
			// The provider says the account has no plan of the kind read
			// here: there are no figures, old or new, to show for it.
			return a
		}
		if len(k.limits) > 0 {
			a.Limits, a.LimitsAt = append([]terminalproto.AccountLimit(nil), k.limits...), k.limitsAt.UnixMilli()
		}
		return a
	}
	if known {
		sinceAsk := now.Sub(kept.askedAt)
		// An answer that the account has no plan stands as long as figures do.
		settled := kept.state == terminalproto.AccountLimitsRead || kept.state == terminalproto.AccountLimitsUnsupported
		fresh := settled && sinceAsk < freshFor && !refresh && !answer(kept).ResetSinceRead(now.UnixMilli())
		tooSoon := sinceAsk < askFloor || now.Before(kept.retryFrom)
		waiting := !settled && sinceAsk < retryAfter && !refresh
		if fresh || tooSoon || waiting {
			return answer(kept)
		}
	}
	// Until a new answer says otherwise, what the last one said of the plan
	// stands with its figures.
	next := remembered{identity: s.identity, plan: kept.plan, account: kept.account, limits: kept.limits, limitsAt: kept.limitsAt, askedAt: now}
	ranOut := func() bool { return !s.expires.IsZero() && !s.expires.After(now.Add(tokenMargin)) }
	// One limit for a renewal and the question after it, so the whole read
	// stays inside ReadTakesAtMost.
	askCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if ranOut() && s.renew != nil {
		// The same account's sign-in, renewed: its figures and name stand.
		if renewed, ok := s.renew(askCtx, r, s); ok && renewed.identity == s.identity {
			s = renewed
		}
	}
	if ranOut() {
		// Nothing is sent with a token that has run out.
		next.state = terminalproto.AccountLimitsRenew
	} else {
		got := s.ask(askCtx, r, s)
		next.state = got.state
		switch got.state {
		case terminalproto.AccountLimitsRead:
			next.limits, next.limitsAt = got.limits, now
			next.plan, next.account = got.plan, got.account
		case terminalproto.AccountLimitsUnsupported:
			next.limits, next.limitsAt = nil, time.Time{}
			next.plan, next.account = got.plan, got.account
		}
		if got.wait > 0 {
			next.retryFrom = now.Add(got.wait)
		}
	}
	r.mu.Lock()
	r.last[a.Tool] = next
	r.mu.Unlock()
	return answer(next)
}

// get asks a provider for an allowance document. The token goes in the
// Authorization header of this one request and nowhere else. It returns the
// body on 200; otherwise the state the status means and, for a rate limit,
// how long the provider asked to wait.
func (r *Reader) get(ctx context.Context, url, token string, headers map[string]string) ([]byte, terminalproto.AccountLimitsState, time.Duration) {
	got := r.send(ctx, http.MethodGet, url, "Bearer "+token, nil, headers)
	return got.body, got.state, got.wait
}

// sent is one provider request's outcome: the body on 200, the HTTP status
// (zero when no answer came) and the state that status means.
type sent struct {
	body   []byte
	status int
	state  terminalproto.AccountLimitsState
	wait   time.Duration
}

// send makes one request to a provider, with authorization (when there is
// one) as its Authorization header and body, when there is one, as JSON. The sign-in goes
// in that header of this one request and nowhere else.
func (r *Reader) send(ctx context.Context, method, url, authorization string, body []byte, headers map[string]string) sent {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var payload io.Reader
	if body != nil {
		payload = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, payload)
	if err != nil {
		return sent{state: terminalproto.AccountLimitsFailed}
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "reet")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	res, err := r.opts.Client.Do(req)
	if err != nil {
		return sent{state: terminalproto.AccountLimitsFailed}
	}
	defer res.Body.Close()
	out := sent{status: res.StatusCode}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		out.state = terminalproto.AccountLimitsRefused
		return out
	case http.StatusTooManyRequests:
		out.state, out.wait = terminalproto.AccountLimitsRateLimited, retryAfterHeader(res.Header.Get("Retry-After"))
		return out
	default:
		out.state = terminalproto.AccountLimitsFailed
		return out
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxUsageBytes+1))
	if err != nil || len(data) > maxUsageBytes {
		out.state = terminalproto.AccountLimitsFailed
		return out
	}
	out.body, out.state = data, terminalproto.AccountLimitsRead
	return out
}

// retryAfterHeader reads a Retry-After in seconds, bounded to an hour. A date
// or anything else is ignored: the ordinary retry pause applies.
func retryAfterHeader(value string) time.Duration {
	seconds := 0
	for _, c := range strings.TrimSpace(value) {
		if c < '0' || c > '9' || seconds > 3600 {
			return 0
		}
		seconds = seconds*10 + int(c-'0')
	}
	if seconds > 3600 {
		seconds = 3600
	}
	return time.Duration(seconds) * time.Second
}

// env returns the value of key in the reader's environment, or "".
func (r *Reader) env(key string) string {
	value := ""
	for _, pair := range r.opts.Env {
		if name, v, ok := strings.Cut(pair, "="); ok && name == key {
			value = v
		}
	}
	return value
}

// folder is where an agent keeps its files: the absolute folder its
// environment variable names, or the default under the home. ok is false for
// a variable that is set but not absolute, which the agent itself would
// resolve against a working directory this reader does not have.
func (r *Reader) folder(variable, fallback string) (dir string, moved, ok bool) {
	if value := r.env(variable); value != "" {
		if !filepath.IsAbs(value) {
			return "", true, false
		}
		return filepath.Clean(value), true, true
	}
	if !filepath.IsAbs(r.opts.Home) {
		return "", false, false
	}
	return filepath.Join(r.opts.Home, fallback), false, true
}

var errUnreadable = errors.New("unreadable")

// readFile reads a plain file of at most limit bytes. A missing file is
// os.ErrNotExist; anything that is not a plain file, is larger, or cannot be
// read is errUnreadable. A link is followed only to a plain file.
//
// The path is looked at before it is opened: opening a named pipe or a device
// can wait for ever, and a sign-in path is no place for either. It is opened
// without waiting too (where the system has that), in case one is put there
// in between, and looked at again once open.
func readFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errUnreadable
	}
	f, err := os.OpenFile(path, os.O_RDONLY|openNoWait, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, errUnreadable
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errUnreadable
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errUnreadable
	}
	return data, nil
}

// keyMark tells one key from another without keeping the key: a keyed digest
// under a secret made afresh for this process, so the mark means nothing
// outside it and cannot be tried against guesses of the key. It is kept in
// memory only, as part of an identity, where a sign-in has no account name
// to tell it from the next (an OpenCode key, an Antigravity sign-in without
// an identity token).
func keyMark(key string) string {
	markOnce.Do(func() {
		if _, err := rand.Read(markSecret[:]); err != nil {
			panic("agentaccounts: no randomness for the key mark: " + err.Error())
		}
	})
	mac := hmac.New(sha256.New, markSecret[:])
	mac.Write([]byte(key))
	return hex.EncodeToString(mac.Sum(nil))
}

var (
	markOnce   sync.Once
	markSecret [32]byte
)

// providerAccountKey is stable across connectors. Its input is an account
// identifier from the provider, never an access token or API key.
func providerAccountKey(provider, id string) string {
	if id == "" {
		return ""
	}
	// This is an opaque, stable label rather than a password hash. HMAC also keeps
	// security scanners from mistaking a provider-supplied account ID for a password.
	mac := hmac.New(sha256.New, []byte("reet provider account identity v1"))
	mac.Write([]byte(provider + "\x00" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

// label makes a provider's word safe to show: no control or invisible
// characters, trimmed, at most max characters. Anything else is dropped whole
// rather than repaired.
func label(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return ""
	}
	for _, c := range s {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || c == '\u2028' || c == '\u2029' {
			return ""
		}
	}
	return s
}

// jwtClaims decodes the claims of a JSON web token without checking its
// signature: they are read for a name and an expiry to show, never trusted
// for access.
func jwtClaims(token string, into any) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(parts[1]) > maxCredentialBytes {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, into) == nil
}

// rfc3339Millis reads a time in RFC 3339 as milliseconds since 1970. Anything
// else is zero, "not said".
func rfc3339Millis(text string) int64 {
	if at, err := time.Parse(time.RFC3339, text); err == nil && at.UnixMilli() > 0 {
		return at.UnixMilli()
	}
	return 0
}

// percent rounds a provider's used share to a whole percentage within 0–100.
// A figure that is outside it is held to it and logged, once for each agent a
// Reader reads: the answer to the controller has no room to say so.
func (r *Reader) percent(tool string, used float64) int {
	out := 0
	switch {
	case used != used || used <= 0: // NaN reads as nothing used
	case used >= 100:
		out = 100
	default:
		out = int(used + 0.5)
	}
	if used != used || used < -0.5 || used >= 100.5 {
		if _, said := r.clamped.LoadOrStore(tool, true); !said {
			log.Printf("agent accounts: %s reported %v%% of its allowance used, which is outside 0 to 100; it is shown as %d%%", tool, used, out)
		}
	}
	return out
}
