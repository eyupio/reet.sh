package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// This scope has no corresponding folder. Only the owner's browser can edit it.
const sharedVMID = "account-microvm-variables"

var errSharedVM = errors.New("shared microVM variables unavailable")

// Bind the encrypted value to the owner, name and destination policy.
type sharedPayload struct {
	Owner              int64
	Scope, Name, Value string
	Routes             []string
	Real               bool
	SetAt              int64
}

func (s *server) sharedVMVariables(w http.ResponseWriter, r *http.Request) {
	uid, name := s.uid(r), r.PathValue("name")
	defer s.variableLocks.lock(uid, sharedVMID)()
	failed := func() {
		writeErrCode(w, 503, "variables_unavailable", "", "Could not read or save shared microVM variables. Check the controller key and storage.", "")
	}
	vars, err := s.st.SharedVMVarsFor(uid)
	if err != nil {
		failed()
		return
	}
	changed := r.Method != "GET"
	if changed {
		if r.Method == "PUT" && projectvars.CheckName(name) != nil {
			writeErrCode(w, 422, "invalid_name", "name", "Choose an allowed variable name.", "")
			return
		}
		action := "shared-variable-removed"
		if r.Method == "PUT" {
			var in projectVariableInput
			if !folderProjectBody(w, r, &in) {
				return
			}
			if refusal := in.refusal(name); refusal != nil {
				refusal.write(w)
				return
			}
			if s.gafferSealer == nil {
				failed()
				return
			}
			now := time.Now().UnixMilli()
			found := false
			for _, v := range vars {
				if v.Name == name {
					found = true
					now = max(now, v.SetAt+1)
				}
			}
			if !found && len(vars) >= terminalproto.MaxProjectVars {
				writeErrCode(w, 422, "too_many_variables", "name", "Remove a shared variable before adding another.", "")
				return
			}
			b, err := json.Marshal(sharedPayload{uid, sharedVMID, name, string(in.Value), in.Routes, in.Real, now})
			if err != nil {
				failed()
				return
			}
			ciphertext, err := s.gafferSealer.SealSecret(string(b))
			if err != nil || s.st.SaveSharedVMVar(uid, store.SharedVMVar{Name: name, Real: in.Real, Routes: in.Routes, Sealed: ciphertext, SetAt: now}) != nil {
				failed()
				return
			}
			action = "shared-variable-saved"
		} else if r.Method == "DELETE" {
			if !slices.ContainsFunc(vars, func(v store.SharedVMVar) bool { return v.Name == name }) {
				writeErrCode(w, 404, "variable_not_found", "", "No shared variable has that name.", "")
				return
			}
			if err := s.st.RemoveSharedVMVar(uid, name); err != nil {
				failed()
				return
			}
		} else {
			w.WriteHeader(405)
			return
		}
		s.event(uid, eventSource(r), action, "", map[string]any{"variable": name})
		vars, err = s.st.SharedVMVarsFor(uid)
		if err != nil {
			failed()
			return
		}
	}
	machines, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		failed()
		return
	}
	list := []projectVariableView{}
	for _, v := range vars {
		list = append(list, projectVariableView{v.Name, append([]string{}, v.Routes...), v.Real, v.SetAt, false})
	}
	pending := []string{}
	held := []variableHolder{}
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
	defer cancel()
	for _, a := range machines {
		if a.GoneAt != 0 {
			continue
		}
		scope := terminalproto.SharedVMVarsPrefix + a.ID
		rows, err := s.st.ProjectVariablesFor(uid, scope)
		if err != nil {
			failed()
			return
		}
		caps, _ := s.st.RemoteCapabilitiesFor(uid, a.ID)
		if len(rows) == 0 && !caps.Capabilities.VMMake && caps.Capabilities.VMHost == nil {
			continue
		}
		if !sharedCurrent(vars, rows) && (!changed || s.syncSharedVMVarsLocked(ctx, uid, a.ID) != nil) {
			pending = append(pending, a.Host)
		}
		holders, err := s.variableHolders(uid, scope)
		if err != nil {
			failed()
			return
		}
		held = append(held, holders...)
	}
	names, starts := projectvars.Refused()
	out := map[string]any{"variables": list, "heldBy": held, "state": "ready", "reason": "", "most": terminalproto.MaxProjectVars, "refused": map[string]any{"names": names, "starts": starts}}
	if s.gafferSealer == nil {
		out["state"] = "off"
		out["reason"] = "The controller needs an instance key to store shared values."
	}
	if len(pending) > 0 {
		out["message"] = "Waiting for these machines to update: " + strings.Join(pending, ", ") + ". Check their connections and agent versions. They may still have earlier values."
	}
	writeJSON(w, 200, out)
}

