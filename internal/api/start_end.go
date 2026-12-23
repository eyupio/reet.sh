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
	s.sessionStarts.update(key, func(h *heldStart) {
		job := h.plan.job
		switch {
		case h.launched || h.phase == startStopping:
		case job != nil && job.vm:
			h.phase = startStopping
		default:
			h.phase = startStopped
			if job != nil {
				h.failure.Sentence = "The clone of " + job.owner + "/" + job.repo + " finishes on " + h.plan.host + ". reet removes it once it has been unused for a while."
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

// endStartVM removes the VM the stopped start h made, once its code is in it, unless somebody uses it. It returns the
// sentence that says why the VM is still there, or nothing.
func (s *server) endStartVM(uid int64, h *heldStart) string {
	// Before anything is looked at: a session that begins now is refused, and one that began before is seen.
	defer endingVM(h.vm.AgentID)()
	ever, err := s.st.TerminalSessionEverOn(uid, h.vm.AgentID)
	agents, unread := s.st.SyncAgentsWithVMsFor(uid)
	vm, host, there := vmAndHost(agents, h.vm.AgentID)
	hosted := slices.ContainsFunc(agents, func(a store.SyncAgent) bool { return a.ID == h.plan.job.host })
	name, _, _ := strings.Cut(h.vm.Host, ".")
	stays := name + " stays on " + h.plan.host + ", because "
	switch {
	case err != nil || unread != nil || !hosted:
		// It may be in use, or its host was removed from reet, and its record with it: it is named and not touched.
		return sentenceVMLeft(name, h.plan.host)
	case !there: // Its host destroyed it meanwhile, and its name may be another VM's by now.
		return ""
	case ever:
		return stays + "a session was started in it."
	case s.sessionStarts.holdsVM(uid, vm.ID, startKey(uid, h.in.RequestID)):
		return stays + "another start is using it."
	}
	return s.vmLeft(uid, vm.ID, name, host, startWasStopped)
}
