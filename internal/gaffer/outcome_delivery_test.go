package gaffer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/elicore"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// deliveryInput is one pipeline of code, test and merge with two criteria.
func deliveryInput(r *outcomeRig, auto bool) OutcomeInput {
	in := pipelineInput(r, auto)
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "test", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
	in.Sessions[0].Criteria = []string{"The export downloads as CSV.", "  ", "Amounts keep two decimal places."}
	return in
}

// toReview runs a pipeline's stages until it waits for its delivery review.
func toReview(t *testing.T, r *outcomeRig, id string) store.GafferOutcomeSession {
	t.Helper()
	for {
		p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
			return p.State == "delivery_review" || p.State == "following" && p.ConversationID != ""
		})
		if p.State == "delivery_review" {
			return p
		}
		kind := p.Stages[p.Stage].Kind
		r.s.stageHandedOver(r.p.UserID, p.ConversationID, "The "+kind+" stage is finished.", "gaffer")
		at := p.Stage
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "following" || p.Stage != at })
	}
}

// approveMerge approves a pipeline's merge on the revision it reads, reading
// again when the controller wrote in between, as the page does.
func (r *outcomeRig) approveMerge(t *testing.T, id string) {
	t.Helper()
	for attempt := 0; ; attempt++ {
		_, err := r.s.ApproveMerge(r.p.UserID, id, "a", mustOutcome(t, r, id).Revision, "")
		if err == nil {
			return
		}
		if !errors.Is(err, store.ErrGafferOutcomeBusy) || attempt > 20 {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func request(n byte) string { return strings.Repeat(string(rune('0'+n)), 32) }

func decisionFor(v DeliveryReviewView, kind string, n byte) DeliveryDecisionInput {
	return DeliveryDecisionInput{RequestID: request(n), Decision: kind, CriteriaRevision: v.CriteriaRevision, ReviewRevision: v.ReviewRevision, Commit: v.Commit, Statuses: v.statuses(), Confirmed: true}
}

func conflictCode(err error) string {
	var c *DeliveryConflict
	if errors.As(err, &c) {
		return c.Code
	}
	return ""
}

func (r *outcomeRig) review(t *testing.T, id string) DeliveryReviewView {
	t.Helper()
	v, err := r.s.DeliveryReview(context.Background(), r.p.UserID, id, "a")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// evidenced gives every criterion with no evidence for the commit in hand a
// passing note, as a person does before accepting. Its request IDs start at
// base, clear of the test's own.
func (r *outcomeRig) evidenced(t *testing.T, id string, v DeliveryReviewView, base byte) DeliveryReviewView {
	t.Helper()
	for i, c := range v.Criteria {
		if !slices.ContainsFunc(c.Evidence, func(e DeliveryEvidenceView) bool { return !e.Historical }) {
			out, err := r.s.AddDeliveryEvidence(context.Background(), r.p.UserID, id, "a", DeliveryEvidenceInput{RequestID: strings.Repeat("e", 30) + fmt.Sprintf("%02x", base+byte(i)), ReviewRevision: v.ReviewRevision, CriterionID: c.ID, Kind: "note", Verdict: CriterionPassed, Text: "Checked by hand."})
			if err != nil {
				t.Fatal(err)
			}
			v = out
		}
	}
	return v
}

func (r *outcomeRig) note(t *testing.T, id string, v DeliveryReviewView, criterion int, verdict, text string, n byte) DeliveryReviewView {
	t.Helper()
	out, err := r.s.AddDeliveryEvidence(context.Background(), r.p.UserID, id, "a", DeliveryEvidenceInput{RequestID: request(n), ReviewRevision: v.ReviewRevision, CriterionID: v.Criteria[criterion].ID, Kind: "note", Verdict: verdict, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The criteria agreed with the plan get stable IDs and a first revision, the
// stages' agents are told them, and the pipeline stops for the person's
// delivery review before anything merges. Accepting records who decided, on
// which commit and criteria, and still leaves the merge to its own approval.
func TestAPipelineWithCriteriaWaitsForItsDeliveryReviewAndTheMergeStaysSeparate(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	plan := created.Sessions[0]
	if len(plan.Criteria) != 2 || plan.CriteriaRevision != 1 || !store.ValidGafferOutcomeID(plan.Criteria[0].ID) || plan.Criteria[0].ID == plan.Criteria[1].ID || plan.Criteria[1].Text != "Amounts keep two decimal places." || plan.Criteria[0].Revision != 1 {
		t.Fatalf("approved criteria: %+v", plan)
	}
	waiting := toReview(t, r, created.ID)
	if waiting.Stage != 3 || waiting.Stages[3].State != "pending" || waiting.DeliveryAccepted || len(r.starter.asked()) != 3 {
		t.Fatalf("waiting for review: %+v launches=%d", waiting, len(r.starter.asked()))
	}
	for _, launch := range r.starter.asked() {
		if !strings.Contains(launch.Prompt, "Acceptance criteria the person agreed for this work") || !strings.Contains(launch.Prompt, "1. The export downloads as CSV.\n2. Amounts keep two decimal places.") || !strings.HasSuffix(launch.Prompt, "Do not merge.") {
			t.Fatalf("stage prompt without the criteria: %q", launch.Prompt)
		}
	}
	if o := mustOutcome(t, r, created.ID); o.Finished() {
		t.Fatal("an outcome waiting for a delivery review reads as finished")
	}
	v := r.review(t, created.ID)
	if !v.Open || v.Commit != fixedHead || v.CommitState != "verified" || v.Next != "ready_to_merge" || v.DefaultStage != "code" || strings.Join(v.Stages, ",") != "code,test" || v.Accepted {
		t.Fatalf("review: %+v", v)
	}
	// Nothing was recorded for either criterion: missing evidence is Unverified, never Passed.
	for _, c := range v.Criteria {
		if c.Status != CriterionUnverified || len(c.Evidence) != 0 {
			t.Fatalf("criterion with no evidence: %+v", c)
		}
	}
	// Gaffer cannot move it on, and the merge cannot be approved from here.
	if _, err := r.s.MovePipelineOn(r.p.UserID, created.ID, "a", ""); err == nil {
		t.Fatal("a pipeline in delivery review was moved on")
	}
	if _, err := r.s.ApproveMerge(r.p.UserID, created.ID, "a", mustOutcome(t, r, created.ID).Revision, ""); err == nil {
		t.Fatal("a merge was approved before the delivery was accepted")
	}
	v = r.note(t, created.ID, v, 0, CriterionPassed, "Downloaded it and opened it in a spreadsheet.", 1)
	if v.Criteria[0].Status != CriterionPassed || v.Criteria[0].Evidence[0].Kind != "note" || v.Criteria[0].Evidence[0].ByName != "Owner" || v.Criteria[0].Evidence[0].Commit != fixedHead || v.Criteria[1].Status != CriterionUnverified {
		t.Fatalf("after a note: %+v", v.Criteria)
	}
	// The page's own read of the outcome, every few seconds, carries the
	// criteria and not the evidence: the review reads that for itself.
	if listed, err := r.s.Outcome(r.p.UserID, created.ID); err != nil || len(listed.Sessions[0].Criteria) != 2 || len(listed.Sessions[0].Evidence) != 0 || len(mustOutcome(t, r, created.ID).Sessions[0].Evidence) != 1 {
		t.Fatalf("outcome as the page reads it: %+v %v", listed.Sessions[0], err)
	}
	// An MCP connection cannot accept a criterion with no evidence.
	byMCP := decisionFor(v, "accept", 2)
	byMCP.ByMCP = true
	if _, _, _, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", byMCP); err == nil || recorded || !strings.Contains(err.Error(), "Add evidence for criterion 2 before accepting") {
		t.Fatalf("accepted with criterion 2 bare: %v recorded=%v", err, recorded)
	}
	// The person can, and the record says it was Unverified.
	_, after, decision, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 2))
	if err != nil || !recorded {
		t.Fatalf("accept: %v recorded=%v", err, recorded)
	}
	if decision.Decision != "accept" || decision.Commit != fixedHead || decision.CriteriaRevision != 1 || decision.By != r.p.UserID || decision.ByName != "Owner" || decision.At == 0 || decision.Statuses[v.Criteria[1].ID] != CriterionUnverified || len(decision.Failed) != 0 {
		t.Fatalf("recorded decision: %+v", decision)
	}
	if after.Open || len(after.Decisions) != 1 || !after.Accepted || !after.AcceptedCurrent || after.AcceptedCommit != fixedHead {
		t.Fatalf("review after accepting: %+v", after)
	}
	// Accepting the delivery approved no merge: the pipeline waits for that separately.
	ready := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	time.Sleep(60 * time.Millisecond)
	if ready.MergeApproved || !ready.DeliveryAccepted || len(r.starter.asked()) != 3 {
		t.Fatalf("after acceptance: %+v launches=%d", ready, len(r.starter.asked()))
	}
	r.approveMerge(t, created.ID)
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	if !merge.MergeApproved {
		t.Fatalf("merge stage: %+v", merge)
	}
}

// An outcome approved before delivery review has no criteria: it opens, runs
// and waits for its merge exactly as it did, its review has nothing in it and
// asks no machine, and no decision can be recorded on it.
func TestAPipelineWithoutCriteriaNeverStopsForADeliveryReview(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions[0].Criteria = nil
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(created)
	for _, key := range []string{"criteria", "criteriaRevision", "reviewRevision", "evidence", "deliveries", "deliveryAccepted"} {
		if strings.Contains(string(raw), `"`+key+`"`) {
			t.Fatalf("an outcome without criteria carries %q: %s", key, raw)
		}
	}
	for _, at := range []int{0, 1} {
		p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stage == at && p.ConversationID != ""
		})
		r.s.stageHandedOver(r.p.UserID, p.ConversationID, "Done.", "gaffer")
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	v := r.review(t, created.ID)
	if v.Open || len(v.Criteria) != 0 || r.starter.worked != 0 {
		t.Fatalf("review of a pipeline without criteria: %+v machine reads=%d", v, r.starter.worked)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 1)); conflictCode(err) != "delivery_closed" {
		t.Fatalf("a decision on a pipeline with no review: %v", err)
	}
	// Its merge is approved and started, the machine asked twice: whether it is
	// already merged (MERGE-GAPS-4D), then by the merge gate for the project's
	// required checks (MERGE-CHECKS-NO-CRITERIA-4C).
	r.approveMerge(t, created.ID)
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 2 && p.ConversationID != ""
	})
	r.s.stageHandedOver(r.p.UserID, merge.ConversationID, "Merged.", "gaffer")
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	if r.starter.worked != 2 {
		t.Fatalf("a pipeline without criteria had its machine asked %d times, want twice at its merge", r.starter.worked)
	}
}

// One request is one decision: asked again it answers what it recorded, also
// after the pipeline has moved on, as a browser that never heard back would
// ask. The same request with other content is refused.
func TestARepeatedDeliveryDecisionIsRecordedOnce(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.evidenced(t, created.ID, r.review(t, created.ID), 200)
	in := decisionFor(v, "accept", 1)
	in.Notes = "Checked on staging."
	_, _, first, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in)
	if err != nil || !recorded {
		t.Fatalf("first: %v", err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	_, again, second, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in)
	if err != nil || recorded || second.At != first.At || second.RequestID != first.RequestID || len(again.Decisions) != 1 {
		t.Fatalf("the interrupted request asked again: %v recorded=%v %+v", err, recorded, again.Decisions)
	}
	other := in
	other.Decision, other.Notes = "send_back", "Changed my mind."
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", other); conflictCode(err) != "delivery_request_reused" {
		t.Fatalf("the same request with another decision: %v", err)
	}
	// A new request finds the delivery decided.
	late := decisionFor(v, "send_back", 3)
	late.Notes = "Too late."
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", late); conflictCode(err) != "delivery_closed" {
		t.Fatalf("a decision after the delivery was decided: %v", err)
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; len(p.Deliveries) != 1 || p.Deliveries[0].Decision != "accept" {
		t.Fatalf("decisions kept: %+v", p.Deliveries)
	}
}

// Two people looking at the same review and deciding at the same moment leave
// one decision; the other is told it was decided.
func TestTwoReviewersDecidingAtOnceLeaveOneDecision(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.evidenced(t, created.ID, r.review(t, created.ID), 200)
	inputs := []DeliveryDecisionInput{decisionFor(v, "accept", 1), decisionFor(v, "send_back", 2)}
	inputs[1].Notes = "The totals are wrong."
	errs := make([]error, len(inputs))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, _, _, errs[i] = r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", inputs[i])
		}()
	}
	close(start)
	wg.Wait()
	won, lost := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case conflictCode(err) == "delivery_closed":
			lost++
		default:
			t.Fatalf("unexpected refusal: %v", err)
		}
	}
	p := mustOutcome(t, r, created.ID).Sessions[0]
	if won != 1 || lost != 1 || len(p.Deliveries) != 1 {
		t.Fatalf("won=%d lost=%d decisions=%+v", won, lost, p.Deliveries)
	}
	// The decision that lost touched nothing: the pipeline goes where the one that won sent it.
	if p.Deliveries[0].Decision == "accept" {
		r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && p.DeliveryAccepted })
	} else {
		again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stage == 0 && p.ConversationID != ""
		})
		if g, err := r.st.GafferGoalFor(r.p.UserID, again.ConversationID); err != nil || g.State != "active" {
			t.Fatalf("the reworked stage's goal: %+v %v", g, err)
		}
	}
}

// The same send-back asked twice at the same moment, as a double click does,
// is one decision and one stage done again, and neither answer is an error.
func TestADoubleClickedSendBackIsOneDecision(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	in := decisionFor(r.review(t, created.ID), "send_back", 1)
	in.Notes = "The totals are wrong."
	launches := len(r.starter.asked())
	errs, fresh := make([]error, 2), make([]bool, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, _, fresh[i], errs[i] = r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in)
		}()
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || fresh[0] == fresh[1] {
		t.Fatalf("errors %v %v, recorded %v %v", errs[0], errs[1], fresh[0], fresh[1])
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 0 && p.ConversationID != ""
	})
	time.Sleep(60 * time.Millisecond)
	if g, err := r.st.GafferGoalFor(r.p.UserID, again.ConversationID); err != nil || g.State != "active" || len(again.Deliveries) != 1 || len(r.starter.asked()) != launches+1 {
		t.Fatalf("after a double click: goal %+v %v decisions=%d launches=%d", g, err, len(again.Deliveries), len(r.starter.asked())-launches)
	}
}

// Criteria can be reworded after approval. Evidence of a wording that changed
// stops counting, evidence of one that did not still counts, and a decision
// made on the earlier criteria is refused.
func TestChangedCriteriaMakeEarlierEvidenceHistoricalAndRefuseAnOlderDecision(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	v = r.note(t, created.ID, v, 0, CriterionPassed, "Downloaded it.", 1)
	v = r.note(t, created.ID, v, 1, CriterionPassed, "Checked three invoices.", 2)
	seen := decisionFor(v, "accept", 3)
	edit := DeliveryCriteriaInput{CriteriaRevision: 1, Criteria: []CriterionInput{{ID: v.Criteria[0].ID, Text: v.Criteria[0].Text}, {ID: v.Criteria[1].ID, Text: "Amounts keep two decimal places, also for refunds."}, {Text: "The file name carries the month."}}}
	after, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, created.ID, "a", edit)
	if err != nil {
		t.Fatal(err)
	}
	if after.CriteriaRevision != 2 || len(after.Criteria) != 3 || after.Criteria[0].ID != v.Criteria[0].ID || after.Criteria[1].ID != v.Criteria[1].ID {
		t.Fatalf("edited criteria: %+v", after)
	}
	if c := after.Criteria[0]; c.Status != CriterionPassed || c.Evidence[0].Historical {
		t.Fatalf("an unchanged criterion lost its evidence: %+v", c)
	}
	if c := after.Criteria[1]; c.Status != CriterionUnverified || !c.Evidence[0].Historical {
		t.Fatalf("a reworded criterion kept its old evidence: %+v", c)
	}
	if after.Criteria[2].Status != CriterionUnverified {
		t.Fatalf("a new criterion: %+v", after.Criteria[2])
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", seen); conflictCode(err) != "delivery_criteria_changed" {
		t.Fatalf("a decision on the earlier criteria: %v", err)
	}
	// An edit made on the earlier revision is refused too, and so are rows that are not criteria.
	if _, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, created.ID, "a", edit); conflictCode(err) != "delivery_criteria_changed" {
		t.Fatalf("a second edit on the earlier revision: %v", err)
	}
	for name, bad := range map[string][]CriterionInput{
		"two lines":      {{Text: "One\nTwo"}},
		"too long":       {{Text: strings.Repeat("x", store.MaxGafferCriterionText+1)}},
		"unknown id":     {{ID: request(9), Text: "Whose is this?"}},
		"none while due": {},
	} {
		if _, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, created.ID, "a", DeliveryCriteriaInput{CriteriaRevision: 2, Criteria: bad}); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "delivery_review" || len(p.Deliveries) != 0 || p.CriteriaRevision != 2 {
		t.Fatalf("pipeline after the refusals: %+v", p)
	}
}

