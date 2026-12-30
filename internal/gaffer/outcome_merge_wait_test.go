package gaffer

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// heldMerge is how a merge came to wait for a check.
type heldMerge struct {
	criteria bool // its delivery was accepted first
	named    bool // the check is required and never reported, instead of running for ever
	auto     bool // it merges by itself, instead of on the person's approval
}

// holdMerge runs pipeline a to its merge stage, held by a check that never
// ends, and gives the launches asked for so far.
func holdMerge(t *testing.T, how heldMerge) (*outcomeRig, string, int) {
	t.Helper()
	r := outcomeFixture(t)
	if how.named {
		withPolicy(t, r, store.DeliveryPolicy{RequiredChecks: "deploy"})
	}
	r.starter.work = prAt(func(p *terminalproto.InspectPull) {
		if !how.named {
			p.Checks[0].State = "IN_PROGRESS"
		}
	})
	r.s.StartGoalSupervisor()
	in := pipelineInput(r, false)
	if how.criteria {
		in = deliveryInput(r, false)
	}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	if how.auto {
		if _, err := r.s.SetPipelineAutoMerge(r.p.UserID, id, "a", true, false); err != nil {
			t.Fatal(err)
		}
	}
	if how.criteria {
		toReview(t, r, id)
		if _, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, id, "a", decisionFor(r.evidenced(t, id, r.review(t, id), 200), "accept", 1)); err != nil {
			t.Fatal(err)
		}
	}
	isHeld := func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "Waiting for the check") }
	for {
		p := r.piece(t, id, func(p store.GafferOutcomeSession) bool {
			return isHeld(p) || p.State == "ready_to_merge" || p.State == "following" && p.ConversationID != ""
		})
		if p.State != "following" {
			break
		}
		r.s.stageHandedOver(r.p.UserID, p.ConversationID, "Done.", "gaffer")
		at := p.Stage
		r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State != "following" || p.Stage != at })
	}
	launches := len(r.starter.asked())
	if !how.auto {
		r.approveMerge(t, id)
	}
	r.piece(t, id, isHeld)
	return r, id, launches
}

// duringRead does what the person does while the merge gate reads GitHub,
// which then answers with change applied to a pull request that may merge.
func (r *outcomeRig) duringRead(change func(*terminalproto.InspectPull), person func()) {
	reading, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
		if github {
			once.Do(func() { close(reading); <-release })
		}
		return prAt(change)(dir, github)
	})
	<-reading
	person()
	close(release)
}

func merges(asked []OutcomeLaunch) (n int) {
	for _, l := range asked {
		if strings.HasSuffix(l.Title, " merge") {
			n++
		}
	}
	return n
}

func TestAMergeHeldForACheckCanBeSentBack(t *testing.T) {
	for name, how := range map[string]heldMerge{
		"accepted, check running":     {criteria: true},
		"accepted, never reported":    {criteria: true, named: true},
		"no criteria, check running":  {},
		"no criteria, never reported": {named: true},
		"merging by itself":           {auto: true},
		"merging by itself, accepted": {auto: true, criteria: true},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, launches := holdMerge(t, how)
			if _, err := r.s.SendPipelineBackAsSeen(r.p.UserID, id, "a", "code", "The check never ends.", &StageSeen{Held: true}); err != nil {
				t.Fatal(err)
			}
			p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
			asked := r.starter.asked()
			if p.NoRoom || p.Stage != 0 || p.SendBacks != 1 || p.MergeApproved || p.DeliveryAccepted || p.MergeHeldSince != 0 || len(asked) != launches+1 || !strings.Contains(asked[launches].Prompt, "The check never ends.") {
				t.Fatalf("sent back: %+v, launches %d", p, len(asked))
			}
		})
	}
}

