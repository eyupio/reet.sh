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
	// One pipeline is placed at a time, so two outcomes never take the last place together.
	s.placeMu.Lock()
	defer s.placeMu.Unlock()
	crew, err := s.store.GafferCrewFor(uid)
	if err != nil {
		return false, false
	}
	limit := crew.PipelinesAtOnce
	if limit < 1 {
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
			}
		}
	}
	wrote := false
	if item.Place == "held" && free > 0 || free > ahead {
		if item.Place == "held" {
			return true, true
		}
		_, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item.Key, item.State, item.Note, &wrote, func(row *store.GafferOutcomeSession) { row.Place, row.Next = "held", 0 }))
		return err == nil && wrote, err == nil
	}
	note := "Waiting for its turn: your Factory crew lets " + strconv.Itoa(limit) + " pipelines work at once on this machine. This starts by itself when one finishes or waits for you."
	if limit == 1 {
		note = "Waiting for its turn: your Factory crew lets one pipeline work at a time on this machine. This starts by itself when that one finishes or waits for you."
	}
	if item.Next > 0 {
		note = "You had this start next. " + note
	}
	if item.Place != "waiting" || item.Note != note {
		if _, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item.Key, "waiting", note, &wrote, func(row *store.GafferOutcomeSession) { row.Place = "waiting" })); err != nil {
			return false, false
		}
	}
	return false, passOver(ctx, item.Key, placeRecheck*outcomeFollowEvery)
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
// one that waits for another pipeline wait no longer, "next" puts one that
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
				row.After, row.Place, row.Note = "", "", "Waiting its turn."
			case choice == "next" && row.Place == "waiting":
				row.Next = now
			case choice == "stop" && (row.Place == "after" || row.Place == "waiting" && !begun(*row)):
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
