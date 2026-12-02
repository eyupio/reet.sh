package agentaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Renewing a sign-in. An agent's access token lasts hours and the agent
// renews it only when it runs, so on a machine where it has not run lately
// there is nothing to ask its provider with. reet then renews it the way the
// agent's own client does and saves the result where the agent keeps it, so
// the agent finds a sign-in that works and no second renewal is spent.
//
// The rules it keeps:
//
//   - Only a sign-in in the agent's file is renewed. One held only in a
//     keychain is not: this package has no reviewed way to write it back.
//   - The file is read again just before, under the agent's own lock where it
//     has one. A token that changed meanwhile is used as it is.
//   - A renewal token is spent once and the provider's answer replaces it, so
//     the place to save it is made ready before the provider is asked, and
//     the file is replaced whole, by rename, with every field this package
//     does not know kept as it was.
//   - A renewal the provider refuses is not tried again with that token, and
//     one that failed is not tried again for renewPause.
const (
	claudeTokenURL = "https://platform.claude.com/v1/oauth/token"
	claudeClientID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	codexTokenURL  = "https://auth.openai.com/oauth/token"
	codexClientID  = "app_EMoamEEZ73f0CkXaXp7hrann"

	renewPause = 5 * time.Minute
	// lockStale is when Claude Code itself takes a renewal lock for abandoned.
	lockStale = time.Minute
)

// renewal is what a renewal remembers of one agent, for the process's life.
type renewal struct {
	triedAt time.Time
	dead    string // mark of a renewal token the provider refused
}

// mayRenew reports whether a renewal with this token may be tried now, and
// notes the attempt.
func (r *Reader) mayRenew(tool, refresh string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.renewals[tool]
	if kept.dead == keyMark(refresh) || r.opts.Now().Sub(kept.triedAt) < renewPause {
		return false
	}
	kept.triedAt = r.opts.Now()
	r.renewals[tool] = kept
	return true
}

func (r *Reader) renewalRefused(tool, refresh string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.renewals[tool]
	kept.dead = keyMark(refresh)
	r.renewals[tool] = kept
}

// exchange spends a renewal token. ok is false, with nothing to save, unless
// the provider answered 200 with a JSON object.
func (r *Reader) exchange(ctx context.Context, tool, url, refresh string, fields map[string]string) (map[string]json.RawMessage, bool) {
	fields["grant_type"], fields["refresh_token"] = "refresh_token", refresh
	body, _ := json.Marshal(fields)
	got := r.send(ctx, http.MethodPost, url, "", body, nil)
	if got.status == http.StatusBadRequest || got.status == http.StatusUnauthorized || got.status == http.StatusForbidden {
		// The provider will not take this token again; neither does the agent.
		r.renewalRefused(tool, refresh)
	}
	var answer map[string]json.RawMessage
	if got.state != terminalproto.AccountLimitsRead || json.Unmarshal(got.body, &answer) != nil {
		return nil, false
	}
	return answer, true
}

// text is a JSON string's value, or "".
func text(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func quoted(s string) json.RawMessage {
	raw, _ := json.Marshal(s)
	return raw
}

// replacement is a file made ready beside the one it will replace, so that
// saving a spent renewal's answer is one write and one rename.
type replacement struct {
	temp *os.File
	path string
}

// prepare opens the replacement for path. A link is followed, so a sign-in
// kept elsewhere and linked into place stays a link.
func prepare(path string) (*replacement, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	temp, err := os.CreateTemp(filepath.Dir(real), ".reet-renew-*")
	if err != nil {
		return nil, err
	}
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return nil, err
	}
	return &replacement{temp: temp, path: real}, nil
}

func (p *replacement) discard() {
	p.temp.Close()
	os.Remove(p.temp.Name())
}

func (p *replacement) save(doc map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err == nil {
		_, err = p.temp.Write(data)
	}
	if err == nil {
		err = p.temp.Sync()
	}
	if closeErr := p.temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(p.temp.Name(), p.path)
	}
	if err != nil {
		os.Remove(p.temp.Name())
	}
	return err
}

// dirLock takes a lock that is a folder, as Claude Code's own lock is: made
// to take it, removed to release it, and abandoned when lockStale old.
func dirLock(path string) (release func(), ok bool) {
	for range 2 {
		err := os.Mkdir(path, 0o700)
		if err == nil {
			return func() { os.Remove(path) }, true
		}
		info, statErr := os.Stat(path)
		if !errors.Is(err, os.ErrExist) || statErr != nil || time.Since(info.ModTime()) < lockStale {
			return nil, false
		}
		os.Remove(path)
	}
	return nil, false
}

