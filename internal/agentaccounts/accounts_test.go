package agentaccounts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Every credential a test writes carries this marker, so a test can say that
// none of it ever appears in an answer.
const secret = "SECRET-DO-NOT-LEAK"

var testNow = time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)

// provider is a stand-in for the agents' providers: it records what it was
// sent and answers what the test set.
type provider struct {
	t      *testing.T
	server *httptest.Server
	mu     sync.Mutex
	calls  []*http.Request
	bodies []string
	status int
	body   string
	header http.Header
	// route, when set, answers in place of status and body, so a test can
	// answer one token one way and the next another.
	route func(*http.Request) (int, string)
}

func newProvider(t *testing.T) *provider {
	p := &provider{t: t, status: 200, header: http.Header{}}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		sent, _ := io.ReadAll(r.Body)
		p.calls = append(p.calls, r.Clone(context.Background()))
		p.bodies = append(p.bodies, string(sent))
		for key, values := range p.header {
			w.Header()[key] = values
		}
		status, body := p.status, p.body
		if p.route != nil {
			status, body = p.route(r)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *provider) answer(status int, body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status, p.body = status, body
}

func (p *provider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func (p *provider) last() *http.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.calls) == 0 {
		p.t.Fatal("the provider was not asked")
	}
	return p.calls[len(p.calls)-1]
}

type fixture struct {
	t           *testing.T
	home        string
	claude      *provider
	codex       *provider
	openCode    *provider
	antigravity *provider
	// antigravityStable stands in for Antigravity's second endpoint.
	antigravityStable *provider
	copilot           *provider
	cline             *provider
	ollama            *provider
	claudeToken       *provider
	codexToken        *provider
	now               time.Time
	reader            *Reader
}

// tools is every agent a machine answers for, in its order.
var tools = []string{"claude", "codex", "opencode", "antigravity", "copilot", "cline", "ollama"}

func newFixture(t *testing.T, env ...string) *fixture {
	f := &fixture{t: t, home: t.TempDir(), claude: newProvider(t), codex: newProvider(t), openCode: newProvider(t),
		antigravity: newProvider(t), antigravityStable: newProvider(t), copilot: newProvider(t), cline: newProvider(t), ollama: newProvider(t), claudeToken: newProvider(t), codexToken: newProvider(t), now: testNow}
	// A renewal is refused for now unless a test says otherwise.
	f.claudeToken.answer(503, "")
	f.codexToken.answer(503, "")
	f.reader = New(Options{
		Home: f.home, Env: env, GOOS: "linux",
		ClaudeUsageURL: f.claude.server.URL + "/api/oauth/usage", CodexUsageURL: f.codex.server.URL + "/backend-api/wham/usage",
		OpenCodeUsageURL:            f.openCode.server.URL + "/zen/go/v1/usage",
		AntigravityUsageURL:         f.antigravity.server.URL + "/v1internal:retrieveUserQuotaSummary",
		AntigravityFallbackUsageURL: f.antigravityStable.server.URL + "/v1internal:retrieveUserQuotaSummary",
		CopilotUserURL:              f.copilot.server.URL + "/copilot_internal/user",
		ClineUsageURL:               f.cline.server.URL + "/api/v1/users/me/plan/usage-limits",
		OllamaLocalURL:              f.ollama.server.URL,
		ClaudeTokenURL:              f.claudeToken.server.URL + "/v1/oauth/token",
		CodexTokenURL:               f.codexToken.server.URL + "/oauth/token",
		OllamaCloudURL:              f.ollama.server.URL,
		Run:                         func([]string, time.Duration) (string, bool) { return "", false },
		Now:                         func() time.Time { return f.now },
	})
	return f
}

// asked is how many requests every stand-in provider had.
func (f *fixture) asked() int {
	return f.claude.count() + f.codex.count() + f.openCode.count() + f.antigravity.count() + f.antigravityStable.count() + f.copilot.count() + f.cline.count() + f.ollama.count()
}

