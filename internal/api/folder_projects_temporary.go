package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path"
	"slices"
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
// A temporary project in a VM is the VM's reason to be: once nothing uses it,
// the VM is destroyed on its host, disk and all, with whatever its clone still
// holds. A VM that holds a copy of a project's folder is ended by bringing its
// work back beside that folder instead (bringWork), and is never simply
// destroyed.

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
// A session start is reserved under it too (startUnlessRemoving).
var temporaryGate struct {
	sync.Mutex
	removing map[string]removal
	ending   map[string]int // the VMs being ended, by id, and how many hold each
}

type removal struct {
	store.FolderProject
	looking bool // it is only looked at yet: a session may still start in it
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

// vmStartedAgain gives the VM id, which a person started again, the wait of a new one before it counts as idle: the
// session they started it for may be a while in coming, and what the VM holds goes with it.
func (s *server) vmStartedAgain(uid int64, id string, now time.Time) {
	newest, err := s.st.NewestTerminalSessionOn(uid, id)
	vmUsed(id)
	if err == nil {
		vmIdleFor(id, newest, now.Add(temporaryGrace-temporaryCheckEvery))
	}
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
	asked := time.Now().UnixMilli()
	result, err := s.terminals.EndVM(ctx, uid, host.ID, terminalproto.VMEnd{Name: name, Keep: true})
	unheard := terminalbroker.Unheard(err) || err == nil && result.Reason == terminalproto.VMMakeTimedOut
	if !unheard && (err != nil || result.Reason != "") {
		return false
	}
	if !unheard {
		if err := s.st.VMDownFor(uid, vm.ID, asked); err != nil {
			log.Printf("vms: could not record that %s holds no variables now: %v", name, err)
		}
	}
	return s.st.MarkVMKept(uid, vm.ID, because, result.DiskBytes, time.Now().UnixMilli()) == nil
}

const sentenceTemporaryRemoving = "reet is removing this project and its clone right now. Try again in a moment."

func temporaryKey(uid int64, id string) string { return strconv.FormatInt(uid, 10) + "/" + id }

// endingVM marks the VM id as being ended, so that no session starts on it, until the answer is called. Whoever ends
// it only while nothing uses it looks at that after this.
func endingVM(id string) (release func()) {
	add := func(n int) {
		temporaryGate.Lock()
		defer temporaryGate.Unlock()
		if temporaryGate.ending == nil {
			temporaryGate.ending = map[string]int{}
		}
		if temporaryGate.ending[id] += n; temporaryGate.ending[id] <= 0 {
			delete(temporaryGate.ending, id)
		}
	}
	add(1)
	return func() { add(-1) }
}

// claimTemporary marks the project as being removed; false when it already is.
func claimTemporary(uid int64, p store.FolderProject) bool { return claimProject(uid, p, false) }

// claimToLook is claimTemporary for a look at what the project holds, which may take a while: a session may start in
// it until refuseStarts.
func claimToLook(uid int64, p store.FolderProject) bool { return claimProject(uid, p, true) }

// refuseStarts turns a look into a removal. What uses the project is looked at again after it.
func refuseStarts(uid int64, p store.FolderProject) {
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	temporaryGate.removing[temporaryKey(uid, p.ID)] = removal{FolderProject: p}
}

func claimProject(uid int64, p store.FolderProject, looking bool) bool {
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	key := temporaryKey(uid, p.ID)
	if _, removing := temporaryGate.removing[key]; removing {
		return false
	}
	if temporaryGate.removing == nil {
		temporaryGate.removing = map[string]removal{}
	}
	temporaryGate.removing[key] = removal{p, looking}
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
	if _, removing := temporaryGate.removing[temporaryKey(uid, id)]; removing {
		return false
	}
	change()
	return true
}

var errProjectRemoving = errors.New(sentenceTemporaryRemoving)

// startUnlessRemoving reserves a session under the gate, unless what it would start in is being removed: its project,
// that project's folder, or the VM the project is on. The removal looks at the sessions again once it holds its mark,
// so one of the two always sees the other.
func (s *server) startUnlessRemoving(uid int64, agent, request string, in terminalproto.Create, reserve func()) error {
	// Again, though most starts asked as they resolved: a start in several projects does not resolve.
	if err := s.isolationRefusal(uid, agent, request, in); err != nil {
		return err
	}
	temporaryGate.Lock()
	defer temporaryGate.Unlock()
	if temporaryGate.ending[agent] > 0 {
		return errProjectRemoving
	}
	for key, p := range temporaryGate.removing {
		if p.looking || key != temporaryKey(uid, p.ID) || p.Host != agent {
			continue
		}
		_, _, onVM := s.vmHostOf(uid, p.Host)
		if onVM || in.ProjectID == p.ID || in.Dir == p.Dir || strings.HasPrefix(in.Dir, p.Dir+"/") {
			return errProjectRemoving
		}
	}
	reserve()
	return nil
}

func (s *server) temporaryProjectWorker() {
	ticker := time.NewTicker(temporaryCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.sessionStarts.sweep(time.Now())
			s.sweepTemporaryProjects(time.Now())
			s.retryVariableRemovals()
			s.learnFolderRemotes(time.Now())
		case <-s.folderRemoteNudge:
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
	// One machine at a time does nothing for the others: a bring takes minutes. Each machine's own are taken in turn,
	// as it ends one VM at a time.
	machines := map[string][]store.TemporaryFolderProject{}
	for _, item := range list {
		machine := item.Project.Host
		if _, host, onVM := s.vmHostOf(item.UserID, machine); onVM {
			machine = host.ID
		}
		machines[machine] = append(machines[machine], item)
	}
	var sweeping sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, items := range machines {
		slots <- struct{}{}
		sweeping.Go(func() {
			defer func() { <-slots }()
			for _, item := range items {
				select {
				case <-s.stop:
					return
				default:
				}
				s.sweepTemporaryProject(item.UserID, item.Project, now)
			}
		})
	}
	sweeping.Wait()
	s.sweepUnfinishedVMs(now)
}

// sweepUnfinishedVMs destroys the VMs a start made and never finished with, as when the server stopped in the middle
// of one: nothing uses such a VM, and it holds a place on its host. A VM a person made is never among them.
func (s *server) sweepUnfinishedVMs(now time.Time) {
	if s.terminals == nil {
		return // no machine can be asked
	}
	making, err := s.st.VMsMaking()
	if err != nil {
		return
	}
	for _, m := range making {
		if now.Sub(time.UnixMilli(m.CreatedAt)) < vmMakingWait || s.st.Fenced() {
			continue
		}
		vms, err := s.st.VMsOf(m.UserID, m.Host)
		if err != nil {
			continue
		}
		i := slices.IndexFunc(vms, func(vm store.SyncAgent) bool { name, _, _ := strings.Cut(vm.Host, "."); return name == m.Name })
		// One that never enrolled may still run while its host is away: a host removes what it did not finish making as its
		// reet starts.
		if i < 0 && !s.terminals.Ready(m.UserID, m.Host) || i >= 0 && !s.endUnfinishedVM(m, vms[i].ID) {
			continue // looked at again next time
		}
		_ = s.st.VMNeverMadeFor(m.UserID, m.Host, m.Name)
	}
}

// endUnfinishedVM destroys the VM id that the start m left, unless something uses it after all, or ever did: its
// project was saved, or a person took it up. It is false while its host cannot say it is gone, or its sessions cannot
// be read.
func (s *server) endUnfinishedVM(m store.VMInMaking, id string) bool {
	defer endingVM(id)()
	if s.vmInUse(m.UserID, store.FolderProject{Host: id}) {
		return true
	}
	if newest, err := s.st.NewestTerminalSessionOn(m.UserID, id); err != nil || newest != 0 {
		return err == nil
	}
	if !s.terminals.Ready(m.UserID, m.Host) || s.removeVM(m.UserID, id, m.Name, store.SyncAgent{ID: m.Host}) != "" {
		return false
	}
	s.event(m.UserID, "system", "vm-destroy", "", map[string]string{"agent": id, "vm": m.Name, "host": s.machineHost(m.UserID, m.Host), "because": "its start never finished"})
	return true
}

// vmMakingWait is longer than any start takes: the VM, its connection, a clone of 10 minutes and its skills.
const vmMakingWait = time.Hour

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
			if piece.VM != nil && piece.VM.ProjectID == p.ID && piece.Moving() && !o.LeftUnstarted(piece) {
				return true
			}
		}
	}
	return false
}

