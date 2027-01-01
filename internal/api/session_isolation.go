package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// isolateWorktree makes a launch in a saved git repository run in a worktree
// of its own, whatever the client asked for, and names the project's base
// branch for it to start from. Two agents can then never share one checkout
// of a repository reet knows about.
//
// The run token comes from the request id, never from a clock or a random
// source: a retried create must carry the same token so the machine adopts
// the worktree it already made. A launch that is not an agent start, that
// already names a worktree, that reopens an earlier conversation, or that is
// already inside a reet worktree is left alone. It reports whether it added a
// worktree.
func (s *server) isolateWorktree(uid int64, agent, requestID string, c *terminalproto.Create) bool {
	if c.Tool == "" || c.Dir == "" || c.Worktree != "" || c.Resume || c.ResumeACP != "" {
		return false
	}
	if strings.Contains(path.Clean(c.Dir), "/.reet/worktrees/") {
		return false
	}
	// Reuse the controller-derived identity from the original receipt. A
	// project renamed/removed, or its base rebranched, while a reply was
	// uncertain cannot change a retry: it must be the create already stored.
	if operation, err := s.st.TerminalOperationFor(uid, agent, "create", requestID); err == nil && operation.Create != nil {
		c.Worktree, c.Project, c.Base = operation.Create.Worktree, operation.Create.Project, operation.Create.Base
		if c.Worktree != "" && c.ProjectID == "" {
			if session, err := s.st.TerminalSessionFor(uid, operation.SessionID); err == nil && session.ProjectID != nil {
				c.ProjectID = *session.ProjectID
			}
		}
		return c.Worktree != ""
	}
	p, ok, err := s.st.RepoProjectForDir(uid, agent, c.Dir)
	// A copied project's sessions work in the copy itself: that is the work that comes back.
	if err != nil || !ok || p.CopiedFrom != "" {
		return false
	}
	c.Worktree = worktreeRunToken(requestID)
	c.Project = terminalproto.Slug(p.Name, "project")
	if c.ProjectID == "" {
		c.ProjectID = p.ID
	}
	c.Base = s.isolatedBase(uid, agent, p, c.Base, c.PullLatest)
	return true
}

// isolatedBase is the base an isolated session in project p starts from:
// base when the launch named one, else the project's.
func (s *server) isolatedBase(uid int64, agent string, p store.FolderProject, base, pullLatest string) string {
	fetchesBase := s.machineFetchesBase(uid, agent)
	if base == "" && fetchesBase {
		// The project's saved base is what work on it starts from: an explicit
		// choice for this repository, which may well refuse a launch when the
		// branch is gone. A launch that named its own base keeps it, and a
		// project that saved none leaves the choice to the machine, which
		// starts from the branch the repository's remote calls its default.
		// The account's default base is never filled in here: it is one branch
		// name for every repository, and a repository that calls its own
		// branch something else would refuse a launch that used to run. The
		// browser sends it where it applies, and a machine from before
		// base-fresh-v1 is named no base at all.
		base = p.BaseBranch
	}
	// "Start from GitHub's latest" is the person's default for this repository
	// or account, overridable for one start. It is carried by naming GitHub's
	// own branch, origin/<base>, which the machine already fetches and starts
	// from whatever the local branch holds: no new wire field, and an older
	// machine simply uses the last fetched remote branch.
	// A branch name is at most 255 bytes (terminalproto.ValidRefName); the
	// origin/ prefix must fit inside that or the create would be refused.
	roomForPrefix := len(base)+len("origin/") <= 255
	if fetchesBase && base != "" && roomForPrefix && !strings.HasPrefix(base, "origin/") && s.pullLatestFor(uid, p, pullLatest) {
		base = "origin/" + base
	}
	return base
}

