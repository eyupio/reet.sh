package gaffer

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// maxVerifyRounds is how many times a verify stage sends a delivery back by
// itself before it stops for the person.
const maxVerifyRounds = 2

// checksWait is how long a delivery is Gaffer's to decide, counted from when it
// came from its verify stage, and checksEvery how often GitHub is asked
// meanwhile whether the checks it waits for have finished.
const checksWait = time.Hour

var checksEvery = time.Minute

// checksDoneNote is a delivery whose checks were seen running and have now all
// passed: a check that starts only after another is not listed until then, so
// Gaffer looks once more before it accepts.
const checksDoneNote = "Delivery review. The checks GitHub lists have passed. Gaffer looks once more in about a minute, in case another check starts, and then decides. You can accept the delivery or send it back now."

// gafferOffNote is what a delivery that was Gaffer's to decide says while remote sessions are off, which stops Gaffer.
// The page matches its first words (gafferOff in web/src/lib/gafferOutcome.ts).
const gafferOffNote = "Delivery review. Remote sessions are disabled on this controller, so neither you nor Gaffer can decide this delivery until they are on again. Nothing merges meanwhile."

// youDecideNote is a delivery from a verify stage on an outcome Gaffer does not decide.
const youDecideNote = "Delivery review. The verify stage has finished, but this outcome is set to You decide, so the delivery waits for you. Nothing merges until you accept it."

// gafferDecides reports whether a delivery in review is still Gaffer's to
// decide: within its hour, on an outcome that is not stopped and that Gaffer decides.
func gafferDecides(o store.GafferOutcome, item store.GafferOutcomeSession) bool {
	return item.State == "delivery_review" && time.Now().UnixMilli() < item.GafferUntil && o.State != "stopped" && deliveryAutomation(o, item)
}

// reviewTaken records a decision on a review, or a change the person made to
// it: from then on it is no longer Gaffer's. It reports whether it still was.
func reviewTaken(row *store.GafferOutcomeSession) bool {
	row.ReviewRevision++
	if row.GafferUntil == 0 {
		return false
	}
	row.GafferUntil, row.Note = 0, deliveryWaitNote
	return true
}

// decideUndecided looks again at each delivery that is Gaffer's to decide:
// its checks were still running, or the controller stopped before it decided.
// GitHub is asked once every checksEvery; a delivery that has stopped being
// Gaffer's (the hour is over, the outcome was stopped or set to You decide)
// does not wait for that.
func (s *Service) decideUndecided(ctx context.Context) {
	s.reconciling.Lock()
	defer s.reconciling.Unlock()
	if s.store.Fenced() {
		return
	}
	rows, err := s.store.UndecidedGafferOutcomes()
	if err != nil || len(rows) > 0 && s.outcomesReady() != nil {
		return
	}
	due := map[string]time.Time{}
	for _, o := range rows {
		for _, item := range o.Sessions {
			if ctx.Err() != nil {
				return
			}
			if item.State != "delivery_review" || item.GafferUntil == 0 {
				continue
			}
			id := o.ID + " " + item.Key
			next, ok := s.checksDue[id]
			if !ok {
				next = time.UnixMilli(item.GafferUntil).Add(checksEvery - checksWait) // the first look was at its arrival
			}
			if !gafferDecides(o, item) || !time.Now().Before(next) {
				s.verifyDecides(ctx, o.OwnerID, o.ID, item.Key, true)
				next = time.Now().Add(checksEvery)
			}
			due[id] = next
		}
	}
	s.checksDue = due
}

// gafferName is who a decision Gaffer took is recorded as.
const gafferName = "Gaffer"

