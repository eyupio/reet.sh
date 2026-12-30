package gaffer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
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

// toReadyToMerge runs an outcome's first pipeline until its merge waits for the person, its delivery accepted if it has criteria.
func toReadyToMerge(t *testing.T, r *outcomeRig, in OutcomeInput) (id string, launches int) {
	t.Helper()
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	for {
		p := r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool {
			return isFollowed(p) || p.State == "delivery_review" || p.State == "ready_to_merge"
		})
		switch p.State {
		case "ready_to_merge":
			return o.ID, len(r.starter.asked())
		case "delivery_review":
			if _, _, _, _, err := r.s.DecideDelivery(t.Context(), r.p.UserID, o.ID, "a", decisionFor(r.evidenced(t, o.ID, r.review(t, o.ID), 100), "accept", 1)); err != nil {
				t.Fatal(err)
			}
		default:
			r.s.stageHandedOver(r.p.UserID, p.ConversationID, "Done.", "gaffer")
		}
		r.piece(t, o.ID, func(now store.GafferOutcomeSession) bool { return now.State != p.State || now.Stage != p.Stage })
	}
}

// githubHas is a folder at one commit whose pull request GitHub has in the given state at another.
func githubHas(folder, head, state string) func(string, bool) (terminalproto.InspectResult, error) {
	pull := mergedPullResult(head, state, 0)
	if state == "MERGED" {
		pull.MergedAt = time.Now().UnixMilli()
	}
	return func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := baseWork(github, pull)
		got.Head = folder
		return got, nil
	}
}

// The person merges on GitHub instead of approving the merge: the pipeline moves on, starts no merge session, and calls
// only what was accepted accepted.
func TestAMergeMadeByHandAtReadyToMerge(t *testing.T) {
	later := strings.Repeat("b", 40)
	for name, c := range map[string]struct {
		criteria, known, reworded bool
		folder, head, state, want string
		early                     bool
	}{
		"no criteria":                         {folder: fixedHead, head: fixedHead, state: "MERGED", want: "done"},
		"no criteria, pull request known":     {known: true, folder: fixedHead, head: fixedHead, state: "MERGED", want: "done"},
		"accepted":                            {criteria: true, folder: fixedHead, head: fixedHead, state: "MERGED", want: "done"},
		"accepted, pull request known":        {criteria: true, known: true, folder: fixedHead, head: fixedHead, state: "MERGED", want: "done"},
		"at a commit nobody accepted":         {criteria: true, folder: later, head: later, state: "MERGED", want: "delivery_review"},
		"criteria reworded since":             {criteria: true, reworded: true, folder: fixedHead, head: fixedHead, state: "MERGED", want: "delivery_review"},
		"branch updated, then merged":         {criteria: true, folder: fixedHead, head: later, state: "MERGED", want: "delivery_review"},
		"updated, then merged, no criteria":   {folder: fixedHead, head: later, state: "MERGED", want: "done"},
		"merged before the work was done":     {criteria: true, folder: fixedHead, head: later, state: "MERGED", want: "ready_to_merge", early: true},
		"accepted, its folder moved on since": {criteria: true, folder: later, head: fixedHead, state: "MERGED", want: "done"},
		"still open":                          {criteria: true, folder: fixedHead, head: fixedHead, state: "OPEN", want: "ready_to_merge"},
		"closed without merging":              {criteria: true, folder: fixedHead, head: fixedHead, state: "CLOSED", want: "ready_to_merge"},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			in := pipelineInput(r, false)
			if c.criteria {
				in = deliveryInput(r, false)
			}
			id, launches := toReadyToMerge(t, r, in)
			r.settle(t, id)
			r.change(t, id, func(o *store.GafferOutcome) {
				if c.known {
					o.Sessions[0].PullNumber = 7
				}
				if c.reworded {
					o.Sessions[0].Criteria[0].Text, o.Sessions[0].CriteriaRevision = "Another.", o.Sessions[0].CriteriaRevision+1
				}
			})
			r.setWork(githubHas(c.folder, c.head, c.state))
			if c.early {
				r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
					got, err := githubHas(c.folder, c.head, c.state)(dir, github)
					if got.Pull != nil {
						got.Pull.MergedAt -= time.Hour.Milliseconds()
					}
					return got, err
				})
			}
			at := ""
			if c.folder != c.head {
				at = " It merged at " + c.head[:12] + ", which this pipeline's folder is not at"
			}
			log := recordAudit(r.s)
			r.s.reconcileMerged(t.Context())
			p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == c.want })
			r.startsNothingMore(t, launches)
			if p.PullNumber != 7 || p.MergeApproved {
				t.Fatalf("%+v", p)
			}
			switch c.want {
			case "done":
				if p.Stages[p.Stage].Kind != "merge" || p.Stages[p.Stage].ClosedBy != "github" || log.count("gaffer-pipeline-done") != 1 {
					t.Fatalf("%+v, logged %v", p, log.lines())
				}
			case "delivery_review":
				if p.DeliveryAccepted || !strings.HasPrefix(p.Note, deliveryMergedUnreviewedNote+at) || log.count("gaffer-pipeline-waiting-delivery") != 1 {
					t.Fatalf("%+v, logged %v", p, log.lines())
				}
			default:
				if p.Note != mergeWaitNote(p) || p.DeliveryAccepted != c.criteria || len(log.lines()) != 0 {
					t.Fatalf("%+v, logged %v", p, log.lines())
				}
			}
		})
	}
}

