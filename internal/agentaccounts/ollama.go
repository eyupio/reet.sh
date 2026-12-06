package agentaccounts

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// The Ollama app answers for the account it is signed in to, on its own
	// local address, and signs the request to Ollama Cloud itself.
	ollamaLocalURL = "http://127.0.0.1:11434"
	ollamaCloudURL = "https://ollama.com"
)

// ollama finds this machine's Ollama Cloud sign-in: the Ollama app's own key
// (~/.ollama/id_ed25519, which the app uses and this package never reads), or
// an OLLAMA_API_KEY in the connector's environment. The app's key is there
// whether or not it is signed in; asking the app says which.
func (r *Reader) ollama() signIn {
	out := signIn{account: terminalproto.AgentAccount{Tool: terminalproto.OllamaAccountTool, State: terminalproto.AccountNone}, ask: askOllama}
	key := strings.TrimSpace(r.env("OLLAMA_API_KEY"))
	if len(key) > maxCredentialBytes || strings.ContainsAny(key, "\r\n") {
		out.account.State = terminalproto.AccountUnreadable
		return out
	}
	local := ""
	if dir, _, ok := r.folder("", ".ollama"); ok {
		if info, err := os.Stat(filepath.Join(dir, "id_ed25519")); err == nil && info.Mode().IsRegular() {
			local = r.ollamaLocal()
		}
	}
	if key == "" && local == "" {
		return out
	}
	out.account.State, out.account.Method = terminalproto.AccountSignedIn, terminalproto.AccountSubscription
	// accountID carries the app's address, not an id: empty means ask the cloud only.
	out.token, out.accountID = key, local
	out.identity = "ollama\x00" + local + "\x00" + keyMark(key)
	return out
}

// ollamaLocal is the Ollama app's address: OLLAMA_HOST when it names this
// machine, else the default. An app on another machine is not asked: its
// sign-in is that machine's.
func (r *Reader) ollamaLocal() string {
	if r.opts.OllamaLocalURL != "" {
		return r.opts.OllamaLocalURL
	}
	host := strings.TrimSpace(r.env("OLLAMA_HOST"))
	if host == "" {
		return ollamaLocalURL
	}
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	u, err := url.Parse(host)
	if err != nil || u.Scheme != "http" {
		return ""
	}
	name, port := u.Hostname(), u.Port()
	if ip := net.ParseIP(name); name != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return ""
	}
	if port == "" {
		port = "11434"
	}
	return "http://" + net.JoinHostPort(name, port)
}

func askOllama(ctx context.Context, r *Reader, s signIn) allowance {
	var out allowance
	if s.accountID != "" {
		// No Authorization: the app signs with its own key and drops ours.
		got := r.send(ctx, http.MethodGet, s.accountID+"/api/balance", "", nil, nil)
		switch {
		case got.state == terminalproto.AccountLimitsRead:
			out = ollamaAllowance(r, got.body)
			out.plan, out.account = r.ollamaWho(ctx, s.accountID)
			return out
		case got.status == http.StatusNotFound:
			// An app from before it answered for the balance.
			out = allowance{state: terminalproto.AccountLimitsUnsupported}
		default:
			out = allowance{state: got.state, wait: got.wait}
		}
		if s.token == "" {
			return out
		}
	}
	body, state, wait := r.get(ctx, r.opts.OllamaCloudURL+"/api/balance", s.token, nil)
	if state != terminalproto.AccountLimitsRead {
		return allowance{state: state, wait: wait}
	}
	return ollamaAllowance(r, body)
}

// ollamaWho asks the app whose account it is signed in to. No answer is no
// name; the figures stand without one.
func (r *Reader) ollamaWho(ctx context.Context, local string) (plan, account string) {
	got := r.send(ctx, http.MethodPost, local+"/api/me", "", nil, nil)
	var who struct {
		Email string `json:"email"`
		Name  string `json:"name"`
		Plan  string `json:"plan"`
	}
	if got.state != terminalproto.AccountLimitsRead || json.Unmarshal(got.body, &who) != nil {
		return "", ""
	}
	if account = label(who.Email, 128); account == "" {
		account = label(who.Name, 128)
	}
	return label(strings.ToLower(who.Plan), 32), account
}

// ollamaAllowance reads Ollama Cloud's balance: a plan with included credits
// (what is left of the period's allowance) or one with session and weekly
// windows. Purchased credits are a sum of money with no allowance to be a
// share of, and the answer carries percentages only, so they are left out.
func ollamaAllowance(r *Reader, body []byte) allowance {
	type window struct {
		Percent *float64 `json:"remaining_percent"`
		Reset   string   `json:"resets_at"`
	}
	var doc struct {
		Included *struct {
			Balance   *float64 `json:"balance_usd"`
			Allowance *float64 `json:"allowance_usd"`
			Period    *struct {
				Until string `json:"until"`
			} `json:"period"`
			Session *window `json:"session"`
			Weekly  *window `json:"weekly"`
		} `json:"included"`
	}
	if json.Unmarshal(body, &doc) != nil || doc.Included == nil {
		return allowance{state: terminalproto.AccountLimitsFailed}
	}
	i := doc.Included
	var limits []terminalproto.AccountLimit
	add := func(kind terminalproto.AccountLimitKind, w *window) {
		if w != nil && w.Percent != nil && *w.Percent >= 0 && *w.Percent <= 100 {
			limits = append(limits, terminalproto.AccountLimit{Kind: kind, UsedPercent: r.percent("ollama", 100-*w.Percent), ResetsAt: rfc3339Millis(w.Reset)})
		}
	}
	add(terminalproto.AccountLimitSession, i.Session)
	add(terminalproto.AccountLimitWeek, i.Weekly)
	if i.Balance != nil && i.Allowance != nil && *i.Balance >= 0 && *i.Allowance > 0 {
		credits := terminalproto.AccountLimit{Kind: terminalproto.AccountLimitMonth, Label: "Included credits", UsedPercent: r.percent("ollama", 100*(*i.Allowance-*i.Balance) / *i.Allowance)}
		if i.Period != nil {
			credits.ResetsAt = rfc3339Millis(i.Period.Until)
		}
		limits = append(limits, credits)
	}
	if len(limits) == 0 {
		// Purchased credits only: no plan with limits to read.
		return allowance{state: terminalproto.AccountLimitsUnsupported}
	}
	return allowance{limits: limits, state: terminalproto.AccountLimitsRead}
}
