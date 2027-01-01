package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
)

// A project's variables (docs/superpowers/specs/2026-12-31-project-variables-design.md). A value is in the request that
// saves it and in one message to the project's machine, and nowhere else here: only names, sites and dates are stored.

// projectVariablesAccess lets in the project's owner from their own browser: no token of any kind.
func (s *server) projectVariablesAccess(next http.HandlerFunc) http.HandlerFunc {
	return s.browserOnly("change a project's variables", "Project variables need accounts.", s.requireWriter(s.folderProjectWrite(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.PathValue("id") == sharedVMID {
			s.sharedVMVariables(w, r)
			return
		}
		next(w, r)
	})))
}

// secretText is a value on its way to a machine. However it is printed, logged or encoded, it is not shown.
type secretText string

func (secretText) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, "[hidden]") }
func (secretText) MarshalJSON() ([]byte, error) { return []byte(`"[hidden]"`), nil }

type projectVariableInput struct {
	Value  secretText `json:"value"`
	Routes []string   `json:"routes"`
	Real   bool       `json:"real"`
}

// refusal checks the variable by the machine's own rules, so that what breaks them is answered at once.
func (in projectVariableInput) refusal(name string) *projectRefusal {
	if err := projectvars.CheckName(name); err != nil {
		return &projectRefusal{422, "invalid_name", "name", err.Error(), ""}
	}
	if !in.Real {
		if err := projectvars.CheckRoutes(in.Routes); err != nil {
			return &projectRefusal{422, "invalid_routes", "routes", err.Error(), ""}
		}
	}
	if err := projectvars.Check(projectvars.Variable{Name: name, Value: string(in.Value), Routes: in.Routes, Real: in.Real}); err != nil {
		if in.Real && len(in.Routes) > 0 {
			return &projectRefusal{422, "invalid_routes", "routes", err.Error(), ""}
		}
		return &projectRefusal{422, "invalid_value", "value", err.Error(), ""}
	}
	return nil
}

// projectLocks makes the changes to one project's variables, its removal and its move happen one at a time, while other
// projects go on. The zero value is ready.
type projectLocks struct {
	mu   sync.Mutex
	held map[string]*projectLock
}

type projectLock struct {
	sync.Mutex
	users int // holding it or waiting for it
}

// lock waits for the project's turn. A holder may wait for a machine, so never call it with temporaryGate or importMu held.
func (l *projectLocks) lock(uid int64, id string) (unlock func()) {
	key := temporaryKey(uid, id)
	l.mu.Lock()
	if l.held == nil {
		l.held = map[string]*projectLock{}
	}
	p := l.held[key]
	if p == nil {
		p = &projectLock{}
		l.held[key] = p
	}
	p.users++
	l.mu.Unlock()
	p.Lock()
	return func() {
		p.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		if p.users--; p.users == 0 {
			delete(l.held, key)
		}
	}
}

type projectVariableView struct {
	Name     string   `json:"name"`
	Routes   []string `json:"routes"`
	Real     bool     `json:"real"`
	SetAt    int64    `json:"setAt"`
	Removing bool     `json:"removing"`
}

