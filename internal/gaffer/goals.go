package gaffer

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type GoalPins struct {
	ProviderID       string `json:"providerId"`
	ProviderRevision int64  `json:"providerRevision"`
	Model            string `json:"model"`
	ContextRevision  int64  `json:"contextRevision"`
	WorkerRevision   int64  `json:"workerRevision"`
}
type GoalInput struct {
	GoalPins
	Revision   int64  `json:"revision"`
	Text       string `json:"text"`
	MaxReviews int    `json:"maxReviews"`
	Hours      int    `json:"hours"`
}
type GoalView struct {
	Goal                   *store.GafferGoal `json:"goal"`
	Pins                   GoalPins          `json:"pins"`
	Allowed                bool              `json:"allowed"`
	Reason                 string            `json:"reason,omitempty"`
	SetupAllowed           bool              `json:"setupAllowed"`
	ProviderName           string            `json:"providerName"`
	RequiresProviderAccess bool              `json:"requiresProviderAccess"`
	ConversationRevision   int64             `json:"conversationRevision"`
}

func (s *Service) Goal(uid int64, cid string) (GoalView, error) {
	c, err := s.conversation(uid, cid)
	if err != nil {
		return GoalView{}, err
	}
	v := GoalView{ConversationRevision: c.Revision}
	if c.SessionID == "" {
		v.Reason = "Open a structured session to ask Gaffer to look after it."
		return v, nil
	}
	w, err := s.WorkerSettings(uid, "gaffer", cid, c.SessionID)
	if err != nil {
		return v, err
	}
	sharing, err := s.ContextSettings(uid, "gaffer", cid, c.SessionID)
	if err != nil {
		return v, err
	}
	v.Pins = GoalPins{ProviderID: w.ProviderID, ProviderRevision: w.ProviderRevision, Model: w.Model, ContextRevision: sharing.Grant.Revision, WorkerRevision: w.Grant.Revision}
	provider, providerErr := s.store.GafferProviderFor(uid, c.ProviderID)
	row, rowErr := s.store.TerminalSessionFor(uid, c.SessionID)
	principal, principalErr := s.chatPrincipal(uid)
	if providerErr == nil && rowErr == nil && principalErr == nil {
		caps, capsErr := s.store.RemoteCapabilitiesFor(uid, row.AgentID)
		_, available := caps.Capabilities.ChatAgent(row.Tool)
		v.ProviderName = provider.Name
		v.RequiresProviderAccess = !provider.AllowSessions || !provider.AllowCode
		v.SetupAllowed = s.Available() && s.worker != nil && (s.workerEnabled == nil || s.workerEnabled()) && provider.Enabled && (!provider.LocalOnly || principal.CanUseLocal) && row.State == terminalproto.Running && available && capsErr == nil && caps.Capabilities.ACPLiveControls
	}
	v.Allowed = w.Allowed && w.Grant.Enabled && !w.NeedsReview && !sharing.NeedsReview && sharing.Grant.History && sharing.Grant.Text && sharing.Allowed.Contains(sharing.Grant.ContextFlags)
	if !v.Allowed {
		v.Reason = "Review Worker messages and Context sharing for this session. Follow-up needs session event history and message text, under the chosen provider's permissions."
	}
	g, err := s.store.GafferGoalFor(uid, cid)
	if err == nil {
		v.Goal = &g
	} else if !errors.Is(err, store.ErrNotFound) {
		return v, err
	}
	return v, nil
}

type GoalSetupInput struct {
	GoalInput
	ConversationRevision int64  `json:"conversationRevision"`
	Confirmed            bool   `json:"confirmed"`
	Action               string `json:"action"`
}

// newGoal is a goal set going on the pins the person reviewed. The store gives it
// its session and its revision.
func newGoal(cid string, pins GoalPins, in GoalInput) (store.GafferGoal, error) {
	id, err := newChatID()
	return store.GafferGoal{ID: id, ConversationID: cid, Text: in.Text, ProviderID: pins.ProviderID, ProviderRevision: pins.ProviderRevision, Model: pins.Model, ContextRevision: pins.ContextRevision, WorkerRevision: pins.WorkerRevision, MaxReviews: in.MaxReviews, ExpiresAt: time.Now().Add(time.Duration(in.Hours) * time.Hour).UnixMilli(), LastSeq: -1}, err
}

