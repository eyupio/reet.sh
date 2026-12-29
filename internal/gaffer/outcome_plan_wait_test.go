package gaffer

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// plans keeps what the rig's machine says its agents have used, as read at the given time.
func (r *outcomeRig) plans(t *testing.T, at time.Time, accounts ...terminalproto.AgentAccount) {
	t.Helper()
	if err := r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, accounts, at.UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func usedUntil(used int, resets time.Time) terminalproto.AccountLimit {
	limit := window("session", used, "")
	if limit.ResetsAt = 0; !resets.IsZero() {
		limit.ResetsAt = resets.UnixMilli()
	}
	return limit
}

func waitsForPlan(p store.GafferOutcomeSession) bool {
	return p.State == "waiting" && p.Place == "plan"
}

// oneOn is a pipeline of one code stage on the agent given.
func (r *outcomeRig) oneOn(t *testing.T, title, tool, model string) store.GafferOutcome {
	t.Helper()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: title, Prompt: "Do " + title + ". Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: tool, Model: model}}}}
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// One plan that ran out stopped every queued pipeline in turn. Now they wait, and start once the plan does.
func TestQueuedWorkWaitsForAPlanThatIsUsedUp(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	now := time.Now()
	resets := now.Add(3 * time.Hour)
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, resets)))
	r.s.StartGoalSupervisor()
	first, second := r.oneOn(t, "Export", "opencode", "opencode-go/primary"), r.oneOn(t, "Import", "opencode", "opencode-go/primary")
	for _, o := range []store.GafferOutcome{first, second} {
		row := r.at(t, o.ID, 0, waitsForPlan)
		if row.PlanResets != resets.UnixMilli() || !strings.Contains(row.Note, "plan is used up on this machine") {
			t.Fatalf("%+v", row)
		}
	}
	if n := len(r.starter.asked()); n != 0 {
		t.Fatalf("%d sessions were started on a used-up plan", n)
	}
	// The person may know better, and has one start without waiting.
	o := mustOutcome(t, r, second.ID)
	if _, err := r.s.QueuePipeline(r.p.UserID, o.ID, o.Sessions[0].Key, o.Revision, "start"); err != nil {
		t.Fatal(err)
	}
	if row := r.at(t, second.ID, 0, isFollowed); row.PlanResets != 0 || row.Place == "plan" {
		t.Fatalf("%+v", row)
	}
	if row := mustOutcome(t, r, first.ID).Sessions[0]; !waitsForPlan(row) {
		t.Fatalf("the other was started too: %+v", row)
	}
	r.needsThePerson(t, mustOutcome(t, r, second.ID).Sessions[0].ConversationID)
	r.plans(t, time.Now(), planAccount("opencode", time.Now(), usedUntil(3, resets)))
	r.s.wakeOutcomes()
	r.at(t, first.ID, 0, isFollowed)
}

// A pipeline that waits for its plan is out of line: one on another agent takes the place.
func TestAPipelineWaitingForItsPlanHoldsBackNoOther(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	now := time.Now()
	limit := window("week", 100, "primary")
	r.plans(t, now, planAccount("opencode", now, limit, window("session", 10, "")))
	r.s.StartGoalSupervisor()
	held := r.oneOn(t, "Export", "opencode", "opencode-go/primary")
	r.at(t, held.ID, 0, waitsForPlan)
	other := r.oneOn(t, "Import", "opencode", "opencode-go/other")
	r.at(t, other.ID, 0, isFollowed)
	o := mustOutcome(t, r, held.ID)
	if _, err := r.s.QueuePipeline(r.p.UserID, o.ID, o.Sessions[0].Key, o.Revision, "stop"); err != nil {
		t.Fatal(err)
	}
	r.at(t, held.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State == "cancelled" })
}

