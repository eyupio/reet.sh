package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/agentupdate"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/syncproof"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) registerSyncControl(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/sync/skill-import", s.privateSkillAccess(s.machineSkillImport))
	mux.HandleFunc("POST /api/v2/sync/skill-import", s.privateSkillAccess(s.machineSkillImport))
	mux.HandleFunc("POST /api/v2/sync/content-observations/prepare", s.requireWriter(s.contentObservation))
	mux.HandleFunc("POST /api/v2/sync/content-observations", s.requireWriter(s.contentObservation))
	mux.HandleFunc("POST /api/v2/sync/agents/update", s.requireWriter(s.updateSyncAgent))
	mux.HandleFunc("POST /api/v2/sync/agents/update/stage", s.requireWriter(s.reportUpdateStage))
	mux.HandleFunc("POST "+enrolPath, s.requireWriter(s.enrollSyncAgent))
	mux.HandleFunc("POST "+vmEnrolPath, s.requireWriter(s.createVMEnrolCode))
	mux.HandleFunc("POST /api/v2/sync/sessions", s.requireWriter(s.machineSessionStart))
	mux.HandleFunc("POST /api/v2/sync/sessions/list", s.requireWriter(s.machineSessionList))
	mux.HandleFunc("POST /api/v2/sync/sessions/end", s.requireWriter(s.machineSessionEnd))
	mux.HandleFunc("POST /api/v2/sync/enrol-codes", s.browserOnly("create enrolment codes", "enrolment codes require accounts mode", s.requireWriter(s.createEnrolCode)))
	mux.HandleFunc("PATCH /api/v2/sync/agents", s.requireWriter(s.controlSyncAgent))
	mux.HandleFunc("PATCH /api/v2/sync/jobs", s.requireWriter(s.controlSyncJob))
	mux.HandleFunc("POST /api/v2/sync/poll", s.requireWriter(s.pollSyncAgent))
	mux.HandleFunc("POST /api/v2/sync/result", s.requireWriter(s.finishSyncJob))
	mux.HandleFunc("POST /api/v2/sync/identity", s.requireWriter(s.syncIdentity))
	mux.HandleFunc("POST "+syncproof.Path, s.syncAgentProof)
	mux.HandleFunc("POST /api/v2/sync/private", s.requireWriter(s.privateBootstrap))
	s.registerRemoteImports(mux)
	s.registerSkillReconcile(mux)
	// The plan, preview and approve sync is gone. A page or an older agent
	// that still asks for it is told so plainly, rather than with a bare 404.
	for _, route := range []string{
		"GET /api/v2/sync/candidates", "POST /api/v2/sync/library", "POST /api/v2/sync/library/dedupe",
		"POST /api/v2/sync/source-conflicts/resolve", "PUT /api/v2/sync/desired", "POST /api/v2/sync/reconcile",
		"POST /api/v2/sync/adopt", "POST /api/v2/sync/run", "POST /api/v2/sync/jobs/stage", "POST /api/v2/sync/from-machine",
		"PUT /api/v2/sync", "DELETE /api/v2/sync", "POST /api/v2/sync/jobs",
		"PUT /api/v2/library/selections", "GET /api/v2/library/selections/{target}", "POST /api/v2/library/{item}/difference",
		"POST /api/v2/library/deployment-intent", "POST /api/v2/library/install-evidence", "POST /api/v2/library/deletion-observed",
		"POST /api/v2/library/restore-receipt", "POST /api/v2/library/bases", "POST /api/v2/library/protocol",
		"POST /api/v2/library/edits", "POST /api/v2/library/locations", "POST /api/v2/library/locations/content",
		"/api/v2/skill-content-targets", "/api/v2/skill-content-targets/{id}",
		"/api/v2/skill-content-previews", "/api/v2/skill-content-previews/{id}", "/api/v2/skill-content-previews/{id}/{action...}",
		"/api/v2/skill-content-receipts", "/api/v2/skill-content-receipts/{id}", "/api/v2/sync/skill-content-preview/{action}",
		"GET /api/skill/ignore", "DELETE /api/skill/ignore", "GET /api/ignored",
	} {
		mux.HandleFunc(route, syncEngineRemoved)
	}
}

