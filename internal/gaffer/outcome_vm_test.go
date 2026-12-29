package gaffer

import (
	"context"
	"errors"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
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
	// hold, when set, keeps Make at each step it tells until it is let go.
	hold chan struct{}
	// refuse, when set, is why Make fails at its code.
	refuse string
	// on, when set, is the project whose machine stands in for the VMs, so that sessions do start in them.
	on store.FolderProject
}

func (f *vmsFake) Make(ctx context.Context, _ int64, host, _, resume string, progress func(store.GafferPipelineVM)) (store.GafferPipelineVM, error) {
	f.mu.Lock()
	f.made++
	f.resume = append(f.resume, resume)
	n, refuse := f.made, f.refuse
	f.mu.Unlock()
	name := resume
	if name == "" {
		name = "vm-" + strconv.Itoa(n)
	}
	// at is the VM with its steps in these states, and the rest waiting.
	at := func(states ...string) store.GafferPipelineVM {
		vm := store.GafferPipelineVM{Host: host, Name: name, Repo: "acme/billing"}
		for i, step := range []string{"machine", "code", "skills", "agent"} {
			vm.Steps = append(vm.Steps, store.StartStep{Name: step, State: append(states, "waiting", "waiting", "waiting")[i]})
		}
		return vm
	}
	unnamed := at("running")
	unnamed.Name = resume
	for _, vm := range []store.GafferPipelineVM{unnamed, at("running"), at("done", "running")} {
		progress(vm)
		if f.hold != nil {
			select {
			case <-f.hold:
			case <-ctx.Done():
				return vm, ctx.Err()
			}
		}
	}
	if refuse != "" {
		return at("done", "failed"), errors.New(refuse)
	}
	vm := at("done", "done", "done", "running")
	vm.AgentID, vm.ProjectID, vm.Dir = "agent-"+name, "project-"+name, "/work/"+name
	if f.on.ID != "" {
		vm.AgentID, vm.ProjectID, vm.Dir = f.on.Host, f.on.ID, f.on.Dir
	}
	return vm, nil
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

// stepsOf is the states of the steps on a pipeline's record.
func stepsOf(p store.GafferOutcomeSession) string {
	var states []string
	if p.VM != nil {
		for _, step := range p.VM.Steps {
			states = append(states, step.State)
		}
	}
	return strings.Join(states, " ")
}

func isNamed(p store.GafferOutcomeSession) bool { return p.VM != nil && p.VM.Name == "vm-1" }

func TestAPipelinesRecordKeepsTheStepsOfItsVM(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
	created := eachInVM(t, r, vms)
	if p := r.at(t, created.ID, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) == "running waiting waiting waiting" }); p.VM.Name != "" || p.VM.State != "preparing" {
		t.Fatalf("as it began: %+v", p.VM)
	}
	vms.hold <- struct{}{}
	first := r.at(t, created.ID, 0, isNamed)
	before := mustOutcome(t, r, created.ID).Revision
	vms.hold <- struct{}{}
	second := r.at(t, created.ID, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) == "done running waiting waiting" })
	for _, p := range []store.GafferOutcomeSession{first, second} {
		if p.VM.Name != "vm-1" || p.VM.State != "preparing" || p.VM.Repo != "acme/billing" || p.VM.Host != r.project.Host {
			t.Fatalf("while it is made: %+v", p.VM)
		}
	}
	if after := mustOutcome(t, r, created.ID).Revision; after != before {
		t.Fatalf("a step moved the revision from %d to %d", before, after)
	}
	close(vms.hold)
	for _, p := range r.settle(t, created.ID).Sessions {
		if p.SessionID == "" || p.VM.State != "ready" || p.VM.Repo != "acme/billing" || stepsOf(p) != "done done done done" {
			t.Fatalf("its session %q is there: %+v", p.SessionID, p.VM)
		}
	}
}

// The name is what finds the VM again, so it is recorded when the outcome was stopped before it was known.
func TestAVMIsNamedOnTheRecordAfterAStop(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
	created := eachInVM(t, r, vms)
	r.at(t, created.ID, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
	if _, err := r.s.StopOutcome(r.p.UserID, created.ID, mustOutcome(t, r, created.ID).Revision); err != nil {
		t.Fatal(err)
	}
	vms.hold <- struct{}{}
	if p := r.at(t, created.ID, 0, isNamed); stepsOf(p) != "stopped waiting waiting waiting" {
		t.Fatalf("after a stop: %+v", p.VM)
	}
}

// Stop and Try again are pressed during one Make: what it tells next brings the steps back.
func TestAVMThatIsStillMadeShowsItsStepsAgainAfterAnotherTry(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
	created := eachInVM(t, r, vms)
	vms.hold <- struct{}{}
	r.at(t, created.ID, 0, isNamed)
	if _, err := r.s.StopOutcome(r.p.UserID, created.ID, mustOutcome(t, r, created.ID).Revision); err != nil {
		t.Fatal(err)
	}
	r.retry(t, created.ID)
	if p := mustOutcome(t, r, created.ID).Sessions[0]; p.VM.State != "waiting" || p.VM.Name != "vm-1" || stepsOf(p) != "" {
		t.Fatalf("as it is tried again: %+v", p.VM)
	}
	vms.hold <- struct{}{}
	p := r.at(t, created.ID, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) == "done running waiting waiting" })
	if p.VM.State != "preparing" || p.VM.Name != "vm-1" {
		t.Fatalf("at the next step: %+v", p.VM)
	}
}

