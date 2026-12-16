package gaffer

import (
	"testing"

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