// An MCP connection sends a held merge back as it does any other stage: within the limit, which is not the person's.
func TestAHeldMergeKeepsTheSendBackLimit(t *testing.T) {
	r, id, _ := holdMerge(t, heldMerge{})
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].SendBacks = maxSendBacks })
	if _, err := r.s.SendPipelineBackByMCP(r.p.UserID, id, "a", "code", "Again."); err == nil || !strings.Contains(err.Error(), "sent back 3 times") {
		t.Fatalf("past the limit over MCP: %v", err)
	}
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].SendBacks = maxSendBacks - 1 })
	if _, err := r.s.SendPipelineBackByMCP(r.p.UserID, id, "a", "code", "Again."); err != nil {
		t.Fatal(err)
	}
}

// Whatever the gate's read then says is not written over the stage done again, and nothing merges.
func TestASendBackWhileTheMergeGateReadsWins(t *testing.T) {
	for name, change := range map[string]func(*terminalproto.InspectPull){
		"the checks pass": func(*terminalproto.InspectPull) {},
		"a check fails":   func(p *terminalproto.InspectPull) { p.Checks[0].State = "FAILURE" },
		"another commit":  func(p *terminalproto.InspectPull) { p.HeadOID = strings.Repeat("b", 40) },
		"already merged":  func(p *terminalproto.InspectPull) { p.State, p.MergedAt = "MERGED", time.Now().UnixMilli() },
	} {
		for _, criteria := range []bool{true, false} {
			t.Run(name+map[bool]string{true: ", accepted"}[criteria], func(t *testing.T) {
				r, id, launches := holdMerge(t, heldMerge{criteria: criteria})
				r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].PullNumber, o.Sessions[0].WorkDir = 7, "/work/billing" })
				r.duringRead(change, func() {
					if _, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Fix it."); err != nil {
						t.Error(err)
					}
				})
				p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" || !controllerHolds(p.State) })
				r.startsNothingMore(t, launches+1)
				if p.State != "following" || p.Stage != 0 || p.SendBacks != 1 || merges(r.starter.asked()) != 0 {
					t.Fatalf("after the race: %+v", p)
				}
			})
		}
	}
}

// The merge stage itself done again withdraws the approval, so it is asked for afresh, whatever the gate's read then says.
func TestAHeldMergeSentBackToItsMergeAsksAgain(t *testing.T) {
	passes := func(*terminalproto.InspectPull) {}
	for name, c := range map[string]struct {
		criteria bool
		change   func(*terminalproto.InspectPull)
		want     string
	}{
		"accepted":                 {true, passes, "delivery_review"},
		"no criteria":              {false, passes, "ready_to_merge"},
		"accepted, already merged": {true, func(p *terminalproto.InspectPull) { p.State, p.MergedAt = "MERGED", time.Now().UnixMilli() }, "delivery_review"},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, launches := holdMerge(t, heldMerge{criteria: c.criteria})
			r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].PullNumber, o.Sessions[0].WorkDir = 7, "/work/billing" })
			r.duringRead(c.change, func() {
				if _, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "merge", "Not yet."); err != nil {
					t.Error(err)
				}
			})
			p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return !controllerHolds(p.State) })
			r.startsNothingMore(t, launches)
			if p.State != c.want || p.MergeApproved || p.Stages[p.Stage].State == "done" || p.Stages[p.Stage].ClosedBy != "" {
				t.Fatalf("%+v", p)
			}
		})
	}
}

// What the person changes while the gate reads holds a merge that may then start.
func TestAMergeThePersonHeldBackWhileTheGateReadsDoesNotStart(t *testing.T) {
	for name, c := range map[string]struct {
		how  heldMerge
		do   func(r *outcomeRig, id string) error
		more int // launches of other stages it leads to
	}{
		"wait for me": {how: heldMerge{auto: true}, do: func(r *outcomeRig, id string) error {
			_, err := r.s.SetPipelineAutoMerge(r.p.UserID, id, "a", false, false)
			return err
		}},
		"stopped following, then tried again": {do: func(r *outcomeRig, id string) error {
			o, err := r.s.Outcome(r.p.UserID, id)
			if err == nil {
				o, err = r.s.StopFollowingOutcome(r.p.UserID, id, o.Revision)
			}
			if err == nil {
				_, err = r.s.RetryPipeline(r.p.UserID, id, "a", o.Revision)
			}
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, launches := holdMerge(t, c.how)
			r.duringRead(func(*terminalproto.InspectPull) {}, func() {
				if err := c.do(r, id); err != nil {
					t.Error(err)
				}
			})
			p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return !controllerHolds(p.State) })
			r.startsNothingMore(t, launches)
			if p.State != "ready_to_merge" || p.MergeApproved {
				t.Fatalf("%+v", p)
			}
		})
	}
}

