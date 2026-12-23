package agentaccounts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"

	// OpenCode 2 keeps its sign-in in SQLite; the driver is the pure-Go one
	// the rest of reet already uses.
	_ "modernc.org/sqlite"
)

const (
	// openCodeStoreBusy is how long, in milliseconds, reading OpenCode's own
	// store waits for OpenCode to finish a write.
	openCodeStoreBusy = "250"
	// openCodeStoreWait bounds the whole read of the store. It is part of
	// ReadTakesAtMost.
	openCodeStoreWait = time.Second
)

// OpenCode Console uses the opencode integration for a workspace sign-in.
// Older OpenCode installs have a separate Go key and a Console key.
var openCodeIntegrations = []string{"opencode-go", "opencode"}

// OpenCodeProvider is a provider OpenCode is signed in to with an API key: the variable OpenCode reads the key from,
// the provider as people know it, and as OpenCode does. Also are other variables it reads the same key from.
type OpenCodeProvider struct {
	Key, Name string
	IDs, Also []string
}

// OpenCodeProviders are those whose key reet can take from OpenCode's own sign-in, named as OpenCode 1.19.5 has them.
// Anthropic and OpenAI are not here: Claude Code and Codex are signed in with the same names.
var OpenCodeProviders = []OpenCodeProvider{
	{"OLLAMA_API_KEY", "Ollama Cloud", []string{"ollama-cloud"}, nil},
	{"OPENCODE_API_KEY", "OpenCode", openCodeIntegrations, nil},
	{"OPENROUTER_API_KEY", "OpenRouter", []string{"openrouter"}, nil},
	{"GOOGLE_GENERATIVE_AI_API_KEY", "Google", []string{"google"}, []string{"GOOGLE_API_KEY", "GEMINI_API_KEY"}},
	{"GROQ_API_KEY", "Groq", []string{"groq"}, nil},
	{"DEEPSEEK_API_KEY", "DeepSeek", []string{"deepseek"}, nil},
	{"XAI_API_KEY", "xAI", []string{"xai"}, nil},
	{"MISTRAL_API_KEY", "Mistral", []string{"mistral"}, nil},
}

// OpenCodeKey is the API key this machine's OpenCode uses for p, or nothing. A browser sign-in is not one, nor is a
// key for a server of the person's own.
func (r *Reader) OpenCodeKey(p OpenCodeProvider) string {
	credential, err := r.openCodeCredential(p.IDs)
	if err != nil {
		return ""
	}
	key := credential.token()
	if key == "" {
		key = r.openCodeEnv(p)
	} else if credential.Type == "oauth" || !supportedOpenCodeOrigin(credential.Metadata.Server) {
		return ""
	}
	return strings.TrimSpace(key)
}

// OpenCodeSignedIn is whether OpenCode has any sign-in for p, a browser one or a key in its settings too. One that
// cannot be read may be there.
func (r *Reader) OpenCodeSignedIn(p OpenCodeProvider) bool {
	credential, err := r.openCodeCredential(p.IDs)
	return err != nil || credential.token() != "" || r.openCodeEnv(p) != "" || r.openCodeSettingsKey()
}

// openCodeSettingsKey is whether OpenCode's settings, the user's or the machine's, hold an API key.
// shortcut: it does not say which provider's, as the files may hold comments; parse them if that lets too much by.
func (r *Reader) openCodeSettingsKey() bool {
	dir, _, ok := r.folder("XDG_CONFIG_HOME", ".config")
	if !ok {
		return true
	}
	dir = filepath.Join(dir, "opencode")
	for _, path := range []string{filepath.Join(dir, "config.json"), filepath.Join(dir, "opencode.json"), filepath.Join(dir, "opencode.jsonc"),
		"/etc/opencode/opencode.json", "/etc/opencode/opencode.jsonc"} {
		b, err := readFile(path, 1<<20)
		if err != nil && !errors.Is(err, os.ErrNotExist) || bytes.Contains(b, []byte(`"apiKey"`)) {
			return true
		}
	}
	return false
}

// openCodeEnv is p's key in the environment, under the first of its names that is set.
func (r *Reader) openCodeEnv(p OpenCodeProvider) string {
	for _, name := range append([]string{p.Key}, p.Also...) {
		if key := r.env(name); key != "" {
			return key
		}
	}
	return ""
}

type openCodeCredential struct {
	Type     string `json:"type"`
	Key      string `json:"key"`
	Access   string `json:"access"`
	Expires  int64  `json:"expires"`
	Metadata struct {
		Server    string `json:"server"`
		AccountID string `json:"accountID"`
		Email     string `json:"email"`
		OrgID     string `json:"orgID"`
		OrgName   string `json:"orgName"`
	} `json:"metadata"`
}