// syncEngineRemoved answers a route of the removed job-based sync.
func syncEngineRemoved(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, http.StatusGone, "This was part of the old sync, which is gone: machines that follow your library keep up by themselves. Make a skill Active or Archived on the Skills page, and see each machine on the Sync page.")
}
func (s *server) updateSyncAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if _, err := s.st.QueueAgentUpdate(s.uid(r), in.ID, in.Version); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.eventRequest(r, "sync-agent-update", "", map[string]string{"agent": in.ID, "version": in.Version})
	s.syncState(w, r)
}
func (s *server) enrollSyncAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Host    string `json:"host"`
		Version string `json:"version"`
		Commit  string `json:"commit"`
		// Replaces is the id of the enrolled machine a code may enrol again in place.
		Replaces string `json:"replaces"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	uid, via := s.uid(r), store.EnrolledOpen
	var a store.SyncAgent
	var secret string
	var err error
	if code, ok := r.Context().Value(enrolCodeKey{}).(string); ok {
		var replaced bool
		via = store.EnrolledByCode
		uid, a, secret, replaced, err = s.st.EnrolWithCode(auth.HashToken(code), in.Host, in.Version, in.Commit, in.Replaces)
		if errors.Is(err, store.ErrEnrolCodeInvalid) {
			writeErr(w, 401, badEnrolCode)
			return
		}
		if err == nil && replaced {
			// Its old secret no longer works; neither do connections made with it.
			s.terminals.Revoke(uid, a.ID)
		}
	} else {
		switch {
		case usedAPIToken(r):
			via = store.EnrolledByToken
		case s.authMode == AuthAccounts:
			via = store.EnrolledBySession
		}
		a, secret, err = s.st.EnrollSyncAgentVia(uid, in.Host, in.Version, in.Commit, via)
	}
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	detail := map[string]string{"agent": a.ID, "host": a.Host, "via": via}
	if a.ParentID != "" {
		detail["parent"] = a.ParentID // a VM, enrolled by its host
	}
	s.event(uid, eventSource(r), "machine-enrol", "", detail)
	writeJSON(w, 201, map[string]any{"agent": a, "secret": secret})
}

var vmAccessWords = accessWords{
	accounts:  "Destroying a VM needs an account signed in through the browser.",
	signedOut: "Sign in to destroy a VM.",
	readOnly:  "This account is read-only, so it can't destroy a VM.",
}

var vmStartAccessWords = accessWords{
	accounts:  "Starting a VM needs an account signed in through the browser.",
	signedOut: "Sign in to start a VM.",
	readOnly:  "This account is read-only, so it can't start a VM.",
}

var vmTemplateAccessWords = accessWords{
	accounts:  "Making a template again needs an account signed in through the browser.",
	signedOut: "Sign in to make a template again.",
	readOnly:  "This account is read-only, so it can't make a template again.",
}

var vmLimitsAccessWords = accessWords{
	accounts:  "Changing a machine's VM limits needs an account signed in through the browser.",
	signedOut: "Sign in to change a machine's VM limits.",
	readOnly:  "This account is read-only, so it can't change a machine's VM limits.",
}

func (s *server) controlSyncAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Action  string
		DiscardWork bool `json:"discard_work"`
		// Unused has a destroy leave a VM that something uses.
		Unused bool `json:"unused"`
		// Limits are the VM limits to change; one left out stays as it is.
		Limits terminalproto.VMLimits `json:"limits"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if in.Action == "destroy" {
		// It makes a machine act, so it takes what a terminal takes: a signed-in browser, not a token.
		s.featureAccess(vmAccessWords, func(w http.ResponseWriter, r *http.Request) { s.destroyVM(w, r, in.ID, in.DiscardWork, in.Unused) })(w, r)
		return
	}
	if in.Action == "start" {
		s.featureAccess(vmStartAccessWords, func(w http.ResponseWriter, r *http.Request) { s.startVMAgain(w, r, in.ID) })(w, r)
		return
	}
	if in.Action == "template" {
		s.featureAccess(vmTemplateAccessWords, func(w http.ResponseWriter, r *http.Request) { s.rebuildVMTemplate(w, r, in.ID) })(w, r)
		return
	}
	if in.Action == "limits" {
		s.featureAccess(vmLimitsAccessWords, func(w http.ResponseWriter, r *http.Request) { s.setVMLimits(w, r, in.ID, in.Limits) })(w, r)
		return
	}
	// The host is read before the change, as a revoke deletes the row. An id that is not one of this
	// account's machines changes nothing, so it leaves no record.
	host, mine := "", false
	if agents, err := s.st.SyncAgentsWithVMsFor(s.uid(r)); err == nil {
		for _, a := range agents {
			if a.ID == in.ID {
				host, mine = a.Host, true
			}
		}
	}
	if in.Action == "revoke" && s.refuseLosingCopies(w, s.uid(r), []string{in.ID}, in.DiscardWork) {
		return
	}
	// A host's VMs are removed with it; their connections are cut below, as its own are. The removal names
	// them itself, so a VM enrolled a moment before it is cut too.
	var removed []string
	var err error
	left := ""
	if in.Action == "revoke" {
		var release func()
		left, release = s.clearMachineVariables(s.uid(r), eventSource(r), []string{in.ID})
		defer release()
		removed, err = s.st.RevokeSyncAgent(s.uid(r), in.ID)
	} else {
		err = s.st.ControlSyncAgent(s.uid(r), in.ID, in.Action)
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if mine {
		detail := map[string]string{"agent": in.ID, "host": host, "action": in.Action}
		if left != "" {
			detail["message"] = left // The page that would say it may be closed by now.
		}
		s.eventRequest(r, "sync-agent-control", "", detail)
	}
	if in.Action == "revoke" {
		s.terminals.Revoke(s.uid(r), in.ID)
		for _, id := range removed {
			s.terminals.Revoke(s.uid(r), id)
		}
	}
	s.syncStateSaying(w, r, left)
}