// pullLatestFor answers whether an isolated session in project p starts from
// GitHub's latest commit: the launch's own answer when it has one, else the
// project's, else the account's default (yes when the profile has none).
func (s *server) pullLatestFor(uid int64, p store.FolderProject, override string) bool {
	switch override {
	case "yes":
		return true
	case "no":
		return false
	}
	switch p.PullLatest {
	case "yes":
		return true
	case "no":
		return false
	}
	profile, err := s.st.ProfileFor(uid)
	if err != nil {
		// Nothing readable says yes: keep the launch's old behaviour.
		return false
	}
	return profile.PullLatestByDefault
}

// machineFetchesBase reports whether the machine's stored capabilities
// negotiated base-fresh-v1, so it fetches a worktree's base from GitHub and
// says what it started from, and agents-v2, without which the broker refuses
// a create that names a base at all. Only such a machine is named one.
func (s *server) machineFetchesBase(uid int64, agent string) bool {
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	return err == nil && caps.Capabilities.BaseFresh && caps.Capabilities.AgentsV2
}

// baseWorthANotice says whether where a worktree started from is worth
// telling the person about: the task did not start from the base as GitHub
// has it, or GitHub was never reached. The rest (the two sides agreed, the
// repository has no such local branch, there is no such branch on GitHub)
// needs no notice.
func baseWorthANotice(relation string) bool {
	switch terminalproto.BaseRelation(relation) {
	case terminalproto.BaseBehind, terminalproto.BaseAhead, terminalproto.BaseDiverged, terminalproto.BaseFetchFailed:
		return true
	}
	return false
}

// recordSessionBase notes what a session's worktree started from, once per
// session: the branch the machine resolved, how that stood against GitHub's
// and the commit the worktree was made at. The broker calls it wherever a
// base is first stored, so a session started by a project run, by a start in
// several projects at once or by a create whose reply came after the call
// gave up is noticed as well as one the browser started on its own. The
// source follows the launch audit's ("ui": a browser launch, an outcome's and
// a run's are all the person's own).
func (s *server) recordSessionBase(uid int64, agent, session string, base terminalproto.BaseState) {
	if !baseWorthANotice(string(base.Relation)) {
		return
	}
	_ = s.st.AddEventOnceFor(uid, "ui", "worktree-base", "", map[string]string{
		"machine": agent, "host": s.machineHost(uid, agent), "session": session,
		"base": base.Base, "relation": string(base.Relation), "start": base.Start,
	})
}

// worktreeRunToken derives a valid run token (32 lower-case hex digits) from a
// create's request id.
func worktreeRunToken(requestID string) string {
	sum := sha256.Sum256([]byte("reet-session-worktree|" + requestID))
	return hex.EncodeToString(sum[:16])
}

// worktreeHold says why removing a session was refused: its worktree is still
// there. Code is the stable error code; State is set when a person can still
// confirm the removal (uncommitted changes), so the reply can show what would
// be lost and carry the fingerprint the confirmation must repeat.
type worktreeHold struct {
	Status int
	Code   string
	Msg    string
	State  *terminalproto.WorktreeState
}

// worktreeConfirm is what a person confirmed when removing a session whose
// worktree has uncommitted changes: the counts and fingerprint they were shown.
// Discard, Force or Forget also confirms removing the session when its worktree
// cannot be checked or reached, leaving that worktree behind.
type worktreeConfirm struct {
	Discard     bool   `json:"discard"`
	Changed     *int   `json:"changed"`
	Unpushed    *int   `json:"unpushed"`
	Fingerprint string `json:"fingerprint"`
	Force       bool   `json:"force"`
	Forget      bool   `json:"forget"`
}

func (c worktreeConfirm) leavesUnreachable() bool { return c.Discard || c.Force || c.Forget }