// An approval given before reet knows the pull request's number asks GitHub first too: one already merged, at the commit
// of the folder or at one GitHub made of it since, starts no merge session.
func TestAnApprovalOfAMergeReetHasNotSeenStartsNoMerge(t *testing.T) {
	for name, c := range map[string]struct {
		criteria bool
		head     string
		want     string
	}{
		"accepted":                  {true, fixedHead, "done"},
		"no criteria":               {false, fixedHead, "done"},
		"accepted, branch updated":  {true, strings.Repeat("b", 40), "delivery_review"},
		"no criteria, then updated": {false, strings.Repeat("b", 40), "done"},
	} {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			in := pipelineInput(r, false)
			if c.criteria {
				in = deliveryInput(r, false)
			}
			id, launches := toReadyToMerge(t, r, in)
			// Only the approval looks: reconcileMerged would notice the merge first.
			r.s.reconciling.Lock()
			defer r.s.reconciling.Unlock()
			r.setWork(githubHas(fixedHead, c.head, "MERGED"))
			if p := mustOutcome(t, r, id).Sessions[0]; p.PullNumber != 0 {
				t.Fatalf("the number is known: %+v", p)
			}
			r.approveMerge(t, id)
			p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == c.want || p.State == "following" })
			r.startsNothingMore(t, launches)
			if p.State != c.want || p.MergeApproved && c.want != "done" {
				t.Fatalf("%+v", p)
			}
		})
	}
}

// A pipeline that waits for one merged by hand starts once it is done, and not while what merged is still to be reviewed.
func TestAPipelineWaitingForAHandMergedOneStartsOnce(t *testing.T) {
	for _, accepted := range []bool{true, false} {
		r := outcomeFixture(t)
		r.s.StartGoalSupervisor()
		in := deliveryInput(r, false)
		in.Sessions = append(in.Sessions, OutcomeSession{Title: "Second", Prompt: "Do the second.", After: in.Sessions[0].Title})
		id, launches := toReadyToMerge(t, r, in)
		head := fixedHead
		if !accepted {
			head = strings.Repeat("b", 40)
		}
		r.setWork(githubHas(head, head, "MERGED"))
		r.s.reconcileMerged(t.Context())
		if accepted {
			r.at(t, id, 1, isFollowed)
			launches++
		} else {
			r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "delivery_review" })
		}
		r.startsNothingMore(t, launches)
		if merges(r.starter.asked()) != 0 {
			t.Fatal("a merge session was started")
		}
	}
}

