package gaffer

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
)

// ControllerQuiet is how long an outcome's controller may stay silent before
// the person is told it has gone quiet.
const ControllerQuiet = 30 * time.Minute

// controllerQuietNote ends the note of a goal brought to the person because
// its controller went quiet.
const controllerQuietNote = " has not acted for 30 minutes. Take control, or wake your agent with the controller prompt."

// controlledStage is the outcome and pipeline whose stage in hand the
// conversation follows, when an MCP connection controls that outcome.
func (s *Service) controlledStage(uid int64, conversation string) (store.GafferOutcome, string, bool) {
	o, piece, ok := s.followedOutcome(uid, conversation)
	return o, piece.Key, ok && o.ControllerID != 0
}

// controllerLive is the controlling connection's name, and whether it may
// still control the outcome.
func (s *Service) controllerLive(uid int64, o store.GafferOutcome) (string, bool) {
	c, err := s.store.MCPConnectionFor(uid, o.ControllerID)
	if errors.Is(err, store.ErrNotFound) {
		return "", false
	}
	if err != nil {
		// A read that failed says nothing about what the person allowed: keep the controller.
		return "Your agent", true
	}
	expired := c.ExpiresAt != 0 && c.ExpiresAt <= time.Now().UnixMilli()
	return c.Name, c.RevokedAt == 0 && c.Enabled && !expired && c.Scope == "write" && c.ControlFactory
}

// awaitController has the pipeline wait on the outcome's controller instead of
// Gaffer, and brings the goal to the person once the controller has gone quiet.
func (s *Service) awaitController(g store.GafferGoal, o store.GafferOutcome, key, name, reason string) {
	now := time.Now()
	next := now.Add(time.Minute).UnixMilli()
	for _, piece := range o.Sessions {
		if piece.Key == key && piece.ControllerWait != 0 && now.Sub(time.UnixMilli(max(piece.ControllerWait, o.ControllerSeenAt))) >= ControllerQuiet {
			note := name + controllerQuietNote
			// Read again: a person who took control meanwhile decides the stage, and is not told the agent went quiet.
			if fresh, err := s.store.GafferOutcomeFor(g.OwnerID, o.ID); err != nil || fresh.ControllerID == 0 {
				return
			}
			if s.store.ObserveGafferGoal(g, "needs_user", note, next) == nil {
				s.auditGoal(g, goalStateAction("needs_user"), note)
			}
			return
		}
	}
	// Notes are written as sentences; after "is up:" one reads on.
	if first, size := utf8.DecodeRuneInString(reason); size > 0 {
		reason = string(unicode.ToLower(first)) + reason[size:]
	}
	note := name + " is up: " + reason
	started, controlled := false, false
	if _, err := s.outcomeStep(g.OwnerID, o.ID, func(o *store.GafferOutcome) bool {
		started = false
		if controlled = o.ControllerID != 0; !controlled {
			return false
		}
		for i := range o.Sessions {
			if p := &o.Sessions[i]; p.Key == key && p.State == "following" {
				started = p.ControllerWait == 0
				if !started && p.ControllerNote == note {
					return false
				}
				if started {
					p.ControllerWait = now.UnixMilli()
				}
				p.ControllerNote = note
				return true
			}
		}
		return false
	}); err != nil || !controlled {
		// Taken back meanwhile: the person decides this stage, and the next look tells them.
		return
	}
	if started {
		s.auditGoal(g, "gaffer-goal-controller", note)
	}
	_ = s.store.ObserveGafferGoal(g, "active", note, next)
}

// dropController hands an outcome whose controller can no longer control it
// back to the person.
func (s *Service) dropController(uid int64, id string, why string) error {
	dropped := false
	if _, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		dropped = o.ControllerID != 0
		o.ControllerID, o.ApprovalAsk = 0, nil
		endControllerWaits(o, "")
		return dropped
	}); err != nil {
		return err
	}
	if dropped {
		s.audit(uid, "gaffer-outcome-controller-lost", map[string]any{"outcome": id, "reason": why})
		s.wakeGoals()
	}
	return nil
}

// endControllerWaits ends the waits on the controller of the pipeline key
// names, or of every pipeline for "", and returns the conversations that waited.
func endControllerWaits(o *store.GafferOutcome, key string) []string {
	var waited []string
	for i := range o.Sessions {
		if p := &o.Sessions[i]; key == "" || p.Key == key {
			if p.ControllerWait != 0 {
				waited = append(waited, p.ConversationID)
			}
			p.ControllerWait, p.ControllerNote = 0, ""
		}
	}
	return waited
}

// ControllerSeen records a Factory tool call on the outcome from the
// connection that controls it; a call from any other connection is not one.
func (s *Service) ControllerSeen(uid int64, id string, connID int64) {
	_, _ = s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		// Each write moves the revision the person's page acts on, so a fresh mark is kept.
		if connID == 0 || o.ControllerID != connID || controllerSeenLately(*o) {
			return false
		}
		o.ControllerSeenAt = time.Now().UnixMilli()
		return true
	})
}

// controllerSeenLately reports a mark too recent to be worth a write: far
// inside ControllerQuiet.
func controllerSeenLately(o store.GafferOutcome) bool {
	return time.Since(time.UnixMilli(o.ControllerSeenAt)) < time.Minute
}

// ControllerActed is the controlling connection acting on a pipeline: it no
// longer waits on the controller, and a goal brought to the person because
// the controller went quiet is followed again.
func (s *Service) ControllerActed(uid int64, id, key string, connID int64) {
	conversation := ""
	if _, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		if connID == 0 || o.ControllerID != connID {
			return false
		}
		changed := !controllerSeenLately(*o)
		for i := range o.Sessions {
			if p := &o.Sessions[i]; p.Key == key {
				conversation = p.ConversationID
				changed = changed || p.ControllerWait != 0 || p.ControllerNote != ""
				p.ControllerWait, p.ControllerNote = 0, ""
			}
		}
		if changed {
			o.ControllerSeenAt = time.Now().UnixMilli()
		}
		return changed
	}); err != nil || conversation == "" {
		return
	}
	s.releaseQuietGoal(uid, conversation, "The agent controlling this outcome acted again. The stage waits on it, not you.")
}

// releaseQuietGoal follows again a goal that was brought to the person
// because the controller went quiet.
func (s *Service) releaseQuietGoal(uid int64, conversation, note string) {
	g, err := s.store.GafferGoalFor(uid, conversation)
	if err != nil || g.State != "needs_user" || !strings.HasSuffix(g.Note, controllerQuietNote) {
		return
	}
	if s.store.ReleaseGafferGoalWatch(g, note) == nil {
		s.auditGoal(g, "gaffer-goal-released", note)
		s.wakeGoals()
	}
}
