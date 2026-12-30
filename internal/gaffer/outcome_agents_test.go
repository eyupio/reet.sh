package gaffer

import (
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (r *outcomeRig) heavyOn(t *testing.T, member store.GafferCrewTier) {
	t.Helper()
	if _, err := r.s.SaveCrew(r.p.UserID, store.GafferCrew{Heavy: member}); err != nil {
		t.Fatal(err)
	}
}

// withoutCodex is a machine that says Codex is not installed, with its chat turned on for the account.
func (r *outcomeRig) withoutCodex(t *testing.T) {
	t.Helper()
	r.alsoRuns(t, effortCaps(true), "codex")
	caps := effortCaps(true)
	*caps.ACPAgents = append(*caps.ACPAgents, terminalproto.ACPAgent{Tool: "codex", Adapter: "codex-acp", State: "missing"})
	r.reconnect(t, caps)
}

func refusedWith(t *testing.T, err error, words ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("not refused, want %q", words)
	}
	for _, want := range words {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("%q lacks %q", err, want)
		}
	}
}

func (r *outcomeRig) nothingSaved(t *testing.T) {
	t.Helper()
	if rows, err := r.s.Outcomes(r.p.UserID); err != nil || len(rows) != 0 || len(r.starter.asked()) != 0 {
		t.Fatalf("saved or started: %+v %v", rows, err)
	}
}

// A stage that names no agent takes its tier's from the saved crew. Where the project's machine says it cannot run that
// agent, the start is refused before anything is saved, not when the stage launches.
func TestAStartIsRefusedWhenTheCrewPutsAStageOnAnAgentTheMachineLacks(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.s.StartGoalSupervisor()
	// Its backup is there, and does not stand in for it.
	r.heavyOn(t, store.GafferCrewTier{Tool: "codex", Backup: &store.GafferStageAgent{Tool: "opencode"}})
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tier: "standard"}, {Kind: "review", Tier: "heavy"}}}}
	for name, start := range map[string]func(int64, OutcomeInput) (store.GafferOutcome, error){"check": r.s.DryRunOutcome, "start": r.s.CreateOutcome} {
		t.Run(name, func(t *testing.T) {
			_, err := start(r.p.UserID, r.in)
			refusedWith(t, err, "The review stage of “Export API” runs on Codex (your saved heavy crew)", "cannot find the adapter its chat needs (codex-acp) on its PATH", "Nothing was started.", "Change your heavy crew in Gaffer settings", "run reet agent restart")
		})
	}
	// The Verify stage that criteria add is on the heavy crew too.
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Criteria: []string{"It exports CSV"}, Stages: []OutcomeStageInput{{Kind: "code", Tier: "standard"}}}}
	_, err := r.s.CreateOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "The verify stage of “Export API” runs on Codex")
	// A stage's own agent is not said to be the crew's, and a part of a split stage is named.
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Stages: []OutcomeStageInput{
		{Kind: "code", Tool: "opencode", Part: "API", Brief: "The endpoint."}, {Kind: "code", Tool: "codex", Part: "Page", Brief: "The page."}}}}
	_, err = r.s.CreateOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "The code / Page stage of “Export API” runs on Codex, which", "Choose another agent for that stage")
	// A pipeline with no stages runs on the outcome's own agent.
	r.in.Tool, r.in.Sessions = "codex", []OutcomeSession{{Title: "Export button", Prompt: "Add the button. Do not merge."}}
	_, err = r.s.CreateOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "“Export button” runs on Codex")
	old := effortCaps(true)
	*old.ACPAgents = append(*old.ACPAgents, terminalproto.ACPAgent{Tool: "codex", Adapter: "codex-acp", Version: "0.1.0", State: "incompatible"})
	r.reconnect(t, old)
	_, err = r.s.CreateOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "its chat adapter (codex-acp 0.1.0) is older than reet needs", "or update it there")
	r.nothingSaved(t)
	// Only the backup is missing: that holds nothing.
	r.in.Tool = "opencode"
	r.in.Sessions = []OutcomeSession{{Title: "Export page", Prompt: "Add the page. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode", Backup: &store.GafferStageAgent{Tool: "codex"}}}}}
	if _, err := r.s.DryRunOutcome(r.p.UserID, r.in); err != nil {
		t.Fatalf("missing backup: %v", err)
	}
}

