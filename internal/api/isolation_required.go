package api

import (
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	sentenceIsolationRun    = "This project does not let agents work where this one would have. Start it again in a worktree, or in a microVM if the project asks for one."
	sentenceIsolationUnread = "reet could not read where this project lets agents work, so nothing was started. Try again."
)

// isolationRefusal is why an agent may not start as asked, or nil: a project it would work in keeps agents to a
// worktree or a microVM and this one would work in the project's own folder, or keeps them to a microVM and this one
// would work on the machine. It is asked as a start resolves, so that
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
	with, _ := terminalproto.ParseWith(c.With) // one that does not parse is refused as invalid by the broker
	for i, d := range append([]terminalproto.WithDir{{Dir: c.Dir, Worktree: c.Worktree != ""}}, with...) {
		p, err := s.isolatedProjectAt(uid, agent, d.Dir, d.Worktree)
		if err != nil {
			return unread
		}
		if p == nil {
			continue
		}
		return &terminalbroker.IsolationRequiredError{Sentence: isolationSentence(p, c.Resume || c.ResumeACP != "", i > 0)}
	}
	return nil
}

func isolationSentence(p *store.FolderProject, continues, extra bool) string {
	if p.Isolation == store.IsolationVM {
		rule := p.Name + " only lets agents work in a microVM. "
		switch {
		case extra:
			return rule + "Leave it out of this session."
		case continues:
			return rule + "That session worked on the machine itself, so it cannot continue. Start a new session in a microVM."
		}
		return rule + "Start a new session or outcome in a microVM instead."
	}
	rule := p.Name + " only lets agents work in a worktree or a microVM. "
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
	p, err := s.isolatedProjectAt(uid, session.AgentID, session.Dir, session.WorktreePath != "")
	if err != nil {
		return &terminalbroker.IsolationRequiredError{Sentence: sentenceIsolationUnread, Unread: true}
	}
	if p != nil {
		return &terminalbroker.IsolationRequiredError{Sentence: isolationSentence(p, true, false)}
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

// isolatedProjectAt is the project that keeps an agent out of dir on a machine, or nil; worktree is whether it is given
// a worktree of dir. A folder inside the project's is the project's own. One of reet's worktrees belongs to the project
// it was made from, which minds only when it keeps agents to a microVM. Nothing on a microVM is kept from anyone.
func (s *server) isolatedProjectAt(uid int64, agent, dir string, worktree bool) (*store.FolderProject, error) {
	home := dir == ""
	dir = path.Clean(dir)
	projects, err := s.st.IsolatedProjectsFor(uid, agent)
	if err != nil || len(projects) == 0 {
		return nil, err
	}
	if _, _, onVM := s.vmHostOf(uid, agent); onVM {
		return nil, nil
	}
	repo, folders := "", []string{dir}
	if _, in, found := strings.Cut(dir, "/.reet/worktrees/"); found { // <project>/<repo>/<run>, or a folder within it
		at := append(strings.SplitN(in, "/", 4), "", "")
		source, known, err := s.st.WorktreeSourceDir(uid, agent, at[1], at[2])
		if err != nil {
			return nil, err
		}
		started, own, err := s.st.WorktreeSessionDirs(uid, agent, at[1], at[2])
		if err != nil {
			return nil, err
		}
		worktree = true
		if known {
			folders = append(folders, source)
		}
		if own || !known {
			folders = append(folders, started...)
		}
		if !own && !known {
			repo = at[1] // nothing says which folder it was made from: any of its name may be the one
		}
	}
	for _, p := range projects {
		if worktree && p.Isolation != store.IsolationVM {
			continue
		}
		within := func(dir string) bool {
			return dir == p.Dir || strings.HasPrefix(dir, strings.TrimSuffix(p.Dir, "/")+"/")
		}
		if home && homeShaped(p.Dir) || slices.ContainsFunc(folders, within) || repo != "" && repo == terminalproto.Slug(path.Base(p.Dir), "repo") {
			return &p, nil
		}
	}
	return nil, nil
}
