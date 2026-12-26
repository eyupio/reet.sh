package store

import (
	"encoding/json"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// WorktreeCandidate is a finished session's worktree that machine maintenance
// may look at. The worktree may already be gone; only the machine knows.
type WorktreeCandidate struct {
	SessionID string `json:"sessionId"`
	AgentID   string `json:"agentId"`
	Title     string `json:"title"`
	Path      string `json:"path"`
	Repo      string `json:"repo"`
	Branch    string `json:"branch"`
	EndedAt   int64  `json:"endedAt"`
	// Extra is set for a worktree made for one of the session's extra folders
	// (see terminalproto.Create.With): Path and Repo are that folder's.
	Extra bool `json:"extra,omitempty"`
}

// withDone is the marker worktree_cleanups holds once every extra worktree of
// the session whose own worktree is at primary has gone, so the session stops
// being listed.
func withDone(primary string) string { return primary + "#with" }

// WorktreeCandidatesFor lists the account's finished sessions (archived ones
// included) that made a worktree not yet recorded as removed, and whose last
// change is at or before olderThan (unix ms). Live sessions are never listed.
func (s *Store) WorktreeCandidatesFor(uid int64, olderThan int64, limit int) ([]WorktreeCandidate, error) {
	rows, err := s.db.Query(`SELECT id,agent_id,title,worktree_path,worktree_repo,worktree_branch,updated_at FROM terminal_sessions t
		WHERE user_id=? AND worktree_path<>'' AND worktree_repo<>'' AND state IN ('ended','exited','lost') AND updated_at<=?
		AND (NOT EXISTS(SELECT 1 FROM worktree_cleanups c WHERE c.user_id=t.user_id AND c.agent_id=t.agent_id AND c.path=t.worktree_path)
		  OR (EXISTS(SELECT 1 FROM terminal_operations o WHERE o.user_id=t.user_id AND o.agent_id=t.agent_id AND o.session_id=t.id AND o.kind='create' AND o.parameters LIKE '%"with":%')
		    AND NOT EXISTS(SELECT 1 FROM worktree_cleanups c WHERE c.user_id=t.user_id AND c.agent_id=t.agent_id AND c.path=t.worktree_path||'#with')))
		ORDER BY updated_at,id LIMIT ?`, uid, olderThan, limit)
	if err != nil {
		return nil, err
	}
	var sessions []WorktreeCandidate
	for rows.Next() {
		var c WorktreeCandidate
		if err := rows.Scan(&c.SessionID, &c.AgentID, &c.Title, &c.Path, &c.Repo, &c.Branch, &c.EndedAt); err != nil {
			rows.Close()
			return nil, err
		}
		sessions = append(sessions, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []WorktreeCandidate{}
	for _, c := range sessions {
		if !s.worktreeGone(uid, c.AgentID, c.Path) {
			out = append(out, c)
		}
		// The extra folders' worktrees are the session's own run's, found
		// from its stored create. A session with none costs one lookup.
		create, ok := s.terminalCreateFor(uid, c.AgentID, c.SessionID)
		if !ok || create.With == "" {
			continue
		}
		pending := false
		for _, w := range create.WithTrees(c.Path) {
			if !s.worktreeGone(uid, c.AgentID, w.Path) {
				pending = true
				x := c
				x.Path, x.Repo, x.Extra = w.Path, w.Repo, true
				out = append(out, x)
			}
		}
		if !pending {
			_ = s.MarkWorktreeGone(uid, c.AgentID, withDone(c.Path))
		}
	}
	return out, nil
}

func (s *Store) worktreeGone(uid int64, agent, path string) bool {
	var one int
	return s.db.QueryRow(`SELECT 1 FROM worktree_cleanups WHERE user_id=? AND agent_id=? AND path=?`, uid, agent, path).Scan(&one) == nil
}

// WorktreeInSession reports whether a session that is not closed works in the
// worktrees of that run: the one they were made for, or a later one continued
// there. A record that cannot be read keeps them.
func (s *Store) WorktreeInSession(uid int64, agent, run string) bool {
	var used bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM terminal_sessions WHERE user_id=? AND agent_id=? AND state NOT IN ('ended','exited','lost')
		AND instr(CASE WHEN worktree_path<>'' THEN worktree_path ELSE dir END||'/','/'||?||'/')>0)`, uid, agent, run).Scan(&used)
	return used || err != nil
}

// terminalCreateFor reads the create a session was started with.
func (s *Store) terminalCreateFor(uid int64, agent, session string) (terminalproto.Create, bool) {
	var raw string
	var in terminalproto.Create
	err := s.db.QueryRow(`SELECT parameters FROM terminal_operations WHERE user_id=? AND agent_id=? AND session_id=? AND kind='create'`, uid, agent, session).Scan(&raw)
	return in, err == nil && json.Unmarshal([]byte(raw), &in) == nil
}

// TerminalCreateFor is the create a session was started with, for what only
// it records (such as the extra folders in Create.With).
func (s *Store) TerminalCreateFor(uid int64, agent, session string) (terminalproto.Create, bool) {
	return s.terminalCreateFor(uid, agent, session)
}

// MarkWorktreeGone records that the worktree at this path on this machine no
// longer exists, so maintenance stops asking the machine about it.
func (s *Store) MarkWorktreeGone(uid int64, agent, path string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO worktree_cleanups(user_id,agent_id,path,removed_at) VALUES(?,?,?,?)`, uid, agent, path, time.Now().UnixMilli())
	return err
}

// MarkWorktreeGoneByRun does the same for the worktree of a repository and run
// token, as a remove knows it: every session of this machine whose worktree
// folder is that repository's for that run (a session's extra folders share its
// run, so the repository tells them apart). A token that is not a run's changes nothing.
func (s *Store) MarkWorktreeGoneByRun(uid int64, agent, repo, run string) error {
	if !terminalproto.ValidRunToken(run) || !terminalproto.ValidSlug(repo) || agent == "" {
		return nil
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO worktree_cleanups(user_id,agent_id,path,removed_at)
		SELECT user_id,agent_id,worktree_path,? FROM terminal_sessions WHERE user_id=? AND agent_id=? AND worktree_path LIKE ?`,
		time.Now().UnixMilli(), uid, agent, "%/"+repo+"/"+run)
	return err
}