// The person holds the merge back while the machine is refusing its effort: it is not asked for a second time.
func TestAMergeRefusedForItsEffortIsNotAskedForAgainOnceHeldBack(t *testing.T) {
	r, id, launches := holdMerge(t, heldMerge{auto: true})
	r.change(t, id, func(o *store.GafferOutcome) {
		p := &o.Sessions[0]
		p.Stages[p.Stage].Effort = "high"
	})
	r.starter.mu.Lock()
	r.starter.refusal = func(int, OutcomeLaunch) error {
		if _, err := r.s.SetPipelineAutoMerge(r.p.UserID, id, "a", false, false); err != nil {
			t.Error(err)
		}
		return effortRefusal
	}
	r.starter.mu.Unlock()
	r.setWork(prAt(func(*terminalproto.InspectPull) {}))
	p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return !controllerHolds(p.State) })
	r.startsNothingMore(t, launches+1)
	if p.State != "unfollowed" || p.UnsureRequest != "" {
		t.Fatalf("%+v", p)
	}
}

// The merge is asked for, or the outcome stopped, between the send-back's read and its write: it is refused and what happened stands.
func TestASendBackAfterTheMergeWasAskedForIsRefused(t *testing.T) {
	for _, stop := range []bool{false, true} {
		r, id, launches := holdMerge(t, heldMerge{criteria: true})
		hold := make(chan struct{})
		r.starter.mu.Lock()
		r.starter.hold = hold
		r.starter.mu.Unlock()
		r.s.beforeBackWrite = func() {
			if stop {
				if _, err := r.s.StopOutcome(r.p.UserID, id, mustOutcome(t, r, id).Revision); err != nil {
					t.Error(err)
				}
				return
			}
			r.setWork(prAt(func(*terminalproto.InspectPull) {}))
			for i := 0; len(r.starter.asked()) == launches && i < 500; i++ {
				time.Sleep(10 * time.Millisecond)
			}
		}
		_, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Fix it.")
		close(hold)
		if err == nil || !strings.Contains(err.Error(), "just moved on") {
			t.Fatalf("stop %v: %v", stop, err)
		}
		if stop {
			r.startsNothingMore(t, launches)
			if o := mustOutcome(t, r, id); o.State != "stopped" || o.Sessions[0].SendBacks != 0 {
				t.Fatalf("the stop was undone: %+v", o)
			}
			continue
		}
		p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
		// The dialog was opened on the held merge: its session is not ended under it.
		if _, err := r.s.SendPipelineBackAsSeen(r.p.UserID, id, "a", "code", "Fix it.", &StageSeen{Held: true}); err == nil || !strings.Contains(err.Error(), "no longer waiting") {
			t.Fatalf("as seen before the merge started: %v", err)
		}
		r.startsNothingMore(t, launches+1)
		if after := mustOutcome(t, r, id).Sessions[0]; after.SessionID != p.SessionID || after.State != "following" || p.Stages[p.Stage].Kind != "merge" || p.SendBacks != 0 {
			t.Fatalf("the merge: %+v", after)
		}
	}
}