// vmInUse reports whether anything but the temporary project p uses the VM p
// is on: a session that has not stopped, anywhere on it, a start that has not
// ended, as one that waits for its person's answer, a wake of it, or another
// project.
// A list that cannot be read counts as in use.
func (s *server) vmInUse(uid int64, p store.FolderProject) bool {
	// Before the sessions: a start holds the VM until its session is there to be seen, and so does whoever wakes it.
	if s.sessionStarts.holdsVM(uid, p.Host, "") || s.vmWaking(p.Host) {
		return true
	}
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

// vmKeptToRetry is why a VM is shut down with its disk kept rather than destroyed: Try again starts it again.
const vmKeptToRetry = "A Factory pipeline that stopped in it can still be tried again."

// mayTryAgain reports whether a Factory pipeline that works in p stopped short and can still be tried again there:
// neither it nor its outcome was put away.
func (s *server) mayTryAgain(uid int64, p store.FolderProject) (bool, error) {
	outcomes, err := s.st.GafferOutcomesFor(uid)
	if err != nil {
		return false, err
	}
	for _, o := range outcomes {
		for _, piece := range o.Sessions {
			inP := o.ProjectID == p.ID
			if piece.VM != nil {
				inP = piece.VM.ProjectID == p.ID
			}
			stopped := slices.Contains([]string{"failed", "unfollowed", "cancelled"}, piece.State) || piece.VM != nil && o.LeftUnstarted(piece)
			if inP && o.ArchivedAt == 0 && piece.ArchivedAt == 0 && stopped {
				return true, nil
			}
		}
	}
	return false, nil
}

// endIdleVM runs end under p's mark, if what was read before it still holds: p is still this temporary project, the
// controller is not fenced and nothing uses the VM p is on. A VM is not put back.
func (s *server) endIdleVM(uid int64, p store.FolderProject, end func()) {
	if !claimTemporary(uid, p) {
		return
	}
	defer releaseTemporary(uid, p.ID)
	current, err := s.st.FolderProjectFor(uid, p.ID)
	if err == nil && current.Temporary && current.Version == p.Version && !s.st.Fenced() && !s.temporaryInUse(uid, p) && !s.vmInUse(uid, p) {
		end()
	}
}

// sweepDoneVM ends the VM vm, on host, which nothing uses now. It was made for p alone, so once nothing has used it
// for two looks it is destroyed, and what its clone holds is not asked. While its pipeline can still be tried again it
// is shut down with its disk instead, after a longer wait, which gives its place on the host back. One that was
// shut down for another reason was promised its disk: only the scheduled clean-up or a person ends it.
func (s *server) sweepDoneVM(uid int64, p store.FolderProject, vm, host store.SyncAgent, now time.Time, keep func(string)) {
	newest, err := s.st.NewestTerminalSessionOn(uid, vm.ID)
	if err != nil || !s.terminals.Ready(uid, host.ID) {
		return
	}
	idle := vmIdleFor(vm.ID, newest, now)
	retry, err := s.mayTryAgain(uid, p)
	switch {
	case err != nil:
	case retry && vm.KeptAt == 0 && idle >= temporaryGrace:
		s.endIdleVM(uid, p, func() {
			name, _, _ := strings.Cut(vm.Host, ".")
			if !s.keepVM(uid, vm, host, name, vmKeptToRetry) {
				return
			}
			names, _ := s.machineNames(uid)
			detail := folderAuditDetail(p, names)
			detail["agent"], detail["vm"], detail["host"], detail["because"] = vm.ID, name, host.Host, vmKeptToRetry
			s.event(uid, "system", "vm-keep", "", detail)
			keep(vmKeptToRetry + " reet shut " + name + " down and kept its disk for that.")
		})
	case !retry && (vm.KeptAt == 0 || vm.KeptBecause == vmKeptToRetry) && idle >= temporaryCheckEvery:
		s.endIdleVM(uid, p, func() { s.destroyDoneVM(uid, p, vm, host, keep) })
	}
}

// sweepTemporaryProject removes one temporary project with its clone when it
// is safe now. Nothing happens while it is new or in use, or while its
// machine cannot be asked or its sessions cannot be read (it is tried again
// later). When the machine says deleting the clone would lose something, the
// project stays and says why.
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
		s.clearVMKept(uid, vm, vmHost)
		vm.KeptAt, vm.KeptBecause = 0, ""
		s.vmStartedAgain(uid, vm.ID, now)
	}
	if s.temporaryInUse(uid, p) || onVM && s.vmInUse(uid, p) {
		if onVM {
			vmUsed(vm.ID)
		}
		keep("")
		return
	}
	// A copy is not on GitHub, so nothing about it is deleted: its work is brought back once nothing has used it
	// for two looks. Its host is asked, so a VM that stopped answering is brought back too; one called kept waits
	// for its owner to start it again.
	if p.CopiedFrom != "" {
		newest, err := s.st.NewestTerminalSessionOn(uid, p.Host)
		if err == nil && onVM && vm.KeptAt == 0 && s.terminals.Ready(uid, vmHost.ID) && vmIdleFor(vm.ID, newest, now) >= temporaryCheckEvery {
			s.endIdleVM(uid, p, func() { _, _ = s.bringWork(uid, p, vm, vmHost) })
		}
		return
	}
	if onVM {
		s.sweepDoneVM(uid, p, vm, vmHost, now, keep)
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
		return
	}
	if s.cloneHeldBack(uid, p, machine) != "" {
		return
	}
	// From here the project is marked: Keep and Edit wait their turn. It is
	// read again under the mark, and the removal goes on only if it is still
	// this temporary project, unchanged since the sweep listed it.
	if !claimToLook(uid, p) {
		return
	}
	defer releaseTemporary(uid, p.ID)
	newest, err := s.st.NewestTerminalSessionOn(uid, p.Host)
	if err != nil {
		return
	}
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
	// The look took a while, and sessions could start: one that did, even one that has ended, makes it out of date.
	refuseStarts(uid, p)
	if latest, err := s.st.NewestTerminalSessionOn(uid, p.Host); err != nil || latest != newest {
		return
	}
	if !state.Removable() {
		keep(s.cloneStateSentence(uid, p, machine, state))
		return
	}
	// A copy of it in a VM brings its work back to this folder, and only here: it stays until that work is back.
	if away, err := s.copyAway(uid, p); err != nil || away != "" {
		keep("")
		return
	}
	detail := folderAuditDetail(p, names)
	detail["origin"], detail["cloned"], detail["temporary"] = p.Origin, p.Cloned, true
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
	if _, err := s.removeFolderProject(uid, "system", p, names, p.Version); err != nil && err != store.ErrFolderProjectNotFound {
		// The clone is gone but the project could not be removed: the next
		// sweep finds no clone and says so on the project.
		s.event(uid, "system", "project-clone-delete", "", detail)
		return
	}
	s.event(uid, "system", "project-remove", "", detail)
}