// releaseSessionWorktree makes sure a session being removed from history
// leaves no worktree behind. It returns nil only when the worktree is gone (or
// never existed). Clean worktrees are removed at once. One with uncommitted
// changes is removed only when the person confirmed deleting exactly those
// changes. Anything else (the session still running, the machine offline or
// failing, a check the machine refuses) holds the removal: the session stays,
// and nothing is lost. The branch is always kept.
func (s *server) releaseSessionWorktree(ctx context.Context, uid int64, sess store.TerminalSession, c worktreeConfirm) *worktreeHold {
	if sess.WorktreePath == "" || sess.WorktreeRepo == "" {
		return nil
	}
	project, run, ok := worktreeParts(sess.WorktreePath)
	if !ok {
		return nil
	}
	// A Factory pipeline's later stages, and any retry, work in the worktree
	// its first session was given. It stays while the pipeline has work left.
	if s.gafferProviders != nil && s.gafferProviders.WorkDirInUse(uid, sess.WorktreePath) {
		return &worktreeHold{Status: http.StatusConflict, Code: "worktree_in_pipeline", Msg: "A Factory pipeline still works in this session's worktree, so the session and the worktree are kept. Let the pipeline finish, or stop following its outcome and archive it, then remove the session."}
	}
	switch sess.State {
	case terminalproto.Ended, terminalproto.Exited, terminalproto.Lost:
	default:
		return &worktreeHold{Status: http.StatusConflict, Code: "session_running", Msg: "End the session and wait for it to stop before removing it. Its worktree is still in use."}
	}
	// A destroyed VM's worktrees went with its disk: there is nothing to remove and nobody to ask.
	// The same holds for an enrolment that no longer exists at all, if its record was removed by an older controller.
	if s.goneVM(uid, sess.AgentID) != "" || !s.agentEnrolled(uid, sess.AgentID) {
		return nil
	}
	if hold := s.worktreeSessionHold(uid, sess.AgentID, run); hold != nil {
		return hold
	}
	// The worktrees made for the session's extra folders go first, so a
	// session is never left with its own gone and one of theirs unmanaged.
	if hold := s.releaseExtraWorktrees(ctx, uid, sess, project, run, c); hold != nil {
		return hold
	}
	state, err := s.terminals.WorktreeStatus(ctx, uid, sess.AgentID, project, sess.WorktreeRepo, run)
	switch {
	case errors.Is(err, terminalbroker.ErrWorktreeNotFound):
		_ = s.st.MarkWorktreeGone(uid, sess.AgentID, sess.WorktreePath)
		return nil
	case err != nil:
		if c.leavesUnreachable() {
			_ = s.st.MarkWorktreeGone(uid, sess.AgentID, sess.WorktreePath)
			return nil
		}
		return &worktreeHold{Status: http.StatusServiceUnavailable, Code: "worktree_unreachable", Msg: "Couldn't reach " + s.machineHost(uid, sess.AgentID) + " to remove this session's worktree. The session is kept; try again when the machine is online."}
	}
	status, reason := classifyWorktree(state)
	shown := terminalbroker.WorktreeCounts{Changed: state.Changed, Unpushed: state.Unpushed}
	switch status {
	case sweepSafe:
	case sweepReview:
		confirmed := c.Discard && c.Changed != nil && c.Unpushed != nil && *c.Changed == state.Changed && *c.Unpushed == state.Unpushed &&
			state.Fingerprint != "" && c.Fingerprint == state.Fingerprint
		if !confirmed {
			return &worktreeHold{Status: http.StatusConflict, Code: "worktree_unsaved", State: &state,
				Msg: "This session's worktree has uncommitted changes. Removing the session deletes them. Confirm to delete them, or commit them first."}
		}
		shown.Discard, shown.Fingerprint = true, state.Fingerprint
	default:
		return &worktreeHold{Status: http.StatusConflict, Code: "worktree_blocked", Msg: "This session's worktree can't be removed safely (" + reason + "). The session is kept; sort the worktree out first."}
	}
	// Again, now that the machine has been waited for: a chat may have been continued there since.
	if hold := s.worktreeSessionHold(uid, sess.AgentID, run); hold != nil {
		return hold
	}
	removed, err := s.terminals.WorktreeRemove(ctx, uid, sess.AgentID, project, sess.WorktreeRepo, run, shown)
	switch {
	case errors.Is(err, terminalbroker.ErrWorktreeNotFound):
	case err != nil:
		return &worktreeHold{Status: http.StatusConflict, Code: "worktree_not_removed", Msg: "The worktree couldn't be removed (it may have changed just now). The session is kept; check again."}
	}
	detail := map[string]string{"machine": sess.AgentID, "host": s.machineHost(uid, sess.AgentID), "path": removed.Path, "branch": removed.Branch, "session": sess.ID}
	if shown.Discard {
		detail["discardedChanges"] = strconv.Itoa(state.Changed)
	}
	s.event(uid, "ui", "worktree-remove", "", detail)
	_ = s.st.MarkWorktreeGone(uid, sess.AgentID, sess.WorktreePath)
	s.recordRunWorktreeRemoved(uid, sess.AgentID, sess.WorktreeRepo, run)
	s.autoPruneAfterWorktree(uid, sess.AgentID, sess.WorktreeRepo, run)
	return nil
}

