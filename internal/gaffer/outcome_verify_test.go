package gaffer

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const bothPassed = `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"passed","note":"Amounts read 12.50."}]`

// waitingForChecks is a delivery every criterion of which passed, with
// GitHub's check of it in the state check.
func waitingForChecks(t *testing.T, check string, crew store.GafferCrew) (*outcomeRig, string, *shipPull, *auditLog) {
	t.Helper()
	r := outcomeFixture(t)
	verdictModel(r, func() string { return bothPassed })
	if _, err := r.st.SetGafferCrewFor(r.p.UserID, crew); err != nil {
		t.Fatal(err)
	}
	gh := &shipPull{local: fixedHead, pr: fixedHead, check: check}
	r.starter.work = gh.read
	log := recordAudit(r.s)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, verifyInput(r))
	if err != nil {
		t.Fatal(err)
	}
	return r, created.ID, gh, log
}

// toldThePerson is how often a delivery was logged as waiting for the person.
func (l *auditLog) toldThePerson() (n int) {
	for _, row := range l.all() {
		if row.action == "gaffer-pipeline-waiting-delivery" {
			n++
		}
	}
	return n
}

// looks has Gaffer look at its deliveries again until want.
func (r *outcomeRig) looks(t *testing.T, id string, want func(store.GafferOutcomeSession) bool) store.GafferOutcomeSession {
	t.Helper()
	return r.piece(t, id, func(p store.GafferOutcomeSession) bool {
		r.s.decideUndecided(context.Background())
		return want(p)
	})
}

func isWaiting(p store.GafferOutcomeSession) bool {
	return p.State == "delivery_review" && strings.Contains(p.Note, "Gaffer is waiting for the check “test” to finish")
}

// Every criterion passed and the merge gate would send the pull request back:
// Gaffer does it first, saying what holds it, also for a person who accepts
// deliveries themselves. It is not one of the verify stage's own rounds.
func TestGafferSendsBackWhatTheMergeGateSendsBack(t *testing.T) {
	for name, c := range map[string]struct {
		change  func(*terminalproto.InspectPull)
		said    string
		answers bool
	}{
		"failing check":     {func(p *terminalproto.InspectPull) { p.Checks[0].State = "FAILURE" }, "the check “test” fails on commit " + fixedHead[:12], false},
		"open thread":       {func(p *terminalproto.InspectPull) { p.Threads.Open = 1 }, "the pull request has a review thread open", true},
		"requested changes": {func(p *terminalproto.InspectPull) { p.Reviews.ChangesRequested = 1 }, "a reviewer asked for changes on the pull request", true},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, _, _ := waitingForChecks(t, "SUCCESS", store.GafferCrew{AcceptDeliveriesMyself: true})
			r.setWork(prAt(c.change))
			p := driveStages(t, r, id, func(p store.GafferOutcomeSession) bool { return p.SendBacks == 1 && p.SessionID != "" })
			if d := p.Deliveries[0]; d.Decision != "send_back" || d.ByName != gafferName || d.Stage != "code" || !strings.Contains(d.Notes, c.said) || p.VerifyRounds != 0 || p.GafferUntil != 0 {
				t.Fatalf("sent back: %+v, rounds %d", d, p.VerifyRounds)
			}
			if prompt := r.starter.asked()[2].Prompt; !strings.Contains(prompt, "Sent back from the verify stage of commit "+fixedHead[:12]+". GitHub's pull request holds the merge back: "+c.said+". Put that right on this branch and push.") ||
				strings.Contains(prompt, "Then answer each open review thread on GitHub") != c.answers {
				t.Fatalf("rework prompt: %q", prompt)
			}
		})
	}
}