func (c openCodeCredential) token() string {
	switch c.Type {
	case "oauth":
		return c.Access
	case "api", "key":
		return c.Key
	}
	return ""
}

// openCode reads OpenCode's key for its own models (OpenCode Zen, and the Go
// plan on top of it). Its folder is opencode in $XDG_DATA_HOME, or in
// ~/.local/share. The key comes from the first of:
//
//   - OpenCode 2's store, opencode.db in that folder or the file OPENCODE_DB
//     names, when it has both the session_v2 and the credential tables. Its
//     auth.json is then out of date and is not read.
//   - auth.json in that folder.
//   - OPENCODE_API_KEY in the connector's own environment.
//
// A key is a sign-in to a plan only if the provider says so: until it is
// asked the account has no name or plan, and when it answers that the key has
// no Go plan there is nothing to show.
func (r *Reader) openCode() signIn {
	out := signIn{account: terminalproto.AgentAccount{Tool: "opencode", State: terminalproto.AccountNone}, ask: askOpenCode}
	credential, err := r.openCodeCredential(openCodeIntegrations)
	if err != nil {
		out.account.State = terminalproto.AccountUnreadable
		return out
	}
	if credential.token() == "" {
		credential = openCodeCredential{Type: "key", Key: strings.TrimSpace(r.env("OPENCODE_API_KEY"))}
	}
	key := credential.token()
	if key == "" || len(key) > maxCredentialBytes {
		return out
	}
	metadata := credential.Metadata
	if !supportedOpenCodeOrigin(metadata.Server) || (metadata.OrgID != "" && !validHeaderValue(metadata.OrgID)) {
		out.account.State = terminalproto.AccountUnreadable
		return out
	}
	out.account.State, out.account.Method = terminalproto.AccountSignedIn, terminalproto.AccountSubscription
	out.token, out.accountID = key, metadata.OrgID
	out.account.Account = label(strings.Trim(strings.Join([]string{metadata.Email, metadata.OrgName}, " · "), " ·"), 128)
	if credential.Expires > 0 {
		out.expires = time.UnixMilli(credential.Expires)
	}
	if metadata.AccountID != "" && metadata.OrgID != "" {
		out.account.AccountKey = providerAccountKey("opencode", metadata.AccountID+"\x00"+metadata.OrgID)
	}
	out.identity = "opencode\x00" + metadata.OrgID + "\x00" + keyMark(key)
	return out
}

// openCodeCredential is what OpenCode keeps for the first of integrations it is signed in to: in OpenCode 2's store,
// or in auth.json where there is none.
func (r *Reader) openCodeCredential(integrations []string) (openCodeCredential, error) {
	dir, _, ok := r.folder("XDG_DATA_HOME", filepath.Join(".local", "share"))
	if !ok {
		return openCodeCredential{}, errUnreadable
	}
	dir = filepath.Join(dir, "opencode")
	db := filepath.Join(dir, "opencode.db")
	if named := r.env("OPENCODE_DB"); named != "" {
		if !filepath.IsAbs(named) {
			return openCodeCredential{}, errUnreadable
		}
		db = filepath.Clean(named)
	}
	credential, store, err := openCodeStoreCredential(db, integrations)
	if err != nil || store {
		return credential, err
	}
	return openCodeAuthCredential(filepath.Join(dir, "auth.json"), integrations)
}

// Credentials for a custom Console server stay with that server.
func supportedOpenCodeOrigin(server string) bool {
	if server == "" {
		return true
	}
	u, err := url.Parse(server)
	return err == nil && u.Scheme == "https" && u.User == nil && (u.Host == "opencode.ai" || u.Host == "console.opencode.ai")
}