// A new commit makes what was recorded about the last one history: nothing of
// it counts, and a decision made on the earlier commit is refused. A machine
// that cannot say which commit the work is at lets nothing be decided.
func TestANewCommitMakesEvidenceHistoricalAndRefusesTheOlderDecision(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	v = r.note(t, created.ID, v, 0, CriterionPassed, "Downloaded it.", 1)
	seen := decisionFor(v, "accept", 2)
	next := strings.Repeat("b", 40)
	head, reachable := next, true
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		if !reachable {
			return terminalproto.InspectResult{}, errors.New("offline")
		}
		return terminalproto.InspectResult{Repo: true, Head: head}, nil
	}
	r.starter.mu.Unlock()
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", seen); conflictCode(err) != "delivery_head_changed" {
		t.Fatalf("a decision on the earlier commit: %v", err)
	}
	now := r.review(t, created.ID)
	if now.Commit != next || now.Criteria[0].Status != CriterionUnverified || !now.Criteria[0].Evidence[0].Historical || now.Criteria[0].Evidence[0].Commit != fixedHead {
		t.Fatalf("review at the new commit: %+v", now.Criteria[0])
	}
	// An older machine reports no commit, and an offline one nothing at all.
	head = ""
	if got := r.review(t, created.ID); got.CommitState != "unverified" || got.CommitNote == "" || got.Criteria[0].Status != CriterionUnverified || !got.Criteria[0].Evidence[0].Unverified {
		t.Fatalf("a machine that reports no commit: %+v", got)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(now, "accept", 3)); conflictCode(err) != "delivery_head_unverified" {
		t.Fatalf("a decision with no commit reported: %v", err)
	}
	reachable = false
	if got := r.review(t, created.ID); got.CommitState != "unreachable" {
		t.Fatalf("an offline machine: %+v", got)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(now, "accept", 4)); conflictCode(err) != "delivery_head_unverified" {
		t.Fatalf("a decision with the machine offline: %v", err)
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; len(p.Deliveries) != 0 || p.State != "delivery_review" {
		t.Fatalf("nothing should have been decided: %+v", p)
	}
}

// A machine reads one GitHub view at a time and answers busy while another
// read runs, which a session list's background pull read can be. A delivery
// read asks again rather than calling the folder unreadable, so the person
// can still accept.
func TestADeliveryReadAsksAgainWhileTheMachineIsBusy(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	asked := 0
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		r.starter.mu.Lock()
		asked++
		n := asked
		r.starter.mu.Unlock()
		if n < 3 {
			return terminalproto.InspectResult{Reason: "busy"}, nil
		}
		return terminalproto.InspectResult{Repo: true, Head: fixedHead}, nil
	}
	r.starter.mu.Unlock()
	got := r.review(t, created.ID)
	if got.CommitState != commitVerified || got.Commit != fixedHead {
		t.Fatalf("a busy machine's later answer: %+v", got)
	}
	if asked != 3 {
		t.Fatalf("asked %d times, want 3", asked)
	}
}

// A GitHub check is evidence only as GitHub reports it now for the reviewed
// commit: passing is Passed, failing is Needs work, running or gone is
// Unverified, and a pull request at another commit proves nothing. A status
// that moved since the person looked refuses their decision.
func TestACheckIsReadFromGitHubForTheReviewedCommit(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	pullHead, state := fixedHead, "SUCCESS"
	r.starter.mu.Lock()
	r.starter.work = func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Head: fixedHead, Remote: "acme/billing"}
		if github {
			got.Pull = &terminalproto.InspectPull{Number: 12, URL: "https://github.com/acme/billing/pull/12", State: "OPEN", HeadOID: pullHead, Checks: []terminalproto.InspectCheck{{Name: "test", State: state, URL: "https://github.com/acme/billing/actions/runs/1"}}}
		}
		return got, nil
	}
	r.starter.mu.Unlock()
	v := r.review(t, created.ID)
	if v.Pull == nil || !v.Pull.AtHead || len(v.Checks) != 1 || v.Checks[0].Tone != "good" {
		t.Fatalf("pull request and checks: %+v %+v", v.Pull, v.Checks)
	}
	add := func(v DeliveryReviewView, in DeliveryEvidenceInput, n byte) (DeliveryReviewView, error) {
		in.RequestID, in.ReviewRevision, in.CriterionID = request(n), v.ReviewRevision, v.Criteria[0].ID
		return r.s.AddDeliveryEvidence(context.Background(), r.p.UserID, created.ID, "a", in)
	}
	if _, err := add(v, DeliveryEvidenceInput{Kind: "check", Name: "no-such-check"}, 1); err == nil {
		t.Fatal("a check GitHub does not report was accepted as evidence")
	}
	// The state is the machine's, whatever the request claims.
	v, err = add(v, DeliveryEvidenceInput{Kind: "check", Name: "test", Verdict: CriterionNeedsWork}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if ev := v.Criteria[0].Evidence[0]; v.Criteria[0].Status != CriterionPassed || ev.State != "SUCCESS" || ev.Verdict != CriterionPassed || ev.URL == "" {
		t.Fatalf("a passing check: %+v", v.Criteria[0])
	}
	seen := decisionFor(v, "accept", 3)
	state = "FAILURE"
	if got := r.review(t, created.ID); got.Criteria[0].Status != CriterionNeedsWork {
		t.Fatalf("a failed check: %+v", got.Criteria[0])
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", seen); conflictCode(err) != "delivery_changed" {
		t.Fatalf("a decision made while the check still passed: %v", err)
	}
	state = "IN_PROGRESS"
	if got := r.review(t, created.ID); got.Criteria[0].Status != CriterionUnverified {
		t.Fatalf("a running check: %+v", got.Criteria[0])
	}
	state, pullHead = "SUCCESS", strings.Repeat("c", 40)
	got := r.review(t, created.ID)
	if got.Criteria[0].Status != CriterionUnverified || !got.Criteria[0].Evidence[0].Unverified || got.Pull.AtHead || len(got.Checks) != 0 {
		t.Fatalf("a pull request at another commit: %+v %+v", got.Criteria[0], got.Pull)
	}
	if _, err := add(got, DeliveryEvidenceInput{Kind: "check", Name: "test"}, 4); err == nil {
		t.Fatal("a check of another commit was accepted as evidence")
	}
	// An artefact is a link inside the pipeline's own repository, nothing else.
	for _, bad := range []string{"http://github.com/acme/billing/actions/runs/1", "https://github.com/other/repo/actions/runs/1", "https://evil.example/acme/billing/x", "https://github.com/acme/billing/../../other/x", "https://user@github.com/acme/billing/x", "javascript:alert(1)",
		"https://github.com/acme/billing/%2e%2e/%2e%2e/attacker/repo", "https://github.com/acme/billing/.%2E/%2E%2E/attacker/repo/releases/download/x/evil.exe", "https://github.com/acme/billing%2f..%2fother/x", "https://github.com/acme/billing/./x", "https://github.com/acme/billing\\..\\x"} {
		if _, err := add(got, DeliveryEvidenceInput{Kind: "artefact", Verdict: CriterionPassed, URL: bad}, 5); err == nil {
			t.Fatalf("artefact link %q was accepted", bad)
		}
	}
	linked, err := add(got, DeliveryEvidenceInput{Kind: "artefact", Verdict: CriterionPassed, URL: "https://github.com/acme/billing/actions/runs/7/artifacts/9"}, 6)
	if err != nil {
		t.Fatal(err)
	}
	if last := linked.Criteria[0].Evidence[len(linked.Criteria[0].Evidence)-1]; last.Kind != "artefact" || last.URL == "" {
		t.Fatalf("artefact evidence: %+v", last)
	}
	// The check is still unverifiable, so the criterion is not passed on the link alone.
	if linked.Criteria[0].Status != CriterionUnverified {
		t.Fatalf("status with an unverifiable check: %+v", linked.Criteria[0])
	}
}

// Sending a delivery back records the decision and starts the chosen stage
// again, telling its agent the criteria that need work with the reviewer's
// note on each, the ones nobody verified, and the reviewer's notes. The work
// then comes back for review, and its earlier acceptance does not carry over.
func TestSendingADeliveryBackCarriesTheFailedCriteriaAndNotesIntoRework(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	// Nothing to go on: no notes and no criterion that needs work.
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "send_back", 1)); err == nil {
		t.Fatal("a delivery was sent back with no reason")
	}
	v = r.note(t, created.ID, v, 1, CriterionNeedsWork, "Refunds show three decimal places.", 2)
	in := decisionFor(v, "send_back", 3)
	in.Notes = "Check the refund path before sending it back to me."
	in.Stage = "plan"
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in); err == nil {
		t.Fatal("a delivery was sent back to a stage the pipeline does not have")
	}
	in.Stage = ""
	launches := len(r.starter.asked())
	_, after, decision, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in)
	if err != nil || !recorded {
		t.Fatalf("send back: %v", err)
	}
	if decision.Decision != "send_back" || decision.Stage != "code" || len(decision.Failed) != 1 || decision.Failed[0] != v.Criteria[1].ID || decision.Commit != fixedHead || decision.Notes != in.Notes || after.Open {
		t.Fatalf("recorded: %+v", decision)
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 0 && p.ConversationID != ""
	})
	asked := r.starter.asked()
	if len(asked) != launches+1 || again.DeliveryAccepted {
		t.Fatalf("rework: %+v launches=%d", again, len(asked))
	}
	prompt := asked[len(asked)-1].Prompt
	for _, want := range []string{"This stage is being done again", "Sent back from the person's delivery review of commit " + fixedHead[:12], "These acceptance criteria need work: 2. Amounts keep two decimal places. (reviewer: Refunds show three decimal places.)", "These were not verified, so show how each is met: 1. The export downloads as CSV.", "The reviewer's notes: Check the refund path before sending it back to me."} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("the rework prompt lacks %q:\n%s", want, prompt)
		}
	}
	// The rework is delivered at a new commit: the earlier note is history and the review is open again.
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{Repo: true, Head: strings.Repeat("d", 40)}, nil
	}
	r.starter.mu.Unlock()
	back := toReview(t, r, created.ID)
	if back.DeliveryAccepted || len(back.Deliveries) != 1 {
		t.Fatalf("back for review: %+v", back)
	}
	second := r.review(t, created.ID)
	if !second.Open || second.Criteria[1].Status != CriterionUnverified || !second.Criteria[1].Evidence[0].Historical || len(second.Decisions) != 1 {
		t.Fatalf("second review: %+v", second)
	}
	// The person's plain send-back also clears an acceptance.
	second = r.evidenced(t, created.ID, second, 200)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(second, "accept", 4)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && p.DeliveryAccepted })
	if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "test", "Run the slow suite too."); err != nil {
		t.Fatal(err)
	}
	if p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 }); p.DeliveryAccepted {
		t.Fatalf("an acceptance survived a send-back: %+v", p)
	}
}