const (
	vmTurn      = "Waiting for its turn to make a microVM."
	machineTurn = "Waiting its turn."
	vmPlace     = "Waiting for a microVM place: this machine holds no more. This starts when one is free."
)

// atRest waits until the controller carries the outcome on no more.
func (r *outcomeRig) atRest(t *testing.T, id string) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, running := r.s.outcomeRuns.Load(id); !running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the controller never let go of the outcome")
		}
	}
}

// stop stops the outcome as read. A supervisor at work may write it in between, and then it is read again, as the page does.
func (r *outcomeRig) stop(t *testing.T, id string) {
	t.Helper()
	for {
		_, err := r.s.StopOutcome(r.p.UserID, id, mustOutcome(t, r, id).Revision)
		if err == nil {
			return
		}
		if !errors.Is(err, store.ErrGafferOutcomeBusy) {
			t.Fatal(err)
		}
	}
}

// neverStarted checks that the outcome reads as stopped, and its first pipeline as not started.
func (r *outcomeRig) neverStarted(t *testing.T, id string) {
	t.Helper()
	view, err := r.s.Outcome(r.p.UserID, id)
	if err != nil {
		t.Fatal(err)
	}
	if p := view.Sessions[0]; view.State != "stopped" || p.State != "cancelled" || p.Note != "Not started: this outcome was stopped first." {
		t.Fatalf("a stopped outcome (%s) shows its pipeline as %s %q", view.State, p.State, p.Note)
	}
}

func TestAPipelineSaysItWaitsForItsTurnToMakeAMicroVM(t *testing.T) {
	r := outcomeFixture(t)
	github, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	vms := &vmsFake{known: true, free: 5, on: github, hold: make(chan struct{})}
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	// The plan is found to run in microVMs only once its pieces are there.
	in := r.in
	in.ProjectID, in.VMIfRoom = github.ID, true
	one, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.at(t, one.ID, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
	if _, err = r.s.AddPipelines(r.p.UserID, one.ID, AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export history", Prompt: "Add an export history page. Do not merge."}}}); err != nil {
		t.Fatal(err)
	}
	// This one was planned without the sentence, so it is the controller that says it.
	two := eachInVM(t, r, vms)
	r.at(t, two.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State == "waiting" && p.Note == vmTurn })
	for _, p := range mustOutcome(t, r, one.ID).Sessions[1:] {
		if p.State != "waiting" || p.Note != vmTurn {
			t.Fatalf("%s while another microVM is made: %s %q", p.Title, p.State, p.Note)
		}
	}
	close(vms.hold)
	for _, id := range []string{one.ID, two.ID} {
		for _, p := range r.settle(t, id).Sessions {
			if p.VM == nil || p.VM.State != "ready" || p.SessionID == "" {
				t.Fatalf("%s got no microVM: %q %+v", p.Title, p.Note, p.VM)
			}
		}
	}
	if vms.made != 5 {
		t.Fatalf("made %d VMs for 5 pipelines", vms.made)
	}
	onMachine, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range onMachine.Sessions {
		if p.Note != machineTurn {
			t.Fatalf("on the machine: %q", p.Note)
		}
	}
}

// inHand is an outcome in microVMs that nobody but the test carries on.
func (r *outcomeRig) inHand(t *testing.T, vms *vmsFake) store.GafferOutcome {
	t.Helper()
	r.s.goalCancel = func() {} // counts as ready, with no supervisor
	r.s.SetPipelineVMs(vms)
	planned, err := r.s.DryRunOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	planned.EachInVM = true
	created, err := r.st.CreateGafferOutcomeFor(r.p.UserID, planned)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func (r *outcomeRig) change(t *testing.T, id string, change func(*store.GafferOutcome)) store.GafferOutcome {
	t.Helper()
	o, err := r.s.outcomeStep(r.p.UserID, id, func(o *store.GafferOutcome) bool { change(o); return true })
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// waitsToMake waits until a pipeline is at the lock that has one microVM made at a time.
// It must be parked there: prepareVM takes another lock on its way, before it has written anything.
func waitsToMake(t *testing.T) {
	t.Helper()
	atLock, stacks := regexp.MustCompile(`\[sync\.Mutex\.Lock.*\n(?:.+\n)*?sync\.\(\*Mutex\)\.Lock\(.*\n.*\n.*\.prepareVM\(`), make([]byte, 1<<20)
	for deadline := time.Now().Add(15 * time.Second); !atLock.Match(stacks[:runtime.Stack(stacks, true)]); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no pipeline waits to make its microVM")
		}
	}
}