func TestOnlyFreshFiguresForEveryChoiceHoldAStage(t *testing.T) {
	r := outcomeFixture(t)
	r.alsoRuns(t, effortCaps(true), "claude", "codex")
	now := time.Now()
	soon, late := now.Add(time.Hour), now.Add(4*time.Hour)
	backup := &store.GafferStageAgent{Tool: "codex", Model: "gpt"}
	for _, c := range []struct {
		name     string
		read     time.Time
		accounts []terminalproto.AgentAccount
		stage    store.GafferOutcomeStage
		held     bool
		resets   time.Time
	}{
		{"used up", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{}, true, late},
		{"a little left", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(99, late))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"two windows used up", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, soon), usedUntil(100, late))}, store.GafferOutcomeStage{}, true, late},
		{"no reset time", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, time.Time{}))}, store.GafferOutcomeStage{}, true, time.Time{}},
		{"reset since", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, now.Add(-time.Minute)))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"too old", now.Add(-7 * time.Hour), []terminalproto.AgentAccount{planAccount("opencode", now.Add(-7*time.Hour), usedUntil(100, late))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"another model's window", now, []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 100, "opus"))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"no figures", now, []terminalproto.AgentAccount{planAccount("opencode", now)}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"a backup with some left", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late)), planAccount("codex", now, usedUntil(50, soon))}, store.GafferOutcomeStage{Backup: backup}, false, time.Time{}},
		{"a backup without figures", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{Backup: backup}, false, time.Time{}},
		{"a backup used up, back first", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late)), planAccount("codex", now, usedUntil(100, soon))}, store.GafferOutcomeStage{Backup: backup}, true, soon},
		{"on its first backup, a second to try", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late)), planAccount("codex", now, usedUntil(100, late)), planAccount("claude", now, usedUntil(20, late))}, store.GafferOutcomeStage{Tool: "codex", Model: "gpt", UsageFailover: true, Backup: backup, More: []store.GafferStageAgent{{Tool: "claude", Model: "opus"}}}, false, time.Time{}},
		{"on its last backup", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(10, late)), planAccount("codex", now, usedUntil(100, late))}, store.GafferOutcomeStage{Tool: "codex", Model: "gpt", UsageFailover: true, Backup: backup}, true, late},
		{"an OpenCode model on its own key", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{Tool: "opencode", Model: "openrouter/some"}, false, time.Time{}},
		{"already on its backup", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{Tool: "codex", Model: "gpt", UsageFailover: true, Backup: backup}, false, time.Time{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.plans(t, c.read, c.accounts...)
			if c.stage.Tool == "" {
				c.stage.Tool, c.stage.Model = "opencode", "opencode-go/coder"
			}
			note, resets := r.s.planUsedUp(store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host}, store.GafferOutcomeSession{Stages: []store.GafferOutcomeStage{c.stage}})
			want := int64(0)
			if !c.resets.IsZero() {
				want = c.resets.UnixMilli()
			}
			if (note != "") != c.held || resets != want {
				t.Fatalf("said %q until %d, want held %v until %d", note, resets, c.held, want)
			}
		})
	}
}