// vmHostOf is the account's VM with that id and the machine it runs on. ok
// is false for a machine, for a VM that was destroyed, and for an id that is
// not the account's.
func (s *server) vmHostOf(uid int64, id string) (vm, host store.SyncAgent, ok bool) {
	agents, _ := s.st.SyncAgentsWithVMsFor(uid)
	for _, a := range agents {
		if a.ID == id && a.GoneAt == 0 {
			vm = a
		}
	}
	for _, a := range agents {
		if vm.ParentID != "" && a.ID == vm.ParentID {
			host = a
		}
	}
	return vm, host, host.ID != ""
}

// destroyVM has a VM's host delete it, disk and all, and then marks its record
// gone, or forgets it when no session of it is left to read. That happens
// only when the host says the VM is gone: a record with no VM is
// harmless and can be asked about again, and a VM with no record could be
// removed by nobody from here. With discard, the person chose to lose the work of a copy that a bring failed to bring
// back (mayLoseWork). With unused, a VM that something uses is left, and nothing starts on it meanwhile.
func (s *server) destroyVM(w http.ResponseWriter, r *http.Request, id string, discard, unused bool) {
	uid := s.uid(r)
	vm, host, ok := s.vmHostOf(uid, id)
	if !ok {
		writeErr(w, 400, "Only a VM can be destroyed from here.")
		return
	}
	if unused {
		defer endingVM(id)()
		used, err := s.vmCameIntoUse(uid, id)
		if err != nil {
			writeErr(w, 500, "reet could not read what uses it just now, so nothing was destroyed. Try again.")
			return
		}
		if used != "" {
			writeErr(w, 409, used)
			return
		}
	}
	// A VM is named NAME.HOST, and its host knows it as NAME.
	name, _, _ := strings.Cut(vm.Host, ".")
	// A VM that holds a copy of a project's folder is ended by bringing its work back first, never by destroying it.
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		writeErr(w, 500, "reet could not read its projects just now, so nothing was destroyed. Try again.")
		return
	}
	lost := "" // the folder whose work the person chose to lose
	for _, p := range projects {
		if p.Host != id {
			continue
		}
		folder, err := s.copyFolderOf(uid, p, host.ID, name)
		if err != nil {
			writeErr(w, 500, "reet could not read its projects just now, so nothing was destroyed. Try again.")
			return
		}
		if folder == "" {
			continue
		}
		running := "End its session first: reet brings the work back to " + folder + ", then removes the VM."
		if discard {
			if !claimTemporary(uid, p) {
				writeErr(w, 409, sentenceTemporaryRemoving)
				return
			}
			defer releaseTemporary(uid, p.ID)
			if sentence := s.mayLoseWork(uid, p, vm.ID, name, folder, running); sentence != "" {
				writeErr(w, 409, sentence)
				return
			}
			lost = folder
			continue
		}
		if sentence := s.bringByHand(uid, p, vm, host, folder, running); sentence != "" {
			s.refuseBring(w, uid, vm.ID, folder, sentence, running)
			return
		}
		if _, _, still := s.vmHostOf(uid, id); !still {
			// Its host destroyed it once the work had landed.
			s.eventRequest(r, "vm-destroy", "", map[string]string{"agent": id, "vm": name, "host": host.Host})
			s.syncState(w, r)
			return
		}
	}
	if sentence := s.removeVM(uid, id, name, host); sentence != "" {
		writeErr(w, 409, sentence)
		return
	}
	detail := map[string]string{"agent": id, "vm": name, "host": host.Host}
	if lost != "" {
		s.forgetBringFailure(uid, host.ID+"/"+name)
		detail["lostWork"] = lost
	}
	s.eventRequest(r, "vm-destroy", "", detail)
	s.syncState(w, r)
}