func TestWaitingForItsTurnIsWrittenOnlyWhereItIsNews(t *testing.T) {
	r := outcomeFixture(t)
	id := r.inHand(t, &vmsFake{known: true, free: 5}).ID
	left := store.GafferPipelineVM{Host: r.project.Host, Name: "vm-before", State: "preparing", Steps: []store.StartStep{{Name: "machine", State: "running", Began: 1}}}
	failed := store.GafferPipelineVM{Host: r.project.Host, Name: "vm-before", State: "failed", Note: "GitHub said no."}
	for _, c := range []struct {
		name, note       string
		vm               store.GafferPipelineVM
		stopped          bool
		wantNote, wantVM string
	}{
		{"left by a restart", "Making this pipeline's microVM…", left, false, vmTurn, "vm-before waiting "},
		{"tried again", "Trying again…", failed, false, vmTurn, "vm-before failed "},
		{"left by a restart, after another try", vmTurn, left, false, vmTurn, "vm-before waiting "},
		{"said already", vmTurn, failed, false, vmTurn, "vm-before failed "},
		{"waits for a place", vmPlace, failed, false, vmPlace, "vm-before failed "},
		{"stopped", "Making this pipeline's microVM…", left, true, "Making this pipeline's microVM…", "vm-before preparing stopped"},
	} {
		read := r.change(t, id, func(o *store.GafferOutcome) {
			vm := c.vm
			o.State, o.Sessions[0].State, o.Sessions[0].Note, o.Sessions[0].VM = "starting", "waiting", c.note, &vm
		})
		if c.stopped {
			r.stop(t, id)
		}
		says := func(p store.GafferOutcomeSession) string { return p.VM.Name + " " + p.VM.State + " " + stepsOf(p) }
		before := mustOutcome(t, r, id)
		done := make(chan struct{})
		r.s.vmMake.Lock()
		go func() {
			defer close(done)
			r.s.prepareVM(t.Context(), read, read.Sessions[0])
		}()
		waitsToMake(t)
		got := mustOutcome(t, r, id)
		r.s.vmMake.Unlock()
		<-done
		p := got.Sessions[0]
		if p.Note != c.wantNote || says(p) != c.wantVM {
			t.Errorf("%s: %q, %q", c.name, p.Note, says(p))
		}
		if written := got.Revision != before.Revision; written != (c.note != c.wantNote || says(before.Sessions[0]) != c.wantVM) {
			t.Errorf("%s: written %v", c.name, written)
		}
	}
}

// The VM of a start that a restart cut off had no name yet, and there is no place to make another.
func TestNoStepIsAtWorkWhileAPipelineWaitsForAPlace(t *testing.T) {
	r := outcomeFixture(t)
	id := r.inHand(t, &vmsFake{known: true}).ID
	for _, stopped := range []bool{false, true} {
		read := r.change(t, id, func(o *store.GafferOutcome) {
			o.Sessions[0].Note = "Making this pipeline's microVM…"
			o.Sessions[0].VM = &store.GafferPipelineVM{Host: r.project.Host, State: "preparing", Steps: []store.StartStep{{Name: "machine", State: "running", Began: 1}}}
		})
		if stopped {
			r.stop(t, id)
		}
		before := mustOutcome(t, r, id)
		r.s.prepareVM(t.Context(), read, read.Sessions[0])
		after := mustOutcome(t, r, id)
		p := after.Sessions[0]
		if stopped && after.Revision != before.Revision {
			t.Fatalf("written after the stop: %q %+v", p.Note, p.VM)
		}
		if !stopped && (p.Note != vmPlace || p.VM.State != "waiting" || stepsOf(p) != "") {
			t.Fatalf("while it waits for a place: %q %+v", p.Note, p.VM)
		}
	}
}

// Held up once its microVM is made, by a paused queue or for want of a goal to follow it, a pipeline says why and has no
// step at work. Its agent starts when it can.
func TestNoStepIsAtWorkWhileAPipelineWithItsMicroVMIsHeldUp(t *testing.T) {
	for _, c := range []struct{ name, note string }{{"paused", "Paused:"}, {"no room", "Waiting for room"}} {
		t.Run(c.name, func(t *testing.T) {
			r := outcomeFixture(t)
			r.s.StartGoalSupervisor()
			var goal string
			if c.name == "no room" {
				goal = r.follow(t, store.MaxActiveGafferGoals)[0]
				r.control(t, goal, "pause")
			}
			hold := func(held bool) {
				t.Helper()
				if goal != "" {
					r.control(t, goal, map[bool]string{true: "resume", false: "pause"}[held])
				} else if err := r.s.PauseQueue(r.p.UserID, held); err != nil {
					t.Fatal(err)
				}
			}
			r.in.Sessions = r.in.Sessions[:1]
			vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
			id, asked := eachInVM(t, r, vms).ID, len(r.starter.asked())
			r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
			hold(true)
			close(vms.hold)
			p := r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, c.note) })
			if p.State != "waiting" || p.VM.State != "ready" || stepsOf(p) != "done done done waiting" || len(r.starter.asked()) != asked {
				t.Fatalf("held up: %s, %q, %+v", p.State, p.Note, p.VM)
			}
			hold(false)
			if p = r.at(t, id, 0, isFollowed); stepsOf(p) != "done done done done" || p.VM.Steps[3].Began == 0 || vms.made != 1 {
				t.Fatalf("started: %+v, made %d", p.VM, vms.made)
			}
		})
	}
}

