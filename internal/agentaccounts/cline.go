package agentaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// cline finds the connector user's Cline service sign-in. An API key issued by
// Cline can carry a ClinePass subscription. Keys for other providers cannot.
func (r *Reader) cline() signIn {
	out := signIn{account: terminalproto.AgentAccount{Tool: "cline", State: terminalproto.AccountNone}, ask: askCline}
	token := strings.TrimSpace(r.env("CLINE_API_KEY"))
	if token == "" {
		token = strings.TrimSpace(r.env("CLINEPASS_API_KEY"))
	}
	if token == "" {
		var err error
		token, err = r.clineCredential()
		if err != nil {
			out.account.State = terminalproto.AccountUnreadable
			return out
		}
	}
	if token == "" {
		return out
	}
	if len(token) > maxCredentialBytes || strings.ContainsAny(token, "\r\n") {
		out.account.State = terminalproto.AccountUnreadable
		return out
	}
	out.account.State, out.account.Method = terminalproto.AccountSignedIn, terminalproto.AccountSubscription
	out.token, out.identity = token, "cline\x00"+keyMark(token)
	if access, oauth := strings.CutPrefix(token, "workos:"); oauth {
		var claims struct {
			Subject string `json:"sub"`
			Org     string `json:"org_id"`
			Expiry  int64  `json:"exp"`
		}
		if jwtClaims(access, &claims) {
			if claims.Subject != "" {
				out.account.AccountKey = providerAccountKey("cline", claims.Subject+"\x00"+claims.Org)
			}
			if claims.Expiry > 0 {
				out.expires = time.Unix(claims.Expiry, 0)
			}
		}
	}
	return out
}

func (r *Reader) clineCredential() (string, error) {
	path := strings.TrimSpace(r.env("CLINE_PROVIDER_SETTINGS_PATH"))
	if path == "" {
		dataDir := strings.TrimSpace(r.env("CLINE_DATA_DIR"))
		if dataDir == "" {
			root, _, ok := r.folder("CLINE_DIR", ".cline")
			if !ok {
				return "", errUnreadable
			}
			dataDir = filepath.Join(root, "data")
		}
		path = filepath.Join(dataDir, "settings", "providers.json")
	}
	if !filepath.IsAbs(path) {
		return "", errUnreadable
	}
	body, err := readFile(path, maxCredentialBytes)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc struct {
		Providers struct {
			Cline struct {
				Settings struct {
					APIKey string `json:"apiKey"`
					Auth   struct {
						AccessToken string `json:"accessToken"`
						APIKey      string `json:"apiKey"`
					} `json:"auth"`
				} `json:"settings"`
			} `json:"cline"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", errUnreadable
	}
	settings := doc.Providers.Cline.Settings
	if token := strings.TrimSpace(settings.Auth.AccessToken); token != "" {
		return "workos:" + strings.TrimPrefix(token, "workos:"), nil
	}
	if key := strings.TrimSpace(settings.APIKey); key != "" {
		return key, nil
	}
	return strings.TrimSpace(settings.Auth.APIKey), nil
}

func askCline(ctx context.Context, r *Reader, s signIn) allowance {
	body, state, wait := r.get(ctx, r.opts.ClineUsageURL, s.token, nil)
	if state != terminalproto.AccountLimitsRead {
		return allowance{state: state, wait: wait}
	}
	var doc struct {
		Success bool `json:"success"`
		Data    struct {
			Limits *[]struct {
				Type        string          `json:"type"`
				PercentUsed *float64        `json:"percentUsed"`
				ResetsAt    json.RawMessage `json:"resetsAt"`
			} `json:"limits"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &doc) != nil || !doc.Success || doc.Data.Limits == nil {
		return allowance{state: terminalproto.AccountLimitsFailed}
	}
	if len(*doc.Data.Limits) == 0 {
		return allowance{state: terminalproto.AccountLimitsUnsupported}
	}
	kinds := map[string]terminalproto.AccountLimitKind{
		"five_hour": terminalproto.AccountLimitSession, "weekly": terminalproto.AccountLimitWeek, "monthly": terminalproto.AccountLimitMonth,
	}
	windows := map[terminalproto.AccountLimitKind]terminalproto.AccountLimit{}
	for _, w := range *doc.Data.Limits {
		kind, known := kinds[w.Type]
		if !known || w.PercentUsed == nil || *w.PercentUsed < 0 || *w.PercentUsed > 100 {
			continue
		}
		windows[kind] = terminalproto.AccountLimit{Kind: kind, UsedPercent: r.percent("cline", *w.PercentUsed), ResetsAt: resetTime(w.ResetsAt)}
	}
	var limits []terminalproto.AccountLimit
	for _, kind := range []terminalproto.AccountLimitKind{terminalproto.AccountLimitSession, terminalproto.AccountLimitWeek, terminalproto.AccountLimitMonth} {
		if w, ok := windows[kind]; ok {
			limits = append(limits, w)
		}
	}
	if len(limits) == 0 {
		return allowance{state: terminalproto.AccountLimitsFailed}
	}
	return allowance{limits: limits, state: terminalproto.AccountLimitsRead, plan: "ClinePass"}
}
