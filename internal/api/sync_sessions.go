package api

import (
	"net/http"
	"strings"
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
	if !decode(w, r, &in) {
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