// worktreeSessionHold keeps the worktrees of a run that a session still works in.
func (s *server) worktreeSessionHold(uid int64, agent, run string) *worktreeHold {
	if !s.st.WorktreeInSession(uid, agent, run) {
		return nil
	}
	return &worktreeHold{Status: http.StatusConflict, Code: "worktree_in_session", Msg: "Another session still works in this session's worktree, so the session and the worktree are kept. End that one first, then remove this one."}
}

// releaseExtraWorktrees removes, as releaseSessionWorktree does the session's
// own, the worktrees made for its extra folders (Create.With): the same run in
// each folder's repository. Only a clean one goes. The person's confirmation
// to discard unsaved work covers the session's own worktree only, so one of
// these with unsaved work holds the removal, and nothing is lost.
func (s *server) releaseExtraWorktrees(ctx context.Context, uid int64, sess store.TerminalSession, project, run string, c worktreeConfirm) *worktreeHold {
	create, ok := s.st.TerminalCreateFor(uid, sess.AgentID, sess.ID)
	if !ok {
		return nil
	}
	for _, w := range create.WithTrees(sess.WorktreePath) {
		state, err := s.terminals.WorktreeStatus(ctx, uid, sess.AgentID, project, w.Repo, run)
		switch {
		case errors.Is(err, terminalbroker.ErrWorktreeNotFound):
			_ = s.st.MarkWorktreeGone(uid, sess.AgentID, w.Path)
			continue
		case err != nil:
			if c.leavesUnreachable() {
				_ = s.st.MarkWorktreeGone(uid, sess.AgentID, w.Path)
				continue
			}
			return &worktreeHold{Status: http.StatusServiceUnavailable, Code: "worktree_unreachable", Msg: "Couldn't reach " + s.machineHost(uid, sess.AgentID) + " to remove the worktrees this session made. The session is kept; try again when the machine is online."}
		}
		if status, reason := classifyWorktree(state); status != sweepSafe {
			return &worktreeHold{Status: http.StatusConflict, Code: "worktree_extra_unsaved", Msg: "The worktree this session made in " + w.Repo + " has unsaved work (" + reason + "), so the session is kept. Commit or sort it out there first."}
		}
		shown := terminalbroker.WorktreeCounts{Changed: state.Changed, Unpushed: state.Unpushed}
		if hold := s.worktreeSessionHold(uid, sess.AgentID, run); hold != nil {
			return hold
		}
		removed, err := s.terminals.WorktreeRemove(ctx, uid, sess.AgentID, project, w.Repo, run, shown)
		if err != nil && !errors.Is(err, terminalbroker.ErrWorktreeNotFound) {
			return &worktreeHold{Status: http.StatusConflict, Code: "worktree_not_removed", Msg: "The worktree in " + w.Repo + " couldn't be removed (it may have changed just now). The session is kept; check again."}
		}
		if err == nil {
			s.event(uid, "ui", "worktree-remove", "", map[string]string{"machine": sess.AgentID, "host": s.machineHost(uid, sess.AgentID), "path": removed.Path, "branch": removed.Branch, "session": sess.ID})
		}
		_ = s.st.MarkWorktreeGone(uid, sess.AgentID, w.Path)
		s.recordRunWorktreeRemoved(uid, sess.AgentID, w.Repo, run)
		s.autoPruneAfterWorktree(uid, sess.AgentID, w.Repo, run)
	}
	return nil
}