// An agent whose chat the account has turned off is not said to be missing: the switch is what to change.
func TestAStartOnACrewAgentTurnedOffForTheAccountNamesTheSwitch(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.heavyOn(t, store.GafferCrewTier{Tool: "claude"})
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Stages: []OutcomeStageInput{{Kind: "review", Tier: "heavy"}}}}
	_, err := r.s.CreateOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "runs on Claude Code (your saved heavy crew), whose chat is turned off for your account", "turn its chat on in Settings > Agents")
	if strings.Contains(err.Error(), "installed") {
		t.Fatal(err)
	}
	r.nothingSaved(t)
}

func TestAddedPipelinesAreRefusedWhenTheCrewPutsAStageOnAnAgentTheMachineLacks(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	before := r.settle(t, created.ID)
	r.heavyOn(t, store.GafferCrewTier{Tool: "codex"})
	_, err = r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Docs", Prompt: "Document it. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tier: "heavy"}}}}})
	refusedWith(t, err, "The code stage of “Docs” runs on Codex", "Nothing was added.")
	if now := mustOutcome(t, r, created.ID); len(now.Sessions) != len(before.Sessions) {
		t.Fatalf("%d pipelines, want %d", len(now.Sessions), len(before.Sessions))
	}
}

func TestATemplateLaunchIsRefusedWhenItsCrewIsNotOnTheMachine(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.s.StartGoalSupervisor()
	o := finishedOutcome(t, r)
	saved, err := r.s.SaveTemplate(r.p.UserID, TemplateSaveInput{RequestID: request(1), OutcomeID: o.ID, Name: "CSV export"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.SaveCrew(r.p.UserID, store.GafferCrew{Light: store.GafferCrewTier{Tool: "codex"}, Standard: store.GafferCrewTier{Tool: "codex"}, Heavy: store.GafferCrewTier{Tool: "codex"}}); err != nil {
		t.Fatal(err)
	}
	_, _, err = r.s.LaunchTemplate(r.p.UserID, saved.ID, TemplateLaunchInput{RequestID: request(2), Version: 1, ProjectID: r.project.ID, Tool: "opencode", Confirmed: true}, skillsAt(map[string]string{"library:review": "rev-1"}))
	refusedWith(t, err, "runs on Codex", "Nothing was started.")
	if rows, err := r.s.Outcomes(r.p.UserID); err != nil || len(rows) != 1 {
		t.Fatalf("%d outcomes %v", len(rows), err)
	}
}

// What a machine last said is judged only while it is the word to go on: a machine that never described its chats is
// left to the launch, and work for one that is away waits, as it did. One that says it has no agent at all has spoken.
func TestOnlyAMachinesCurrentWordOnItsAgentsHoldsAStart(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.s.StartGoalSupervisor()
	r.heavyOn(t, store.GafferCrewTier{Tool: "codex"})
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tier: "heavy"}}}}
	machine := &awayStarter{outcomeStarterFake: r.starter}
	machine.away.Store(true)
	r.s.SetSessionStarter(machine)
	if _, err := r.s.DryRunOutcome(r.p.UserID, r.in); err != nil {
		t.Fatalf("away: %v", err)
	}
	machine.away.Store(false)
	_, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "runs on Codex")

	none := effortCaps(true)
	none.ACP, none.ACPLiveControls, none.ACPStartOptions, none.ACPAgentOptions = false, false, false, false
	none.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "missing"}, {Tool: "codex", Adapter: "codex-acp", State: "missing"}}
	r.reconnect(t, none)
	_, err = r.s.DryRunOutcome(r.p.UserID, r.in)
	refusedWith(t, err, "runs on Codex")

	none.ACPAgents = nil
	r.reconnect(t, none)
	if _, err := r.s.DryRunOutcome(r.p.UserID, r.in); err != nil {
		t.Fatalf("never described: %v", err)
	}
}

