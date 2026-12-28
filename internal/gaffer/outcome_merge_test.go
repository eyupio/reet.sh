package gaffer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (r *outcomeRig) setWork(fn func(dir string, github bool) (terminalproto.InspectResult, error)) {
	r.starter.mu.Lock()
	r.starter.work = fn
	r.starter.mu.Unlock()
}

func mergedPullResult(head, state string, mergedAt int64) *terminalproto.InspectPull {
	return &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: state, MergedAt: mergedAt, HeadOID: head, DetailKnown: true}
}

func baseWork(github bool, pull *terminalproto.InspectPull) terminalproto.InspectResult {
	got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
	if github {
		got.Pull = pull
	}
	return got
}

func TestAMergedPullRequestEndsAFollowingSessionOnReconciliation(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Do it."}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	session, conversation := piece.SessionID, piece.ConversationID
	r.settle(t, created.ID)

	open := mergedPullResult(fixedHead, "OPEN", 0)
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		return baseWork(github, open), nil
	})
	r.s.advanceOutcomes(t.Context())
	piece = r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.PullNumber == 7 })
	if piece.State != "following" || piece.PullURL != open.URL {
		t.Fatalf("remembered pull: %+v", piece)
	}

	merged := mergedPullResult(fixedHead, "MERGED", time.Now().UnixMilli())
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		return baseWork(github, merged), nil
	})
	r.s.advanceOutcomes(t.Context())
	o := mustOutcome(t, r, created.ID)
	piece = o.Sessions[0]
	if piece.State != "done" || !strings.Contains(piece.Note, "merged on GitHub") || o.ArchivedAt != 0 {
		t.Fatalf("pipeline after merge: %+v", piece)
	}
	if row, err := r.st.TerminalSessionFor(r.p.UserID, session); err != nil || row.State != terminalproto.Ended {
		t.Fatalf("session after merge: %+v %v", row, err)
	}
	if len(r.starter.closed()) != 1 || r.starter.closed()[0] != session {
		t.Fatalf("ended sessions: %v", r.starter.closed())
	}
	if g, err := r.st.GafferGoalFor(r.p.UserID, conversation); err != nil || g.State != "stopped" {
		t.Fatalf("goal after merge: %+v %v", g, err)
	}
	r.starter.mu.Lock()
	askedPull, worked := r.starter.pull, r.starter.worked
	r.starter.mu.Unlock()
	if askedPull != 7 {
		t.Fatalf("the second read asked for pull %d, want the remembered 7", askedPull)
	}
	// A repeated reconciliation does nothing more and asks GitHub nothing.
	r.s.advanceOutcomes(t.Context())
	r.starter.mu.Lock()
	again := r.starter.worked
	r.starter.mu.Unlock()
	if again != worked || len(r.starter.closed()) != 1 {
		t.Fatalf("duplicate reconciliation: reads %d -> %d, ended %v", worked, again, r.starter.closed())
	}
}

func TestAClosedUnmergedOrUnreadablePullRequestNeverCompletesASession(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Do it."}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	session, conversation := piece.SessionID, piece.ConversationID
	r.settle(t, created.ID)

	closed := mergedPullResult(fixedHead, "CLOSED", 0)
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		return baseWork(github, closed), nil
	})
	r.s.advanceOutcomes(t.Context())
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "following" || len(r.starter.closed()) != 0 {
		t.Fatalf("closed pull completed the pipeline: %+v %v", p, r.starter.closed())
	}

	// A pull request merged at another commit, or without GitHub naming its
	// head commit, is not this work's confirmed merge either.
	for _, unconfirmed := range []*terminalproto.InspectPull{
		mergedPullResult(strings.Repeat("b", 40), "MERGED", time.Now().UnixMilli()),
		mergedPullResult("", "MERGED", time.Now().UnixMilli()),
	} {
		r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
			return baseWork(github, unconfirmed), nil
		})
		r.s.advanceOutcomes(t.Context())
		if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "following" || len(r.starter.closed()) != 0 {
			t.Fatalf("unconfirmed merge completed the pipeline: %+v %v", p, r.starter.closed())
		}
	}

	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		return terminalproto.InspectResult{}, errors.New("machine offline")
	})
	r.s.advanceOutcomes(t.Context())
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.State != "following" || len(r.starter.closed()) != 0 {
		t.Fatalf("failed read completed the pipeline: %+v %v", p, r.starter.closed())
	}
	if g, err := r.st.GafferGoalFor(r.p.UserID, conversation); err != nil || g.State != "active" {
		t.Fatalf("goal after unreadable pull: %+v %v", g, err)
	}
	if row, err := r.st.TerminalSessionFor(r.p.UserID, session); err != nil || row.State != terminalproto.Running {
		t.Fatalf("session was ended without a merge: %+v %v", row, err)
	}
}

