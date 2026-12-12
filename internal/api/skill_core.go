package api

import (
	"errors"
	"net/http"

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
