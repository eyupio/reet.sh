package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
	mux.HandleFunc("PATCH /api/v2/setup/saved/{id}", s.terminal(s.setupSavedUpdate))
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
	case writeSavedSetupNameErr(w, err, in.Name, "Save over it, or choose another name."):
		return
	case errors.Is(err, store.ErrSavedSetupLimit):
		writeErrCode(w, http.StatusConflict, "setup_saved_limit", "", fmt.Sprintf("You have %d saved setups. Delete one to save another.", store.SavedSetupMax), "")
		return
	case err != nil:
		terminalError(w, err)
		return
	}
	// A setup saved over starts from its own review: the machine it was read
	// from has the same files, and each machine reviewed is as it was found.
	rows := savedMachineRows(read.machines, 0)
	if read.source.AgentID != "" {
		rows = append(rows, store.SavedSetupMachine{AgentID: read.source.AgentID, State: "same"})
	}
	if err := s.st.SetSavedSetupMachinesFor(uid, saved.ID, rows, true); err != nil {
		log.Printf("saved setup %s: remember machines: %v", saved.ID, err)
	}
	if latest, _, err := s.st.SavedSetupItemsFor(uid, saved.ID); err == nil {
		saved.Machines, saved.NewMachines = latest.Machines, latest.NewMachines
	}
	action := "save"
	if existed {
		action = "replace"
	}
	s.event(uid, eventSource(r), "setup-saved", "", map[string]any{"action": action, "name": saved.Name, "files": len(views)})
	writeJSON(w, http.StatusCreated, saved)
}

// writeSavedSetupNameErr answers a name the store refused, and says whether err
// was one. Saving and renaming share it; advice is what can be done about a
// taken name.
func writeSavedSetupNameErr(w http.ResponseWriter, err error, name, advice string) bool {
	switch {
	case errors.Is(err, store.ErrSavedSetupName):
		writeErrCode(w, http.StatusUnprocessableEntity, "setup_saved_name", "name", "Give the setup a name of up to 64 characters.", "")
	case errors.Is(err, store.ErrSavedSetupExists):
		writeErrCode(w, http.StatusConflict, "setup_saved_exists", "name", "A saved setup called "+strings.TrimSpace(name)+" already exists. "+advice, "")
	default:
		return false
	}
	return true
}

// savedMachineRows turns a review's machines into what a saved setup remembers:
// ready is differs, unchanged is same, excluded is left_out with its code. The
// machine a setup was read from is not a row here: it was never compared. at is
// from before the setup was read, so that one saved over meanwhile is newer
// than its comparison; 0 is now.
func savedMachineRows(machines map[string]setupMachine, at int64) []store.SavedSetupMachine {
	rows := make([]store.SavedSetupMachine, 0, len(machines))
	for _, m := range machines {
		row := store.SavedSetupMachine{AgentID: m.AgentID, CheckedAt: at}
		switch m.State {
		case "ready":
			row.State = "differs"
		case "unchanged":
			row.State = "same"
		default:
			if m.Code == "same_machine" || m.Code == "not_enrolled" {
				continue
			}
			row.State, row.Code = "left_out", m.Code
		}
		rows = append(rows, row)
	}
	return rows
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

// setupSavedUpdate renames a saved setup, or turns its offer to new machines on
// or off: one of the two. Turning an offer on turns the person's others off.
func (s *server) setupSavedUpdate(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	id := r.PathValue("id")
	var in struct {
		Name           *string `json:"name"`
		ForNewMachines *bool   `json:"forNewMachines"`
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil || (in.Name == nil) == (in.ForNewMachines == nil) {
		writeErrCode(w, http.StatusBadRequest, "setup_request_invalid", "", "Choose one change: a new name, or the offer to new machines.", "")
		return
	}
	var err error
	if in.Name != nil {
		err = s.st.RenameSavedSetupFor(uid, id, *in.Name)
		if writeSavedSetupNameErr(w, err, *in.Name, "Choose another name.") {
			return
		}
	} else {
		err = s.st.SetSavedSetupForNewMachinesFor(uid, id, *in.ForNewMachines)
	}
	var saved store.SavedSetup
	if err == nil {
		saved, _, err = s.st.SavedSetupItemsFor(uid, id)
	}
	if errors.Is(err, store.ErrSavedSetupNotFound) {
		writeErrCode(w, http.StatusNotFound, "setup_saved_not_found", "", "That saved setup doesn't exist any more.", "")
		return
	}
	if err != nil {
		terminalError(w, err)
		return
	}
	detail := map[string]any{"action": "offer", "name": saved.Name, "forNewMachines": saved.ForNewMachines}
	if in.Name != nil {
		detail = map[string]any{"action": "rename", "name": saved.Name}
	}
	s.event(uid, eventSource(r), "setup-saved", "", detail)
	writeJSON(w, http.StatusOK, saved)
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