// renewClaude renews Claude Code's sign-in in .credentials.json, holding the
// two locks Claude Code holds while it renews: .oauth_refresh.lock in its
// folder and, as its older versions did, the folder's own name with .lock. A
// running Claude Code sees the file change and reads it again.
func renewClaude(ctx context.Context, r *Reader, s signIn) (signIn, bool) {
	dir, _, ok := r.folder("CLAUDE_CONFIG_DIR", ".claude")
	if !ok {
		return s, false
	}
	path := filepath.Join(dir, ".credentials.json")
	unlock, ok := dirLock(filepath.Join(dir, ".oauth_refresh.lock"))
	if !ok {
		return s, false
	}
	defer unlock()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		unlockOld, ok := dirLock(real + ".lock")
		if !ok {
			return s, false
		}
		defer unlockOld()
	}
	var doc, oauth map[string]json.RawMessage
	data, err := readFile(path, maxCredentialBytes)
	if err != nil || json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["claudeAiOauth"], &oauth) != nil {
		return s, false
	}
	if text(oauth["accessToken"]) != s.token {
		// Renewed meanwhile, or the sign-in in use is the keychain's.
		return r.claude(), true
	}
	refresh := text(oauth["refreshToken"])
	if refresh == "" || !r.mayRenew("claude", refresh) {
		return s, false
	}
	fields := map[string]string{"client_id": claudeClientID}
	var scopes []string
	if json.Unmarshal(oauth["scopes"], &scopes) == nil && len(scopes) > 0 {
		fields["scope"] = strings.Join(scopes, " ")
	}
	next, err := prepare(path)
	if err != nil {
		return s, false
	}
	answer, ok := r.exchange(ctx, "claude", r.opts.ClaudeTokenURL, refresh, fields)
	var lasts float64
	_ = json.Unmarshal(answer["expires_in"], &lasts)
	if !ok || text(answer["access_token"]) == "" || lasts <= 0 {
		next.discard()
		return s, false
	}
	oauth["accessToken"] = answer["access_token"]
	if text(answer["refresh_token"]) != "" {
		oauth["refreshToken"] = answer["refresh_token"]
	}
	oauth["expiresAt"], _ = json.Marshal(r.opts.Now().UnixMilli() + int64(lasts*1000))
	if granted := strings.Fields(text(answer["scope"])); len(granted) > 0 {
		oauth["scopes"], _ = json.Marshal(granted)
	}
	doc["claudeAiOauth"], _ = json.Marshal(oauth)
	if next.save(doc) != nil {
		return s, false
	}
	return r.claude(), true
}

// renewCodex renews Codex's ChatGPT sign-in in auth.json. Codex has no lock
// between processes; it reads the file again when a request is refused, and
// so finds what is saved here.
func renewCodex(ctx context.Context, r *Reader, s signIn) (signIn, bool) {
	dir, _, ok := r.folder("CODEX_HOME", ".codex")
	if !ok {
		return s, false
	}
	path := filepath.Join(dir, "auth.json")
	var doc, tokens map[string]json.RawMessage
	data, err := readFile(path, maxCredentialBytes)
	if err != nil || json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["tokens"], &tokens) != nil {
		return s, false
	}
	if text(tokens["access_token"]) != s.token {
		return r.codex(), true
	}
	refresh := text(tokens["refresh_token"])
	if refresh == "" || !r.mayRenew("codex", refresh) {
		return s, false
	}
	next, err := prepare(path)
	if err != nil {
		return s, false
	}
	answer, ok := r.exchange(ctx, "codex", r.opts.CodexTokenURL, refresh, map[string]string{"client_id": codexClientID})
	changed := false
	for _, field := range []string{"id_token", "access_token", "refresh_token"} {
		if ok && text(answer[field]) != "" {
			tokens[field], changed = answer[field], true
		}
	}
	if !changed {
		next.discard()
		return s, false
	}
	doc["tokens"], _ = json.Marshal(tokens)
	doc["last_refresh"] = quoted(r.opts.Now().UTC().Format(time.RFC3339Nano))
	if next.save(doc) != nil {
		return s, false
	}
	return r.codex(), true
}