// A held merge is the person's to look at after an hour, however its note changes, and still merges by itself.
func TestAMergeHeldForOverAnHourWaitsForThePerson(t *testing.T) {
	r, id, launches := holdMerge(t, heldMerge{criteria: true})
	shown := func() int64 {
		o, err := r.s.Outcome(r.p.UserID, id)
		if err != nil {
			t.Fatal(err)
		}
		return o.Sessions[0].MergeHeldSince
	}
	if since := mustOutcome(t, r, id).Sessions[0].MergeHeldSince; since == 0 || shown() != 0 {
		t.Fatalf("held since %d, shown %d", since, shown())
	}
	long := time.Now().Add(-checksWait - time.Second).UnixMilli()
	at := func(since int64) {
		r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = since })
	}
	at(time.Now().Add(-checksWait + time.Minute).UnixMilli())
	if shown() != 0 {
		t.Fatal("shown before the hour")
	}
	at(long)
	if shown() != long {
		t.Fatal("not shown after the hour")
	}
	// Another check is waited for now: the wait goes on.
	r.setWork(prAt(func(p *terminalproto.InspectPull) { p.Checks[1].State = "IN_PROGRESS" }))
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "lint") })
	if shown() != long {
		t.Fatal("a changed note started the hour again")
	}
	// Its machine is away, say: that is not GitHub's wait.
	o := mustOutcome(t, r, id)
	o.Sessions[0].Place = "waiting"
	if v := r.s.outcomeView(o); v.Sessions[0].MergeHeldSince != 0 {
		t.Fatal("shown while in line")
	}
	r.setWork(prAt(func(*terminalproto.InspectPull) {}))
	p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if p.Stages[p.Stage].Kind != "merge" || p.MergeHeldSince != 0 || len(r.starter.asked()) != launches+1 {
		t.Fatalf("after the check: %+v", p)
	}
}

// Approved again after a check failed, or held again after waiting in line, the merge waits from then.
func TestAMergeHeldAgainStartsItsHourAgain(t *testing.T) {
	runs := prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "IN_PROGRESS" })
	for name, away := range map[string]func(t *testing.T, r *outcomeRig, id string){
		"a check failed": func(t *testing.T, r *outcomeRig, id string) {
			r.setWork(prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "FAILURE" }))
			r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
			r.setWork(runs)
			r.approveMerge(t, id)
		},
		"it waited in line": func(t *testing.T, r *outcomeRig, id string) {
			for _, paused := range []bool{true, false} {
				if err := r.s.PauseQueue(r.p.UserID, paused); err != nil {
					t.Fatal(err)
				}
				r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Paused:") == paused })
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, id, _ := holdMerge(t, heldMerge{})
			r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
			away(t, r, id)
			if p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.Contains(p.Note, "Waiting for the check") }); p.MergeHeldSince < 2 {
				t.Fatalf("held since %d", p.MergeHeldSince)
			}
		})
	}
}

// Past the gate and waiting for room, a merge is no longer held by GitHub.
func TestAHeldMergeThatThenWaitsForRoomIsNotHeld(t *testing.T) {
	r, id, launches := holdMerge(t, heldMerge{})
	r.follow(t, store.MaxActiveGafferGoals)
	r.setWork(prAt(func(*terminalproto.InspectPull) {}))
	if p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Waiting for room") }); p.MergeHeldSince != 0 || merges(r.starter.asked()[launches:]) != 0 {
		t.Fatalf("%+v", p)
	}
}

