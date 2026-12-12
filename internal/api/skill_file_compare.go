package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) compareSharedSkillFiles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	agent := r.URL.Query().Get("agentId")
	if !terminalproto.ValidID(agent) {
		writeErr(w, http.StatusBadRequest, "Choose a machine to compare.")
		return
	}
	comparison, err := s.st.CompareSharedSkillFilesFor(s.uid(r), agent, time.Now())
	if errors.Is(err, store.ErrRemoteNotFound) {
		writeErr(w, http.StatusNotFound, "That machine is no longer enrolled here.")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not compare the machine's skill files.")
		return
	}
	writeJSON(w, http.StatusOK, comparison)
}