// removeVM asks host to destroy its VM name and, when the host says it is
// gone, marks the VM's record gone (id, which may be empty when none was
// found) and cuts its connection. What its sessions said stays readable. It returns nothing then, and otherwise the
// sentence that says why the VM is still there.
func (s *server) removeVM(uid int64, id, name string, host store.SyncAgent) string {
	byHand := " Run reet agent vm destroy " + name + " --confirm on it."
	cannot := host.Host + " cannot destroy a VM from here: its reet is from before this, or terminal access is off on it." + byHand
	unknown := host.Host + " did not answer in time, so " + name + " may or may not be gone. Try again."
	offline := host.Host + " is not connected, so " + name + " cannot be destroyed from here. Connect it, or run reet agent vm destroy " + name + " --confirm on it."
	if s.terminals == nil {
		return offline
	}
	if id != "" {
		defer endingVM(id)()
	}
	// Not a request's: a browser that leaves does not stop the machine, and the record must follow the VM.
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.VMEndCallTimeout)
	defer cancel()
	result, err := s.terminals.EndVM(ctx, uid, host.ID, terminalproto.VMEnd{Name: name})
	switch {
	case errors.Is(err, terminalbroker.ErrLocked):
		return host.Host + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrVMEndUnsupported):
		return cannot
	case terminalbroker.Unheard(err):
		// Asked, and not heard from: this call's own limit is the request's.
		return unknown
	case err != nil:
		return offline
	case result.Reason == terminalproto.VMMakeDenied:
		return cannot
	case result.Reason == terminalproto.VMMakeBusy:
		return host.Host + " is busy with another VM. Try again in a moment."
	case result.Reason == terminalproto.VMMakeFailed:
		return host.Host + " could not destroy " + name + ". " + result.Detail
	case result.Reason != "":
		return unknown
	}
	return s.vmGone(uid, id)
}

// vmGone records that its host destroyed the VM id (empty when no record was found): its record is marked gone and
// its connection cut. It returns why that could not be recorded, or nothing.
func (s *server) vmGone(uid int64, id string) string {
	if id == "" {
		return ""
	}
	// With no record left, somebody else's destroy of it was recorded first.
	if err := s.st.MarkVMGone(uid, id); err != nil && !errors.Is(err, store.ErrUnknownMachine) {
		return err.Error()
	}
	vmUsed(id)
	s.terminals.Revoke(uid, id)
	return ""
}

// startVMAgain has a kept VM's host start it, and then calls it kept no longer. Its own agent connects by itself
// once it runs.
func (s *server) startVMAgain(w http.ResponseWriter, r *http.Request, id string) {
	uid := s.uid(r)
	vm, host, ok := s.vmHostOf(uid, id)
	// One that answers runs. One that does not may be down without being called kept: its machine was restarted, say.
	// Its host answers at once for a VM that runs after all.
	if !ok || vm.KeptAt == 0 && s.terminals.Ready(uid, id) {
		writeErr(w, 400, "Only a VM that is shut down can be started again from here.")
		return
	}
	name, _, _ := strings.Cut(vm.Host, ".")
	if sentence := s.workIsBack(uid, name, host); sentence != "" {
		writeErr(w, 409, sentence)
		return
	}
	if _, sentence := s.startKeptVM(r.Context(), uid, vm, host); sentence != "" {
		writeErr(w, 409, sentence)
		return
	}
	s.clearVMKept(uid, vm, host)
	s.vmStartedAgain(uid, id, time.Now())
	s.eventRequest(r, "vm-start", "", map[string]string{"agent": id, "vm": name, "host": host.Host})
	s.syncState(w, r)
}

