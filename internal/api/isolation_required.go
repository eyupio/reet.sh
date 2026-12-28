package api

import (
	"errors"
	"path"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	sentenceIsolationRun    = "This project only lets agents work in a worktree or a microVM. Start it again with worktrees on."
	sentenceIsolationUnread = "reet could not read whether this project keeps agents to a worktree, so nothing was started. Try again."
)

// isolationRefusal is why an agent may not start as asked, or nil: a project it would work in keeps agents to a
// worktree or a microVM, and this one would work in the project's own folder. It is asked as a start resolves, so that
// what a route says of a start before making it is true, and again as its session is reserved, which every start passes.
// A plain terminal is not an agent, and a start already recorded keeps its answer. Not being able to tell refuses.
func (s *server) isolationRefusal(uid int64, agent, requestID string, c terminalproto.Create) error {
	if c.Tool == "" {
		return nil
	}
	unread := &terminalbroker.IsolationRequiredError{Sentence: sentenceIsolationUnread, Unread: true}
	if requestID != "" {
		if _, err := s.st.TerminalOperationFor(uid, agent, "create", requestID); err == nil {
			return nil
		} else if !errors.Is(err, store.ErrRemoteNotFound) {
			return unread
		}
	}
	works := []string{}
	if c.Worktree == "" {
		works = append(works, c.Dir)
	}
	with, _ := terminalproto.ParseWith(c.With) // one that does not parse is refused as invalid by the broker
	for _, d := range with {
		if !d.Worktree {
			works = append(works, d.Dir)
		}
	}
	for i, dir := range works {
		p, err := s.isolatedProjectAt(uid, agent, dir)
		if err != nil {
			return unread
		}
		if p == nil {
			continue
		}
		return &terminalbroker.IsolationRequiredError{Sentence: isolationSentence(p.Name, c.Resume || c.ResumeACP != "", i > 0 || c.Worktree != "")}
	}
	return nil
}

func isolationSentence(project string, continues, extra bool) string {
	rule := project + " only lets agents work in a worktree or a microVM. "
	switch {
	case extra:
		return rule + "Give it a worktree in this session, or leave it out."
	case continues:
		return rule + "That session worked in the project's own folder, so it cannot continue there. Start a new session instead."
	}
	return rule + "Start in the project's folder with a worktree."
}

// reattachIsolationRefusal is why a stopped chat may not start its agent again where it worked, or nil.
func (s *server) reattachIsolationRefusal(uid int64, session store.TerminalSession) error {
	if session.WorktreePath != "" {
		return nil
	}
	p, err := s.isolatedProjectAt(uid, session.AgentID, session.Dir)
	if err != nil {
		return &terminalbroker.IsolationRequiredError{Sentence: sentenceIsolationUnread, Unread: true}
	}
	if p != nil {
		return &terminalbroker.IsolationRequiredError{Sentence: isolationSentence(p.Name, true, false)}
	}
	return nil
}

// isolationCode is the code a refusal is answered with: one that trying again cannot change, or one that it can.
func isolationCode(e *terminalbroker.IsolationRequiredError) string {
	if e.Unread {
		return "isolation_unread"
	}
	return "isolation_required"
}

// homeShaped reports whether dir looks like a person's home folder, where a machine starts an agent given no folder.
// shortcut: a home kept anywhere else is not recognised, until machines report theirs.
func homeShaped(dir string) bool {
	parent := path.Dir(dir)
	return dir == "/root" || dir == "/var/root" || parent == "/home" || parent == "/Users"
}

// isolatedProjectAt is the project that keeps agents out of dir on a machine, or nil. A folder inside the project's is
// the project's own; one of reet's worktrees is not, and nothing on a microVM is.
func (s *server) isolatedProjectAt(uid int64, agent, dir string) (*store.FolderProject, error) {
	home := dir == ""
	dir = path.Clean(dir)
	if strings.Contains(dir, "/.reet/worktrees/") {
		return nil, nil
	}
	projects, err := s.st.IsolatedProjectsFor(uid, agent)
	if err != nil || len(projects) == 0 {
		return nil, err
	}
	if _, _, onVM := s.vmHostOf(uid, agent); onVM {
		return nil, nil
	}
	for _, p := range projects {
		if home && homeShaped(p.Dir) || dir == p.Dir || strings.HasPrefix(dir, strings.TrimSuffix(p.Dir, "/")+"/") {
			return &p, nil
		}
	}
	return nil, nil
}
