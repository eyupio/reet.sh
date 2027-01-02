package api

import (
	"context"
	"errors"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	listAgentSessions   = "reet_list_agent_sessions"
	stopAgentSession    = "reet_stop_agent_session"
	closeAgentSession   = "reet_close_agent_session"
	archiveAgentSession = "reet_archive_agent_session"
)

func mcpSessionControl(name string) bool {
	switch name {
	case listAgentSessions, stopAgentSession, closeAgentSession, archiveAgentSession:
		return true
	}
	return false
}

func (s *server) executeSessionControl(ctx context.Context, a mcpAccess, name string, args map[string]any) (map[string]any, error) {
	uid, id := a.User.ID, a.Connection.ID
	denied := errors.New("Full control on an active management connection and an account-owned standalone chat are required.")
	if !a.canWrite() || !a.Connection.FullControl() {
		return nil, denied
	}
	if name == listAgentSessions {
		offset, _ := args["offset"].(float64)
		if offset < 0 || offset > 1<<31 || float64(int(offset)) != offset {
			return nil, errors.New("Invalid offset.")
		}
		rows, err := s.st.MCPAgentSessions(uid, id, int(offset))
		if err != nil {
			return nil, err
		}
		more := len(rows) > 100
		if more {
			rows = rows[:100]
		}
		out := map[string]any{"items": rows, "count": len(rows), "offset": int(offset), "has_more": more, "next_offset": nil}
		if more {
			out["next_offset"] = int(offset) + len(rows)
		}
		return out, nil
	}
	session, _ := args["session_id"].(string)
	if !terminalproto.ValidID(session) || !s.st.FullMCPChat(uid, id, session) {
		return nil, denied
	}
	if args["confirm"] != true {
		return nil, errors.New("Confirm the requested session action first.")
	}
	if err := s.fenceRefusal(); err != nil {
		return nil, err
	}
	t, err := s.st.TerminalSessionFor(uid, session)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"session_id": session, "applied": true}
	switch name {
	case stopAgentSession:
		if err := s.terminals.CancelChat(ctx, uid, session); err != nil {
			return nil, err
		}
	case closeAgentSession:
		request, _ := args["request_id"].(string)
		if len(request) != 32 || strings.Trim(request, "0123456789abcdef") != "" {
			return nil, errors.New("Use a stable 32-character lowercase hex request_id.")
		}
		if t.State.ReservesQuota() {
			t, err = s.terminals.End(ctx, uid, session, request, false)
			if err != nil {
				return nil, err
			}
		} else {
			out["applied"] = false
		}
		out["state"] = t.State
	case archiveAgentSession:
		if err := s.st.ArchiveMCPChat(uid, id, session); err != nil {
			return nil, errors.New("Only a closed chat with no worktree can be archived here. Check the worktree in reet first.")
		}
		s.terminals.CloseChat(uid, session)
	default:
		return nil, denied
	}
	s.event(uid, "mcp", name, "", map[string]any{"session": session, "connection": id})
	return out, nil
}