func (f *fixture) write(rel, body string) {
	f.t.Helper()
	path := filepath.Join(f.home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// read answers Claude Code and Codex; see all.
func (f *fixture) read(limits, refresh bool) (claude, codex terminalproto.AgentAccount) {
	f.t.Helper()
	accounts := f.all(limits, refresh)
	return accounts["claude"], accounts["codex"]
}

// one answers one agent; see all.
func (f *fixture) one(tool string, limits, refresh bool) terminalproto.AgentAccount {
	f.t.Helper()
	return f.all(limits, refresh)[tool]
}

// all answers every agent and checks the rule that holds for every answer:
// it is a valid protocol answer, in the fixed order, and nothing of a
// credential is in it.
func (f *fixture) all(limits, refresh bool) map[string]terminalproto.AgentAccount {
	f.t.Helper()
	accounts := f.reader.Read(context.Background(), limits, refresh)
	byTool := map[string]terminalproto.AgentAccount{}
	for i, account := range accounts {
		if i >= len(tools) || account.Tool != tools[i] {
			f.t.Fatalf("answer is not %v in order: %+v", tools, accounts)
		}
		byTool[account.Tool] = account
	}
	if len(accounts) != len(tools) {
		f.t.Fatalf("answer is not %v: %+v", tools, accounts)
	}
	message := terminalproto.Message{Version: terminalproto.Version, RequestID: strings.Repeat("a", 32), Generation: 1, Body: terminalproto.AccountsResult{Accounts: accounts}}
	wire, err := terminalproto.Encode(message)
	if err != nil {
		f.t.Fatalf("answer is not a valid protocol answer: %v %+v", err, accounts)
	}
	if strings.Contains(string(wire), secret) {
		f.t.Fatalf("a credential is in the answer: %s", wire)
	}
	return byTool
}

func claudeCredentials(expires time.Time) string {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-%s","refreshToken":"sk-ant-ort01-%s","expiresAt":%d,"scopes":["user:inference"],"subscriptionType":"max"}}`, secret, secret, expires.UnixMilli())
}

const claudeProfile = `{"numStartups":4,"oauthAccount":{"accountUuid":"11111111-2222-3333-4444-555555555555","emailAddress":"person@example.com","organizationName":"Example"},"projects":{}}`

func jwt(claims map[string]any) string {
	part := func(v any) string { raw, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(raw) }
	return part(map[string]string{"alg": "RS256"}) + "." + part(claims) + "." + base64.RawURLEncoding.EncodeToString([]byte(secret))
}

func codexAuth(expires time.Time) string {
	id := jwt(map[string]any{"email": "person@example.com", "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus", "chatgpt_account_id": "acct-1"}})
	access := jwt(map[string]any{"exp": expires.Unix(), "marker": secret})
	return fmt.Sprintf(`{"OPENAI_API_KEY":null,"tokens":{"id_token":%q,"access_token":%q,"refresh_token":"rt-%s","account_id":"acct-1"},"last_refresh":"2026-11-14T08:00:00Z"}`, id, access, secret)
}

const claudeUsage = `{"five_hour":{"utilization":19.4,"resets_at":"2026-11-14T12:00:00.000000+00:00"},"seven_day":{"utilization":60.5,"resets_at":"2026-11-18T00:00:00Z"},"seven_day_opus":null,"seven_day_sonnet":{"utilization":3,"resets_at":null},"extra_usage":{"is_enabled":false}}`

const codexUsage = `{"plan_type":"plus","rate_limit":{"allowed":true,"limit_reached":false,"primary_window":{"used_percent":7,"limit_window_seconds":18000,"reset_after_seconds":600,"reset_at":1794650400},"secondary_window":{"used_percent":41.6,"limit_window_seconds":604800,"reset_after_seconds":86400}},"credits":{"has_credits":false}}`

func TestNoSignInIsNoneAndAsksNobody(t *testing.T) {
	f := newFixture(t)
	for _, a := range f.all(true, true) {
		if a.State != terminalproto.AccountNone || a.LimitsState != terminalproto.AccountLimitsNotAsked || a.Account != "" || a.Method != "" {
			t.Fatalf("an agent with no sign-in: %+v", a)
		}
	}
	if f.asked() != 0 {
		t.Fatal("a provider was asked with no sign-in")
	}
}

func TestCodexIncludesModelAllowanceAndReadsAgainAfterReset(t *testing.T) {
	f := newFixture(t)
	f.write(".codex/auth.json", codexAuth(f.now.Add(time.Hour)))
	f.codex.answer(200, `{"rate_limit":{"primary_window":{"used_percent":99,"limit_window_seconds":18000,"reset_after_seconds":60}},"additional_rate_limits":[{"normal_model_slug":"example-model","rate_limit":{"secondary_window":{"used_percent":10,"limit_window_seconds":604800}}}]}`)
	first := f.one("codex", true, false)
	if len(first.Limits) != 2 || first.Limits[1].Kind != terminalproto.AccountLimitWeek || first.Limits[1].Label != "example-model" {
		t.Fatalf("model limits: %+v", first)
	}
	f.now = f.now.Add(time.Minute)
	f.codex.answer(200, codexUsage)
	next := f.one("codex", true, false)
	if f.codex.count() != 2 || next.LimitsAt != f.now.UnixMilli() || len(next.Limits) == 0 || next.Limits[0].UsedPercent != 7 {
		t.Fatalf("refresh after reset: %+v", next)
	}
}

func TestSignInIsReadFromFilesWithoutTheNetwork(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(time.Hour)))
	f.write(".claude.json", claudeProfile)
	f.write(".codex/auth.json", codexAuth(f.now.Add(time.Hour)))
	claude, codex := f.read(false, false)
	want := terminalproto.AgentAccount{Tool: "claude", State: terminalproto.AccountSignedIn, Method: terminalproto.AccountSubscription, Account: "person@example.com", AccountKey: providerAccountKey("claude", "11111111-2222-3333-4444-555555555555"), Plan: "max", LimitsState: terminalproto.AccountLimitsNotAsked}
	if fmt.Sprint(claude) != fmt.Sprint(want) {
		t.Fatalf("claude = %+v, want %+v", claude, want)
	}
	want = terminalproto.AgentAccount{Tool: "codex", State: terminalproto.AccountSignedIn, Method: terminalproto.AccountSubscription, Account: "person@example.com", AccountKey: providerAccountKey("codex", "acct-1\x00person@example.com"), Plan: "plus", LimitsState: terminalproto.AccountLimitsNotAsked}
	if fmt.Sprint(codex) != fmt.Sprint(want) {
		t.Fatalf("codex = %+v, want %+v", codex, want)
	}
	if f.claude.count()+f.codex.count() != 0 {
		t.Fatal("a provider was asked though the allowance was not")
	}
}