// Waiting for room or for a microVM place starts nothing, so three outcomes that do let a fourth be made. One that goes on
// from there counts again.
func TestAPipelineThatWaitsForRoomIsNotCountedAsStarting(t *testing.T) {
	const room, place = "Waiting for room", "Waiting for a microVM place"
	for _, wait := range []string{room, place} {
		t.Run(wait, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.SetPipelineVMs(&vmsFake{known: true})
			r.s.StartGoalSupervisor()
			// Planned while there is room, which is then taken.
			var plans []store.GafferOutcome
			for range 4 {
				planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
				if err != nil {
					t.Fatal(err)
				}
				planned.EachInVM = wait == place
				if planned.ID, err = newChatID(); err != nil {
					t.Fatal(err)
				}
				plans = append(plans, planned)
			}
			if wait == room {
				r.follow(t, store.MaxActiveGafferGoals)
			}
			for i, planned := range plans {
				if _, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned); err != nil {
					t.Fatalf("outcome %d: %v", i+1, err)
				}
				r.s.wakeOutcomes()
				// Its pipelines are looked at one at a time, so only the first is kept.
				r.change(t, planned.ID, func(o *store.GafferOutcome) { o.Sessions = o.Sessions[:1] })
				r.at(t, planned.ID, 0, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, wait) && p.NoRoom })
			}
			// Anything else the controller writes of it ends the wait.
			o := mustOutcome(t, r, plans[0].ID)
			wrote := false
			setOutcomeSession(o.Sessions[0], "starting", "Starting the session…", &wrote, nil)(&o)
			if !wrote || o.Sessions[0].NoRoom {
				t.Fatalf("still waits for room: %+v", o.Sessions[0])
			}
		})
	}
}

// Stopped and tried again, the merge is approved again and its hour starts again.
func TestAMergeTriedAgainStartsItsHourAgain(t *testing.T) {
	r, id, _ := holdMerge(t, heldMerge{})
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
	if _, err := r.s.StopOutcome(r.p.UserID, id, mustOutcome(t, r, id).Revision); err != nil {
		t.Fatal(err)
	}
	r.retry(t, id)
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" && p.MergeHeldSince == 0 })
	r.approveMerge(t, id)
	if p := r.piece(t, id, func(p store.GafferOutcomeSession) bool { return p.MergeHeldSince != 0 }); p.MergeHeldSince == 1 {
		t.Fatal("the old hour was kept")
	}
}

// asksGitHubEvery sets how often GitHub is asked about what waits for it. Call it before the rig is made, so that it is
// set back only once the rig's controllers have ended.
func asksGitHubEvery(t *testing.T, every time.Duration) {
	t.Helper()
	was := checksEvery
	checksEvery = every
	t.Cleanup(func() { checksEvery = was })
}

// Three merges GitHub holds do not stop a fourth outcome, and each still merges once when its check passes.
func TestAFourthOutcomeStartsWhileThreeMergesAreHeld(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "IN_PROGRESS" })
	r.s.StartGoalSupervisor()
	in := r.in
	in.AutoMerge = true
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Do it.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}}}
	held := make([]string, 3)
	for i := range held {
		o, err := r.s.CreateOutcome(r.p.UserID, in)
		if err != nil {
			t.Fatal(err)
		}
		held[i] = o.ID
		r.s.stageHandedOver(r.p.UserID, r.at(t, o.ID, 0, isFollowed).ConversationID, "Done.", "gaffer")
		r.at(t, o.ID, 0, func(p store.GafferOutcomeSession) bool { return p.MergeHeldSince > 0 })
	}
	r.at(t, r.one(t, "Something else").ID, 0, isFollowed)
	r.setWork(prAt(func(*terminalproto.InspectPull) {}))
	for _, id := range held {
		r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.Stage == 1 })
	}
	r.startsNothingMore(t, 7)
	if n := merges(r.starter.asked()); n != 3 {
		t.Fatalf("%d merges asked for, want one for each held merge", n)
	}
}

// GitHub is asked at every look for the first checksEvery of a held merge, and once every checksEvery after that.
func TestAHeldMergeAsksGitHubOnceAMinute(t *testing.T) {
	asksGitHubEvery(t, time.Minute)
	r, id, _ := holdMerge(t, heldMerge{criteria: true})
	reads := func() int {
		var n atomic.Int64
		r.setWork(func(dir string, github bool) (terminalproto.InspectResult, error) {
			if github {
				n.Add(1)
			}
			return prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "IN_PROGRESS" })(dir, github)
		})
		time.Sleep(time.Second)
		return int(n.Load())
	}
	if n := reads(); n < 5 {
		t.Fatalf("GitHub was asked %d times in the first minute, want at every look", n)
	}
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
	// Looks already begun, and the one this minute allows, may still read. After them it is quiet.
	for n, by := reads(), time.Now().Add(10*time.Second); n > 0; n = reads() {
		if time.Now().After(by) {
			t.Fatalf("GitHub is still asked %d times a second after the first minute, want once a minute", n)
		}
	}
	if p := mustOutcome(t, r, id).Sessions[0]; p.MergeHeldSince != 1 || !strings.Contains(p.Note, "Waiting for the check") {
		t.Fatalf("no longer held: %+v", p)
	}
}

