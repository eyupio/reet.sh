package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A temporary project is a repository picked From GitHub in Start an agent or
// a Factory outcome: reet cloned it for that start and saved it as a project
// so the start could use it like any other. Once nothing uses it and nothing
// in the clone would be lost, reet removes the project and deletes the clone,
// with the same checks Remove from reet makes. While something would be lost
// it stays, and the project says why.
//
// A temporary project in a VM is the VM's reason to be: when its clone could
// be deleted, the VM is destroyed on its host in place of that, disk and all.

var (
	// temporaryCheckEvery is how often temporary projects are looked at.
	temporaryCheckEvery = 5 * time.Minute
	// temporaryGrace is how long a new temporary project is left alone: the
	// start it was made for begins only after its clone is saved.
	temporaryGrace = 30 * time.Minute
)

var temporaryMu sync.Mutex

// temporaryGate keeps the clean-up and the person's own changes to a project
// apart. While the clean-up removes a temporary project it holds the
// project's mark; Keep and Edit write only under the gate and are refused
// while the mark is held. So a Keep either lands before the clean-up reads
// the project again (which then finds it no longer temporary and stops) or
// is refused while the removal runs: a kept project is never removed.
var temporaryGate struct {
	sync.Mutex
	removing map[string]bool
}

// vmIdle is when the clean-up first saw each VM with nothing using it, by the VM's id, and the newest session it
// had then. It is forgotten whenever the VM is seen in use, away or started again, and with the controller's memory:
// a restart only makes the wait longer.
var vmIdle struct {
	sync.Mutex
	since map[string]vmIdleMark
}

type vmIdleMark struct {
	at     time.Time
	newest int64
}

// vmUsed forgets how long a VM has been idle.
func vmUsed(id string) {
	vmIdle.Lock()
	defer vmIdle.Unlock()
	delete(vmIdle.since, id)
}

// vmIdleFor is how long the clean-up has seen a VM with nothing using it, counted from its first such look.
// newest is when a session on it last changed: a session that came and went between two looks changes it, and
// the count starts again.
func vmIdleFor(id string, newest int64, now time.Time) time.Duration {
	vmIdle.Lock()
	defer vmIdle.Unlock()
	mark, seen := vmIdle.since[id]
	if !seen || mark.newest != newest {
		if vmIdle.since == nil {
			vmIdle.since = map[string]vmIdleMark{}
		}
		vmIdle.since[id] = vmIdleMark{now, newest}
		return 0
	}
	return now.Sub(mark.at)
}

// newestSessionOn is when a session on agent last changed, 0 with none.
// shortcut: reads the account's own list of sessions (not a viewer's, the archived or any past the first hundred),
// upgrade to a query of its own if a VM is ever shut down under such a session.
func (s *server) newestSessionOn(uid int64, agent string) int64 {
	sessions, _ := s.st.TerminalSessionsFor(uid)
	var newest int64
	for _, t := range sessions {
		if t.AgentID == agent && t.UpdatedAt > newest {
			newest = t.UpdatedAt
		}
	}
	return newest
}

// cloneAnswerStands says the machine answered about the clone itself: busy, timed out, failed and denied say
// nothing of what the clone holds, and nothing is done to a VM on the strength of them.
func cloneAnswerStands(state terminalproto.RepoCloneState) bool {
	switch state.Reason {
	case "", terminalproto.RepoCloneNotRemovable, terminalproto.RepoCloneExists:
		return true
	}
	return false
}

// keepVM asks host to shut its VM name down and keep its disk, and records the VM as kept, with why and what
// its disk takes where the host said. It says whether the VM is now recorded as kept. A host that was asked and
// not heard from may have shut it down, and a VM that is down and not called kept could be started by nobody
// from here; so it is called kept, and the next look that finds it answering takes that back.
func (s *server) keepVM(uid int64, vm, host store.SyncAgent, name, because string) bool {
	if s.terminals == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.VMEndCallTimeout)
	defer cancel()
	result, err := s.terminals.EndVM(ctx, uid, host.ID, terminalproto.VMEnd{Name: name, Keep: true})
	unheard := errors.Is(err, terminalbroker.ErrMachineTimeout) || errors.Is(err, terminalbroker.ErrMachineAnswer) ||
		errors.Is(err, context.DeadlineExceeded) || err == nil && result.Reason == terminalproto.VMMakeTimedOut
	if !unheard && (err != nil || result.Reason != "") {
		return false
	}
	return s.st.MarkVMKept(uid, vm.ID, because, result.DiskBytes, time.Now().UnixMilli()) == nil
}

const sentenceTemporaryRemoving = "reet is removing this project and its clone right now. Try again in a moment."

func temporaryKey(uid int64, id string) string { return strconv.FormatInt(uid, 10) + "/" + id }

// claimTemporary marks the project as being removed; false when it already is.
func claimTemporary(uid int64, id string) bool {
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	if temporaryGate.removing[temporaryKey(uid, id)] {
		return false
	}
	if temporaryGate.removing == nil {
		temporaryGate.removing = map[string]bool{}
	}
	temporaryGate.removing[temporaryKey(uid, id)] = true
	return true
}

