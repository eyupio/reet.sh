package gaffer

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

func TestAStageOfAPipelineWithAVMStartsOnTheVM(t *testing.T) {
	r := outcomeFixture(t)
	r.in.Model, r.in.Trust = "provider/model-a", true
	r.s.StartGoalSupervisor()
	// The plan is stored by hand, so the first pipeline has its VM before anything runs.
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	vm := store.GafferPipelineVM{Host: r.project.Host, Name: "vm-1", AgentID: "vm-agent", ProjectID: "vm-project", Dir: "/work/vm-1", State: "ready"}
	planned.Sessions[0].VM = &vm
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	r.settle(t, created.ID)
	asked := r.starter.asked()
	if len(asked) != 2 {
		t.Fatalf("launches: %+v", asked)
	}
	for _, launch := range asked {
		onVM := launch.Title == r.in.Sessions[0].Title
		wantAgent, wantProject, wantDir := r.project.Host, r.project.ID, "/work/billing"
		if onVM {
			wantAgent, wantProject, wantDir = vm.AgentID, vm.ProjectID, vm.Dir
		}
		if launch.AgentID != wantAgent || launch.ProjectID != wantProject || launch.Dir != wantDir {
			t.Fatalf("%s launched on %s %s %s, want %s %s %s", launch.Title, launch.AgentID, launch.ProjectID, launch.Dir, wantAgent, wantProject, wantDir)
		}
	}
}

// vmsFake makes a VM for a pipeline and counts how often it was asked.
type vmsFake struct {
	mu     sync.Mutex
	made   int
	free   int
	known  bool
	resume []string
	// signIns is what the host hands its VMs, when it has said.
	signIns   []string
	signKnown bool
}

func (f *vmsFake) Make(_ context.Context, _ int64, host, _, resume string, recorded func(string)) (store.GafferPipelineVM, error) {
	f.mu.Lock()
	f.made++
	f.resume = append(f.resume, resume)
	n := f.made
	f.mu.Unlock()
	name := resume
	if name == "" {
		name = "vm-" + strconv.Itoa(n)
	}
	recorded(name)
	return store.GafferPipelineVM{Host: host, Name: name, AgentID: "agent-" + name, ProjectID: "project-" + name, Dir: "/work/" + name}, nil
}

func (f *vmsFake) Free(int64, string) (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.free, f.known
}

func (f *vmsFake) SignIns(int64, string) ([]string, bool) { return f.signIns, f.signKnown }

func eachInVM(t *testing.T, r *outcomeRig, vms *vmsFake) store.GafferOutcome {
	t.Helper()
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.EachInVM = true
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	return created
}

func TestAPipelineMakesItsOwnVMOnceAndKeepsItForItsStages(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5}
	created := eachInVM(t, r, vms)
	o := r.settle(t, created.ID)
	if vms.made != 2 {
		t.Fatalf("made %d VMs for 2 pipelines", vms.made)
	}
	for i, item := range o.Sessions {
		if item.VM == nil || item.VM.State != "ready" || item.VM.Name == "" {
			t.Fatalf("pipeline %d: %+v", i, item.VM)
		}
	}
	if o.Sessions[0].VM.Name == o.Sessions[1].VM.Name {
		t.Fatal("two pipelines share a VM")
	}
	for _, launch := range r.starter.asked() {
		onOwn := false
		for _, item := range o.Sessions {
			onOwn = onOwn || launch.AgentID == item.VM.AgentID && launch.Dir == item.VM.Dir
		}
		if !onOwn {
			t.Fatalf("launched on %s %s, not on a pipeline's VM", launch.AgentID, launch.Dir)
		}
	}
}

func TestAPipelineWaitsForAPlaceWhenNoneIsFree(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 0}
	created := eachInVM(t, r, vms)
	time.Sleep(300 * time.Millisecond)
	o := mustOutcome(t, r, created.ID)
	if vms.made != 0 || o.Sessions[0].State == "failed" || !strings.Contains(o.Sessions[0].Note, "Waiting for a microVM place") {
		t.Fatalf("made %d: %+v", vms.made, o.Sessions[0])
	}
	vms.mu.Lock()
	vms.free = 2
	vms.mu.Unlock()
	if after := r.settle(t, created.ID); after.State != "settled" || vms.made != 2 {
		t.Fatalf("made %d: %+v", vms.made, after)
	}
}

