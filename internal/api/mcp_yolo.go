package api

import (
	"context"
	"errors"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const sessionYoloTool = "reet_set_session_yolo"

// The harness attests to its own conversation. Only the person in Reet can
// authorise that delegation. A tool argument alone never confers permission.
func (s *server) checkMCPYolo(uid, id int64, session string, enable, approved bool) error {
	mode, err := s.st.MCPYoloPermissionFor(uid, id, session)
	if err != nil {
		return errors.New("Use an active Read & manage connection. For a live chat it must have started the session and still have messaging access.")
	}
	if !enable {
		return nil
	}
	switch mode {
	case "allow", "full":
	case "ask":
		if !approved {
			return errors.New("Ask the user in this chat before enabling YOLO. Name the machine and session, explain automatic tool approval and any loss of sandboxing, and wait for an explicit yes. Only then set chat_approved=true.")
		}
	default:
		return errors.New("YOLO is off for this connection. Only the user can change it under Account → MCP access → Manage.")
	}
	if setting, err := s.yoloSetting(); err != nil || !setting.Allowed {
		return errors.New("YOLO must also be allowed in account Settings.")
	}
	return nil
}

func (s *server) setMCPSessionYolo(ctx context.Context, access mcpAccess, args map[string]any) (map[string]any, error) {
	session, _ := args["session_id"].(string)
	enable, ok := args["yolo"].(bool)
	if !access.canWrite() || access.Connection.ID <= 0 || !terminalproto.ValidID(session) || !ok {
		return nil, errors.New("A management connection, session_id and boolean yolo are required.")
	}
	uid := access.User.ID
	if err := s.checkMCPYolo(uid, access.Connection.ID, session, enable, args["chat_approved"] == true); err != nil {
		return nil, err
	}
	if err := s.terminals.SetChatYolo(ctx, uid, session, enable); err != nil {
		return nil, err
	}
	return map[string]any{"session_id": session, "yolo": enable}, nil
}
