package gaffer

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
)

// MaxApprovalReason bounds what an agent says when it asks for an approval.
const MaxApprovalReason = 400

// RequestOutcomeApproval is the controlling agent asking the person for YOLO:
// the person answers on the Factory page, and the agent is told by an event.
// Only the connection that controls the outcome may ask, and asking again
// replaces the reason without starting a second request. The account's Allow
// YOLO setting is the caller's to check.
func (s *Service) RequestOutcomeApproval(uid int64, id string, connID int64, kind, reason string) (store.GafferOutcome, error) {
	reason = strings.TrimSpace(reason)
	if kind != "yolo" || reason == "" || utf8.RuneCountInString(reason) > MaxApprovalReason {
		return store.GafferOutcome{}, invalid("approval", "Ask for kind \"yolo\" with a reason of up to 400 characters.")
	}
	cur, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return cur, err
	}
	forbidden := s.yoloRefusal(cur, store.GafferOutcomeSession{}, ". Nothing was asked.", "nothing was asked")
	var refused string
	same, noYolo := false, false
	o, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
		switch {
		case o.ArchivedAt > 0:
			refused = "That outcome is archived."
		case connID == 0 || o.ControllerID != connID:
			refused = "Only the agent controlling this outcome can ask for its approval."
		case o.Yolo:
			refused = "This outcome already runs on YOLO."
		case !outcomeTakesYolo(o.Tool, o.Sessions):
			refused = "One of this outcome's agents has no YOLO option reet can use."
		case forbidden != "":
			noYolo = true
		case o.ApprovalAsk != nil && o.ApprovalAsk.Reason == reason:
			// Asking again with the same words changes nothing, so the person's open answer stays valid.
			same = true
		default:
			o.ApprovalAsk = &store.GafferApprovalAsk{Kind: kind, Reason: reason, At: time.Now().UnixMilli()}
			return true
		}
		return false
	})
	if err != nil {
		return o, err
	}
	if refused != "" {
		return o, &SteeringRefused{refused + " Nothing was asked."}
	}
	if noYolo {
		return o, &SteeringRefused{forbidden}
	}
	if same {
		return o, nil
	}
	s.audit(uid, "gaffer-approval-requested", map[string]any{"outcome": id, "kind": kind, "reason": reason})
	return o, nil
}

// AnswerOutcomeApproval is the person's answer to the agent's request: yes puts
// the outcome on YOLO and leaves the agent in control of its decisions, no
// clears the request. The account's Allow YOLO setting is the caller's to check.
func (s *Service) AnswerOutcomeApproval(ctx context.Context, uid int64, id string, revision int64, approve bool) (store.GafferOutcome, []string, error) {
	cur, err := s.store.GafferOutcomeFor(uid, id)
	if err != nil {
		return cur, nil, err
	}
	if cur.ApprovalAsk == nil {
		return s.outcomeView(cur), nil, &SteeringRefused{"Nothing was asked of you on this outcome."}
	}
	var left []string
	o := cur
	if approve {
		o, left, err = s.SetOutcomeYolo(ctx, uid, id, revision, true, false)
	} else {
		o, err = s.store.UpdateGafferOutcomeFor(uid, id, revision, func(o *store.GafferOutcome) bool {
			o.ApprovalAsk = nil
			return true
		})
	}
	if err != nil {
		return o, left, err
	}
	s.audit(uid, "gaffer-approval-answered", map[string]any{"outcome": id, "kind": "yolo", "approved": approve})
	s.wakeGoals()
	return s.outcomeView(o), left, nil
}
