package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
)

// A saved setup keeps a reviewed read on the controller under a name, so a copy
// can start later without the source machine being online. The text stays until
// the person deletes it and is part of controller backups; no response and no
// event ever carries it.

func (s *server) registerSetupSavedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v2/setup/saved", s.terminal(s.setupSavedCreate))
	mux.HandleFunc("GET /api/v2/setup/saved", s.terminal(s.sameOriginRead(s.setupSavedList)))
	mux.HandleFunc("DELETE /api/v2/setup/saved/{id}", s.terminal(s.setupSavedDelete))
}

func (s *server) setupSavedCreate(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	var in struct {
		ReadID  string `json:"readId"`
		Name    string `json:"name"`
		Replace bool   `json:"replace"`
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		writeErrCode(w, http.StatusBadRequest, "setup_request_invalid", "", "Choose the setup to save.", "")
		return
	}
	read, ok := s.setupReads.get(uid, in.ReadID)
	if !ok {
		writeErrCode(w, http.StatusGone, "setup_read_expired", "readId", "That review has expired. Read the source machine again.", "")
		return
	}
	items, err := json.Marshal(read.items)
	if err != nil {
		terminalError(w, err)
		return
	}
	views := make([]setupItemView, 0, len(read.items))
	for _, item := range read.items {
		views = append(views, setupItemView{Agent: item.Agent, Kind: item.Kind, Name: item.Name, Format: item.Format, Label: item.Label, Bytes: len(item.Content)})
	}
	summary, err := json.Marshal(views)
	if err != nil {
		terminalError(w, err)
		return
	}
	_, existed := s.savedSetupNamed(uid, in.Name)
	saved, err := s.st.SaveSetupFor(uid, in.Name, read.source, items, summary, in.Replace)
	switch {
	case errors.Is(err, store.ErrSavedSetupName):
		writeErrCode(w, http.StatusUnprocessableEntity, "setup_saved_name", "name", "Give the setup a name of up to 64 characters.", "")
		return
	case errors.Is(err, store.ErrSavedSetupExists):
		writeErrCode(w, http.StatusConflict, "setup_saved_exists", "name", "A saved setup called "+strings.TrimSpace(in.Name)+" already exists. Save over it, or choose another name.", "")
		return
	case err != nil:
		terminalError(w, err)
		return
	}
	action := "save"
	if existed {
		action = "replace"
	}
	s.event(uid, eventSource(r), "setup-saved", "", map[string]any{"action": action, "name": saved.Name, "files": len(views)})
	writeJSON(w, http.StatusCreated, saved)
}

// savedSetupNamed finds a saved setup by name without regard to case.
func (s *server) savedSetupNamed(uid int64, name string) (store.SavedSetup, bool) {
	list, err := s.st.SavedSetupsFor(uid)
	if err != nil {
		return store.SavedSetup{}, false
	}
	for _, v := range list {
		if strings.EqualFold(v.Name, strings.TrimSpace(name)) {
			return v, true
		}
	}
	return store.SavedSetup{}, false
}

func (s *server) setupSavedList(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.SavedSetupsFor(s.uid(r))
	if err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": list})
}

func (s *server) setupSavedDelete(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	id := r.PathValue("id")
	saved, _, err := s.st.SavedSetupItemsFor(uid, id)
	if err == nil {
		err = s.st.DeleteSavedSetupFor(uid, id)
	}
	if errors.Is(err, store.ErrSavedSetupNotFound) {
		writeErrCode(w, http.StatusNotFound, "setup_saved_not_found", "", "That saved setup doesn't exist any more.", "")
		return
	}
	if err != nil {
		terminalError(w, err)
		return
	}
	s.event(uid, eventSource(r), "setup-saved", "", map[string]any{"action": "delete", "name": saved.Name, "files": savedFileCount(saved)})
	w.WriteHeader(http.StatusNoContent)
}

func savedFileCount(v store.SavedSetup) int {
	var items []json.RawMessage
	if json.Unmarshal(v.Items, &items) != nil {
		return 0
	}
	return len(items)
}
