package gaffer

import (
	"context"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// PipelineVMs makes the reet microVM an outcome's pipeline works in.
type PipelineVMs interface {
	// Make makes a VM for a pipeline of a project on a host. resume is the
	// name of one an earlier attempt began, which is taken up if it is still
	// there and replaced if it is not. recorded is told the name as soon as it
	// is known, so a restart finds it.
	Make(ctx context.Context, uid int64, host, projectID, resume string, recorded func(name string)) (store.GafferPipelineVM, error)
	// Free is how many more VMs the host can hold. known is false when the
	// host has not said.
	Free(uid int64, host string) (free int, known bool)
}

func (s *Service) SetPipelineVMs(v PipelineVMs) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vms = v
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
	set := func(state, note string, vm *store.GafferPipelineVM) (store.GafferOutcome, bool) {
		after, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item.Key, state, note, &wrote, func(row *store.GafferOutcomeSession) {
			if vm != nil {
				row.VM = vm
			}
		}))
		return after, err == nil && wrote
	}
	s.mu.Lock()
	vms := s.vms
	s.mu.Unlock()
	if vms == nil {
		set("failed", "Not started: this controller cannot make a microVM for the pipeline.", nil)
		return o, item, false, true
	}
	resume := ""
	if item.VM != nil {
		resume = item.VM.Name
	}
	// One VM is made at a time, so the places counted below are not claimed twice.
	s.vmMake.Lock()
	if free, known := vms.Free(uid, o.AgentID); known && free < 1 && resume == "" {
		s.vmMake.Unlock()
		note := "Waiting for a microVM place: this machine holds no more. This starts when one is free."
		if item.Note != note {
			if _, err := s.outcomeStep(uid, o.ID, setOutcomeSession(item.Key, item.State, note, &wrote, nil)); err != nil {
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
	preparing := store.GafferPipelineVM{Host: o.AgentID, Name: resume, State: "preparing"}
	if _, ok := set(item.State, "Making this pipeline's microVM…", &preparing); !ok {
		// Stopped by the person meanwhile, or the store failed.
		return o, item, false, !wrote
	}
	vm, err := vms.Make(ctx, uid, o.AgentID, o.ProjectID, resume, func(name string) {
		withName := preparing
		withName.Name = name
		var named bool
		s.outcomeStep(uid, o.ID, setOutcomeSession(item.Key, item.State, "Making this pipeline's microVM…", &named, func(row *store.GafferOutcomeSession) { row.VM = &withName }))
	})
	if err != nil {
		if ctx.Err() != nil {
			// The controller is stopping: it is picked up again by its name.
			return o, item, false, false
		}
		failed := preparing
		failed.State, failed.Note = "failed", err.Error()
		set("failed", "Not started: the pipeline's microVM could not be made. "+err.Error(), &failed)
		return o, item, false, true
	}
	vm.State = "ready"
	after, ok := set(item.State, "Starting the session…", &vm)
	if !ok {
		return o, item, false, !wrote
	}
	after, row := stored(after)
	return after, row, true, true
}
