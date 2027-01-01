package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmConnectWait is how long a new VM's agent is given to connect,
// vmSkillsWait how long its first skills report is waited for, and
// vmLookEvery how often the controller looks.
var (
	vmConnectWait = 2 * time.Minute
	vmLookEvery   = 500 * time.Millisecond
	vmSkillsWait  = 45 * time.Second
	// A host makes and ends one VM at a time: vmBusyWait is how long a start waits for its turn, asking again every
	// vmBusyEvery.
	vmBusyWait  = 3 * time.Minute
	vmBusyEvery = 5 * time.Second
)

// The steps of a clone into a new VM, as the job reports them.
const (
	stageVM      = "vm"
	stageConnect = "connect"
	stageClone   = "clone"
	stageSkills  = "skills"
)

func sentenceNoVMs(machine string) string {
	return machine + " cannot run a VM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one."
}

// newVMName is a name no VM on record under host has. The host refuses a
// name it already has anything under, so a clash it alone knows of fails the
// start and touches nothing.
func (s *server) newVMName(uid int64, host string) string {
	taken := map[string]bool{}
	if vms, err := s.st.VMsOf(uid, host); err == nil {
		for _, vm := range vms {
			name, _, _ := strings.Cut(vm.Host, ".")
			taken[name] = true
		}
	}
	name := ""
	for range 8 {
		var b [2]byte
		if _, err := rand.Read(b[:]); err != nil {
			panic("secure randomness unavailable")
		}
		if name = "vm-" + hex.EncodeToString(b[:]); !taken[name] {
			break
		}
	}
	return name
}

// vmForClone is what a clone into a new VM does before the clone: it asks
// the job's machine for a VM and waits for the VM's own agent to connect. On
// success the job's machine is the VM. A VM the host said it made, and that
// then cannot be used, is removed before the failure is returned; anything
// less certain is left alone and named. ctx ends its waits, and never a call
// that asks the host for the VM.
func (s *server) vmForClone(ctx context.Context, id string, job *cloneJob) (vm, host store.SyncAgent, code, sentence string) {
	uid := job.uid
	if agents, err := s.st.SyncAgentsFor(uid); err == nil {
		for _, a := range agents {
			if a.ID == job.host {
				host = a
			}
		}
	}
	if host.ID == "" {
		return vm, host, "unknown_machine", sentenceFolderMachine
	}
	name := s.newVMName(uid, host.ID)
	s.clones.stage(id, stageVM)
	if !s.terminals.Ready(uid, host.ID) && !s.terminals.Locked(uid, host.ID) {
		return vm, host, "machine_offline", host.Host + " is offline. Try again when it's back."
	}
	req := terminalproto.VMMake{Name: name}
	if job.copy {
		// Only a saved project's folder is ever sent; the host checks it is a folder in its home.
		req.Copy = &terminalproto.VMCopy{Dir: job.like.Dir, Name: job.like.Name, NoRemote: job.like.Origin == "" && job.like.Remote == ""}
	}
	repo := ""
	if job.repo != "" {
		repo = job.owner + "/" + job.repo
	}
	// Asked before anything is made or recorded, and again as the VM is asked for: a busy host is waited for.
	_, _, vars := s.terminals.VMVars(ctx, uid, host.ID, job.like.ID, repo)
	if s.clones.isStopped(id) {
		return vm, host, "stopped", sentenceStartStopped
	}
	offline := host.Host + " is offline. Try again when it's back."
	if errors.Is(vars, terminalbroker.ErrOffline) {
		return vm, host, "machine_offline", offline
	}
	if vars != nil {
		return vm, host, "project_variables", vars.Error()
	}
	// Recorded first, so that a server that stops before the VM has its project finds it when it is back, and so that the
	// VM keeps the YOLO rule of where its code came from even if the host's answer is lost.
	if err := s.st.VMMaking(uid, host.ID, name, job.like.ID, repo); err != nil {
		return vm, host, "failed", "reet could not record the new VM just now, so none was made. Try again."
	}
	var result terminalproto.VMMakeResult
	var err error
	asked := false
	s.untilNotBusy(ctx, func() bool {
		asked = false // A busy host did nothing for the last one.
		// Each has a time of its own, so that a slow removal takes none from the host's for making the VM.
		if req.Project, req.VarNames, err = s.terminals.VMVars(s.baseContext(), uid, host.ID, job.like.ID, repo); err == nil {
			asked = true
			result, err = s.terminals.MakeVM(s.baseContext(), uid, host.ID, req)
		} else {
			result = terminalproto.VMMakeResult{}
		}
		return err == nil && result.Reason == terminalproto.VMMakeBusy
	})
	unknown := func() (store.SyncAgent, store.SyncAgent, string, string) {
		sentence := host.Host + " did not answer in time, so " + name + " may still be there. Look under " + host.Host + " on Machines."
		s.clones.leaves(id, sentence)
		return vm, host, "vm_unknown", sentence
	}
	var noVars *terminalbroker.ProjectVarsError
	switch {
	case errors.As(err, &noVars):
		_ = s.st.VMMade(uid, host.ID, name) // It was not asked for.
		return vm, host, "project_variables", noVars.Sentence
	case !asked && errors.Is(err, terminalbroker.ErrOffline):
		_ = s.st.VMMade(uid, host.ID, name)
		return vm, host, "machine_offline", offline
	case errors.Is(err, terminalbroker.ErrLocked):
		return vm, host, "vm_locked", host.Host + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrReadOnly):
		return vm, host, "read_only", sentenceReadOnlyNow
	case errors.Is(err, terminalbroker.ErrVMMakeUnsupported):
		return vm, host, "vm_unsupported", sentenceNoVMs(host.Host)
	case err != nil:
		// Not heard from, perhaps after it had acted: nothing is removed by name on a guess.
		return unknown()
	case result.Reason == terminalproto.VMMakeDenied:
		return vm, host, "vm_unsupported", sentenceNoVMs(host.Host)
	case result.Reason == terminalproto.VMMakeBusy:
		return vm, host, "vm_busy", host.Host + " is busy with another VM. Try again in a moment."
	case result.Reason == terminalproto.VMMakeFailed:
		return vm, host, "vm_failed", host.Host + " could not start a VM. " + result.Detail
	case result.Reason != "":
		return unknown()
	}
	// Made: from here it is this job's to remove.
	if vms, err := s.st.VMsOf(uid, host.ID); err == nil {
		for _, a := range vms {
			if recorded, _, _ := strings.Cut(a.Host, "."); recorded == name {
				vm = a
			}
		}
	}
	s.clones.named(id, name)
	s.event(uid, "ui", "vm-make", "", map[string]string{"agent": vm.ID, "vm": name, "host": host.Host})
	failed := func(code, sentence string) (store.SyncAgent, store.SyncAgent, string, string) {
		return vm, host, code, s.vmUnused(id, uid, vm.ID, name, host, sentence)
	}
	s.clones.stage(id, stageConnect)
	deadline := time.Now().Add(vmConnectWait)
	for vm.ID == "" || s.clones.isStopped(id) || !s.terminals.Ready(uid, vm.ID) {
		if vm.ID == "" || !time.Now().Before(deadline) || ctx.Err() != nil {
			return failed("vm_connect", name+" started on "+host.Host+" and did not connect.")
		}
		select {
		case <-ctx.Done():
		case <-time.After(min(vmLookEvery, vmConnectWait)):
		}
	}
	if caps, err := s.st.RemoteCapabilitiesFor(uid, vm.ID); !job.copy && !job.empty && (err != nil || !caps.Capabilities.RepoClone) {
		return failed("repo_clone_unsupported", name+" cannot clone: its template has no git or no GitHub CLI. Run reet agent vm prepare on "+host.Host+" again.")
	}
	job.agent = vm.ID
	if !job.empty {
		s.clones.stage(id, stageClone)
	}
	return vm, host, "", ""
}