// The worker of a first stage that is replaced, as after a usage limit, starts from "starting". With no room to follow the
// new one the pipeline waits, and no later write of its outcome sets its agent's step to work.
func TestAReplacedFirstWorkerWithNoRoomHasNoStepAtWork(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.follow(t, store.MaxActiveGafferGoals-1)
	r.in.Sessions = r.in.Sessions[:1]
	id := eachInVM(t, r, &vmsFake{known: true, free: 5, on: r.project}).ID
	p := r.at(t, id, 0, isFollowed)
	r.atRest(t, id)
	r.needsThePerson(t, p.ConversationID)
	r.follow(t, 1) // takes the room that its goal gave up
	r.change(t, id, func(o *store.GafferOutcome) {
		row := &o.Sessions[0]
		row.Retire(row.ConversationID)
		row.ConversationID, row.SessionID, row.State, row.RequestID, o.State = "", "", "starting", strings.Repeat("7", 32), "starting"
	})
	r.s.wakeOutcomes()
	r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Waiting for room") })
	if p = r.change(t, id, func(*store.GafferOutcome) {}).Sessions[0]; p.State != "waiting" || stepsOf(p) != "done done done waiting" {
		t.Fatalf("held up: %s, %q, %+v", p.State, p.Note, p.VM)
	}
}

// In line again, after another pipeline or on another try: for a microVM only where it has none yet.
func TestAPipelineInLineAgainSaysWhichTurnIsNext(t *testing.T) {
	r := outcomeFixture(t)
	id := r.inHand(t, &vmsFake{known: true, free: 5}).ID
	for _, c := range []struct {
		inVM        bool
		vm          *store.GafferPipelineVM
		want, again string
	}{
		{true, nil, vmTurn, vmTurn},
		{true, &store.GafferPipelineVM{Name: "vm-1", State: "failed"}, vmTurn, vmTurn},
		{true, &store.GafferPipelineVM{Name: "vm-1", State: "ready"}, machineTurn, "Trying again…"},
		{false, nil, machineTurn, "Trying again…"},
	} {
		waits := func(first string) store.GafferOutcome {
			return r.change(t, id, func(o *store.GafferOutcome) {
				o.EachInVM, o.Sessions[0].State = c.inVM, first
				row := &o.Sessions[1]
				row.After, row.Place, row.Note, row.VM = "a", "after", "Waiting for “Export API” to be done.", c.vm
			})
		}
		o := waits("done")
		if wait, proceed := r.s.waitsForAnother(t.Context(), o, o.Sessions[1]); !wait || !proceed {
			t.Fatalf("it is not in line: %v %v", wait, proceed)
		}
		if got := mustOutcome(t, r, id).Sessions[1].Note; got != c.want {
			t.Errorf("the other is done, in a microVM %v %+v: %q", c.inVM, c.vm, got)
		}
		o, err := r.s.QueuePipeline(r.p.UserID, id, "b", waits("ready_to_merge").Revision, "start")
		if err != nil {
			t.Fatal(err)
		}
		if got := o.Sessions[1].Note; got != c.want {
			t.Errorf("started without the other, in a microVM %v %+v: %q", c.inVM, c.vm, got)
		}
		o = r.change(t, id, func(o *store.GafferOutcome) { o.Sessions[1].State = "cancelled" })
		if o, err = r.s.RetryPipeline(r.p.UserID, id, "b", o.Revision); err != nil {
			t.Fatal(err)
		}
		if got := o.Sessions[1].Note; got != c.again {
			t.Errorf("tried again, in a microVM %v %+v: %q", c.inVM, c.vm, got)
		}
	}
}

