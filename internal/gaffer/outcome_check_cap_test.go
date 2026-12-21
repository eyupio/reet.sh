package gaffer

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// overCap is a machine reading a pull request with 45 passing checks, "deploy"
// the last on GitHub. A newer machine (inspect-required-v1) puts the checks it
// was asked for first; an older one is never asked for any and cuts the list
// at the cap, as before.
func overCap(r *outcomeRig, newer bool) func(string, bool) (terminalproto.InspectResult, error) {
	return func(_ string, github bool) (terminalproto.InspectResult, error) {
		got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
		if !github {
			return got, nil
		}
		r.starter.mu.Lock()
		required := r.starter.required
		r.starter.mu.Unlock()
		if !newer {
			required = nil // the controller sends an older machine none
		}
		var checks []terminalproto.InspectCheck
		for i := range 44 {
			checks = append(checks, terminalproto.InspectCheck{Name: fmt.Sprintf("unit %02d", i), State: "SUCCESS"})
		}
		checks = append(checks, terminalproto.InspectCheck{Name: "deploy", State: "SUCCESS"})
		named := func(c terminalproto.InspectCheck) bool { return slices.Contains(required, c.Name) }
		slices.SortStableFunc(checks, func(a, b terminalproto.InspectCheck) int {
			if named(a) != named(b) && named(a) {
				return -1
			} else if named(a) != named(b) {
				return 1
			}
			return 0
		})
		got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: fixedHead,
			Checks: checks[:terminalproto.MaxInspectChecks], More: true, RequiredFirst: len(required) > 0,
			Threads: &terminalproto.InspectThreads{}, Reviews: &terminalproto.InspectReviews{}, DetailKnown: true}
		return got, nil
	}
}

// A required check past the machine's first 40 checks is found when the
// machine knows to report the named checks first, so the merge goes ahead. An
// older machine keeps today's behaviour, the merge waiting on a check it did
// not report, and the note now says the check may be past its cap (the
// person's choice, 21 December 2026). A project that names no checks sends
// none.
func TestARequiredCheckPastTheMachinesCapIsFound(t *testing.T) {
	waiting := "Ready to merge. Waiting for the check “deploy” to finish on commit " + commitShort(fixedHead) +
		". This machine reports only its first 40 checks, so a required check may be past them. Update reet on the machine."
	for _, tc := range []struct {
		name   string
		newer  bool
		policy store.DeliveryPolicy
		asked  []string
		note   string // "" for a merge that starts
	}{
		{"a newer machine", true, store.DeliveryPolicy{RequiredChecks: "deploy"}, []string{"deploy"}, ""},
		{"an older machine", false, store.DeliveryPolicy{RequiredChecks: "deploy"}, []string{"deploy"}, waiting},
		{"no required checks", true, store.DeliveryPolicy{}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			withPolicy(t, r, tc.policy)
			r.starter.work = overCap(r, tc.newer)
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
			if err != nil {
				t.Fatal(err)
			}
			id, merge := created.ID, len(created.Sessions[0].Stages)-1
			for {
				p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
					return p.State == "ready_to_merge" || p.State == "following" && p.ConversationID != ""
				})
				if p.State != "following" {
					break
				}
				r.s.stageHandedOver(r.p.UserID, p.ConversationID, "The "+p.Stages[p.Stage].Kind+" stage is finished.", "gaffer")
				at := p.Stage
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "following" || p.Stage != at })
			}
			launches := len(r.starter.asked())
			r.approveMerge(t, id)
			if tc.note == "" {
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == merge })
			} else {
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "Waiting for the check") })
				r.startsNothingMore(t, launches)
				if held := mustOutcome(t, r, id).Sessions[0]; held.Note != tc.note || !held.MergeApproved {
					t.Fatalf("held: approved %v, note %q", held.MergeApproved, held.Note)
				}
			}
			r.starter.mu.Lock()
			asked := r.starter.required
			r.starter.mu.Unlock()
			if !slices.Equal(asked, tc.asked) {
				t.Fatalf("the merge gate named %v, want %v", asked, tc.asked)
			}
		})
	}
}

// A newer machine that reports a named check missing says nothing of the cap:
// with the named checks first, missing means not reported. Nor does an older
// machine whose list was not cut.
func TestTheCapNoteNeedsACutListFromAnOlderMachine(t *testing.T) {
	policy := projectPolicy{DeliveryPolicy: store.DeliveryPolicy{RequiredChecks: "deploy"}}
	for _, tc := range []struct {
		name              string
		more, first, want bool
	}{{"older, cut", true, false, true}, {"older, whole", false, false, false}, {"newer, cut", true, true, false}} {
		head := deliveryHead{state: commitVerified, commit: fixedHead, pull: &terminalproto.InspectPull{State: "OPEN", HeadOID: fixedHead,
			Checks: []terminalproto.InspectCheck{{Name: "test", State: "SUCCESS"}}, More: tc.more, RequiredFirst: tc.first}}
		_, note, wait := mergeGateHolds(head, policy, nil)
		if !wait || strings.Contains(note, "first 40 checks") != tc.want {
			t.Fatalf("%s: wait %v, note %q", tc.name, wait, note)
		}
	}
}

// A request carries at most the checks a project can name.
func TestARequestCanCarryEveryCheckAProjectNames(t *testing.T) {
	if terminalproto.MaxInspectRequired != store.MaxRequiredChecks {
		t.Fatalf("a request carries %d names, a project names up to %d", terminalproto.MaxInspectRequired, store.MaxRequiredChecks)
	}
}

// A pull request GitHub gives no head commit for has no checks that can be
// read as the work's, so the merge waits, whether the pipeline has criteria or
// not, instead of merging on checks nobody read.
func TestAPullRequestWithoutAHeadCommitMakesTheMergeWait(t *testing.T) {
	noHead := func(p *terminalproto.InspectPull) { p.HeadOID = ""; p.Checks[1].State = "FAILURE" }
	head := deliveryHead{state: commitVerified, commit: fixedHead, pull: &terminalproto.InspectPull{State: "OPEN",
		Checks: []terminalproto.InspectCheck{{Name: "test", State: "FAILURE"}}}}
	if holds, note, wait := mergeGateHolds(head, projectPolicy{}, nil); holds || !wait || note != headUnknownWords {
		t.Fatalf("with criteria: holds %v, wait %v, note %q", holds, wait, note)
	}

	r := outcomeFixture(t)
	r.starter.work = prAt(noHead)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	for {
		p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
			return p.State == "ready_to_merge" || p.State == "following" && p.ConversationID != ""
		})
		if p.State != "following" {
			break
		}
		r.s.stageHandedOver(r.p.UserID, p.ConversationID, "The "+p.Stages[p.Stage].Kind+" stage is finished.", "gaffer")
		at := p.Stage
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "following" || p.Stage != at })
	}
	launches := len(r.starter.asked())
	r.approveMerge(t, id)
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.Note == headUnknownWords })
	r.startsNothingMore(t, launches)
	if held := mustOutcome(t, r, id).Sessions[0]; !held.MergeApproved || held.Note != headUnknownWords {
		t.Fatalf("without criteria: approved %v, note %q", held.MergeApproved, held.Note)
	}
}
