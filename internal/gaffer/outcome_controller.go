package gaffer

import (
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// ControllerQuiet is how long an outcome's controller may stay silent before
// the person is told it has gone quiet.
const ControllerQuiet = 30 * time.Minute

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
			note := name + " has not acted for 30 minutes. Take control, or wake your agent with the controller prompt."
			if s.store.ObserveGafferGoal(g, "needs_user", note, next) == nil {
				s.auditGoal(g, goalStateAction("needs_user"), note)
			}
			return
		}
	}
	note := name + " is up: " + reason
	started := false
	if _, err := s.outcomeStep(g.OwnerID, o.ID, func(o *store.GafferOutcome) bool {
		for i := range o.Sessions {
			if p := &o.Sessions[i]; p.Key == key {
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
	}); err != nil {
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
		o.ControllerID = 0
		for i := range o.Sessions {
			o.Sessions[i].ControllerWait, o.Sessions[i].ControllerNote = 0, ""
		}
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