// Figures read just before an agent stopped at its limit show something left. They are read again, once for a stop.
func TestAStopAtTheUsageLimitHasTheFiguresReadAgain(t *testing.T) {
	r := outcomeFixture(t)
	now := time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(95, now.Add(time.Hour))))
	var reads atomic.Int32
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		reads.Add(1)
		at := time.Now()
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, []terminalproto.AgentAccount{planAccount("opencode", at, usedUntil(100, at.Add(time.Hour)))}, at.UnixMilli())
	})
	r.s.StartGoalSupervisor()
	first := r.oneOn(t, "Export", "opencode", "opencode-go/primary")
	row := r.at(t, first.ID, 0, isFollowed)
	if reads.Load() != 0 {
		t.Fatal("fresh figures were read again")
	}
	time.Sleep(5 * time.Millisecond)
	if err := r.st.AppendTerminalChatEventFor(r.p.UserID, row.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	goal, err := r.st.GafferGoalFor(r.p.UserID, row.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	r.s.reviewGoal(t.Context(), goal)
	second := r.oneOn(t, "Import", "opencode", "opencode-go/primary")
	r.at(t, second.ID, 0, waitsForPlan)
	third := r.oneOn(t, "Report", "opencode", "opencode-go/primary")
	r.at(t, third.ID, 0, waitsForPlan)
	if n := len(r.starter.asked()); n != 1 || reads.Load() != 1 {
		t.Fatalf("%d sessions started, figures read %d times", n, reads.Load())
	}
}

// A stop is remembered after its stage has moved to a backup, and one on a backup counts as well.
func TestALimitStopIsRememberedOnceItsStageMovedOn(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.alsoRuns(t, effortCaps(true), "codex")
	left := func(used int, at time.Time) []terminalproto.AgentAccount {
		return []terminalproto.AgentAccount{planAccount("opencode", at, usedUntil(100, at.Add(time.Hour))), planAccount("codex", at, usedUntil(used, at.Add(time.Hour)))}
	}
	r.plans(t, now, left(95, now)...)
	asked, answer := make(chan struct{}, 9), make(chan struct{})
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		asked <- struct{}{}
		<-answer
		at := time.Now()
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, left(100, at), at.UnixMilli())
	})
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host}
	item := store.GafferOutcomeSession{Stages: []store.GafferOutcomeStage{{Tool: "opencode", Model: "opencode-go/coder", Backup: &store.GafferStageAgent{Tool: "codex", Model: "gpt"}}}}
	if note, _ := r.s.planUsedUp(o, item); note != "" || len(asked) != 0 {
		t.Fatalf("held on a plan with some left: %q, asked %d times", note, len(asked))
	}
	r.s.limitStop(r.p.UserID, r.project.Host, now.UnixMilli()+1)
	time.Sleep(3 * time.Millisecond)
	// Two look at once: the second waits for the answer the first asked for.
	notes := make(chan string, 2)
	for range 2 {
		go func() { note, _ := r.s.planUsedUp(o, item); notes <- note }()
	}
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("a stop had nothing read again")
	}
	time.Sleep(50 * time.Millisecond)
	close(answer)
	for range 2 {
		if note := <-notes; !strings.HasPrefix(note, "The plans of ") {
			t.Fatalf("started on figures older than the stop: %q", note)
		}
	}
	if len(asked) != 0 {
		t.Fatal("asked more than once for one stop")
	}
	// With something left on the backup, balancing after a stop goes by the new figures too.
	at := time.Now()
	r.plans(t, at, planAccount("opencode", at, usedUntil(70, at.Add(time.Hour))), planAccount("codex", at, usedUntil(20, at.Add(time.Hour))))
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		now := time.Now()
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, left(20, now), now.UnixMilli())
	})
	time.Sleep(3 * time.Millisecond)
	r.s.limitStop(r.p.UserID, r.project.Host, time.Now().UnixMilli())
	if stage, _ := r.s.balanceStage(o, store.GafferOutcomeSession{}, item.Stages[0]); stage.Tool != "codex" {
		t.Fatalf("balanced on figures older than the stop: %+v", stage)
	}
}

