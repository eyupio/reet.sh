package gaffer

import (
	"context"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// The queue: how many pipelines the person lets work at once on a machine
// (store.GafferCrew.PipelinesAtOnce). A stage about to start takes one of the
// machine's places or waits for one. A pipeline has its place from then until
// it waits for the person, and keeps it between stages.

// placeRecheck is how many follow intervals pass between two looks at a full machine.
const placeRecheck = 5

// takePlace gives the pipeline a place to start its next stage in, or records
// that it waits for one. proceed is runOutcomeSession's answer when it has none.
func (s *Service) takePlace(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (placed, proceed bool) {
	uid := o.OwnerID
	// Read before the lock: asking the machine again can take a few seconds.
	note, resets := s.planUsedUp(o, item)
	// One pipeline is placed at a time, so two outcomes never take the last place together.
	s.placeMu.Lock()
	defer s.placeMu.Unlock()
	if held, proceed := s.queueHeld(ctx, o, item); held {
		return false, proceed
	}
	if note != "" {
		return false, s.waitInLine(ctx, o, item, "plan", note, resets)
	}
	crew, err := s.store.GafferCrewFor(uid)
	if err != nil {
		return false, false
	}
	limit, waited := crew.PipelinesAtOnce, false
	if limit < 1 {
		// One that waited, for a machine that was away say, is no longer in line.
		if item.Place == "waiting" || item.Place == "plan" {
			_, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, item.State, item.Note, &waited, func(row *store.GafferOutcomeSession) { row.Place, row.Next, row.PlanResets = "", 0, 0 }))
			return err == nil && waited, err == nil
		}
		return true, true
	}
	// Counted by the outcome's machine: a pipeline in a microVM of its own works that machine too.
	rows, err := s.store.GafferOutcomesOnFor(uid, o.AgentID)
	if err != nil {
		return false, false
	}
	free, ahead := limit, 0
	for _, other := range rows {
		if other.ArchivedAt > 0 {
			continue
		}
		for i, row := range other.Sessions {
			switch {
			case other.ID == o.ID && row.Key == item.Key:
			case s.holdsPlace(other, row):
				free--
			case row.Place == "waiting" && other.State == "starting" && queuedBefore(other, i, o, item):
				ahead++
			case row.Place == "plan" && other.State == "starting" && queuedBefore(other, i, o, item):
				// Its plan is back, and it has not looked yet: it goes first all the same.
				if held, _ := s.usedUp(other, row); held == "" {
					ahead++
				}
			}
		}
	}
	wrote := false
	if item.Place == "held" && free > 0 || free > ahead {
		if item.Place == "held" {
			return true, true
		}
		_, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item, item.State, item.Note, &wrote, func(row *store.GafferOutcomeSession) { row.Place, row.Next, row.PlanResets = "held", 0, 0 }))
		return err == nil && wrote, err == nil
	}
	note = "Waiting for its turn: your Factory crew lets " + strconv.Itoa(limit) + " pipelines work at once on this machine. This starts by itself when one finishes or waits for you."
	if limit == 1 {
		note = "Waiting for its turn: your Factory crew lets one pipeline work at a time on this machine. This starts by itself when that one finishes or waits for you."
	}
	return false, s.waitInLine(ctx, o, item, "waiting", note, 0)
}

// holdsPlace reports whether a pipeline takes up one of its machine's places:
// a stage of it is starting or its agent is at work. One that waits for the
// person does not, unless its agent is working all the same.
func (s *Service) holdsPlace(o store.GafferOutcome, row store.GafferOutcomeSession) bool {
	working := func() bool {
		status, err := s.store.GafferWorkerStatusFor(o.OwnerID, row.SessionID)
		return err != nil || status.State == "working" && s.sessionRunning(o.OwnerID, row.SessionID)
	}
	switch {
	case row.ArchivedAt > 0:
		return false
	case Uncertain(row):
		// Its session may be running: reet cannot tell until the machine answers.
		return true
	case row.State == "following":
		g, err := s.store.GafferGoalFor(o.OwnerID, row.ConversationID)
		return err != nil || g.State == "active" || g.ActiveTurnID != "" || working()
	case controllerHolds(row.State) && o.State == "starting":
		return row.SessionID != "" || row.UnsureRequest != "" || row.Place == "held"
	case row.State == "unfollowed" || controllerHolds(row.State):
		return row.SessionID != "" && working()
	}
	return false
}

// queuedBefore reports whether the pipeline at index i of other goes before
// item of o: work that has begun first, then what the person had start next, the
// latest first, then the older outcome, then the order in the plan.
func queuedBefore(other store.GafferOutcome, i int, o store.GafferOutcome, item store.GafferOutcomeSession) bool {
	if a, b := begun(other.Sessions[i]), begun(item); a != b {
		return a
	}
	if a, b := other.Sessions[i].Next, item.Next; a != b {
		return a > b
	}
	if other.ID != o.ID {
		return other.CreatedAt < o.CreatedAt || other.CreatedAt == o.CreatedAt && other.ID < o.ID
	}
	for j, row := range o.Sessions {
		if row.Key == item.Key {
			return i < j
		}
	}
	return false
}

