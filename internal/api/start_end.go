package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What a person decides about a start before its session has begun. They stop it, and the microVM made for it goes; or
// they answer what it asks, when it cannot start in its VM as they chose.

// startWasStopped is why a stopped start's VM was destroyed, in the record of it.
const startWasStopped = "its start was stopped"

// startPauseWait is how long a start waits for an answer.
var startPauseWait = 2 * time.Hour

// accountStopWait is how long deleting or disabling an account waits for the microVMs of its starts to go.
var accountStopWait = 15 * time.Second

// What a start asks about.
const (
	pauseSkills = "skills" // its VM had none of the library's
	pauseYOLO   = "yolo"   // its VM, or its project or the account by now, does not take it
)

// startPause is what a paused start asks its person, and until when.
type startPause struct {
	Kind     string        `json:"kind"`
	Sentence string        `json:"sentence"`
	Until    int64         `json:"until"` // Unix ms
	over     chan struct{} // closed by update when the start is no longer paused, whatever ended that
}

var (
	errStartNotHeld = &projectRefusal{http.StatusNotFound, "start_not_held", "", sentenceStartNotHeld, ""}
	errStartEnded   = &projectRefusal{http.StatusConflict, "start_ended", "", "This start has already ended.", ""}
)

// beginLaunch says that the session of the start under key is asked for now, and false when it must not be, because the
// start was stopped or has failed. A stop and this are decided under one lock: once it is true, a stop is too late.
func (r *sessionStarts) beginLaunch(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	// One no longer held was stopped too: a start is let go of only once it has ended.
	h := r.starts[key]
	if h == nil || h.phase != startStarting {
		return false
	}
	h.launched = true
	if h.plan.launch.Structured {
		h.reachLastStep(false) // Its machine names no stages of a chat, which is asked for once all before it is there.
	}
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
	temporary, removed := false, false
	switch h, _ := s.sessionStarts.get(key); {
	case h.project != "": // The clone is done, and may be let go of while the start waits for an answer.
		p, err := s.st.FolderProjectFor(uid, h.project)
		temporary, removed = p.Temporary, errors.Is(err, store.ErrFolderProjectNotFound)
	case h.clone != "":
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
			if job != nil && !removed {
				what := " finishes on "
				if h.project != "" {
					what = " stays on "
				}
				h.failure.Sentence = "The clone of " + job.owner + "/" + job.repo + what + h.plan.host + "."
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
		return startView{}, errStartEnded
	case h.launched:
		return startView{}, &projectRefusal{http.StatusConflict, "start_too_late", "", "The session is already starting, so it is too late to stop it here. End it once it is open.", ""}
	}
	if h.clone != "" {
		s.clones.stop(h.clone)
	}
	return s.startViewOf(uid, &h, false), nil
}

// stopStarts stops every start of uid's that can be stopped, and waits, up to wait, until the microVMs made for them are
// gone: once the account is gone or disabled, nothing can be asked of the machines that they are on.
func (s *server) stopStarts(uid int64, wait time.Duration) {
	stopping := func(h heldStart) bool { return h.phase == startStopping }
	for _, h := range s.sessionStarts.listed(uid, "") {
		_, _ = s.stopStart(uid, h.in.RequestID)
	}
	for deadline := time.Now().Add(wait); time.Now().Before(deadline) && slices.ContainsFunc(s.sessionStarts.listed(uid, ""), stopping); {
		time.Sleep(vmLookEvery)
	}
}

// askFirst settles, before the agent of launch is started in its VM, what its person did not choose: whether it goes on
// with no skills, when unskilled is true, and then without YOLO, when it cannot have that. What the VM refuses in any
// case, such as an agent that it does not have, fails the start instead of a question, as no answer would help. A start
// that may not go on is no longer starting afterwards.
func (s *server) askFirst(ctx context.Context, uid int64, key string, launch *terminalLaunch, unskilled bool) {
	fail := func(why createFailure) { s.sessionStarts.failBeforeLaunch(key, unskilled, why) }
	caps, err := s.st.RemoteCapabilitiesFor(uid, launch.AgentID)
	if err == nil && !slices.Contains(caps.Capabilities.Tools, launch.Tool) {
		fail(createFailure{Code: "tool_not_installed", Field: "tool",
			Sentence: "The microVM is ready, but it has no " + terminalproto.ToolName(launch.Tool) + "."})
		return
	}
	// refusal is what the create would be refused for now, with YOLO or without.
	refusal := func(yolo bool) error {
		in := *launch
		in.Yolo = yolo
		create, err := s.resolveLaunch(uid, in)
		if err != nil {
			return err
		}
		return s.terminals.CheckCreate(uid, in.AgentID, in.RequestID, create)
	}
	ask := func(kind, sentence string) (goesOn bool) {
		if err := refusal(false); err != nil {
			fail(s.startFailureOf(err, uid, launch))
			return false
		}
		return s.pauseStart(ctx, uid, key, kind, sentence)
	}
	if unskilled {
		if !ask(pauseSkills, "Its skills had not arrived.") {
			return
		}
	}
	if !launch.Yolo {
		return
	}
	// Whatever else is wrong, the create itself says.
	err = refusal(true)
	var project *terminalbroker.ProjectNoYoloError
	if errors.As(err, &project) && !project.Unread || errors.Is(err, terminalbroker.ErrYoloNotAllowed) || errors.Is(err, terminalbroker.ErrYoloRefused) {
		if ask(pauseYOLO, s.createFailureOf(err, uid, launch.AgentID, launch.Tool).Sentence) {
			launch.Yolo = false
		}
	}
}

// failBeforeLaunch fails the start under key at its last step, whose session has not been asked for, unless a stop came
// first.
func (r *sessionStarts) failBeforeLaunch(key string, unskilled bool, why createFailure) {
	r.update(key, func(h *heldStart) {
		if h.phase != startStarting {
			return
		}
		h.reachLastStep(unskilled)
		h.phase, h.failure = startFailed, why
	})
}

// reachLastStep notes that all the last step needs is there, without skills when unskilled is true. That is so since
// the newest of it came: the time since then was spent looking, and is not the code's or the skills'.
func (h *heldStart) reachLastStep(unskilled bool) {
	at := time.Now()
	if n := len(h.marks); n > 0 {
		at = h.marks[n-1].At
	}
	if unskilled {
		h.marks = append(h.marks, stageMark{"noskills", at})
	}
	h.marks = append(h.marks, stageMark{"ready", at})
}

// pauseStart has uid's start under key ask its person about kind, and waits until something ends that: an answer, a stop,
// the time running out or the server closing. It reports whether the start goes on, which only an answer has it do.
func (s *server) pauseStart(ctx context.Context, uid int64, key, kind, sentence string) bool {
	now := time.Now()
	pause := startPause{Kind: kind, Sentence: sentence, Until: now.Add(startPauseWait).UnixMilli(), over: make(chan struct{})}
	paused := false
	s.sessionStarts.update(key, func(h *heldStart) {
		if h.phase != startStarting {
			return // A stop came first.
		}
		paused = true
		if kind == pauseYOLO {
			h.reachLastStep(false) // It needs nothing more but this.
		}
		h.phase, h.pause = startPaused, &pause
	})
	if !paused {
		return false
	}
	s.tellOfStart(uid, key)
	var why createFailure
	select {
	case <-pause.over:
	case <-time.After(startPauseWait):
		why = createFailure{Code: "pause_expired", Sentence: "Nobody answered within two hours, so nothing was started."}
	case <-ctx.Done():
		why = createFailure{Sentence: sentenceShuttingDown}
	}
	answered := false
	s.sessionStarts.update(key, func(h *heldStart) {
		if h.phase == startPaused { // Neither an answer nor a stop came before this.
			h.phase, h.failure = startFailed, why
		}
		answered = h.phase == startStarting
	})
	return answered
}

// answerStart has uid's start id go on without what it asks about, and answers it as it is then. pause is what the
// person was asked: an answer that comes twice, or from a second tab, is no answer to the next question.
func (s *server) answerStart(uid int64, id, pause string) (startView, error) {
	key, answered := startKey(uid, id), false
	arrived := false // its skills, since it was asked about them
	if h, _ := s.sessionStarts.get(key); pause == pauseSkills {
		arrived, _ = s.st.SkillReportedFor(uid, h.agent())
	}
	s.sessionStarts.update(key, func(h *heldStart) {
		if h.pause == nil || h.pause.Kind != pause {
			return
		}
		answered, h.phase = true, startStarting
		switch pause {
		case pauseSkills:
			now := time.Now()
			if !arrived {
				h.marks = append(h.marks, stageMark{"noskills", now})
			}
			h.marks = append(h.marks, stageMark{"ready", now})
		case pauseYOLO:
			h.plan.launch.Yolo = false
		}
	})
	h, held := s.sessionStarts.get(key)
	switch {
	case !held:
		return startView{}, errStartNotHeld
	case !answered:
		return startView{}, &projectRefusal{http.StatusConflict, "pause_over", "", "That question has been answered or is no longer asked.", ""}
	}
	return s.startViewOf(uid, &h, false), nil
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
		_, uncounted := s.st.GafferOutcomesFor(uid)
		hosted := slices.ContainsFunc(agents, func(a store.SyncAgent) bool { return a.ID == host.ID })
		recorded := slices.ContainsFunc(agents, func(a store.SyncAgent) bool {
			return a.GoneAt == 0 && (a.ID == id || id == "" && a.ParentID == host.ID && strings.HasPrefix(a.Host, name+"."))
		})
		because := ""
		switch {
		case !claimed || err != nil || unread != nil || unlisted != nil || own != "" && uncounted != nil || !hosted || id == "" && recorded:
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
