package api

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What a person does with a start that has ended. They try a failed one again, from where it got to; or they dismiss it.

var errRetryUnavailable = &projectRefusal{http.StatusConflict, "retry_unavailable", "", "This start can't be tried again.", ""}

var errOtherCode = &projectRefusal{http.StatusConflict, "other_code", "", "This project has other code by now. Change the setup to start again.", ""}

// canRetry reports whether the start h can be tried again. Any caller but the browser asks again by itself.
func (h *heldStart) canRetry() bool {
	return h.phase == startFailed && h.in.By == "browser" && !h.imagesGone
}

// canCopy reports whether the start h, which could not get its project's code from GitHub into its VM, can be tried
// again with a copy of the project's folder. It asks no machine.
func (s *server) canCopy(h *heldStart) bool {
	job := h.plan.job
	if !h.canRetry() || h.plan.from != "github" || job == nil || h.project != "" {
		return false
	}
	p, err := s.st.FolderProjectFor(job.uid, h.plan.launch.ProjectID)
	if err != nil {
		return false
	}
	caps, err := s.st.RemoteCapabilitiesFor(job.uid, p.Host)
	if err != nil {
		return false
	}
	choice := vmChoiceFor(h.plan.host, &caps.Capabilities, firstOf(p.Origin, p.Remote), true, false, false, p.Name)
	return choice.Offer && choice.Off["folder"] == ""
}

// retryStart tries uid's failed start id again under requestID, and answers the new start and whether this call began
// it. from is "folder" for a copy of the project's folder (canCopy), or empty. The old start goes once the new one is
// held, and is left as it was when it cannot be.
func (s *server) retryStart(uid int64, id, requestID, from string) (startView, bool, error) {
	// In this order: a start that this same retry has replaced already goes only once the new one is held.
	old, found := s.sessionStarts.get(startKey(uid, id))
	if view, held, err := s.browserStartHeld(uid, requestID); held || err != nil {
		return view, false, err
	}
	switch {
	case !found:
		return startView{}, false, errStartNotHeld
	case old.imagesGone:
		return startView{}, false, errImagesGone
	case !old.canRetry() || from != "" && (from != "folder" || !s.canCopy(&old)):
		return startView{}, false, errRetryUnavailable
	}
	h, err := s.planRetry(uid, &old, requestID, from)
	if err != nil {
		return startView{}, false, err
	}
	h, fresh, err := s.hold(uid, h)
	if err != nil {
		return startView{}, false, startNotTaken(err)
	}
	return s.startViewOf(uid, &h, false), fresh, nil
}

// planRetry is the start that tries old again under requestID, planned from as far as old got. It holds what old was
// first asked with, so that a later try can still begin from nothing, and the messages that waited with it.
func (s *server) planRetry(uid int64, old *heldStart, requestID, from string) (heldStart, error) {
	in := old.in
	in.RequestID, in.Launch.RequestID = requestID, requestID
	if from != "" {
		in.From, in.Launch.Base = from, "" // a copy gets no worktree, which a base is for
	}
	ask := in
	ask.Launch.Yolo = old.plan.launch.Yolo // off once its person let go of it
	h := heldStart{in: in, plan: old.plan, created: time.Now(), vm: old.vm, project: old.project, messages: old.messages, replaces: startKey(uid, old.in.RequestID)}
	h.plan.launch = ask.Launch
	if old.unanswered != nil {
		// Its agent may be running. The very create that was sent goes again, under its own id, and the broker answers it
		// from its record: nothing is planned or asked about, or it would be another create and make a second agent.
		sent := *old.unanswered
		if op, err := s.st.TerminalOperationFor(uid, sent.AgentID, "create", sent.RequestID); err == nil && op.Create != nil {
			sent.desk = &op.Create.Desk // What its machine can do with a desk pane may have changed since.
		}
		h.plan.again, h.plan.asks, h.plan.asleep = &sent, false, false
		h.launched = true // too late to stop, as it was the first time
		h.marks = []stageMark{{"there", h.created}, {"cloned", h.created}}
		if slices.ContainsFunc(old.marks, func(m stageMark) bool { return m.Stage == "noskills" }) {
			h.marks = append(h.marks, stageMark{"noskills", h.created})
		}
		h.marks = append(h.marks, stageMark{"ready", h.created})
		return h, nil
	}
	yes := ask.Launch.Yolo || ask.Launch.Trust // which its person gave for the code that it had
	if old.plan.job != nil && old.project != "" {
		p, err := s.st.FolderProjectFor(uid, old.project)
		switch {
		case err == nil && yes && !hasItsCode(p):
			return h, errOtherCode
		case err == nil:
			// Its code is in place, so it is planned as a start in that project where it is. What the person chose, and the
			// VM that was made for it, stay the start's own.
			ask.Where, ask.From, ask.Repo, ask.Empty = "machine", "", "", false
			ask.Launch.startIn(p)
			there, err := s.planBrowserStart(uid, ask)
			h.plan.again, h.plan.asks, h.plan.asleep, h.plan.unskilled = &there.launch, there.asks, there.asleep, there.unskilled
			return h, err
		case !errors.Is(err, store.ErrFolderProjectNotFound):
			return h, folderRefusal(err, "") // It may be there yet, and a second VM is not made on a guess.
		}
	}
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return h, folderRefusal(err, "") // Its VM may be there yet, and is not said to have gone.
	}
	h.vmRemade = old.vm != nil && !slices.ContainsFunc(agents, func(a store.SyncAgent) bool { return a.ID == old.vm.AgentID && a.GoneAt == 0 })
	h.vm, h.project = nil, ""
	h.plan, err = s.planBrowserStart(uid, ask)
	if err == nil && yes && !sameCode(old.plan.job, h.plan.job) {
		err = errOtherCode
	}
	return h, err
}