// Another account, a disabled or read-only one, a pipeline the outcome does
// not have and a criterion of another pipeline are all refused, on every
// route, and say nothing about what exists.
func TestADeliveryReviewIsItsOwnersAndItsPipelinesOnly(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions = append(in.Sessions, OutcomeSession{Title: "Export button", Prompt: "Add the export button.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}}, Criteria: []string{"The button is on the billing page."}})
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	other, err := r.st.CreateUser("reviewer-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := r.st.CreateUser("reviewer-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for name, uid := range map[string]int64{"another account": other.ID, "a read-only account": viewer.ID} {
		if _, err := r.s.DeliveryReview(ctx, uid, created.ID, "a"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s read the review: %v", name, err)
		}
		if _, err := r.s.SetDeliveryCriteria(ctx, uid, created.ID, "a", DeliveryCriteriaInput{CriteriaRevision: 1, Criteria: []CriterionInput{{Text: "Mine now."}}}); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s edited the criteria: %v", name, err)
		}
		if _, err := r.s.AddDeliveryEvidence(ctx, uid, created.ID, "a", DeliveryEvidenceInput{RequestID: request(1), ReviewRevision: v.ReviewRevision, CriterionID: v.Criteria[0].ID, Kind: "note", Verdict: CriterionPassed, Text: "Looks fine."}); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s added evidence: %v", name, err)
		}
		if _, _, _, _, err := r.s.DecideDelivery(ctx, uid, created.ID, "a", decisionFor(v, "accept", 2)); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s decided the delivery: %v", name, err)
		}
	}
	// A key the outcome does not have, and an outcome that does not exist.
	if _, err := r.s.DeliveryReview(ctx, r.p.UserID, created.ID, "z"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a pipeline of another outcome: %v", err)
	}
	if _, _, _, _, err := r.s.DecideDelivery(ctx, r.p.UserID, request(7), "a", decisionFor(v, "accept", 2)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an outcome that does not exist: %v", err)
	}
	// A criterion of the other pipeline is not this pipeline's.
	theirs := mustOutcome(t, r, created.ID).Sessions[1].Criteria[0].ID
	if _, err := r.s.AddDeliveryEvidence(ctx, r.p.UserID, created.ID, "a", DeliveryEvidenceInput{RequestID: request(3), ReviewRevision: v.ReviewRevision, CriterionID: theirs, Kind: "note", Verdict: CriterionPassed, Text: "Wrong pipeline."}); err == nil {
		t.Fatal("evidence was recorded against another pipeline's criterion")
	}
	// The owner made read-only after looking can decide nothing either.
	if err := r.st.UpdateUserRole(r.p.UserID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := r.s.DecideDelivery(ctx, r.p.UserID, created.ID, "a", decisionFor(v, "accept", 5)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a read-only owner decided the delivery: %v", err)
	}
	if _, err := r.s.DeliveryReview(ctx, r.p.UserID, created.ID, "a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a read-only owner read the review: %v", err)
	}
	// The owner disabled after looking can decide nothing.
	if err := r.st.SetUserDisabled(r.p.UserID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := r.s.DecideDelivery(ctx, r.p.UserID, created.ID, "a", decisionFor(v, "accept", 4)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a disabled account decided the delivery: %v", err)
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; len(p.Deliveries) != 0 || len(p.Evidence) != 0 || p.CriteriaRevision != 1 {
		t.Fatalf("something was written: %+v", p)
	}
}

// A pipeline set to merge by itself still stops for the delivery review, and
// merges once the delivery is accepted. One with no merge stage stops before
// it is called done. Gaffer, given the outcome's decisions, accepts nothing.
func TestTheDeliveryReviewHoldsWhateverDecidesTheMerge(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	auto := deliveryInput(r, true)
	auto.Automation = true
	created, err := r.s.CreateOutcome(r.p.UserID, auto)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	time.Sleep(80 * time.Millisecond)
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "delivery_review" || len(r.starter.asked()) != 3 {
		t.Fatalf("an auto-merge pipeline did not wait for its review: %+v", p)
	}
	v := r.evidenced(t, created.ID, r.review(t, created.ID), 200)
	if v.Next != "merge" {
		t.Fatalf("what accepting leads to: %q", v.Next)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })

	plain := deliveryInput(r, false)
	plain.Sessions[0].Stages = plain.Sessions[0].Stages[:2]
	second, err := r.s.CreateOutcome(r.p.UserID, plain)
	if err != nil {
		t.Fatal(err)
	}
	waiting := toReview(t, r, second.ID)
	if waiting.Stage != 2 || waiting.Stages[2].State != "done" || waiting.Stages[2].Kind != "verify" {
		t.Fatalf("waiting at the end: %+v", waiting)
	}
	end := r.review(t, second.ID)
	if end.Next != "done" || strings.Join(end.Stages, ",") != "code,test" {
		t.Fatalf("review at the end: %+v", end)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, second.ID, "a", decisionFor(r.evidenced(t, second.ID, end, 210), "accept", 2)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, second.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
}

// Criteria belong to a pipeline with stages, within their limits.
func TestCriteriaAreCheckedWhenThePlanIsApproved(t *testing.T) {
	r := outcomeFixture(t)
	many := make([]string, store.MaxGafferCriteria+1)
	for i := range many {
		many[i] = "Criterion " + string(rune('a'+i))
	}
	for name, criteria := range map[string][]string{"too many": many, "too long": {strings.Repeat("x", store.MaxGafferCriterionText+1)}, "two lines": {"One\nTwo"}} {
		in := deliveryInput(r, false)
		in.Sessions[0].Criteria = criteria
		if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil {
			t.Fatalf("%s: approved", name)
		}
	}
	in := r.in
	in.Sessions[0].Criteria = []string{"It works."}
	if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil {
		t.Fatal("criteria were accepted for a session with no stages")
	}
	// A pipeline that only merges has no work to review or send back to.
	only := deliveryInput(r, false)
	only.Sessions[0].Stages = []OutcomeStageInput{{Kind: "merge", Tool: "opencode"}}
	if _, err := r.s.CreateOutcome(r.p.UserID, only); err == nil {
		t.Fatal("criteria were accepted for a pipeline whose only stage is the merge")
	}
	if r.starter.sessions() != 0 {
		t.Fatal("a refused plan started a session")
	}
}

// Jobs of a matrix share a name. Evidence that names them reads as the worst
// of them: one failure is Needs work, and one still running is not a pass.
func TestChecksThatShareANameReadAsTheWorstOfThem(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	states := []string{"FAILURE", "SUCCESS"}
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		pull := &terminalproto.InspectPull{Number: 3, URL: "https://github.com/acme/billing/pull/3", State: "OPEN", HeadOID: fixedHead}
		for _, state := range states {
			pull.Checks = append(pull.Checks, terminalproto.InspectCheck{Name: "test", State: state})
		}
		return terminalproto.InspectResult{Repo: true, Head: fixedHead, Remote: "acme/billing", Pull: pull}, nil
	}
	r.starter.mu.Unlock()
	v := r.review(t, created.ID)
	v, err = r.s.AddDeliveryEvidence(context.Background(), r.p.UserID, created.ID, "a", DeliveryEvidenceInput{RequestID: request(1), ReviewRevision: v.ReviewRevision, CriterionID: v.Criteria[0].ID, Kind: "check", Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if v.Criteria[0].Status != CriterionNeedsWork {
		t.Fatalf("a failed job hidden by a passing one of the same name: %+v", v.Criteria[0])
	}
	// The name is offered once, in the state evidence of it would read.
	if len(v.Checks) != 1 || v.Checks[0].Name != "test" || v.Checks[0].Tone != "bad" {
		t.Fatalf("checks offered: %+v", v.Checks)
	}
	states = []string{"SUCCESS", "IN_PROGRESS", "SUCCESS"}
	if got := r.review(t, created.ID); got.Criteria[0].Status != CriterionUnverified {
		t.Fatalf("a running job hidden by passing ones: %+v", got.Criteria[0])
	}
	states = []string{"SUCCESS", "SKIPPED"}
	if got := r.review(t, created.ID); got.Criteria[0].Status != CriterionPassed {
		t.Fatalf("every job passed: %+v", got.Criteria[0])
	}
	// The same evidence request with other content is not answered as recorded.
	if _, err := r.s.AddDeliveryEvidence(context.Background(), r.p.UserID, created.ID, "a", DeliveryEvidenceInput{RequestID: request(1), ReviewRevision: v.ReviewRevision, CriterionID: v.Criteria[1].ID, Kind: "check", Name: "test"}); conflictCode(err) != "delivery_request_reused" {
		t.Fatalf("an evidence request reused for another criterion: %v", err)
	}
}

// The merge is not a stage to do again: a delivery is sent back to work that
// was done, by default the last such stage where there was no code stage. The
// person's plain send-back and an MCP client's cannot end a review unrecorded.
func TestADeliveryIsSentBackToWorkThatWasDoneNeverToTheMerge(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "test", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	if strings.Join(v.Stages, ",") != "test" || v.DefaultStage != "test" {
		t.Fatalf("stages offered: %v default %q", v.Stages, v.DefaultStage)
	}
	if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "test", "Skip the review."); err == nil {
		t.Fatal("a plain send-back ended a delivery review with no decision recorded")
	}
	back := decisionFor(v, "send_back", 1)
	back.Notes, back.Stage = "Run it against last month's data.", "merge"
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", back); err == nil {
		t.Fatal("a delivery was sent back to its merge stage")
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "delivery_review" || len(p.Deliveries) != 0 {
		t.Fatalf("after the refusals: %+v", p)
	}
	back.Stage = ""
	_, _, decision, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", back)
	if err != nil || decision.Stage != "test" {
		t.Fatalf("send back with no stage named: %+v %v", decision, err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 0 })
}

// What merges is what was accepted. A commit that arrives after the
// acceptance was never reviewed: when the merge is approved the delivery
// comes back for review, and the approval does not carry over.
func TestACommitAfterAcceptanceBringsTheDeliveryBackBeforeItMerges(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	later := strings.Repeat("e", 40)
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{Repo: true, Head: later}, nil
	}
	r.starter.mu.Unlock()
	launches := len(r.starter.asked())
	r.approveMerge(t, created.ID)
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
	time.Sleep(60 * time.Millisecond)
	if again.DeliveryAccepted || again.MergeApproved || len(r.starter.asked()) != launches || !strings.Contains(again.Note, "changed after you accepted") {
		t.Fatalf("back for review: %+v launches=%d", again, len(r.starter.asked())-launches)
	}
	v := r.review(t, created.ID)
	if !v.Open || v.Accepted || v.Commit != later || len(v.Decisions) != 1 {
		t.Fatalf("the review of the new commit: %+v", v)
	}
	// Accepted again at the commit that is there, the merge waits for its own approval again, then starts. The
	// evidence of the earlier commit no longer counts, so it is noted again.
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, v, 210), "accept", 2)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && !p.MergeApproved })
	r.approveMerge(t, created.ID)
	merging := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	// The merge has started: criteria reworded now could not be enforced, so they are refused.
	edit := DeliveryCriteriaInput{CriteriaRevision: merging.CriteriaRevision, Criteria: []CriterionInput{{ID: merging.Criteria[0].ID, Text: "Something else entirely."}}}
	if _, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, created.ID, "a", edit); err == nil {
		t.Fatal("criteria were edited while the merge stage was running")
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.CriteriaRevision != merging.CriteriaRevision || !p.DeliveryAccepted {
		t.Fatalf("after the refused edit: %+v", p)
	}
}

// The merge session pushes a commit nobody accepted, merges it and ends before
// it hands over. Tried again, the merge is not made again, and what merged is
// not called accepted: the delivery goes back to the person. Accepted at the
// merged commit, the pipeline finishes with no merge session started.
func TestAMergeOfACommitNobodyAcceptedGoesBackForReview(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.approveMerge(t, created.ID)
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	later := strings.Repeat("e", 40)
	r.starter.mu.Lock()
	r.starter.work = func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: later}
		if github {
			got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "MERGED", MergedAt: time.Now().UnixMilli(), HeadOID: later}
		}
		return got, nil
	}
	r.starter.mu.Unlock()
	r.endSession(t, merge.SessionID, false)
	launches := len(r.starter.asked())
	r.retry(t, created.ID)
	back := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
	r.startsNothingMore(t, launches)
	if back.DeliveryAccepted || back.MergeApproved || !strings.Contains(back.Note, "had not accepted") {
		t.Fatalf("back for review: %+v", back)
	}
	v := r.review(t, created.ID)
	if v.Commit != later {
		t.Fatalf("the review of what merged: %+v", v)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, v, 210), "accept", 2)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	r.startsNothingMore(t, launches)
}

// The merge stage is told the one commit it may merge, and so is the goal its
// work is reviewed against, or a stage that rightly stopped would be sent on.
// With nothing accepted there is no commit to name.
func TestTheMergeStageIsToldTheAcceptedCommit(t *testing.T) {
	item := store.GafferOutcomeSession{Title: "Export API", Prompt: strings.Repeat("Build the export. ", 2000), DeliveryAccepted: true, Stages: []store.GafferOutcomeStage{{Kind: "code", State: "done"}, {Kind: "merge"}},
		Deliveries: []store.GafferDeliveryDecision{{Decision: "accept", Commit: strings.Repeat("d", 40)}, {Decision: "accept", Commit: fixedHead}}}
	want := "--match-head-commit " + fixedHead
	if prompt, ok := stagePrompt(store.GafferOutcome{}, item, 1); !ok || len(prompt) > MaxOutcomePromptBytes || !strings.Contains(prompt, want) {
		t.Fatalf("the merge stage's prompt: …%q", prompt[max(0, len(prompt)-600):])
	}
	if prompt, _ := stagePrompt(store.GafferOutcome{}, item, 0); strings.Contains(prompt, "--match-head-commit") {
		t.Fatal("the code stage was told how to merge")
	}
	item.DeliveryAccepted = false
	if prompt, _ := stagePrompt(store.GafferOutcome{}, item, 1); strings.Contains(prompt, "--match-head-commit") {
		t.Fatal("a merge with nothing accepted was given a commit")
	}
	goal := StageGoal(strings.Repeat("o", 4000), strings.Repeat("t", 400), store.GafferOutcomeStage{Kind: "merge"}) + pinnedMerge(fixedHead)
	if len(goal) > store.MaxGafferGoalBytes {
		t.Fatalf("a merge goal of %d bytes is refused", len(goal))
	}
}

// A commit arrives after the merge was approved and its session started. When
// that session hands over, what GitHub has is compared with what was accepted:
// another commit, or a pull request not merged at all, goes back to the person,
// and only the accepted commit merged finishes the pipeline. A merge that cannot be read says so.
func TestAMergeStageThatHandsOverAtAnotherCommitGoesBackForReview(t *testing.T) {
	other := strings.Repeat("e", 40)
	for name, c := range map[string]struct {
		local, pull string
		merged      bool
		unread      bool
		state, note string
	}{
		"merged as accepted":                   {fixedHead, fixedHead, true, false, "done", "Every stage is done."},
		"merged at a commit pushed by others":  {fixedHead, other, true, false, "delivery_review", "cannot be accepted here"},
		"merged at a commit the session added": {other, other, true, false, "delivery_review", "had not accepted"},
		"stopped at another commit":            {other, other, false, false, "delivery_review", "changed after you accepted"},
		"stopped with others' commit":          {fixedHead, other, false, false, "delivery_review", "changed after you accepted"},
		"stopped at the accepted commit":       {fixedHead, fixedHead, false, false, "delivery_review", "ended without merging"},
		"GitHub could not be asked":            {fixedHead, "", false, true, "done", "could not check which commit"},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			gh := &shipPull{local: fixedHead, pr: fixedHead, check: "SUCCESS"}
			r.starter.mu.Lock()
			r.starter.work = gh.read
			r.starter.mu.Unlock()
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
			if err != nil {
				t.Fatal(err)
			}
			toReview(t, r, created.ID)
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
				t.Fatal(err)
			}
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
			r.approveMerge(t, created.ID)
			merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
			launches := len(r.starter.asked())
			gh.set(func(p *shipPull) { p.local, p.pr, p.merged = c.local, c.pull, c.merged })
			if c.unread {
				r.starter.mu.Lock()
				r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
					return terminalproto.InspectResult{Repo: true, Remote: "acme/billing", Head: fixedHead, Reason: "github_unavailable"}, nil
				}
				r.starter.mu.Unlock()
			}
			r.s.stageHandedOver(r.p.UserID, merge.ConversationID, "The merge stage is finished.", "gaffer")
			got := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" || p.State == "delivery_review" })
			r.startsNothingMore(t, launches)
			if got.State != c.state || !strings.Contains(got.Note, c.note) {
				t.Fatalf("the pipeline: %s %q", got.State, got.Note)
			}
			if got.State == "done" {
				return
			}
			if got.DeliveryAccepted || got.MergeApproved {
				t.Fatalf("the acceptance and the approval outlived the commit: %+v", got)
			}
			if c.local != c.pull {
				return
			}
			// Accepted at the commit it is at now, what merged is finished with
			// no merge made again, and what did not merge waits for its approval
			// and gets a merge session of its own.
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 210), "accept", 2)); err != nil {
				t.Fatal(err)
			}
			if c.merged {
				r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
				r.startsNothingMore(t, launches)
				return
			}
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
			r.startsNothingMore(t, launches)
			r.approveMerge(t, created.ID)
			again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
			asked := r.starter.asked()
			if again.SessionID == merge.SessionID || len(asked) != launches+1 || !strings.Contains(asked[launches].Prompt, "--match-head-commit "+c.pull) {
				t.Fatalf("the merge asked for again: %+v launches=%d", again, len(asked))
			}
		})
	}
}

