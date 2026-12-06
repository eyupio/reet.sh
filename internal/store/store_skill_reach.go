package store

import (
	"fmt"
	"slices"
	"strings"
)

// Codes a connector reports in SkillReport.Notes.
const (
	SkillNoteCustomClaudeDir = "custom-claude-config-dir"
	SkillNoteCustomXDGHome   = "custom-xdg-config-home"
)

// SkillReach says whether one agent reads the skills a machine holds. State is
// reached, partly or not; Note says why when it is not plainly reached.
type SkillReach struct {
	Tool  string `json:"tool"`
	Label string `json:"label"`
	State string `json:"state"`
	Note  string `json:"note"`
}

const (
	reachClaudeFolder   = "~/.claude/skills"
	reachSharedFolder   = "~/.agents/skills"
	reachCursorFolder   = "~/.cursor/skills"
	reachOpenCodeFolder = "~/.config/opencode/skills"
)

// skillReachTools is each agent that reads the library, in the order the page
// shows them, with the folders it reads.
var skillReachTools = []struct {
	tool, label string
	folders     []string
}{
	{"claude", "Claude Code", []string{reachClaudeFolder}},
	{"codex", "Codex", []string{reachSharedFolder}},
	{"cline", "Cline", []string{reachSharedFolder}},
	{"copilot", "Copilot", []string{reachSharedFolder}},
	{"pi", "Pi", []string{reachSharedFolder}},
	{"cursor", "Cursor Agent", []string{reachCursorFolder, reachSharedFolder}},
	{"opencode", "OpenCode", []string{reachOpenCodeFolder, reachSharedFolder}},
	{"antigravity", "Antigravity", []string{reachSharedFolder}},
}

// SkillFoldersReadBy lists the skills folders, as a report names them, that
// the agent tool reads, or nil for a tool that reads none.
func SkillFoldersReadBy(tool string) []string {
	for _, t := range skillReachTools {
		if t.tool == tool {
			return slices.Clone(t.folders)
		}
	}
	return nil
}

const antigravityNeeds = "1.5.16"

// versionBelow says whether the dotted version v, by its first three numbers,
// is below want. ok is false when v does not start with three numbers.
func versionBelow(v, want string) (below, ok bool) {
	var a, b, c, x, y, z int
	if _, err := fmt.Sscanf(strings.TrimPrefix(strings.TrimSpace(v), "v"), "%d.%d.%d", &a, &b, &c); err != nil {
		return false, false
	}
	if _, err := fmt.Sscanf(want, "%d.%d.%d", &x, &y, &z); err != nil {
		return false, false
	}
	return a < x || (a == x && (b < y || (b == y && c < z))), true
}

// skillReach says which agents read the skills a machine holds. written has
// the folders in which the machine reported an installed or edited skill. A
// machine with none has nothing to show.
func skillReach(written map[string]bool, notes []string, agyVersion string) []SkillReach {
	if len(written) == 0 {
		return nil
	}
	customXDG := slices.Contains(notes, SkillNoteCustomXDGHome)
	customClaude := slices.Contains(notes, SkillNoteCustomClaudeDir)
	out := make([]SkillReach, 0, len(skillReachTools))
	for _, t := range skillReachTools {
		r := SkillReach{Tool: t.tool, Label: t.label, State: "not"}
		any := false
		for _, f := range t.folders {
			any = any || written[f]
		}
		switch t.tool {
		case "claude":
			switch {
			case customClaude:
				// Claude Code reads the folder CLAUDE_CONFIG_DIR names, so a
				// ~/.claude/skills that exists is not the one it reads.
				r.Note = "Claude Code here reads the folder CLAUDE_CONFIG_DIR names, which reet leaves alone."
			case written[reachClaudeFolder]:
				r.State = "reached"
			default:
				r.Note = "No ~/.claude/skills on this machine."
			}
		case "opencode":
			switch {
			case written[reachOpenCodeFolder] && !customXDG:
				r.State = "reached"
			case !any:
			case customXDG:
				r.State = "partly"
				r.Note = "OpenCode chats started by reet read $XDG_CONFIG_HOME/opencode/skills here, which reet does not write. OpenCode in a terminal gets your skills."
			default:
				r.State = "partly"
				r.Note = "OpenCode chats started by reet read only ~/.config/opencode/skills, which is not on this machine. OpenCode in a terminal gets your skills."
			}
		case "antigravity":
			if !any {
				break
			}
			r.State = "reached"
			below, known := versionBelow(agyVersion, antigravityNeeds)
			switch {
			case !known:
				r.Note = "With AGY " + antigravityNeeds + " or newer."
			case below:
				r.State = "not"
				r.Note = "Needs AGY " + antigravityNeeds + " or newer; this machine has " + agyVersion + "."
			}
		default:
			if any {
				r.State = "reached"
			}
		}
		out = append(out, r)
	}
	return out
}

// joinSkillNotes keeps the codes this controller knows, once each, comma-joined.
func joinSkillNotes(notes []string) string {
	var kept []string
	for _, n := range notes {
		if (n == SkillNoteCustomClaudeDir || n == SkillNoteCustomXDGHome) && !slices.Contains(kept, n) {
			kept = append(kept, n)
		}
	}
	return strings.Join(kept, ",")
}

func splitSkillNotes(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}
