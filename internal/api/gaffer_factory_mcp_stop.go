package api

import (
	"context"
	"errors"
	"regexp"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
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
	answer := func(applied bool, row store.TerminalSession, note string) map[string]any {
		return map[string]any{"applied": applied, "outcome_id": o.ID, "pipeline": key, "session_id": piece.SessionID, "session_state": string(row.State), "request_id": requestID, "note": note}
	}
	// A stop already asked under this request_id is read, whatever the pipeline shows now.
	if piece.SessionID != "" {
		if row, err := s.st.TerminalSessionFor(uid, piece.SessionID); err == nil {
			if op, err := s.st.TerminalOperationFor(uid, row.AgentID, "end", requestID); err == nil && op.SessionID == piece.SessionID {
				row, err = s.terminals.End(ctx, uid, piece.SessionID, requestID)
				if err != nil {
					return nil, mcpStopRefusal(err)
				}
				return answer(false, row, "This request_id already asked this worker to stop. That same request was sent again; nothing new was asked."), nil
			}
		}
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
	return answer(true, row, "The worker's session is ending on the machine. Its history is kept, and what it wrote stays in its folder and branch. Nothing was merged or closed, and the outcome is unchanged."), nil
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