func releaseTemporary(uid int64, id string) {
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	delete(temporaryGate.removing, temporaryKey(uid, id))
}

// unlessRemoving runs change under the gate, unless the clean-up is removing
// the project: then nothing is changed and false is returned.
func unlessRemoving(uid int64, id string, change func()) bool {
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	if temporaryGate.removing[temporaryKey(uid, id)] {
		return false
	}
	change()
	return true
}

func (s *server) temporaryProjectWorker() {
	ticker := time.NewTicker(temporaryCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.sweepTemporaryProjects(time.Now())
			s.learnFolderRemotes(time.Now())
		case <-folderRemoteNudge:
			s.learnFolderRemotes(time.Now())
		}
	}
}

// sweepTemporaryProjects looks at every account's temporary projects once.
// Only one sweep runs at a time; a fenced controller touches no machine.
func (s *server) sweepTemporaryProjects(now time.Time) {
	if !temporaryMu.TryLock() {
		return
	}
	defer temporaryMu.Unlock()
	if s.st.Fenced() {
		return
	}
	list, err := s.st.TemporaryFolderProjects()
	if err != nil {
		return
	}
	for _, item := range list {
		select {
		case <-s.stop:
			return
		default:
		}
		s.sweepTemporaryProject(item.UserID, item.Project, now)
	}
}

// temporaryInUse reports whether anything still uses the project: a session
// that has not stopped, started on it or running in its folder, or a Factory
// outcome on it that has not finished. A list that cannot be read counts as
// in use, so nothing is removed on a guess.
func (s *server) temporaryInUse(uid int64, p store.FolderProject) bool {
	sessions, err := s.st.TerminalSessionsFor(uid)
	if err != nil {
		return true
	}
	for _, t := range sessions {
		if t.State.Closed() {
			continue
		}
		onProject := t.ProjectID != nil && *t.ProjectID == p.ID
		inside := t.AgentID == p.Host && (t.Dir == p.Dir || strings.HasPrefix(t.Dir, p.Dir+"/"))
		if onProject || inside {
			return true
		}
	}
	outcomes, err := s.st.GafferOutcomesFor(uid)
	if err != nil {
		return true
	}
	for _, o := range outcomes {
		if o.ProjectID == p.ID && !o.Finished() {
			return true
		}
		// A pipeline's own VM is its project, kept while the pipeline is at work.
		for _, piece := range o.Sessions {
			if piece.VM != nil && piece.VM.ProjectID == p.ID && piece.Moving() {
				return true
			}
		}
	}
	return false
}

// vmInUse reports whether anything but the temporary project p uses the VM p
// is on: a session that has not stopped, anywhere on it, or another project.
// A list that cannot be read counts as in use.
func (s *server) vmInUse(uid int64, p store.FolderProject) bool {
	// Not the account's own list of sessions, which leaves out a viewer's, the archived and all past the first hundred.
	if live, err := s.st.LiveTerminalSessionIDsOn(uid, []string{p.Host}); err != nil || len(live) > 0 {
		return true
	}
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return true
	}
	for _, other := range projects {
		if other.Host == p.Host && other.ID != p.ID {
			return true
		}
	}
	return false
}

