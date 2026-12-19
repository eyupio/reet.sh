package api

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// projectWorkView is work a reet microVM brought back beside a project's folder, as the person sees it waiting.
type projectWorkView struct {
	ID          string   `json:"id"`
	ProjectID   string   `json:"projectId"`
	ProjectName string   `json:"projectName"`
	Host        string   `json:"host"`
	Machine     string   `json:"machine"`
	Dir         string   `json:"dir"`
	VM          string   `json:"vm"`
	Branch      string   `json:"branch"`
	Patch       string   `json:"patch"`
	Files       int      `json:"files"`
	Names       []string `json:"names"`
	Failure     string   `json:"failure"`
	CreatedAt   int64    `json:"createdAt"`
}

func (s *server) registerProjectWorkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/project-work", s.folderAccess(s.projectWorkList))
	// An item's id is HOST/VM, so the action is the path's last segment, whether the id's slash is escaped or not.
	mux.HandleFunc("POST /api/v2/project-work/{rest...}", s.folderAccess(s.folderProjectWrite(s.projectWorkAct)))
}

// projectWorkList answers GET /api/v2/project-work.
func (s *server) projectWorkList(w http.ResponseWriter, r *http.Request) {
	s.writeProjectWork(w, s.uid(r))
}

func (s *server) writeProjectWork(w http.ResponseWriter, uid int64) {
	items, err := s.st.ProjectWorkFor(uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The work waiting could not be read.")
		return
	}
	names, err := s.machineNames(uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The work waiting could not be read.")
		return
	}
	views := []projectWorkView{}
	for _, it := range items {
		project := filepath.Base(it.Dir)
		if p, err := s.st.FolderProjectFor(uid, it.ProjectID); err == nil && p.Name != "" {
			project = p.Name
		}
		if it.Names == nil {
			it.Names = []string{}
		}
		views = append(views, projectWorkView{ID: it.ID, ProjectID: it.ProjectID, ProjectName: project, Host: it.Host, Machine: names[it.Host],
			Dir: it.Dir, VM: it.VM, Branch: it.Branch, Patch: it.Patch, Files: it.Files, Names: it.Names, Failure: it.Failure, CreatedAt: it.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views})
}

// projectWorkAct answers POST /api/v2/project-work/{id}/merge, /keep and /discard. Keep only stops the item waiting.
// Merge and discard have the machine do it in the folder, and the item goes only once it says it is done; its refusal
// is 409 with its own sentence, and the item stays.
func (s *server) projectWorkAct(w http.ResponseWriter, r *http.Request) {
	if !folderProjectOptionalBody(w, r, &struct{}{}) {
		return
	}
	rest := r.PathValue("rest")
	cut := strings.LastIndexByte(rest, '/')
	id, action := rest[:max(cut, 0)], rest[cut+1:]
	if action != "merge" && action != "keep" && action != "discard" {
		writeErrCode(w, http.StatusNotFound, "not_found", "", "There is no such action on work waiting.", "")
		return
	}
	uid := s.uid(r)
	item, err := s.st.ProjectWorkItemFor(uid, id)
	if errors.Is(err, store.ErrProjectWorkNotFound) {
		writeErrCode(w, http.StatusNotFound, "project_work_not_found", "", "That work is no longer waiting.", "")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The work waiting could not be read.")
		return
	}
	names, err := s.machineNames(uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "The work waiting could not be read.")
		return
	}
	if action != "keep" {
		if item.Branch == "" && item.Patch == "" {
			writeErrCode(w, http.StatusConflict, "nothing_to_merge", "", "Nothing came back from "+item.VM+", so there is nothing to merge or discard.", "")
			return
		}
		if sentence := s.askProjectWork(uid, item, action, machineLabel(names, item.Host)); sentence != "" {
			writeErrCode(w, http.StatusConflict, "project_work_refused", "", sentence, "")
			return
		}
	}
	if err := s.st.DeleteProjectWorkFor(uid, id); err != nil && !errors.Is(err, store.ErrProjectWorkNotFound) {
		writeErr(w, http.StatusInternalServerError, "The work waiting could not be updated.")
		return
	}
	s.eventRequest(r, "project-work-"+action, "", map[string]any{"id": item.ID, "project": item.ProjectID, "machine": item.Host,
		"host": names[item.Host], "folder": item.Dir, "vm": item.VM, "branch": item.Branch, "patch": item.Patch})
	s.writeProjectWork(w, uid)
}

// askProjectWork has the item's machine merge or discard it, and returns why that did not happen, or nothing.
func (s *server) askProjectWork(uid int64, item store.WorkItem, action, machine string) string {
	offline := machine + " is not connected. Connect it, then try again."
	if s.terminals == nil {
		return offline
	}
	// Not the request's: a browser that leaves does not stop the machine.
	ctx, cancel := context.WithTimeout(s.baseContext(), terminalbroker.ProjectWorkCallTimeout)
	defer cancel()
	result, err := s.terminals.ProjectWork(ctx, uid, item.Host, terminalproto.ProjectWork{Action: action, Dir: item.Dir, Branch: item.Branch, Patch: item.Patch})
	unknown := machine + " did not answer in time, so the work may or may not be done. Look in " + item.Dir + ", then try again."
	switch {
	case errors.Is(err, terminalbroker.ErrLocked):
		return machine + " is locked. Unlock it on the machine first."
	case errors.Is(err, terminalbroker.ErrProjectWorkUnsupported), err == nil && result.Reason == terminalproto.VMMakeDenied:
		return "Update reet on " + machine + " to merge or discard a reet microVM's work from here, and check terminal access is on there."
	case errors.Is(err, terminalbroker.ErrMachineTimeout), errors.Is(err, terminalbroker.ErrMachineAnswer), errors.Is(err, context.DeadlineExceeded):
		return unknown
	case errors.Is(err, terminalbroker.ErrOffline):
		return offline
	case err != nil:
		return "reet could not ask " + machine + " about this work, so nothing was changed."
	case result.Reason == terminalproto.VMMakeBusy:
		return machine + " is busy with other work from a reet microVM. Try again in a moment."
	case result.Reason == terminalproto.VMMakeFailed:
		return result.Detail
	case result.Reason != "":
		return unknown
	}
	return ""
}