// wakeKeptVM is for a session asked for on a kept VM: it has the VM started again, waits for the VM's own
// agent to connect and only then calls it kept no longer, so the session can go on. It answers "" at once for anything that is not a kept VM, "" when
// the VM is back, and otherwise the sentence that says why the session cannot start yet, with a code where it is the project's variables.
func (s *server) wakeKeptVM(ctx context.Context, uid int64, id string) (code, sentence string) {
	// One wake of a VM at a time: the second asker finds it back, and the host is asked once.
	lock, _ := s.vmWakes.LoadOrStore(id, make(chan struct{}, 1))
	select {
	case lock.(chan struct{}) <- struct{}{}:
		defer func() { <-lock.(chan struct{}) }()
	case <-ctx.Done():
		return "", "The VM was still being started when this gave up. Try again in a moment."
	}
	vm, host, ok := s.vmHostOf(uid, id)
	if !ok || vm.KeptAt == 0 {
		return "", ""
	}
	name, _, _ := strings.Cut(vm.Host, ".")
	if sentence := s.workIsBack(uid, name, host); sentence != "" {
		return "", sentence
	}
	if code, sentence := s.startKeptVM(ctx, uid, vm, host); sentence != "" {
		return code, sentence
	}
	// It is called kept until it is back: asking again then asks the host again, which answers at once for a VM
	// that runs, and Machines still offers to start it.
	deadline := time.Now().Add(vmConnectWait)
	for !s.terminals.Ready(uid, id) {
		if !time.Now().Before(deadline) || ctx.Err() != nil || s.baseContext().Err() != nil {
			return "", name + " was started again on " + host.Host + " and has not connected yet. Try again in a moment."
		}
		select {
		case <-ctx.Done():
		case <-time.After(vmLookEvery):
		}
	}
	s.clearVMKept(uid, vm, host)
	vmUsed(id)
	s.event(uid, "ui", "vm-start", "", map[string]string{"agent": id, "vm": name, "host": host.Host, "because": "a session was started on it"})
	return "", ""
}

// vmWaking reports whether the kept VM id is being started again for a session.
func (s *server) vmWaking(id string) bool {
	lock, ok := s.vmWakes.Load(id)
	return ok && len(lock.(chan struct{})) > 0
}

// workIsBack is why host's VM name is not started again: its work came back, and what is done there next would not
// come back beside it.
func (s *server) workIsBack(uid int64, name string, host store.SyncAgent) string {
	at, err := s.workLanded(uid, host.ID, name)
	if err != nil {
		return "reet could not read its projects just now, so " + name + " was not started. Try again."
	}
	if at == "" {
		return ""
	}
	return name + "'s work already came back as " + at + ", so it is not started again. Destroy it on Machines, and start another from that work."
}

