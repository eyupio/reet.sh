package scan

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// claudeSignInService answers a sign-in code with a subscription token, as Claude's own does.
func claudeSignInService(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got map[string]string
		json.NewDecoder(r.Body).Decode(&got)
		if got["code"] != "the-code" && got["grant_type"] != "refresh_token" {
			http.Error(w, "{}", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "sk-ant-oat01-" + strings.Repeat("a1B2", 20),
			"refresh_token": "sk-ant-ort01-" + strings.Repeat("c3D4", 20), "expires_in": 28800, "scope": "user:inference user:profile"})
	}))
	t.Cleanup(srv.Close)
	old := vmClaudeTokenURL
	vmClaudeTokenURL = srv.URL
	t.Cleanup(func() { vmClaudeTokenURL = old })
}

func TestClaudeSignInNeedsTheFence(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	typed(t, "the-code\n")
	if out, err := vm(t, config, "signin", "claude"); err == nil || !strings.Contains(err.Error(), "reet agent vm fence on") {
		t.Fatalf("out %q err %v", out, err)
	}
	if vmClaudeSignedIn(config) {
		t.Fatal("signed in unfenced")
	}
}

func TestClaudeSignInIsKeptHereAndReplacesAHandedClaudeSignIn(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	typed(t, "sk-ant-api03-hidden-value-0123456789\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	vmOK(t, config, "fence", "on")
	typed(t, "the-code\n")
	out := vmOK(t, config, "signin", "claude")
	if !strings.Contains(out, "https://claude.ai/oauth/authorize?") ||
		!strings.Contains(out, "ANTHROPIC_API_KEY is no longer handed to VMs: Claude Code in a VM is signed in one way at a time.\n") ||
		!strings.HasSuffix(out, "Signed in to Claude. Each VM started from now on is signed in with it, and this machine renews it.\n") {
		t.Fatalf("said %q", out)
	}
	if strings.Contains(out, "sk-ant-oat01") || strings.Contains(out, "sk-ant-ort01") {
		t.Fatal("a token was shown")
	}
	if s := vmSettingsOf(t, config); len(s.SignIns) != 0 || !vmClaudeSignedIn(config) {
		t.Fatalf("handed %v, signed in %v", s.SignIns, vmClaudeSignedIn(config))
	}
	if out := vmOK(t, config, "status"); !strings.Contains(out, "Sign-ins handed to each VM: CLAUDE_CODE_OAUTH_TOKEN (signed in here)\n") {
		t.Fatalf("status %q", out)
	}

	// A key handed by name signs it out, and so does removing the name.
	typed(t, "sk-ant-api03-hidden-value-0123456789\n")
	if out := vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY"); !strings.Contains(out, "The Claude sign-in made on this machine is signed out") || vmClaudeSignedIn(config) {
		t.Fatalf("set said %q", out)
	}
	typed(t, "the-code\n")
	vmOK(t, config, "signin", "claude")
	vmOK(t, config, "signin", "remove", "CLAUDE_CODE_OAUTH_TOKEN")
	if vmClaudeSignedIn(config) {
		t.Fatal("remove left the sign-in")
	}
}

func TestAWrongClaudeCodeKeepsNothing(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	vmOK(t, config, "fence", "on")
	typed(t, "not-the-code\n")
	if _, err := vm(t, config, "signin", "claude"); err == nil || !strings.HasPrefix(err.Error(), "Not signed in: ") {
		t.Fatalf("err %v", err)
	}
	if vmClaudeSignedIn(config) {
		t.Fatal("kept a refused sign-in")
	}
}

func TestAFencedStartHandsTheClaudeSignInAsALiveStandIn(t *testing.T) {
	config, _ := vmMachine(t)
	claudeSignInService(t)
	vmOK(t, config, "fence", "on")
	typed(t, "the-code\n")
	vmOK(t, config, "signin", "claude")
	s := vmSettingsOf(t, config)
	cfg, handed, err := s.egressConfig("reet.example:443", nil, nil, time.Now())
	if err == nil {
		err = withClaudeLogin(config, s, &cfg, handed, nil)
	}
	if err != nil || len(cfg.Rules.Keys) != 1 {
		t.Fatalf("keys %d, %v", len(cfg.Rules.Keys), err)
	}
	k := cfg.Rules.Keys[0]
	if k.Name != "CLAUDE_CODE_OAUTH_TOKEN" || k.Real != "" || k.Live != vmClaudeLogin(config).Path || !filepath.IsAbs(k.Live) ||
		!strings.HasPrefix(k.Fake, "sk-ant-oat01-") || len(k.Routes) != 3 {
		t.Fatalf("key %+v", k)
	}
	if handed["CLAUDE_CODE_OAUTH_TOKEN"] != k.Fake || handed["REET_CLAUDE_SCOPES"] != "user:inference user:profile" {
		t.Fatalf("handed %v", handed)
	}
	if raw, _ := json.Marshal(cfg); strings.Contains(string(raw), "a1B2a1B2") || strings.Contains(string(raw), "c3D4c3D4") {
		t.Fatal("the egress configuration holds the sign-in's tokens")
	}

	// A Claude key handed by name wins: the sign-in made here was signed out when it was set.
	typed(t, "sk-ant-api03-hidden-value-0123456789\n")
	vmOK(t, config, "signin", "set", "ANTHROPIC_API_KEY")
	s = vmSettingsOf(t, config)
	cfg, handed, _ = s.egressConfig("reet.example:443", nil, nil, time.Now())
	withClaudeLogin(config, s, &cfg, handed, nil)
	if _, ok := handed["CLAUDE_CODE_OAUTH_TOKEN"]; ok || len(cfg.Rules.Keys) != 1 || cfg.Rules.Keys[0].Name != "ANTHROPIC_API_KEY" {
		t.Fatalf("handed %v", handed)
	}
}