// Just before an accepted delivery merges, GitHub is asked about its pull
// request. One that a check, a review thread, a reviewer or a conflict with
// its base branch holds back goes back to the code stage with every reason
// named; one at another commit, or one GitHub cannot be asked about, goes back
// to the person. Neither starts a merge session. A check still running, or
// GitHub not yet saying whether there is a conflict, makes the merge wait, the
// acceptance standing. A pull request with nothing against it merges.
func TestThePullRequestIsCheckedOnGitHubJustBeforeTheMerge(t *testing.T) {
	pull := func(change func(*terminalproto.InspectPull)) func(string, bool) (terminalproto.InspectResult, error) {
		return func(_ string, github bool) (terminalproto.InspectResult, error) {
			got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
			if !github {
				return got, nil
			}
			p := &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: fixedHead,
				Checks:  []terminalproto.InspectCheck{{Name: "test", State: "SUCCESS"}, {Name: "lint", State: "SUCCESS"}, {Name: "docs", State: "SKIPPED"}},
				Threads: &terminalproto.InspectThreads{Resolved: 2}, Reviews: &terminalproto.InspectReviews{Approved: 1}, DetailKnown: true}
			change(p)
			got.Pull = p
			return got, nil
		}
	}
	unread := func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
		if github {
			got.Reason = "github_unavailable"
		}
		return got, nil
	}
	running := func(p *terminalproto.InspectPull) { p.Checks[1].State = "IN_PROGRESS" }
	conflicts := func(p *terminalproto.InspectPull) { p.Mergeable, p.Base = "CONFLICTING", "main" }
	for _, tc := range []struct {
		name, note string
		work       func(string, bool) (terminalproto.InspectResult, error)
		also       []string
		wait       bool
	}{
		// What the worker can put right is sent back to the code stage (4D-2); anything else goes to the person.
		{"nothing against it", "", pull(func(*terminalproto.InspectPull) {}), nil, false},
		{"a check still running", "Waiting for the check “lint” to finish", pull(running), nil, true},
		{"everything against it", "the checks “lint” and “test” fail", pull(func(p *terminalproto.InspectPull) {
			p.Checks[0].State, p.Checks[1].State, p.Threads.Open, p.Reviews.ChangesRequested = "FAILURE", "TIMED_OUT", 2, 1
		}), []string{"2 review threads open", "a reviewer asked for changes"}, false},
		{"a check running and a thread open", "review thread open", pull(func(p *terminalproto.InspectPull) { running(p); p.Threads.Open = 1 }), nil, false},
		{"at another commit", "not at the commit you accepted", pull(func(p *terminalproto.InspectPull) { p.HeadOID = strings.Repeat("e", 40) }), nil, false},
		{"a check failing", "“test” fails", pull(func(p *terminalproto.InspectPull) {
			p.Checks = append(p.Checks, terminalproto.InspectCheck{Name: "test", State: "FAILURE"})
		}), nil, false},
		{"a thread open", "review thread open", pull(func(p *terminalproto.InspectPull) { p.Threads.Open = 1 }), nil, false},
		{"changes requested", "asked for changes", pull(func(p *terminalproto.InspectPull) { p.Reviews.ChangesRequested = 1 }), nil, false},
		{"changes requested, counts not read", "asked for changes", pull(func(p *terminalproto.InspectPull) { p.Reviews, p.Threads, p.Review = nil, nil, "CHANGES_REQUESTED" }), nil, false},
		{"GitHub unreadable", "could not be asked", unread, nil, false},
		{"mergeable", "", pull(func(p *terminalproto.InspectPull) { p.Mergeable = "MERGEABLE" }), nil, false},
		{"a conflict", "conflicts with its base branch “main”", pull(conflicts), nil, false},
		{"a conflict, its base not given", "conflicts with its base branch.", pull(func(p *terminalproto.InspectPull) { p.Mergeable = "CONFLICTING" }), nil, false},
		// GitHub starts no checks on a pull request that conflicts, so one is never waited for.
		{"a conflict and a check running", "conflicts with its base branch", pull(func(p *terminalproto.InspectPull) { running(p); conflicts(p) }), nil, false},
		{"a conflict and a check failing", "conflicts with its base branch", pull(func(p *terminalproto.InspectPull) { conflicts(p); p.Checks[0].State = "FAILURE" }), []string{"“test” fails"}, false},
		{"a conflict on a draft", "conflicts with its base branch", pull(func(p *terminalproto.InspectPull) { conflicts(p); p.Draft = true }), nil, false},
		{"a conflict with auto-merge on", "Auto-merge is on for it, so GitHub could merge the fix before you review it: turn auto-merge off on GitHub first.", pull(func(p *terminalproto.InspectPull) { conflicts(p); p.AutoMerge = true }), nil, false},
		{"a conflict, not known whether auto-merge is on", "could not read whether auto-merge is on for it.", pull(func(p *terminalproto.InspectPull) { conflicts(p); p.Reviews, p.Threads = nil, nil }), nil, false},
		{"a conflict at another commit", "not at the commit you accepted", pull(func(p *terminalproto.InspectPull) { conflicts(p); p.HeadOID = strings.Repeat("e", 40) }), nil, false},
		{"a conflict not worked out yet", "Waiting for GitHub to say whether the pull request conflicts", pull(func(p *terminalproto.InspectPull) { p.Mergeable = "UNKNOWN" }), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
			if err != nil {
				t.Fatal(err)
			}
			toReview(t, r, created.ID)
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
				t.Fatal(err)
			}
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
			r.starter.mu.Lock()
			r.starter.work = tc.work
			r.starter.mu.Unlock()
			launches := len(r.starter.asked())
			r.approveMerge(t, created.ID)
			if tc.note == "" {
				r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
				return
			}
			if tc.wait {
				held := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, tc.note) })
				r.startsNothingMore(t, launches)
				if held.State == "delivery_review" || !held.DeliveryAccepted || !held.MergeApproved {
					t.Fatalf("a running check undid the acceptance: %+v", held)
				}
				// Once it passes, the merge goes ahead on the acceptance that stood.
				r.starter.mu.Lock()
				r.starter.work = pull(func(*terminalproto.InspectPull) {})
				r.starter.mu.Unlock()
				r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
				return
			}
			if strings.HasSuffix(tc.name, "at another commit") || tc.name == "GitHub unreadable" || strings.Contains(tc.name, "auto-merge") {
				back := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
				r.startsNothingMore(t, launches)
				if back.DeliveryAccepted || back.MergeApproved || back.SendBacks != 0 || !strings.Contains(back.Note, tc.note) {
					t.Fatalf("back for review: %+v", back)
				}
				return
			}
			back := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 0 })
			last := back.Deliveries[len(back.Deliveries)-1]
			if back.DeliveryAccepted || back.MergeApproved || back.SendBacks != 1 || back.SendBackLog[0].By != "gate" || last.Decision != "send_back" || last.ByName != mergeGateName || last.Stage != "code" {
				t.Fatalf("not sent back by the gate: %+v", back)
			}
			asked := r.starter.asked()
			prompt := asked[len(asked)-1].Prompt
			if len(asked) != launches+1 || !strings.Contains(prompt, "Sent back from the merge gate of commit "+fixedHead[:12]) || !strings.Contains(strings.ToLower(prompt), strings.ToLower(tc.note)) {
				t.Fatalf("the code stage was not told why (%d launches): %q", len(asked)-launches, prompt)
			}
			if told := strings.Contains(prompt, conflictHowWords); told != strings.HasPrefix(tc.name, "a conflict") {
				t.Fatalf("told how to resolve a conflict: %v: %q", told, prompt)
			}
			for _, also := range append(tc.also, tc.note) {
				if !strings.Contains(strings.ToLower(last.Notes), strings.ToLower(also)) {
					t.Fatalf("the decision leaves out %q: %q", also, last.Notes)
				}
			}
		})
	}
}

// A merge waiting for a check holds back only its own pipeline: another
// pipeline of the same outcome whose stage hands over meanwhile moves on.
func TestAMergeWaitingForAChecksLetsTheOtherPipelinesMoveOn(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions = append(in.Sessions, OutcomeSession{Title: "Export button", Prompt: "Add the export button.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "test", Tool: "opencode"}}})
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.starter.mu.Lock()
	r.starter.work = func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
		if github {
			got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: fixedHead,
				Checks:  []terminalproto.InspectCheck{{Name: "test", State: "IN_PROGRESS"}},
				Threads: &terminalproto.InspectThreads{}, Reviews: &terminalproto.InspectReviews{}, DetailKnown: true}
		}
		return got, nil
	}
	r.starter.mu.Unlock()
	r.approveMerge(t, created.ID)
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "Waiting for the check") })
	other := mustOutcome(t, r, created.ID).Sessions[1]
	if other.State != "following" || other.Stage != 0 || other.ConversationID == "" {
		t.Fatalf("the other pipeline: %+v", other)
	}
	r.s.stageHandedOver(r.p.UserID, other.ConversationID, "The code stage is finished.", "gaffer")
	deadline := time.Now().Add(15 * time.Second)
	for {
		o := mustOutcome(t, r, created.ID)
		if p := o.Sessions[1]; p.State == "following" && p.Stage == 1 {
			if held := o.Sessions[0]; held.State == "delivery_review" || !held.MergeApproved {
				t.Fatalf("the waiting merge: %+v", held)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the other pipeline waited on this one's check: %+v", o.Sessions[1])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Ten criteria at their longest, a full handover and a delivery sent back
// with long notes still fit a stage's prompt with every criterion and the
// stage's boundary in it: the handover gives way, not they.
func TestEveryCriterionAndTheBoundarySurviveALongHandover(t *testing.T) {
	item := store.GafferOutcomeSession{Title: "Export API", Prompt: strings.Repeat("Build the export. ", 300), Stages: []store.GafferOutcomeStage{
		{Kind: "code", State: "done", Summary: strings.Repeat("h", maxHandoverBytes)},
		{Kind: "test", SentBack: strings.Repeat("s", maxDeliverySentBackBytes)},
		{Kind: "merge"},
	}}
	for i := 0; i < store.MaxGafferCriteria; i++ {
		item.Criteria = append(item.Criteria, store.GafferCriterion{ID: request(byte(i)), Text: "Criterion " + string(rune('A'+i)) + " " + strings.Repeat("x", store.MaxGafferCriterionText-12), Revision: 1})
	}
	prompt, _ := stagePrompt(store.GafferOutcome{Objective: "Ship it."}, item, 1)
	if len(prompt) > MaxOutcomePromptBytes || !strings.HasSuffix(prompt, "Do not merge.") || !strings.Contains(prompt, "This stage is finished when you have left") {
		t.Fatalf("prompt of %d bytes lost its boundary: …%q", len(prompt), prompt[len(prompt)-200:])
	}
	for i, c := range item.Criteria {
		if !strings.Contains(prompt, c.Text) {
			t.Fatalf("criterion %d was cut from the prompt", i+1)
		}
	}
}

// A folder reet knows is a repository is never decided without a commit: a
// machine that calls it "not a repository" could not read its Git. Only a
// project that is not a repository is decided with none.
func TestOnlyAProjectThatIsNotARepositoryIsDecidedWithoutACommit(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.starter.mu.Lock()
	r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{Reason: "not_repo"}, nil
	}
	r.starter.mu.Unlock()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	if v.CommitState != "unverified" || v.CommitNote == "" {
		t.Fatalf("a repository read as not one: %+v", v)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 1)); conflictCode(err) != "delivery_head_unverified" {
		t.Fatalf("a decision with no commit on a repository: %v", err)
	}
	plain, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/notes", Name: "notes"})
	if err != nil {
		t.Fatal(err)
	}
	in := deliveryInput(r, false)
	in.ProjectID = plain.ID
	second, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, second.ID)
	n := r.review(t, second.ID)
	if n.CommitState != "none" || n.Commit != "" {
		t.Fatalf("a folder that is not a repository: %+v", n)
	}
	n = r.note(t, second.ID, n, 0, CriterionPassed, "Read the notes.", 2)
	if n.Criteria[0].Status != CriterionPassed {
		t.Fatalf("evidence with no commit: %+v", n.Criteria[0])
	}
	_, _, decision, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, second.ID, "a", decisionFor(r.evidenced(t, second.ID, n, 200), "accept", 3))
	if err != nil || decision.Commit != "" {
		t.Fatalf("decision with no commit: %+v %v", decision, err)
	}
}

// A delivery is sent back to a custom stage by its name, and a name that is
// neither a built-in kind nor one of the pipeline's stages is refused.
func TestADeliveryIsSentBackToACustomStageByItsName(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions[0].Pathway = &store.GafferPathwayRef{ID: "pathway-1", Name: "Careful"}
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: CustomStage, Name: "Audit", Prompt: "Audit the logging.", Tool: "opencode"}, {Kind: "pr", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	back := decisionFor(r.review(t, created.ID), "send_back", 1)
	back.Notes, back.Stage = "Audit the error paths too.", "Zed"
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", back); err == nil {
		t.Fatal("a delivery was sent back to a stage the pipeline does not have")
	}
	back.Stage = "Audit"
	_, _, decision, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", back)
	if err != nil || decision.Stage != "Audit" {
		t.Fatalf("send back to the custom stage: %+v %v", decision, err)
	}
}

// A pipeline with criteria is checked by a verify stage of its own, after the
// work and before the merge, once; one without criteria is not.
func TestAPipelineWithCriteriaGetsOneVerifyStageBeforeItsMerge(t *testing.T) {
	kinds := func(stages []OutcomeStageInput) string {
		var out []string
		for _, st := range stages {
			out = append(out, st.Kind)
		}
		return strings.Join(out, ",")
	}
	of := func(list ...string) []OutcomeStageInput {
		var out []OutcomeStageInput
		for _, k := range list {
			out = append(out, OutcomeStageInput{Kind: k})
		}
		return out
	}
	for _, c := range []struct {
		in       []OutcomeStageInput
		criteria bool
		want     string
	}{
		{of("code", "test", "merge"), true, "code,test,verify,merge"},
		{of("code", "pr", "babysit"), true, "code,pr,babysit,verify"},
		{of("code", "verify", "merge"), true, "code,verify,merge"},
		{of("code", "test", "merge"), false, "code,test,merge"},
		{of("merge"), true, "merge"},
	} {
		in := slices.Clone(c.in)
		if got := kinds(WithVerifyStage(c.in, c.criteria)); got != c.want {
			t.Errorf("%s with criteria %v: %s, want %s", kinds(c.in), c.criteria, got, c.want)
		}
		if kinds(in) != kinds(c.in) {
			t.Errorf("the plan's own stages were changed: %s", kinds(c.in))
		}
	}
	for order, ok := range map[string]bool{"code,pr,verify,merge": true, "code,pr,verify,custom,merge": true, "verify,code": false, "code,verify,pr,merge": false, "code,verify,verify": false} {
		if why := validPathwayOrder(strings.Split(order, ",")); (why == "") != ok {
			t.Errorf("%s: %q", order, why)
		}
	}
	// A delivery is never sent back to its verify stage, nor offered it.
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	if got := created.Sessions[0].Stages; len(got) != 4 || got[2].Kind != "verify" || got[2].Tier != "heavy" {
		t.Fatalf("stages approved: %+v", got)
	}
	toReview(t, r, created.ID)
	launches := r.starter.asked()
	if last := launches[len(launches)-1].Prompt; !strings.Contains(last, "the verify stage. Check the finished work against each acceptance criterion") || !strings.Contains(last, "1. The export downloads as CSV.") {
		t.Fatalf("verify stage prompt: %q", last)
	}
	if v := r.review(t, created.ID); strings.Join(v.Stages, ",") != "code,test" || v.DefaultStage != "code" {
		t.Fatalf("send-back stages: %v default %q", v.Stages, v.DefaultStage)
	}
}

// A verify stage's verdicts are kept only when each names one criterion, once,
// with a verdict and a note; the handover never fails over the rest.
func TestVerifyVerdictsAreReadOnePerCriterion(t *testing.T) {
	call := func(args string) elicore.ToolCall {
		return elicore.ToolCall{ID: "h", Name: "hand_over", Arguments: json.RawMessage(args)}
	}
	got := handOverVerdicts(call(`{"summary":"x","verdicts":[
		{"criterion":1,"verdict":"passed","note":"  Ran   the export. "},
		{"criterion":1,"verdict":"needs_work","note":"again"},
		{"criterion":3,"verdict":"passed","note":"no such criterion"},
		{"criterion":2,"verdict":"great","note":"not a verdict"},
		{"criterion":2,"verdict":"unverified","note":""},
		{"criterion":2,"verdict":"unverified","note":"No CSV reader on the machine."}]}`), 2)
	if len(got) != 2 || got[0] != (stageVerdict{1, "passed", "Ran the export."}) || got[1] != (stageVerdict{2, "unverified", "No CSV reader on the machine."}) {
		t.Fatalf("verdicts: %+v", got)
	}
	if got := handOverVerdicts(call(`not json`), 2); got == nil || len(got) != 0 {
		t.Fatalf("malformed: %+v", got)
	}
	// The strict handover reader takes the verdicts with the summary.
	if summary, _, err := goalQuestion(call(`{"summary":"Checked.","verdicts":[]}`)); err != nil || summary != "Checked." {
		t.Fatalf("a verify handover: %q %v", summary, err)
	}
}