// A merge while the babysitting stage follows finishes the pipeline without
// starting a merge session, and an unrelated pipeline in the same outcome is
// left running.
func TestAMergeDuringBabysittingCompletesOnlyItsOwnPipeline(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{
		{Title: "Export API", Prompt: "Do it.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "babysit", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}},
		{Title: "Export button", Prompt: "Do it."},
	}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	var firstDir, secondSession string
	for {
		o, err := r.st.GafferOutcomeFor(r.p.UserID, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(o.Sessions) == 2 && o.Sessions[0].State == "following" && o.Sessions[1].State == "following" && o.Sessions[1].ConversationID != "" {
			firstDir, secondSession = o.Sessions[0].WorkDir, o.Sessions[1].SessionID
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pipelines never followed: %+v", o.Sessions)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Hand the first pipeline's code stage over, so its babysitting stage follows.
	code := mustOutcome(t, r, created.ID).Sessions[0]
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Raised the pull request.", "gaffer")
	piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	beforeLaunches := len(r.starter.asked())
	r.settle(t, created.ID)

	merged := mergedPullResult(fixedHead, "MERGED", time.Now().UnixMilli())
	open := mergedPullResult(fixedHead, "OPEN", 0)
	r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
		if dir == firstDir {
			return baseWork(github, merged), nil
		}
		return baseWork(github, open), nil
	})
	r.s.advanceOutcomes(t.Context())
	deadline = time.Now().Add(15 * time.Second)
	for {
		o := mustOutcome(t, r, created.ID)
		if o.Sessions[0].State == "done" {
			if o.Sessions[1].State != "following" || o.Sessions[1].SessionID != secondSession {
				t.Fatalf("unrelated pipeline changed: %+v", o.Sessions[1])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("babysitting pipeline never finished: %+v", o.Sessions[0])
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(r.starter.asked()) != beforeLaunches {
		t.Fatalf("a merge session was started after the external merge: %d -> %d", beforeLaunches, len(r.starter.asked()))
	}
	ended := map[string]bool{}
	for _, id := range r.starter.closed() {
		ended[id] = true
	}
	if !ended[piece.SessionID] || ended[secondSession] {
		t.Fatalf("ended sessions: %v, want %s and not %s", r.starter.closed(), piece.SessionID, secondSession)
	}
	o := mustOutcome(t, r, created.ID)
	if o.Sessions[0].Stages[1].State != "done" || o.Sessions[0].Stages[1].ClosedBy != "github" || o.Sessions[0].Stages[2].ClosedBy != "github" {
		t.Fatalf("stages after external merge: %+v", o.Sessions[0].Stages)
	}
	if row, err := r.st.TerminalSessionFor(r.p.UserID, secondSession); err != nil || row.State != terminalproto.Running {
		t.Fatalf("unrelated session: %+v %v", row, err)
	}
}

// A merge during a merge stage records the stage done by GitHub and ends its
// session; a stuck following session whose session already ended recovers.
func TestAMergedMergeStageAndAStuckSessionRecover(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stages bool
		stuck  bool
	}{{"merge stage", true, false}, {"stuck session", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			in := r.in
			in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Do it."}}
			if tc.stages {
				in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
			}
			created, err := r.s.CreateOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
			if tc.stages {
				r.s.stageHandedOver(r.p.UserID, piece.ConversationID, "Done.", "gaffer")
				r.mergeWaits(t, created.ID, 1)
				r.approveMerge(t, created.ID)
				piece = r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
			}
			session := piece.SessionID
			r.settle(t, created.ID)
			if tc.stuck {
				r.endSession(t, session, false)
			}
			merged := mergedPullResult(fixedHead, "MERGED", time.Now().UnixMilli())
			r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
				return baseWork(github, merged), nil
			})
			r.s.advanceOutcomes(t.Context())
			done := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
			if tc.stages && (done.Stages[1].State != "done" || done.Stages[1].ClosedBy != "github") {
				t.Fatalf("merge stage: %+v", done.Stages[1])
			}
			if row, err := r.st.TerminalSessionFor(r.p.UserID, session); err != nil || row.State != terminalproto.Ended {
				t.Fatalf("session: %+v %v", row, err)
			}
		})
	}
}

// Merging a delivery nobody accepted does not call it accepted: the merge is
// recorded, the session ends, and the pipeline waits for delivery review.
func TestAMergeOfAnUnacceptedDeliveryStopsAtDeliveryReview(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	v := r.review(t, created.ID)
	v = r.evidenced(t, created.ID, v, 100)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && p.DeliveryAccepted })
	r.approveMerge(t, created.ID)
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stages[p.Stage].Kind == "merge"
	})
	r.settle(t, created.ID)

	later := strings.Repeat("b", 40)
	unreviewed := mergedPullResult(later, "MERGED", time.Now().UnixMilli())
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := baseWork(github, unreviewed)
		got.Head = later
		return got, nil
	})
	log := recordAudit(r.s)
	r.s.advanceOutcomes(t.Context())
	piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
	if piece.DeliveryAccepted || piece.MergeApproved || piece.Note != deliveryMergedUnreviewedNote || piece.Stages[piece.Stage].ClosedBy != "github" {
		t.Fatalf("unaccepted merge: %+v", piece)
	}
	if row, err := r.st.TerminalSessionFor(r.p.UserID, merge.SessionID); err != nil || row.State != terminalproto.Ended {
		t.Fatalf("merge session after external merge: %+v %v", row, err)
	}
	// The review is logged before the session is ended: a stop made while that takes its time comes after it.
	order := []string{}
	for _, row := range log.all() {
		if row.action == "gaffer-pipeline-waiting-delivery" || row.action == "gaffer-session-ended" {
			order = append(order, row.action)
		}
	}
	if !slices.Equal(order, []string{"gaffer-pipeline-waiting-delivery", "gaffer-session-ended"}) {
		t.Fatalf("logged in this order: %v", order)
	}
}

