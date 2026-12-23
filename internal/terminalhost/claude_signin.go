package terminalhost

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The two ways Claude Code is signed in, of which a VM is handed one. In a VM it is given the one it was handed in
// Claude Code's own files, never as a variable: a subscription token in CLAUDE_CODE_OAUTH_TOKEN comes with no scopes,
// and Claude Code then limits itself to inference. REET_CLAUDE_SCOPES and REET_CLAUDE_PLAN are what the host knows
// of a subscription sign-in made on it.
const (
	claudeKeyName   = "ANTHROPIC_API_KEY"
	claudeTokenName = "CLAUDE_CODE_OAUTH_TOKEN"
	claudeScopes    = "REET_CLAUDE_SCOPES"
	claudePlan      = "REET_CLAUDE_PLAN"
)

// claudeNever is when a subscription sign-in written in a VM expires, in milliseconds: 1 January 2100. The host
// renews the real token behind it, so Claude Code in the VM must never try.
const claudeNever = 4102444800000

// claudeNoRefresh stands where Claude Code keeps a refresh token. It has to be there, and is never sent: the token
// written beside it does not expire.
const claudeNoRefresh = "renewed-by-the-reet-host"

// PrepareClaude writes, in a VM, the Claude sign-in its host handed it into Claude Code's files under home, and
// marks Claude Code's first run done and dir trusted, so that a session starts signed in with nothing to answer.
// It runs before each session and chat starts: Claude Code empties its credentials after a refusal, and the next
// start puts them back. Every other field of the files is kept, and a VM handed no Claude sign-in keeps only one made
// in it. On an ordinary machine it does nothing. It reports nothing, so no error can repeat a value.
func PrepareClaude(home, dir string) {
	if !InVM() || home == "" {
		return
	}
	handed := handedSignIns()
	token, key := handed[claudeTokenName], handed[claudeKeyName]
	folder, profile, ok := claudeFiles(home, dir)
	if !ok {
		return
	}
	// What reet wrote for a sign-in no longer handed goes: the key by the mark kept beside it, the subscription by its
	// renewal token. A sign-in made in the VM stays.
	mark := filepath.Join(folder, ".reet-key")
	wrote, _ := os.ReadFile(mark)
	sum := func(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }
	editClaudeJSON(profile, func(doc map[string]any) {
		doc["hasCompletedOnboarding"] = true
		if dir != "" {
			projects, _ := doc["projects"].(map[string]any)
			if projects == nil {
				projects = map[string]any{}
			}
			project, _ := projects[dir].(map[string]any)
			if project == nil {
				project = map[string]any{}
			}
			project["hasTrustDialogAccepted"] = true
			projects[dir], doc["projects"] = project, projects
		}
		switch {
		case token != "":
			delete(doc, "primaryApiKey") // Claude Code would prefer it
		case key != "":
			doc["primaryApiKey"] = key
		case len(wrote) > 0:
			if had, _ := doc["primaryApiKey"].(string); sum(had) == string(wrote) {
				delete(doc, "primaryApiKey")
			}
		}
	})
	if key != "" && token == "" {
		if os.MkdirAll(folder, 0o700) == nil {
			os.WriteFile(mark, []byte(sum(key)), 0o600)
		}
	} else {
		os.Remove(mark)
	}
	credentials := filepath.Join(folder, ".credentials.json")
	switch {
	case token != "":
		scopes := strings.Fields(handed[claudeScopes])
		if len(scopes) == 0 {
			scopes = []string{"user:inference"} // a token with no scopes is signed out, as far as Claude Code can tell
		}
		oauth := map[string]any{"accessToken": token, "refreshToken": claudeNoRefresh, "expiresAt": claudeNever, "scopes": scopes}
		if plan := handed[claudePlan]; plan != "" {
			oauth["subscriptionType"] = plan
		}
		if os.MkdirAll(filepath.Dir(credentials), 0o700) == nil {
			editClaudeJSON(credentials, func(doc map[string]any) { doc["claudeAiOauth"] = oauth })
		}
	case key != "":
		if _, err := os.Lstat(credentials); err == nil {
			editClaudeJSON(credentials, func(doc map[string]any) { delete(doc, "claudeAiOauth") })
		}
	default:
		if b, err := os.ReadFile(credentials); err == nil && strings.Contains(string(b), claudeNoRefresh) {
			editClaudeJSON(credentials, func(doc map[string]any) {
				if oauth, _ := doc["claudeAiOauth"].(map[string]any); oauth["refreshToken"] == claudeNoRefresh {
					delete(doc, "claudeAiOauth")
				}
			})
		}
	}
}

// acceptClaudeYolo answers, in a VM, the warning Claude Code shows before its first session that skips permissions:
// the person said yes to YOLO for this session in reet. On an ordinary machine Claude Code still asks.
func acceptClaudeYolo(home, dir string) {
	if !InVM() || home == "" {
		return
	}
	if folder, _, ok := claudeFiles(home, dir); ok && os.MkdirAll(folder, 0o700) == nil {
		editClaudeJSON(filepath.Join(folder, "settings.json"), func(doc map[string]any) { doc["skipDangerousModePermissionPrompt"] = true })
	}
}

// claudeFiles is the folder of Claude Code's files and the path of its .claude.json, for one started in dir. A folder
// that CLAUDE_CONFIG_DIR names is made; ok is false when it cannot be.
func claudeFiles(home, dir string) (folder, profile string, ok bool) {
	named := os.Getenv("CLAUDE_CONFIG_DIR")
	if named == "" {
		return filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json"), true
	}
	// Claude Code keeps both in the folder it names, which it resolves where it starts: in dir.
	if !filepath.IsAbs(named) {
		named = filepath.Join(dir, named)
	}
	return named, filepath.Join(named, ".claude.json"), filepath.IsAbs(named) && os.MkdirAll(named, 0o700) == nil
}

// editClaudeJSON applies edit to the JSON object at path, or to an empty one when there is no file, and writes it
// back whole, private to this user. A file that is not a JSON object is left as it is.
func editClaudeJSON(path string, edit func(map[string]any)) {
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &doc) != nil || doc == nil {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	edit(doc)
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".reet-claude-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil || tmp.Chmod(0o600) != nil || tmp.Close() != nil {
		tmp.Close()
		return
	}
	os.Rename(tmp.Name(), path)
}
