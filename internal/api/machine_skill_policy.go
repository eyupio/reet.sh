package api

import (
	"errors"
	"net/http"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) changeMachineSkillPolicy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		AgentID  string            `json:"agentId"`
		Expected store.SkillPolicy `json:"expected"`
		Policy   store.SkillPolicy `json:"policy"`
	}
	if !importDecode(w, r, 4096, &in) {
		return
	}
	if !terminalproto.ValidID(in.AgentID) || in.Expected == "" {
		writeErr(w, http.StatusBadRequest, "Choose the enrolled machine and its current skill setting.")
		return
	}
	if in.Policy == store.SkillPolicyBackup && s.authMode != AuthAccounts {
		writeErr(w, http.StatusForbidden, "Backup only requires a signed-in account.")
		return
	}
	err := s.st.SetMachineSkillPolicyFor(s.uid(r), in.AgentID, in.Expected, in.Policy)
	switch {
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, http.StatusNotFound, "That machine is no longer enrolled here.")
	case errors.Is(err, store.ErrSkillPolicy):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrSkillPolicyChanged), errors.Is(err, store.ErrVMSetting):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "Could not save the machine's skill setting.")
	default:
		s.eventRequest(r, "machine-skill-policy", "", map[string]any{"agent": in.AgentID, "policy": in.Policy})
		writeJSON(w, http.StatusOK, map[string]any{"policy": in.Policy})
	}
}