func TestLimitsAreReadWithTheAgentsOwnSignIn(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(time.Hour)))
	f.write(".claude.json", claudeProfile)
	f.write(".codex/auth.json", codexAuth(f.now.Add(time.Hour)))
	f.claude.answer(200, claudeUsage)
	f.codex.answer(200, codexUsage)
	claude, codex := f.read(true, false)

	if claude.LimitsState != terminalproto.AccountLimitsRead || claude.LimitsAt != f.now.UnixMilli() {
		t.Fatalf("claude limits: %+v", claude)
	}
	wantClaude := []terminalproto.AccountLimit{
		{Kind: terminalproto.AccountLimitSession, UsedPercent: 19, ResetsAt: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC).UnixMilli()},
		{Kind: terminalproto.AccountLimitWeek, UsedPercent: 61, ResetsAt: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC).UnixMilli()},
		{Kind: terminalproto.AccountLimitWeek, Label: "Sonnet", UsedPercent: 3},
	}
	if fmt.Sprint(claude.Limits) != fmt.Sprint(wantClaude) {
		t.Fatalf("claude limits = %+v, want %+v", claude.Limits, wantClaude)
	}
	request := f.claude.last()
	if request.Method != "GET" || request.URL.Path != "/api/oauth/usage" || request.Header.Get("Authorization") != "Bearer sk-ant-oat01-"+secret || request.Header.Get("anthropic-beta") != "oauth-2025-04-20" {
		t.Fatalf("claude request: %s %s %v", request.Method, request.URL, request.Header)
	}

	wantCodex := []terminalproto.AccountLimit{
		{Kind: terminalproto.AccountLimitSession, UsedPercent: 7, ResetsAt: 1794650400000},
		{Kind: terminalproto.AccountLimitWeek, UsedPercent: 42, ResetsAt: f.now.Add(24 * time.Hour).UnixMilli()},
	}
	if codex.LimitsState != terminalproto.AccountLimitsRead || fmt.Sprint(codex.Limits) != fmt.Sprint(wantCodex) {
		t.Fatalf("codex limits = %+v (%s), want %+v", codex.Limits, codex.LimitsState, wantCodex)
	}
	request = f.codex.last()
	if request.URL.Path != "/backend-api/wham/usage" || !strings.HasPrefix(request.Header.Get("Authorization"), "Bearer ") || request.Header.Get("chatgpt-account-id") != "acct-1" {
		t.Fatalf("codex request: %s %v", request.URL, request.Header)
	}
	for _, request := range []*http.Request{f.claude.last(), f.codex.last()} {
		if request.Header.Get("User-Agent") != "reet" {
			t.Fatalf("the request does not say who is asking: %v", request.Header)
		}
	}
}

