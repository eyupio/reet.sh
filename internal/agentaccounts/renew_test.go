package agentaccounts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (f *fixture) file(rel string) map[string]json.RawMessage {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.home, rel))
	var doc map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &doc) != nil {
		f.t.Fatalf("%s: %v %s", rel, err, data)
	}
	return doc
}

// A Claude Code sign-in that has run out is renewed as Claude Code renews
// it, saved where Claude Code keeps it with everything else left alone, and
// then used: the page shows figures on a machine where the agent has not run.
func TestClaudeSignInIsRenewedAndSavedBack(t *testing.T) {
	f := newFixture(t)
	old := strings.Replace(claudeCredentials(f.now.Add(-time.Hour)), `{"claudeAiOauth"`, `{"mcpOAuth":{"kept":true},"claudeAiOauth"`, 1)
	f.write(".claude/.credentials.json", old)
	f.write(".claude.json", claudeProfile)
	f.claudeToken.answer(200, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600,"scope":"user:inference user:profile"}`)
	f.claude.answer(200, claudeUsage)

	got, _ := f.read(true, false)
	if got.LimitsState != terminalproto.AccountLimitsRead || len(got.Limits) == 0 {
		t.Fatalf("not read after a renewal: %+v", got)
	}
	asked := f.claudeToken.last()
	var sent map[string]string
	if json.Unmarshal([]byte(f.claudeToken.bodies[0]), &sent) != nil || sent["grant_type"] != "refresh_token" || sent["refresh_token"] != "sk-ant-ort01-"+secret ||
		sent["client_id"] != claudeClientID || sent["scope"] != "user:inference" || asked.Header.Get("Authorization") != "" || asked.Method != "POST" {
		t.Fatalf("renewal request: %v", sent["grant_type"])
	}
	if f.claude.last().Header.Get("Authorization") != "Bearer new-access" {
		t.Fatal("the allowance was not asked with the renewed token")
	}
	doc := f.file(".claude/.credentials.json")
	var oauth struct {
		AccessToken, RefreshToken, SubscriptionType string
		ExpiresAt                                   int64
		Scopes                                      []string
	}
	if json.Unmarshal(doc["claudeAiOauth"], &oauth) != nil || oauth.AccessToken != "new-access" || oauth.RefreshToken != "new-refresh" ||
		oauth.ExpiresAt != f.now.Add(time.Hour).UnixMilli() || oauth.SubscriptionType != "max" || len(oauth.Scopes) != 2 || !strings.Contains(string(doc["mcpOAuth"]), `"kept": true`) {
		t.Fatalf("saved sign-in: %s", doc["claudeAiOauth"])
	}
	info, _ := os.Stat(filepath.Join(f.home, ".claude/.credentials.json"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("saved with mode %v", info.Mode().Perm())
	}
	for _, left := range []string{".claude/.oauth_refresh.lock", ".claude.lock"} {
		if _, err := os.Stat(filepath.Join(f.home, left)); err == nil {
			t.Fatalf("%s was left behind", left)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(f.home, ".claude")); len(entries) != 1 {
		t.Fatalf("files left beside the sign-in: %v", entries)
	}
}

// While Claude Code holds its renewal lock it is renewing itself: reet
// spends nothing and says the sign-in has run out, as before.
func TestClaudeIsNotRenewedWhileClaudeCodeRenews(t *testing.T) {
	f := newFixture(t)
	before := claudeCredentials(f.now.Add(-time.Hour))
	f.write(".claude/.credentials.json", before)
	if err := os.Mkdir(filepath.Join(f.home, ".claude/.oauth_refresh.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.claudeToken.answer(200, `{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600}`)
	got, _ := f.read(true, false)
	after, _ := os.ReadFile(filepath.Join(f.home, ".claude/.credentials.json"))
	if got.LimitsState != terminalproto.AccountLimitsRenew || f.claudeToken.count() != 0 || string(after) != before {
		t.Fatalf("renewed under another's lock: %+v", got)
	}
}

// A renewal the provider refuses is never tried again with that token, and
// the file is left exactly as it was.
func TestARefusedRenewalIsNotRepeated(t *testing.T) {
	f := newFixture(t)
	before := claudeCredentials(f.now.Add(-time.Hour))
	f.write(".claude/.credentials.json", before)
	f.claudeToken.answer(400, `{"error":"invalid_grant"}`)
	for range 3 {
		if got, _ := f.read(true, true); got.LimitsState != terminalproto.AccountLimitsRenew {
			t.Fatalf("%+v", got)
		}
		f.now = f.now.Add(time.Hour)
	}
	after, _ := os.ReadFile(filepath.Join(f.home, ".claude/.credentials.json"))
	if f.claudeToken.count() != 1 || string(after) != before || f.claude.count() != 0 {
		t.Fatalf("asked %d times", f.claudeToken.count())
	}
}

// Codex's sign-in is renewed the way Codex renews it: what the answer
// carries replaces what was there, last_refresh is stamped, the rest stays.
func TestCodexSignInIsRenewedAndSavedBack(t *testing.T) {
	f := newFixture(t)
	f.write(".codex/auth.json", codexAuth(f.now.Add(-time.Hour)))
	access := jwt(map[string]any{"exp": f.now.Add(time.Hour).Unix()})
	f.codexToken.answer(200, `{"access_token":"`+access+`","refresh_token":"rt-new"}`)
	f.codex.answer(200, codexUsage)

	_, got := f.read(true, false)
	if got.LimitsState != terminalproto.AccountLimitsRead || got.Account != "person@example.com" {
		t.Fatalf("not read after a renewal: %+v", got)
	}
	var sent map[string]string
	if json.Unmarshal([]byte(f.codexToken.bodies[0]), &sent) != nil || len(sent) != 3 || sent["client_id"] != codexClientID || sent["grant_type"] != "refresh_token" || sent["refresh_token"] != "rt-"+secret {
		t.Fatal("renewal request")
	}
	doc := f.file(".codex/auth.json")
	var tokens map[string]string
	if json.Unmarshal(doc["tokens"], &tokens) != nil || tokens["access_token"] != access || tokens["refresh_token"] != "rt-new" || tokens["account_id"] != "acct-1" || tokens["id_token"] == "" ||
		string(doc["OPENAI_API_KEY"]) != "null" || text(doc["last_refresh"]) != f.now.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("saved sign-in keys: %v", len(tokens))
	}
}

// A sign-in kept elsewhere and linked into place is saved where it is kept.
func TestRenewalSavesThroughALink(t *testing.T) {
	f := newFixture(t)
	f.write("dotfiles/auth.json", codexAuth(f.now.Add(-time.Hour)))
	if err := os.MkdirAll(filepath.Join(f.home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.home, "dotfiles/auth.json"), filepath.Join(f.home, ".codex/auth.json")); err != nil {
		t.Fatal(err)
	}
	f.codexToken.answer(200, `{"access_token":"`+jwt(map[string]any{"exp": f.now.Add(time.Hour).Unix()})+`"}`)
	f.read(true, false)
	if info, err := os.Lstat(filepath.Join(f.home, ".codex/auth.json")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	var tokens map[string]string
	if json.Unmarshal(f.file("dotfiles/auth.json")["tokens"], &tokens) != nil || tokens["refresh_token"] != "rt-"+secret {
		t.Fatal("an answer without a renewal token dropped the one that was there")
	}
}