// begun reports whether any of a pipeline's work was started.
func begun(row store.GafferOutcomeSession) bool { return row.Stage > 0 || row.WorkDir != "" }

// QueuePipeline is the person deciding about a pipeline that waits. "start" has
// one that waits for another pipeline, or for a plan to reset, wait no longer, "next" puts one that
// waits for its turn at the front of the line, and "stop" stops either before
// it begins.
func (s *Service) QueuePipeline(uid int64, id, key string, revision int64, choice string) (store.GafferOutcome, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferOutcome{}, err
	}
	if choice != "stop" {
		if err := s.outcomesReady(); err != nil {
			return store.GafferOutcome{}, err
		}
	}
	found := false
	o, err := s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			row := &o.Sessions[i]
			if row.Key != key || row.State != "waiting" {
				continue
			}
			now := time.Now().UnixMilli()
			switch {
			case choice == "start" && row.Place == "after":
				row.After, row.Place, row.Note = "", "", turnNote(needsVM(*o, *row))
			case choice == "start" && row.Place == "plan":
				row.PlanAnyway, row.Place, row.PlanResets, row.Note = launchRequest(*row), "", 0, turnNote(needsVM(*o, *row))
			case choice == "next" && row.Place == "waiting":
				row.Next = now
			case choice == "stop" && (row.Place == "after" || (row.Place == "waiting" || row.Place == "plan") && !begun(*row)):
				row.State, row.Next, row.Note = "cancelled", 0, "Not started: you stopped it while it waited."
			default:
				return false
			}
			row.UpdatedAt, found = now, true
			return true
		}
		return false
	})
	if err != nil {
		return s.outcomeView(o), err
	}
	if !found {
		return s.outcomeView(o), invalid("queue", "This pipeline no longer waits as it did when you chose that. Look at it again.")
	}
	s.wakeOutcomes()
	return s.outcomeView(o), nil
}

// passOver leaves a pipeline alone for a while, so it holds back no other
// pipeline of its outcome. It reports false when the controller is stopping.
func passOver(ctx context.Context, key string, wait time.Duration) bool {
	if held, ok := ctx.Value(mergeHoldsKey{}).(mergeHolds); ok {
		held[key] = time.Now().Add(wait)
		return true
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

// MachineAway is implemented by a session starter that knows its machines: the
// name of one that is not connected now, or "" when it is connected, is not the
// account's, or needs something other than waiting.
type MachineAway interface {
	OutcomeMachineAway(uid int64, agentID string) string
}

// machineAway names the pipeline's machine when no session can start there
// because it is not connected. A pipeline in a microVM needs either to answer:
// the machine wakes a VM that was shut down.
func (s *Service) machineAway(o store.GafferOutcome, item store.GafferOutcomeSession) string {
	s.mu.Lock()
	machines, ok := s.starter.(MachineAway)
	s.mu.Unlock()
	if !ok {
		return ""
	}
	if agentID, _, _ := o.MachineFor(item); agentID != o.AgentID && machines.OutcomeMachineAway(o.OwnerID, agentID) == "" {
		return ""
	}
	return machines.OutcomeMachineAway(o.OwnerID, o.AgentID)
}

// queueHeld reports whether nothing may start now, because the person paused
// the queue or the machine is away, and records why. The pipeline keeps its
// turn. proceed is then runOutcomeSession's answer.
func (s *Service) queueHeld(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (held, proceed bool) {
	paused, err := s.store.GafferQueuePausedFor(o.OwnerID)
	if err != nil {
		return true, false
	}
	note := "Paused: you paused the Factory queue. This starts by itself after you resume it."
	if !paused {
		host := s.machineAway(o, item)
		if host == "" {
			return false, true
		}
		note = "Waiting for " + host + ", which is not connected. This starts by itself when it is back."
	}
	return true, s.waitInLine(ctx, o, item, "waiting", note, 0)
}

// waitInLine records why a pipeline waits, in line or out of it, and leaves it alone for a while.
func (s *Service) waitInLine(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession, place, note string, resets int64) bool {
	if item.Next > 0 {
		note = "You had this start next. " + note
	}
	if wrote := false; item.Place != place || item.Note != note || item.PlanResets != resets {
		if _, err := s.outcomeStep(o.OwnerID, o.ID, setOutcomeSession(item, "waiting", note, &wrote, func(row *store.GafferOutcomeSession) {
			row.Place, row.PlanResets, row.MergeHeldSince = place, resets, 0 // In line it does not wait for GitHub.
		})); err != nil {
			return false
		}
	}
	return passOver(ctx, item.Key, placeRecheck*outcomeFollowEvery)
}

// QueuePaused reports whether the person has paused the account's queue.
func (s *Service) QueuePaused(uid int64) (bool, error) {
	return s.store.GafferQueuePausedFor(uid)
}

// PauseQueue has nothing new start in the account's Factory until the person
// resumes it: no pipeline and no next stage. A session at work goes on.
func (s *Service) PauseQueue(uid int64, paused bool) error {
	if _, err := s.chatPrincipal(uid); err != nil {
		return err
	}
	if err := s.store.SetGafferQueuePausedFor(uid, paused); err != nil {
		return err
	}
	s.wakeOutcomes()
	return nil
}