func TestFreshFiguresAnswerWithoutAskingAgain(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(24*time.Hour)))
	f.claude.answer(200, claudeUsage)
	first, _ := f.read(true, false)
	f.now = f.now.Add(4 * time.Minute)
	again, _ := f.read(true, false)
	if f.claude.count() != 1 || again.LimitsAt != first.LimitsAt || again.LimitsState != terminalproto.AccountLimitsRead {
		t.Fatalf("figures four minutes old were read again (%d requests): %+v", f.claude.count(), again)
	}
	// A person asking now gets a new read.
	refreshed, _ := f.read(true, true)
	if f.claude.count() != 2 || refreshed.LimitsAt != f.now.UnixMilli() {
		t.Fatalf("a refresh did not ask (%d requests): %+v", f.claude.count(), refreshed)
	}
	// But not twice within the floor, however often it is pressed.
	f.now = f.now.Add(10 * time.Second)
	f.read(true, true)
	if f.claude.count() != 2 {
		t.Fatalf("a refresh inside the floor asked the provider again (%d requests)", f.claude.count())
	}
	// And figures past their time are read again unprompted.
	f.now = f.now.Add(6 * time.Minute)
	f.read(true, false)
	if f.claude.count() != 3 {
		t.Fatalf("stale figures were not read again (%d requests)", f.claude.count())
	}
}

func TestAFailureKeepsTheLastFiguresAndSaysWhy(t *testing.T) {
	for status, want := range map[int]terminalproto.AccountLimitsState{
		401: terminalproto.AccountLimitsRefused, 403: terminalproto.AccountLimitsRefused,
		429: terminalproto.AccountLimitsRateLimited, 500: terminalproto.AccountLimitsFailed, 302: terminalproto.AccountLimitsFailed,
	} {
		f := newFixture(t)
		f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(24*time.Hour)))
		f.claude.answer(200, claudeUsage)
		first, _ := f.read(true, false)
		f.now = f.now.Add(10 * time.Minute)
		f.claude.answer(status, `{"error":"no"}`)
		failed, _ := f.read(true, false)
		if failed.LimitsState != want || failed.LimitsAt != first.LimitsAt || fmt.Sprint(failed.Limits) != fmt.Sprint(first.Limits) {
			t.Fatalf("status %d: %+v, want state %s with the figures of %d", status, failed, want, first.LimitsAt)
		}
		// A failure stands for a minute before an unprompted retry.
		f.now = f.now.Add(40 * time.Second)
		f.read(true, false)
		if f.claude.count() != 2 {
			t.Fatalf("status %d: retried %d seconds after failing", status, 40)
		}
		f.now = f.now.Add(30 * time.Second)
		f.claude.answer(200, claudeUsage)
		recovered, _ := f.read(true, false)
		if recovered.LimitsState != terminalproto.AccountLimitsRead || recovered.LimitsAt != f.now.UnixMilli() {
			t.Fatalf("status %d: did not recover: %+v", status, recovered)
		}
	}
}

func TestARateLimitWaitsAsLongAsTheProviderAsks(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(24*time.Hour)))
	f.claude.header.Set("Retry-After", "600")
	f.claude.answer(429, `{}`)
	f.read(true, false)
	f.now = f.now.Add(5 * time.Minute)
	limited, _ := f.read(true, true)
	if f.claude.count() != 1 || limited.LimitsState != terminalproto.AccountLimitsRateLimited {
		t.Fatalf("asked again inside the provider's wait (%d requests): %+v", f.claude.count(), limited)
	}
	f.now = f.now.Add(6 * time.Minute)
	f.read(true, false)
	if f.claude.count() != 2 {
		t.Fatalf("did not ask once the wait was over (%d requests)", f.claude.count())
	}
}

func TestAnExpiredTokenIsNeverSentAndNeverRenewed(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(10*time.Second)))
	f.write(".codex/auth.json", codexAuth(f.now.Add(-time.Hour)))
	before, _ := os.ReadFile(filepath.Join(f.home, ".claude/.credentials.json"))
	claude, codex := f.read(true, true)
	for _, a := range []terminalproto.AgentAccount{claude, codex} {
		if a.State != terminalproto.AccountSignedIn || a.LimitsState != terminalproto.AccountLimitsRenew || len(a.Limits) != 0 {
			t.Fatalf("an expired sign-in: %+v", a)
		}
	}
	if f.claude.count()+f.codex.count() != 0 {
		t.Fatal("an expired token was sent")
	}
	after, _ := os.ReadFile(filepath.Join(f.home, ".claude/.credentials.json"))
	if string(before) != string(after) {
		t.Fatal("the sign-in file was changed")
	}
}

