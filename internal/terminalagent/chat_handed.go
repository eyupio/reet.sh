package terminalagent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// inGuest is whether this machine is a VM that a reet machine hosts; tests replace it.
var inGuest = terminalhost.InVM

var errOpenCodeUnsigned = errors.New("OpenCode has no key for")

// unsignedOpenCode refuses a chat in a VM on a model whose provider OpenCode has no key for there. OpenCode starts it
// all the same, and its first reply is only "Unauthorized". OpenCode's own provider is not asked about: some of its
// models need no key.
func unsignedOpenCode(tool, model, home string, env []string) error {
	provider, _, _ := strings.Cut(model, "/")
	if tool != "opencode" || provider == "opencode" || !inGuest() {
		return nil
	}
	for _, p := range agentaccounts.OpenCodeProviders {
		if slices.Contains(p.IDs, provider) && !agentaccounts.New(agentaccounts.Options{Home: home, Env: env}).OpenCodeSignedIn(p) {
			return fmt.Errorf("%w %s in this VM, so the chat was not started. Run reet agent vm signin set %s on the machine that hosts it, then start in a new VM.", errOpenCodeUnsigned, p.Name, p.Key)
		}
	}
	return nil
}

// withHanded gives a chat agent what a VM's sessions are given
// (terminalhost.HandedEnv): env with the additions, and spec allowing each of
// them through, which its kind alone would not. The additions are the VM's
// owner's to name, unlike a variable that happens to be in the agent's own
// environment, which the kind's list still keeps out. spec is a copy: the
// kind's own list is shared and is not grown. A Codex chat handed its key is
// also told to sign in with it (acpagent.WithKeyLogin).
//
// In a fenced guest the proxy's names are let through too, handed or not: the
// agent restarts itself with them, so HandedEnv finds them already there and
// hands nothing, and without them the adapter has no way out.
func withHanded(spec acpagent.Spec, env, handed []string) (acpagent.Spec, []string) {
	allow := handed
	if vmhost.InFencedGuest() {
		allow = append(slices.Clone(handed), vmhost.FenceEnv...)
	}
	if len(allow) == 0 {
		return spec, env
	}
	spec.EnvAllowlist = slices.Clone(spec.EnvAllowlist)
	for _, entry := range allow {
		if name, _, _ := strings.Cut(entry, "="); !slices.Contains(spec.EnvAllowlist, name) {
			spec.EnvAllowlist = append(spec.EnvAllowlist, name)
		}
	}
	return acpagent.WithKeyLogin(spec, append(slices.Clone(env), handed...))
}

// varsNow is the variables that a session started now gets: in a VM those of its project, which its host handed it and
// which must be all that names lists, and elsewhere those that names lists of the project it is told of, if any.
func (s *chatSupervisor) varsNow(ctx context.Context, project, names string) ([]projectvars.Variable, error) {
	vars, err := terminalhost.HandedVars(ctx)
	if err != nil || project == "" {
		return vars, err
	}
	if terminalhost.InVM() {
		return vars, terminalhost.CheckHandedVars(vars, project, names)
	}
	listed, err := terminalhost.ListedVars(s.opts.ProjectVars, project, names)
	return append(vars, listed...), err
}

// chatVars is varsNow for a chat of spec.
// One that its agent would not see is refused, as one that is not here is, and never left out.
func (s *chatSupervisor) chatVars(ctx context.Context, spec acpagent.Spec, project, names string) ([]projectvars.Variable, error) {
	vars, err := s.varsNow(ctx, project, names)
	for _, v := range vars {
		if spec.OwnsEnv(v.Name) {
			return nil, terminalhost.ProjectVarsError{Project: project, Err: errors.New("reet sets " + v.Name + " for " + spec.DisplayName + " itself. Give the variable another name.")}
		}
	}
	return vars, err
}

// withVars gives a chat agent its project's variables on top of what withHanded gave it, each in place of any of its name.
// spec is a copy, as withHanded's is.
func withVars(spec acpagent.Spec, env []string, vars []projectvars.Variable) (acpagent.Spec, []string) {
	spec.EnvAllowlist = slices.Clone(spec.EnvAllowlist)
	for _, v := range vars {
		if !slices.Contains(spec.EnvAllowlist, v.Name) {
			spec.EnvAllowlist = append(spec.EnvAllowlist, v.Name)
		}
	}
	return spec, terminalhost.WithVars(env, vars)
}

// hideGiven is what replaces, in all that cs says from here on, the values it is about to be started with and those that its
// session, the conversation it continues, and the terminals in its folder, which may have continued that too, were given.
func (s *chatSupervisor) hideGiven(cs *chatSession, vars []projectvars.Variable) *hider {
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation := conversationKey(cs.tool, cs.acpID)
	s.noteGivenLocked(cs.id, vars)
	if conversation != "" {
		s.noteGivenLocked(cs.id, s.given[conversation])
		s.noteGivenLocked(cs.id, s.given[folderKey(cs.dir)])
		s.noteGivenLocked(cs.id, vars) // the newest first
		s.given[conversation] = s.given[cs.id]
	}
	cs.hide = newHider(s.given[cs.id])
	return cs.hide
}