// sameCode reports whether two plans of one start get the same code: on one machine, the same repository, or for a copy
// the same folder.
func sameCode(a, b *cloneJob) bool {
	switch {
	case a == nil || b == nil:
		return a == b // Code that is there already: planning the start checks that its project still has that folder.
	case a.host != b.host || a.copy != b.copy:
		return false
	case a.copy:
		return a.like.Dir == b.like.Dir
	}
	return strings.EqualFold(a.owner+"/"+a.repo, b.owner+"/"+b.repo)
}

// codeRefusal is why the yes of in is not taken for what plan gets, and nil when that is what the form showed: a repository
// or a folder that is copied, on the machine that in names.
func codeRefusal(plan sessionPlan, in sessionStartInput) error {
	job, shown := plan.job, in.Code
	if job == nil || shown == "" { // An older page does not say what it showed.
		return nil
	}
	if plan.agent != in.Launch.AgentID { // A project says itself where it is, whatever the post names.
		return &projectRefusal{http.StatusConflict, "other_code", "", "The project is now on " + plan.host + ": press Start again if that is right.", ""}
	}
	gets := job.owner + "/" + job.repo
	if job.copy {
		gets = job.like.Dir
	} else if owner, repo, ok := terminalproto.ParseGitHubRepo(shown); ok {
		shown = owner + "/" + repo
	}
	if gets == shown || !job.copy && strings.EqualFold(gets, shown) {
		return nil
	}
	return &projectRefusal{http.StatusConflict, "other_code", "", "The code is now " + gets + ": press Start again if that is right.", ""}
}

// hasItsCode reports whether p, a project that reet made for a start's clone or copy, is still where that code is. An edit
// that moves a project clears both of these, for good. An empty VM's project never had one, and no agent, so no yes, either.
func hasItsCode(p store.FolderProject) bool { return p.Origin != "" || p.CopiedFrom != "" }

// createUnanswered reports whether what became of launch, which has just failed, is not known: its create is on record,
// and its machine has not said that no agent runs for it. That is more than the errors terminalbroker.Unheard knows:
// a machine may also answer that it cannot say, or be out of reach when it is asked again.
func (s *server) createUnanswered(uid int64, launch *terminalLaunch) bool {
	open, err := s.st.TerminalCreateOpenFor(uid, launch.AgentID, launch.RequestID)
	return open || err != nil
}

// unlistRefused takes the session of uid's create request from the listing, if its machine refused that create: nothing
// ran, and the failed start says why, or the create that was sent after it. A create that failed as not_found was not
// refused: its session was found to be gone, and one that is only lost can come back with its machine.
func (s *server) unlistRefused(uid int64, agent, request string) {
	op, err := s.st.TerminalOperationFor(uid, agent, "create", request)
	if errors.Is(err, store.ErrRemoteNotFound) || err == nil && (op.State != "failed" || op.Code == terminalproto.NotFound) {
		return
	}
	if err == nil {
		err = s.st.ArchiveTerminalFor(uid, op.SessionID)
	}
	if err != nil {
		log.Printf("session starts: could not remove the refused create %s from history: %v", request, err)
		return
	}
	s.terminals.CloseChat(uid, op.SessionID)
}

// takeOver has the new start under key take the place of the one it tries again, old, whose images become its own: from
// here on there is only the new one. It is held, and nothing can refuse it any more.
func (r *sessionStarts) takeOver(old, key string) {
	r.images.move(old, key)
	r.mu.Lock()
	defer r.unlock()
	delete(r.starts, old)
	if h := r.starts[key]; h == nil || !h.keepsImages() {
		r.done = append(r.done, key) // It was stopped before they came to it.
	}
}

// dismissStart lets go of uid's start id, once it has ended. One that is not held has gone already. Whoever but the
// browser asked for it can still read how it ended, for as long as after any other end.
func (s *server) dismissStart(uid int64, id string) error {
	r, key := &s.sessionStarts, startKey(uid, id)
	r.mu.Lock()
	defer r.unlock()
	h := r.starts[key]
	switch {
	case h == nil:
	case startRunning(h.phase):
		return &projectRefusal{http.StatusConflict, "start_running", "", "This start is still running. Stop it first.", ""}
	case h.in.By == "browser":
		r.letGo(key)
	default:
		h.dismissed = true
	}
	return nil
}