// The person approves the merge while GitHub is being read, which then says it is merged: it is recorded once and no session merges.
func TestAnApprovalDuringAHandMergeStartsNoMerge(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	id, launches := toReadyToMerge(t, r, deliveryInput(r, false))
	r.settle(t, id)
	r.change(t, id, func(o *store.GafferOutcome) {
		o.Sessions[0].PullNumber, o.Sessions[0].PullURL = 7, mergedPullResult("", "", 0).URL
	})
	log := recordAudit(r.s)
	reading, release, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	merged := githubHas(fixedHead, fixedHead, "MERGED")
	r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
		if github {
			once.Do(func() { close(reading); <-release })
		}
		return merged(dir, github)
	})
	go func() { defer close(over); r.s.reconcileMerged(context.Background()) }()
	free := sync.OnceFunc(func() { close(release) })
	defer func() { free(); <-over }()
	select {
	case <-reading:
	case <-time.After(15 * time.Second):
		t.Fatal("GitHub was not asked about a pipeline at Ready to merge")
	}
	r.approveMerge(t, id)
	free()
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	r.startsNothingMore(t, launches)
	if log.count("gaffer-pipeline-done") != 1 {
		t.Fatalf("logged %v", log.lines())
	}
}

// A machine reads one GitHub view at a time, and a merge just approved needs it too: one pipeline at Ready to merge is
// read a pass on each machine, the one read longest ago, and none again within checksEvery.
func TestReadyPipelinesAreReadOneAPass(t *testing.T) {
	asksGitHubEvery(t, time.Minute)
	r := outcomeFixture(t)
	var mu sync.Mutex
	var read []string
	r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
		if mu.Lock(); github {
			read = append(read, dir)
		}
		mu.Unlock()
		return githubHas(fixedHead, fixedHead, "OPEN")(dir, github)
	})
	machine := r.starter.agent
	ready := func(n string, state string) {
		o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{ID: strings.Repeat(n, 32), AgentID: machine, ProjectID: r.project.ID, Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", WorkDir: "/work/" + n, Stages: []store.GafferOutcomeStage{{Kind: "merge"}}}}})
		if err != nil {
			t.Fatal(err)
		}
		r.change(t, o.ID, func(o *store.GafferOutcome) { o.State, o.Sessions[0].State = state, "ready_to_merge" })
	}
	for _, n := range []string{"1", "2", "3"} {
		ready(n, "settled")
	}
	ready("4", "stopped")
	for pass := 1; pass <= 5; pass++ {
		r.s.reconcileMerged(t.Context())
		if len(read) != min(pass, 3) {
			t.Fatalf("after pass %d these were read: %v", pass, read)
		}
	}
	if slices.Sort(read); !slices.Equal(read, []string{"/work/1", "/work/2", "/work/3"}) {
		t.Fatalf("read %v", read)
	}
	// Due again, the one read longest ago comes first.
	for key := range r.s.readyAsked {
		ago := 2 * time.Minute
		if strings.HasPrefix(key, "2") {
			ago = 3 * time.Minute
		}
		r.s.readyAsked[key] = time.Now().Add(-ago)
	}
	read = nil
	r.s.reconcileMerged(t.Context())
	if !slices.Equal(read, []string{"/work/2"}) {
		t.Fatalf("read %v, want the one read longest ago", read)
	}
	// Another machine's are read beside them, not after them.
	machine = "another"
	ready("5", "settled")
	ready("6", "settled")
	read = nil
	r.s.reconcileMerged(t.Context())
	if slices.Sort(read); len(read) != 2 || read[0] >= "/work/5" || read[1] < "/work/5" {
		t.Fatalf("read %v, want one of each machine", read)
	}
}
