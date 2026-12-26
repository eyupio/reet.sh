package api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// pipelineVMs makes the reet microVM a Factory pipeline works in, by the same
// clone into a new VM a person's own start uses.
type pipelineVMs struct{ s *server }

// Free is how many more VMs the host may run at once, by the limit it reported.
func (p pipelineVMs) Free(uid int64, host string) (int, bool) {
	caps, err := p.s.st.RemoteCapabilitiesFor(uid, host)
	if err != nil || caps.Capabilities.VMHost == nil {
		return 0, false
	}
	vms, err := p.s.st.VMsOf(uid, host)
	if err != nil {
		return 0, false
	}
	// A kept VM is shut down: it takes no place.
	vms = slices.DeleteFunc(vms, func(vm store.SyncAgent) bool { return vm.KeptAt != 0 })
	return max(0, caps.Capabilities.VMHost.MaxVMs-len(vms)), true
}

// SignIns is what the host says it hands each VM when it starts.
func (p pipelineVMs) SignIns(uid int64, host string) ([]string, bool) {
	caps, err := p.s.st.RemoteCapabilitiesFor(uid, host)
	if err != nil || caps.Capabilities.VMHost == nil {
		return nil, false
	}
	return caps.Capabilities.VMHost.SignIns, true
}

// Make takes up the VM named resume when it and its clone are still there, and
// otherwise makes one, removing what an earlier attempt left of it.
func (p pipelineVMs) Make(ctx context.Context, uid int64, host, projectID, resume string, progress func(store.GafferPipelineVM)) (store.GafferPipelineVM, error) {
	s := p.s
	began := s.clones.clock()
	vm := store.GafferPipelineVM{Host: host, Name: resume}
	// at is the VM with the steps that marks have brought it to.
	at := func(marks []stageMark, state string, ended time.Time) store.GafferPipelineVM {
		vm.Steps = startSteps(startShape{Code: true, Clone: true, Skills: true}, began, marks, state, ended)
		return vm
	}
	like, err := s.st.FolderProjectFor(uid, projectID)
	if err != nil {
		return at(nil, startFailed, s.clones.clock()), errors.New("Its project is gone.")
	}
	owner, repo, ok := terminalproto.ParseGitHubRepo(firstOf(like.Origin, like.Remote))
	if !ok {
		return at(nil, startFailed, s.clones.clock()), errors.New("A reet microVM needs a repository on GitHub.")
	}
	vm.Repo = owner + "/" + repo
	progress(at(nil, startStarting, time.Time{}))
	if resume != "" {
		if there, found := p.resumable(uid, host, resume); found {
			// Nobody measured its first steps here, so they have no times.
			now := s.clones.clock()
			began = time.Time{}
			there.Repo, there.Steps = vm.Repo, at([]stageMark{{"there", now}, {"cloned", now}, {"ready", now}}, startStarting, time.Time{}).Steps
			return there, nil
		}
		p.removeLeft(uid, host, resume)
	}
	job := cloneJob{uid: uid, agent: host, owner: owner, repo: repo, temporary: true, vm: true, host: host, like: like}
	id, _, fresh, err := s.clones.start(job)
	if err != nil || !fresh {
		return at(nil, startFailed, s.clones.clock()), errors.New("reet could not start the clone just now.")
	}
	go s.runClone(id, job)
	// The VM is named before it connects, so every step after the first can record it.
	reached := func(j cloneJob) {
		vm.Name = firstOf(j.vmName, vm.Name)
		progress(at(j.marks, startStarting, time.Time{}))
	}
	j, err := s.awaitClone(ctx, uid, id, reached)
	marks := j.marks
	if err == nil {
		j.marks = append(marks, j.doneMarks()...)
	}
	reached(j)
	if err != nil {
		// On ctx's end the clone runs on under the server; a restart finds it by its name.
		return at(marks, startFailed, j.ended), err
	}
	there, found := p.resumable(uid, host, j.vmName)
	if !found {
		// It is its code that is not there, whatever came after that.
		cloning := slices.IndexFunc(marks, func(m stageMark) bool { return m.Stage == stageClone })
		return at(marks[:cloning+1], startFailed, j.ended), errors.New("The microVM was made, but its project is gone.")
	}
	there.Repo, there.Steps = vm.Repo, vm.Steps
	return there, nil
}

// resumable is the VM called name on host with the clone of its project, when
// both are there.
func (p pipelineVMs) resumable(uid int64, host, name string) (store.GafferPipelineVM, bool) {
	vms, err := p.s.st.VMsOf(uid, host)
	if err != nil {
		return store.GafferPipelineVM{}, false
	}
	projects, err := p.s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return store.GafferPipelineVM{}, false
	}
	for _, vm := range vms {
		if recorded, _, _ := strings.Cut(vm.Host, "."); name == "" || recorded != name {
			continue
		}
		for _, project := range projects {
			if project.Host == vm.ID && project.Temporary {
				return store.GafferPipelineVM{Host: host, Name: name, AgentID: vm.ID, ProjectID: project.ID, Dir: project.Dir, State: "ready"}, true
			}
		}
	}
	return store.GafferPipelineVM{}, false
}

// removeLeft removes the VM called name when an attempt began it and did not
// finish. One that cannot be removed now is left, and named on Machines.
func (p pipelineVMs) removeLeft(uid int64, host, name string) {
	vms, err := p.s.st.VMsOf(uid, host)
	if err != nil {
		return
	}
	agents, err := p.s.st.SyncAgentsFor(uid)
	if err != nil {
		return
	}
	for _, vm := range vms {
		if recorded, _, _ := strings.Cut(vm.Host, "."); recorded != name {
			continue
		}
		for _, a := range agents {
			if a.ID == host {
				p.s.vmLeft(uid, vm.ID, name, a, "its start failed", nil)
			}
		}
	}
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
