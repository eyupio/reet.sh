package api

import (
	"net/http"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// machineSessionStart is POST /api/v2/sync/sessions, reet agent session start: a machine starts a session on itself,
// in a reet microVM unless it asks for the machine, through the controller's one start (session_starts.go). Only the
// machine's own id and secret open it, never a VM's. A start answers at once, and the command posts the same request
// id again until it has started or failed.
func (s *server) machineSessionStart(w http.ResponseWriter, r *http.Request) {
	machine, ok := authenticatedMachine(r)
	if !ok {
		writeErr(w, http.StatusForbidden, "Only an enrolled machine can start a session this way, with its own id and secret. A machine enrolled with a personal token cannot: run reet agent enroll --again on it with a code from Machines, Add a machine.")
		return
	}
	var in struct {
		RequestID, Project, Folder, Repo, Agent, Prompt, From string
		OnMachine, Again                                      bool // Again: the command asking after its first post
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	refuse := func(sentence string) { writeErr(w, http.StatusUnprocessableEntity, sentence) }
	if in.Again && !s.startKnown(uid, in.RequestID) {
		// Starts are held in memory: one a restart lost is never planned afresh, or a second VM would be made.
		refuse("reet restarted while the session was starting. Look for it under Sessions, or run the command again.")
		return
	}
	in.Project = strings.TrimSpace(in.Project)
	start := sessionStartInput{RequestID: in.RequestID, Machine: machine.ID, Folder: in.Folder, Repo: in.Repo,
		Tool: in.Agent, Prompt: in.Prompt, From: in.From, By: "machine", ReadOnly: in.Again}
	if in.OnMachine {
		start.Where = "machine"
	}
	if in.Project != "" && !in.Again {
		projects, err := s.st.ListFolderProjectsFor(uid)
		if err != nil {
			refuse(folderRefusal(err, "").sentence + " Nothing was started.")
			return
		}
		// An account's project names are unique by their lower case, as the store keys them. One on another
		// machine is refused by the start, which says where it is.
		for _, p := range projects {
			if strings.ToLower(p.Name) == strings.ToLower(in.Project) {
				start.ProjectID = p.ID
			}
		}
		if start.ProjectID == "" {
			refuse("No project of yours is called " + in.Project + ". Nothing was started.")
			return
		}
	}
	st, err := s.startAgentSession(uid, start)
	if err != nil {
		refuse(err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st)
}

// machineSessionList is POST /api/v2/sync/sessions/list, reet agent session list: the account's sessions that have not
// ended on this machine and in its reet microVMs, newest first. Only the machine's own id and secret open it.
func (s *server) machineSessionList(w http.ResponseWriter, r *http.Request) {
	machine, ok := authenticatedMachine(r)
	if !ok {
		writeErr(w, http.StatusForbidden, "Only an enrolled machine can list its sessions this way, with its own id and secret.")
		return
	}
	uid := s.uid(r)
	sessions, hosts, err := s.machineLiveSessions(uid, machine)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "reet could not read the sessions just now. Try again.")
		return
	}
	out := []map[string]any{}
	for _, one := range sessions {
		out = append(out, map[string]any{"id": one.ID, "title": one.Title, "agent": one.Tool, "state": one.State,
			"host": hosts[one.AgentID], "vm": one.AgentID != machine.ID, "createdAt": one.CreatedAt})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// machineSessionEnd is POST /api/v2/sync/sessions/end, reet agent session end: it ends one of the sessions the list
// gives, named by its id or the start of it, as the browser's End does. A worktree with changes is kept, as there.
func (s *server) machineSessionEnd(w http.ResponseWriter, r *http.Request) {
	machine, ok := authenticatedMachine(r)
	if !ok {
		writeErr(w, http.StatusForbidden, "Only an enrolled machine can end its sessions this way, with its own id and secret.")
		return
	}
	var in struct{ ID string }
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	sessions, hosts, err := s.machineLiveSessions(uid, machine)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "reet could not read the sessions just now. Try again.")
		return
	}
	in.ID = strings.TrimSpace(in.ID)
	var found []store.TerminalSession
	for _, one := range sessions {
		if in.ID != "" && strings.HasPrefix(one.ID, in.ID) {
			found = append(found, one)
		}
	}
	switch {
	case len(found) == 0:
		writeErr(w, http.StatusNotFound, "No session that has not ended on "+machine.Host+" or its reet microVMs has the id "+in.ID+". reet agent session list shows them.")
		return
	case len(found) > 1:
		writeErr(w, http.StatusConflict, "More than one session starts with "+in.ID+". Give more of its id.")
		return
	}
	one := found[0]
	if _, err := s.terminals.End(r.Context(), uid, one.ID, cloneID(), false); err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": one.ID, "title": one.Title, "host": hosts[one.AgentID]})
}

// machineLiveSessions is the account's sessions that have not ended on the machine and in its VMs, and each one's
// host by its machine id.
func (s *server) machineLiveSessions(uid int64, machine store.SyncAgent) ([]store.TerminalSession, map[string]string, error) {
	hosts := map[string]string{machine.ID: machine.Host}
	vms, err := s.st.VMsOf(uid, machine.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, vm := range vms {
		hosts[vm.ID] = vm.Host
	}
	all, err := s.st.TerminalSessionsFor(uid)
	if err != nil {
		return nil, nil, err
	}
	live := []store.TerminalSession{}
	for _, one := range all {
		_, here := hosts[one.AgentID]
		if here && (one.State == terminalproto.Creating || one.State == terminalproto.Running || one.State == terminalproto.EndRequested) {
			live = append(live, one)
		}
	}
	return live, hosts, nil
}