// What the making came to stays on the record after a stop, for the next try and for the clean-up of VMs that nothing uses.
func TestStoppingWhileAMicroVMIsMadeStartsNothing(t *testing.T) {
	// stopped is an outcome that was stopped while its first microVM, not named yet, was made.
	stopped := func(t *testing.T, refuse string) (*outcomeRig, *vmsFake, string) {
		r := outcomeFixture(t)
		inVM, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/in-vm", Name: "in-vm", IsRepo: true})
		if err != nil {
			t.Fatal(err)
		}
		vms := &vmsFake{known: true, free: 5, on: inVM, hold: make(chan struct{}), refuse: refuse}
		id := eachInVM(t, r, vms).ID
		r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
		r.stop(t, id)
		return r, vms, id
	}
	isReady := func(p store.GafferOutcomeSession, name, project string) bool {
		return p.VM != nil && p.VM.State == "ready" && p.VM.Name == name && p.VM.ProjectID == project
	}
	t.Run("tried again later", func(t *testing.T) {
		r, vms, id := stopped(t, "")
		close(vms.hold)
		r.atRest(t, id)
		if asked := r.starter.asked(); len(asked) != 0 {
			t.Fatalf("started after the stop: %+v", asked)
		}
		r.neverStarted(t, id)
		if p := mustOutcome(t, r, id).Sessions[0]; !isReady(p, "vm-1", vms.on.ID) || stepsOf(p) != "done done done stopped" {
			t.Fatalf("its microVM is not on the record: %+v", p.VM)
		}
		r.retry(t, id)
		o := r.settle(t, id)
		if asked := r.starter.asked(); vms.made != 1 || len(asked) != 1 || asked[0].Dir != vms.on.Dir || !isFollowed(o.Sessions[0]) {
			t.Fatalf("tried again: made %q, launches %+v, %+v", vms.resume, asked, o.Sessions[0])
		}
	})
	t.Run("tried again after it failed, with no place free", func(t *testing.T) {
		r, vms, id := stopped(t, "GitHub said no.")
		vms.mu.Lock()
		vms.free = 0
		vms.mu.Unlock()
		close(vms.hold)
		r.atRest(t, id)
		r.neverStarted(t, id)
		if p := mustOutcome(t, r, id).Sessions[0]; p.VM.State != "failed" || p.VM.Note != "GitHub said no." || !isNamed(p) || stepsOf(p) != "done failed waiting waiting" {
			t.Fatalf("what became of its microVM: %+v", p.VM)
		}
		r.retry(t, id)
		r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return p.Note == vmPlace })
		vms.mu.Lock()
		made := vms.made
		vms.free, vms.refuse = 5, ""
		vms.mu.Unlock()
		if made != 1 {
			t.Fatalf("made %d with no place free", made)
		}
		o := r.settle(t, id)
		if asked := r.starter.asked(); !slices.Equal(vms.resume, []string{"", "vm-1"}) || len(asked) != 1 || !isFollowed(o.Sessions[0]) {
			t.Fatalf("tried again: made %q, %d launches, %+v", vms.resume, len(asked), o.Sessions[0])
		}
	})
	t.Run("tried again while it is made", func(t *testing.T) {
		r, vms, id := stopped(t, "")
		r.retry(t, id)
		close(vms.hold)
		o := r.settle(t, id)
		if asked := r.starter.asked(); vms.made != 1 || len(asked) != 1 || !isFollowed(o.Sessions[0]) || o.Sessions[1].State != "cancelled" {
			t.Fatalf("made %d, %d launches, %+v", vms.made, len(asked), o.Sessions)
		}
	})
	t.Run("another tried again while it is made", func(t *testing.T) {
		r, vms, id := stopped(t, "")
		o, err := r.s.RetryPipeline(r.p.UserID, id, "b", mustOutcome(t, r, id).Revision)
		if err != nil {
			t.Fatal(err)
		}
		if b := o.Sessions[1]; b.State != "waiting" || b.Note != vmTurn {
			t.Fatalf("while the other's microVM is made: %s %q", b.State, b.Note)
		}
		untouched := func(when string, p store.GafferOutcomeSession) {
			t.Helper()
			if p.State != "cancelled" || p.Note != "Not started: this outcome was stopped first." {
				t.Fatalf("%s, the one that stays stopped: %s %q", when, p.State, p.Note)
			}
		}
		// Its name is on the record before its microVM is there.
		vms.hold <- struct{}{}
		untouched("named", r.at(t, id, 0, isNamed))
		close(vms.hold)
		o = r.settle(t, id)
		untouched("in the end", o.Sessions[0])
		if a, b := o.Sessions[0], o.Sessions[1]; !slices.Equal(vms.resume, []string{"", ""}) || !isReady(a, "vm-1", vms.on.ID) || stepsOf(a) != "done done done stopped" || !isFollowed(b) || !isReady(b, "vm-2", vms.on.ID) {
			t.Fatalf("made %q, %+v and %+v", vms.resume, a.VM, b.VM)
		}
		if asked := r.starter.asked(); len(asked) != 1 || asked[0].Title != o.Sessions[1].Title {
			t.Fatalf("launches: %+v", asked)
		}
		// It comes back with its microVM: only its agent is still to start.
		hold := make(chan struct{})
		r.starter.mu.Lock()
		r.starter.hold = hold
		r.starter.mu.Unlock()
		if o, err = r.s.RetryPipeline(r.p.UserID, id, "a", o.Revision); err != nil {
			t.Fatal(err)
		}
		if a := o.Sessions[0]; a.State != "waiting" || stepsOf(a) != "done done done waiting" {
			t.Fatalf("as it is tried again: %s %+v", a.State, a.VM)
		}
		r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) == "done done done running" })
		close(hold)
		if a := r.settle(t, id).Sessions[0]; vms.made != 2 || len(r.starter.asked()) != 2 || !isFollowed(a) || stepsOf(a) != "done done done done" {
			t.Fatalf("tried again: made %d, %d launches, %+v", vms.made, len(r.starter.asked()), a)
		}
	})
}