// A pull request already merged is not sent back to be fixed, and a conflict
// is the merge gate's: neither is waited for nor sent back.
func TestGafferLeavesAMergedOrConflictingPullRequest(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*terminalproto.InspectPull)
		note   string
	}{
		"merged": {func(p *terminalproto.InspectPull) { p.State, p.Threads.Open = "MERGED", 1 }, "a review thread open"},
		"conflict, checks not started": {func(p *terminalproto.InspectPull) {
			p.Mergeable, p.Base, p.Checks[0].State = "CONFLICTING", "main", "PENDING"
		}, "conflicts with its base branch “main”, and GitHub may not run its checks"},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, _, _ := waitingForChecks(t, "SUCCESS", store.GafferCrew{})
			r.setWork(prAt(c.change))
			p := driveStages(t, r, id, func(p store.GafferOutcomeSession) bool {
				return p.SendBacks > 0 || p.State == "delivery_review" && p.GafferUntil == 0
			})
			if p.SendBacks != 0 || p.DeliveryAccepted || !strings.Contains(p.Note, c.note) {
				t.Fatalf("state %s send-backs %d note %q", p.State, p.SendBacks, p.Note)
			}
		})
	}
}

// While a check runs the delivery waits, still open to the person and not yet
// called theirs, over a controller restart and a machine that does not answer.
// Once the check passed Gaffer accepts; had it failed, it sends it back.
func TestGafferWaitsForChecksThenDecides(t *testing.T) {
	for check, want := range map[string]string{"SUCCESS": "accept", "FAILURE": "send_back"} {
		t.Run(check, func(t *testing.T) {
			r, id, gh, log := waitingForChecks(t, "PENDING", store.GafferCrew{})
			p := driveStages(t, r, id, isWaiting)
			until, arrived := p.GafferUntil, time.UnixMilli(p.GafferUntil).Add(-checksWait)
			if since := time.Since(arrived); since < 0 || since > time.Minute {
				t.Fatalf("waits until %v", time.UnixMilli(until))
			}
			if log.toldThePerson() > 0 {
				t.Fatal("logged as waiting for the person while Gaffer waits")
			}
			if v := r.review(t, id); !v.Open {
				t.Fatal("the person cannot decide while Gaffer waits")
			}
			r.restart(t)
			r.headUnreadable(true)
			for range 3 {
				time.Sleep(2 * checksEvery)
				r.s.decideUndecided(context.Background())
			}
			if p = mustOutcome(t, r, id).Sessions[0]; !isWaiting(p) || p.GafferUntil != until {
				t.Fatalf("after a restart: until %d, was %d, note %q", p.GafferUntil, until, p.Note)
			}
			gh.set(func(p *shipPull) { p.check = check })
			r.setWork(gh.read)
			p = r.looks(t, id, func(p store.GafferOutcomeSession) bool { return len(p.Deliveries) > 0 })
			if p.Deliveries[0].Decision != want || p.Deliveries[0].ByName != gafferName || p.GafferUntil != 0 {
				t.Fatalf("decided: %+v", p.Deliveries)
			}
		})
	}
}

// A controller that stopped after the delivery arrived and before Gaffer
// decided takes the decision up by itself when it is back.
func TestADeliveryThatArrivedBeforeARestartIsStillDecided(t *testing.T) {
	r, id, gh, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
	driveStages(t, r, id, isWaiting)
	r.s.Close()
	gh.set(func(p *shipPull) { p.check = "SUCCESS" })
	// As the arrival itself is saved.
	if _, err := r.s.outcomeStep(r.p.UserID, id, func(o *store.GafferOutcome) bool {
		o.Sessions[0].Note, o.Sessions[0].GafferUntil = deliveryLookNote, time.Now().Add(checksWait).UnixMilli()
		return true
	}); err != nil {
		t.Fatal(err)
	}
	r.restart(t)
	// It takes two looks. The controller's own loop makes them, woken here rather than waited for: it looks every 10 seconds.
	if p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
		r.s.wakeOutcomes()
		return p.State != "delivery_review"
	}); !p.DeliveryAccepted {
		t.Fatalf("state %s note %q", p.State, p.Note)
	}
}