// Gaffer's review of a verify stage is given the criteria and a hand_over that
// takes verdicts, and the verdicts become evidence at the reviewed commit, by
// "Gaffer verify". A criterion it did not report on reads as not reported.
func TestAVerifyStagesVerdictsAreRecordedAsEvidence(t *testing.T) {
	r := outcomeFixture(t)
	var mu sync.Mutex
	var sent []string
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		mu.Lock()
		sent = append(sent, string(raw))
		mu.Unlock()
		args := `{"summary":"Criterion 1 passed; criterion 2 was not looked at.","verdicts":[{"criterion":1,"verdict":"passed","note":"Downloaded export.csv and opened it as CSV."},{"criterion":7,"verdict":"passed","note":"No such criterion."}]}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "h1", "type": "function", "function": map[string]any{"name": "hand_over", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
	in.Automation = true // Gaffer decides a delivery only on an outcome it decides for.
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	// Each stage reports, and Gaffer's review hands it over, until the review.
	deadline := time.Now().Add(20 * time.Second)
	for {
		p := mustOutcome(t, r, created.ID).Sessions[0]
		if p.State == "delivery_review" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never reached the review: %+v", p)
		}
		if p.State == "following" && p.ConversationID != "" {
			_ = r.st.AppendTerminalChatEventFor(r.p.UserID, p.SessionID, int64(p.Stage+1), time.Now().UnixMilli(), []byte(`{"kind":"agent","text":"Done."}`))
			if g, err := r.st.GafferGoalFor(r.p.UserID, p.ConversationID); err == nil && g.State == "active" && g.ActiveTurnID == "" {
				_ = r.st.ObserveGafferGoal(g, "active", "", 0)
			}
			r.s.wakeGoals()
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	requests := append([]string(nil), sent...)
	mu.Unlock()
	if len(requests) < 2 || strings.Contains(requests[0], `"verdicts"`) || !strings.Contains(requests[len(requests)-1], `"verdicts"`) || !strings.Contains(requests[len(requests)-1], `1. The export downloads as CSV.`) {
		t.Fatalf("the verify review was not given its criteria and verdicts, or the code review was: %d requests", len(requests))
	}
	v := r.review(t, created.ID)
	first, second := v.Criteria[0], v.Criteria[1]
	if first.Status != CriterionPassed || len(first.Evidence) != 1 || first.Evidence[0].ByName != verifyAuthor || first.Evidence[0].Commit != fixedHead || first.Evidence[0].Text != "Downloaded export.csv and opened it as CSV." {
		t.Fatalf("criterion 1: %+v", first)
	}
	if second.Status != CriterionUnverified || len(second.Evidence) != 1 || second.Evidence[0].Verdict != CriterionUnverified || !strings.Contains(second.Evidence[0].Text, "did not report") {
		t.Fatalf("criterion 2: %+v", second)
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.Stages[1].Kind != "verify" || p.Stages[1].Summary != "Criterion 1 passed; criterion 2 was not looked at." {
		t.Fatalf("verify stage: %+v", p.Stages[1])
	}
	// A criterion that could not be checked leaves the decision to the person, saying which.
	p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "could not check") })
	if p.State != "delivery_review" || len(p.Deliveries) != 0 || !strings.Contains(p.Note, "The verify stage could not check criterion 2.") {
		t.Fatalf("not reported: state %s note %q", p.State, p.Note)
	}
}

// verdictModel makes Gaffer's model hand over every stage it reviews, giving
// verdicts() with each handover.
func verdictModel(r *outcomeRig, verdicts func() string) {
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.ReadAll(req.Body)
		args := `{"summary":"Done.","verdicts":` + verdicts() + `}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "h1", "type": "function", "function": map[string]any{"name": "hand_over", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
}

// driveStages has each stage the pipeline reaches report, so Gaffer's review
// hands it over, until done says the pipeline is where the test wants it.
func driveStages(t *testing.T, r *outcomeRig, id string, done func(store.GafferOutcomeSession) bool) store.GafferOutcomeSession {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		p := mustOutcome(t, r, id).Sessions[0]
		if done(p) {
			return p
		}
		if time.Now().After(deadline) {
			t.Fatalf("never got there: state %s, stage %d, note %q", p.State, p.Stage, p.Note)
		}
		if p.State == "following" && p.ConversationID != "" {
			_ = r.st.AppendTerminalChatEventFor(r.p.UserID, p.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"agent","text":"Done."}`))
			if g, err := r.st.GafferGoalFor(r.p.UserID, p.ConversationID); err == nil && g.State == "active" && g.ActiveTurnID == "" {
				_ = r.st.ObserveGafferGoal(g, "active", "", 0)
			}
			r.s.wakeGoals()
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// verifyInput gives Gaffer the outcome's decisions, since it decides a delivery only then.
func verifyInput(r *outcomeRig) OutcomeInput {
	in := deliveryInput(r, false)
	in.Automation = true
	// The verify stage runs on another model than the code: an independent review Gaffer may accept.
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode", Model: "mid/model"}, {Kind: "verify", Tool: "opencode", Model: "big/model"}, {Kind: "merge", Tool: "opencode"}}
	return in
}

// An outcome set to You decide gets no delivery decision from Gaffer, even with
// every criterion passed: the delivery waits for the person, and says why.
func TestGafferTakesNoDeliveryDecisionWhenYouDecide(t *testing.T) {
	r := outcomeFixture(t)
	passed := `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	verdictModel(r, func() string { return passed })
	r.s.StartGoalSupervisor()
	in := verifyInput(r)
	in.Automation = false
	log := recordAudit(r.s)
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	// It is the person's from its arrival: never Gaffer's for a moment first, in which their decision would hide their wait.
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review"
	})
	if !strings.Contains(p.Note, "set to You decide") || p.GafferUntil != 0 {
		t.Fatalf("on arrival: until %d note %q", p.GafferUntil, p.Note)
	}
	r.piece(t, created.ID, func(store.GafferOutcomeSession) bool { return log.toldThePerson() == 1 })
	if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 || !strings.Contains(p.Note, "The verify stage has finished") || !strings.Contains(p.Note, "Nothing merges until you accept it.") {
		t.Fatalf("Gaffer decided or the note is wrong: state %s note %q deliveries %+v", p.State, p.Note, p.Deliveries)
	}
}

// The controller can move an accepted pipeline on before the acceptance is
// logged. What it logs then still comes after it.
func TestAnAcceptanceIsLoggedBeforeWhatFollowsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	log := recordAudit(r.s)
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	in := decisionFor(r.note(t, created.ID, v, 0, CriterionPassed, "Opened it.", 1), "accept", 2)
	logged := 0
	in.Log = func(d store.GafferDeliveryDecision) {
		logged++
		r.s.wakeOutcomes()
		r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
		time.Sleep(50 * time.Millisecond) // time enough to log it, were nothing in the way
		r.s.audit(r.p.UserID, "accepted", nil)
	}
	for range 2 { // The same request again is answered, and not logged again.
		if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in); err != nil {
			t.Fatal(err)
		}
	}
	r.piece(t, created.ID, func(store.GafferOutcomeSession) bool {
		return slices.ContainsFunc(log.lines(), func(l string) bool { return strings.HasPrefix(l, "gaffer-pipeline-waiting-merge") })
	})
	lines := log.lines()
	at := slices.Index(lines, "accepted")
	if logged != 1 || at < 0 || at+1 >= len(lines) || !strings.HasPrefix(lines[at+1], "gaffer-pipeline-waiting-merge") {
		t.Fatalf("logged %d times: %q", logged, lines)
	}
}

// Every criterion passed in the verify stage and there is no pull request to
// be red: Gaffer accepts, records that it did, and the merge still waits for
// its own approval.
func TestGafferAcceptsADeliveryEveryCriterionOfWhichPassed(t *testing.T) {
	r := outcomeFixture(t)
	passed := `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	verdictModel(r, func() string { return passed })
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	// delivery_review comes first and Gaffer's decision a moment later, so only the state it leads to is waited for.
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge"
	})
	if p.State != "ready_to_merge" || !p.DeliveryAccepted || p.MergeApproved || len(p.Deliveries) != 1 {
		t.Fatalf("not accepted by Gaffer: state %s note %q deliveries %+v", p.State, p.Note, p.Deliveries)
	}
	if d := p.Deliveries[0]; d.Decision != "accept" || d.ByName != gafferName || d.By != 0 || d.Commit != fixedHead || d.Statuses[p.Criteria[0].ID] != CriterionPassed {
		t.Fatalf("the decision: %+v", d)
	}

	// The same, with a GitHub repository whose pull request could not be
	// looked up: that is not "no pull request", so nothing is accepted.
	unread := outcomeFixture(t)
	verdictModel(unread, func() string { return passed })
	unread.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{Repo: true, Head: fixedHead, Remote: "acme/billing", Reason: "github_unavailable"}, nil
	}
	unread.s.StartGoalSupervisor()
	created, err = unread.s.CreateOutcome(unread.p.UserID, verifyInput(unread))
	if err != nil {
		t.Fatal(err)
	}
	p = driveStages(t, unread, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && p.Note != deliveryLookNote && strings.Contains(p.Note, "GitHub")
	})
	if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 || !strings.Contains(p.Note, "GitHub could not be asked") {
		t.Fatalf("accepted without GitHub's answer: state %s note %q", p.State, p.Note)
	}

	// The same, for a person whose crew says they accept deliveries themselves.
	mine := outcomeFixture(t)
	verdictModel(mine, func() string { return passed })
	if _, err := mine.st.SetGafferCrewFor(mine.p.UserID, store.GafferCrew{AcceptDeliveriesMyself: true}); err != nil {
		t.Fatal(err)
	}
	mine.s.StartGoalSupervisor()
	created, err = mine.s.CreateOutcome(mine.p.UserID, verifyInput(mine))
	if err != nil {
		t.Fatal(err)
	}
	p = driveStages(t, mine, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "crew")
	})
	if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 || !strings.Contains(p.Note, "you accept deliveries yourself") {
		t.Fatalf("accepted for a person who accepts themselves: state %s note %q", p.State, p.Note)
	}
}

// The verify stage passed every criterion but ran on the same agent and model
// as the code stage: that is the agent that did the work checking its own, so
// Gaffer leaves the acceptance to the person and says why.
func TestGafferDoesNotAcceptAVerifyOnTheAgentThatDidTheWork(t *testing.T) {
	r := outcomeFixture(t)
	passed := `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	verdictModel(r, func() string { return passed })
	r.s.StartGoalSupervisor()
	in := verifyInput(r)
	in.Sessions[0].Stages[1].Model = "mid/model"
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "independent")
	})
	if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 || !strings.Contains(p.Note, "not an independent review") || !strings.Contains(p.Note, "Nothing merges until you accept it.") {
		t.Fatalf("Gaffer accepted its own agent's work: state %s note %q deliveries %+v", p.State, p.Note, p.Deliveries)
	}
}