// destroyDoneVM destroys the VM vm, on host, whose temporary project p nothing uses any more, and records it. A VM it
// could not destroy keeps p, which says why. It is called from endIdleVM.
func (s *server) destroyDoneVM(uid int64, p store.FolderProject, vm, host store.SyncAgent, keep func(string)) (gone bool) {
	// A VM is named NAME.HOST, and its host knows it as NAME. Its projects go with its record.
	name, _, _ := strings.Cut(vm.Host, ".")
	if sentence := s.removeVM(uid, vm.ID, name, host); sentence != "" {
		// The host's sentence was written for the person who pressed Destroy. Here nobody did, and a host
		// that did not answer may have destroyed it all the same: say what was tried and what they can do.
		keep("reet could not destroy " + name + " by itself: " + sentence + " If " + name + " is still listed on Machines, you can destroy it there.")
		return false
	}
	names, _ := s.machineNames(uid)
	detail := folderAuditDetail(p, names)
	detail["origin"], detail["cloned"], detail["temporary"] = p.Origin, p.Cloned, true
	detail["agent"], detail["vm"], detail["host"] = vm.ID, name, host.Host
	s.event(uid, "system", "vm-destroy", "", detail)
	return true
}

// bringWork ends the copied VM vm, on host, by having host bring its work back beside the folder of the project p was
// copied from, and records what came back as work waiting for the person. It reports whether the VM is gone and, when
// the work did not come back, why (empty when it landed but the VM could not be removed). A VM
// whose work did not come back is kept with its disk, never destroyed. One whose host cannot be asked now, or did
// not say what became of it, is left as it is and asked again at a later look: a bring that ran out of time may still
// have landed the work and destroyed the VM.
func (s *server) bringWork(uid int64, p store.FolderProject, vm, host store.SyncAgent) (done bool, why string) {
	name, _, _ := strings.Cut(vm.Host, ".")
	note := func(because string) {
		if because != p.KeptBecause {
			_ = s.st.SetFolderProjectKeptFor(uid, p.ID, because)
		}
	}
	item := store.WorkItem{ProjectID: p.CopiedFrom, Host: host.ID, VM: name}
	like, err := s.st.FolderProjectFor(uid, p.CopiedFrom)
	if err != nil && !errors.Is(err, store.ErrFolderProjectNotFound) {
		return false, "reet could not read the project " + name + " was copied from just now."
	}
	if err != nil || like.Host != host.ID {
		// Nowhere to bring it: it stays in the VM, shut down with its disk.
		item.Failure = "The project " + name + " was copied from is gone."
		if err == nil {
			item.Failure = "The project " + name + " was copied from is on another machine now."
		}
		s.keepVM(uid, vm, host, name, item.Failure)
		s.putWorkFailure(uid, item)
		note(item.Failure)
		return false, item.Failure
	}
	item.Dir = like.Dir
	// This holds temporaryMu for up to VMBringCallTimeout (4m15s); that is fine, as only the sweep takes it and a sweep that finds it held skips its turn.
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.VMBringCallTimeout)
	result, err := s.terminals.EndVM(ctx, uid, host.ID, terminalproto.VMEnd{Name: name, Bring: &terminalproto.VMBring{Dir: like.Dir}})
	cancel()
	unheard := terminalbroker.Unheard(err) || err == nil && result.Reason == terminalproto.VMMakeTimedOut
	switch {
	case errors.Is(err, terminalbroker.ErrVMEndUnsupported) || err == nil && result.Reason == terminalproto.VMMakeDenied:
		note(host.Host + " cannot bring " + name + "'s work back now: VMs or terminal access are off there. reet asks again once they are on.")
		return false, host.Host + " cannot bring " + name + "'s work back now: VMs or terminal access are off there."
	case unheard:
		note("reet could not hear whether " + name + "'s work came back. It asks " + host.Host + " again later.")
		return false, host.Host + " did not answer in time, so reet cannot say whether " + name + "'s work came back."
	case errors.Is(err, terminalbroker.ErrLocked):
		return false, host.Host + " is locked. Unlock it on the machine first."
	case err == nil && result.Reason == terminalproto.VMMakeBusy:
		return false, host.Host + " is busy with another VM. Try again in a moment."
	case err != nil || result.Reason != "" && result.Reason != terminalproto.VMMakeFailed:
		// Away, or an answer from a newer host: asked again later.
		return false, host.Host + " is not connected."
	case result.Reason == "":
		if w := result.Work; w != nil && w.Files > 0 {
			item.Branch, item.Patch, item.Files, item.Names = w.Branch, w.Patch, w.Files, w.Names
			_ = s.st.PutProjectWorkFor(uid, item)
		}
		s.vmGone(uid, vm.ID)
		s.auditBring(uid, p, vm, host, name, item)
		return true, ""
	case result.Detail == "This machine has no VM called "+name+", so no work came back from it.":
		// Most likely an earlier bring that ran out of time landed the work and destroyed the VM.
		item.Failure = "reet lost track of " + name + "'s answer, so it cannot say whether its work came back. Look for the branch reet/vm-" +
			name + " or reet-vm-" + name + " in " + like.Dir + ", or for " + like.Dir + ".reet-vm-" + name + ".patch beside it."
		s.putWorkFailure(uid, item)
		s.vmGone(uid, vm.ID)
		return true, ""
	}
	// Only the branch reet/vm-NAME (or reet-vm-NAME, where a branch called reet blocked it), or the patch
	// FOLDER.reet-vm-NAME.patch beside the folder, count; any other sentence
	// is a failure, and the VM is kept. FOLDER is the folder as its host resolved it, symlinks followed, so it need not
	// be the saved path: any clean absolute folder is taken, and the machine itself refuses to merge or discard a patch
	// that is not beside its own resolved folder.
	at, landed := strings.CutPrefix(result.Detail, "The work of reet microVM "+name+" came back as ")
	if landed {
		at, _, landed = strings.Cut(at, ", and the VM could not be removed")
	}
	folder, patch := strings.CutSuffix(at, ".reet-vm-"+name+".patch")
	patch = patch && path.IsAbs(folder) && path.Clean(folder) == folder && folder != "/"
	if landed && (at == "reet/vm-"+name || at == "reet-vm-"+name || patch) {
		// The work is safe beside the folder, so the VM is removed now with nothing in it lost.
		if patch {
			item.Patch = at
		} else {
			item.Branch = at
		}
		_ = s.st.PutProjectWorkFor(uid, item)
		if sentence := s.removeVM(uid, vm.ID, name, host); sentence != "" {
			// Its host stopped it before landing the work, so it is down with its disk.
			because := "reet brought " + name + "'s work back but could not destroy " + name + " by itself: " + sentence + " You can destroy it on Machines."
			_ = s.st.MarkVMKept(uid, vm.ID, because, 0, time.Now().UnixMilli())
			note(because)
			return false, ""
		}
		s.auditBring(uid, p, vm, host, name, item)
		return true, ""
	}
	// The host kept the VM, shut down with its disk, and said why.
	_ = s.st.MarkVMKept(uid, vm.ID, result.Detail, 0, time.Now().UnixMilli())
	// Work that came back before stays in the item, to be merged or discarded: what the VM holds now is more.
	if prior, err := s.st.ProjectWorkItemFor(uid, host.ID+"/"+name); err == nil {
		item = prior
	}
	item.Failure = result.Detail
	_ = s.st.PutProjectWorkFor(uid, item)
	note(result.Detail)
	return false, strings.TrimSuffix(result.Detail, " The VM is kept: start it again on Machines.")
}