// A microVM that went from its host since is not gone back to, but one that something may have begun in stays on the record.
func TestTryAgainGoesBackOnlyToAMicroVMThatIsThere(t *testing.T) {
	r := outcomeFixture(t)
	id := r.inHand(t, &vmsFake{}).ID
	for _, c := range []struct {
		name, project, unsure, dir string
		kept                       bool
	}{
		{"it is there", r.project.ID, "", "", true},
		{"it went", "gone", "", "", false},
		{"it went with a launch that was not answered", "gone", strings.Repeat("c", 32), "", true},
		{"it went with a session's work", "gone", "", "/work/vm-1", true},
	} {
		o := r.change(t, id, func(o *store.GafferOutcome) {
			row := &o.Sessions[0]
			row.State, row.UnsureRequest, row.WorkDir = "failed", c.unsure, c.dir
			row.VM = &store.GafferPipelineVM{Name: "vm-1", AgentID: "vm-agent", ProjectID: c.project, State: "ready"}
		})
		o, err := r.s.RetryPipeline(r.p.UserID, id, "a", o.Revision)
		if err != nil {
			t.Fatal(err)
		}
		note := map[bool]string{true: "Trying again…", false: vmTurn}[c.kept]
		if p := o.Sessions[0]; (p.VM != nil) != c.kept || p.State != "waiting" || p.Note != note {
			t.Errorf("%s: %s %q %+v", c.name, p.State, p.Note, p.VM)
		}
	}
}

// A launch that was sent and not answered may have started its session, so a stop does not call it "Not started".
func TestALaunchThatWasSentIsTakenUpAfterAStop(t *testing.T) {
	r := outcomeFixture(t)
	id := r.inHand(t, &vmsFake{}).ID
	r.change(t, id, func(o *store.GafferOutcome) { o.EachInVM = false })
	r.starter.unanswered = "Export API"
	o := mustOutcome(t, r, id)
	r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
	if p := mustOutcome(t, r, id).Sessions[0]; !Uncertain(p) || r.starter.sessions() != 0 {
		t.Fatalf("the launch was answered: %+v", p)
	}
	r.change(t, id, func(o *store.GafferOutcome) { o.State = "settled" })
	r.retry(t, id)
	// The stop comes after the controller read the outcome, and before it asks again.
	read := mustOutcome(t, r, id)
	r.stop(t, id)
	view, err := r.s.Outcome(r.p.UserID, id)
	if err != nil {
		t.Fatal(err)
	}
	if p := view.Sessions[0]; p.State != "cancelled" || p.Note != "Stopped, but its machine was already asked to start this session, so it may still start." {
		t.Fatalf("until its machine answers: %s %q", p.State, p.Note)
	}
	r.s.runOutcomeSession(t.Context(), read, read.Sessions[0])
	if view, err = r.s.Outcome(r.p.UserID, id); err != nil {
		t.Fatal(err)
	}
	if p := view.Sessions[0]; view.State != "stopped" || !isFollowed(p) || r.starter.sessions() != 1 {
		t.Fatalf("%d sessions, and its pipeline is %s %q", r.starter.sessions(), p.State, p.Note)
	}
}

// The machine refuses a launch after a stop, and after a press on another pipeline put the stop's words on the record.
func TestALaunchRefusedAfterAStopSaysThatItDidNotStart(t *testing.T) {
	for _, askedAgain := range []bool{false, true} {
		t.Run(map[bool]string{false: "asked for", true: "asked for again"}[askedAgain], func(t *testing.T) {
			r := outcomeFixture(t)
			id := r.inHand(t, &vmsFake{}).ID
			r.change(t, id, func(o *store.GafferOutcome) { o.EachInVM = false })
			if askedAgain {
				r.starter.unanswered = "Export API"
				o := mustOutcome(t, r, id)
				r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
				r.change(t, id, func(o *store.GafferOutcome) { o.State = "settled" })
				r.retry(t, id)
			}
			entered, release := make(chan struct{}), make(chan struct{})
			r.starter.refusal = func(_ int, in OutcomeLaunch) error {
				close(entered)
				<-release
				if err := r.st.FailTerminalCreateFor(r.p.UserID, in.AgentID, in.RequestID, r.starter.gen, terminalproto.Capacity); askedAgain && err != nil {
					t.Error(err)
				}
				return errors.New("That machine could not start the session.")
			}
			o, ran := mustOutcome(t, r, id), make(chan struct{})
			go func() { r.s.runOutcomeSession(t.Context(), o, o.Sessions[0]); close(ran) }()
			<-entered
			r.stop(t, id)
			after, err := r.s.RetryPipeline(r.p.UserID, id, "b", mustOutcome(t, r, id).Revision)
			if err != nil {
				t.Fatal(err)
			}
			if p := after.Sessions[0]; p.State != "cancelled" || p.UnsureRequest == "" || !strings.HasSuffix(p.Note, "it may still start.") {
				t.Fatalf("until its machine answers: %s %q", p.State, p.Note)
			}
			close(release)
			<-ran
			if p := mustOutcome(t, r, id).Sessions[0]; p.State != "cancelled" || p.UnsureRequest != "" || p.Note != "Not started: this outcome was stopped first." {
				t.Fatalf("once it was refused: %s %q, unanswered %q", p.State, p.Note, p.UnsureRequest)
			}
		})
	}
}