// What ends the wait makes the delivery the person's, with a note why, and
// Gaffer decides nothing after it although the check has passed.
func TestWhatEndsGaffersWaitLeavesTheDeliveryToThePerson(t *testing.T) {
	for name, c := range map[string]struct {
		end  func(*testing.T, *outcomeRig, string, *shipPull)
		note string
	}{
		"the hour is over": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			r.setWork(prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State, p.Checks[1].State = "PENDING", "FAILURE" }))
			r.hourOver(t, id)
		}, "the check “test” did not finish within an hour and the check “lint” fails on this commit"},
		"the check passed after the hour": {func(t *testing.T, r *outcomeRig, id string, gh *shipPull) {
			gh.set(func(p *shipPull) { p.check = "SUCCESS" })
			r.hourOver(t, id)
		}, "the hour Gaffer had to decide is over"},
		"GitHub is not read within the hour": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			r.headUnreadable(true)
			r.hourOver(t, id)
		}, "could not read GitHub's answer within an hour"},
		"set to You decide": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			r.change(t, id, func(o *store.GafferOutcome) { o.Automation = false })
		}, "set to You decide"},
		"stopped": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			r.change(t, id, func(o *store.GafferOutcome) { o.State = "stopped" })
		}, "ready for your decision"},
		"a new commit": {func(t *testing.T, r *outcomeRig, id string, gh *shipPull) {
			other := strings.Repeat("b", 40)
			gh.set(func(p *shipPull) { p.local, p.pr = other, other })
		}, "checked another commit"},
		"the person edits the criteria": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			p := mustOutcome(t, r, id).Sessions[0]
			if _, err := r.s.SetDeliveryCriteria(context.Background(), r.p.UserID, id, "a", DeliveryCriteriaInput{CriteriaRevision: p.CriteriaRevision, Criteria: []CriterionInput{{ID: p.Criteria[0].ID, Text: "Another."}}}); err != nil {
				t.Fatal(err)
			}
		}, "ready for your decision"},
		"the person adds evidence": {func(t *testing.T, r *outcomeRig, id string, _ *shipPull) {
			r.note(t, id, r.review(t, id), 0, CriterionNeedsWork, "The header is missing.", 1)
		}, "ready for your decision"},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, gh, log := waitingForChecks(t, "PENDING", store.GafferCrew{})
			arrived := driveStages(t, r, id, isWaiting).UpdatedAt
			time.Sleep(2 * time.Millisecond)
			c.end(t, r, id, gh)
			gh.set(func(p *shipPull) { p.check = "SUCCESS" })
			p := r.looks(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "delivery_review" || p.GafferUntil == 0 })
			time.Sleep(2 * checksEvery)
			r.s.decideUndecided(context.Background())
			p = mustOutcome(t, r, id).Sessions[0]
			if p.State != "delivery_review" || len(p.Deliveries) != 0 || !strings.Contains(p.Note, c.note) {
				t.Fatalf("state %s deliveries %+v note %q", p.State, p.Deliveries, p.Note)
			}
			if log.toldThePerson() != 1 || p.UpdatedAt <= arrived {
				t.Fatalf("logged as waiting for the person %d times, since %d, arrived %d", log.toldThePerson(), p.UpdatedAt, arrived)
			}
		})
	}
}

// The person decides while Gaffer waits: theirs stands, once.
func TestThePersonDecidesWhileGafferWaits(t *testing.T) {
	for _, kind := range []string{"accept", "send_back"} {
		t.Run(kind, func(t *testing.T) {
			r, id, gh, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
			driveStages(t, r, id, isWaiting)
			in := decisionFor(r.review(t, id), kind, 1)
			in.Notes = "Seen."
			if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", in); err != nil {
				t.Fatal(err)
			}
			gh.set(func(p *shipPull) { p.check = "FAILURE" })
			r.s.decideUndecided(context.Background())
			if p := mustOutcome(t, r, id).Sessions[0]; len(p.Deliveries) != 1 || p.Deliveries[0].By != r.p.UserID || p.GafferUntil != 0 {
				t.Fatalf("deliveries %+v", p.Deliveries)
			}
		})
	}
}

// The outcome is stopped, or set to You decide, after Gaffer read GitHub and
// before its send-back is written: nothing is started again.
func TestGaffersSendBackDoesNotOverruleAStopMadeMeanwhile(t *testing.T) {
	for name, change := range map[string]func(*store.GafferOutcome){
		"stopped":    func(o *store.GafferOutcome) { o.State = "stopped" },
		"You decide": func(o *store.GafferOutcome) { o.Automation = false },
	} {
		t.Run(name, func(t *testing.T) {
			r, id, gh, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
			driveStages(t, r, id, isWaiting)
			r.s.Close()
			gh.set(func(p *shipPull) { p.check = "FAILURE" })
			r.s.beforeBackWrite = func() { r.change(t, id, change) }
			launches := len(r.starter.asked())
			r.s.verifyDecides(context.Background(), r.p.UserID, id, "a", true)
			if p := mustOutcome(t, r, id).Sessions[0]; p.SendBacks != 0 || p.State != "delivery_review" || len(r.starter.asked()) != launches {
				t.Fatalf("state %s send-backs %d", p.State, p.SendBacks)
			}
		})
	}
}

