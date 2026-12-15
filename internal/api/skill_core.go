package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

func (s *server) readCoreSkills(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	core, err := s.st.CoreSkillsFor(s.uid(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not load Core skills.")
		return
	}
	writeJSON(w, http.StatusOK, core)
}

func (s *server) saveCoreSkills(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Expected *int64                  `json:"expected"`
		Members  []store.CoreSkillMember `json:"members"`
	}
	if !importDecode(w, r, 16<<10, &in) {
		return
	}
	if in.Expected == nil || in.Members == nil {
		writeErr(w, http.StatusBadRequest, "Choose the Core skills and the version you opened.")
		return
	}
	switch err := s.st.SetCoreSkillsFor(s.uid(r), *in.Expected, in.Members); {
	case errors.Is(err, store.ErrCoreSkillsChanged):
		writeErr(w, http.StatusConflict, "Core changed in another tab. Reload Core before saving.")
	case errors.Is(err, store.ErrCoreSkillSelection):
		writeErr(w, http.StatusUnprocessableEntity, "A selected revision is unavailable, the skill is already in Core, or the set is full.")
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "Could not save Core skills.")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) requestCoreAdd(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if machineAuthenticated(r) {
		writeErr(w, http.StatusForbidden, "Open the machine review to confirm an addition.")
		return
	}
	var in struct {
		AgentID string `json:"agentId"`
		store.CoreAddBatchRequest
		store.CoreAddChoice
	}
	if !importDecode(w, r, 16<<10, &in) {
		return
	}
	if in.Choices == nil && in.Name != "" {
		in.Choices = []store.CoreAddChoice{in.CoreAddChoice}
	} else if in.Name != "" || in.Revision != "" || in.FromRevision != "" {
		writeErr(w, 400, "Choose either one skill or a list of skills.")
		return
	}
	out, err := s.st.RequestCoreAddBatchFor(s.uid(r), in.AgentID, in.CoreAddBatchRequest, time.Now())
	switch {
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, 404, "Machine not found.")
	case errors.Is(err, store.ErrCoreSkillSelection):
		writeErr(w, 422, "Choose up to eight distinct Core skills from a current preview.")
	case errors.Is(err, store.ErrCoreAddChanged), errors.Is(err, store.ErrCoreAddBusy):
		writeErr(w, 409, err.Error())
	case err != nil:
		writeErr(w, 500, "Could not request this addition.")
	default:
		writeJSON(w, 202, out)
	}
}

func (s *server) coreAddReceipt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	out, err := s.st.CoreAddReceiptFor(s.uid(r), r.URL.Query().Get("agentId"), time.Now())
	if err != nil {
		writeErr(w, 500, "Could not load the addition receipt.")
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) claimCoreAdd(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if !decodeAgentJSON(w, r, 1024, &in, "Invalid addition request.") {
		return
	}
	out, err := s.st.ClaimCoreAddFor(s.uid(r), a.ID, in.ID, time.Now(), r.Header.Get("X-Reet-Core-Update") == "1")
	if err != nil {
		writeErr(w, 500, "Could not read the approved skill copy.")
		return
	}
	if out == nil && r.Header.Get("X-Reet-Core-Restore") == "1" {
		restore, err := s.st.ClaimCoreRestoreFor(s.uid(r), a.ID, in.ID, time.Now())
		if err != nil {
			writeErr(w, 500, "Could not read the approved restore.")
			return
		}
		if restore != nil {
			out = &store.CoreAddGrant{ID: restore.ID, ExpiresAt: restore.ExpiresAt, Restore: restore}
		}
	}
	writeJSON(w, 200, out)
}

func (s *server) finishCoreAdd(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	var in struct{ ID, State string }
	if !decodeAgentJSON(w, r, 1024, &in, "Invalid addition receipt.") {
		return
	}
	// Each store call ignores an id that is not its own and refuses a state that is not its own.
	addErr := s.st.FinishCoreAddFor(s.uid(r), a.ID, in.ID, in.State)
	if restoreErr := s.st.FinishCoreRestoreFor(s.uid(r), a.ID, in.ID, in.State); addErr != nil && restoreErr != nil {
		writeErr(w, 409, "Could not record this addition receipt.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) validateCoreAdd(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	var in struct{ ID string }
	if !decodeAgentJSON(w, r, 1024, &in, "Invalid addition request.") {
		return
	}
	valid, err := s.st.ValidateCoreAddFor(s.uid(r), a.ID, in.ID, time.Now())
	if err == nil && !valid {
		valid, err = s.st.ValidateCoreRestoreFor(s.uid(r), a.ID, in.ID, time.Now())
	}
	if err != nil {
		writeErr(w, 500, "Could not verify this addition.")
		return
	}
	writeJSON(w, 200, map[string]bool{"valid": valid})
}

func (s *server) requestCoreRestore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if machineAuthenticated(r) {
		writeErr(w, http.StatusForbidden, "Open the machine review to confirm a restore.")
		return
	}
	var in struct {
		AgentID string `json:"agentId"`
		store.CoreRestoreRequest
	}
	if !importDecode(w, r, 16<<10, &in) {
		return
	}
	out, err := s.st.RequestCoreRestoreFor(s.uid(r), in.AgentID, in.CoreRestoreRequest, time.Now())
	switch {
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, 404, "Machine not found.")
	case errors.Is(err, store.ErrCoreSkillSelection):
		writeErr(w, 422, "Choose one confirmed update from a current preview.")
	case errors.Is(err, store.ErrCoreAddChanged), errors.Is(err, store.ErrCoreAddBusy):
		writeErr(w, 409, err.Error())
	case err != nil:
		writeErr(w, 500, "Could not request this restore.")
	default:
		writeJSON(w, 202, out)
	}
}

func (s *server) coreRestoreReceipt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	out, err := s.st.CoreRestoreReceiptFor(s.uid(r), r.URL.Query().Get("agentId"), time.Now())
	if err != nil {
		writeErr(w, 500, "Could not load the restore receipt.")
		return
	}
	writeJSON(w, 200, out)
}