// bringByHand is for a person who ends a copied VM themselves (Destroy, Remove from reet) while its work has not come
// back to folder: it brings the work back once, as the end of its session would, and answers "" when the VM may then
// be ended as usual (the work landed, or the VM went with the bring). Otherwise it answers the refusal: running (the
// caller's sentence) while something still uses the VM, and the bring's own reason when it failed. Work that has not
// come back is never destroyed.
func (s *server) bringByHand(uid int64, p store.FolderProject, vm, host store.SyncAgent, folder, running string) string {
	if s.terminals == nil {
		return "reet could not bring the work back to " + folder + ": " + host.Host + " is not connected. Fix that, then try again."
	}
	if !claimTemporary(uid, p) {
		return sentenceTemporaryRemoving
	}
	defer releaseTemporary(uid, p.ID)
	if s.temporaryInUse(uid, p) || s.vmInUse(uid, p) {
		return running
	}
	if _, why := s.bringWork(uid, p, vm, host); why != "" {
		return "reet could not bring the work back to " + folder + ": " + strings.TrimSuffix(why, ".") + ". Fix that, then try again."
	}
	return ""
}

// bringFailed reports whether a bring of the copied VM vmID was tried and failed: the VM is kept, and its item, written
// since, says why it failed. An item from before the VM was started again, or
// from an earlier VM of the same name, is older than the VM's kept time, and says nothing of this VM.
func (s *server) bringFailed(uid int64, vmID string) bool {
	vm, host, ok := s.vmHostOf(uid, vmID)
	if !ok || vm.KeptAt == 0 {
		return false
	}
	name, _, _ := strings.Cut(vm.Host, ".")
	item, err := s.st.ProjectWorkItemFor(uid, host.ID+"/"+name)
	return err == nil && item.Failure != "" && item.CreatedAt >= vm.KeptAt
}

