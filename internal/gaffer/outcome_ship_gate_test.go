package gaffer

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// shipPull is the pipeline's folder and its pull request on GitHub, as the
// machine reports them, with a pull request that can be merged and that
// counts every merge made of it.
type shipPull struct {
	mu           sync.Mutex
	local, pr    string
	check        string
	merged       bool
	merges       int
	threadsOpen  int
	reviewsBlock int
}

func (p *shipPull) read(_ string, github bool) (terminalproto.InspectResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: p.local}
	if !github {
		return got, nil
	}
	pull := &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "OPEN", HeadOID: p.pr,
		Checks:  []terminalproto.InspectCheck{{Name: "test", State: p.check}},
		Threads: &terminalproto.InspectThreads{Open: p.threadsOpen}, Reviews: &terminalproto.InspectReviews{ChangesRequested: p.reviewsBlock}, DetailKnown: true}
	if p.merged {
		pull.State, pull.MergedAt = "MERGED", time.Now().UnixMilli()
	}
	got.Pull = pull
	return got, nil
}

func (p *shipPull) set(change func(*shipPull)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change(p)
}

// merge is the merge session doing its work: every merge it makes is counted,
// one of a pull request GitHub already merged included.
func (p *shipPull) merge() {
	p.set(func(p *shipPull) { p.merges++; p.merged = true })
}

// mergeLaunches counts the merge stage sessions the controller asked for.
func (r *outcomeRig) mergeLaunches() int {
	n := 0
	for _, in := range r.starter.asked() {
		if strings.HasSuffix(in.Title, " · merge") {
			n++
		}
	}
	return n
}

// The roadmap's stage 4 ship gate, on one delivery: a controller restart, a
// failed check, a changed pull request head, a lost approval response and a
// worker that disconnects mid-merge. The delivery is refused on outdated
// evidence, merges once, and the pipeline finishes once.
func TestADeliveryThroughEveryFailureOfTheShipGateMergesOnce(t *testing.T) {
	r := outcomeFixture(t)
	first, fix := fixedHead, strings.Repeat("b", 40)
	gh := &shipPull{local: first, pr: first, check: "SUCCESS"}
	r.starter.mu.Lock()
	r.starter.work = gh.read
	r.starter.mu.Unlock()
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, deliveryInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	toReview(t, r, id)

	// A controller restart while the delivery waits for the person: the review is still there to decide.
	r.restart(t)
	before := r.evidenced(t, id, r.review(t, id), 200)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(before, "accept", 1)); err != nil {
		t.Fatal(err)
	}
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })

	// A check fails after the acceptance: approved, the merge is held back, nothing merges, and the merge gate sends
	// the work back to the code stage with the failing check (4D-2).
	gh.set(func(p *shipPull) { p.check = "FAILURE" })
	launches := len(r.starter.asked())
	r.approveMerge(t, id)
	if said := gateSentBack(t, r, id, launches); !strings.Contains(said, "fails") || r.mergeLaunches() != 0 {
		t.Fatalf("after the failed check: %q, %d merge sessions", said, r.mergeLaunches())
	}

	// The worker pushes a fix: the pull request's head changes. The decision on what was reviewed before is outdated
	// and refused; the review of the commit there now is accepted.
	gh.set(func(p *shipPull) { p.local, p.pr, p.check = fix, fix, "SUCCESS" })
	toReview(t, r, id)
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(before, "accept", 2)); err == nil {
		t.Fatal("a decision on the commit reviewed before the fix was accepted")
	}
	now := r.evidenced(t, id, r.review(t, id), 210)
	if now.Commit != fix {
		t.Fatalf("the review after the fix: %+v", now)
	}
	if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(now, "accept", 3)); err != nil {
		t.Fatal(err)
	}
	ready := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })

	// The approval's answer is lost: the same approval again, on the revision it was made on, is the one recorded.
	approval, seen := strings.Repeat("c", 32), int64(0)
	for attempt := 0; ; attempt++ {
		seen = mustOutcome(t, r, id).Revision
		_, err := r.s.ApproveMerge(r.p.UserID, id, ready.Key, seen, approval)
		if err == nil {
			break
		}
		if !errors.Is(err, store.ErrGafferOutcomeBusy) || attempt > 20 {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	merging := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	if _, err := r.s.ApproveMerge(r.p.UserID, id, ready.Key, seen, approval); err != nil {
		t.Fatalf("the approval sent again: %v", err)
	}

	// The merge session merges, then its machine drops and the session ends before it hands over, and the controller
	// restarts. Tried again and approved again, nothing is merged a second time.
	gh.merge()
	r.setOffline(true)
	r.endSession(t, merging.SessionID, false)
	r.restart(t)
	r.setOffline(false)
	r.retry(t, id)
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	r.approveMerge(t, id)
	done := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	r.startsNothingMore(t, len(r.starter.asked()))

	gh.mu.Lock()
	merges := gh.merges
	gh.mu.Unlock()
	accepted := 0
	for _, d := range done.Deliveries {
		if d.Decision == "accept" {
			accepted++
		}
	}
	if merges != 1 || r.mergeLaunches() != 1 || !done.DeliveryAccepted || accepted != 2 || done.Deliveries[len(done.Deliveries)-1].Commit != fix {
		t.Fatalf("merges=%d merge sessions=%d delivery=%+v", merges, r.mergeLaunches(), done)
	}
	if o := mustOutcome(t, r, id); len(o.Sessions) != 1 {
		t.Fatalf("one delivery, one pipeline: %d", len(o.Sessions))
	}
}