func (s *Service) SetupGoal(uid int64, cid string, in GoalSetupInput) (GoalView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.goalRecoveryErr != nil {
		return GoalView{}, ErrUnavailable
	}
	v, err := s.Goal(uid, cid)
	if err != nil {
		return v, err
	}
	if !in.Confirmed || !v.SetupAllowed {
		return v, invalid("goal", "Review the session, model, shared information and follow-up limits before continuing.")
	}
	if in.GoalPins != v.Pins || in.ConversationRevision != v.ConversationRevision {
		return v, store.ErrGafferConflict
	}
	if in.Action != "start" && in.Action != "resume" {
		return v, invalid("goal", "Choose start or resume for this session.")
	}
	if in.Action == "start" && (in.Hours < 1 || in.Hours > 168) {
		return v, invalid("goal", "Choose between 1 and 168 hours of follow-up.")
	}
	g, err := newGoal(cid, v.Pins, in.GoalInput)
	if err != nil {
		return v, err
	}
	halted := false
	if v.Goal != nil {
		halted, _ = s.store.GafferWorkerHalted(uid, v.Goal.SessionID)
	}
	if _, err = s.store.SetupGafferGoal(uid, in.ConversationRevision, in.Revision, g, in.Action == "resume", halted || s.pipelineStage(uid, cid)); err != nil {
		return v, err
	}
	for _, job := range s.chatJobs {
		if job.uid == uid && (job.conversation == cid || v.RequiresProviderAccess && job.provider == g.ProviderID) {
			job.cancel(errGafferPolicy)
		}
	}
	s.wakeGoals()
	return s.Goal(uid, cid)
}
func (s *Service) SaveGoal(uid int64, cid string, in GoalInput) (GoalView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.goalRecoveryErr != nil {
		return GoalView{}, ErrUnavailable
	}
	v, err := s.Goal(uid, cid)
	if err != nil {
		return v, err
	}
	if !v.Allowed || in.GoalPins != v.Pins {
		return v, invalid("goal", "Review the current model, sharing and worker permission before starting follow-up.")
	}
	if in.Hours < 1 || in.Hours > 168 {
		return v, invalid("goal", "Choose between 1 and 168 hours of follow-up.")
	}
	g, err := newGoal(cid, v.Pins, in)
	if err != nil {
		return v, err
	}
	if _, err = s.store.SaveGafferGoal(uid, in.Revision, g); err != nil {
		return v, err
	}
	if job := s.chatJobs[cid]; job != nil && job.goalID != "" {
		job.cancel(errGafferPolicy)
	}
	s.wakeGoals()
	return s.Goal(uid, cid)
}
func (s *Service) ControlGoal(uid int64, cid string, revision int64, action string, pins GoalPins, confirmed bool) (GoalView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return GoalView{}, ErrUnavailable
	}
	v, err := s.Goal(uid, cid)
	if err != nil {
		return v, err
	}
	c, err := s.conversation(uid, cid)
	if err != nil {
		return v, err
	}
	bind := store.GafferGoal{SessionID: c.SessionID}
	if action == "resume" {
		if !confirmed || !v.Allowed || pins != v.Pins {
			return v, invalid("goal", "Review the working conversation and current permissions before resuming.")
		}
		seq, err := s.store.GafferWorkerProgress(uid, c.SessionID)
		if err != nil {
			return v, err
		}
		bind.ProviderID = pins.ProviderID
		bind.ProviderRevision = pins.ProviderRevision
		bind.Model = pins.Model
		bind.WorkerRevision = pins.WorkerRevision
		bind.ContextRevision = pins.ContextRevision
		bind.LastSeq = seq
		halted, _ := s.store.GafferWorkerHalted(uid, c.SessionID)
		if seq > 0 && (halted || s.pipelineStage(uid, cid)) {
			// A goal resumed after the working model stopped is resumed to set
			// it going again, so Gaffer reviews where it stopped.
			// A pipeline stage is resumed to carry the pipeline on: Gaffer
			// reviews the work already there, which may be the finished stage,
			// and does not wait for progress an idle agent will never make.
			bind.LastSeq = seq - 1
		}
	}
	if _, err = s.store.ControlGafferGoal(uid, cid, revision, action, bind); err != nil {
		return v, err
	}
	if job := s.chatJobs[cid]; job != nil && job.goalID != "" {
		job.cancel(errGafferPolicy)
	}
	s.wakeGoals()
	return s.Goal(uid, cid)
}