// A pipeline in a microVM starts from the VM's own image, so the machine's agents do not hold it, however the plan came
// to be in one. A plan that would take microVMs only if there is room is judged on the machine when there is none.
func TestPipelinesInMicroVMsAreNotJudgedOnTheMachinesAgents(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.s.StartGoalSupervisor()
	vms := &vmsFake{known: true, free: 1}
	r.s.SetPipelineVMs(vms)
	hub, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	r.heavyOn(t, store.GafferCrewTier{Tool: "codex"})
	in := r.in
	in.ProjectID = hub.ID
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tier: "heavy"}}}}
	_, err = r.s.DryRunOutcome(r.p.UserID, in)
	refusedWith(t, err, "runs on Codex")
	asked, ifRoom := in, in
	asked.EachInVM, ifRoom.VMIfRoom = true, true
	for name, plan := range map[string]OutcomeInput{"asked": asked, "if room": ifRoom} {
		if o, err := r.s.DryRunOutcome(r.p.UserID, plan); err != nil || !o.EachInVM {
			t.Fatalf("%s: %v", name, err)
		}
	}
	vms.mu.Lock()
	vms.free = 0
	vms.mu.Unlock()
	_, err = r.s.DryRunOutcome(r.p.UserID, ifRoom)
	refusedWith(t, err, "runs on Codex")
	refusedWith(t, err, "These pipelines would run on the machine, not in reet microVMs: The machine has 0 free microVM places and this plan has 1 pipelines.")
	vms.mu.Lock()
	vms.free = 2
	vms.mu.Unlock()
	// Pipelines added to an outcome in microVMs are not judged either.
	inVMs := asked
	inVMs.Sessions = []OutcomeSession{{Title: "Export button", Prompt: "Add the button. Do not merge."}}
	created, err := r.s.CreateOutcome(r.p.UserID, inVMs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Confirmed: true, Sessions: in.Sessions}); err != nil {
		t.Fatalf("added in a microVM: %v", err)
	}
	vms.mu.Lock()
	vms.free = 2
	vms.mu.Unlock()
	hub.Isolation = store.IsolationVM
	if _, err := r.st.UpdateFolderProjectFor(r.p.UserID, hub, hub.Version); err != nil {
		t.Fatal(err)
	}
	if o, err := r.s.DryRunOutcome(r.p.UserID, in); err != nil || !o.EachInVM {
		t.Fatalf("a microVM-only project: %v", err)
	}
}

// lowPlans has OpenCode's plan at one tenth for the cheap model, with Codex signed in and plenty left: the machine finds
// a sign-in there though it cannot run Codex as a chat.
func (r *outcomeRig) lowPlans(t *testing.T) {
	t.Helper()
	now := time.Now()
	r.plans(t, now, planAccount("opencode", now, window("week", 20, ""), window("week", 90, "cheap")), planAccount("codex", now, window("week", 5, "")))
}

