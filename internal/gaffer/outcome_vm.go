package gaffer

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// PipelineVMs makes the reet microVM an outcome's pipeline works in.
type PipelineVMs interface {
	// Make makes a VM for a pipeline of a project on a host. resume is the
	// name of one an earlier attempt began, which is taken up if it is still
	// there and replaced if it is not. progress is told how far it is at every
	// change, with the VM's name as soon as that is known, so a restart finds
	// it. With an error, the VM it returns has the steps with the one that failed.
	Make(ctx context.Context, uid int64, host, projectID, resume string, progress func(store.GafferPipelineVM)) (store.GafferPipelineVM, error)
	// Free is how many more VMs the host can hold. known is false when the
	// host has not said.
	Free(uid int64, host string) (free int, known bool)
	// SignIns names what the host hands each VM when it starts (GH_TOKEN
	// among them); known is false when the host has not said.
	SignIns(uid int64, host string) (names []string, known bool)
}

func (s *Service) SetPipelineVMs(v PipelineVMs) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vms = v
}

// turnNote is what a pipeline says while it waits for its turn. inVM is whether that is its turn to make a microVM.
func turnNote(inVM bool) string {
	if inVM {
		return "Waiting for its turn to make a microVM."
	}
	return "Waiting its turn."
}

// needsVM reports whether the pipeline is to work in a microVM of its own and has none that is ready.
func needsVM(o store.GafferOutcome, item store.GafferOutcomeSession) bool {
	return o.EachInVM && (item.VM == nil || item.VM.State != "ready")
}