func TestVerifiedIndependentlyComparesTheAgentAndModelOfTheWork(t *testing.T) {
	st := func(kind, tool, model string) store.GafferOutcomeStage {
		return store.GafferOutcomeStage{Kind: kind, Tool: tool, Model: model}
	}
	for name, c := range map[string]struct {
		stages []store.GafferOutcomeStage
		want   bool
	}{
		"another agent":              {[]store.GafferOutcomeStage{st("code", "codex", "m"), st("verify", "claude", "m")}, true},
		"another model":              {[]store.GafferOutcomeStage{st("code", "claude", "sonnet"), st("verify", "claude", "opus")}, true},
		"the same agent and model":   {[]store.GafferOutcomeStage{st("code", "claude", "opus"), st("verify", "claude", "opus")}, false},
		"a model not known":          {[]store.GafferOutcomeStage{st("code", "claude", ""), st("verify", "claude", "opus")}, false},
		"the verify agent not known": {[]store.GafferOutcomeStage{st("code", "claude", "opus"), st("verify", "", "")}, false},
		"a plan on the same worker":  {[]store.GafferOutcomeStage{st("plan", "claude", "opus"), st("code", "codex", "m"), st("verify", "claude", "opus")}, true},
		"a review on the same one":   {[]store.GafferOutcomeStage{st("code", "codex", "m"), st("review", "claude", "opus"), st("verify", "claude", "opus")}, false},
	} {
		item := store.GafferOutcomeSession{Stages: c.stages, Stage: len(c.stages) - 1}
		if got := verifiedIndependently(item); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	// What the session was read back to run on counts over what was chosen.
	read := store.GafferOutcomeSession{Stage: 1, Stages: []store.GafferOutcomeStage{st("code", "claude", "opus"), {Kind: "verify", Tool: "claude", Model: "sonnet", AppliedModel: "opus"}}}
	if verifiedIndependently(read) {
		t.Error("a verify read back on the work's model counted as independent")
	}
}

// Verdicts are given against the criteria as the verify review read them. A
// criterion reworded while that review runs is not credited with a verdict
// given for its old words, so Gaffer accepts nothing on it.
func TestVerdictsOnCriteriaEditedDuringTheReviewAreNotKept(t *testing.T) {
	r := outcomeFixture(t)
	var mu sync.Mutex
	outcome, edited := "", false
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		mu.Lock()
		id := outcome
		edit := !edited && strings.Contains(string(raw), "Acceptance criteria:")
		edited = edited || edit
		mu.Unlock()
		if edit {
			v := r.review(t, id)
			in := DeliveryCriteriaInput{CriteriaRevision: v.CriteriaRevision, Criteria: []CriterionInput{{ID: v.Criteria[0].ID, Text: v.Criteria[0].Text}, {ID: v.Criteria[1].ID, Text: "Amounts keep two decimal places, also for refunds."}}}
			if _, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, id, "a", in); err != nil {
				t.Errorf("edit during the review: %v", err)
			}
		}
		args := `{"summary":"Done.","verdicts":[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "h1", "type": "function", "function": map[string]any{"name": "hand_over", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	outcome = created.ID
	mu.Unlock()
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "could not check")
	})
	if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 || len(p.Evidence) != 0 {
		t.Fatalf("verdicts given for the old words were kept: state %s note %q evidence %+v", p.State, p.Note, p.Evidence)
	}
}

// A criterion that needs work is sent back to the work by the verify stage,
// saying which, twice; then the delivery is the person's, with a note why.
func TestTheVerifyStageSendsWorkBackTwiceThenStopsForThePerson(t *testing.T) {
	r := outcomeFixture(t)
	verdictModel(r, func() string {
		return `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"needs_work","note":"Refunds show three decimal places."}]`
	})
	// Accepting deliveries themselves leaves the send-backs to Gaffer.
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, store.GafferCrew{AcceptDeliveriesMyself: true}); err != nil {
		t.Fatal(err)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "delivery_review" && strings.Contains(p.Note, "after 2 rounds")
	})
	if p.VerifyRounds != 2 || p.DeliveryAccepted || len(p.Deliveries) != 2 || p.Stage != 2 {
		t.Fatalf("after two rounds: rounds %d deliveries %+v stage %d", p.VerifyRounds, p.Deliveries, p.Stage)
	}
	for i, d := range p.Deliveries {
		if d.Decision != "send_back" || d.ByName != gafferName || d.Stage != "code" || len(d.Failed) != 1 || d.Failed[0] != p.Criteria[1].ID || !strings.Contains(d.Notes, "criterion 2") {
			t.Fatalf("send-back %d: %+v", i, d)
		}
	}
	if !strings.Contains(p.Note, "criterion 2 needing work") {
		t.Fatalf("note: %q", p.Note)
	}
	// The code stage was told why, by the verify stage, with the verify agent's words.
	launches := r.starter.asked()
	if len(launches) != 6 {
		t.Fatalf("launches: %d, want code, verify and two rounds of both", len(launches))
	}
	if prompt := launches[2].Prompt; !strings.Contains(prompt, "Sent back from the verify stage of commit "+fixedHead[:12]) || !strings.Contains(prompt, "2. Amounts keep two decimal places. (reviewer: Refunds show three decimal places.)") {
		t.Fatalf("rework prompt: %q", prompt)
	}
}

// A person or an MCP connection accepting a delivery is held to the policy the
// merge gate applies: a failing check, an open review thread or a change
// request refuses the acceptance, each named, and nothing is recorded. A
// check still running does not: the merge gate waits for it.
func TestAcceptingADeliveryIsHeldToTheMergeGatesPolicy(t *testing.T) {
	pull := func(change func(*terminalproto.InspectPull)) func(string, bool) (terminalproto.InspectResult, error) {
		return func(_ string, github bool) (terminalproto.InspectResult, error) {
			got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
			if github {
				got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: fixedHead,
					Checks:  []terminalproto.InspectCheck{{Name: "test", State: "SUCCESS"}, {Name: "lint", State: "SUCCESS"}},
					Threads: &terminalproto.InspectThreads{}, Reviews: &terminalproto.InspectReviews{}, DetailKnown: true}
				change(got.Pull)
			}
			return got, nil
		}
	}
	for _, tc := range []struct {
		name  string
		work  func(string, bool) (terminalproto.InspectResult, error)
		named []string
	}{
		{"nothing against it", pull(func(*terminalproto.InspectPull) {}), nil},
		{"a check still running", pull(func(p *terminalproto.InspectPull) { p.Checks[1].State = "IN_PROGRESS" }), nil},
		{"a check failing", pull(func(p *terminalproto.InspectPull) { p.Checks[0].State = "FAILURE" }), []string{"the check “test” fails on the commit you reviewed"}},
		{"a thread open", pull(func(p *terminalproto.InspectPull) { p.Threads.Open = 1 }), []string{"a review thread open"}},
		{"changes requested", pull(func(p *terminalproto.InspectPull) { p.Reviews.ChangesRequested = 1 }), []string{"asked for changes"}},
		{"everything against it", pull(func(p *terminalproto.InspectPull) {
			p.Checks[0].State, p.Checks[1].State, p.Threads.Open, p.Review = "FAILURE", "TIMED_OUT", 2, "CHANGES_REQUESTED"
		}), []string{"the checks “lint” and “test” fail", "2 review threads open", "asked for changes"}},
		{"at another commit", pull(func(p *terminalproto.InspectPull) { p.HeadOID = strings.Repeat("e", 40) }), []string{"not at the commit you reviewed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
			if err != nil {
				t.Fatal(err)
			}
			toReview(t, r, created.ID)
			r.starter.mu.Lock()
			r.starter.work = tc.work
			r.starter.mu.Unlock()
			_, _, _, recorded, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1))
			if len(tc.named) == 0 {
				if err != nil || !recorded {
					t.Fatalf("accepting with nothing against it: recorded %v, %v", recorded, err)
				}
				r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.DeliveryAccepted })
				return
			}
			if conflictCode(err) != "delivery_policy" || recorded {
				t.Fatalf("accepting against the policy: recorded %v, %v", recorded, err)
			}
			for _, name := range tc.named {
				if !strings.Contains(err.Error(), name) {
					t.Fatalf("the refusal leaves out %q: %q", name, err)
				}
			}
			p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return true })
			if p.State != "delivery_review" || p.DeliveryAccepted || len(p.Deliveries) != 0 {
				t.Fatalf("a refused acceptance changed the pipeline: %+v", p)
			}
			// Sending it back stays open: the policy holds back acceptance only.
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", func() DeliveryDecisionInput {
				in := decisionFor(r.review(t, created.ID), "send_back", 2)
				in.Notes = "Fix the checks."
				return in
			}()); err != nil {
				t.Fatalf("sending back against the policy: %v", err)
			}
		})
	}
}

// prAt is a machine whose folder is at fixedHead with an open pull request
// there, its checks "test" and "lint" passed, changed by change.
func prAt(change func(*terminalproto.InspectPull)) func(string, bool) (terminalproto.InspectResult, error) {
	return func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
		if github {
			got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: fixedHead,
				Checks:  []terminalproto.InspectCheck{{Name: "test", State: "SUCCESS"}, {Name: "lint", State: "SUCCESS"}},
				Threads: &terminalproto.InspectThreads{}, Reviews: &terminalproto.InspectReviews{}, DetailKnown: true}
			change(got.Pull)
		}
		return got, nil
	}
}

// withPolicy saves the fixture project's delivery policy.
func withPolicy(t *testing.T, r *outcomeRig, policy store.DeliveryPolicy) {
	t.Helper()
	p, err := r.st.FolderProjectFor(r.p.UserID, r.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.DeliveryPolicy = policy
	if _, err := r.st.UpdateFolderProjectFor(r.p.UserID, p, p.Version); err != nil {
		t.Fatal(err)
	}
}

// The acceptance and the merge gate read the project's delivery policy: a
// check it does not name, an open thread or a change request it allows lets
// the delivery be accepted and merged, and a check it names that is not
// reported yet makes the merge wait.
func TestTheGatesReadTheProjectsDeliveryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		policy store.DeliveryPolicy
		change func(*terminalproto.InspectPull)
		wait   string
	}{
		{"a failing check it does not name", store.DeliveryPolicy{RequiredChecks: "test"}, func(p *terminalproto.InspectPull) { p.Checks[1].State = "FAILURE" }, ""},
		{"a check it names, not reported", store.DeliveryPolicy{RequiredChecks: "test\ndeploy"}, func(*terminalproto.InspectPull) {}, "Waiting for the check “deploy”"},
		{"open threads allowed", store.DeliveryPolicy{AllowOpenThreads: true}, func(p *terminalproto.InspectPull) { p.Threads.Open = 3 }, ""},
		{"changes requested allowed", store.DeliveryPolicy{AllowChangesRequested: true}, func(p *terminalproto.InspectPull) { p.Reviews.ChangesRequested, p.Review = 1, "CHANGES_REQUESTED" }, ""},
		// nil: GitHub has no pull request for the branch yet, so no check it names has reported.
		{"a check it names, no pull request yet", store.DeliveryPolicy{RequiredChecks: "deploy"}, nil, "Waiting for the check “deploy”"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			withPolicy(t, r, tc.policy)
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
			if err != nil {
				t.Fatal(err)
			}
			toReview(t, r, created.ID)
			r.starter.mu.Lock()
			r.starter.work = prAt(tc.change)
			if tc.change == nil {
				r.starter.work = func(string, bool) (terminalproto.InspectResult, error) {
					return terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}, nil
				}
			}
			r.starter.mu.Unlock()
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 200), "accept", 1)); err != nil {
				t.Fatalf("accepting under the project's policy: %v", err)
			}
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
			launches := len(r.starter.asked())
			r.approveMerge(t, created.ID)
			if tc.wait == "" {
				r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
				return
			}
			held := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, tc.wait) })
			r.startsNothingMore(t, launches)
			if held.State == "delivery_review" || !held.DeliveryAccepted {
				t.Fatalf("a required check not reported undid the acceptance: %+v", held)
			}
		})
	}
}

// A pipeline without acceptance criteria is held at its merge on the project's
// required checks too (the person's choice, 21 December 2026): one still
// running, or named and not reported, makes the merge wait with the approval
// standing; one failing takes the approval back, even from a pipeline that
// merges by itself, and leaves the merge to the person. Review threads and a
// change request stay the merge stage's to weigh.
func TestTheMergeGateHoldsAPipelineWithoutCriteriaOnItsRequiredChecks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		auto     bool
		policy   store.DeliveryPolicy
		change   func(*terminalproto.InspectPull)
		note     string // "" for a merge that starts
		approved bool
	}{
		{"a check failing", false, store.DeliveryPolicy{}, func(p *terminalproto.InspectPull) { p.Checks[1].State = "FAILURE" }, "Merge held. The check “lint” fails on commit " + commitShort(fixedHead) + ". Approve the merge again once that is put right, or send the pipeline back.", false},
		{"a check failing, merging by itself", true, store.DeliveryPolicy{}, func(p *terminalproto.InspectPull) { p.Checks[1].State = "FAILURE" }, "Merge held. The check “lint” fails on commit ", false},
		{"a check running", false, store.DeliveryPolicy{}, func(p *terminalproto.InspectPull) { p.Checks[0].State = "PENDING" }, "Ready to merge. Waiting for the check “test” to finish on commit " + commitShort(fixedHead) + ".", true},
		{"a check it names, not reported", false, store.DeliveryPolicy{RequiredChecks: "deploy"}, func(*terminalproto.InspectPull) {}, "Waiting for the check “deploy”", true},
		{"a failing check it does not name", false, store.DeliveryPolicy{RequiredChecks: "test"}, func(p *terminalproto.InspectPull) { p.Checks[1].State = "FAILURE" }, "", true},
		{"threads open and changes requested", false, store.DeliveryPolicy{}, func(p *terminalproto.InspectPull) {
			p.Threads.Open, p.Reviews.ChangesRequested, p.Review = 2, 1, "CHANGES_REQUESTED"
		}, "", true},
		{"an open pull request at another commit", false, store.DeliveryPolicy{}, func(p *terminalproto.InspectPull) { p.HeadOID = strings.Repeat("b", 40) }, "Merge held. GitHub's pull request is not at commit " + commitShort(fixedHead) + ": push it if it is the newer one, or review what is on GitHub.", false},
		// nil: no pull request yet, so no check of this work to wait for; the merge stage raises or merges what is there.
		{"no pull request yet, a check it names", false, store.DeliveryPolicy{RequiredChecks: "deploy"}, nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			withPolicy(t, r, tc.policy)
			if tc.change != nil {
				r.starter.work = prAt(tc.change)
			}
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, tc.auto))
			if err != nil {
				t.Fatal(err)
			}
			id, merge := created.ID, len(created.Sessions[0].Stages)-1
			for {
				p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
					return p.State == "ready_to_merge" || p.State == "following" && p.ConversationID != "" || p.Stage == merge && p.Note != ""
				})
				if p.State != "following" || p.Stage == merge {
					break
				}
				r.s.stageHandedOver(r.p.UserID, p.ConversationID, "The "+p.Stages[p.Stage].Kind+" stage is finished.", "gaffer")
				at := p.Stage
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "following" || p.Stage != at })
			}
			launches := len(r.starter.asked())
			if !tc.auto {
				r.approveMerge(t, id)
			}
			if tc.note == "" {
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == merge })
				return
			}
			held := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, tc.note) })
			r.startsNothingMore(t, launches)
			held = mustOutcome(t, r, id).Sessions[0]
			if held.MergeApproved != tc.approved || !tc.approved && held.State != "ready_to_merge" || !strings.Contains(held.Note, tc.note) {
				t.Fatalf("held: state %s, approved %v, note %q", held.State, held.MergeApproved, held.Note)
			}
		})
	}
}

// Gaffer's own acceptance is held to the same policy: an open review thread
// keeps the delivery for the person, with the thread named.
func TestGafferDoesNotAcceptADeliveryWithAThreadOpen(t *testing.T) {
	r := outcomeFixture(t)
	passed := `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	verdictModel(r, func() string { return passed })
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Threads.Open = 1 })
	r.starter.mu.Unlock()
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "without you")
	})
	if p.State != "delivery_review" || p.DeliveryAccepted || p.SendBacks != 3 || p.VerifyRounds != 0 || p.GafferUntil != 0 ||
		!strings.Contains(p.Note, "a review thread open, and the pipeline has been sent back 3 times") || !strings.Contains(p.Note, "by Gaffer's verify: GitHub's pull request holds the merge back") {
		t.Fatalf("a thread left open: state %s send-backs %d rounds %d note %q", p.State, p.SendBacks, p.VerifyRounds, p.Note)
	}
}

