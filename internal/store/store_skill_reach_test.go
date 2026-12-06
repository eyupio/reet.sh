package store

import (
	"reflect"
	"testing"
)

func reachOf(r []SkillReach, tool string) SkillReach {
	for _, x := range r {
		if x.Tool == tool {
			return x
		}
	}
	return SkillReach{}
}

func TestSkillReachSaysWhichAgentsGetTheLibrary(t *testing.T) {
	all := map[string]bool{"~/.agents/skills": true, "~/.claude/skills": true, "~/.config/opencode/skills": true}
	got := skillReach(all, nil, "1.5.0")
	wantTools := []string{"claude", "codex", "cline", "copilot", "pi", "cursor", "opencode", "antigravity"}
	var tools []string
	for _, r := range got {
		tools = append(tools, r.Tool)
	}
	if !reflect.DeepEqual(tools, wantTools) {
		t.Fatalf("order: %v", tools)
	}
	for _, tool := range wantTools[:7] {
		if r := reachOf(got, tool); r.State != "reached" || r.Note != "" {
			t.Errorf("%s: %+v", tool, r)
		}
	}
	if r := reachOf(got, "antigravity"); r != (SkillReach{"antigravity", "Antigravity", "not", "Needs AGY 1.5.16 or newer; this machine has 1.5.0."}) {
		t.Errorf("antigravity: %+v", r)
	}

	got = skillReach(map[string]bool{"~/.agents/skills": true}, []string{"custom-xdg-config-home"}, "")
	if r := reachOf(got, "claude"); r.State != "not" || r.Note != "No ~/.claude/skills on this machine." {
		t.Errorf("claude: %+v", r)
	}
	if r := reachOf(got, "opencode"); r.State != "partly" || r.Note != "OpenCode chats started by reet read $XDG_CONFIG_HOME/opencode/skills here, which reet does not write. OpenCode in a terminal gets your skills." {
		t.Errorf("opencode: %+v", r)
	}
	if r := reachOf(got, "antigravity"); r.State != "reached" || r.Note != "With AGY 1.5.16 or newer." {
		t.Errorf("antigravity: %+v", r)
	}
	if r := reachOf(got, "cursor"); r.State != "reached" {
		t.Errorf("cursor reads the shared folder: %+v", r)
	}

	got = skillReach(map[string]bool{"~/.agents/skills": true}, []string{"custom-claude-config-dir"}, "1.5.16")
	if r := reachOf(got, "claude"); r.State != "not" || r.Note != "Claude Code here reads the folder CLAUDE_CONFIG_DIR names, which reet leaves alone." {
		t.Errorf("claude: %+v", r)
	}
	if r := reachOf(got, "opencode"); r.State != "partly" || r.Note != "OpenCode chats started by reet read only ~/.config/opencode/skills, which is not on this machine. OpenCode in a terminal gets your skills." {
		t.Errorf("opencode: %+v", r)
	}
	if r := reachOf(got, "antigravity"); r.State != "reached" || r.Note != "" {
		t.Errorf("antigravity at the first version that reads it: %+v", r)
	}
	if skillReach(nil, nil, "") != nil {
		t.Fatal("a machine with no skills has no reach to show")
	}
}

func TestSkillFoldersReadBy(t *testing.T) {
	if got := SkillFoldersReadBy("opencode"); !reflect.DeepEqual(got, []string{"~/.config/opencode/skills", "~/.agents/skills"}) {
		t.Errorf("opencode: %v", got)
	}
	if got := SkillFoldersReadBy("nobody"); got != nil {
		t.Errorf("unknown: %v", got)
	}
}

// An existing ~/.claude/skills that Claude Code does not read, because
// CLAUDE_CONFIG_DIR names another folder, is not a way to reach Claude Code.
func TestSkillReachDoesNotCountClaudesDefaultFolderUnderACustomConfigDir(t *testing.T) {
	written := map[string]bool{"~/.agents/skills": true, "~/.claude/skills": true}
	r := reachOf(skillReach(written, []string{SkillNoteCustomClaudeDir}, ""), "claude")
	if r.State != "not" || r.Note != "Claude Code here reads the folder CLAUDE_CONFIG_DIR names, which reet leaves alone." {
		t.Fatalf("%+v", r)
	}
}