// clearVMKept records that the kept VM vm, on host, was started again, and forgets why a bring of it failed: that
// bring was of the VM as it was, and the work it did not bring back is in play again.
func (s *server) clearVMKept(uid int64, vm, host store.SyncAgent) {
	failed := s.bringFailed(uid, vm.ID)
	_ = s.st.ClearVMKept(uid, vm.ID)
	if failed {
		name, _, _ := strings.Cut(vm.Host, ".")
		s.forgetBringFailure(uid, host.ID+"/"+name)
	}
}

// forgetBringFailure forgets why the item id did not come back; what did come back before is still waiting.
func (s *server) forgetBringFailure(uid int64, id string) {
	item, err := s.st.ProjectWorkItemFor(uid, id)
	if err != nil {
		return
	}
	if firstOf(item.Branch, item.Patch) == "" {
		_ = s.st.DeleteProjectWorkFor(uid, id)
		return
	}
	item.Failure = ""
	_ = s.st.PutProjectWorkFor(uid, item)
}

// refuseBring answers a bring by hand of the copied VM vmID that refused with sentence: copy_vm_running while
// something uses the VM (running is the caller's sentence), and copy_bring_failed once a bring was tried and failed,
// with the folder, so the person may choose to lose the work instead (mayLoseWork).
func (s *server) refuseBring(w http.ResponseWriter, uid int64, vmID, folder, sentence, running string) {
	code := "copy_not_brought"
	if sentence == running {
		code = "copy_vm_running"
	} else if s.bringFailed(uid, vmID) {
		code = "copy_bring_failed"
	}
	writeJSON(w, http.StatusConflict, map[string]string{"error": sentence, "message": sentence, "code": code, "folder": folder})
}