func TestAnAPIKeyIsASignInWithNoPlan(t *testing.T) {
	f := newFixture(t)
	f.write(".codex/auth.json", fmt.Sprintf(`{"OPENAI_API_KEY":"sk-%s","tokens":null}`, secret))
	_, codex := f.read(true, true)
	if codex.State != terminalproto.AccountSignedIn || codex.Method != terminalproto.AccountAPIKey || codex.LimitsState != terminalproto.AccountLimitsUnsupported || codex.Account != "" {
		t.Fatalf("an API key: %+v", codex)
	}
	if f.codex.count() != 0 {
		t.Fatal("the provider was asked for a plan an API key does not have")
	}
}

func TestAnotherAccountDoesNotInheritFigures(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(24*time.Hour)))
	f.write(".claude.json", claudeProfile)
	f.claude.answer(200, claudeUsage)
	f.read(true, false)
	f.write(".claude.json", strings.Replace(strings.Replace(claudeProfile, "person@", "other@", 1), "11111111", "99999999", 1))
	f.now = f.now.Add(time.Minute)
	f.claude.answer(500, `{}`)
	other, _ := f.read(true, false)
	if other.Account != "other@example.com" || len(other.Limits) != 0 || other.LimitsAt != 0 || other.LimitsState != terminalproto.AccountLimitsFailed {
		t.Fatalf("a second account was shown the first one's figures: %+v", other)
	}
}