// prepareVM gives a pipeline of an each-in-a-VM outcome its VM before its first
// stage starts. ok is false when the pipeline is not ready to start: keep is
// then what runOutcomeSession answers (false leaves it for the next start).
// On ok the outcome and pipeline are the stored ones, with the VM in hand.
func (s *Service) prepareVM(ctx context.Context, o store.GafferOutcome, item store.GafferOutcomeSession) (store.GafferOutcome, store.GafferOutcomeSession, bool, bool) {
	uid, wrote := o.OwnerID, false
	if item.VM != nil && item.VM.State == "ready" {
		return o, item, true, true
	}
	// stored is the pipeline as the store holds it after a change.
	stored := func(after store.GafferOutcome) (store.GafferOutcome, store.GafferOutcomeSession) {
		for _, row := range after.Sessions {
			if row.Key == item.Key {
				return after, row
			}
		}
		return after, item
	}
	set := func(state, note string, vm *store.GafferPipelineVM) bool {
		_, err := s.outcomeStep(uid, o.ID, setUnlessStopped(item, state, note, &wrote, func(row *store.GafferOutcomeSession) {
			if vm != nil {
				row.VM = vm
			}
		}))
		return err == nil && wrote
	}
	// made keeps what Make came to on the pipeline's VM, also after a stop and for a cancelled pipeline: another try goes
	// on from it, and the clean-up sees whose it is. State and note are written as set does.
	made := func(state, note string, vm store.GafferPipelineVM) (store.GafferOutcome, error) {
		change := setUnlessStopped(item, state, note, &wrote, nil)
		return s.outcomeStep(uid, o.ID, func(o *store.GafferOutcome) bool {
			change(o)
			i := slices.IndexFunc(o.Sessions, func(row store.GafferOutcomeSession) bool { return row.Key == item.Key })
			if i >= 0 {
				o.Sessions[i].VM = &vm
			}
			return i >= 0
		})
	}
	s.mu.Lock()
	vms := s.vms
	s.mu.Unlock()
	if vms == nil {
		if set("failed", "Not started: this controller cannot make a microVM for the pipeline.", nil) {
			if after, err := s.store.GafferOutcomeFor(uid, o.ID); err == nil {
				s.auditPipeline(after, item.Key)
			}
		}
		return o, item, false, true
	}
	resume, placed := "", false
	var idle *store.GafferPipelineVM
	if item.VM != nil {
		// One that failed went with its failure, so another needs a place as the first did.
		resume, placed = item.VM.Name, item.VM.Name != "" && item.VM.State != "failed"
		if item.VM.State == "preparing" {
			// Left by a restart: nothing is at work on it while the pipeline waits.
			idle = &store.GafferPipelineVM{Host: o.AgentID, Name: resume, State: "waiting"}
		}
	}
	const noPlace = "Waiting for a microVM place: this machine holds no more. This starts when one is free."
	// One VM is made at a time, so the places counted below are not claimed twice.
	if !s.vmMake.TryLock() {
		if idle != nil || item.Note != turnNote(true) && item.Note != noPlace {
			set(item.State, turnNote(true), idle)
		}
		s.vmMake.Lock()
	}
	if free, known := vms.Free(uid, o.AgentID); known && free < 1 && !placed {
		s.vmMake.Unlock()
		// Its turn on the machine is given back: the pipeline that frees a VM may be waiting for one.
		if item.Note != noPlace || item.Place != "" || !item.NoRoom {
			if _, err := s.outcomeStep(uid, o.ID, setUnlessStopped(item, item.State, noPlace, &wrote, func(row *store.GafferOutcomeSession) {
				row.Place, row.NoRoom = "", true
				if idle != nil {
					row.VM = idle
				}
			})); err != nil {
				return o, item, false, false
			}
		}
		select {
		case <-ctx.Done():
			return o, item, false, false
		case <-time.After(outcomeFollowEvery):
		}
		return o, item, false, true
	}
	defer s.vmMake.Unlock()
	// Asked once there is room, so that a pipeline still waiting for it goes on waiting.
	if refused, proceed := s.startsOnYolo(o, item); refused {
		return o, item, false, proceed
	}
	preparing := store.GafferPipelineVM{Host: o.AgentID, Name: resume, State: "preparing"}
	if !set(item.State, "Making this pipeline's microVM…", &preparing) {
		// Stopped by the person meanwhile, or the store failed.
		return o, item, false, !wrote
	}
	recorded := resume
	vm, err := vms.Make(ctx, uid, o.AgentID, o.ProjectID, resume, func(vm store.GafferPipelineVM) {
		vm.State = "preparing"
		if vm.Name == "" || vm.Name == recorded {
			_ = s.store.SaveGafferVMStepsFor(uid, o.ID, item.Key, vm) // a step that is lost is told again with the next
			return
		}
		if _, err := made(item.State, "Making this pipeline's microVM…", vm); err == nil {
			recorded = vm.Name
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			// The controller is stopping: it is picked up again by its name.
			return o, item, false, false
		}
		vm.State, vm.Note = "failed", err.Error()
		if after, err := made("failed", "Not started: the pipeline's microVM could not be made. "+err.Error(), vm); err == nil && wrote {
			s.auditPipeline(after, item.Key)
		}
		return o, item, false, true
	}
	vm.State = "ready"
	after, err := made(item.State, "Starting the session…", vm)
	if err != nil || !wrote {
		return o, item, false, !wrote
	}
	after, row := stored(after)
	return after, row, true, true
}

// VMRoomWhy is why o's pipelines could not each run in a reet microVM now (vmRoom's sentence), "" when they could.
func (s *Service) VMRoomWhy(uid int64, o store.GafferOutcome) string {
	project, err := s.store.FolderProjectFor(uid, o.ProjectID)
	if err != nil {
		return ""
	}
	if err := s.vmRoom(uid, project, o.Sessions); err != nil {
		return err.Error()
	}
	return ""
}

// vmRoom refuses a plan that could not run each pipeline in a VM: the project
// has no repository on GitHub to clone, the host has fewer free places than
// the plan has pipelines, or a stage merges where no GH_TOKEN is handed in.
func (s *Service) vmRoom(uid int64, project store.FolderProject, sessions []store.GafferOutcomeSession) error {
	s.mu.Lock()
	vms := s.vms
	s.mu.Unlock()
	switch {
	case vms == nil:
		return invalid("eachInVm", "This controller cannot make microVMs.")
	case project.Origin == "" && project.Remote == "":
		return invalid("eachInVm", "A reet microVM needs a project with a repository on GitHub.")
	}
	free, known := vms.Free(uid, project.Host)
	switch {
	case !known && project.Isolation == store.IsolationVM:
		return invalid("eachInVm", project.Name+" only lets agents work in a microVM, and its machine has not said that it can run any. Turn VMs on there with reet agent vm on.")
	case known && free < len(sessions):
		return invalid("eachInVm", "The machine has "+strconv.Itoa(free)+" free microVM places and this plan has "+strconv.Itoa(len(sessions))+" pipelines. Remove some pipelines, or free a place on Machines.")
	}
	for _, piece := range sessions {
		for _, stage := range piece.Stages {
			if names, known := vms.SignIns(uid, project.Host); stage.Kind == "merge" && known && !slices.Contains(names, "GH_TOKEN") {
				return invalid("eachInVm", "A microVM merges with a GitHub sign-in, and the machine hands none to its VMs. Set one with reet agent vm signin set GH_TOKEN there, or have the stage stop before the merge.")
			}
		}
	}
	return nil
}