// An error that the machine did not give, such as a folder it reports that does not match, says nothing about the session.
func TestALaunchThatFailedAfterAStopMayStillHaveStarted(t *testing.T) {
	for _, record := range []string{"succeeded", "pending"} {
		t.Run(record, func(t *testing.T) {
			r := outcomeFixture(t)
			id := r.inHand(t, &vmsFake{}).ID
			r.change(t, id, func(o *store.GafferOutcome) { o.EachInVM = false })
			entered, release := make(chan struct{}), make(chan struct{})
			var request string
			r.starter.refusal = func(_ int, in OutcomeLaunch) error {
				request = in.RequestID
				row, _, err := r.st.ReserveTerminalCreateFor(r.p.UserID, in.AgentID, request, r.starter.gen, terminalproto.Create{Title: in.Title, Tool: in.Tool, Structured: true, Dir: in.Dir, Prompt: in.Prompt, Cols: 100, Rows: 30})
				if err == nil && record == "succeeded" {
					err = r.st.ObserveTerminalStateFor(r.p.UserID, in.AgentID, row.ID, r.starter.gen, terminalproto.Running, nil)
				}
				if op, opErr := r.st.TerminalOperationFor(r.p.UserID, in.AgentID, "create", request); err != nil || opErr != nil || op.State != record {
					t.Errorf("the launch's record: %+v %v %v", op, err, opErr)
				}
				close(entered)
				<-release
				return errors.New("That machine's answer did not match the request. Check again.")
			}
			o, ran := mustOutcome(t, r, id), make(chan struct{})
			go func() { r.s.runOutcomeSession(t.Context(), o, o.Sessions[0]); close(ran) }()
			<-entered
			r.stop(t, id)
			if _, err := r.s.RetryPipeline(r.p.UserID, id, "b", mustOutcome(t, r, id).Revision); err != nil {
				t.Fatal(err)
			}
			close(release)
			<-ran
			if p := mustOutcome(t, r, id).Sessions[0]; p.State != "cancelled" || p.UnsureRequest != request || !strings.HasSuffix(p.Note, "it may still start.") {
				t.Fatalf("%s %q, unanswered %q", p.State, p.Note, p.UnsureRequest)
			}
		})
	}
}

func TestAStopJustBeforeTheLaunchStartsNothing(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
	id := eachInVM(t, r, vms).ID
	r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
	// The microVM is there, and the pipeline is kept from its place, which it takes just before its launch.
	r.s.placeMu.Lock()
	letGo := sync.OnceFunc(r.s.placeMu.Unlock)
	defer letGo()
	close(vms.hold)
	r.at(t, id, 0, func(p store.GafferOutcomeSession) bool { return p.VM.State == "ready" })
	r.stop(t, id)
	letGo()
	r.atRest(t, id)
	if asked := r.starter.asked(); len(asked) != 0 {
		t.Fatalf("started after the stop: %+v", asked)
	}
	r.neverStarted(t, id)
	if p := mustOutcome(t, r, id).Sessions[0]; p.UnsureRequest != "" {
		t.Fatalf("a launch that was never sent is on the record: %+v", p)
	}
	r.retry(t, id)
	if o := r.settle(t, id); vms.made != 1 || len(r.starter.asked()) != 1 || !isFollowed(o.Sessions[0]) {
		t.Fatalf("tried again: made %d, %d launches, %+v", vms.made, len(r.starter.asked()), o.Sessions[0])
	}
}

func TestAStoppedOutcomeMakesNoMicroVMWhenItsTurnComes(t *testing.T) {
	r := outcomeFixture(t)
	r.in.Sessions = r.in.Sessions[:1]
	vms := &vmsFake{known: true, free: 5, on: r.project, hold: make(chan struct{})}
	one := eachInVM(t, r, vms).ID
	r.at(t, one, 0, func(p store.GafferOutcomeSession) bool { return stepsOf(p) != "" })
	two := eachInVM(t, r, vms).ID
	r.at(t, two, 0, func(p store.GafferOutcomeSession) bool { return p.Note == vmTurn })
	r.stop(t, two)
	close(vms.hold)
	r.settle(t, one)
	r.atRest(t, two)
	if asked := r.starter.asked(); vms.made != 1 || len(asked) != 1 {
		t.Fatalf("made %d VMs, %d launches", vms.made, len(asked))
	}
	r.neverStarted(t, two)
}