// A merge already recorded behind the stage in hand does not cut a later stage
// short: the pull request is still merged, but the post-merge stage keeps its
// session and finishes on its own terms.
func TestAMergeBehindTheStageInHandDoesNotEndAPostMergeStage(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Do it."}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.ConversationID != "" })
	session := piece.SessionID
	r.settle(t, created.ID)
	r.change(t, created.ID, func(o *store.GafferOutcome) {
		row := &o.Sessions[0]
		row.Stages = []store.GafferOutcomeStage{
			{Kind: "merge", State: "done", ClosedBy: "github"},
			{Kind: "test", State: "running", SessionID: session},
		}
		row.Stage = 1
	})

	merged := mergedPullResult(fixedHead, "MERGED", time.Now().UnixMilli())
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		return baseWork(github, merged), nil
	})
	r.s.advanceOutcomes(t.Context())
	if got := mustOutcome(t, r, created.ID).Sessions[0]; got.State != "following" || got.Stage != 1 || got.Stages[1].State != "running" {
		t.Fatalf("post-merge stage was cut short: %+v", got)
	}
	if row, err := r.st.TerminalSessionFor(r.p.UserID, session); err != nil || row.State != terminalproto.Running {
		t.Fatalf("post-merge session: %+v %v", row, err)
	}
}

// Merging from the session while the delivery waits for review leaves the
// folder on the base branch. The review stays on the commit that merged, with
// its evidence, and accepting it finishes the pipeline with no merge session.
func TestAMergeDuringDeliveryReviewKeepsItsEvidenceAndFinishesOnAccept(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, created.ID)
	r.evidenced(t, created.ID, r.review(t, created.ID), 100)
	r.settle(t, created.ID)
	r.change(t, created.ID, func(o *store.GafferOutcome) { o.Sessions[0].PullNumber = 7 })

	merged := mergedPullResult(fixedHead, "MERGED", time.Now().UnixMilli())
	merged.Base = "main"
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := baseWork(github, merged)
		got.Branch, got.Head = "main", strings.Repeat("b", 40)
		return got, nil
	})
	v := r.review(t, created.ID)
	if v.Commit != fixedHead || len(withoutEvidenceNow(v)) != 0 || v.Criteria[0].Status != CriterionPassed {
		t.Fatalf("review after the merge: %+v", v)
	}
	launches := len(r.starter.asked())
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, created.ID, "a", decisionFor(v, "accept", 1)); err != nil {
		t.Fatal(err)
	}
	done := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	if done.Stages[done.Stage].ClosedBy != "github" || len(r.starter.asked()) != launches {
		t.Fatalf("after accepting: %+v launches %d -> %d", done, launches, len(r.starter.asked()))
	}

	// Work started again since the merge is new work, not what merged.
	item := done
	item.Stages = []store.GafferOutcomeStage{{Kind: "code", StartedAt: merged.MergedAt + 1}}
	if mergedAndLeft(terminalproto.InspectResult{Branch: "main", Pull: merged}, item) {
		t.Fatal("work sent back after the merge was read as merged")
	}
}