// A stage whose plan runs low passes over a backup its machine says it cannot run, and takes the next.
func TestALowPlanPassesOverABackupTheMachineLacks(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	r.lowPlans(t)
	machine := &awayStarter{outcomeStarterFake: r.starter}
	r.s.SetSessionStarter(machine)
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host}
	stage := store.GafferOutcomeStage{Kind: "code", Tool: "opencode", Model: "cheap/coder", Backup: &store.GafferStageAgent{Tool: "codex"}}
	if to, changed := r.s.balanceStage(o, store.GafferOutcomeSession{}, stage); changed {
		t.Fatalf("moved to an agent the machine lacks: %+v", to)
	}
	stage.More = []store.GafferStageAgent{{Tool: "opencode", Model: "other/coder"}}
	if to, changed := r.s.balanceStage(o, store.GafferOutcomeSession{}, stage); !changed || to.Model != "other/coder" || to.Balanced == "" {
		t.Fatalf("the next backup was not taken: %+v", to)
	}
	// A machine that is away, or never described its chats, is not judged.
	machine.away.Store(true)
	if to, _ := r.s.balanceStage(o, store.GafferOutcomeSession{}, stage); to.Tool != "codex" {
		t.Fatalf("away: %+v", to)
	}
	machine.away.Store(false)
	silent := effortCaps(true)
	silent.ACP, silent.ACPLiveControls, silent.ACPStartOptions, silent.ACPAgents = false, false, false, nil
	r.reconnect(t, silent)
	if to, _ := r.s.balanceStage(o, store.GafferOutcomeSession{}, stage); to.Tool != "codex" {
		t.Fatalf("never described: %+v", to)
	}
}

// A backup the machine cannot run does not make a stage start on a plan with nothing left.
func TestAUsedUpPlanIsWaitedForWhenItsOnlyBackupIsNotOnTheMachine(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	now := time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))), planAccount("codex", now, window("week", 5, "")))
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host}
	stage := store.GafferOutcomeStage{Kind: "code", Tool: "opencode", Model: "opencode-go/coder", Backup: &store.GafferStageAgent{Tool: "codex"}}
	note, resets := r.s.planUsedUp(o, store.GafferOutcomeSession{Stages: []store.GafferOutcomeStage{stage}})
	if note != "OpenCode (opencode-go/coder)’s plan is used up on this machine. This starts by itself when it resets." || resets == 0 {
		t.Fatalf("%q %d", note, resets)
	}
	// The same after a limit has already moved the stage once, for the backups still to come.
	stage.UsageFailover, stage.More = true, []store.GafferStageAgent{{Tool: "opencode", Model: "opencode-go/coder"}, {Tool: "codex", Model: "gpt"}}
	stage.Backup = &store.GafferStageAgent{Tool: "opencode", Model: "opencode-go/other"}
	if again, _ := r.s.planUsedUp(o, store.GafferOutcomeSession{Stages: []store.GafferOutcomeStage{stage}}); again != note {
		t.Fatalf("after a limit: %q", again)
	}
}

// limitedOnGaffer is a stage stopped at its usage limit on an outcome whose decisions are Gaffer's.
func limitedOnGaffer(t *testing.T, standard store.GafferCrewTier, away bool) limitedStage {
	t.Helper()
	l := limitedStageOn(t, standard)
	machine := &awayStarter{outcomeStarterFake: l.r.starter}
	machine.away.Store(away)
	l.r.s.SetSessionStarter(machine)
	if _, err := l.r.st.UpdateGafferOutcomeFor(l.r.p.UserID, l.id, l.outcome(t).Revision, func(o *store.GafferOutcome) bool { o.Automation = true; return true }); err != nil {
		t.Fatal(err)
	}
	return l
}