func sharedCurrent(want []store.SharedVMVar, have []store.ProjectVariable) bool {
	return slices.EqualFunc(want, have, func(a store.SharedVMVar, b store.ProjectVariable) bool {
		return !b.Removing && a.Name == b.Name && a.SetAt == b.SetAt
	})
}

func (s *server) updateSharedVMHost(uid int64, host string) {
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectVarsCallTimeout)
	defer cancel()
	_ = s.syncSharedVMVars(ctx, uid, host)
}

// Call on reconnect, on a change, and before a controller-requested boot.
// A machine that missed a change must catch up before accepting a new VM.
func (s *server) syncSharedVMVars(ctx context.Context, uid int64, host string) error {
	defer s.variableLocks.lock(uid, sharedVMID)()
	return s.syncSharedVMVarsLocked(ctx, uid, host)
}

// Serialise delivery with account changes so a late acknowledgement cannot undo a removal.
func (s *server) syncSharedVMVarsLocked(ctx context.Context, uid int64, host string) error {
	scope := terminalproto.SharedVMVarsPrefix + host
	defer s.variableLocks.lock(uid, scope)()
	vars, err := s.st.SharedVMVarsFor(uid)
	if err != nil {
		return err
	}
	rows, err := s.st.ProjectVariablesFor(uid, scope)
	if err != nil {
		return err
	}
	if len(vars) == 0 && len(rows) == 0 {
		return nil
	}
	if allowed, err := s.st.CanChangeMachines(uid); err != nil || !allowed || !s.terminalEnabled() {
		return errSharedVM
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, host)
	if err != nil || s.terminals == nil || s.st.Fenced() || !caps.Capabilities.SharedVMVars || !caps.Capabilities.VMMake && len(rows) == 0 {
		return errSharedVM
	}
	machines, err := s.st.SyncAgentsFor(uid)
	if err != nil || !slices.ContainsFunc(machines, func(a store.SyncAgent) bool { return a.ID == host && a.GoneAt == 0 }) {
		return errSharedVM
	}
	if sharedCurrent(vars, rows) {
		return nil
	}
	if err := s.sendOwedRemovals(ctx, uid, scope, host); err != nil {
		return err
	}
	if len(vars) == 0 {
		return nil
	}
	if !caps.Capabilities.VMMake || s.gafferSealer == nil {
		return errSharedVM
	}
	if len(rows) == 0 {
		if failure := s.askForVariables(ctx, uid, host, host, terminalproto.ProjectVars{Project: scope, Remove: true}); failure != nil {
			return failure
		}
	}
	for _, v := range vars {
		if slices.ContainsFunc(rows, func(r store.ProjectVariable) bool { return !r.Removing && r.Name == v.Name && r.SetAt == v.SetAt }) {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text, err := s.gafferSealer.OpenSecret(v.Sealed)
		var p sharedPayload
		if err != nil || json.Unmarshal([]byte(text), &p) != nil || p.Owner != uid || p.Scope != sharedVMID || p.Name != v.Name || p.Real != v.Real || p.SetAt != v.SetAt || !slices.Equal(p.Routes, v.Routes) {
			return errSharedVM
		}
		row := store.ProjectVariable{ProjectID: scope, Host: host, Name: v.Name, Routes: v.Routes, Real: v.Real, SetAt: v.SetAt}
		if _, err := s.st.OweProjectVariableRemovalFor(uid, row); err != nil {
			return err
		}
		if failure := s.askForVariables(ctx, uid, host, host, terminalproto.ProjectVars{Project: scope, Name: v.Name, Value: p.Value, Routes: v.Routes, Real: v.Real}); failure != nil {
			return failure
		}
		if err := s.st.SaveProjectVariableFor(uid, row); err != nil {
			return err
		}
	}
	return nil
}
