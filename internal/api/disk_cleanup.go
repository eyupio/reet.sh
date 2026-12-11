package api

import (
	"net/http"
	"strconv"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) machineDiskCleanup(w http.ResponseWriter, r *http.Request) {
	agent := r.PathValue("agentId")
	if !terminalproto.ValidID(agent) || r.URL.RawQuery != "" || r.URL.ForceQuery {
		writeErr(w, http.StatusBadRequest, "invalid disk cleanup request")
		return
	}
	var in terminalproto.DiskCleanup
	if r.Method == http.MethodPost {
		if !terminalJSON(w, r, &in) {
			return
		}
		if !terminalproto.ValidCleanupToken(in.Token) {
			writeErr(w, http.StatusBadRequest, "a reviewed cleanup plan is required")
			return
		}
	}
	uid := s.uid(r)
	if !s.terminals.Ready(uid, agent) {
		writeErr(w, http.StatusConflict, "The machine is not ready. No cleanup request was sent.")
		return
	}
	limits, _ := s.browseState()
	if !limits.take(func(l *browseLimits) *auth.Limiter { return l.prune }, strconv.FormatInt(uid, 10)+"/"+agent+"/disk-cleanup") {
		writeErr(w, http.StatusTooManyRequests, "Too many disk reviews. Wait a moment and try again.")
		return
	}
	if in.Token != "" {
		s.event(uid, eventSource(r), "disk-cleanup-requested", "", map[string]any{"machine": agent})
	}
	result, err := s.terminals.DiskCleanup(r.Context(), uid, agent, in)
	if err != nil {
		if in.Token != "" {
			writeErr(w, http.StatusBadGateway, "The machine did not confirm the result. Review disk space again before taking another action.")
		} else {
			writeErr(w, http.StatusBadGateway, "Could not read storage on this machine. Try again when it is ready.")
		}
		return
	}
	if in.Token != "" {
		s.event(uid, eventSource(r), "disk-cleanup-result", "", map[string]any{"machine": agent, "state": result.State, "removed": result.Removed, "removedBytes": result.RemovedBytes})
	}
	writeJSON(w, http.StatusOK, result)
}