// Where Gaffer decides, a stage that hit its limit goes on with the first backup the machine can run. With none, nothing
// starts and the stopped session is left for the person, until the machine says it has one.
func TestAfterALimitGafferTakesOnlyABackupTheMachineHas(t *testing.T) {
	codex := &store.GafferStageAgent{Tool: "codex", Model: "gpt-backup"}
	t.Run("the next one", func(t *testing.T) {
		l := limitedOnGaffer(t, store.GafferCrewTier{Backup: codex, More: []store.GafferStageAgent{{Tool: "opencode", Model: "paid/second"}}}, false)
		l.r.s.rebalanceStopped(t.Context())
		l.r.piece(t, l.id, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.SessionID != l.first.SessionID && p.Stages[0].Model == "paid/second"
		})
	})
	t.Run("none", func(t *testing.T) {
		l := limitedOnGaffer(t, store.GafferCrewTier{Backup: codex}, false)
		l.r.s.rebalanceStopped(t.Context())
		l.untouched(t)
		if stage := l.outcome(t).Sessions[0].Stages[0]; stage.Tool != "opencode" || stage.UsageFailover || stage.NextUsageBackupState != "unavailable" {
			t.Fatalf("%+v", stage)
		}
		l.r.alsoRuns(t, effortCaps(true), "codex")
		l.r.s.rebalanceStopped(t.Context())
		l.r.piece(t, l.id, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stages[0].Tool == "codex"
		})
	})
	t.Run("away", func(t *testing.T) {
		l := limitedOnGaffer(t, store.GafferCrewTier{Backup: codex}, true)
		l.r.s.rebalanceStopped(t.Context())
		l.untouched(t)
		// Back with the agent set up meanwhile, it goes on.
		l.r.alsoRuns(t, effortCaps(true), "codex")
		machine := &awayStarter{outcomeStarterFake: l.r.starter}
		l.r.s.SetSessionStarter(machine)
		l.r.s.rebalanceStopped(t.Context())
		l.r.piece(t, l.id, func(p store.GafferOutcomeSession) bool {
			return p.State == "following" && p.Stages[0].Tool == "codex"
		})
	})
}

// Waiting after a limit is the person's: a stage run again waits for its plan where the only backup cannot run.
func TestAStageRunAgainAfterALimitWaitsForItsPlan(t *testing.T) {
	l := limitedOnGaffer(t, store.GafferCrewTier{Backup: &store.GafferStageAgent{Tool: "codex", Model: "gpt-backup"}}, false)
	o := l.outcome(t)
	if _, err := l.r.st.UpdateGafferOutcomeFor(l.r.p.UserID, l.id, o.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].Stages[0].Model = "opencode-go/primary"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	l.r.plans(t, now, planAccount("opencode", now, usedUntil(100, now.Add(time.Hour))), planAccount("codex", now, window("week", 5, "")))
	o = l.outcome(t)
	if _, err := l.r.s.RestartPipelineStage(l.r.p.UserID, l.id, l.first.Key, l.first.SessionID, o.Revision); err != nil {
		t.Fatal(err)
	}
	l.r.piece(t, l.id, waitsForPlan)
}

// Sent back, a stage does not move up to an agent the machine cannot run: it is done again on the one it has.
func TestAStageSentBackStaysOffATierTheMachineLacks(t *testing.T) {
	for _, away := range []bool{false, true} {
		r := outcomeFixture(t)
		r.withoutCodex(t)
		machine := &awayStarter{outcomeStarterFake: r.starter}
		r.s.SetSessionStarter(machine)
		if _, err := r.s.SaveCrew(r.p.UserID, store.GafferCrew{Standard: store.GafferCrewTier{Tool: "opencode", Model: "mid/model"}, Heavy: store.GafferCrewTier{Tool: "codex", Model: "strong"}}); err != nil {
			t.Fatal(err)
		}
		r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint.", Stages: []OutcomeStageInput{{Kind: "code"}, {Kind: "test"}}}}
		r.s.StartGoalSupervisor()
		created, err := r.s.CreateOutcome(r.p.UserID, r.in)
		if err != nil {
			t.Fatal(err)
		}
		r.piece(t, created.ID, isFollowed)
		machine.away.Store(away)
		o, err := r.s.SendPipelineBack(r.p.UserID, created.ID, "a", "code", "The header row is missing.")
		if err != nil {
			t.Fatal(err)
		}
		if stage := o.Sessions[0].Stages[0]; (stage.Tool == "codex") != away || (stage.Tier == "heavy") != away {
			t.Fatalf("away %v: %+v", away, stage)
		} else if held := "Not moved up to heavy when it was sent back, because its machine could not run Codex, that tier’s agent."; !away && stage.TierHeld != held || away && stage.TierHeld != "" {
			t.Fatalf("away %v: the page is told %q", away, stage.TierHeld)
		}
	}
}