// hourOver ends the hour a delivery is Gaffer's to decide.
func (r *outcomeRig) hourOver(t *testing.T, id string) {
	t.Helper()
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].GafferUntil = time.Now().UnixMilli() })
}

// While remote sessions are off nobody decides the delivery, so it does not say that Gaffer waits for a check. On again, it
// says what it did.
func TestADeliveryGafferWaitedOnSaysThatGafferIsOff(t *testing.T) {
	r, id, _, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
	var off atomic.Bool
	r.s.workerEnabled = func() bool { return !off.Load() }
	note := driveStages(t, r, id, isWaiting).Note
	shown := func() store.GafferOutcomeSession {
		o, err := r.s.Outcome(r.p.UserID, id)
		if err != nil {
			t.Fatal(err)
		}
		return o.Sessions[0]
	}
	// The work report says it too, and not that the person can decide.
	report := func() string {
		o, err := r.s.WorkReportOutcome(r.p.UserID, id)
		if err != nil {
			t.Fatal(err)
		}
		return WorkReport(o, WorkReportOptions{})
	}
	off.Store(true)
	if p := shown(); p.Note != gafferOffNote {
		t.Fatalf("off: %q", p.Note)
	}
	if got := report(); strings.Count(got, "\n### Waiting") != 1 || !strings.Contains(got, "\n### Waiting for remote sessions\n"+gafferOffNote+"\n") {
		t.Fatalf("off:\n%s", got)
	}
	off.Store(false)
	if p := shown(); p.Note != note || p.GafferUntil == 0 {
		t.Fatalf("on again: %+v", p)
	}
	off.Store(true)
	r.hourOver(t, id)
	r.s.decideUndecided(t.Context())
	if p := shown(); p.Note != gafferOffNote || p.GafferUntil != 0 {
		t.Fatalf("off past the hour: %+v", p)
	}
	if got := report(); strings.Count(got, "\n### Waiting") != 1 || !strings.Contains(got, "\n### Waiting for remote sessions\n") {
		t.Fatalf("off past the hour:\n%s", got)
	}
	off.Store(false)
	if p := r.looks(t, id, func(p store.GafferOutcomeSession) bool { return !isWaiting(p) }); !strings.Contains(p.Note, "did not finish within an hour") {
		t.Fatalf("on again past the hour: %q", p.Note)
	}
}

// Gaffer waits only where the end of a check leaves it something to do, and
// says what that is; where it can neither accept nor send back, the delivery
// is the person's at once.
func TestGafferWaitsOnlyForWhatItCanStillDecide(t *testing.T) {
	failing := func(p *terminalproto.InspectPull) { p.Checks[0].State, p.Checks[1].State = "PENDING", "FAILURE" }
	running := func(p *terminalproto.InspectPull) { p.Checks[0].State = "PENDING" }
	for name, c := range map[string]struct {
		change    func(*terminalproto.InspectPull)
		mine      bool
		sendBacks int
		waits     bool
		note      string
	}{
		"another check fails":                     {failing, false, 0, true, "then sends the delivery back, because the check “lint” fails on this commit."},
		"another fails, no send-back left":        {failing, false, maxSendBacks, false, "the check “lint” fails on this commit, and the pipeline has been sent back 3 times"},
		"the person accepts":                      {running, true, 0, true, "If nothing fails, the delivery is yours to accept; otherwise Gaffer sends it back."},
		"the person accepts, no send-back left":   {running, true, maxSendBacks, false, "not all green yet"},
		"Gaffer may accept, no send-back is left": {running, false, maxSendBacks, true, "and then decides."},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, _, _ := waitingForChecks(t, "SUCCESS", store.GafferCrew{AcceptDeliveriesMyself: c.mine})
			r.setWork(prAt(c.change))
			r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].SendBacks = c.sendBacks })
			p := driveStages(t, r, id, func(p store.GafferOutcomeSession) bool {
				return p.State == "delivery_review" && p.Note != deliveryLookNote && p.Note != deliveryWaitNote
			})
			// Accepting is refused while something holds the pull request back, so it is not offered then.
			if held := strings.Contains(c.note, "then sends"); c.waits && strings.Contains(p.Note, "You can accept") == held {
				t.Fatalf("offers what is refused, or not what is allowed: %q", p.Note)
			}
			if (p.GafferUntil > 0) != c.waits || p.SendBacks != c.sendBacks || !strings.Contains(p.Note, c.note) {
				t.Fatalf("until %d send-backs %d note %q", p.GafferUntil, p.SendBacks, p.Note)
			}
		})
	}
}

