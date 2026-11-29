package api

import (
	"errors"
	"net/http"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// terminalPaneLog turns the log of a terminal session's output on or off on
// its machine, or reads its state ({"action": "on" | "off" | "status"}). The
// log is a file on the machine and is never sent here: the answer is whether
// it runs, where the machine keeps it and its size. It has the terminal
// routes' rules: a signed-in browser, never a viewer or an API token, the
// canonical origin and the caller's own session. Turning it on or off is
// recorded in Activity.
func (s *server) terminalPaneLog(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	session, state, err := s.terminals.PaneLog(r.Context(), uid, r.PathValue("id"), in.Action)
	switch {
	case err == nil:
	case errors.Is(err, terminalbroker.ErrPaneLogUnsupported):
		writeErrCode(w, 409, "update_required", "", "Update reet on that machine to log a pane's output.", "")
		return
	case errors.Is(err, terminalbroker.ErrPaneLogFailed):
		writeErrCode(w, 409, "pane_log_failed", "", "That machine could not log this pane's output.", "")
		return
	case errors.Is(err, store.ErrRemoteNotFound) && session.ID != "":
		writeErr(w, 404, "that terminal is not running")
		return
	default:
		terminalError(w, err)
		return
	}
	if in.Action != terminalproto.PaneLogStatus {
		s.eventRequest(r, "terminal-log-"+in.Action, "", map[string]any{
			"session": session.ID, "machine": session.AgentID, "host": s.machineHost(uid, session.AgentID), "path": state.Path,
		})
	}
	writeJSON(w, 200, state)
}