func TestMovedFoldersAreFollowed(t *testing.T) {
	moved := t.TempDir()
	f := newFixture(t, "CLAUDE_CONFIG_DIR="+filepath.Join(moved, "claude"), "CODEX_HOME="+filepath.Join(moved, "codex"))
	// The default places hold someone else's sign-in, which must not be read.
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(time.Hour)))
	f.write(".claude.json", strings.Replace(claudeProfile, "person@", "wrong@", 1))
	f.write(".codex/auth.json", codexAuth(f.now.Add(time.Hour)))
	claude, codex := f.read(false, false)
	if claude.State != terminalproto.AccountNone || codex.State != terminalproto.AccountNone {
		t.Fatalf("the default folders were read though the agents were moved: %+v %+v", claude, codex)
	}
	for rel, body := range map[string]string{"claude/.credentials.json": claudeCredentials(f.now.Add(time.Hour)), "claude/.claude.json": claudeProfile, "codex/auth.json": codexAuth(f.now.Add(time.Hour))} {
		path := filepath.Join(moved, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	claude, codex = f.read(false, false)
	if claude.Account != "person@example.com" || codex.Account != "person@example.com" {
		t.Fatalf("the moved folders were not read: %+v %+v", claude, codex)
	}
	// A folder the agent would resolve against its own working directory cannot be followed.
	relative := newFixture(t, "CLAUDE_CONFIG_DIR=claude", "CODEX_HOME=./codex")
	claude, codex = relative.read(true, false)
	if claude.State != terminalproto.AccountUnreadable || codex.State != terminalproto.AccountUnreadable {
		t.Fatalf("a relative folder: %+v %+v", claude, codex)
	}
}

func TestWhatCannotBeReadIsSaidNotGuessed(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/.credentials.json", `{"claudeAiOauth":`)
	f.write(".codex/auth.json", strings.Repeat("x", maxCredentialBytes+1))
	claude, codex := f.read(true, false)
	if claude.State != terminalproto.AccountUnreadable || codex.State != terminalproto.AccountUnreadable {
		t.Fatalf("a broken and an oversized file: %+v %+v", claude, codex)
	}
	// A folder where the file should be is not a sign-in file.
	g := newFixture(t)
	if err := os.MkdirAll(filepath.Join(g.home, ".claude/.credentials.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	claude, _ = g.read(true, false)
	if claude.State != terminalproto.AccountUnreadable {
		t.Fatalf("a folder in the file's place: %+v", claude)
	}
	// An empty sign-in is none, and so is a file that holds something else.
	h := newFixture(t)
	h.write(".claude/.credentials.json", `{"claudeAiOauth":{"accessToken":"","refreshToken":""}}`)
	h.write(".codex/auth.json", `{"OPENAI_API_KEY":null,"tokens":{"access_token":""}}`)
	claude, codex = h.read(true, false)
	if claude.State != terminalproto.AccountNone || codex.State != terminalproto.AccountNone {
		t.Fatalf("empty sign-ins: %+v %+v", claude, codex)
	}
}

func TestMacKeepsClaudeInTheKeychain(t *testing.T) {
	f := newFixture(t)
	f.reader.opts.GOOS = "darwin"
	claude, codex := f.read(true, false)
	if claude.State != terminalproto.AccountUnreadable {
		t.Fatalf("a Mac with no file was called signed out: %+v", claude)
	}
	if codex.State != terminalproto.AccountNone {
		t.Fatalf("codex on a Mac: %+v", codex)
	}
}

func TestAStrangeAnswerIsAFailureNotFigures(t *testing.T) {
	for name, body := range map[string]string{
		"not json": "<html>", "no windows": `{"five_hour":null,"seven_day":null}`, "another shape": `{"limits":[1,2]}`,
		"oversized": `{"five_hour":{"utilization":1,"resets_at":"` + strings.Repeat("x", maxUsageBytes) + `"}}`,
	} {
		f := newFixture(t)
		f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(time.Hour)))
		f.write(".codex/auth.json", codexAuth(f.now.Add(time.Hour)))
		f.claude.answer(200, body)
		f.codex.answer(200, body)
		claude, codex := f.read(true, false)
		if claude.LimitsState != terminalproto.AccountLimitsFailed || codex.LimitsState != terminalproto.AccountLimitsFailed || len(claude.Limits)+len(codex.Limits) != 0 {
			t.Fatalf("%s: %+v %+v", name, claude, codex)
		}
	}
	// Figures outside 0–100 are held to it, and a name that is not plain text is dropped.
	f := newFixture(t)
	f.write(".claude/.credentials.json", strings.Replace(claudeCredentials(f.now.Add(time.Hour)), `"max"`, `"m\u0007x"`, 1))
	f.write(".claude.json", strings.Replace(claudeProfile, "person@example.com", `per\nson@example.com`, 1))
	f.claude.answer(200, `{"five_hour":{"utilization":250,"resets_at":"soon"},"seven_day":{"utilization":-4,"resets_at":""}}`)
	claude, _ := f.read(true, false)
	if claude.Plan != "" || claude.Account != "" {
		t.Fatalf("a name with control characters was passed on: %+v", claude)
	}
	want := []terminalproto.AccountLimit{{Kind: terminalproto.AccountLimitSession, UsedPercent: 100}, {Kind: terminalproto.AccountLimitWeek, UsedPercent: 0}}
	if fmt.Sprint(claude.Limits) != fmt.Sprint(want) {
		t.Fatalf("limits = %+v, want %+v", claude.Limits, want)
	}
}

// A provider's figure outside 0 to 100 is still held to it, which hides a provider that has changed what it sends, so
// the reader says so once, in the log: the answer to the controller has no room for a note.
func TestAFigureOutsideZeroToOneHundredIsHeldToItAndSaidOncePerAgent(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(24*time.Hour)))
	f.write(".codex/auth.json", codexAuth(f.now.Add(24*time.Hour)))
	f.claude.answer(200, `{"five_hour":{"utilization":250},"seven_day":{"utilization":-4}}`)
	f.codex.answer(200, `{"rate_limit":{"primary_window":{"used_percent":140,"limit_window_seconds":18000}}}`)
	claude, codex := f.read(true, false)
	if len(claude.Limits) != 2 || claude.Limits[0].UsedPercent != 100 || claude.Limits[1].UsedPercent != 0 || len(codex.Limits) != 1 || codex.Limits[0].UsedPercent != 100 {
		t.Fatalf("figures were not held to 0 to 100: %+v %+v", claude.Limits, codex.Limits)
	}
	// Read again: both agents are asked again and clamped again, and neither is said twice.
	f.now = f.now.Add(6 * time.Minute)
	f.read(true, false)
	if f.claude.count() != 2 || f.codex.count() != 2 {
		t.Fatalf("the providers were not asked again (%d, %d)", f.claude.count(), f.codex.count())
	}
	for _, tool := range []string{"claude", "codex"} {
		if n := strings.Count(logged.String(), tool+" reported"); n != 1 {
			t.Fatalf("%s was logged %d times: %q", tool, n, logged.String())
		}
	}
	if !strings.Contains(logged.String(), "250") || !strings.Contains(logged.String(), "140") {
		t.Fatalf("the log does not say what was reported: %q", logged.String())
	}

	// A figure that only rounds to the end of the range is not outside it.
	logged.Reset()
	g := newFixture(t)
	g.write(".claude/.credentials.json", claudeCredentials(g.now.Add(24*time.Hour)))
	g.claude.answer(200, `{"five_hour":{"utilization":100.2},"seven_day":{"utilization":-0.2}}`)
	if claude, _ := g.read(true, false); len(claude.Limits) != 2 || logged.Len() != 0 {
		t.Fatalf("a rounding difference was logged: %q %+v", logged.String(), claude.Limits)
	}
}