// workerSettle is how long after a worker's change Gaffer looks. A message queued
// for the worker is sent a second after its turn ends, so a look any sooner
// would review a pause between two turns. A variable so tests can shorten it.
var workerSettle = 2 * time.Second

// WorkerChanged is told that a working chat's state changed, and what it is
// now: a turn began or ended, or an approval or question was asked or answered.
// The goals following that session are looked at after workerSettle. Without it
// a goal waits out the look it last chose (15 seconds) and then the next
// supervisor tick. A turn that is over gives an active goal something to do; a
// turn that began, or a wait that ended, matters only to a goal held for the
// person's answer. A YOLO agent asks and answers an approval for every tool it
// uses, so waking active goals on those would look at the worker each time.
func (s *Service) WorkerChanged(uid int64, session, state string) {
	over := state != "working" && state != "waiting" && state != "starting" && state != "background"
	if n, err := s.store.QuickenGafferGoals(uid, session, time.Now().Add(workerSettle).UnixMilli(), over); err == nil && n > 0 {
		time.AfterFunc(workerSettle, s.wakeGoals)
	}
}
func (s *Service) wakeGoals() {
	if s.goalWake != nil {
		select {
		case s.goalWake <- struct{}{}:
		default:
		}
	}
}

// Startup happens after the broker is installed, before requests are accepted.
// No provider call is ever replayed; incomplete reviews require reconciliation.
func (s *Service) StartGoalSupervisor() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.goalCancel != nil {
		return
	}
	s.goalRecoveryErr = s.store.RecoverGafferGoals()
	if s.goalRecoveryErr != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.goalCancel = cancel
	s.goalWake = make(chan struct{}, 1)
	s.startOutcomeSupervisor(ctx)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			s.reviewDueGoals(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-s.goalWake:
			}
		}
	}()
}
func (s *Service) reviewDueGoals(ctx context.Context) {
	// A fenced controller reviews no goal and sends nothing for one. The goals
	// stay due, and are reviewed once the fence is lifted.
	if s.store.Fenced() {
		return
	}
	goals, err := s.store.DueGafferGoals(time.Now().UnixMilli())
	if err != nil {
		return
	}
	candidates := make(chan store.GafferGoal, len(goals))
	for _, g := range goals {
		candidates <- g
	}
	close(candidates)
	var done sync.WaitGroup
	for i := 0; i < 4; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			for g := range candidates {
				if ctx.Err() != nil {
					return
				}
				s.reviewGoal(ctx, g)
			}
		}()
	}
	done.Wait()
}

// goalNoStepNote is what a goal says when Gaffer's review ended without
// instructing the working model, asking the person anything or handing over.
const goalNoStepNote = "Gaffer reviewed this and chose no next step, so it has stopped here. Nothing is being asked of you in particular: tell the agent what to do next, resume the goal to have Gaffer look again, or move the work on if it is done."

// goalRefusedNote is what it says when the provider declined to answer that review.
const goalRefusedNote = providerRefused + ", so Gaffer chose no next step and has stopped here. Tell the agent what to do next, resume the goal to have Gaffer look again, or choose another model in Gaffer settings."

const (
	// goalAccessNote is a goal whose session, provider or grants are no longer the ones it was set on.
	goalAccessNote    = "Session access, provider or sharing permission changed. Review before resuming."
	workerWaitingNote = "The working model needs your input or approval. Gaffer cannot answer for you, and carries on once you have."
	heldGoalRecheck   = 15 * time.Second
	// workerUnwatchedNote is a goal whose working model's held work reet stopped waiting for.
	workerUnwatchedNote = "reet stopped waiting for work the working model's turn left running, and it may still be running. Read the end of its session, then resume the goal or move the work on."
	// workerBackgroundNote is a goal waiting for work the working model's ended turn left running.
	workerBackgroundNote = "The working model's turn ended, but work it started is still running. Gaffer waits for it to finish before reviewing."
)