// variableHolder is what still runs with a value the project no longer has.
type variableHolder struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// writeProjectVariables answers the project's variables, whether they can be changed now, and message where there is one.
func (s *server) writeProjectVariables(w http.ResponseWriter, uid int64, id, message string) {
	p, names, err := s.variablesProject(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	rows, err := s.st.ProjectVariablesFor(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	list, listed := []projectVariableView{}, map[string]bool{}
	for _, v := range rows {
		listed[v.Name] = listed[v.Name] || v.Host == p.Host
	}
	for _, v := range rows {
		// A machine the project has left may still have one to delete. It is shown unless the name is in use here.
		if v.Host != p.Host && listed[v.Name] {
			continue
		}
		listed[v.Name] = true
		list = append(list, projectVariableView{v.Name, append([]string{}, v.Routes...), v.Real, v.SetAt, v.Removing})
	}
	held, err := s.variableHolders(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	state, blocked := s.variablesState(uid, p, machineLabel(names, p.Host))
	answer := map[string]any{"variables": list, "state": state, "reason": "", "heldBy": held}
	refusedNames, refusedStarts := projectvars.Refused()
	answer["refused"], answer["most"] = map[string]any{"names": refusedNames, "starts": refusedStarts}, terminalproto.MaxProjectVars
	if blocked != nil {
		answer["reason"] = blocked.sentence
	}
	if message = strings.TrimSpace(message + " " + variablesLeftBehind(rows, p.Host, names)); message != "" {
		answer["message"] = message
	}
	writeJSON(w, http.StatusOK, answer)
}

// variableHolders lists what still runs, or may, with a value the project no longer has. The project may be gone.
func (s *server) variableHolders(uid int64, id string) ([]variableHolder, error) {
	held := []variableHolder{}
	sessions, err := s.st.SessionsHoldingOldVariablesFor(uid, id)
	if err != nil {
		return nil, err
	}
	for _, h := range sessions {
		held = append(held, variableHolder{"session", h.ID, h.Title})
	}
	vms, err := s.st.VMsHoldingOldVariablesFor(uid, id)
	if err != nil {
		return nil, err
	}
	for _, h := range vms {
		held = append(held, variableHolder{"vm", h.ID, h.Name})
	}
	return held, nil
}

// variablesStillHeld names what may go on using the variables of a project that was removed, after which no page lists
// it. "" is nothing.
func variablesStillHeld(held []variableHolder) (sentence string) {
	names := map[string][]string{}
	for _, h := range held {
		names[h.Kind] = append(names[h.Kind], h.Name)
	}
	if sessions := names["session"]; len(sessions) > 0 {
		sentence += " Sessions that still run with its variables, until you end them: " + strings.Join(sessions, ", ") + "."
	}
	if vms := names["vm"]; len(vms) > 0 {
		sentence += " reet microVMs that may still hold them, until you stop them: " + strings.Join(vms, ", ") + "."
	}
	return sentence
}

// variablesToEnterAgain names the variables that a project had on the machine it moved away from: a value never leaves the
// machine it was saved on. "" is none. In a microVM none can be saved.
func variablesToEnterAgain(rows []store.ProjectVariable, from, to string, toVM bool) string {
	var had []string
	for _, v := range rows {
		if v.Host == from && !v.Removing {
			had = append(had, v.Name)
		}
	}
	if len(had) == 0 {
		return ""
	}
	if toVM {
		return "Its variables did not move: " + strings.Join(had, ", ") + "."
	}
	return "Its variables did not move: enter " + strings.Join(had, ", ") + " again on " + to + "."
}

// variablesLeftBehind says which machines other than the project's own, host, still hold variables of it. "" is none.
func variablesLeftBehind(rows []store.ProjectVariable, host string, names map[string]string) string {
	var left []string
	for _, v := range rows {
		if machine := machineLabel(names, v.Host); v.Host != host && !slices.Contains(left, machine) {
			left = append(left, machine)
		}
	}
	switch len(left) {
	case 0:
		return ""
	case 1:
		return left[0] + " still holds variables of this project until reet can delete them there."
	}
	return strings.Join(left, " and ") + " still hold variables of this project until reet can delete them there."
}

func (s *server) variablesProject(uid int64, id string) (store.FolderProject, map[string]string, error) {
	p, err := s.st.FolderProjectFor(uid, id)
	if err != nil {
		return p, nil, err
	}
	names, err := s.machineNames(uid)
	return p, names, err
}

// variablesState is whether the project's variables can be changed now: ready, or why not with its refusal.
func (s *server) variablesState(uid int64, p store.FolderProject, machine string) (string, *projectRefusal) {
	if _, _, onVM := s.vmHostOf(uid, p.Host); onVM {
		return "vm", &projectRefusal{409, "variables_in_vm", "", "This project is in a reet microVM. Add variables to the project the microVM was made from.", ""}
	}
	if s.terminals == nil || !s.terminalEnabled() {
		return "off", &projectRefusal{409, "terminals_disabled", "", "Remote terminals are switched off on this server, so variables can't be changed.", ""}
	}
	return variablesRefusal(machine, s.terminals.ProjectVarsReady(uid, p.Host))
}

// variablesRefusal words why a machine was not asked about its variables, or refused as a locked one does.
func variablesRefusal(machine string, err error) (string, *projectRefusal) {
	cannot := "reet can't change variables on " + machine
	switch {
	case err == nil:
		return "ready", nil
	case errors.Is(err, terminalbroker.ErrLocked):
		return "locked", &projectRefusal{409, "machine_locked", "", cannot + " while it is locked. Run `reet agent unlock` there.", ""}
	case errors.Is(err, terminalbroker.ErrProjectVarsOff):
		return "off", &projectRefusal{409, "terminal_off", "", cannot + ": terminal access is off there, or terminals can't run on it now.", ""}
	case errors.Is(err, terminalbroker.ErrProjectVarsUnsupported):
		return "old", &projectRefusal{409, "project_variables_unsupported", "", "Update reet on " + machine + " to keep variables there.", ""}
	}
	return "offline", &projectRefusal{409, "machine_offline", "", cannot + " while it is offline.", ""}
}

// askForVariables sends the machine host one change and returns why it was not made, or nil.
func (s *server) askForVariables(ctx context.Context, uid int64, host, machine string, v terminalproto.ProjectVars) *projectRefusal {
	if s.terminals == nil {
		_, refusal := variablesRefusal(machine, terminalbroker.ErrOffline)
		return refusal
	}
	result, err := s.terminals.SetProjectVars(ctx, uid, host, v)
	switch {
	case errors.Is(err, terminalproto.ErrInvalid):
		// All else that the message is held to was checked before.
		return &projectRefusal{422, "invalid_routes", "routes", "Each site must be plain text of at most 512 bytes.", ""}
	case terminalbroker.Unheard(err), err == nil && result.Reason == terminalproto.VMMakeTimedOut:
		sentence := "No answer came back from " + machine + ", so it is not known whether it saved " + v.Name + ". Saving it again is safe."
		if v.Remove {
			sentence = "No answer came back from " + machine + ", so it is not known whether the value is deleted. reet asks again every five minutes, and when it next connects."
		}
		return &projectRefusal{504, "variable_unknown", "", sentence, ""}
	case errors.Is(err, terminalbroker.ErrNoRoom), err == nil && result.Reason == terminalproto.VMMakeBusy:
		return &projectRefusal{409, "machine_busy", "", "reet can't change variables on " + machine + " while it is busy. Try again in a moment.", ""}
	case err == nil && result.Reason == terminalproto.VMMakeDenied:
		err = terminalbroker.ErrProjectVarsOff
	case err == nil && result.Reason == terminalproto.VMMakeFailed:
		return &projectRefusal{422, "variable_refused", "", result.Detail, ""}
	}
	_, refusal := variablesRefusal(machine, err)
	return refusal
}

func (s *server) projectVariables(w http.ResponseWriter, r *http.Request) {
	s.writeProjectVariables(w, s.uid(r), r.PathValue("id"), "")
}

func (s *server) projectVariableSet(w http.ResponseWriter, r *http.Request) {
	var in projectVariableInput
	if !folderProjectBody(w, r, &in) {
		return
	}
	uid, id, name := s.uid(r), r.PathValue("id"), r.PathValue("name")
	if refusal := in.refusal(name); refusal != nil {
		refusal.write(w)
		return
	}
	defer s.variableLocks.lock(uid, id)()
	p, names, err := s.variablesProject(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	machine := machineLabel(names, p.Host)
	if _, blocked := s.variablesState(uid, p, machine); blocked != nil {
		blocked.write(w)
		return
	}
	rows, err := s.st.ProjectVariablesFor(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	// Not the request's: a browser that leaves does not stop the machine, and what it saved must be recorded.
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
	defer cancel()
	if !slices.ContainsFunc(rows, func(v store.ProjectVariable) bool { return v.Host == p.Host }) {
		// It may hold some that were forgotten here, as when it was removed while away and enrolled again. The first save
		// must not bring those back into use.
		if refusal := s.askForVariables(ctx, uid, p.Host, machine, terminalproto.ProjectVars{Project: id, Remove: true}); refusal != nil {
			if refusal.code == "variable_unknown" {
				refusal = &projectRefusal{504, "variable_not_sent", "", "No answer came back from " + machine + ", so " + name + " was not sent to it. Try again.", ""}
			}
			refusal.sentence += " " + machine + " may still hold older variables of this project."
			refusal.write(w)
			return
		}
	}
	v := store.ProjectVariable{ProjectID: id, Host: p.Host, Name: name, Routes: in.Routes, Real: in.Real, SetAt: time.Now().UnixMilli()}
	// Owed before the value is sent, so that whatever becomes of the answer, or of this controller, the machine is asked
	// to delete what nothing says it has.
	added, err := s.st.OweProjectVariableRemovalFor(uid, v)
	if err != nil {
		folderRefusal(err, machine).write(w)
		return
	}
	refusal := s.askForVariables(ctx, uid, p.Host, machine, terminalproto.ProjectVars{Project: id, Name: name, Value: string(in.Value), Routes: in.Routes, Real: in.Real})
	v.SetAt = time.Now().UnixMilli()
	if refusal == nil {
		if err := s.st.SaveProjectVariableFor(uid, v); err != nil {
			log.Printf("project variables: could not record a save: %v", err)
			refusal = &projectRefusal{504, "variable_unknown", "", "reet asked " + machine + " to save " + name + " but could not record it. Saving it again is safe.", ""}
		}
	}
	detail := variableAuditDetail(p, names, v)
	if refusal != nil {
		if refusal.code == "variable_unknown" {
			detail["unconfirmed"] = true // The machine may have it all the same.
			s.event(uid, eventSource(r), "project-variable-set", "", detail)
		} else if added {
			// The machine did not save it. A removal left behind asks it to delete nothing.
			if err := s.st.ForgetProjectVariableFor(uid, id, p.Host, name); err != nil {
				log.Printf("project variables: could not forget a refused save: %v", err)
			}
		}
		refusal.write(w)
		return
	}
	s.event(uid, eventSource(r), "project-variable-set", "", detail)
	s.writeProjectVariables(w, uid, id, "")
}

func (s *server) projectVariableRemove(w http.ResponseWriter, r *http.Request) {
	uid, id, name := s.uid(r), r.PathValue("id"), r.PathValue("name")
	defer s.variableLocks.lock(uid, id)()
	p, names, err := s.variablesProject(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	rows, err := s.st.ProjectVariablesFor(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	named := func(v store.ProjectVariable) bool { return v.Name == name }
	if !slices.ContainsFunc(rows, named) {
		writeErrCode(w, http.StatusNotFound, "variable_not_found", "", "This project has no variable of that name.", "")
		return
	}
	// Marked before the machine is asked, so that whatever happens next the removal is still owed.
	if err := s.st.RemovingProjectVariablesFor(uid, id, "", name); err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	s.auditVariablesRemoved(uid, eventSource(r), p, names, slices.DeleteFunc(slices.Clone(rows), func(v store.ProjectVariable) bool { return !named(v) }))
	refusal := s.settleVariables(uid, id)
	message := ""
	if left, err := s.st.ProjectVariablesFor(uid, id); err == nil && refusal != nil && slices.ContainsFunc(left, named) {
		message = name + " is being removed: the machine keeps its value until reet can delete it there. " + refusal.Error()
	}
	s.writeProjectVariables(w, uid, id, message)
}

// variableAuditDetail is what a change to a variable records: its project, its name and where it may be sent.
func variableAuditDetail(p store.FolderProject, names map[string]string, v store.ProjectVariable) map[string]any {
	detail := folderAuditDetail(p, names)
	detail["variable"], detail["real"] = v.Name, v.Real
	sites := []string{}
	for _, route := range v.Routes {
		if r, err := vmegress.ParseRoute(route); err == nil {
			sites = append(sites, r.Host)
		}
	}
	detail["sites"] = sites
	return detail
}

// auditVariablesRemoved records the removal of each of rows that was not being removed already.
func (s *server) auditVariablesRemoved(uid int64, source string, p store.FolderProject, names map[string]string, rows []store.ProjectVariable) {
	for _, v := range rows {
		if !v.Removing {
			s.event(uid, source, "project-variable-remove", "", variableAuditDetail(p, names, v))
		}
	}
}

// sendVariableRemovals asks the machine host to delete what it has still to delete of a project's variables, and
// returns why if any is still owed. A start of the project there must not go ahead then. It may wait for the machine.
func (s *server) sendVariableRemovals(ctx context.Context, uid int64, projectID, host string) error {
	defer s.variableLocks.lock(uid, projectID)()
	return s.sendOwedRemovals(ctx, uid, projectID, host)
}

// sendOwedRemovals is sendVariableRemovals for a caller that holds the project's lock.
func (s *server) sendOwedRemovals(ctx context.Context, uid int64, projectID, host string) error {
	rows, err := s.st.ProjectVariablesFor(uid, projectID)
	if err != nil {
		return err
	}
	rows = slices.DeleteFunc(rows, func(v store.ProjectVariable) bool { return v.Host != host })
	owed := slices.DeleteFunc(slices.Clone(rows), func(v store.ProjectVariable) bool { return !v.Removing })
	if len(owed) == 0 {
		return nil
	}
	if len(owed) == len(rows) {
		// None stays, so all go in one message, which a damaged file does not stop as it stops a removal by name.
		owed = []store.ProjectVariable{{}}
	}
	names, err := s.machineNames(uid)
	if err != nil {
		return err
	}
	var failed error
	for _, v := range owed {
		if refusal := s.askForVariables(ctx, uid, host, machineLabel(names, host), terminalproto.ProjectVars{Project: projectID, Name: v.Name, Remove: true}); refusal != nil {
			failed = refusal
		} else if err := s.st.ForgetProjectVariableFor(uid, projectID, host, v.Name); err != nil {
			failed = err
		}
	}
	return failed
}

// clearVariablesForStart is sendVariableRemovals before a start of the project on host, which its error refuses.
func (s *server) clearVariablesForStart(ctx context.Context, uid int64, projectID, host string) error {
	if projectID == terminalproto.SharedVMVarsPrefix+host {
		if err := s.syncSharedVMVars(ctx, uid, host); err != nil {
			return &terminalbroker.ProjectVarsError{Sentence: "The shared microVM variables could not be updated. Check Manage projects and the machine connection before starting again.", Err: err}
		}
		return nil
	}
	err := s.sendVariableRemovals(ctx, uid, projectID, host)
	if err == nil {
		return nil
	}
	refusal := (*projectRefusal)(nil)
	if !errors.As(err, &refusal) {
		return terminalbroker.VarsUnread(err)
	}
	name, machine := "This project", "that machine"
	if p, e := s.st.FolderProjectFor(uid, projectID); e == nil {
		name = p.Name
	}
	if names, e := s.machineNames(uid); e == nil {
		machine = machineLabel(names, host)
	}
	return &terminalbroker.ProjectVarsError{Sentence: name + "'s removed variables may still be on " + machine + ", so nothing was started. " + refusal.sentence, Err: err}
}

// settleVariables asks each machine that has still to delete some of a project's variables to do it, and returns why if
// any is still owed. The caller holds the project's lock.
func (s *server) settleVariables(uid int64, projectID string) error {
	rows, err := s.st.ProjectVariablesFor(uid, projectID)
	if err != nil {
		return err
	}
	hosts := map[string]bool{}
	for _, v := range rows {
		if v.Removing {
			hosts[v.Host] = true
		}
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
	defer cancel()
	var failed error
	for host := range hosts {
		if err := s.sendOwedRemovals(ctx, uid, projectID, host); err != nil {
			failed = err
		}
	}
	return failed
}

// removeFolderProject removes the project and has its variables deleted. left is whether a machine has still to do that.
func (s *server) removeFolderProject(uid int64, source string, p store.FolderProject, names map[string]string, expect int64) (left bool, err error) {
	defer s.variableLocks.lock(uid, p.ID)()
	rows, err := s.st.ProjectVariablesFor(uid, p.ID)
	if err != nil {
		return false, err
	}
	if err := s.st.DeleteFolderProjectFor(uid, p.ID, expect); err != nil {
		return false, err
	}
	s.auditVariablesRemoved(uid, source, p, names, rows)
	return s.settleVariables(uid, p.ID) != nil, nil
}

// clearMachineVariables has the machines being removed delete their projects' variables, on record here or not. sentence names those that did
// not and says what the person has to do. Those projects' variables cannot be changed until release is called, once the
// machines are gone.
func (s *server) clearMachineVariables(uid int64, source string, agents []string) (sentence string, release func()) {
	names, err := s.machineNames(uid)
	if err != nil {
		return variablesKept([]string{"The machine"}), func() {}
	}
	kept := map[string]bool{} // by machine
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		for _, agent := range agents {
			kept[agent] = true
		}
	}
	ids := map[string]store.FolderProject{}
	for _, p := range projects {
		if slices.Contains(agents, p.Host) {
			ids[p.ID] = p
		}
	}
	for _, agent := range agents {
		scope := terminalproto.SharedVMVarsPrefix + agent
		ids[scope] = store.FolderProject{ID: scope, Host: agent, Name: "Shared microVM variables"}
		owed, err := s.st.PendingVariableRemovalsFor(uid, agent)
		if err != nil {
			kept[agent] = true
		}
		for _, v := range owed {
			if _, known := ids[v.ProjectID]; !known {
				ids[v.ProjectID] = store.FolderProject{ID: v.ProjectID, Host: agent}
			}
		}
	}
	// In one order, so that two removals at once never wait for each other.
	var unlocks []func()
	release = func() {
		for _, unlock := range unlocks {
			unlock()
		}
	}
	asks := map[string][]string{}  // the projects each machine has variables of
	blind := map[string][]string{} // its other projects, of which it may hold what nothing here lists, as after a restore
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		unlocks = append(unlocks, s.variableLocks.lock(uid, id))
		rows, err := s.st.ProjectVariablesFor(uid, id)
		for _, agent := range agents {
			on := slices.DeleteFunc(slices.Clone(rows), func(v store.ProjectVariable) bool { return v.Host != agent })
			if err == nil && len(on) == 0 {
				// One that cannot be asked gets no warning: nothing says that it holds any.
				if strings.HasPrefix(id, terminalproto.SharedVMVarsPrefix) {
					caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
					if err != nil || !caps.Capabilities.SharedVMVars {
						continue
					}
				}
				if ids[id].Host == agent && s.terminals != nil && s.terminals.ProjectVarsReady(uid, agent) == nil {
					blind[agent] = append(blind[agent], id)
				}
				continue
			}
			if err != nil || s.st.RemovingProjectVariablesFor(uid, id, agent, "") != nil {
				kept[agent] = true
				continue
			}
			s.auditVariablesRemoved(uid, source, ids[id], names, on)
			asks[agent] = append(asks[agent], id)
		}
	}
	// All at once, each with time of its own: one that does not answer must not cost the others theirs.
	var asking sync.WaitGroup
	var mu sync.Mutex
	for _, agent := range agents {
		asking.Go(func() {
			ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
			defer cancel()
			left := false
			for _, id := range asks[agent] {
				left = s.sendOwedRemovals(ctx, uid, id, agent) != nil || left
			}
			for _, id := range blind[agent] {
				left = s.askForVariables(ctx, uid, agent, "", terminalproto.ProjectVars{Project: id, Remove: true}) != nil || left
			}
			if left {
				mu.Lock()
				kept[agent] = true
				mu.Unlock()
			}
		})
	}
	asking.Wait()
	var left []string
	for agent := range kept {
		left = append(left, machineLabel(names, agent))
	}
	slices.Sort(left)
	return variablesKept(slices.Compact(left)), release
}

// variablesKept says what to do about the machines that may still hold variables once reet cannot ask them. "" is none.
func variablesKept(machines []string) string {
	switch len(machines) {
	case 0:
		return ""
	case 1:
		return machines[0] + " may still hold its projects' variables on its disk. Run `reet agent vars clear` on it to delete them."
	}
	last := len(machines) - 1 // Every one is named: nothing else will say it.
	return strings.Join(machines[:last], ", ") + " and " + machines[last] + " may still hold their projects' variables on their disks. Run `reet agent vars clear` on each to delete them."
}

// retryVariableRemovals asks the connected machines that have still variables to delete to do it, each at once so that a
// slow one does not hold up the others. One that is away is asked as it connects.
func (s *server) retryVariableRemovals() {
	if s.terminals == nil || !s.terminalEnabled() {
		return
	}
	owed, err := s.st.VariableRemovalMachines()
	if err != nil {
		return
	}
	var asking sync.WaitGroup
	for uid, agents := range owed {
		for _, agent := range agents {
			if s.terminals.ProjectVarsReady(uid, agent) == nil {
				asking.Go(func() { s.sendMachineRemovals(uid, agent) })
			}
		}
	}
	asking.Wait()
}

// sendMachineRemovals asks a connected machine to delete the variables it has still to delete.
func (s *server) sendMachineRemovals(uid int64, agent string) {
	owed, err := s.st.PendingVariableRemovalsFor(uid, agent)
	if err != nil || len(owed) == 0 || s.st.Fenced() {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
	defer cancel()
	last := ""
	for _, v := range owed { // They come by project.
		if v.ProjectID != last {
			last = v.ProjectID
			_ = s.sendVariableRemovals(ctx, uid, last, agent) // What fails is still owed.
		}
	}
}