func TestARedirectIsNotFollowedWithTheSignIn(t *testing.T) {
	elsewhere := newProvider(t)
	f := newFixture(t)
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(time.Hour)))
	f.claude.header.Set("Location", elsewhere.server.URL+"/collect")
	f.claude.answer(307, "")
	claude, _ := f.read(true, false)
	if elsewhere.count() != 0 {
		t.Fatal("the sign-in followed a redirect to another host")
	}
	if claude.LimitsState != terminalproto.AccountLimitsFailed {
		t.Fatalf("a redirect: %+v", claude)
	}
}

func TestWindowKindFollowsItsLength(t *testing.T) {
	for seconds, want := range map[float64]terminalproto.AccountLimitKind{
		0: terminalproto.AccountLimitSession, 18000: terminalproto.AccountLimitSession, 86400: terminalproto.AccountLimitDay,
		604800: terminalproto.AccountLimitWeek, 2592000: terminalproto.AccountLimitMonth,
	} {
		if got := windowKind(seconds); got != want {
			t.Errorf("windowKind(%v) = %s, want %s", seconds, got, want)
		}
	}
}

// The time a read may take is the sum of its parts: the sign-ins found side by
// side, then the providers side by side.
func TestAReadsTimeIsTheSumOfItsParts(t *testing.T) {
	if openCodeStoreWait != time.Second || toolTimeout != 2*time.Second || ReadTakesAtMost != toolTimeout+requestTimeout || ReadTakesAtMost > 11*time.Second {
		t.Fatalf("tools %s + providers %s = %s", toolTimeout, requestTimeout, ReadTakesAtMost)
	}
}

// A key's mark is the same for the same key within a process, differs for
// another key, and does not hold the key.
func TestAKeysMarkTellsKeysApartWithoutHoldingThem(t *testing.T) {
	one, other := "sk-one-"+secret, "sk-other-"+secret
	if keyMark(one) != keyMark(one) {
		t.Fatal("the same key gave two marks")
	}
	if keyMark(one) == keyMark(other) {
		t.Fatal("two keys gave the same mark")
	}
	for _, key := range []string{one, other} {
		mark := keyMark(key)
		if mark == "" || strings.Contains(mark, key) || strings.Contains(mark, secret) || strings.Contains(mark, "sk-") {
			t.Fatalf("the mark %q holds the key", mark)
		}
	}
}

// A provider's word with a control, format or line-breaking character is
// dropped whole, and so is one too long.
func TestALabelIsSafeToShowOrDropped(t *testing.T) {
	for in, want := range map[string]string{
		" person@example.com ": "person@example.com", "pro": "pro", "": "",
		"a\u2028b": "", "a\u2029b": "", "a\u202eb": "", "a\u200bb": "", "a\nb": "", "a\x00b": "", "\xff": "",
		strings.Repeat("x", 33): "",
	} {
		if got := label(in, 32); got != want {
			t.Errorf("label(%q) = %q, want %q", in, got, want)
		}
	}
}

// The package's own source holds no character a reader cannot see: every
// such character is written as an escape.
func TestTheSourceHoldsNoInvisibleCharacters(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no source", err)
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, c := range line {
				if c != '\t' && (unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || unicode.Is(unicode.Zl, c) || unicode.Is(unicode.Zp, c) || (unicode.IsSpace(c) && c != ' ')) {
					t.Errorf("%s:%d holds %U", name, i+1, c)
				}
			}
		}
	}
}

// runFor points the reader's tool runner at a table of command lines, so a
// test can stand in for the keychain, the keyring and the GitHub CLI.
func runFor(f *fixture, table map[string]string) {
	f.reader.opts.Run = func(argv []string, _ time.Duration) (string, bool) {
		out, ok := table[strings.Join(argv, " ")]
		return out, ok
	}
}

func TestCopilotIsFoundThroughTheGitHubCLI(t *testing.T) {
	f := newFixture(t)
	runFor(f, map[string]string{
		"gh auth status --hostname github.com --json hosts": `{"hosts":{"github.com":[{"login":"Octo","state":"success","tokenSource":"keyring"}]}}`,
		"gh auth token --hostname github.com --user Octo":   "gho_test_token",
	})
	f.copilot.answer(200, `{"login":"octo","copilot_plan":"individual","access_type_sku":"monthly_subscriber_quota","quota_snapshots":{"premium_interactions":{"entitlement":50,"percent_remaining":60}},"quota_reset_date":"2026-12-01"}`)
	a := f.one("copilot", true, false)
	if a.State != terminalproto.AccountSignedIn || a.Method != terminalproto.AccountSubscription || a.Account != "octo" || a.LimitsState != terminalproto.AccountLimitsRead || len(a.Limits) != 1 {
		t.Fatalf("copilot through gh: %+v", a)
	}
	if got := f.copilot.last().Header.Get("Authorization"); got != "token gho_test_token" {
		t.Fatalf("copilot request used %q", got)
	}
}

