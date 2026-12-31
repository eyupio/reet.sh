package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/agentupdate"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
)

func (s *server) syncState(w http.ResponseWriter, r *http.Request) { s.syncStateSaying(w, r, "") }

// syncStateSaying is syncState with a sentence about what was just done, where there is one.
func (s *server) syncStateSaying(w http.ResponseWriter, r *http.Request, message string) {
	envs, err := s.st.SyncEnvironmentsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read the machines", err)
		return
	}
	machines, err := s.st.GroupMachinesFor(s.uid(r), envs)
	if err != nil {
		writeFault(w, "could not read the machines", err)
		return
	}
	all, err := s.st.SyncAgentsWithVMsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read the machines", err)
		return
	}
	// VMs are listed apart, so that everything that reads the machines has none; Machines folds them under their host.
	agents, vms := []store.SyncAgent{}, []store.SyncAgent{}
	for _, a := range all {
		switch {
		case a.ParentID == "":
			agents = append(agents, a)
		case a.GoneAt == 0:
			// A destroyed VM's record is kept for its sessions' history; it is not a VM any more.
			vms = append(vms, a)
		}
	}
	for i := range agents {
		// What the machine last reported over its private connection.
		if c, e := s.st.RemoteCapabilitiesRawFor(s.uid(r), agents[i].ID); e == nil {
			agents[i].Locked, agents[i].LockedAt = c.Capabilities.Locked, c.Capabilities.LockedAt
		}
	}
	if s.authMode != AuthAccounts {
		// Without accounts there is no personal token to warn about.
		for i := range agents {
			agents[i].LegacyToken = false
		}
	}
	jobs, err := s.st.SyncJobsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read the machines", err)
		return
	}
	updateJobs, err := s.st.LatestUpdateJobsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read the machines", err)
		return
	}
	releases := agentupdate.Info{}
	if s.releases != nil {
		releases = s.releases.Info(r.Context())
	}
	answer := map[string]any{"agents": agents, "vms": vms, "jobs": jobs, "updateJobs": updateJobs, "environments": envs, "machines": machines, "releases": releases, "canWrite": s.currentUser(r).Role != "viewer"}
	if message != "" {
		answer["message"] = message
	}
	writeJSON(w, 200, answer)
}
func (s *server) forgetEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.st.ForgetEnvironmentFor(s.uid(r), id); err != nil {
		writeFault(w, "could not change the machines", err)
		return
	}
	s.eventRequest(r, "forget-environment", "", map[string]string{"environment": id})
	s.syncState(w, r)
}

func (s *server) mergeMachines(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	s.importMu.Lock()
	defer s.importMu.Unlock()
	if err := s.st.MergeMachinesFor(s.uid(r), in.From, in.To); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrMachineName) {
			code = http.StatusBadRequest
		}
		if errors.Is(err, store.ErrMergeTwoAgents) {
			// Coded so an MCP caller reads the sentence; the error text is what the web and the scanner read.
			writeErrCode(w, http.StatusConflict, "merge_two_agents", "", err.Error(), "")
			return
		}
		var refused store.MergeRefused
		if errors.As(err, &refused) {
			// An MCP caller reads only a coded error's text, so the refusal carries one.
			writeErrCode(w, http.StatusConflict, "merge_refused", "", err.Error(), "")
			return
		}
		writeErr(w, code, err.Error())
		return
	}
	s.eventRequest(r, "merge-machines", "", map[string]string{"from": in.From, "to": in.To})
	s.syncState(w, r)
}

// endMachineSessions asks the machine to end each live session of the given enrolments, so removing the machine does
// not leave them running there. A machine that is offline has no peer and is not waited for; what has not answered
// in 15 seconds is removed anyway. Errors are ignored: the removal goes ahead either way.
func (s *server) endMachineSessions(ctx context.Context, uid int64, agents []string) {
	if s.terminals == nil || len(agents) == 0 {
		return
	}
	sessions, err := s.st.LiveTerminalSessionIDsOn(uid, agents)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, id := range sessions {
		_, _ = s.terminals.End(ctx, uid, id, terminalbroker.ID())
	}
}

func (s *server) forgetMachine(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	uid := s.uid(r)
	ids, err := s.st.MachineAgentIDsFor(uid, host)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.refuseLosingCopies(w, uid, ids, r.URL.Query().Get("discard_work") == "1") {
		return
	}
	// A host's VMs are removed with it: their sessions are ended and their connections cut as its own are.
	for _, id := range slices.Clone(ids) {
		vms, _ := s.st.VMsOf(uid, id)
		for _, vm := range vms {
			ids = append(ids, vm.ID)
		}
	}
	// Before the import lock: the machine's answers must not wait behind an import.
	s.endMachineSessions(r.Context(), uid, ids)
	left, release := s.clearMachineVariables(uid, eventSource(r), ids)
	defer release()
	s.importMu.Lock()
	defer s.importMu.Unlock()
	removed, err := s.st.ForgetMachineFor(uid, host)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.terminals != nil {
		// What the removal itself deleted, so a VM enrolled since the list above was read is cut too.
		for _, id := range removed {
			s.terminals.Revoke(uid, id)
		}
	}
	detail := map[string]string{"host": host}
	if left != "" {
		detail["message"] = left // The page that would say it may be closed by now.
	}
	s.eventRequest(r, "forget-machine", "", detail)
	s.syncStateSaying(w, r, left)
}