func TestAVMThatFailsKeepsItsStepUntilItIsTriedAgain(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5, on: r.project, refuse: "GitHub said no."}
	created := eachInVM(t, r, vms)
	p := r.settle(t, created.ID).Sessions[0]
	if p.State != "failed" || p.VM.State != "failed" || p.VM.Note != "GitHub said no." || p.VM.Name != "vm-1" || stepsOf(p) != "done failed waiting waiting" || p.VM.Steps[1].Ended == 0 {
		t.Fatalf("%s: %+v", p.State, p.VM)
	}
	// The VM went with its failure, so another needs a place as the first did.
	vms.mu.Lock()
	vms.free, vms.refuse = 0, ""
	vms.mu.Unlock()
	r.retry(t, created.ID)
	p = r.at(t, created.ID, 0, func(p store.GafferOutcomeSession) bool {
		return strings.Contains(p.Note, "Waiting for a microVM place")
	})
	if stepsOf(p) != "" {
		t.Fatalf("the steps of the try before are still there: %+v", p.VM)
	}
	vms.mu.Lock()
	vms.free = 5
	vms.mu.Unlock()
	if p = r.settle(t, created.ID).Sessions[0]; p.VM.State != "ready" || stepsOf(p) != "done done done done" {
		t.Fatalf("tried again: %+v", p.VM)
	}
	if last := vms.resume[len(vms.resume)-1]; vms.made != 3 || last != "vm-1" {
		t.Fatalf("asked %d times, the last to take up %q", vms.made, last)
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

func TestAPipelineOfAnAccountMadeAViewerMakesNoVM(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5}
	// Nothing runs while it is fenced, so the account is a viewer before the pipelines begin.
	if _, err := r.st.SetFence(""); err != nil {
		t.Fatal(err)
	}
	created := eachInVM(t, r, vms)
	if err := r.st.UpdateUserRole(r.p.UserID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.LiftFence(); err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	o := created
	for end := time.Now().Add(15 * time.Second); o.State == "starting" && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		var err error
		if o, err = r.st.GafferOutcomeFor(r.p.UserID, created.ID); err != nil {
			t.Fatal(err)
		}
	}
	if vms.made != 0 || len(r.starter.asked()) != 0 {
		t.Errorf("made %d VMs and started %d sessions", vms.made, len(r.starter.asked()))
	}
	for _, item := range o.Sessions {
		if item.State != "failed" || item.SessionID != "" {
			t.Errorf("%s is %s", item.Key, item.State)
		}
	}
}

// A project that keeps agents to microVMs has every outcome work in them, whoever asked and however, and saves none
// that cannot. An outcome that already works on the machine takes no more pipelines there.
func TestAProjectThatRequiresAMicroVMNeverPlansWorkOnTheMachine(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 2}
	r.s.SetPipelineVMs(vms)
	r.s.StartGoalSupervisor()
	hub, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.ProjectID = hub.ID
	onMachine, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil || onMachine.EachInVM {
		t.Fatal(onMachine.EachInVM, err)
	}
	hub.Isolation = store.IsolationVM
	if _, err := r.st.UpdateFolderProjectFor(r.p.UserID, hub, hub.Version); err != nil {
		t.Fatal(err)
	}
	if planned, err := r.s.DryRunOutcome(r.p.UserID, in); err != nil || !planned.EachInVM {
		t.Fatal(planned.EachInVM, err)
	}
	add := AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export history", Prompt: "Add an export history page. Do not merge."}}}
	if _, err := r.s.AddPipelines(r.p.UserID, onMachine.ID, add); err == nil || !strings.Contains(err.Error(), "hub only lets agents work in a microVM") {
		t.Fatal(err)
	}
	if o := mustOutcome(t, r, onMachine.ID); len(o.Sessions) != 2 {
		t.Fatalf("%d pipelines", len(o.Sessions))
	}
	vms.mu.Lock()
	vms.known = false // VMs are off there, or its reet is too old to say
	vms.mu.Unlock()
	if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil || !strings.Contains(err.Error(), "has not said that it can run any") {
		t.Fatal(err)
	}
	vms.mu.Lock()
	vms.free, vms.known = 1, true
	vms.mu.Unlock()
	for _, ifRoom := range []bool{false, true} {
		in.VMIfRoom = ifRoom
		if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil || !strings.Contains(err.Error(), "1 free microVM places") {
			t.Fatal(ifRoom, err)
		}
	}
	if rows, err := r.st.GafferOutcomesFor(r.p.UserID); err != nil || len(rows) != 1 {
		t.Fatal(len(rows), err)
	}
}