// mayLoseWork answers "" when the person may destroy the copied VM vmID, named name, whose work has not come back to
// folder, and lose that work: only once a bring of it was tried and failed, and never while something uses it
// (running is the caller's sentence then). The caller holds the project's claim.
func (s *server) mayLoseWork(uid int64, p store.FolderProject, vmID, name, folder, running string) string {
	if s.temporaryInUse(uid, p) || s.vmInUse(uid, p) {
		return running
	}
	if !s.bringFailed(uid, vmID) {
		return "reet has not tried to bring " + name + "'s work back to " + folder + " yet, so it will not lose it. Try again without losing the work: reet brings it back first."
	}
	return ""
}

// copyAway answers the refusal for removing or moving the project p while a copy of it has a reet microVM whose
// work has not come back to it: that work comes back to p's folder, and only there. It answers "" otherwise.
func (s *server) copyAway(uid int64, p store.FolderProject) (string, error) {
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return "", err
	}
	for _, c := range projects {
		if c.CopiedFrom != p.ID {
			continue
		}
		vm, host, onVM := s.vmHostOf(uid, c.Host)
		if !onVM {
			continue
		}
		name, _, _ := strings.Cut(vm.Host, ".")
		folder, err := s.copyFolderOf(uid, c, host.ID, name)
		if err != nil {
			return "", err
		}
		if folder != "" {
			return p.Name + " has a copy in a reet microVM. End its session first, so reet brings the work back here.", nil
		}
	}
	return "", nil
}