// untilNotBusy asks a host again, for a while and until ctx ends, as long as ask says it was busy with another VM.
func (s *server) untilNotBusy(ctx context.Context, ask func() (busy bool)) {
	for deadline := time.Now().Add(vmBusyWait); ask() && time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return
		case <-time.After(vmBusyEvery):
		}
	}
}

// vmUnused removes the VM the clone job id made and cannot use, and returns
// the job's failure sentence, which names the VM when it is still there. After
// a stop, a VM that somebody uses stays.
func (s *server) vmUnused(id string, uid int64, vmID, name string, host store.SyncAgent, sentence string) string {
	var left string
	if s.clones.isStopped(id) {
		left = s.endStoppedVM(uid, vmID, name, host, "", "")
	} else {
		left = s.vmLeft(uid, vmID, name, host, "its start failed", nil)
	}
	if left == "" {
		return sentence
	}
	s.clones.leaves(id, left)
	return sentence + " " + left
}

// vmLeft removes a VM a start made and has no use for, because being why, and
// returns the sentence that names the VM when it is still there. A server that
// is closing asks nothing. look, unless it is nil, is asked before every try,
// as a busy host is waited for: once it has settled what becomes of the VM, no
// host is asked, and its sentence is the answer.
func (s *server) vmLeft(uid int64, id, name string, host store.SyncAgent, because string, look func() (settled bool, sentence string)) string {
	busy := host.Host + " is busy with another VM. Try again in a moment."
	why := busy
	settled, sentence := false, ""
	s.untilNotBusy(s.baseContext(), func() bool {
		if look != nil {
			settled, sentence = look()
		}
		if !settled && s.baseContext().Err() == nil {
			why = s.removeVM(uid, id, name, host)
		}
		return !settled && why == busy
	})
	if settled {
		return sentence
	}
	if why == "" {
		_ = s.st.VMMade(uid, host.ID, name)
		s.event(uid, "ui", "vm-destroy", "", map[string]string{"agent": id, "vm": name, "host": host.Host, "because": because})
		return ""
	}
	return sentenceVMLeft(name, host.Host)
}

func sentenceVMLeft(name, machine string) string {
	return name + " is still on " + machine + ": destroy it on Machines."
}

// followsLibrary reports whether vm gets the library's skills by itself, so that they can be waited for.
func followsLibrary(vm store.SyncAgent) bool {
	return vm.SkillPolicy == store.SkillPolicyLegacy && !vm.Paused
}

// vmAwaitSkills waits a short while for a new VM's first skills report, so a
// session started in it has its skills. Only a VM that follows the library
// is waited for. It reports whether the wait ran out, or ctx ended, with
// nothing reported.
func (s *server) vmAwaitSkills(ctx context.Context, id string, uid int64, vm store.SyncAgent) (without bool) {
	if !followsLibrary(vm) {
		return false
	}
	s.clones.stage(id, stageSkills)
	deadline := time.Now().Add(vmSkillsWait)
	for {
		if reported, err := s.st.SkillReportedFor(uid, vm.ID); err == nil && reported {
			return false
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return true
		}
		select {
		case <-ctx.Done():
		case <-time.After(min(vmLookEvery, vmSkillsWait)):
		}
	}
}