// startKeptVM asks host to start its VM vm, which it kept, and waits its turn on a busy one while ctx lasts. It returns nothing when the host says the VM runs,
// and otherwise the sentence that says why it may not, with a code as wakeKeptVM.
func (s *server) startKeptVM(asked context.Context, uid int64, vm, host store.SyncAgent) (code, sentence string) {
	name, _, _ := strings.Cut(vm.Host, ".")
	command := "reet agent vm start " + name
	byHand := command + " on it."
	cannot := host.Host + " cannot start a VM from here: its reet is from before this, VMs are off on it, or terminal access is off. Run " + byHand
	unknown := host.Host + " did not answer in time, so " + name + " may or may not be running. Try again."
	offline := host.Host + " is not connected, so " + name + " cannot be started from here. Connect it, or run " + byHand
	if s.terminals == nil {
		return "", offline
	}
	var result terminalproto.VMMakeResult
	var err error
	s.untilNotBusy(s.baseContext(), func() bool {
		// Not a request's: a browser that leaves does not stop the machine. Each has a time of its own.
		req := terminalproto.VMMake{Name: name, Again: true}
		if req.Project, req.VarNames, err = s.terminals.VMVarsAgain(s.baseContext(), uid, vm.ID); err == nil {
			result, err = s.terminals.MakeVM(s.baseContext(), uid, host.ID, req)
		}
		return err == nil && result.Reason == terminalproto.VMMakeBusy && asked.Err() == nil
	})
	var noVars *terminalbroker.ProjectVarsError
	switch {
	case errors.Is(err, terminalbroker.ErrProjectVarsUnsupported):
		// Its disk may hold work that is nowhere else, and that reet starts it by hand without them.
		return "project_variables", err.Error() + " For work that is still in " + name + ", go to " + host.Host + " and run " + command + "."
	case errors.As(err, &noVars):
		return "project_variables", noVars.Sentence
	case errors.Is(err, terminalbroker.ErrLocked):
		return "", host.Host + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrReadOnly):
		return "", sentenceReadOnlyNow
	case errors.Is(err, terminalbroker.ErrVMMakeUnsupported):
		return "", cannot
	case terminalbroker.Unheard(err):
		return "", unknown
	case err != nil:
		return "", offline
	case result.Reason == terminalproto.VMMakeDenied:
		return "", cannot
	case result.Reason == terminalproto.VMMakeBusy:
		return "", host.Host + " is busy with another VM. Try again in a moment."
	case result.Reason == terminalproto.VMMakeFailed:
		return "", host.Host + " could not start " + name + ". " + result.Detail
	case result.Reason != "":
		return "", unknown
	}
	return "", ""
}

// goneVM is the sentence for a machine that is a destroyed VM, and "" for
// any other. Nothing can run on one again: its disk and its secret are gone.
func (s *server) goneVM(uid int64, agentID string) string {
	agents, _ := s.st.SyncAgentsWithVMsFor(uid)
	for _, a := range agents {
		if a.ID == agentID && a.GoneAt > 0 {
			return a.Host + " was destroyed, so nothing can start on it. What its sessions said is still here to read."
		}
	}
	return ""
}

// agentEnrolled reports whether the account still has an enrolment record for agentID.
func (s *server) agentEnrolled(uid int64, agentID string) bool {
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return true
	}
	for _, a := range agents {
		if a.ID == agentID {
			return true
		}
	}
	return false
}

// controlSyncJob cancels a job that has not started.
func (s *server) controlSyncJob(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Action string }
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if err := s.st.ControlSyncJob(s.uid(r), in.ID, in.Action); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	s.syncState(w, r)
}
func (s *server) agentIdentity(w http.ResponseWriter, r *http.Request) (store.SyncAgent, bool) {
	a, err := s.st.AuthenticateSyncAgentBuild(s.uid(r), r.Header.Get("X-Reet-Agent"), r.Header.Get("X-Reet-Agent-Key"), r.Header.Get("X-Reet-Version"), r.Header.Get("X-Reet-Commit"))
	if err != nil {
		refuseMachine(w, err)
		return a, false
	}
	return a, true
}

// refuseMachine answers a failed check of a machine's secret. Only a refusal is final for the
// machine (an agent drops its durable result on a 403), so a storage failure is a 500 that says
// nothing about the database, and the machine tries again.
func refuseMachine(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrUnknownMachine) {
		writeErr(w, 403, "machine enrollment is missing or revoked")
		return
	}
	writeErr(w, 500, "Could not check this machine's enrollment. It will try again.")
}
func (s *server) syncIdentity(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentIdentity(w, r)
	if ok {
		writeJSON(w, 200, a)
	}
}

// autoUpdateCooldown keeps a failed, rolled-back or ineffective update from
// being queued on every poll. A successful update usually makes the agent
// current, so the wait costs nothing there; it only matters when the machine
// still reports the old build afterwards.
const autoUpdateCooldown = time.Hour

func (s *server) maybeAutoUpdateAgent(r *http.Request, a store.SyncAgent) {
	unavailable := !a.AutoUpdate || a.Paused
	if s.releases == nil || unavailable {
		return
	}
	target, update := agentupdate.UpdateTarget(a.Version, a.Commit, s.releases.Info(r.Context()))
	if !update {
		return
	}
	recent, err := s.st.AgentUpdateSettledSince(s.uid(r), a.ID, time.Now().Add(-autoUpdateCooldown).UnixMilli())
	if err != nil || recent {
		return
	}
	if _, err = s.st.QueueAgentUpdate(s.uid(r), a.ID, target); err == nil {
		s.eventRequest(r, "sync-agent-auto-update", "", map[string]string{"agent": a.ID, "version": target, "commit": a.Commit})
	}
}

