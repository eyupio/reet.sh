package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
)

// How a start ends before its session has begun: a person stops it, and the microVM made for it goes.

// startWasStopped is why a stopped start's VM was destroyed, in the record of it.
const startWasStopped = "its start was stopped"

var errStartNotHeld = &projectRefusal{http.StatusNotFound, "start_not_held", "", sentenceStartNotHeld, ""}

// beginLaunch says that the session of the start under key is asked for now, and false when it must not be, because the
// start was stopped. A stop and this are decided under one lock: once it is true, a stop is too late.
func (r *sessionStarts) beginLaunch(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	// One no longer held was stopped too: a start is let go of only once it has ended.
	h := r.starts[key]
	if h == nil || h.phase != startStarting {
		return false
	}
	h.launched = true
	return true
}

// holdsVM reports whether a start of uid's that has still to end made the VM agent or starts in it; except is the key
// of the start that asks, which does not count. A VM whose clone has not ended is on no start yet, and no other start
// can name it.
func (r *sessionStarts) holdsVM(uid int64, agent, except string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, h := range r.starts {
		if key != except && strings.HasPrefix(key, startKey(uid, "")) && startRunning(h.phase) &&
			(h.plan.agent == agent || h.vm != nil && h.vm.AgentID == agent) {
			return true
		}
	}
	return false
}

// stopStart stops uid's start id, at any step before its session is asked for, and answers it as it is then. One that
// makes a VM is stopping until its runner has seen to that VM. Any other has nothing to undo and is stopped at once:
// a clone on the machine finishes, and a VM that wakes is the person's own.
func (s *server) stopStart(uid int64, id string) (startView, error) {
	key := startKey(uid, id)
	// A start on the machine may have joined a clone that somebody asked for as an ordinary project, which stays.
	temporary := false
	if h, _ := s.sessionStarts.get(key); h.clone != "" {
		job, _ := s.clones.lookup(uid, h.clone)
		temporary = job.temporary
	}
	s.sessionStarts.update(key, func(h *heldStart) {
		job := h.plan.job
		switch {
		case h.launched || h.phase == startStopping:
		case job != nil && job.vm:
			h.phase = startStopping
		default:
			h.phase = startStopped
			if job != nil {
				h.failure.Sentence = "The clone of " + job.owner + "/" + job.repo + " finishes on " + h.plan.host + "."
				if temporary {
					h.failure.Sentence += " reet removes it once it has been unused for a while."
				}
			}
		}
	})
	h, held := s.sessionStarts.get(key)
	switch {
	case !held:
		return startView{}, errStartNotHeld
	case h.phase == startStarted || h.phase == startFailed:
		return startView{}, &projectRefusal{http.StatusConflict, "start_ended", "", "This start has already ended.", ""}
	case h.launched:
		return startView{}, &projectRefusal{http.StatusConflict, "start_too_late", "", "The session is already starting, so it is too late to stop it here. End it once it is open.", ""}
	}
	if h.clone != "" {
		s.clones.stop(h.clone)
	}
	return s.startViewOf(&h, false), nil
}

// endStartVM is endStoppedVM for the stopped start h once its code is in its VM.
func (s *server) endStartVM(uid int64, h *heldStart) string {
	name, _, _ := strings.Cut(h.vm.Host, ".")
	return s.endStoppedVM(uid, h.vm.AgentID, name, store.SyncAgent{ID: h.plan.job.host, Host: h.plan.host}, h.project, startKey(uid, h.in.RequestID))
}

// endStoppedVM removes the VM id, called name on host, that a stopped start made, unless somebody uses it or did. id is
// empty when no record of it was found once it was made. own is the start's project in it and start its key, each empty
// while the VM has no code yet. It returns the sentence that says why the VM is still there, or nothing.
func (s *server) endStoppedVM(uid int64, id, name string, host store.SyncAgent, own, start string) string {
	// Before anything is looked at: from here no session begins in it and its project cannot be kept, and what came
	// before is seen.
	defer endingVM(id)()
	claimed := own == "" || claimTemporary(uid, store.FolderProject{ID: own, Host: id})
	if own != "" && claimed {
		defer releaseTemporary(uid, own)
	}
	return s.vmLeft(uid, id, name, host, startWasStopped, func() (settled bool, sentence string) {
		ever, err := s.st.TerminalSessionEverOn(uid, id)
		agents, unread := s.st.SyncAgentsWithVMsFor(uid)
		projects, unlisted := s.st.ListFolderProjectsFor(uid)
		hosted := slices.ContainsFunc(agents, func(a store.SyncAgent) bool { return a.ID == host.ID })
		recorded := slices.ContainsFunc(agents, func(a store.SyncAgent) bool {
			return a.GoneAt == 0 && (a.ID == id || id == "" && a.ParentID == host.ID && strings.HasPrefix(a.Host, name+"."))
		})
		because := ""
		switch {
		case !claimed || err != nil || unread != nil || unlisted != nil || !hosted || id == "" && recorded:
			// It may be in use, its project is being removed already, its host was removed from reet, and its record with
			// it, or its record was not read when it was made: it is named and not touched.
			return true, sentenceVMLeft(name, host.Host)
		case id == "":
			return false, "" // It never enrolled, so nobody can have used it.
		case !recorded:
			return true, "" // Its host destroyed it meanwhile, and its name may be another VM's by now.
		case ever:
			because = "a session was started in it"
		case s.sessionStarts.holdsVM(uid, id, start):
			because = "another start is using it"
		// No session is in it, so what else uses the start's project is a Factory outcome.
		case slices.ContainsFunc(projects, func(p store.FolderProject) bool { return p.ID == own && s.temporaryInUse(uid, p) }):
			because = "a Factory outcome is using it"
		case slices.ContainsFunc(projects, func(p store.FolderProject) bool { return p.Host == id && (p.ID != own || !p.Temporary) }):
			because = "you added or kept a project in it"
		default:
			return false, ""
		}
		_ = s.st.VMMade(uid, host.ID, name) // It is the person's now: the look after a restart must not end it.
		return true, name + " stays on " + host.Host + ", because " + because + "."
	})
}
