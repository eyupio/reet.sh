package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// gafferTerminalAccess wires the gaffer package's terminal tools to the
// controller's broker. It adds no new HTTP route for running a command.
type gafferTerminalAccess struct{ s *server }

func (h gafferTerminalAccess) RunTerminalCommand(ctx context.Context, uid int64, sessionID, command string) error {
	return h.s.terminals.RunTerminalCommand(ctx, uid, sessionID, command)
}
func (h gafferTerminalAccess) TerminalHistory(ctx context.Context, uid int64, sessionID string, lines int) ([]byte, error) {
	return h.s.terminals.History(ctx, uid, sessionID, lines)
}
func (h gafferTerminalAccess) InspectTerminalSession(ctx context.Context, uid int64, sessionID, view, path string) (terminalproto.InspectResult, error) {
	return h.s.terminals.InspectSession(ctx, uid, sessionID, view, path)
}

func (s *server) registerGafferTerminalRoutes(mux *http.ServeMux) {
	access := func(h http.HandlerFunc) http.HandlerFunc {
		return s.featureAccess(accessWords{
			accounts:  "Terminal permissions need a browser account.",
			signedOut: "Sign in to manage terminal permissions.",
			readOnly:  "This account is read-only, so it cannot grant terminal commands.",
		}, h)
	}
	mux.HandleFunc("GET /api/v2/gaffer/terminal/sessions/{sessionID}/permission", access(s.gafferTerminalPermissionGet))
	mux.HandleFunc("PUT /api/v2/gaffer/terminal/sessions/{sessionID}/permission", access(s.gafferTerminalPermissionPut))
}

func gafferTerminalError(w http.ResponseWriter, err error) {
	var invalid *gaffer.Invalid
	switch {
	case errors.Is(err, gaffer.ErrTerminalPermissionChanged):
		writeErrCode(w, 409, "permission_changed", "revision", err.Error(), "")
	case errors.As(err, &invalid):
		writeErrCode(w, 400, "invalid_permission", invalid.Field, invalid.Message, "")
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "That terminal session is not available.")
	case errors.Is(err, gaffer.ErrForbidden):
		writeErr(w, 403, err.Error())
	default:
		writeErr(w, 500, "The terminal permission could not be read or saved just now.")
	}
}

func (s *server) gafferTerminalPermissionGet(w http.ResponseWriter, r *http.Request) {
	p, err := s.gafferProviders.TerminalPermissionFor(s.uid(r), r.PathValue("sessionID"))
	if err != nil {
		gafferTerminalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, p)
}

func (s *server) gafferTerminalPermissionPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode     gaffer.TerminalPermissionMode `json:"mode"`
		Revision int64                         `json:"revision"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That terminal permission is invalid.") {
		return
	}
	p, err := s.gafferProviders.SetTerminalPermission(s.uid(r), r.PathValue("sessionID"), in.Mode, in.Revision)
	if err != nil {
		gafferTerminalError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-terminal-permission-changed", "", map[string]any{"session": p.SessionID, "mode": p.Mode, "revision": p.Revision})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, p)
}