// A stage cannot be put on, or added with, an agent the machine cannot run.
func TestAStageIsNotPutOnAnAgentTheMachineLacks(t *testing.T) {
	r, o := stageOutcome(t, []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}, {Kind: "test", Tool: "opencode", State: "pending"}}, "following", 1)
	r.withoutCodex(t)
	machine := &awayStarter{outcomeStarterFake: r.starter}
	r.s.SetSessionStarter(machine)
	key, codex := o.Sessions[0].Key, StageWorker{Tool: "codex"}
	_, err := r.s.SetPipelineStage(r.p.UserID, o.ID, key, 1, codex, o.Revision)
	refusedWith(t, err, "The test stage of “", "” runs on Codex, which", "cannot find the adapter its chat needs (codex-acp)", "The stage was left as it was. Choose another agent for that stage, or")
	_, err = r.s.AddPipelineStage(r.p.UserID, o.ID, key, "pr", codex, o.Revision)
	refusedWith(t, err, "runs on Codex, which", "No stage was added.")
	// What cannot be changed at all is said to be that.
	_, err = r.s.SetPipelineStage(r.p.UserID, o.ID, key, 0, codex, o.Revision)
	refusedWith(t, err, "A stage that is done cannot be changed.")
	if now := mustOutcome(t, r, o.ID); now.Revision != o.Revision {
		t.Fatal("a refused change was saved")
	}
	machine.away.Store(true)
	if _, err = r.s.SetPipelineStage(r.p.UserID, o.ID, key, 1, codex, o.Revision); err != nil {
		t.Fatalf("away: %v", err)
	}
}

// A pipeline in a microVM is judged on what the microVM says, not its host.
func TestAPipelineInAMicroVMIsJudgedOnTheVMsOwnAgents(t *testing.T) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	o := store.GafferOutcome{OwnerID: r.p.UserID, AgentID: "the-host", EachInVM: true}
	codex := []store.GafferStageAgent{{Tool: "codex"}}
	item := store.GafferOutcomeSession{}
	if len(r.s.runnable(o, item, codex)) != 1 {
		t.Fatal("judged before its microVM is made")
	}
	item.VM = &store.GafferPipelineVM{State: "ready", AgentID: r.project.Host}
	if len(r.s.runnable(o, item, codex)) != 0 {
		t.Fatal("not judged on its microVM")
	}
	item.Title, item.Stages = "Export API", []store.GafferOutcomeStage{{Kind: "code", Tool: "codex"}}
	if err := r.s.agentsOnMachine(o, []store.GafferOutcomeSession{item}, "The stage was left as it was."); err == nil || err.Error() != "The code stage of “Export API” runs on Codex, which this pipeline’s microVM cannot run as a chat. The stage was left as it was. Choose another agent for that stage, then try again." {
		t.Fatalf("%v", err)
	}
	item.State, item.Stages = "following", []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", Backup: &codex[0], NextUsageBackup: "Codex"}}
	o.Sessions = []store.GafferOutcomeSession{item}
	if got := r.s.withAgentUsage(r.p.UserID, o).Sessions[0].Stages[0].NextUsageBackupState; got != "unavailable" {
		t.Fatalf("the card was judged on the host: %q", got)
	}
}