func TestCopilotFallsBackToAnOlderGitHubCLI(t *testing.T) {
	f := newFixture(t)
	runFor(f, map[string]string{
		"gh auth token --hostname github.com": "gho_old_cli",
	})
	f.copilot.answer(200, `{"login":"octo","copilot_plan":"individual","quota_snapshots":{"premium_interactions":{"entitlement":50,"percent_remaining":40}},"quota_reset_date":"2026-12-01"}`)
	if a := f.one("copilot", true, false); a.State != terminalproto.AccountSignedIn || a.LimitsState != terminalproto.AccountLimitsRead {
		t.Fatalf("copilot through an older gh: %+v", a)
	}
}

func TestClaudeKeychainSignInIsReadOnMacOS(t *testing.T) {
	f := newFixture(t)
	f.reader.opts.GOOS = "darwin"
	f.write(".claude.json", claudeProfile)
	runFor(f, map[string]string{
		"security find-generic-password -s Claude Code-credentials -w": claudeCredentials(f.now.Add(time.Hour)),
	})
	a := f.one("claude", false, false)
	if a.State != terminalproto.AccountSignedIn || a.Account != "person@example.com" || a.LimitsState != terminalproto.AccountLimitsNotAsked {
		t.Fatalf("claude from the keychain: %+v", a)
	}
	f.claude.answer(200, claudeUsage)
	if a = f.one("claude", true, false); a.LimitsState != terminalproto.AccountLimitsRead || len(a.Limits) == 0 {
		t.Fatalf("claude limits from the keychain: %+v", a)
	}
	if got := f.claude.last().Header.Get("Authorization"); got != "Bearer sk-ant-oat01-"+secret {
		t.Fatalf("claude request used %q", got)
	}
}

func TestCodexKeychainSignInIsReadOnMacOS(t *testing.T) {
	f := newFixture(t)
	f.reader.opts.GOOS = "darwin"
	runFor(f, map[string]string{
		"security find-generic-password -s Codex Auth -w": codexAuth(f.now.Add(time.Hour)),
	})
	if a := f.one("codex", false, false); a.State != terminalproto.AccountSignedIn || a.Account != "person@example.com" {
		t.Fatalf("codex from the keychain: %+v", a)
	}
}

func TestAntigravityKeyringSignInIsReadOnLinux(t *testing.T) {
	f := newFixture(t)
	runFor(f, map[string]string{
		"secret-tool lookup service gemini username antigravity": antigravityToken(f.now.Add(time.Hour)),
	})
	if a := f.one("antigravity", false, false); a.State != terminalproto.AccountSignedIn || a.Account != "person@example.com" {
		t.Fatalf("antigravity from the keyring: %+v", a)
	}
}

func TestTheLaterOfTheFileAndTheKeychainIsUsed(t *testing.T) {
	f := newFixture(t)
	f.reader.opts.GOOS = "darwin"
	f.write(".claude/.credentials.json", claudeCredentials(f.now.Add(-2*time.Hour)))
	runFor(f, map[string]string{
		"security find-generic-password -s Claude Code-credentials -w": claudeCredentials(f.now.Add(time.Hour)),
	})
	f.claude.answer(200, claudeUsage)
	if a := f.one("claude", true, false); a.LimitsState != terminalproto.AccountLimitsRead {
		t.Fatalf("claude should be read with the later keychain token: %+v", a)
	}
	// The file is the later one, so the keychain is not used.
	f2 := newFixture(t)
	f2.reader.opts.GOOS = "darwin"
	f2.write(".claude/.credentials.json", claudeCredentials(f2.now.Add(time.Hour)))
	runFor(f2, map[string]string{
		"security find-generic-password -s Claude Code-credentials -w": claudeCredentials(f2.now.Add(-2 * time.Hour)),
	})
	f2.claude.answer(200, claudeUsage)
	if a := f2.one("claude", true, false); a.LimitsState != terminalproto.AccountLimitsRead {
		t.Fatalf("claude should be read with the later file token: %+v", a)
	}
}
