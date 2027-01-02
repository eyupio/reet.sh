package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
)

// executeMCPStartSession is reet_start_agent_session: the controller's own start (session_starts.go), answered at
// once. Every caller needs a writer account and management scope, and a connection confirm=true too; Gaffer and the
// browser are the person's own, and the server makes the request id they leave out.
func (s *server) executeMCPStartSession(ctx context.Context, access mcpAccess, args map[string]any) (map[string]any, error) {
	if !access.canWrite() {
		return nil, errors.New("Starting a session needs a writer account and a connection with management access. Nothing was started.")
	}
	str := func(key string) string { v, _ := args[key].(string); return strings.TrimSpace(v) }
	rid := str("request_id")
	// Asking again with a request id the account already has reads that start and starts nothing, so it needs no confirm.
	// The answer is then a read for good: if the start has gone since, startAgentSession refuses rather than starts.
	readOnly := gaffer.AskSkipped(ctx)
	if !access.inApp() && args["confirm"] != true {
		if !s.startKnown(access.User.ID, rid) {
			if reserved, _ := s.st.SessionStartReservedFor(access.User.ID, rid); reserved {
				return nil, errors.New(sentenceStartRestarted)
			}
			return nil, errors.New("Pass confirm=true only when the user has asked for exactly this session. Nothing was started.")
		}
		readOnly = true
	}
	if rid == "" && !access.inApp() {
		return nil, errors.New("Pass request_id: 32 lowercase hexadecimal characters you choose for this start and keep if you ask again. Nothing was started.")
	}
	fromTurn := false
	if rid == "" {
		rid = gafferSessionRequestID(ctx, args)
		fromTurn = rid != ""
	}
	st, err := s.startAgentSession(access.User.ID, sessionStartInput{
		FromTurn: fromTurn, MCPConnectionID: access.Connection.ID, MCPYolo: args["yolo"] == true || (access.Connection.FullControl() && args["yolo"] == nil), ChatApproved: args["chat_approved"] == true,
		RequestID: rid, Machine: str("machine"), ProjectID: str("project_id"), Folder: str("folder"), Repo: str("repo"),
		Tool: str("agent"), Model: str("model"), Effort: str("effort"), Prompt: str("prompt"), Where: str("where"), From: str("from"), ReadOnly: readOnly,
		By: map[bool]string{true: "gaffer", false: "mcp"}[access.inApp()],
	})
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(st)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out, nil
}