// putWorkFailure stores item, which says why no work came back, unless the item already stored for its VM says where
// its work landed: a bring whose VM's record could not then be marked gone or removed is asked again, and that later
// answer does not hide the work.
func (s *server) putWorkFailure(uid int64, item store.WorkItem) {
	prior, err := s.st.ProjectWorkItemFor(uid, item.Host+"/"+item.VM)
	if err == nil && prior.Branch == "" && prior.Patch == "" || errors.Is(err, store.ErrProjectWorkNotFound) {
		_ = s.st.PutProjectWorkFor(uid, item)
	}
}

// copyFolderOf is the folder that the copy in p's VM (named name, on host) still has to bring its work back to: ""
// for a project that is not a copy, for a copy whose work has already landed (its item names a branch or a patch),
// and for one whose project is gone or on another machine, as there is nowhere to bring that work.
func (s *server) copyFolderOf(uid int64, p store.FolderProject, host, name string) (string, error) {
	if p.CopiedFrom == "" {
		return "", nil
	}
	like, err := s.st.FolderProjectFor(uid, p.CopiedFrom)
	if errors.Is(err, store.ErrFolderProjectNotFound) || err == nil && like.Host != host {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// A VM that runs again since its work landed has more to bring: one that landed and stayed is called kept.
	if vm, _, onVM := s.vmHostOf(uid, p.Host); onVM && vm.KeptAt == 0 {
		return like.Dir, nil
	}
	landed, err := s.workLanded(uid, host, name)
	if err != nil || landed != "" {
		return "", err
	}
	return like.Dir, nil
}

// workLanded is the branch or patch that the work of host's VM name came back as, "" while none has, or while a later
// bring of it failed: then the VM holds more than came back.
func (s *server) workLanded(uid int64, host, name string) (string, error) {
	item, err := s.st.ProjectWorkItemFor(uid, host+"/"+name)
	if errors.Is(err, store.ErrProjectWorkNotFound) || err == nil && item.Failure != "" {
		return "", nil
	}
	return firstOf(item.Branch, item.Patch), err
}

// copiesAway names the VMs of the machines ids whose work has not come back to the folder it was copied from, each
// with that folder, "" when there is none: removing the machine would lose that work.
func (s *server) copiesAway(uid int64, ids []string) (string, error) {
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		return "", err
	}
	var away []string
	for _, p := range projects {
		vm, host, onVM := s.vmHostOf(uid, p.Host)
		if !onVM || !slices.Contains(ids, host.ID) && !slices.Contains(ids, vm.ID) {
			continue
		}
		name, _, _ := strings.Cut(vm.Host, ".")
		folder, err := s.copyFolderOf(uid, p, host.ID, name)
		if err != nil {
			return "", err
		}
		if folder != "" {
			away = append(away, name+" ("+folder+")")
		}
	}
	return strings.Join(away, ", "), nil
}