// After a wait Gaffer accepts only on a second look that finds everything
// passed, since a check that starts after another is not listed before; and
// not while the review threads could not be read.
func TestGafferLooksTwiceBeforeItAcceptsAfterAWait(t *testing.T) {
	r, id, _, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
	driveStages(t, r, id, isWaiting)
	r.s.Close() // Every look from here on is the test's own.
	look := func(change func(*terminalproto.InspectPull)) store.GafferOutcomeSession {
		r.setWork(prAt(change))
		r.s.verifyDecides(context.Background(), r.p.UserID, id, "a", true)
		return mustOutcome(t, r, id).Sessions[0]
	}
	passed := func(*terminalproto.InspectPull) {}
	if p := look(func(p *terminalproto.InspectPull) { p.Threads = nil }); !isWaiting(p) || p.GafferUntil == 0 {
		t.Fatalf("threads unread: state %s note %q", p.State, p.Note)
	}
	if p := look(passed); p.DeliveryAccepted || p.Note != checksDoneNote {
		t.Fatalf("first look: state %s note %q", p.State, p.Note)
	}
	if p := look(func(p *terminalproto.InspectPull) { p.Checks[1].State = "PENDING" }); p.DeliveryAccepted || !strings.Contains(p.Note, "waiting for the check “lint”") {
		t.Fatalf("another check started: state %s note %q", p.State, p.Note)
	}
	if p := look(passed); p.DeliveryAccepted || p.Note != checksDoneNote {
		t.Fatalf("passed again: state %s note %q", p.State, p.Note)
	}
	if p := look(passed); !p.DeliveryAccepted {
		t.Fatalf("second look: state %s note %q", p.State, p.Note)
	}
}

// A pipeline the person stopped following is no longer Gaffer's to decide,
// also when it is sent back and comes to a review again within the hour.
func TestStoppingFollowingEndsGaffersWait(t *testing.T) {
	r, id, _, _ := waitingForChecks(t, "PENDING", store.GafferCrew{})
	driveStages(t, r, id, isWaiting)
	if _, err := r.s.StopFollowingOutcome(r.p.UserID, id, mustOutcome(t, r, id).Revision); err != nil {
		t.Fatal(err)
	}
	o, err := r.st.GafferOutcomeFor(r.p.UserID, id)
	if err != nil {
		t.Fatal(err)
	}
	if p := o.Sessions[0]; p.State != "unfollowed" || p.GafferUntil != 0 {
		t.Fatalf("state %s until %d", p.State, p.GafferUntil)
	}
}

// A long list of failing checks leaves room for the criteria and for what to do.
func TestSendBackKeepsTheCriteriaBesideManyFailingChecks(t *testing.T) {
	var held []string
	for i := range terminalproto.MaxInspectChecks {
		held = append(held, "the check “integration tests (ubuntu-latest, node 22, shard "+strconv.Itoa(i)+" of 40)” fails on this commit")
	}
	view := DeliveryReviewView{Criteria: []DeliveryCriterionView{{Text: "Header shown", Status: CriterionNeedsWork, Evidence: []DeliveryEvidenceView{{GafferEvidence: store.GafferEvidence{Kind: "note", Verdict: CriterionNeedsWork, Text: "Header missing"}}}}}}
	got := sentBackFrom("the verify stage", view, held, "")
	for _, want := range []string{"shard 0 of 40", "Put that right on this branch and push.", "Header missing"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}