// With no room to follow a session, a pipeline that waited for its plan says so, and names no reset time.
func TestAPipelineWaitingForItsPlanSaysWhenThereIsNoRoom(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.s.StartGoalSupervisor()
	goals := r.follow(t, store.MaxActiveGafferGoals)
	r.control(t, goals[0], "pause")
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	o := r.oneOn(t, "Export", "opencode", "opencode-go/primary")
	r.at(t, o.ID, 0, waitsForPlan)
	r.control(t, goals[0], "resume")
	r.s.wakeOutcomes()
	row := r.at(t, o.ID, 0, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Waiting for room") })
	if row.Place != "waiting" || row.PlanResets != 0 {
		t.Fatalf("%+v", row)
	}
	r.control(t, goals[0], "pause")
	r.s.wakeOutcomes()
	r.at(t, o.ID, 0, waitsForPlan)
}

// Outcomes that wait for a plan start nothing, so they do not use up the three that may be starting.
func TestOutcomesWaitingForAPlanDoNotCountAsStarting(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	r.s.StartGoalSupervisor()
	for _, title := range []string{"One", "Two", "Three"} {
		r.at(t, r.oneOn(t, title, "opencode", "opencode-go/primary").ID, 0, waitsForPlan)
	}
	r.at(t, r.oneOn(t, "Four", "opencode", "paid/other").ID, 0, isFollowed)
}

// When the plan is back, the order is as in line, whoever looks first.
func TestAfterAResetTheOlderOutcomeGoesFirst(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.atOnce(t, 1)
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	// No supervisor runs, so only this test looks, in the order it chooses.
	made := func(id string) store.GafferOutcome {
		o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{ID: strings.Repeat(id, 32), Objective: "x", AgentID: r.project.Host, ProjectID: r.project.ID, Tool: "opencode", Model: "opencode-go/primary",
			Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "x", RequestID: strings.Repeat(id, 32)}}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	older, newer := made("a"), made("b")
	look := func(o store.GafferOutcome) (bool, string) {
		ctx := context.WithValue(t.Context(), mergeHoldsKey{}, mergeHolds{})
		o = mustOutcome(t, r, o.ID)
		placed, _ := r.s.takePlace(ctx, o, o.Sessions[0])
		return placed, mustOutcome(t, r, o.ID).Sessions[0].Place
	}
	for _, o := range []store.GafferOutcome{older, newer} {
		if _, place := look(o); place != "plan" {
			t.Fatalf("%s: %q", o.Objective, place)
		}
	}
	r.plans(t, time.Now(), planAccount("opencode", time.Now(), usedUntil(5, now.Add(time.Hour))))
	if placed, place := look(newer); placed || place != "waiting" {
		t.Fatalf("the newer one took the place first: %v %q", placed, place)
	}
	if placed, place := look(older); !placed || place != "held" {
		t.Fatalf("the older one was not placed: %v %q", placed, place)
	}
}

// A paused queue is said before a used-up plan, and drops the plan's time; one start anyway covers one start only.
func TestAPauseAndOneStartAnywayAgainstAUsedUpPlan(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	r.s.StartGoalSupervisor()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: "Export", Prompt: "Do it. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode", Model: "opencode-go/primary"}, {Kind: "review", Tool: "opencode", Model: "opencode-go/primary"}}}}
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.at(t, o.ID, 0, waitsForPlan)
	if err := r.st.SetGafferQueuePausedFor(r.p.UserID, true); err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	if row := r.at(t, o.ID, 0, hasNoTurn); row.PlanResets != 0 || !strings.HasPrefix(row.Note, "Paused") {
		t.Fatalf("%+v", row)
	}
	if err := r.st.SetGafferQueuePausedFor(r.p.UserID, false); err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	r.at(t, o.ID, 0, waitsForPlan)
	held := mustOutcome(t, r, o.ID)
	started, err := r.s.QueuePipeline(r.p.UserID, o.ID, held.Sessions[0].Key, held.Revision, "start")
	if err != nil {
		t.Fatal(err)
	}
	row := started.Sessions[0]
	if note, _ := r.s.usedUp(started, row); note != "" {
		t.Fatalf("still held after start anyway: %q", note)
	}
	// The next stage, and the same one done again, are judged afresh.
	next := row
	next.Stage = 1
	next.Stages = append([]store.GafferOutcomeStage(nil), row.Stages...)
	next.Stages[1].RequestID = strings.Repeat("b", 32)
	again := row
	again.Stages = append([]store.GafferOutcomeStage(nil), row.Stages...)
	again.Stages[0].RequestID = strings.Repeat("c", 32)
	for name, row := range map[string]store.GafferOutcomeSession{"next stage": next, "done again": again} {
		if note, _ := r.s.usedUp(started, row); note == "" {
			t.Fatalf("%s: one start anyway covered it as well", name)
		}
	}
}