// sweepTemporaryProject removes one temporary project with its clone when it
// is safe now. Nothing happens while it is new or in use, or while its
// machine cannot be asked (it is tried again later). When the machine says
// deleting the clone would lose something, the project stays and says why.
func (s *server) sweepTemporaryProject(uid int64, p store.FolderProject, now time.Time) {
	if !p.Temporary || now.Sub(time.UnixMilli(p.CreatedAt)) < temporaryGrace {
		return
	}
	vm, vmHost, onVM := s.vmHostOf(uid, p.Host)
	keep := func(because string) {
		if because != p.KeptBecause {
			_ = s.st.SetFolderProjectKeptFor(uid, p.ID, because)
		}
	}
	// A VM called kept that answers is running: its owner started it on its host, or its host never shut it
	// down. It is a VM like any other again, with the whole wait before it.
	if onVM && vm.KeptAt != 0 && s.cloneReachable(uid, p.Host) {
		_ = s.st.ClearVMKept(uid, vm.ID)
		vmUsed(vm.ID)
	}
	if s.temporaryInUse(uid, p) || onVM && s.vmInUse(uid, p) {
		if onVM {
			vmUsed(vm.ID)
		}
		keep("")
		return
	}
	names, err := s.machineNames(uid)
	if err != nil {
		return
	}
	machine := machineLabel(names, p.Host)
	dir, origin, ok := cloneFolder(p)
	if !ok {
		keep(cloneNotFound(machine, p))
		return
	}
	if !s.cloneReachable(uid, p.Host) {
		// A VM that is away is not idle: back, it has the whole wait before it.
		if onVM {
			vmUsed(vm.ID)
		}
		return
	}
	if s.cloneHeldBack(uid, p, machine) != "" {
		return
	}
	// From here the project is marked: Keep and Edit wait their turn. It is
	// read again under the mark, and the removal goes on only if it is still
	// this temporary project, unchanged since the sweep listed it.
	if !claimTemporary(uid, p.ID) {
		return
	}
	defer releaseTemporary(uid, p.ID)
	current, err := s.st.FolderProjectFor(uid, p.ID)
	if err != nil || !current.Temporary || current.Version != p.Version || current.Host != p.Host || current.Dir != p.Dir {
		return
	}
	// The look asks the machine to fetch the default branch first when it can,
	// so a pull request merged on GitHub since the clone last fetched (a squash
	// merge leaves the branch's own commits on no remote branch) is seen. A
	// machine that cannot is looked at as it is.
	fetch := s.cloneCanFetch(uid, p.Host)
	timeout := terminalbroker.RepoCloneStatusCallTimeout
	if fetch {
		timeout = terminalbroker.RepoCloneStatusFetchCallTimeout
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), timeout)
	state, err := s.terminals.CloneStatus(ctx, uid, p.Host, terminalproto.RepoCloneStatus{Dir: dir, Origin: origin, Fetch: fetch})
	cancel()
	if err != nil {
		return
	}
	if !state.Removable() {
		because := s.cloneStateSentence(uid, p, machine, state)
		// A VM that holds work and that nothing has used for a while is shut down with its disk kept: it gives
		// its place on its host back and loses nothing. What uses it, and the fence, are looked at once more.
		if onVM && cloneAnswerStands(state) && vmIdleFor(vm.ID, s.newestSessionOn(uid, p.Host), now) >= temporaryGrace &&
			!s.st.Fenced() && !s.temporaryInUse(uid, p) && !s.vmInUse(uid, p) {
			name, _, _ := strings.Cut(vm.Host, ".")
			if s.keepVM(uid, vm, vmHost, name, because) {
				detail := folderAuditDetail(p, names)
				detail["agent"], detail["vm"], detail["host"], detail["because"] = vm.ID, name, vmHost.Host, because
				s.event(uid, "system", "vm-keep", "", detail)
				because += " reet shut " + name + " down and kept its disk. Start it again on Machines."
			}
		}
		keep(because)
		return
	}
	detail := folderAuditDetail(p, names)
	detail["origin"], detail["cloned"], detail["temporary"] = p.Origin, p.Cloned, true
	if onVM {
		// What uses it, and the fence, are looked at once more: the look at the clone took a while, and a VM is
		// not put back.
		if s.st.Fenced() || s.temporaryInUse(uid, p) || s.vmInUse(uid, p) {
			return
		}
		// A VM is named NAME.HOST, and its host knows it as NAME. Its projects go with its record.
		name, _, _ := strings.Cut(vm.Host, ".")
		if sentence := s.removeVM(uid, vm.ID, name, vmHost); sentence != "" {
			// The host's sentence was written for the person who pressed Destroy. Here nobody did, and a host
			// that did not answer may have destroyed it all the same: say what was tried and what they can do.
			keep("reet could not destroy " + name + " by itself: " + sentence + " If " + name + " is still listed on Machines, you can destroy it there.")
			return
		}
		detail["agent"], detail["vm"], detail["host"] = vm.ID, name, vmHost.Host
		s.event(uid, "system", "vm-destroy", "", detail)
		return
	}
	removed, refusal := s.removeProjectClone(uid, p, machine, state.Fingerprint)
	if refusal != nil {
		if refusal.code == "clone_unconfirmed" {
			detail["unconfirmed"], detail["clonePath"] = true, p.Dir
			s.event(uid, "system", "project-clone-delete", "", detail)
		}
		if refusal.code != "clone_changed" {
			keep(refusal.sentence)
		}
		return
	}
	detail["cloneDeleted"], detail["clonePath"] = true, removed
	if err := s.st.DeleteFolderProjectFor(uid, p.ID, p.Version); err != nil && err != store.ErrFolderProjectNotFound {
		// The clone is gone but the project could not be removed: the next
		// sweep finds no clone and says so on the project.
		s.event(uid, "system", "project-clone-delete", "", detail)
		return
	}
	s.event(uid, "system", "project-remove", "", detail)
}

// folderProjectKeep answers POST /api/v2/folder-projects/{id}/keep: the person
// keeps a temporary project, so reet never removes it or its clone.
func (s *server) folderProjectKeep(w http.ResponseWriter, r *http.Request) {
	if !folderProjectOptionalBody(w, r, &struct{}{}) {
		return
	}
	uid := s.uid(r)
	var kept store.FolderProject
	var err error
	if !unlessRemoving(uid, r.PathValue("id"), func() { kept, err = s.st.KeepFolderProjectFor(uid, r.PathValue("id")) }) {
		writeErrCode(w, http.StatusConflict, "project_removing", "", sentenceTemporaryRemoving, "")
		return
	}
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, err := s.machineNames(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	detail := folderAuditDetail(kept, names)
	detail["kept"] = true
	s.event(uid, eventSource(r), "project-keep", "", detail)
	writeJSON(w, http.StatusOK, viewFolderProject(kept, names))
}