// folderKey is, in chatSupervisor.given, what the terminals in a folder were started with.
func folderKey(dir string) string { return "folder " + dir }

// noteGivenLocked remembers the values that a session, conversation or folder is started with, for hideGiven; the caller
// holds s.mu. The newest come first, so that of two names with one value the present one is shown.
// shortcut: kept until reet restarts, even for a session that is gone; drop them with it if machines run thousands of chats.
func (s *chatSupervisor) noteGivenLocked(key string, vars []projectvars.Variable) {
	all := slices.Clone(vars)
	for _, old := range s.given[key] {
		if !slices.ContainsFunc(vars, func(v projectvars.Variable) bool { return v.Name == old.Name && v.Value == old.Value }) {
			all = append(all, old)
		}
	}
	if len(all) > 0 {
		s.given[key] = all
	}
}

// willGive takes a chat that is about to be started with vars out of the record of those without any. In a VM, whose reet
// keeps none of its project's, it also notes that some were given, as the history of the next boot may tell them.
func (s *chatSupervisor) willGive(cs *chatSession, vars []projectvars.Variable) error {
	if len(vars) == 0 {
		return nil
	}
	if s.opts.ProjectVars.Remember() != nil {
		return errWithoutVarsNotSaved
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.without.drop(cs.id, conversationKey(cs.tool, cs.acpID), "")
}

// conversationOpened remembers what may be in the conversation of a chat that has started; known says whether that is all
// that reet gave it.
func (s *chatSupervisor) conversationOpened(cs *chatSession, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation := conversationKey(cs.tool, cs.acpID)
	if conversation == "" {
		return
	}
	s.noteGivenLocked(conversation, s.given[cs.id])
	if !known {
		return
	}
	s.followed[conversation] = true
	if len(s.given[conversation]) == 0 && len(s.given[folderKey(cs.dir)]) == 0 {
		s.without.add(startedWithout{cs.id, conversation, cs.dir})
	}
}

// createTerminal starts a terminal and remembers what it was started with, for the chat it may be switched to and for those
// that continue a conversation in its folder: the person can open any of them in it, and reet is not told.
func (s *chatSupervisor) createTerminal(ctx context.Context, shells shellHost, requestID, sessionID string, in terminalproto.Create) (terminalhost.ManagedSession, error) {
	began := time.Now().UnixMilli()
	// shortcut: the terminal reads the values again as it starts, so one changed in between is not noted; have it say which
	// it read if that is ever seen.
	vars, err := s.varsNow(ctx, in.Vars, in.VarNames)
	if err != nil {
		// What it would be given could not be hidden later. A request made again starts nothing, and has its answer.
		if sessions, _ := shells.List(ctx); !slices.ContainsFunc(sessions, func(m terminalhost.ManagedSession) bool { return m.ID == sessionID }) {
			return terminalhost.ManagedSession{}, err
		}
	}
	dir, _ := terminalhost.ResolveDir(s.opts.Home, in.Dir)
	conversation := conversationKey(in.Tool, in.LaunchSession)
	if err := s.noteTerminal(sessionID, conversation, dir, vars); err != nil {
		return terminalhost.ManagedSession{}, err
	}
	created, err := shells.Create(ctx, requestID, sessionID, in)
	if err != nil {
		return created, err
	}
	if created.WorktreePath != "" {
		dir = created.WorktreePath
		_ = s.noteTerminal(sessionID, conversation, dir, vars) // a new folder, seldom in the record
	}
	// The answer to a request made again is the terminal it made then, perhaps with other values.
	if created.CreatedAt >= began && in.LaunchSession == "" && !in.Resume {
		s.follow(sessionID)
	}
	return created, nil
}

// noteTerminal remembers the values that a terminal is started with.
func (s *chatSupervisor) noteTerminal(sessionID, conversation, dir string, vars []projectvars.Variable) error {
	if len(vars) == 0 {
		return nil
	}
	if s.opts.ProjectVars.Remember() != nil {
		return errWithoutVarsNotSaved
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noteGivenLocked(sessionID, vars)
	s.noteGivenLocked(folderKey(dir), vars)
	if conversation != "" {
		s.noteGivenLocked(conversation, vars)
	}
	return s.without.drop(sessionID, conversation, dir)
}

func (s *chatSupervisor) follow(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.followed[session] = true
}

// mayTellOldValues says whether the conversation that a session continues may hold a value that is not known here.
func (s *chatSupervisor) mayTellOldValues(session, tool, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	conversation := conversationKey(tool, id)
	return !s.followed[session] && !s.followed[conversation] && !s.without.has(session, conversation) && s.opts.ProjectVars.Ever()
}

const historyLeftOut = "The earlier conversation is not shown here. reet has restarted since it began, or it began elsewhere, so reet does not know which variables' values it may hold and could not hide them. The agent still has the conversation."