// verifyDecides takes the delivery decision a verify stage's evidence allows,
// for a pipeline that has just arrived at its review from that stage, on the
// review revision it arrived with, but only on an outcome set to Gaffer decides:
// otherwise the delivery is the person's, and its note says so. Every criterion passed and GitHub's checks
// green (or no pull request): Gaffer accepts. A criterion needs work and
// rounds are left: Gaffer sends it back to the work, saying which. Every
// criterion passed but the pull request is held back by what the merge gate
// sends back (a failing check, an open thread, a change request): Gaffer sends
// it back with that, within maxSendBacks. While a required check still runs it
// waits, for up to checksWait. A person whose crew says they accept deliveries
// themselves is never accepted for. again marks a look after the first, when a
// machine or GitHub that does not answer is asked again later. Anything
// else stays the person's, with a note saying why. A person who decides
// first wins, and a stopped outcome is never moved on Gaffer's word.
func (s *Service) verifyDecides(ctx context.Context, uid int64, id, key string, again bool) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return
	}
	// The record as it is saved: the view the person is given has no GafferUntil once it is over.
	o, err := s.store.GafferOutcomeFor(uid, id)
	at := slices.IndexFunc(o.Sessions, func(row store.GafferOutcomeSession) bool { return row.Key == key })
	if err != nil || at < 0 || o.ArchivedAt > 0 {
		return
	}
	item := o.Sessions[at]
	if item.State != "delivery_review" || item.GafferUntil == 0 {
		return // Decided already, or left to the person.
	}
	check := func(_ store.GafferOutcome, row store.GafferOutcomeSession) error {
		if row.State != "delivery_review" || row.ReviewRevision != item.ReviewRevision || row.CriteriaRevision != item.CriteriaRevision || row.GafferUntil == 0 {
			return errDeliveryReplay // Someone decided, or the review changed: theirs stands.
		}
		return nil
	}
	// say notes why nothing is decided, unless the pipeline has moved on.
	say := func(note string, until int64) {
		wrote := false
		after, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
			wrote = false
			for i := range o.Sessions {
				row := &o.Sessions[i]
				if row.Key == key && check(*o, *row) == nil && (row.Note != note || row.GafferUntil != until) {
					row.Note, row.GafferUntil = note, until
					if until == 0 {
						row.UpdatedAt = time.Now().UnixMilli() // The person's wait starts here.
					}
					wrote = true
				}
			}
			return wrote
		})
		if err == nil && wrote && until == 0 {
			s.auditPipeline(after, key)
		}
	}
	// leave tells the person why the delivery is theirs from now on.
	leave := func(note string) { say(note, 0) }
	switch {
	case o.State == "stopped":
		leave(deliveryWaitNote)
		return
	case !deliveryAutomation(o, item):
		leave(youDecideNote)
		return
	}
	// Past the hour GitHub is read once more, to say why the delivery is the person's.
	over := !gafferDecides(o, item)
	head := s.readDeliveryHead(ctx, o, item, true)
	// Threads come with a read that can fail on its own; a machine too old for it does not say DetailKnown.
	unread := !head.decidable() || head.githubUnread || openAtHead(head) && head.pull.DetailKnown && head.pull.Threads == nil
	if ctx.Err() != nil || again && unread && !over {
		return // Asked again, until the hour is over.
	}
	if over && unread {
		leave("Delivery review. The verify stage has finished, but Gaffer could not read GitHub's answer within an hour, so the delivery waits for you. Nothing merges until you accept it.")
		return
	}
	if !head.decidable() {
		leave(deliveryWaitNote) // The review says why the commit cannot be read.
		return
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
	// GitHub starts no checks while the pull request conflicts, so they are not waited for. A conflict is the merge gate's.
	conflict := mergeFacts(head, policy, nil).conflict
	passed := len(failed) == 0 && len(unsure) == 0
	held := heldAgainst(head, facts)
	// A person who accepts deliveries themselves is left the acceptance; send-backs stay Gaffer's.
	crew, err := s.store.GafferCrewFor(uid)
	if err != nil {
		return
	}
	mine := crew.AcceptDeliveriesMyself
	independent := policy.AllowSameReviewer || verifiedIndependently(item)
	mayAccept := !over && !mine && independent
	maySendBack := !over && item.SendBacks < maxSendBacks && view.DefaultStage != ""
	// Waiting is for a check whose end Gaffer could still act on.
	waits := passed && len(facts.running) > 0 && openAtHead(head) && conflict == "" && (maySendBack || mayAccept && len(against) == 0)
	running := "the check "
	if len(facts.running) > 1 {
		running = "the checks "
	}
	running += namesAnd(quoted(facts.running))
	request, err := newChatID()
	if err != nil {
		return
	}
	decision := store.GafferDeliveryDecision{RequestID: request, Commit: head.commit, CriteriaRevision: item.CriteriaRevision, ByName: gafferName, At: time.Now().UnixMilli(), Statuses: view.statuses(), Failed: failedIDs}
	record := func(row *store.GafferOutcomeSession) {
		row.Deliveries = append(row.Deliveries, decision)
		trimDeliveries(row)
		reviewTaken(row)
	}
	// audit logs a decision Gaffer took under the person's own event names, saying who.
	// An acceptance also says what the person is told: the pipeline, how many criteria passed, and how often it was sent back first.
	audit := func(action string) {
		s.audit(uid, action, map[string]any{"outcome": id, "pipeline": key, "commit": decision.Commit, "criteriaRevision": decision.CriteriaRevision, "stage": decision.Stage, "needsWork": len(decision.Failed), "by": "gaffer",
			"title": item.Title, "criteria": len(view.Criteria), "sentBack": item.SendBacks})
	}
	sendBack := func(round int) {
		decision.Decision, decision.Stage = "send_back", view.DefaultStage
		words := sentBackFrom("the verify stage", view, held, "")
		if _, err := s.sendPipelineBack(uid, id, key, decision.Stage, sentByGaffer, func(string) string { return words }, check, func(row *store.GafferOutcomeSession) {
			record(row)
			row.VerifyRounds += round
		}, nil); err == nil {
			audit("gaffer-delivery-sent-back")
		}
	}
	switch {
	case passed && green && mayAccept && again && head.pull != nil && len(policy.Checks()) == 0 && item.Note != checksDoneNote:
		say(checksDoneNote, item.GafferUntil)
	case passed && green && mayAccept:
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
		s.accepting.Lock()
		_, err := s.outcomeStep(uid, id, func(o *store.GafferOutcome) bool {
			accepted = false
			for i := range o.Sessions {
				row := &o.Sessions[i]
				if row.Key != key || o.ArchivedAt > 0 || !gafferDecides(*o, *row) || check(*o, *row) != nil {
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
		s.accepting.Unlock()
		s.wakeOutcomes()
	case len(failed) > 0 && item.VerifyRounds < maxVerifyRounds && maySendBack:
		decision.Notes = "The verify stage found " + criteriaNamed(failed) + " needing work. Round " + strconv.Itoa(item.VerifyRounds+1) + " of " + strconv.Itoa(maxVerifyRounds) + "."
		sendBack(1)
	case waits:
		then, you := ", and then decides.", "accept the delivery or send it back"
		switch {
		case len(against) > 0:
			then, you = ", and then sends the delivery back, because "+namesAnd(against)+".", "send it back" // Accepting is refused while something holds it.
		case !mayAccept:
			then = ". If nothing fails, the delivery is yours to accept; otherwise Gaffer sends it back."
		}
		say("Delivery review. Gaffer is waiting for "+running+" to finish on GitHub"+then+" If that takes more than an hour from the verify stage, the delivery is yours to decide. You can "+you+" now."+facts.cappedWords(), item.GafferUntil)
	case passed && len(held) > 0 && len(facts.running) == 0 && maySendBack:
		decision.Notes = "Every criterion passed in the verify stage, but " + namesAnd(held) + "."
		sendBack(0)
	default:
		note := "Delivery review. "
		switch {
		case len(failed) > 0 && item.SendBacks >= maxSendBacks:
			note += "The verify stage still finds " + criteriaNamed(failed) + " needing work, and the pipeline has been sent back " + strconv.Itoa(item.SendBacks) + " times, the most it is sent back without you." + sendBackHistory(item)
		case len(failed) > 0 && over:
			note += "The verify stage found " + criteriaNamed(failed) + " needing work, but Gaffer could not send it back within an hour."
		case len(failed) > 0:
			note += "The verify stage still finds " + criteriaNamed(failed) + " needing work after " + strconv.Itoa(maxVerifyRounds) + " rounds sent back by itself."
		case len(unsure) > 0 && len(item.Evidence) > 0 && item.Evidence[len(item.Evidence)-1].Commit != head.commit:
			note += "The verify stage checked another commit than the one the work is at now, so what it found no longer counts."
		case len(unsure) > 0:
			note += "The verify stage could not check " + criteriaNamed(unsure) + "."
		case over && len(facts.running) > 0:
			note += "Every criterion passed in the verify stage, but " + namesAnd(append([]string{running + " did not finish within an hour"}, against...)) + "." + facts.cappedWords()
		case green && mine:
			note += "Every criterion passed in the verify stage. Your Factory crew says you accept deliveries yourself."
		case green && over:
			note += "Every criterion passed in the verify stage and nothing on GitHub holds the delivery back now, but the hour Gaffer had to decide is over."
		case green:
			note += "Every criterion passed in the verify stage, but it ran on the same agent and model as the work, so it is not an independent review. Give the verify stage another agent or model for Gaffer to accept by itself."
		case head.githubUnread:
			note += "Every criterion passed in the verify stage, but GitHub could not be asked about this branch's pull request and its checks."
		case len(against) > 0 && item.SendBacks >= maxSendBacks:
			note += "Every criterion passed in the verify stage, but " + namesAnd(against) + ", and the pipeline has been sent back " + strconv.Itoa(item.SendBacks) + " times, the most it is sent back without you." + sendBackHistory(item)
		case len(against) > 0:
			note += "Every criterion passed in the verify stage, but " + namesAnd(against) + "."
		case conflict != "":
			note += "Every criterion passed in the verify stage, but " + conflict + ", and GitHub may not run its checks until that is resolved."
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