// Once GitHub is asked again and holds nothing back, a merge held for longer than checksEvery starts.
func TestAMergeHeldForLongStillStartsWhenItsCheckPasses(t *testing.T) {
	asksGitHubEvery(t, 300*time.Millisecond)
	r, id, launches := holdMerge(t, heldMerge{criteria: true})
	r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
	time.Sleep(50 * time.Millisecond)
	r.setWork(prAt(func(*terminalproto.InspectPull) {}))
	r.piece(t, id, func(p store.GafferOutcomeSession) bool { return isFollowed(p) })
	r.startsNothingMore(t, launches+1)
}

// What the person does to a held merge, and what the outcome's other pipelines do, never waits for GitHub's turn.
func TestWhatThePersonDoesToAHeldMergeIsPrompt(t *testing.T) {
	for name, c := range map[string]struct {
		how  heldMerge
		do   func(r *outcomeRig, id string) error
		want func(store.GafferOutcomeSession) bool
	}{
		"send back": {heldMerge{criteria: true}, func(r *outcomeRig, id string) error {
			_, err := r.s.SendPipelineBack(r.p.UserID, id, "a", "code", "Fix it.")
			return err
		}, isFollowed},
		"wait for me": {heldMerge{auto: true}, func(r *outcomeRig, id string) error {
			_, err := r.s.SetPipelineAutoMerge(r.p.UserID, id, "a", false, false)
			return err
		}, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" }},
		"pause": {heldMerge{}, func(r *outcomeRig, _ string) error { return r.s.PauseQueue(r.p.UserID, true) },
			func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Paused:") }},
	} {
		t.Run(name, func(t *testing.T) {
			asksGitHubEvery(t, time.Minute)
			r, id, _ := holdMerge(t, c.how)
			r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
			time.Sleep(100 * time.Millisecond) // GitHub has had its one look
			if err := c.do(r, id); err != nil {
				t.Fatal(err)
			}
			r.piece(t, id, c.want)
		})
	}
	t.Run("another pipeline hands over", func(t *testing.T) {
		asksGitHubEvery(t, time.Minute)
		r := outcomeFixture(t)
		r.starter.work = prAt(func(p *terminalproto.InspectPull) { p.Checks[0].State = "IN_PROGRESS" })
		r.s.StartGoalSupervisor()
		in := r.in
		in.AutoMerge = true
		in.Sessions = []OutcomeSession{
			{Title: "Export API", Prompt: "Do it.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}},
			{Title: "Export button", Prompt: "Do it.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "test", Tool: "opencode"}}},
		}
		o, err := r.s.CreateOutcome(r.p.UserID, in)
		if err != nil {
			t.Fatal(err)
		}
		other := r.at(t, o.ID, 1, isFollowed)
		r.s.stageHandedOver(r.p.UserID, r.at(t, o.ID, 0, isFollowed).ConversationID, "Done.", "gaffer")
		r.at(t, o.ID, 0, func(p store.GafferOutcomeSession) bool { return p.MergeHeldSince > 0 })
		r.change(t, o.ID, func(o *store.GafferOutcome) { o.Sessions[0].MergeHeldSince = 1 })
		time.Sleep(100 * time.Millisecond)
		r.s.stageHandedOver(r.p.UserID, other.ConversationID, "Done.", "gaffer")
		r.at(t, o.ID, 1, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.Stage == 1 })
	})
}
