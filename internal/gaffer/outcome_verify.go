package gaffer

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// maxVerifyRounds is how many times a verify stage sends a delivery back by
// itself before it stops for the person.
const maxVerifyRounds = 2

// gafferName is who a decision Gaffer took is recorded as.
const gafferName = "Gaffer"

// verifyDecides takes the delivery decision a verify stage's evidence allows,
// for a pipeline that has just arrived at its review from that stage, on the
// review revision it arrived with, but only on an outcome set to Gaffer decides:
// otherwise the delivery is the person's, and its note says so. Every criterion passed and GitHub's checks
// green (or no pull request): Gaffer accepts. A criterion needs work and
// rounds are left: Gaffer sends it back to the work, saying which. A person
// whose crew says they accept deliveries themselves is never accepted for. Anything
// else stays the person's, with a note saying why. A person who decides
// first wins, and a stopped outcome is never moved on Gaffer's word.
func (s *Service) verifyDecides(ctx context.Context, uid int64, id, key string) {
	_, o, item, err := s.deliveryPipeline(uid, id, key)
	if err != nil || o.ArchivedAt > 0 || o.State == "stopped" || item.State != "delivery_review" {
		return
	}
	check := func(row store.GafferOutcomeSession) error {
		if row.State != "delivery_review" || row.ReviewRevision != item.ReviewRevision || row.CriteriaRevision != item.CriteriaRevision {
			return errDeliveryReplay // Someone decided, or the review changed: theirs stands.
		}
		return nil
	}
	// leave tells the person why the delivery is theirs, unless the pipeline has moved on.
	leave := func(note string) {
		_, _ = s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
			for i := range o.Sessions {
				row := &o.Sessions[i]
				if row.Key == key && check(*row) == nil && row.Note != note {
					row.Note = note
					return true
				}
			}
			return false
		})
	}
	if !deliveryAutomation(o, item) {
		leave("Delivery review. The verify stage has finished, but this outcome is set to You decide, so the delivery waits for you. Nothing merges until you accept it.")
		return
	}
	head := s.readDeliveryHead(ctx, o, item, true)
	if !head.decidable() {
		return // The review says why the commit cannot be read.
	}
	view := deliveryView(o, item, head)
	var failed, unsure []string
	var failedIDs []string
	for i, c := range view.Criteria {
		switch c.Status {
		case CriterionNeedsWork:
			failed, failedIDs = append(failed, strconv.Itoa(i+1)), append(failedIDs, c.ID)
		case CriterionUnverified:
			unsure = append(unsure, strconv.Itoa(i+1))
		}
	}
	// Green needs GitHub to have said there is no pull request, or that the checks of this commit the project's
	// delivery policy requires passed, with nothing else it holds against the merge (policyFor). Gaffer never overrides.
	policy := s.deliveryPolicy(o)
	facts := policyFor(head, policy)
	against := facts.against("this commit")
	green := (head.pull == nil && !head.githubUnread || head.atHead()) && len(against) == 0 && len(facts.running) == 0
	// A person who accepts deliveries themselves is left the acceptance; send-backs stay Gaffer's.
	crew, err := s.store.GafferCrewFor(uid)
	if err != nil {
		return
	}
	mine := crew.AcceptDeliveriesMyself
	independent := policy.AllowSameReviewer || verifiedIndependently(item)
	request, err := newChatID()
	if err != nil {
		return
	}
	decision := store.GafferDeliveryDecision{RequestID: request, Commit: head.commit, CriteriaRevision: item.CriteriaRevision, ByName: gafferName, At: time.Now().UnixMilli(), Statuses: view.statuses(), Failed: failedIDs}
	record := func(row *store.GafferOutcomeSession) {
		row.Deliveries = append(row.Deliveries, decision)
		if extra := len(row.Deliveries) - store.MaxGafferDeliveries; extra > 0 {
			row.Deliveries = append([]store.GafferDeliveryDecision(nil), row.Deliveries[extra:]...)
		}
		row.ReviewRevision++
	}
	// audit logs a decision Gaffer took under the person's own event names, saying who.
	// An acceptance also says what the person is told: the pipeline, how many criteria passed, and the rounds it took.
	audit := func(action string) {
		s.audit(uid, action, map[string]any{"outcome": id, "pipeline": key, "commit": decision.Commit, "criteriaRevision": decision.CriteriaRevision, "stage": decision.Stage, "needsWork": len(decision.Failed), "by": "gaffer",
			"title": item.Title, "criteria": len(view.Criteria), "rounds": item.VerifyRounds})
	}
	switch {
	case len(failed) == 0 && len(unsure) == 0 && green && !mine && independent:
		checks := ""
		switch {
		case head.pull != nil && len(policy.Checks()) > 0:
			// The project names the checks that count; any other may be failing.
			checks = " and the checks the project requires passed on GitHub"
		case head.pull != nil:
			checks = " and GitHub's checks are green"
		}
		decision.Decision, decision.Notes = "accept", "Every criterion passed in the verify stage"+checks+"."
		accepted := false
		_, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
			accepted = false
			for i := range o.Sessions {
				row := &o.Sessions[i]
				if row.Key != key || o.ArchivedAt > 0 || o.State == "stopped" || check(*row) != nil {
					continue
				}
				record(row)
				accepted = true
				row.DeliveryAccepted, row.State, row.Note, row.UpdatedAt = true, "advancing", "Gaffer accepted the delivery: "+strings.ToLower(decision.Notes[:1])+decision.Notes[1:]+" Moving on.", time.Now().UnixMilli()
				o.State = "starting"
				return true
			}
			return false
		})
		if err == nil && accepted {
			audit("gaffer-delivery-accepted")
		}
		s.wakeOutcomes()
	case len(failed) > 0 && item.VerifyRounds < maxVerifyRounds && item.SendBacks < maxSendBacks && view.DefaultStage != "":
		decision.Decision, decision.Stage = "send_back", view.DefaultStage
		decision.Notes = "The verify stage found " + criteriaNamed(failed) + " needing work. Round " + strconv.Itoa(item.VerifyRounds+1) + " of " + strconv.Itoa(maxVerifyRounds) + "."
		words := sentBackFrom("the verify stage", view, "")
		guard := func(row store.GafferOutcomeSession) error {
			if err := check(row); err != nil {
				return err
			}
			if row.VerifyRounds != item.VerifyRounds {
				return errDeliveryReplay
			}
			return nil
		}
		if _, err := s.sendPipelineBack(uid, id, key, decision.Stage, sentByGaffer, func(string) string { return words }, guard, func(row *store.GafferOutcomeSession) {
			record(row)
			row.VerifyRounds++
		}, nil); err == nil {
			audit("gaffer-delivery-sent-back")
		}
	default:
		note := "Delivery review. "
		switch {
		case len(failed) > 0 && item.SendBacks >= maxSendBacks:
			note += "The verify stage still finds " + criteriaNamed(failed) + " needing work, and the pipeline has been sent back " + strconv.Itoa(item.SendBacks) + " times, the most it is sent back without you. " + strings.TrimSpace(sendBackHistory(item))
		case len(failed) > 0:
			note += "The verify stage still finds " + criteriaNamed(failed) + " needing work after " + strconv.Itoa(maxVerifyRounds) + " rounds sent back by itself."
		case len(unsure) > 0:
			note += "The verify stage could not check " + criteriaNamed(unsure) + "."
		case green && mine:
			note += "Every criterion passed in the verify stage. Your Factory crew says you accept deliveries yourself."
		case green:
			note += "Every criterion passed in the verify stage, but it ran on the same agent and model as the work, so it is not an independent review. Give the verify stage another agent or model for Gaffer to accept by itself."
		case head.githubUnread:
			note += "Every criterion passed in the verify stage, but GitHub could not be asked about this branch's pull request and its checks."
		case len(against) > 0:
			note += "Every criterion passed in the verify stage, but " + namesAnd(against) + "."
		default:
			note += "Every criterion passed in the verify stage, but GitHub's checks of this commit are not all green yet."
		}
		leave(note + " Nothing merges until you accept it.")
	}
}