// Where the project allows it, Gaffer accepts a verify on the agent and model
// that did the work.
func TestGafferAcceptsASameAgentVerifyWhereTheProjectAllowsIt(t *testing.T) {
	r := outcomeFixture(t)
	withPolicy(t, r, store.DeliveryPolicy{AllowSameReviewer: true})
	passed := `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	verdictModel(r, func() string { return passed })
	r.s.StartGoalSupervisor()
	in := verifyInput(r)
	in.Sessions[0].Stages[1].Model = "mid/model"
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "verify stage")
	})
	if p.State != "ready_to_merge" || !p.DeliveryAccepted {
		t.Fatalf("Gaffer left an allowed same-agent verify: state %s note %q", p.State, p.Note)
	}
}

// Where the project names its required checks, Gaffer's acceptance says those
// passed, not that every check is green: another may be failing.
func TestGafferSaysOnlyTheRequiredChecksPassed(t *testing.T) {
	r := outcomeFixture(t)
	withPolicy(t, r, store.DeliveryPolicy{RequiredChecks: "test"})
	verdictModel(r, func() string {
		return `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`
	})
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Checks[1].State = "FAILURE" })
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "ready_to_merge" || p.State == "delivery_review" && strings.Contains(p.Note, "verify stage")
	})
	if p.State != "ready_to_merge" || len(p.Deliveries) != 1 || p.Deliveries[0].Notes != "Every criterion passed in the verify stage and the checks the project requires passed on GitHub." {
		t.Fatalf("state %s note %q deliveries %+v", p.State, p.Note, p.Deliveries)
	}
}

// A delivery whose project's policy cannot be read (the project was removed)
// is held for the person: acceptance is refused and the merge does not start,
// each saying why (the person's choice, 20 December 2026).
func TestADeliveryIsHeldWhenItsProjectsPolicyCannotBeRead(t *testing.T) {
	r := outcomeFixture(t)
	withPolicy(t, r, store.DeliveryPolicy{RequiredChecks: "deploy"})
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	toReview(t, r, id)
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) {
		p.Checks = append(p.Checks, terminalproto.InspectCheck{Name: "deploy", State: "SUCCESS"})
	})
	r.starter.mu.Unlock()
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	if err := r.st.DeleteFolderProjectFor(r.p.UserID, r.project.ID, 0); err != nil {
		t.Fatal(err)
	}
	launches := len(r.starter.asked())
	r.approveMerge(t, id)
	back := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
	r.startsNothingMore(t, launches)
	if back.DeliveryAccepted || !strings.Contains(back.Note, "The project's delivery policy could not be read") {
		t.Fatalf("the merge with the policy unread: %+v", back)
	}
	_, _, _, _, err = r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), 210), "accept", 2))
	if conflictCode(err) != "delivery_policy" || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("accepting with the policy unread: %v", err)
	}
	// Nor can it be overridden: nothing says the project allows it.
	in := decisionFor(r.evidenced(t, id, r.review(t, id), 220), "accept", 3)
	in.Override = "The project is gone; merge it anyway."
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in); conflictCode(err) != "delivery_policy" {
		t.Fatalf("overriding with the policy unread: %v", err)
	}
}

// A person can accept a delivery the project's delivery policy holds back
// only where the project allows overrides, with a reason. The override is
// recorded with what it overrode, and the merge gate excuses that and nothing
// more: a check failing later still holds the merge, and so does an override
// the project no longer allows. What no override excuses (a pull request at
// another commit) is refused with or without a reason.
func TestAPersonOverridesTheDeliveryPolicyOnlyWhereTheProjectAllowsIt(t *testing.T) {
	failing := prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "FAILURE"; p.Threads.Open = 1 })
	accept := func(t *testing.T, r *outcomeRig, id string, n byte, reason string) (store.GafferDeliveryDecision, error) {
		shown := r.review(t, id)
		in := decisionFor(r.evidenced(t, id, shown, 200), "accept", n)
		in.Override, in.Overriding = reason, shown.PolicyAgainst
		_, _, d, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in)
		return d, err
	}
	start := func(t *testing.T, policy store.DeliveryPolicy, work func(string, bool) (terminalproto.InspectResult, error)) (*outcomeRig, string) {
		r := outcomeFixture(t)
		withPolicy(t, r, policy)
		r.s.StartGoalSupervisor()
		created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
		if err != nil {
			t.Fatal(err)
		}
		toReview(t, r, created.ID)
		r.starter.mu.Lock()
		r.starter.work = work
		r.starter.mu.Unlock()
		return r, created.ID
	}
	t.Run("not allowed", func(t *testing.T) {
		r, id := start(t, store.DeliveryPolicy{}, failing)
		if v := r.review(t, id); v.CanOverride || len(v.PolicyAgainst) != 2 {
			t.Fatalf("the review: can override %v, against %q", v.CanOverride, v.PolicyAgainst)
		}
		if _, err := accept(t, r, id, 1, "The test is flaky."); conflictCode(err) != "delivery_policy" || !strings.Contains(err.Error(), "does not allow overriding") {
			t.Fatalf("an override the project does not allow: %v", err)
		}
	})
	t.Run("another commit", func(t *testing.T) {
		r, id := start(t, store.DeliveryPolicy{AllowOverride: true}, prAt(func(p *terminalproto.InspectPull) { p.HeadOID = strings.Repeat("e", 40) }))
		if v := r.review(t, id); v.CanOverride {
			t.Fatal("a pull request at another commit offered an override")
		}
		if _, err := accept(t, r, id, 1, "Merge it anyway."); conflictCode(err) != "delivery_policy" {
			t.Fatalf("an override of a pull request at another commit: %v", err)
		}
	})
	t.Run("allowed", func(t *testing.T) {
		r, id := start(t, store.DeliveryPolicy{AllowOverride: true}, failing)
		if v := r.review(t, id); !v.CanOverride || len(v.PolicyAgainst) != 2 {
			t.Fatalf("the review: can override %v, against %q", v.CanOverride, v.PolicyAgainst)
		}
		if _, err := accept(t, r, id, 1, ""); conflictCode(err) != "delivery_policy" {
			t.Fatalf("accepting with no reason: %v", err)
		}
		d, err := accept(t, r, id, 2, "  The test is flaky on main too.  ")
		if err != nil || d.Override == nil || d.Override.Reason != "The test is flaky on main too." || !slices.Equal(d.Override.Checks, []string{"test"}) || d.Override.Threads != 1 || d.Override.ChangesRequested {
			t.Fatalf("the override: %+v %v", d.Override, err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
		launches := len(r.starter.asked())
		// A check failing since is not excused.
		r.starter.mu.Lock()
		r.starter.work = prAt(func(p *terminalproto.InspectPull) {
			p.Checks[0].State, p.Checks[1].State, p.Threads.Open = "FAILURE", "FAILURE", 1
		})
		r.starter.mu.Unlock()
		r.approveMerge(t, id)
		// The merge gate sends it back to the work with what the override did not name (4D-2).
		if said := gateSentBack(t, r, id, launches); !strings.Contains(said, "check “lint” fails") || strings.Contains(said, "“test”") || strings.Contains(said, "thread") {
			t.Fatalf("the merge gate's reason after an override: %q", said)
		}
		// Reviewed again and accepted over both, it merges with them failing.
		r.starter.mu.Lock()
		r.starter.work = failing
		r.starter.mu.Unlock()
		toReview(t, r, id)
		if _, err := accept(t, r, id, 3, "Both are known to fail."); err != nil {
			t.Fatal(err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
		r.approveMerge(t, id)
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	})
	// What GitHub holds against the delivery after the person looked is not
	// overridden unseen: the override is refused until they look again.
	t.Run("changed since the person looked", func(t *testing.T) {
		r, id := start(t, store.DeliveryPolicy{AllowOverride: true}, failing)
		shown := r.review(t, id)
		in := decisionFor(r.evidenced(t, id, shown, 200), "accept", 1)
		in.Override, in.Overriding = "The test is flaky.", shown.PolicyAgainst
		r.starter.mu.Lock()
		r.starter.work = prAt(func(p *terminalproto.InspectPull) {
			p.Checks[0].State, p.Threads.Open, p.Review = "FAILURE", 1, "CHANGES_REQUESTED"
		})
		r.starter.mu.Unlock()
		if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in); conflictCode(err) != "delivery_policy_changed" || !strings.Contains(err.Error(), "asked for changes") {
			t.Fatalf("an override of a blocker the person was not shown: %v", err)
		}
		d, err := accept(t, r, id, 2, "The test is flaky, and the change asked for is done.")
		if err != nil || d.Override == nil || !d.Override.ChangesRequested {
			t.Fatalf("the override once looked at again: %+v %v", d.Override, err)
		}
	})
	t.Run("no longer allowed", func(t *testing.T) {
		r, id := start(t, store.DeliveryPolicy{AllowOverride: true}, failing)
		if _, err := accept(t, r, id, 1, "The test is flaky."); err != nil {
			t.Fatal(err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
		withPolicy(t, r, store.DeliveryPolicy{})
		launches := len(r.starter.asked())
		r.approveMerge(t, id)
		if said := gateSentBack(t, r, id, launches); !strings.Contains(said, "check “test” fails") {
			t.Fatalf("an override the project no longer allows let it merge: %q", said)
		}
	})
}

// gateSentBack waits for the merge gate to send the pipeline back to its code
// stage, checks that one stage was started for it, and returns the reason it
// recorded.
func gateSentBack(t *testing.T, r *outcomeRig, id string, launches int) string {
	t.Helper()
	back := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 0 })
	last := back.Deliveries[len(back.Deliveries)-1]
	if back.DeliveryAccepted || back.MergeApproved || last.Decision != "send_back" || last.ByName != mergeGateName || len(r.starter.asked()) != launches+1 {
		t.Fatalf("not sent back by the merge gate: %+v", back)
	}
	return last.Notes
}

// Every send-back is counted and logged. Past three, an MCP connection is
// refused, naming what was tried, and nothing changes; the person still sends
// the pipeline back (the person's choice, 20 December 2026).
func TestOnlyThePersonSendsAPipelineBackPastTheLimit(t *testing.T) {
	r := outcomeFixture(t)
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{{Kind: "code"}, {Kind: "test"}}}}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	session := ""
	working := func() store.GafferOutcomeSession {
		t.Helper()
		p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.SessionID != "" && p.SessionID != session
		})
		session = p.SessionID
		return p
	}
	working()
	for i, send := range []func() (store.GafferOutcome, error){
		func() (store.GafferOutcome, error) {
			return r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "code", "The export misses a header row.")
		},
		func() (store.GafferOutcome, error) {
			return r.s.SendPipelineBackByMCP(r.p.UserID, created.ID, "a", "code", "Totals are rounded down.")
		},
		func() (store.GafferOutcome, error) {
			return r.s.SendPipelineBackByMCP(r.p.UserID, created.ID, "a", "code", "Refunds are left out.")
		},
	} {
		if _, err := send(); err != nil {
			t.Fatalf("send-back %d: %v", i+1, err)
		}
		working()
	}
	_, err = r.s.SendPipelineBackByMCP(r.p.UserID, created.ID, "a", "code", "Try once more.")
	var conflict *DeliveryConflict
	if !errors.As(err, &conflict) || conflict.Code != "send_back_limit" || !strings.Contains(err.Error(), "sent back 3 times") ||
		!strings.Contains(err.Error(), "Sent back to code by you: The export misses a header row.") || !strings.Contains(err.Error(), "by an MCP connection: Refunds are left out.") {
		t.Fatalf("a fourth send-back by MCP: %v", err)
	}
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.SendBacks != 3 || p.SessionID != session || p.State != "following" {
		t.Fatalf("the refused send-back changed the pipeline: %d send-backs, session %s, state %s", p.SendBacks, p.SessionID, p.State)
	}
	if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "code", "Use banker's rounding."); err != nil {
		t.Fatalf("the person past the limit: %v", err)
	}
	p := working()
	var by []string
	for _, b := range p.SendBackLog {
		by = append(by, b.By)
	}
	if p.SendBacks != 4 || strings.Join(by, " ") != "person mcp mcp person" || p.SendBackLog[3].Stage != "code" || p.SendBackLog[3].Reason != "Use banker's rounding." {
		t.Fatalf("the log: %d %+v", p.SendBacks, p.SendBackLog)
	}
}

// A replay of the MCP decision that reached the limit, written while its
// first send was still under way, is answered as that decision (not applied
// again), not refused at the limit it reached.
func TestASendBackReplayedAtTheLimitIsTheRecordedDecision(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	toReview(t, r, id)
	// The controller writes too: outcomeStep reads again when it wrote in between.
	if _, err := r.s.outcomeStep(r.p.UserID, id, func(o *store.GafferOutcome) bool {
		o.Sessions[0].SendBacks = maxSendBacks - 1
		return true
	}); err != nil {
		t.Fatal(err)
	}
	in := decisionFor(r.review(t, id), "send_back", 1)
	in.Notes, in.ByMCP = "Refunds are left out.", true
	first := false
	r.s.beforeBackWrite = func() {
		r.s.beforeBackWrite = nil
		_, _, _, applied, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in)
		first = applied && err == nil
	}
	_, _, d, applied, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in)
	if !first || err != nil || applied || d.RequestID != in.RequestID || d.Decision != "send_back" {
		t.Fatalf("the replay at the limit: first applied %v, then %+v applied %v: %v", first, d, applied, err)
	}
	if p := mustOutcome(t, r, id).Sessions[0]; p.SendBacks != maxSendBacks {
		t.Fatalf("send-backs after the replay: %d", p.SendBacks)
	}
}

// Gaffer's verify rounds count towards the same limit: after two send-backs by
// the person and one by the verify stage, the next verify that finds work
// leaves the delivery to the person, listing what was tried.
func TestTheVerifyStageStopsAtTheSendBackLimit(t *testing.T) {
	r := outcomeFixture(t)
	verdictModel(r, func() string {
		return `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"needs_work","note":"Refunds show three decimal places."}]`
	})
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, store.GafferCrew{AcceptDeliveriesMyself: true}); err != nil {
		t.Fatal(err)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	session := ""
	for i := 0; i < 2; i++ {
		p := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stage == 0 && p.SessionID != "" && p.SessionID != session
		})
		session = p.SessionID
		if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "code", "Not yet, round "+strconv.Itoa(i+1)+"."); err != nil {
			t.Fatal(err)
		}
	}
	p := driveStages(t, r, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "delivery_review" && strings.Contains(p.Note, "without you")
	})
	if p.VerifyRounds != 1 || p.SendBacks != 3 || len(p.Deliveries) != 1 || p.DeliveryAccepted {
		t.Fatalf("at the limit: rounds %d send-backs %d deliveries %+v", p.VerifyRounds, p.SendBacks, p.Deliveries)
	}
	if !strings.Contains(p.Note, "criterion 2 needing work, and the pipeline has been sent back 3 times") || !strings.Contains(p.Note, "Sent back to code by you: Not yet, round 2.") || !strings.Contains(p.Note, "by Gaffer's verify:") {
		t.Fatalf("note: %q", p.Note)
	}
}

// The merge gate's send-back counts towards the same limit: a pipeline sent
// back 3 times already goes to the person's delivery review instead, with
// what holds the merge back and what was tried.
// The person stops the outcome after the merge gate read the pipeline and
// before it sends the work back: the stop stands. Nothing is started again,
// and the delivery waits for the person.
func TestTheMergeGateDoesNotRestartAStoppedOutcome(t *testing.T) {
	r := outcomeFixture(t)
	stopped := false
	// Set before the controller starts, which is the only goroutine to run it;
	// it reads the outcome from the store, the account's only one.
	r.s.beforeBackWrite = func() {
		if stopped {
			return
		}
		stopped = true
		all, err := r.st.GafferOutcomesFor(r.p.UserID)
		for try := 0; err == nil && len(all) == 1 && try < 5; try++ {
			// As the person does when another write came first: read it again and stop it.
			var o store.GafferOutcome
			if o, err = r.st.GafferOutcomeFor(r.p.UserID, all[0].ID); err == nil {
				if _, err = r.s.StopOutcome(r.p.UserID, o.ID, o.Revision); !errors.Is(err, store.ErrGafferOutcomeBusy) {
					break
				}
			}
		}
		if err != nil || len(all) != 1 {
			t.Errorf("stopping the outcome: %d outcomes, %v", len(all), err)
		}
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	toReview(t, r, id)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Threads.Open = 1 })
	r.starter.mu.Unlock()
	launches := len(r.starter.asked())
	r.approveMerge(t, id)
	// Held for the person, or (the failure) sent back to its work.
	back := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" || p.SendBacks > 0 })
	r.startsNothingMore(t, launches)
	if o := mustOutcome(t, r, id); o.State != "stopped" || back.State != "delivery_review" || back.SendBacks != 0 || back.DeliveryAccepted {
		t.Fatalf("the gate after a stop: outcome %s, pipeline %s with %d send-backs: %q", o.State, back.State, back.SendBacks, back.Note)
	}
}

func TestTheMergeGateLeavesThePersonThePipelineAtTheSendBackLimit(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id, session := created.ID, ""
	for i := 0; i < 3; i++ {
		p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stage == 0 && p.SessionID != "" && p.SessionID != session
		})
		session = p.SessionID
		if _, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Not yet, round "+strconv.Itoa(i+1)+"."); err != nil {
			t.Fatal(err)
		}
	}
	toReview(t, r, id)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), 200), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Threads.Open = 1 })
	r.starter.mu.Unlock()
	launches := len(r.starter.asked())
	r.approveMerge(t, id)
	back := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
	r.startsNothingMore(t, launches)
	if back.SendBacks != 3 || back.DeliveryAccepted || back.MergeApproved {
		t.Fatalf("at the limit: %+v", back)
	}
	for _, want := range []string{"Delivery review. The pull request has a review thread open. It has been sent back 3 times, the most it is sent back without you.", "\nSent back to code by you: Not yet, round 3.", "\nNothing merges until you accept the delivery again."} {
		if !strings.Contains(back.Note, want) {
			t.Fatalf("the note leaves out %q: %q", want, back.Note)
		}
	}
}

// A pull request that keeps conflicting is sent back three times and then left
// to the person: the conflict starts no fourth round and no merge session.
func TestAConflictThatIsNotResolvedStopsAtTheSendBackLimit(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Mergeable, p.Base = "CONFLICTING", "main" })
	r.starter.mu.Unlock()
	for round := 1; ; round++ {
		// Reviewing and accepting are not held on the conflict: only the merge is.
		toReview(t, r, id)
		if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), byte(100+10*round)), "accept", byte(round))); err != nil {
			t.Fatal(err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
		launches := len(r.starter.asked())
		r.approveMerge(t, id)
		if round <= maxSendBacks {
			gateSentBack(t, r, id, launches)
			continue
		}
		back := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
		r.startsNothingMore(t, launches)
		if back.SendBacks != maxSendBacks || back.DeliveryAccepted || back.MergeApproved || back.Stages[3].StartedAt != 0 ||
			!strings.HasPrefix(back.Note, "Delivery review. The pull request conflicts with its base branch “main”. Send it back, and its agent is told to resolve the conflict. It has been sent back 3 times") ||
			!strings.Contains(back.Note, "by the merge gate: GitHub's pull request holds the merge back: the pull request conflicts with its base branch “main”.") {
			t.Fatalf("at the limit: %+v", back)
		}
		return
	}
}

// However much else holds the merge back, the 400 bytes a full prompt keeps of
// a send-back name the conflict and how to resolve it, and the log names it.
func TestAConflictIsToldFirstWhenTheListIsLong(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(r.evidenced(t, created.ID, r.review(t, created.ID), 100), "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.starter.mu.Lock()
	r.starter.work = prAt(func(p *terminalproto.InspectPull) {
		p.Mergeable, p.Base, p.Checks = "CONFLICTING", "main", nil
		for _, name := range []string{"1", "2", "3", "4", "5"} {
			p.Checks = append(p.Checks, terminalproto.InspectCheck{Name: "build and test on the machine (shard " + name + ")", State: "FAILURE"})
		}
	})
	r.starter.mu.Unlock()
	launches := len(r.starter.asked())
	r.approveMerge(t, created.ID)
	gateSentBack(t, r, created.ID, launches)
	asked := r.starter.asked()
	_, why, _ := strings.Cut(asked[len(asked)-1].Prompt, "Why: ")
	for _, want := range []string{conflictHowWords, conflictsWords + " “main”"} {
		if !strings.Contains(clipBytes(why, 400), want) {
			t.Fatalf("a full prompt loses %q: %q", want, clipBytes(why, 400))
		}
	}
	if log := mustOutcome(t, r, created.ID).Sessions[0].SendBackLog; len(log) != 1 || !strings.HasPrefix(log[0].Reason, "GitHub's pull request holds the merge back: "+conflictsWords+" “main”") {
		t.Fatalf("the log: %+v", log)
	}
}

// A pipeline with no criteria has no accepted commit, so its merge agent may
// resolve a conflict itself: the gate starts it as before.
func TestAConflictDoesNotHoldAPipelineWithoutCriteria(t *testing.T) {
	for _, mergeable := range []string{"CONFLICTING", "UNKNOWN"} {
		head := deliveryHead{state: commitVerified, commit: fixedHead, githubAsked: true, pull: &terminalproto.InspectPull{State: "OPEN", HeadOID: fixedHead, Mergeable: mergeable}}
		if against := policyFor(head, projectPolicy{}).against("that commit"); len(against) > 0 {
			t.Fatalf("%s is held outside the merge gate: %q", mergeable, against)
		}
		r := outcomeFixture(t)
		r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Mergeable = mergeable })
		o, item := store.GafferOutcome{OwnerID: r.p.UserID, ProjectID: r.project.ID}, store.GafferOutcomeSession{WorkDir: "/work/billing"}
		if stands, note, wait, _ := r.s.acceptedStillStands(context.Background(), o, item); !stands || wait {
			t.Fatalf("%s held a pipeline with no criteria: %q", mergeable, note)
		}
	}
	// A closed or merged pull request's word on conflicts is of nothing left to merge.
	for _, state := range []string{"CLOSED", "MERGED"} {
		for _, mergeable := range []string{"CONFLICTING", "UNKNOWN"} {
			head := deliveryHead{state: commitVerified, commit: fixedHead, githubAsked: true, pull: &terminalproto.InspectPull{State: state, HeadOID: fixedHead, Mergeable: mergeable}}
			if holds, note, _ := mergeGateHolds(head, projectPolicy{}, nil); !holds {
				t.Fatalf("%s and %s: %q", state, mergeable, note)
			}
		}
	}
}

// An acceptance outlives the trim of a pipeline's decisions, and the evidence
// of the commit last accepted is not dropped to make room (4D-3).
func TestAnAcceptanceAndItsEvidenceOutliveTheTrim(t *testing.T) {
	accepted, older, newer := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	row := store.GafferOutcomeSession{Deliveries: []store.GafferDeliveryDecision{{RequestID: "accepted", Decision: "accept", Commit: accepted}}}
	for i := 0; i < store.MaxGafferDeliveries; i++ {
		row.Deliveries = append(row.Deliveries, store.GafferDeliveryDecision{RequestID: "back" + strconv.Itoa(i), Decision: "send_back", Commit: newer})
	}
	trimDeliveries(&row)
	if len(row.Deliveries) != store.MaxGafferDeliveries || row.Deliveries[0].RequestID != "accepted" || row.Deliveries[1].RequestID != "back1" {
		t.Fatalf("the trim: %d decisions, first %q then %q", len(row.Deliveries), row.Deliveries[0].RequestID, row.Deliveries[1].RequestID)
	}
	// Acceptances alone over the limit: the oldest goes.
	only := store.GafferOutcomeSession{}
	for i := 0; i <= store.MaxGafferDeliveries; i++ {
		only.Deliveries = append(only.Deliveries, store.GafferDeliveryDecision{RequestID: "accept" + strconv.Itoa(i), Decision: "accept"})
	}
	trimDeliveries(&only)
	if len(only.Deliveries) != store.MaxGafferDeliveries || only.Deliveries[0].RequestID != "accept1" {
		t.Fatalf("acceptances alone: %d, first %q", len(only.Deliveries), only.Deliveries[0].RequestID)
	}
	// Acceptances, then the decision just recorded: the decision stays and the oldest acceptance goes.
	only.Deliveries = append(only.Deliveries, store.GafferDeliveryDecision{RequestID: "latest", Decision: "send_back"})
	trimDeliveries(&only)
	if last := only.Deliveries[len(only.Deliveries)-1]; len(only.Deliveries) != store.MaxGafferDeliveries || last.RequestID != "latest" || only.Deliveries[0].RequestID != "accept2" {
		t.Fatalf("the decision just recorded: %d, first %q, last %q", len(only.Deliveries), only.Deliveries[0].RequestID, last.RequestID)
	}

	// The accepted commit's evidence is the oldest; room is made from the other commit's.
	for i := 0; i < store.MaxGafferEvidence; i++ {
		commit := accepted
		if i >= store.MaxGafferEvidence/2 {
			commit = older
		}
		row.Evidence = append(row.Evidence, store.GafferEvidence{ID: "e" + strconv.Itoa(i), Commit: commit})
	}
	if !addEvidence(&row, store.GafferEvidence{ID: "new", Commit: newer}) {
		t.Fatal("no room was made")
	}
	kept := 0
	for _, ev := range row.Evidence {
		if ev.Commit == accepted {
			kept++
		}
	}
	if kept != store.MaxGafferEvidence/2 || len(row.Evidence) != store.MaxGafferEvidence || row.Evidence[len(row.Evidence)-1].ID != "new" {
		t.Fatalf("the accepted commit's evidence: %d of %d kept, %d in all", kept, store.MaxGafferEvidence/2, len(row.Evidence))
	}
	// With only the accepted commit's evidence there is no room, and nothing changes.
	full := store.GafferOutcomeSession{Deliveries: row.Deliveries[:1]}
	for i := 0; i < store.MaxGafferEvidence; i++ {
		full.Evidence = append(full.Evidence, store.GafferEvidence{ID: "e" + strconv.Itoa(i), Commit: accepted})
	}
	if addEvidence(&full, store.GafferEvidence{ID: "new", Commit: newer}) || len(full.Evidence) != store.MaxGafferEvidence {
		t.Fatal("the accepted commit's evidence was dropped to make room")
	}
}

// The person's own send-back tells the agent what GitHub holds against the work, as Gaffer's and the merge gate's do. A
// plan or design stage, which pushes nothing, is not told to put it right.
func TestThePersonsSendBackSaysWhatGitHubHolds(t *testing.T) {
	failing := func(p *terminalproto.InspectPull) { p.Checks[0].State, p.Threads.Open = "FAILURE", 1 }
	conflicting := func(p *terminalproto.InspectPull) { failing(p); p.Mergeable, p.Base = "CONFLICTING", "main" }
	const held = "the check “test” fails on commit "
	const conflict = "GitHub's pull request holds the merge back: the pull request conflicts with its base branch “main”"
	for name, c := range map[string]struct {
		stage string
		pull  func(*terminalproto.InspectPull)
		told  bool
		// named is whether the conflict is.
		named bool
	}{
		"to the code":              {"code", failing, true, false},
		"to the plan":              {"plan", conflicting, false, false},
		"all green":                {"code", func(*terminalproto.InspectPull) {}, false, false},
		"conflict":                 {"code", conflicting, true, true},
		"conflict alone":           {"code", func(p *terminalproto.InspectPull) { p.Mergeable, p.Base = "CONFLICTING", "main" }, false, true},
		"conflict with auto-merge": {"code", func(p *terminalproto.InspectPull) { conflicting(p); p.AutoMerge = true }, true, false},
		"at another commit": {"code", func(p *terminalproto.InspectPull) {
			failing(p)
			p.HeadOID = strings.Repeat("e", 40)
		}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			plan := deliveryInput(r, false)
			plan.Sessions[0].Stages = append([]OutcomeStageInput{{Kind: "plan", Tool: "opencode"}}, plan.Sessions[0].Stages...)
			created, err := r.s.CreateOutcome(r.p.UserID, plan)
			if err != nil {
				t.Fatal(err)
			}
			toReview(t, r, created.ID)
			r.starter.mu.Lock()
			r.starter.work = prAt(c.pull)
			r.starter.mu.Unlock()
			in := decisionFor(r.review(t, created.ID), "send_back", 1)
			in.Notes, in.Stage = "Rename the header too.", c.stage
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", in); err != nil {
				t.Fatal(err)
			}
			for _, st := range mustOutcome(t, r, created.ID).Sessions[0].Stages {
				if st.Kind != c.stage {
					continue
				}
				if strings.Contains(st.SentBack, conflict) != c.named || strings.Contains(st.SentBack, " To resolve the conflict, "+conflictSteps+".") != c.named {
					t.Fatalf("the conflict: told %q", st.SentBack)
				}
				if got := strings.Contains(st.SentBack, held+fixedHead[:12]) && strings.Contains(st.SentBack, "Put that right on this branch and push. Then answer each open review thread"); got != c.told || strings.Contains(st.SentBack, "GitHub's") != (c.told || c.named) || !strings.Contains(st.SentBack, "The reviewer's notes: Rename the header too.") {
					t.Fatalf("told %q", st.SentBack)
				}
			}
		})
	}
}

// So does the plain Send back…, outside a delivery review: the person's reason first, then what GitHub holds.
func TestAPlainSendBackSaysWhatGitHubHolds(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	id, _ := toReadyToMerge(t, r, deliveryInput(r, false))
	r.setWork(prAt(func(p *terminalproto.InspectPull) {
		p.Checks[0].State, p.Mergeable, p.Base = "FAILURE", "CONFLICTING", "main"
	}))
	o, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Rename the header.")
	if err != nil {
		t.Fatal(err)
	}
	want := "Sent back from the merge stage. Rename the header. GitHub's pull request holds the merge back: the pull request conflicts with its base branch “main” and the check “test” fails on commit " + fixedHead[:12] + ". Put that right on this branch and push. To resolve the conflict, " + conflictSteps + "."
	if got := o.Sessions[0].Stages[0].SentBack; got != want {
		t.Fatalf("told %q", got)
	}
	// A machine that does not answer leaves the person's own words, and the send-back goes through.
	r = outcomeFixture(t)
	r.s.StartGoalSupervisor()
	id, _ = toReadyToMerge(t, r, deliveryInput(r, false))
	r.setWork(func(string, bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{}, errors.New("offline")
	})
	if o, err = r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Rename the header."); err != nil || o.Sessions[0].Stages[0].SentBack != "Sent back from the merge stage. Rename the header." {
		t.Fatalf("%v, %+v", err, o.Sessions[0].Stages[0])
	}
}

// Sent back twice at once, by two tabs say, it is sent back once: the second finds it moved on while GitHub was read.
func TestASendBackDuringAnothersReadIsRefused(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	id, launches := toReadyToMerge(t, r, deliveryInput(r, false))
	r.s.beforeBackWrite = func() {
		r.s.beforeBackWrite = nil
		if _, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "The first."); err != nil {
			t.Error(err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	}
	_, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "The second.")
	r.startsNothingMore(t, launches+1)
	if p := mustOutcome(t, r, id).Sessions[0]; err == nil || !strings.Contains(err.Error(), "has just moved on") || p.SendBacks != 1 || p.State != "following" {
		t.Fatalf("%v, %+v", err, p)
	}
}

// A stage run again in a new session while GitHub is read keeps that session: a send-back that ended only the one it first
// saw would leave two agents at work in one folder.
func TestAStageRunAgainDuringTheReadOfGitHubIsNotSentBack(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	code := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	r.settle(t, id)
	g, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.st.ObserveGafferGoal(g, "needs_user", "Gaffer needs your decision. Read its latest review.", 0); err != nil {
		t.Fatal(err)
	}
	r.s.beforeBackWrite = sync.OnceFunc(func() {
		if _, err := r.s.RestartPipelineStage(r.p.UserID, id, code.Key, code.SessionID, mustOutcome(t, r, id).Revision); err != nil {
			t.Error(err)
		}
		r.piece(t, id, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.SessionID != code.SessionID
		})
	})
	launches := len(r.starter.asked())
	_, err = r.s.SendPipelineBack(r.p.UserID, id, code.Key, "code", "Rename the header.")
	r.startsNothingMore(t, launches+1)
	p := mustOutcome(t, r, id).Sessions[0]
	if err == nil || !strings.Contains(err.Error(), "has just moved on") || p.SendBacks != 0 || p.State != "following" || !r.s.sessionRunning(r.p.UserID, p.SessionID) {
		t.Fatalf("%v, %+v", err, p)
	}
}

// A Stop pressed while GitHub is read for the person's send-back or decision stands: nothing sets the outcome going again.
// Asked for again after the stop, it does, as it always has.
func TestAStopDuringTheReadOfGitHubStands(t *testing.T) {
	for _, kind := range []string{"plain", "send_back", "accept"} {
		t.Run(kind, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			in := deliveryInput(r, false)
			in.Sessions = append(in.Sessions, OutcomeSession{Title: "Docs", Prompt: "Write it up.", After: "Export API"})
			created, err := r.s.CreateOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			id := created.ID
			before := toReview(t, r, id)
			act := func() error { return nil }
			stop := func() {
				if _, err := r.s.StopOutcome(r.p.UserID, id, mustOutcome(t, r, id).Revision); err != nil {
					t.Error(err)
				}
			}
			decision := decisionFor(r.evidenced(t, id, r.review(t, id), 100), "accept", 1)
			if kind == "plain" {
				if _, _, _, _, err := r.s.DecideDelivery(t.Context(), r.p.UserID, id, "a", decision); err != nil {
					t.Fatal(err)
				}
				before = r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
				r.s.beforeBackWrite = sync.OnceFunc(stop)
				act = func() error {
					_, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Rename the header.")
					return err
				}
			} else {
				decision.Decision, decision.Notes = kind, "Rename the header."
				once := sync.OnceFunc(stop)
				r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
					if github {
						once()
					}
					return baseWork(github, nil), nil
				})
				act = func() error {
					_, _, _, _, err := r.s.DecideDelivery(t.Context(), r.p.UserID, id, "a", decision)
					return err
				}
			}
			launches := len(r.starter.asked())
			err = act()
			r.startsNothingMore(t, launches)
			o := mustOutcome(t, r, id)
			if p := o.Sessions[0]; err == nil || !strings.Contains(err.Error(), "was stopped") || o.State != "stopped" || p.State != before.State || p.SendBacks != 0 || len(p.Deliveries) != len(before.Deliveries) {
				t.Fatalf("%v, outcome %s, %+v", err, o.State, p)
			}
			if kind != "plain" && conflictCode(err) != "delivery_stopped" {
				t.Fatalf("code %q", conflictCode(err))
			}
			if err := act(); err != nil {
				t.Fatalf("asked for after the stop: %v", err)
			}
			if o := mustOutcome(t, r, id); o.Sessions[0].State == before.State {
				t.Fatalf("still %s", o.Sessions[0].State)
			}
		})
	}
}

// However long the lists before them, the person's notes reach the agent whole, up to their own 900 bytes.
func TestALongSendBackKeepsThePersonsNotes(t *testing.T) {
	var held []string
	view := DeliveryReviewView{}
	for i := range 20 {
		held = append(held, "the check “integration tests, shard "+strconv.Itoa(i)+" of 40” fails on this commit")
		view.Criteria = append(view.Criteria, DeliveryCriterionView{Text: strings.Repeat("Header shown. ", 12), Status: CriterionUnverified})
	}
	notes := strings.Repeat("é", 440) + " Last."
	got := sentBackWords(view, held, notes)
	if len(got) > maxDeliverySentBackBytes || !utf8.ValidString(got) || !strings.Contains(got, "The reviewer's notes: "+notes) || !strings.Contains(got, "shard 0 of 40") || !strings.Contains(got, "1. Header shown.") {
		t.Fatalf("%d bytes: %q", len(got), got)
	}
	// Nor do they take what the person wrote on a criterion: GitHub's list gives way first.
	view.Criteria = nil
	for i := range 5 {
		view.Criteria = append(view.Criteria, DeliveryCriterionView{Text: "The page shows part " + strconv.Itoa(i) + ".", Status: CriterionNeedsWork, Evidence: []DeliveryEvidenceView{{GafferEvidence: store.GafferEvidence{
			Kind: "note", Verdict: CriterionNeedsWork, Text: strings.Repeat("Too small. ", 14) + "End " + strconv.Itoa(i),
		}}}})
	}
	got = sentBackWords(view, held, strings.Repeat("n", 720))
	for i := range 5 {
		if !strings.Contains(got, "End "+strconv.Itoa(i)+")") {
			t.Errorf("the note on criterion %d was lost: %q", i+1, got)
		}
	}
	if len(got) > maxDeliverySentBackBytes || !strings.Contains(got, "shard 0 of 40") || !strings.Contains(got, "Put that right on this branch and push.") {
		t.Fatalf("%d bytes: %q", len(got), got)
	}
	// A prompt with no room keeps the beginning of the words, and the history shows no more: that is what the person wrote.
	words := sentBackWords(DeliveryReviewView{}, held, "Rename the header to Invoices too.")
	item := store.GafferOutcomeSession{Title: "Export API", Prompt: strings.Repeat("p", 5000), Stages: []store.GafferOutcomeStage{{Kind: "code", SentBack: words, Brief: "Do it."}}}
	item.Criteria = []store.GafferCriterion{{ID: "c1", Text: strings.Repeat("c", 240)}}
	for len(item.Prompt) < MaxOutcomePromptBytes {
		prompt, ok := stagePrompt(store.GafferOutcome{}, item, 0)
		if !ok {
			break
		}
		if !strings.Contains(prompt, "Rename the header to Invoices too.") {
			t.Fatalf("the notes were cut: %q", prompt)
		}
		item.Prompt += strings.Repeat("p", 100)
	}
	if reason := sendBackReason(words); !strings.HasPrefix(reason, "The reviewer's notes: Rename the header") {
		t.Fatalf("the history says %q", reason)
	}
}