// A pipeline in a microVM is balanced on the plans of that microVM's own sign-ins, whatever its host's have left.
func TestAStageInAMicroVMIsBalancedOnTheVMsOwnPlans(t *testing.T) {
	r := outcomeFixture(t)
	now, uid := time.Now(), r.p.UserID
	host, _, err := r.st.EnrollSyncAgent(uid, "vm host", "linux")
	if err != nil {
		t.Fatal(err)
	}
	o := store.GafferOutcome{OwnerID: uid, AgentID: host.ID, EachInVM: true}
	item := store.GafferOutcomeSession{VM: &store.GafferPipelineVM{State: "ready", AgentID: r.project.Host}}
	stage := store.GafferOutcomeStage{Kind: "code", Tool: "opencode", Model: "a/one", Backup: &store.GafferStageAgent{Tool: "claude"}}
	r.alsoRuns(t, effortCaps(true), "claude")
	low := []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 95, "")), planAccount("claude", now, window("week", 5, ""))}
	full := []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 5, "")), planAccount("claude", now, window("week", 5, ""))}
	for _, c := range []struct {
		vm, host []terminalproto.AgentAccount
		want     string
	}{{full, low, "opencode"}, {low, full, "claude"}} {
		for id, accounts := range map[string][]terminalproto.AgentAccount{r.project.Host: c.vm, host.ID: c.host} {
			if err = r.st.SaveMachineAccountsFor(uid, id, accounts, now.UnixMilli()); err != nil {
				t.Fatal(err)
			}
		}
		if to, _ := r.s.balanceStage(o, item, stage); to.Tool != c.want {
			t.Fatalf("on %s, want %s", to.Tool, c.want)
		}
	}
}

// Both ways a stage is moved for a low plan go by the pipeline's own microVM, which cannot run the backup. Its host can.
func TestAStageInAMicroVMStaysOffABackupOnlyItsHostRuns(t *testing.T) {
	t.Run("connected", func(t *testing.T) { staysOffItsHostsBackup(t, false) })
	// A start wakes a microVM that was shut down, so it does not wait for its next report.
	t.Run("shut down", func(t *testing.T) { staysOffItsHostsBackup(t, true) })
}

func staysOffItsHostsBackup(t *testing.T, down bool) {
	r := outcomeFixture(t)
	r.withoutCodex(t)
	host, _, err := r.st.EnrollSyncAgent(r.p.UserID, "vm host", "linux")
	if err != nil {
		t.Fatal(err)
	}
	caps := effortCaps(true)
	*caps.ACPAgents = append(*caps.ACPAgents, terminalproto.ACPAgent{Tool: "codex", Adapter: "codex-acp", State: "available", MinimumVersion: "1.0.0"})
	caps.Tools, caps.AgentsV2 = []string{"codex", "opencode"}, true
	if _, err = r.st.BeginRemoteConnectionFor(r.p.UserID, host.ID, strings.Repeat("3", 32), caps); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err = r.st.SaveMachineAccountsFor(r.p.UserID, host.ID, []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 95, "")), planAccount("codex", now, window("week", 5, ""))}, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode", Model: "cheap/coder", Backup: &store.GafferStageAgent{Tool: "codex"}}}}}
	if down {
		r.s.SetSessionStarter(oneAwayStarter{r.starter, r.project.Host})
	}
	r.s.StartGoalSupervisor()
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.AgentID, planned.EachInVM = host.ID, true
	planned.Sessions[0].VM = &store.GafferPipelineVM{Host: host.ID, Name: "vm-1", AgentID: r.project.Host, ProjectID: r.project.ID, Dir: r.project.Dir, State: "ready"}
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	first := r.piece(t, created.ID, isFollowed)
	if first.Stages[0].Tool != "opencode" {
		t.Fatalf("started on a backup its microVM lacks: %+v", first.Stages[0])
	}
	if err = r.starter.EndOutcomeSession(t.Context(), r.p.UserID, first.SessionID); err != nil {
		t.Fatal(err)
	}
	r.s.rebalanceStopped(t.Context())
	if stage := mustOutcome(t, r, created.ID).Sessions[0].Stages[0]; stage.Rebalanced || stage.Tool != "opencode" {
		t.Fatalf("run again for a backup its microVM lacks: %+v", stage)
	}
}

// oneAwayStarter has one machine away.
type oneAwayStarter struct {
	*outcomeStarterFake
	id string
}

func (a oneAwayStarter) OutcomeMachineAway(_ int64, id string) string {
	if id == a.id {
		return "vm-1"
	}
	return ""
}