func TestARestartWhilePreparingMakesNoSecondVM(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 0}
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.EachInVM = true
	planned.Sessions[0].VM = &store.GafferPipelineVM{Host: r.project.Host, Name: "vm-before", State: "preparing"}
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	// The second pipeline waits for a place and keeps the first one the only one to run.
	r.s.wakeOutcomes()
	deadline := time.Now().Add(15 * time.Second)
	for {
		vms.mu.Lock()
		made, resume := vms.made, append([]string(nil), vms.resume...)
		vms.mu.Unlock()
		if made == 1 {
			if resume[0] != "vm-before" {
				t.Fatalf("resumed %q, want the recorded VM", resume[0])
			}
			if got := mustOutcome(t, r, created.ID).Sessions[0].VM.Name; got != "vm-before" {
				t.Fatalf("pipeline holds %q", got)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the recorded VM was never taken up")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAPlanThatCannotRunEachPipelineInAVMIsRefused(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	vms := &vmsFake{known: true, free: 1}
	r.s.SetPipelineVMs(vms)
	github, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.ProjectID, in.EachInVM = github.ID, true
	refused := func(want string) {
		t.Helper()
		if _, err := r.s.DryRunOutcome(r.p.UserID, in); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want a refusal naming %q, got %v", want, err)
		}
	}
	refused("1 free microVM places and this plan has 2 pipelines")
	vms.free = 2
	if _, err := r.s.DryRunOutcome(r.p.UserID, in); err != nil {
		t.Fatal(err)
	}
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the endpoint.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}}}
	vms.signKnown = true
	refused("GitHub sign-in")
	vms.signIns = []string{"GH_TOKEN"}
	if _, err := r.s.DryRunOutcome(r.p.UserID, in); err != nil {
		t.Fatal(err)
	}
	in.Yolo = true
	if _, err := r.s.DryRunOutcome(r.p.UserID, in); err != nil {
		t.Fatalf("YOLO in a microVM: %v", err)
	}
	in.Yolo = false
	in.ProjectID = r.project.ID
	refused("repository on GitHub")
	r.s.SetPipelineVMs(nil)
	in.ProjectID = github.ID
	refused("cannot make microVMs")
}

// A pipeline that works in a microVM never starts on the machine itself. Its
// record here has a launch that was recorded and never sent, and no VM: the
// path that does not make one. It fails with the reason and nothing starts.
func TestAPipelineWithoutItsVMNeverStartsOnTheMachine(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5}
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.EachInVM = true
	for i := range planned.Sessions {
		planned.Sessions[i].UnsureRequest = strings.Repeat(string(rune('a'+i)), 32)
	}
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	o := r.settle(t, created.ID)
	if asked := r.starter.asked(); len(asked) != 0 {
		t.Fatalf("started without a VM: %+v", asked)
	}
	if vms.made != 0 {
		t.Fatalf("made %d VMs", vms.made)
	}
	for _, item := range o.Sessions {
		if item.State != "failed" || !strings.Contains(item.Note, "was not started on the machine itself") {
			t.Fatalf("pipeline %s: %s %q", item.Key, item.State, item.Note)
		}
	}
}

// Pipelines added to an outcome whose pipelines each work in a microVM are
// checked for room as a new plan is, before anything is saved.
func TestPipelinesAddedToAVMOutcomeNeedRoomFirst(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 2}
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	github, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.ProjectID, in.EachInVM = github.ID, true
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	vms.mu.Lock()
	vms.free = 0
	vms.mu.Unlock()
	add := AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export history", Prompt: "Add an export history page. Do not merge."}}}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, add); err == nil || !strings.Contains(err.Error(), "0 free microVM places") {
		t.Fatalf("added with no room: %v", err)
	}
	if o := mustOutcome(t, r, created.ID); len(o.Sessions) != 2 {
		t.Fatalf("the refused pipeline was saved: %d pipelines", len(o.Sessions))
	}
	vms.mu.Lock()
	vms.free = 1
	vms.mu.Unlock()
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, add); err != nil {
		t.Fatalf("added with room: %v", err)
	}
}