// verifiedIndependently reports whether the latest verify stage ran on another
// agent, or another model of the same agent, than every stage before it that
// worked on the delivery: the agent that did the work does not accept it.
// Plan and design stages wrote no part of it. What cannot be told apart (an
// agent or a model not known) is not independent.
func verifiedIndependently(item store.GafferOutcomeSession) bool {
	// The verify that decided: the latest at or before the stage in hand,
	// which may have moved on to the merge already.
	at := min(item.Stage, len(item.Stages)-1)
	for at >= 0 && item.Stages[at].Kind != "verify" {
		at--
	}
	if at < 0 {
		return false
	}
	ranOn := func(st store.GafferOutcomeStage) (string, string) {
		tool, model := st.AppliedTool, st.AppliedModel
		if tool == "" {
			tool = st.Tool
		}
		if model == "" {
			model = st.Model
		}
		return tool, model
	}
	vt, vm := ranOn(item.Stages[at])
	if vt == "" {
		return false
	}
	for _, st := range item.Stages[:at] {
		switch st.Kind {
		case "plan", "design", "verify", "merge":
			continue
		}
		wt, wm := ranOn(st)
		if wt == "" || strings.EqualFold(wt, vt) && (vm == "" || wm == "" || vm == wm) {
			return false
		}
	}
	return true
}

// criteriaNamed is "criterion 2" or "criteria 1, 3 and 4".
func criteriaNamed(numbers []string) string {
	if len(numbers) == 1 {
		return "criterion " + numbers[0]
	}
	return "criteria " + strings.Join(numbers[:len(numbers)-1], ", ") + " and " + numbers[len(numbers)-1]
}