// refuseLosingCopies answers the removal of the machines ids while a VM of theirs holds work that has not come back,
// unless the person chose to lose it. It reports whether it answered.
func (s *server) refuseLosingCopies(w http.ResponseWriter, uid int64, ids []string, lose bool) bool {
	if lose {
		return false
	}
	away, err := s.copiesAway(uid, ids)
	if err != nil {
		writeErr(w, 500, "reet could not read its projects just now, so nothing was removed. Try again.")
		return true
	}
	if away == "" {
		return false
	}
	writeErrCode(w, http.StatusConflict, "copy_not_brought", "", "Work in a reet microVM has not come back to its folder: "+away+". Destroy the VM on Machines first, so reet brings it back, or remove the machine there and lose that work.", "")
	return true
}

// auditBring records a copied VM that its host destroyed once its work came back, with where the work is.
func (s *server) auditBring(uid int64, p store.FolderProject, vm, host store.SyncAgent, name string, item store.WorkItem) {
	names, _ := s.machineNames(uid)
	detail := folderAuditDetail(p, names)
	detail["agent"], detail["vm"], detail["host"], detail["copiedFrom"] = vm.ID, name, host.Host, p.CopiedFrom
	detail["branch"], detail["patch"], detail["files"] = item.Branch, item.Patch, item.Files
	s.event(uid, "system", "vm-bring", "", detail)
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
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	detail := folderAuditDetail(kept, names)
	detail["kept"] = true
	s.event(uid, eventSource(r), "project-keep", "", detail)
	writeJSON(w, http.StatusOK, viewFolderProject(kept, names, vms))
}