// reportUpdateStage lets the enrolled agent narrate its own update. The
// controller keeps the timeline the person watches; it never supplies the
// binary or its stages' outcome.
func (s *server) reportUpdateStage(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	var in struct{ ID, Stage, Detail string }
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if err := s.st.SetAgentUpdateStage(s.uid(r), a.ID, in.ID, in.Stage, in.Detail); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// pollSyncAgent answers a machine's poll. A machine below the skills
// protocol is told it needs an update (its agent's skillsState) and gets no
// skill work: only its update jobs and scans.
func (s *server) pollSyncAgent(w http.ResponseWriter, r *http.Request) {
	a, ok := s.skillsAgentIdentity(w, r)
	if !ok {
		return
	}
	s.pollSkillsAgent(w, r, a)
}

// finishJobBodyLimit is the largest job result a machine may send.
const finishJobBodyLimit = 16 << 20

func (s *server) finishSyncJob(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	// An older agent finishing an engine job it ran before the upgrade sends
	// that job's whole plan beside its status. The cap is the one the old
	// route had, so such a result is read and refused (409, which the agent
	// drops) rather than called malformed; only the id, status and message
	// are kept.
	var in struct{ ID, Status, Message string }
	if !decodeAgentJSON(w, r, finishJobBodyLimit, &in, "Invalid or oversized job result.") {
		return
	}
	if err := s.st.FinishSyncJob(s.uid(r), a.ID, in.ID, in.Status, in.Message); err != nil {
		var refused store.SyncJobResultRefused
		if errors.As(err, &refused) {
			writeErr(w, 409, err.Error())
			return
		}
		// A storage or transaction failure may clear up; keep the agent's
		// durable result for another attempt instead of calling it a refusal.
		writeFault(w, "could not save that result", err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// syncAgentProof answers a machine that is deciding whether to trust this
// controller with its credentials, for `reet agent set-server`. It needs no
// credential, because it is asked before any is sent. The machine gives its id
// and a fresh nonce; the answer is an HMAC keyed by the stored hash of the
// machine's secret, which only a controller holding the machine's record can
// make. The id is not a secret (it is shown in the Machines page), the nonce is
// signed under a fixed label so it cannot be turned into another kind of
// signature, and the answer reveals neither the hash nor the secret.
//
// A machine of this release also says the address it dialled, and the proof is signed over this
// controller's own configured public address, never over what the caller says or the Host header:
// a server that only passes the request on to this one is then asked to sign for its own address,
// and refused. A controller with no public address cannot say which it is, so it answers that
// instead. A request that names no address, from an older machine, gets the unbound proof it
// checks; that form can be relayed, which is the reason a current machine does not accept it.
func (s *server) syncAgentProof(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Nonce  string `json:"nonce"`
		Origin string `json:"origin"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.ID == "" || len(in.ID) > 128 || !syncproof.ValidNonce(in.Nonce) {
		writeErrCode(w, http.StatusBadRequest, "bad_proof_request", "", "Send the machine id and a nonce of 32 to 128 hex digits.", "")
		return
	}
	hash, ok, err := s.st.AgentSecretHash(in.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not read the machine record")
		return
	}
	if !ok {
		writeErrCode(w, http.StatusNotFound, "unknown_machine", "", "This controller has no record of that machine.", "")
		return
	}
	if in.Origin == "" {
		writeJSON(w, http.StatusOK, map[string]string{"proof": syncproof.Compute(hash, in.ID, in.Nonce)})
		return
	}
	own := syncproof.Origin(s.publicOrigin())
	if own == "" {
		writeErrCode(w, http.StatusConflict, "no_public_url", "", "This controller has no public URL set, so it cannot say which address it answers on. Set REET_PUBLIC_URL, or the public address in the admin settings.", "")
		return
	}
	if syncproof.Origin(in.Origin) != own {
		writeErrCode(w, http.StatusConflict, "wrong_address", "", "This controller is not set up to answer on that address.", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"proof": syncproof.ComputeBound(hash, in.ID, in.Nonce, own)})
}

// rebuildVMTemplate has a machine make its VM template again, with the agents it has, in the background. Its report
// says when that is done.
func (s *server) rebuildVMTemplate(w http.ResponseWriter, r *http.Request, id string) {
	uid := s.uid(r)
	var host store.SyncAgent
	agents, _ := s.st.SyncAgentsWithVMsFor(uid)
	for _, a := range agents {
		if a.ID == id && a.ParentID == "" && a.GoneAt == 0 {
			host = a
		}
	}
	if host.ID == "" {
		writeErr(w, 400, "Only a machine that hosts VMs has a template to make again.")
		return
	}
	byHand := " Run reet agent vm prepare on it."
	if s.terminals == nil {
		writeErr(w, 409, host.Host+" is not connected, so its template cannot be made again from here."+byHand)
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.VMTemplateCallTimeout)
	defer cancel()
	result, err := s.terminals.RebuildVMTemplate(ctx, uid, host.ID)
	sentence := ""
	switch {
	case errors.Is(err, terminalbroker.ErrLocked):
		sentence = host.Host + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrVMTemplateUnsupported), err == nil && result.Reason == terminalproto.VMMakeDenied:
		sentence = host.Host + " cannot make its template again from here: its reet is from before this, VMs are off on it, or terminal access is off." + byHand
	case terminalbroker.Unheard(err):
		sentence = host.Host + " did not answer in time. Try again."
	case err != nil:
		sentence = host.Host + " is not connected, so its template cannot be made again from here." + byHand
	case result.Reason == terminalproto.VMMakeFailed:
		sentence = result.Detail
	case result.Reason != "":
		sentence = host.Host + " did not answer in time. Try again."
	}
	if sentence != "" {
		writeErr(w, 409, sentence)
		return
	}
	s.eventRequest(r, "vm-template", "", map[string]string{"agent": id, "host": host.Host})
	s.syncState(w, r)
}

// setVMLimits has a machine change its VM limits, as reet agent vm limits does on it. The machine decides what it can
// take; its next report says what it has.
func (s *server) setVMLimits(w http.ResponseWriter, r *http.Request, id string, limits terminalproto.VMLimits) {
	uid := s.uid(r)
	var host store.SyncAgent
	agents, _ := s.st.SyncAgentsWithVMsFor(uid)
	for _, a := range agents {
		if a.ID == id && a.ParentID == "" && a.GoneAt == 0 {
			host = a
		}
	}
	if host.ID == "" {
		writeErr(w, 400, "Only a machine that hosts VMs has VM limits to change.")
		return
	}
	byHand := " Run reet agent vm limits on it."
	if s.terminals == nil {
		writeErr(w, 409, host.Host+" is not connected, so its VM limits cannot be changed from here."+byHand)
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.VMLimitsCallTimeout)
	defer cancel()
	result, err := s.terminals.SetVMLimits(ctx, uid, host.ID, limits)
	sentence := ""
	switch {
	case errors.Is(err, terminalproto.ErrInvalid):
		writeErr(w, 400, "Give at least one limit, each a whole number above 0.")
		return
	case errors.Is(err, terminalbroker.ErrLocked):
		sentence = host.Host + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrVMLimitsUnsupported), err == nil && result.Reason == terminalproto.VMMakeDenied:
		sentence = host.Host + " cannot change its VM limits from here: its reet is from before this, VMs are off on it, or terminal access is off." + byHand
	case terminalbroker.Unheard(err):
		sentence = host.Host + " did not answer in time. Its limits may have changed all the same: look again in a minute."
	case err != nil:
		sentence = host.Host + " is not connected, so its VM limits cannot be changed from here." + byHand
	case result.Reason == terminalproto.VMMakeFailed:
		sentence = host.Host + " kept its VM limits: " + strings.TrimSuffix(result.Detail, ".") + "."
	case result.Reason != "":
		sentence = host.Host + " is busy. Try again."
	}
	if sentence != "" {
		writeErr(w, 409, sentence)
		return
	}
	detail := map[string]string{"agent": id, "host": host.Host}
	for name, value := range map[string]int{"vms": limits.MaxVMs, "cpus": limits.CPUs, "memory_mib": limits.MemoryMiB, "disk_gib": limits.DiskGiB} {
		if value != 0 {
			detail[name] = strconv.Itoa(value)
		}
	}
	s.eventRequest(r, "vm-limits", "", detail)
	s.syncState(w, r)
}
