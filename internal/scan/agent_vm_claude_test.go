package scan

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