// openCodeStoreCredential reads a credential from OpenCode 2's store. store is
// false when there is no such store there: no file, or a database without
// OpenCode 2's tables (an older OpenCode's). An error is a store that is
// there but cannot be read.
func openCodeStoreCredential(path string, integrations []string) (credential openCodeCredential, store bool, err error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return credential, false, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return credential, false, errUnreadable
	}
	ctx, cancel := context.WithTimeout(context.Background(), openCodeStoreWait)
	defer cancel()
	// Opened read-only and never written. While OpenCode has the store open
	// in WAL mode its -wal and -shm files are there and are shared with it;
	// otherwise the store is opened immutable, so not even those are made.
	query := url.Values{"_pragma": {"busy_timeout(" + openCodeStoreBusy + ")"}}
	query.Set("mode", "ro")
	if !exists(path+"-wal") || !exists(path+"-shm") {
		query.Set("immutable", "1")
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return credential, false, errUnreadable
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var tables int
	if err := db.QueryRowContext(ctx, `select count(*) from sqlite_master where type = 'table' and name in ('session_v2', 'credential')`).Scan(&tables); err != nil {
		return credential, false, errUnreadable
	}
	if tables != 2 {
		return credential, false, nil
	}
	// Prefer a Console sign-in with an explicit workspace over an older
	// unscoped Go key. Preserve the old Go-first ordering for plain keys.
	var first openCodeCredential
	for _, integration := range integrations {
		var value sql.NullString
		err := db.QueryRowContext(ctx, `select value from credential where integration_id = ? order by active desc, time_created desc, id desc limit 1`, integration).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil || len(value.String) > maxCredentialBytes {
			return openCodeCredential{}, true, errUnreadable
		}
		var candidate openCodeCredential
		if json.Unmarshal([]byte(value.String), &candidate) != nil {
			if first.token() != "" {
				return first, true, nil
			}
			return openCodeCredential{}, true, errUnreadable
		}
		if candidate.token() == "" {
			continue
		}
		if candidate.Metadata.OrgID != "" && supportedOpenCodeOrigin(candidate.Metadata.Server) {
			return candidate, true, nil
		}
		if first.token() == "" {
			first = candidate
		}
	}
	return first, true, nil
}

// openCodeAuthCredential reads the older OpenCode auth.json.
func openCodeAuthCredential(path string, integrations []string) (openCodeCredential, error) {
	data, err := readFile(path, maxCredentialBytes)
	if errors.Is(err, os.ErrNotExist) {
		return openCodeCredential{}, nil
	}
	var file map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &file) != nil {
		return openCodeCredential{}, errUnreadable
	}
	for _, integration := range integrations {
		var entry openCodeCredential
		if raw, ok := file[integration]; ok && json.Unmarshal(raw, &entry) == nil && entry.token() != "" {
			return entry, nil
		}
	}
	return openCodeCredential{}, nil
}

// askOpenCode reads the allowance of an OpenCode Go plan: its rolling
// (session), weekly and monthly windows, each a used percentage and the time it
// starts again. A key without a Go plan is refused with 403, which says there
// is no plan to read rather than that the key is bad.
func askOpenCode(ctx context.Context, r *Reader, s signIn) allowance {
	headers := map[string]string{}
	if s.accountID != "" {
		headers["x-opencode-org-id"] = s.accountID
	}
	got := r.send(ctx, http.MethodGet, r.opts.OpenCodeUsageURL, "Bearer "+s.token, nil, headers)
	if got.status == http.StatusForbidden {
		return allowance{state: terminalproto.AccountLimitsUnsupported}
	}
	if got.state != terminalproto.AccountLimitsRead {
		return allowance{state: got.state, wait: got.wait}
	}
	type window struct {
		Percent  *float64        `json:"percent"`
		ResetsAt json.RawMessage `json:"resetsAt"`
	}
	var doc struct {
		Plan  *string `json:"plan"`
		Usage *struct {
			Rolling *window `json:"rolling"`
			Weekly  *window `json:"weekly"`
			Monthly *window `json:"monthly"`
		} `json:"usage"`
	}
	if json.Unmarshal(got.body, &doc) != nil || doc.Usage == nil {
		return allowance{state: terminalproto.AccountLimitsFailed}
	}
	var limits []terminalproto.AccountLimit
	add := func(w *window, kind terminalproto.AccountLimitKind) {
		if w == nil || w.Percent == nil {
			return
		}
		limits = append(limits, terminalproto.AccountLimit{Kind: kind, UsedPercent: r.percent("opencode", *w.Percent), ResetsAt: resetTime(w.ResetsAt)})
	}
	add(doc.Usage.Rolling, terminalproto.AccountLimitSession)
	add(doc.Usage.Weekly, terminalproto.AccountLimitWeek)
	add(doc.Usage.Monthly, terminalproto.AccountLimitMonth)
	if len(limits) == 0 {
		return allowance{state: terminalproto.AccountLimitsFailed}
	}
	plan := "go"
	if doc.Plan != nil {
		plan = label(strings.ToLower(*doc.Plan), 32)
	}
	return allowance{limits: limits, state: terminalproto.AccountLimitsRead, plan: plan}
}

// resetTime reads when a window starts again, in milliseconds: a time in
// RFC 3339, or a number of seconds or milliseconds since 1970. Anything else
// is zero, "not said".
func resetTime(raw json.RawMessage) int64 {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return rfc3339Millis(text)
	}
	var number float64
	if json.Unmarshal(raw, &number) != nil || number <= 0 {
		return 0
	}
	switch {
	case number < 1e11: // seconds
		return int64(number) * 1000
	case number < 1e14: // milliseconds
		return int64(number)
	}
	return 0
}

// exists is true for a path that is there, of whatever kind.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
