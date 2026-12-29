package gaffer

import (
	"strings"
	"testing"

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