// The agent of a pipeline in a microVM uses the VM's sign-ins, not its host's.
func TestAPipelineInAMicroVMIsJudgedOnTheVMsOwnFigures(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host, Tool: "opencode", Model: "opencode-go/primary", EachInVM: true}
	item := store.GafferOutcomeSession{}
	if note, _ := r.s.planUsedUp(o, item); note != "" {
		t.Fatalf("held before its microVM is made: %q", note)
	}
	item.VM = &store.GafferPipelineVM{State: "ready", AgentID: r.project.Host}
	if note, _ := r.s.planUsedUp(o, item); note == "" {
		t.Fatal("its own used-up plan did not hold it")
	}
	item.VM.AgentID = "another-machine"
	if note, _ := r.s.planUsedUp(o, item); note != "" {
		t.Fatalf("held on its host's figures: %q", note)
	}
}

// A held pipeline has its figures read again every half hour. One failed read leaves the old ones, and lets nothing go.
func TestAFailedReadDoesNotLetHeldWorkGo(t *testing.T) {
	r, read := outcomeFixture(t), time.Now().Add(-31*time.Minute)
	account := planAccount("opencode", read, usedUntil(100, read.Add(3*time.Hour)))
	r.plans(t, read, account)
	account.LimitsState = terminalproto.AccountLimitsFailed
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, []terminalproto.AgentAccount{account}, time.Now().UnixMilli())
	})
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host, Tool: "opencode", Model: "opencode-go/primary"}
	if note, _ := r.s.planUsedUp(o, store.GafferOutcomeSession{}); note == "" {
		t.Fatal("a failed read let held work go")
	}
	if kept, _, _ := r.st.MachineAccountsFor(o.OwnerID, o.AgentID); kept.Accounts[0].LimitsState != terminalproto.AccountLimitsFailed {
		t.Fatal("the figures were not read again")
	}
}

// While its machine is away nothing is asked, so it is asked as soon as it is back.
func TestAMachineThatComesBackIsAskedBeforeItsWorkStarts(t *testing.T) {
	r, read := outcomeFixture(t), time.Now().Add(-8*time.Hour)
	r.plans(t, read, planAccount("opencode", read, usedUntil(100, read.Add(48*time.Hour))))
	machine := &awayStarter{outcomeStarterFake: r.starter}
	machine.away.Store(true)
	r.s.SetSessionStarter(machine)
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		if machine.away.Load() {
			return nil
		}
		now := time.Now()
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, now.Add(40*time.Hour)))}, now.UnixMilli())
	})
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host, Tool: "opencode", Model: "opencode-go/primary"}
	r.s.planUsedUp(o, store.GafferOutcomeSession{})
	machine.away.Store(false)
	if note, _ := r.s.planUsedUp(o, store.GafferOutcomeSession{}); note == "" {
		t.Fatal("its old figures were not read again once it was back")
	}
}

// A merge held for its plan asks GitHub nothing until the plan is back.
func TestAMergeWaitingForItsPlanAsksGitHubNothing(t *testing.T) {
	r, now := outcomeFixture(t), time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))))
	var asked atomic.Int32
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		if github {
			asked.Add(1)
		}
		return baseWork(github, mergedPullResult(fixedHead, "OPEN", 0)), nil
	})
	r.s.StartGoalSupervisor()
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.Sessions = planned.Sessions[:1]
	row := &planned.Sessions[0]
	row.WorkDir, row.MergeApproved, row.PullNumber = "/work/export", true, 7
	row.Stages = []store.GafferOutcomeStage{{Kind: "merge", Tool: "opencode", Model: "opencode-go/primary", RequestID: row.RequestID}}
	o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	r.at(t, o.ID, 0, waitsForPlan)
	time.Sleep(300 * time.Millisecond)
	if asked.Load() != 0 {
		t.Fatalf("asked GitHub %d times", asked.Load())
	}
	r.plans(t, time.Now(), planAccount("opencode", time.Now(), usedUntil(5, now.Add(time.Hour))))
	r.s.wakeOutcomes()
	r.at(t, o.ID, 0, func(store.GafferOutcomeSession) bool { return asked.Load() > 0 })
}