// How long a goal may look active while nothing can happen without the
// person. Variables so tests can shorten them.
var (
	// instructionDeliveryWait is how long Gaffer's instruction may sit
	// undelivered while the working model is not busy.
	instructionDeliveryWait = 10 * time.Minute
	// idleWorkerWait is how long the working model may sit idle after Gaffer's
	// last review, with nothing queued for it, before the goal needs the person.
	idleWorkerWait = 30 * time.Minute
)

// workerControls asks the working model's chat what it is doing. ok is false
// when it could not be asked.
func (s *Service) workerControls(ctx context.Context, g store.GafferGoal) (terminalproto.ACPControls, bool) {
	if s.worker == nil || s.workerEnabled != nil && !s.workerEnabled() {
		return terminalproto.ACPControls{}, false
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := s.worker.ChatControl(probe, g.OwnerID, g.SessionID, terminalproto.ACPControl{Action: "get"})
	return status.Controls, err == nil
}

// requestEnded tells a review of a stopped turn that its request for approval
// was not granted. The history it reads shows only a call that failed, which
// it otherwise takes for a fault in the call or the environment.
func (s *Service) requestEnded(g store.GafferGoal) string {
	if halted, err := s.store.GafferWorkerHalted(g.OwnerID, g.SessionID); err != nil || !halted {
		return ""
	}
	how, err := s.store.GafferWorkerRequestEnd(g.OwnerID, g.SessionID)
	if err != nil || how == "" {
		return ""
	}
	why := "its request for approval was closed before anyone answered it"
	if how == "declined" {
		why = "I declined its request for approval"
	}
	return "\n\nThe working model's last turn stopped because " + why + ". The call it asked about never ran, so a failed call there says nothing about the call or the environment."
}

// minutes is a wait in words for a goal's note.
func minutes(d time.Duration) string {
	n := int(d.Round(time.Minute) / time.Minute)
	if n <= 1 {
		return "a minute"
	}
	return strconv.Itoa(n) + " minutes"
}

// reviewHeldGoal looks again at a goal that needs the person only because the
// working model was waiting for them. No model request is made. Once the wait
// is over the goal is active again and reviewed like any other; anything else
// that has gone wrong meanwhile leaves it needing the person.
func (s *Service) reviewHeldGoal(ctx context.Context, g store.GafferGoal) {
	hold := func(note string) {
		if ctx.Err() == nil {
			_ = s.store.HoldGafferGoalForWorker(g, note, time.Now().Add(heldGoalRecheck).UnixMilli())
		}
	}
	// The hold ends without the goal carrying on: it now simply needs the person.
	end := func(note string) {
		if s.store.EndGafferGoalHold(g, note) == nil {
			s.auditGoal(g, "gaffer-goal-needs-you", note)
		}
	}
	if g.ExpiresAt <= time.Now().UnixMilli() {
		end("The follow-up time limit was reached while the working model waited for you. Review or start a new budget.")
		return
	}
	// Access is checked as for any goal on the first review after the release.
	row, err := s.store.TerminalSessionFor(g.OwnerID, g.SessionID)
	if err != nil || row.State != terminalproto.Running {
		end("The working session has ended or is unavailable. Review its outcome before choosing further work.")
		return
	}
	controls, ok := s.workerControls(ctx, g)
	if ctx.Err() != nil {
		return
	}
	if !ok || controls.Waiting {
		hold(g.Note)
		return
	}
	// The wait can end without the person having let it carry on: a request
	// nobody answers expires, or they decline it, and the agent's turn stops with
	// it. Nothing carries on by itself from there.
	if halted, _, err := s.store.GafferWorkerHaltedAt(g.OwnerID, g.SessionID); err == nil && halted {
		why := "The working model’s request was closed before you answered it, and its turn stopped."
		if declined, err := s.store.GafferWorkerDeclined(g.OwnerID, g.SessionID); err == nil && declined {
			why = "You declined the working model’s request, so its turn stopped."
		}
		end(why + " Read what it asked in its session, then resume the goal: Gaffer reviews where it stopped and can set it going again.")
		return
	}
	if err = s.store.ReleaseGafferGoalHold(g, "The working model is no longer waiting for you. Gaffer is following again."); err != nil {
		// No room among the active goals yet, or the goal changed: look again later.
		hold(g.Note)
		return
	}
	s.auditGoal(g, "gaffer-goal-released", "The working model is no longer waiting for the person. Gaffer is following again.")
	s.wakeGoals()
}

// reviewStoppedGoal looks again at a goal that needs the person for a reason
// the working session may itself have moved past. Gaffer keeps watching the
// session rather than leaving the goal stopped until the person resumes it:
// if the session has made progress since the stop (or is working now), what
// stopped the goal no longer holds and Gaffer follows again. No model request
// is made here. A review that failed is the person's to retry, and nothing
// else about the goal changes.
func (s *Service) reviewStoppedGoal(ctx context.Context, g store.GafferGoal) {
	lookAgain := func() {
		if ctx.Err() == nil {
			_ = s.store.DeferGafferGoal(g, time.Now().Add(heldGoalRecheck).UnixMilli())
		}
	}
	if g.WaitingOnWorker {
		s.reviewHeldGoal(ctx, g)
		return
	}
	if g.ReviewFailed {
		if ctx.Err() == nil {
			_ = s.store.DeferGafferGoal(g, time.Now().Add(5*time.Minute).UnixMilli())
		}
		return
	}
	row, err := s.store.TerminalSessionFor(g.OwnerID, g.SessionID)
	if err != nil || row.State != terminalproto.Running {
		if ctx.Err() == nil {
			_ = s.store.DeferGafferGoal(g, time.Now().Add(5*time.Minute).UnixMilli())
		}
		return
	}
	status, err := s.store.GafferWorkerStatusFor(g.OwnerID, g.SessionID)
	if err != nil || status.UsageLimited() {
		// The failure itself can be newer than the last review. Wait for a
		// new turn before treating any of that history as recovery.
		lookAgain()
		return
	}
	seq, err := s.store.GafferWorkerProgress(g.OwnerID, g.SessionID)
	if err != nil {
		lookAgain()
		return
	}
	// A stop for access that holds again was a passing fault (the store, or a session between its chat and
	// its terminal as its machine reconnected): anything the person changed moves a revision the goal is
	// pinned to, and the release refuses it.
	note := "The working session has moved on since Gaffer stopped for you. Gaffer is following again."
	// The agent's own stop is not progress once the goal has told the person of it: following again would only
	// stop the goal once more, and lose the reason it gave.
	moved := seq > g.LastSeq && !(status.Halted() && status.At <= g.UpdatedAt)
	if g.Note == goalAccessNote {
		moved, note = true, "Gaffer can reach the session again, with nothing you allowed changed. Gaffer is following again."
	}
	if !moved {
		// A turn that is running may not have retained an event since the stop
		// yet. Its own report of working is enough, as long as it is newer than
		// the review that stopped the goal.
		moved = row.ChatStatus == "working" && row.ActivityAt > g.LastReviewedAt
	}
	if !moved {
		lookAgain()
		return
	}
	if err := s.store.ReleaseGafferGoalWatch(g, note); err != nil {
		// No room among the active goals yet, or the goal changed: look again later.
		lookAgain()
		return
	}
	s.auditGoal(g, "gaffer-goal-released", note)
	s.wakeGoals()
}

func (s *Service) reviewGoal(ctx context.Context, g store.GafferGoal) {
	if g.ActiveTurnID != "" {
		return
	}
	o, key, controlled := s.controlledStage(g.OwnerID, g.ConversationID)
	name := ""
	if controlled {
		var live bool
		if name, live = s.controllerLive(g.OwnerID, o); !live {
			if s.dropController(g.OwnerID, o.ID, "The agent controlling this outcome can no longer control it: it was revoked, paused, expired, made read-only or lost Factory control. You decide its stages again.") != nil {
				// Still recorded as controlled: the next look tries again.
				return
			}
			controlled = false
		}
	}
	observe := func(state, note string, delay time.Duration) {
		if ctx.Err() != nil {
			return
		}
		if controlled && state == "needs_user" {
			// The controller, not the person, answers for a controlled outcome's stage.
			s.awaitController(g, o, key, name, note)
			return
		}
		if s.store.ObserveGafferGoal(g, state, note, time.Now().Add(delay).UnixMilli()) == nil {
			// Only a goal that stops being followed is recorded, not each look at an active one.
			if action := goalStateAction(state); action != "" {
				s.auditGoal(g, action, note)
			}
		}
	}
	// Only the person can answer a waiting working model. The goal needs them
	// until they have, and then carries on by itself.
	hold := func() {
		if s.store.HoldGafferGoalForWorker(g, workerWaitingNote, time.Now().Add(heldGoalRecheck).UnixMilli()) == nil {
			s.auditGoal(g, "gaffer-goal-held", workerWaitingNote)
		}
	}
	if g.State == "needs_user" {
		if controlled && strings.HasSuffix(g.Note, controllerQuietNote) {
			// Only the controller acting, or the person taking control, ends this stop: progress it has not judged is not a release.
			if ctx.Err() == nil {
				_ = s.store.DeferGafferGoal(g, time.Now().Add(heldGoalRecheck).UnixMilli())
			}
			return
		}
		s.reviewStoppedGoal(ctx, g)
		return
	}
	if g.ExpiresAt <= time.Now().UnixMilli() {
		observe("limit", "The follow-up time limit was reached. Review or start a new budget.", time.Minute)
		return
	}
	if err := s.store.CheckGafferGoal(g.OwnerID, g.ConversationID, g.ID, g.Revision, ""); err != nil {
		// Only the store saying no is a change of access. A read that failed says nothing about what the
		// person allowed: the goal stays due and is looked at again.
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			observe("needs_user", goalAccessNote, time.Minute)
		}
		return
	}
	row, err := s.store.TerminalSessionFor(g.OwnerID, g.SessionID)
	if err != nil || row.State != terminalproto.Running {
		observe("needs_user", "The working session has ended or is unavailable. Review its outcome before choosing further work.", time.Minute)
		return
	}
	if row.ChatStatus == "unwatched" && row.CompletedAt > max(g.LastReviewedAt, g.ResumedAt) {
		// Not a clean finish: work the turn started may still be running.
		observe("needs_user", workerUnwatchedNote, time.Minute)
		return
	}
	workerStatus, statusErr := s.store.GafferWorkerStatusFor(g.OwnerID, g.SessionID)
	if statusErr == nil && workerStatus.UsageLimited() {
		s.limitStop(g.OwnerID, row.AgentID, workerStatus.At)
		observe("needs_user", workerUsageLimitNote, heldGoalRecheck)
		s.wakeOutcomes()
		return
	}
	if g.PendingID != "" {
		m, err := s.WorkerMessageReceipt(g.OwnerID, "gaffer", g.ConversationID, g.SessionID, g.PendingID)
		if err != nil {
			observe("needs_user", "The previous instruction's delivery cannot be confirmed. Check the working conversation.", time.Minute)
			return
		}
		switch m.State {
		case "queued", "sending":
			// A queued instruction waits for the working model's turn to end.
			// One that is still undelivered long after, while the model is not
			// busy, will not be delivered by waiting: the person has to look.
			if waited := time.Since(time.UnixMilli(m.CreatedAt)); waited >= instructionDeliveryWait && s.worker != nil && (s.workerEnabled == nil || s.workerEnabled()) {
				controls, ok := s.workerControls(ctx, g)
				if ctx.Err() != nil {
					return
				}
				switch {
				case ok && controls.Waiting:
					hold()
					return
				case ok && (controls.Working || controls.Configuring || controls.Compacting):
				case ok:
					observe("needs_user", "Gaffer’s instruction has waited "+minutes(waited)+" without reaching the working model, which is not busy. Check its session; the instruction is still queued. To try again, resume the goal.", time.Minute)
					return
				default:
					observe("needs_user", "Gaffer’s instruction has waited "+minutes(waited)+" undelivered and the working session could not be reached. Check the machine and the session, then resume the goal.", time.Minute)
					return
				}
			}
			observe("active", "Waiting for the existing instruction's delivery.", 10*time.Second)
			return
		case "uncertain", "blocked", "removed", "failed":
			note := "The previous instruction was blocked, removed or has uncertain delivery. Check the working conversation before resuming."
			if m.State != "uncertain" && strings.TrimSpace(m.Note) != "" {
				// Known not to have been delivered, and the queue says why.
				note = "Gaffer’s last instruction did not reach the working model: " + clipBytes(strings.TrimSpace(m.Note), 300) + " Check its session, then resume the goal: Gaffer reviews where it stopped."
			}
			observe("needs_user", note, time.Minute)
			return
		}
	}
	// A stop or failure the person has already resumed from is not asked about
	// again: resuming is them saying carry on, and Gaffer's review can then
	// tell the working model to. Without this a resume led straight back here.
	if statusErr != nil || workerStatus.Halted() && g.ResumedAt <= workerStatus.At {
		observe("needs_user", "The working model stopped or failed. Check its conversation, then resume the goal: Gaffer reviews where it stopped and can set it going again.", time.Minute)
		return
	}
	if g.UsedReviews >= g.MaxReviews {
		observe("limit", "The review budget is used. Review or start a new budget.", time.Minute)
		return
	}
	seq, err := s.store.GafferWorkerProgress(g.OwnerID, g.SessionID)
	if err != nil {
		observe("needs_user", "The session history is unavailable.", time.Minute)
		return
	}
	if seq == 0 || seq <= g.LastSeq {
		// Gaffer has reviewed everything there is. If the working model has
		// then sat idle with nothing queued for it, no progress is coming:
		// most often it asked the person something. Say so rather than look
		// active until the goal expires.
		since := max(g.LastReviewedAt, g.ResumedAt)
		if g.LastReviewedAt > 0 && time.Since(time.UnixMilli(since)) >= idleWorkerWait {
			controls, ok := s.workerControls(ctx, g)
			if ctx.Err() != nil {
				return
			}
			if ok && controls.Waiting {
				hold()
				return
			}
			if ok && !controls.Working && controls.Background == 0 && !controls.Configuring && !controls.Compacting {
				observe("needs_user", "The working model has been idle for "+minutes(time.Since(time.UnixMilli(since)))+" since Gaffer last looked, and nothing is queued for it. It may be waiting for your answer: read its last message, then resume the goal or move the work on.", time.Minute)
				return
			}
		}
		observe("active", "Waiting for new worker progress. No model request was made.", 15*time.Second)
		return
	}
	if s.worker == nil || s.workerEnabled != nil && !s.workerEnabled() {
		observe("active", "Waiting for the controller's worker channel.", time.Minute)
		return
	}
	controls, ok := s.workerControls(ctx, g)
	if ctx.Err() != nil {
		return
	}
	if !ok {
		observe("active", "The worker is unavailable. Gaffer will resume when its verified channel is available.", time.Minute)
		return
	}
	if controls.Waiting {
		hold()
		return
	}
	if controls.Working || controls.Configuring || controls.Compacting {
		observe("active", "The working model is busy. Gaffer is waiting for its next turn.", 15*time.Second)
		return
	}
	if controls.Background > 0 {
		// A review now could hand the stage over and end the session, and the
		// work with it. The machine stops holding at its limit, so this ends.
		observe("active", workerBackgroundNote, 15*time.Second)
		return
	}
	if controlled {
		s.awaitController(g, o, key, name, "the working agent has stopped with new progress.")
		return
	}
	c, err := s.conversation(g.OwnerID, g.ConversationID)
	if err != nil {
		observe("needs_user", "The selected conversation is unavailable.", time.Minute)
		return
	}
	id, err := newChatID()
	if err != nil {
		return
	}
	_, err = s.startTurn(g.OwnerID, g.ConversationID, TurnInput{ID: id, Revision: c.Revision, Text: "Review new worker progress against my saved goal. Summarise what happened and what remains. If useful, ask the working model for one next step within that goal. Bring approvals and scope changes back to me." + s.requestEnded(g) + "\n\nSaved goal:\n" + g.Text, Relay: true}, &g)
	if err != nil {
		if errors.Is(err, ErrBusy) || errors.Is(err, store.ErrGafferChatBusy) || errors.Is(err, store.ErrGafferConflict) {
			observe("active", "Waiting for an available Gaffer review slot.", 15*time.Second)
		} else {
			observe("needs_user", "Gaffer could not start this review. Check the provider, permissions and conversation limits.", time.Minute)
		}
	}
}
