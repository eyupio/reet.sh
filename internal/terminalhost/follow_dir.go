package terminalhost

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/process"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// FollowDir returns the checkout a terminal session is working in now: the
// one Claude Code says it is in, when it runs in the session's pane, else the
// one the pane's program is in. Only a Git checkout below the home folder is
// followed. When neither is one, it returns start, the folder the session
// began in, which may be empty.
func (m *Manager) FollowDir(ctx context.Context, session, start string) string {
	m.mu.Lock()
	err := m.open()
	m.mu.Unlock()
	if err != nil {
		return start
	}
	out, err := m.command(ctx, 0, "display-message", "-p", "-t", "="+m.name(session)+":", "#{pane_pid}"+fieldSep+"#{pane_current_path}")
	if err != nil {
		return start
	}
	pid, dir, _ := strings.Cut(strings.TrimSuffix(string(out), "\n"), fieldSep)
	pane, err := strconv.ParseInt(pid, 10, 32)
	if err != nil || pane <= 1 {
		return start
	}
	for _, candidate := range []string{claudeDir(ctx, m.home, int32(pane)), dir} {
		if root := checkoutRoot(m.home, candidate); root != "" {
			return root
		}
	}
	return start
}

// checkoutRoot is the nearest folder at or above dir, and below home, that
// holds Git metadata, or empty.
func checkoutRoot(home, dir string) string {
	if !terminalproto.ValidDir(dir) {
		return ""
	}
	resolved, err := ResolveDir(home, dir)
	if err != nil {
		return ""
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return ""
	}
	for d := resolved; d != realHome && d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
	}
	return ""
}

var claudeSessionID = regexp.MustCompile(`^[0-9a-f-]{36}$`)

// claudeTailBytes bounds how much of the end of a conversation is searched
// for its last folder.
const claudeTailBytes = 1 << 20

// claudeDir is the folder the Claude Code running under pane is working in,
// or empty. Its process stays in the folder it was started in when the agent
// changes folder, so only its own files say where it is (seen in 2.1.358):
// sessions/<pid>.json names the conversation, and each message of
// projects/<folder>/<conversation>.jsonl carries the folder at that point.
// Nothing but those two values is taken from them.
//
// shortcut: only ~/.claude is read, add CLAUDE_CONFIG_DIR when someone who
// moves that folder needs it.
func claudeDir(ctx context.Context, home string, pane int32) string {
	root, err := os.OpenRoot(filepath.Join(home, ".claude"))
	if err != nil {
		return ""
	}
	defer root.Close()
	files, _ := filepath.Glob(filepath.Join(home, ".claude", "sessions", "*.json"))
	conversation, nearest := "", maxPaneDepth
	for _, file := range files {
		name := filepath.Base(file)
		pid, err := strconv.ParseInt(strings.TrimSuffix(name, ".json"), 10, 32)
		if err != nil {
			continue
		}
		// An agent can start another one: the one nearest the pane is the person's.
		depth := depthBelow(ctx, int32(pid), pane)
		if depth >= nearest {
			continue
		}
		data, err := readRegularIn(root, filepath.Join("sessions", name))
		var s struct {
			SessionID string `json:"sessionId"`
		}
		if err != nil || json.Unmarshal(data, &s) != nil || !claudeSessionID.MatchString(s.SessionID) {
			continue
		}
		conversation, nearest = s.SessionID, depth
	}
	if conversation == "" {
		return ""
	}
	found, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", conversation+".jsonl"))
	if len(found) == 0 {
		return ""
	}
	name, err := filepath.Rel(filepath.Join(home, ".claude"), found[0])
	if err != nil {
		return ""
	}
	return lastClaudeDir(root, name)
}

// lastClaudeDir is the folder of the last message in a conversation file that
// names one, leaving out what a subagent did.
func lastClaudeDir(root *os.Root, name string) string {
	f, err := openNoBlockIn(root, name)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	from := max(0, info.Size()-claudeTailBytes)
	data, err := io.ReadAll(io.NewSectionReader(f, from, claudeTailBytes))
	if err != nil {
		return ""
	}
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		var line struct {
			Cwd       string `json:"cwd"`
			Sidechain bool   `json:"isSidechain"`
		}
		// A line cut by the tail or still being written does not parse.
		if json.Unmarshal(lines[i], &line) == nil && line.Cwd != "" && !line.Sidechain {
			return line.Cwd
		}
	}
	return ""
}

// maxPaneDepth bounds the walk up from a process to the pane it runs in.
const maxPaneDepth = 32

// depthBelow counts the steps from pid up to its ancestor, or returns
// maxPaneDepth when that is not one of its ancestors.
func depthBelow(ctx context.Context, pid, ancestor int32) int {
	for depth := range maxPaneDepth {
		if pid == ancestor {
			return depth
		}
		if pid <= 1 {
			break
		}
		// A literal, not NewProcess, which reads more than the parent.
		parent, err := (&process.Process{Pid: pid}).PpidWithContext(ctx)
		if err != nil {
			break
		}
		pid = parent
	}
	return maxPaneDepth
}