// onSessionClosed runs after a session row has been observed closed. When the
// person ended it with remove from history and it worked in a worktree, the
// worktree is checked and removed now that the machine is no longer using it,
// and only then is the session hidden from history. Uncommitted changes are
// never discarded automatically: a worktree that needs a person's decision
// keeps the session in history, where the existing removal flow asks.
func (s *server) onSessionClosed(uid int64, agentID, sessionID string) {
	sess, err := s.st.TerminalSessionFor(uid, sessionID)
	if err != nil || sess.WorktreePath == "" || !sess.RemoveHistory {
		return
	}
	if archived, err := s.st.TerminalArchivedFor(uid, sessionID); err != nil || archived {
		return
	}
	if !s.claimSessionCleanup(sessionID) {
		return
	}
	defer s.releaseSessionCleanup(sessionID)
	ctx, cancel := context.WithTimeout(s.baseContext(), 3*time.Minute)
	defer cancel()
	hold := s.releaseSessionWorktree(ctx, uid, sess, worktreeConfirm{})
	if hold != nil {
		// The worktree could not go safely, so the session stays visible with
		// the reason; the person can confirm unsaved work from its menu.
		_ = s.st.AddEventOnceFor(uid, "system", "worktree-kept", "", map[string]string{"machine": sess.AgentID, "host": s.machineHost(uid, sess.AgentID), "path": sess.WorktreePath, "code": hold.Code})
		return
	}
	if err := s.st.ArchiveTerminalFor(uid, sessionID); err != nil {
		return
	}
	s.terminals.CloseChat(uid, sessionID)
	s.event(uid, "system", "session-remove", "", map[string]string{"machine": sess.AgentID, "host": s.machineHost(uid, sess.AgentID), "session": sessionID})
}

// onPeerReady resumes cleanups that could not reach the machine before, such
// as one observed while the connection was still synchronizing, or one
// interrupted by a controller restart. It only looks at this machine's closed
// remove-history sessions that still hold a worktree. It also fills in the machine's model lists, and first has it
// delete the project variables that were removed while it was away.
func (s *server) onPeerReady(uid int64, agentID string) {
	s.sendMachineRemovals(uid, agentID)
	// SyncAgentsFor leaves VMs out: one is made for one job, which should not share its start with listing models.
	if machines, err := s.st.SyncAgentsFor(uid); err == nil && slices.ContainsFunc(machines, func(a store.SyncAgent) bool { return a.ID == agentID }) {
		s.kickModels(uid, agentID)
		s.updateSharedVMHost(uid, agentID)
	}
	const maxCleanups = 50
	sessions, err := s.st.TerminalCleanupCandidatesFor(uid, agentID, maxCleanups)
	if err != nil {
		return
	}
	for _, sess := range sessions {
		s.onSessionClosed(uid, agentID, sess.ID)
	}
}

func (s *server) claimSessionCleanup(sessionID string) bool {
	s.sessionCleanupMu.Lock()
	defer s.sessionCleanupMu.Unlock()
	if s.sessionCleanup[sessionID] {
		return false
	}
	if s.sessionCleanup == nil {
		s.sessionCleanup = map[string]bool{}
	}
	s.sessionCleanup[sessionID] = true
	return true
}

func (s *server) releaseSessionCleanup(sessionID string) {
	s.sessionCleanupMu.Lock()
	delete(s.sessionCleanup, sessionID)
	s.sessionCleanupMu.Unlock()
}
