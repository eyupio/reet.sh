package api

import (
	"context"
	"errors"
	"regexp"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var mcpRequestID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// mcpStopPipelineWorker is the page's "Stop the worker…" over MCP: it ends the
// running session of a pipeline nothing follows ("Not followed"), history
// kept, and changes nothing else. The same request_id asked again sends the
// machine the original end, as the page does when its answer was lost.
func (s *server) mcpStopPipelineWorker(ctx context.Context, access mcpAccess, uid int64, id, key, requestID string) (map[string]any, error) {
	if !mcpRequestID.MatchString(requestID) {
		return nil, errors.New("Pass request_id: 32 lowercase hexadecimal characters you choose for this stop and keep if you ask again, so a call that was not answered is read rather than refused. Nothing was stopped.")
	}
	o, err := s.gafferProviders.Outcome(uid, id)
	if err != nil {
		return nil, err
	}
	var piece store.GafferOutcomeSession
	found := false
	for _, p := range o.Sessions {
		if p.Key == key {
			piece, found = p, true
		}
	}
	if !found {
		_, err := mcpPipelineSeen(o, key, nil, "stopped")
		return nil, err
	}
	answer := func(applied bool, session string, state terminalproto.SessionState, note string) map[string]any {
		return map[string]any{"applied": applied, "outcome_id": o.ID, "pipeline": key, "session_id": session, "terminal_state": string(state), "request_id": requestID, "note": note}
	}
	// A stop already asked under this request_id is read, whatever the pipeline shows now: one of this pipeline's
	// sessions, on the outcome's machine or the one its session runs on.
	sessions, agents := map[string]bool{}, map[string]bool{o.AgentID: o.AgentID != ""}
	for _, st := range piece.Stages {
		sessions[st.SessionID] = st.SessionID != ""
	}
	if piece.SessionID != "" {
		sessions[piece.SessionID] = true
		if row, err := s.st.TerminalSessionFor(uid, piece.SessionID); err == nil {
			agents[row.AgentID] = true
		}
	}
	for agent, ok := range agents {
		op, err := s.st.TerminalOperationFor(uid, agent, "end", requestID)
		if !ok || err != nil || !sessions[op.SessionID] {
			continue
		}
		// Sent again, as the broker's own retry does, only while the machine has not answered it.
		if op.State == "pending" {
			if _, err := s.terminals.End(ctx, uid, op.SessionID, requestID); err != nil {
				return nil, mcpStopRefusal(err)
			}
		}
		var state terminalproto.SessionState
		if row, err := s.st.TerminalSessionFor(uid, op.SessionID); err == nil {
			state = row.State
		}
		return answer(false, op.SessionID, state, "This request_id already asked this worker to stop. Nothing new was asked."), nil
	}
	switch {
	case gaffer.Uncertain(piece):
		return nil, errors.New("reet is not sure this pipeline's session started: check the machine with reet_check_pipeline_launch first. Nothing was stopped.")
	case piece.State != "unfollowed":
		return nil, errors.New("That pipeline is " + piece.State + ", not \"Not followed\": stopping the worker is only for a pipeline nothing follows whose session still runs. Nothing was stopped.")
	case piece.SessionID == "" || piece.SessionState != "running":
		return nil, errors.New("That pipeline's session has already ended, so it is Stopped and there is no worker to stop. Nothing was stopped.")
	}
	row, err := s.terminals.End(ctx, uid, piece.SessionID, requestID)
	if err != nil {
		return nil, mcpStopRefusal(err)
	}
	s.event(uid, "mcp", "mcp-factory-control", "", map[string]any{"connection": access.Connection.Name, "tool": "reet_stop_pipeline_worker", "outcome": id, "pipeline": key, "session": piece.SessionID})
	return answer(true, piece.SessionID, row.State, "The worker's session is ending on the machine. Its history is kept, and what it wrote stays in its folder and branch. Nothing was merged or closed, and the outcome is unchanged."), nil
}

func mcpStopRefusal(err error) error {
	switch {
	case errors.Is(err, store.ErrTerminalConflict):
		return errors.New("This request_id was already used for another stop. Read the outcome again and choose a new request_id for this one. Nothing was stopped.")
	case errors.Is(err, store.ErrRemoteNotFound):
		return errors.New("That pipeline's session is no longer on its machine, so there is no worker to stop. Nothing was stopped.")
	}
	return err
}
