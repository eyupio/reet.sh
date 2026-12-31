package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/mail"
	"github.com/eyupio/reet.sh/internal/store"
)

func (s *server) adminUsers(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	users, err := s.st.ListUsersMeta()
	if err != nil {
		writeFault(w, "could not read the accounts", err)
		return
	}
	writeJSON(w, 200, map[string]any{"users": users})
}

func (s *server) adminTarget(w http.ResponseWriter, r *http.Request, id int64) (store.User, bool) {
	target, ok, err := s.st.UserByID(id)
	if err != nil {
		writeFault(w, "could not read that account", err)
		return store.User{}, false
	}
	if !ok {
		writeErr(w, 404, "user not found")
		return store.User{}, false
	}
	actor := s.currentUser(r)
	if target.ID == actor.ID {
		writeErr(w, 400, "use another admin account to change this one")
		return store.User{}, false
	}
	if target.Role == "owner" {
		writeErr(w, 403, "the owner account cannot be changed here")
		return store.User{}, false
	}
	if actor.Role == "admin" && target.Role == "admin" {
		writeErr(w, 403, "only the owner can change an admin")
		return store.User{}, false
	}
	return target, true
}

func (s *server) adminUserUpdate(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		ID       int64   `json:"id"`
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	target, ok := s.adminTarget(w, r, in.ID)
	if !ok {
		return
	}
	actor := s.currentUser(r)
	// Everything is checked before anything is saved, and both are saved together.
	if in.Role != nil {
		role := *in.Role
		if role == "owner" {
			writeErr(w, 400, "use transfer ownership")
			return
		}
		validRole := role == "admin" || role == "member" || role == "viewer"
		if !validRole {
			writeErr(w, 400, "invalid role")
			return
		}
		if role == "admin" && actor.Role != "owner" {
			writeErr(w, 403, "only the owner can make an admin")
			return
		}
	}
	disabling := in.Disabled != nil && *in.Disabled
	if disabling {
		s.stopStarts(target.ID, accountStopWait) // before, as their microVMs cannot be ended afterwards
	}
	ended, err := s.st.UpdateUserAccess(target.ID, in.Role, in.Disabled)
	if err != nil {
		writeFault(w, "could not change that account", err)
		return
	}
	if in.Role != nil {
		s.event(actor.ID, eventSource(r), "user-role", "", map[string]any{"name": target.Name, "email": target.Email, "role": *in.Role})
		if *in.Role == "viewer" && !disabling {
			s.stopStarts(target.ID, accountStopWait) // after, so that no other start comes; a viewer's microVMs can still be ended
		}
	}
	if in.Disabled != nil {
		if disabling {
			// Their open terminals are bound to the sessions that ended.
			s.cutTokenMachines(target.ID)
			s.endSessions(ended)
			s.stopStarts(target.ID, 0) // One may have come meanwhile, and would wait for an answer that nobody can give.
		}
		s.event(actor.ID, eventSource(r), "user-disable", "", map[string]any{"name": target.Name, "email": target.Email, "disabled": *in.Disabled})
	}
	s.adminUsers(w, r)
}

func (s *server) adminUserDelete(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id == 0 {
		writeErr(w, 400, "id required")
		return
	}
	target, ok := s.adminTarget(w, r, id)
	if !ok {
		return
	}
	s.stopStarts(target.ID, accountStopWait)
	// Read after that wait, in which more may have come.
	ids, _ := s.st.UserSessionIDs(target.ID)
	machines, err := s.st.SyncAgentsWithVMsFor(target.ID)
	if err != nil {
		writeFault(w, "could not delete that account", err)
		return
	}
	var agents []string
	for _, a := range machines {
		agents = append(agents, a.ID)
	}
	// Before the account goes: afterwards nothing says what its machines hold, and none can be asked.
	left, release := s.clearMachineVariables(target.ID, eventSource(r), agents)
	defer release()
	if err := s.st.DeleteUser(target.ID); err != nil {
		writeFault(w, "could not delete that account", err)
		return
	}
	s.endSessions(ids)
	if s.terminals != nil {
		for _, a := range machines {
			s.terminals.Revoke(target.ID, a.ID)
		}
	}
	s.stopStarts(target.ID, 0) // One may have come meanwhile, and would wait for an answer that nobody can give.
	s.sessionStarts.forgetAccount(target.ID)
	detail := map[string]any{"name": target.Name, "email": target.Email}
	if left != "" {
		detail["message"] = left // The page that would say it may be closed by now.
	}
	s.eventRequest(r, "user-delete", "", detail)
	if left != "" {
		writeJSON(w, http.StatusOK, map[string]string{"message": left})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) adminUserReset(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	target, ok := s.adminTarget(w, r, in.ID)
	if !ok {
		return
	}
	if s.mail != nil && s.mail.Delivers() {
		if err := s.mail.PasswordReset(r.Context(), target, mail.StaffResetTTL); err != nil {
			writeErr(w, 500, "could not send the reset link: "+err.Error())
			return
		}
		s.eventRequest(r, "user-reset", "", map[string]any{"name": target.Name, "email": target.Email, "emailed": true})
		writeJSON(w, 200, map[string]any{"emailed": true, "email": target.Email})
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not reset the password")
		return
	}
	password := raw[:16]
	hash, err := auth.HashPassword(password)
	if err != nil {
		writeErr(w, 500, "could not reset the password")
		return
	}
	ended, err := s.st.SetUserPassword(target.ID, hash)
	if err != nil {
		writeFault(w, "could not reset the password", err)
		return
	}
	s.cutTokenMachines(target.ID)
	s.endSessions(ended)
	s.emitPasswordChanged(target, time.Now())
	s.eventRequest(r, "user-reset", "", map[string]any{"name": target.Name, "email": target.Email, "emailed": false})
	writeJSON(w, 200, map[string]any{"password": password})
}

func (s *server) adminUserRevoke(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	target, ok := s.adminTarget(w, r, in.ID)
	if !ok {
		return
	}
	if err := s.st.RevokeUserTokens(target.ID); err != nil {
		writeFault(w, "could not revoke that account's tokens", err)
		return
	}
	s.cutTokenMachines(target.ID)
	s.eventRequest(r, "user-revoke", "", map[string]any{"name": target.Name, "email": target.Email})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) adminUserTransfer(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	target, ok, err := s.st.UserByID(in.ID)
	if err != nil || !ok {
		writeErr(w, 404, "user not found")
		return
	}
	actor := s.currentUser(r)
	if target.ID == actor.ID {
		writeErr(w, 400, "already the owner")
		return
	}
	if err := s.st.TransferOwner(actor.ID, target.ID); err != nil {
		code := 400
		if errors.Is(err, store.ErrNotOwner) {
			code = 403
		}
		writeErr(w, code, err.Error())
		return
	}
	s.event(actor.ID, eventSource(r), "user-transfer", "", map[string]any{"name": target.Name, "email": target.Email})
	s.adminUsers(w, r)
}
