package gaffer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// TerminalPermissionMode bounds what Gaffer may do in one raw terminal
// session. It lives in controller memory only: a restart fails closed to read.
type TerminalPermissionMode string

const (
	TerminalRead    TerminalPermissionMode = "read"
	TerminalPropose TerminalPermissionMode = "propose"
	TerminalUpdate  TerminalPermissionMode = "update"
)

func (m TerminalPermissionMode) valid() bool {
	return m == TerminalRead || m == TerminalPropose || m == TerminalUpdate
}

// TerminalPermission is the grant for one {account, terminal session} pair.
type TerminalPermission struct {
	SessionID string                 `json:"sessionId"`
	Mode      TerminalPermissionMode `json:"mode"`
	Revision  int64                  `json:"revision"`
	UpdatedAt int64                  `json:"updatedAt,omitempty"`
}

// TerminalAction is the typed review and execution payload of one terminal
// tool call.
type TerminalAction struct {
	Kind      string `json:"kind"`
	SessionID string `json:"sessionId"`
	Lines     int    `json:"lines,omitempty"`
	View      string `json:"view,omitempty"`
	Path      string `json:"path,omitempty"`
	Command   string `json:"command,omitempty"`
}

// TerminalPolicyDecision says what a permission mode allows for an action.
type TerminalPolicyDecision struct {
	Allowed              bool   `json:"allowed"`
	RequiresConfirmation bool   `json:"requiresConfirmation"`
	Code                 string `json:"code,omitempty"`
}

var (
	// ErrTerminalPermissionChanged means a grant changed after a request was
	// made; the request itself is stale.
	ErrTerminalPermissionChanged = errors.New("the terminal permission changed; review the request again")
	// ErrTerminalNoSession means the chat's session is not an owned, live raw terminal.
	ErrTerminalNoSession = errors.New("that terminal session is not available to this chat")
)

// TerminalAccess is the controller's terminal operations, kept behind an
// interface so the gaffer package does not import the broker.
type TerminalAccess interface {
	RunTerminalCommand(ctx context.Context, uid int64, sessionID, command string) error
	TerminalHistory(ctx context.Context, uid int64, sessionID string, lines int) ([]byte, error)
	InspectTerminalSession(ctx context.Context, uid int64, sessionID, view, path string) (terminalproto.InspectResult, error)
}

// SetTerminalAccess installs the controller's terminal operations.
func (s *Service) SetTerminalAccess(access TerminalAccess) { s.terminalAccess = access }

type terminalPermissionKey struct {
	uid     int64
	session string
}

func (s *Service) terminalPermissionLocked(uid int64, session string) TerminalPermission {
	if p, ok := s.terminalPermissions[terminalPermissionKey{uid, session}]; ok {
		return p
	}
	return TerminalPermission{SessionID: session, Mode: TerminalRead}
}

// terminalSession checks that session is an owned, unarchived raw terminal.
// A missing account role, an unknown session and a structured or archived one
// are all not found to the caller.
func (s *Service) terminalSession(uid int64, session string) (store.TerminalSession, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.TerminalSession{}, err
	}
	if !terminalproto.ValidID(session) {
		return store.TerminalSession{}, invalid("sessionId", "Choose a terminal session ID of 16 to 128 letters, digits, hyphens or underscores.")
	}
	row, err := s.store.TerminalSessionFor(uid, session)
	if err != nil || row.Structured {
		return store.TerminalSession{}, store.ErrNotFound
	}
	archived, err := s.store.TerminalArchivedFor(uid, session)
	if err != nil {
		return store.TerminalSession{}, err
	}
	if archived {
		return store.TerminalSession{}, store.ErrNotFound
	}
	return row, nil
}

// TerminalPermissionFor reads the grant for one terminal session, defaulting
// to read with revision zero when none was ever made.
func (s *Service) TerminalPermissionFor(uid int64, session string) (TerminalPermission, error) {
	if _, err := s.terminalSession(uid, session); err != nil {
		return TerminalPermission{}, err
	}
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	return s.terminalPermissionLocked(uid, session), nil
}

// SetTerminalPermission changes the grant on a matching revision. A mode that
// is already in place is returned unchanged.
func (s *Service) SetTerminalPermission(uid int64, session string, mode TerminalPermissionMode, revision int64) (TerminalPermission, error) {
	if _, err := s.terminalSession(uid, session); err != nil {
		return TerminalPermission{}, err
	}
	if !mode.valid() {
		return TerminalPermission{}, invalid("mode", "Choose read, propose or update.")
	}
	if revision < 0 {
		return TerminalPermission{}, invalid("revision", "Use the revision shown with the permission.")
	}
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	current := s.terminalPermissionLocked(uid, session)
	if revision != current.Revision {
		return current, ErrTerminalPermissionChanged
	}
	if mode == current.Mode {
		return current, nil
	}
	current.Mode, current.Revision, current.UpdatedAt = mode, current.Revision+1, time.Now().UnixMilli()
	s.terminalPermissions[terminalPermissionKey{uid, session}] = current
	return current, nil
}

func (s *Service) terminalMode(uid int64, session string) TerminalPermissionMode {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	return s.terminalPermissionLocked(uid, session).Mode
}

func (s *Service) terminalRevision(uid int64, session string) int64 {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	return s.terminalPermissionLocked(uid, session).Revision
}

func terminalDecision(mode TerminalPermissionMode, kind string) TerminalPolicyDecision {
	if kind != "command" {
		return TerminalPolicyDecision{Allowed: true}
	}
	switch mode {
	case TerminalPropose:
		return TerminalPolicyDecision{Allowed: true, RequiresConfirmation: true}
	case TerminalUpdate:
		return TerminalPolicyDecision{Allowed: true}
	}
	return TerminalPolicyDecision{Code: "permission_read"}
}

// terminalToolsFor offers the terminal tools a raw terminal session allows.
// Reads are always available; a command is offered only from propose upward.
func (s *Service) terminalToolsFor(uid int64, session string) map[string]HostTool {
	row, err := s.store.TerminalSessionFor(uid, session)
	if err != nil || row.Structured {
		return nil
	}
	if archived, err := s.store.TerminalArchivedFor(uid, session); err != nil || archived {
		return nil
	}
	out := map[string]HostTool{
		"reet_terminal_output": {
			Name: "reet_terminal_output", Title: "Read terminal output",
			Description: "Read the last lines this terminal session printed.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"lines":{"type":"integer","minimum":1,"maximum":2000}},"required":["lines"],"additionalProperties":false}`),
			ReadOnly:    true, Mode: "allow", OthersText: true,
		},
		"reet_terminal_inspect": {
			Name: "reet_terminal_inspect", Title: "Inspect session files",
			Description: "Read this terminal session's folder status, files, one file or its diff.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"view":{"type":"string","enum":["status","files","file","diff"]},"path":{"type":"string"}},"required":["view"],"additionalProperties":false}`),
			ReadOnly:    true, Mode: "allow", OthersText: true,
		},
	}
	mode := s.terminalMode(uid, session)
	run := HostTool{
		Name: "reet_terminal_run", Title: "Run a terminal command",
		Description: "Type one command, on one line, into this terminal session and press Enter. The command is exact; nothing is expanded or rewritten. Newlines, carriage returns and other control characters except tab are refused.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string","minLength":1,"maxLength":8000}},"required":["command"],"additionalProperties":false}`),
		Mode:        "allow",
	}
	if mode == TerminalPropose {
		run.Mode = "ask"
	}
	out[run.Name] = run
	return out
}

// terminalAction builds the typed action for a call. The target session always
// comes from the immutable conversation, never from model arguments.
func terminalAction(conversation store.GafferConversation, name, args string) (TerminalAction, error) {
	var in struct {
		Lines   int    `json:"lines"`
		View    string `json:"view"`
		Path    string `json:"path"`
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(args), &in); err != nil {
		return TerminalAction{}, invalid("tool", "Gaffer returned invalid terminal tool arguments. Nothing was run.")
	}
	action := TerminalAction{SessionID: conversation.SessionID}
	switch name {
	case "reet_terminal_output":
		if in.Lines < 1 || in.Lines > terminalproto.MaxHistoryLines {
			return TerminalAction{}, invalid("tool", "Read between 1 and 2,000 lines of terminal output.")
		}
		action.Kind, action.Lines = "output", in.Lines
	case "reet_terminal_inspect":
		switch in.View {
		case "status", "files":
			if in.Path != "" {
				return TerminalAction{}, invalid("tool", "That inspect view takes no path.")
			}
		case "file", "diff":
			if !terminalproto.ValidInspectPath(in.Path) || in.Path == "" || in.Path == "." {
				return TerminalAction{}, invalid("tool", "Choose a file inside this session's folder.")
			}
		default:
			return TerminalAction{}, invalid("tool", "Choose status, files, file or diff.")
		}
		action.Kind, action.View, action.Path = "inspect", in.View, in.Path
	case "reet_terminal_run":
		if (terminalproto.TerminalCommand{Command: in.Command}).Validate() != nil {
			return TerminalAction{}, invalid("tool", "Write one command on one line, of up to 8,000 UTF-8 bytes, with no control characters other than tab.")
		}
		action.Kind, action.Command = "command", in.Command
	default:
		return TerminalAction{}, invalid("tool", "That terminal tool is not available.")
	}
	return action, nil
}

func (a TerminalAction) stored() *store.GafferTerminalAction {
	return &store.GafferTerminalAction{Kind: a.Kind, SessionID: a.SessionID, Lines: a.Lines, View: a.View, Path: a.Path, Command: a.Command}
}

func (a TerminalAction) canonical() string {
	raw, _ := json.Marshal(a)
	return string(raw)
}

func sameTerminalAction(a, b TerminalAction) bool { return a == b }

// terminalReadResult runs an output or inspect view. Raw terminal and file
// text is returned to the model but only a short note is kept on the turn.
func (s *Service) terminalReadResult(ctx context.Context, uid int64, action TerminalAction) (string, string, error) {
	if s.terminalAccess == nil {
		return "", "", errors.New("this controller cannot read terminal sessions just now.")
	}
	switch action.Kind {
	case "output":
		data, err := s.terminalAccess.TerminalHistory(ctx, uid, action.SessionID, action.Lines)
		if err != nil {
			return "", "", err
		}
		return clipBytes(string(data), 12<<10), "Terminal output was read. Its raw text is not kept on this turn.", nil
	case "inspect":
		result, err := s.terminalAccess.InspectTerminalSession(ctx, uid, action.SessionID, action.View, action.Path)
		if err != nil {
			return "", "", err
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return "", "", err
		}
		return clipBytes(string(raw), 12<<10), "The session folder was inspected. Its raw result is not kept on this turn.", nil
	}
	return "", "", errors.New("that terminal action is not a read.")
}

// runTerminalTool handles a terminal call during a model turn. handled is
// false for every other tool.
func (s *Service) runTerminalTool(ctx context.Context, job *chatJob, c store.GafferConversation, turn *store.GafferTurn, tool HostTool, callID, args string) (result string, asked, handled bool, err error) {
	if !strings.HasPrefix(tool.Name, "reet_terminal_") {
		return "", false, false, nil
	}
	action, err := terminalAction(c, tool.Name, args)
	if err != nil {
		return "", false, true, err
	}
	record := store.GafferTurnTool{ID: callID, Name: tool.Name, Args: action.canonical(), Mode: tool.Mode, At: time.Now().UnixMilli(), SessionText: tool.SessionText, OthersText: tool.OthersText, TerminalAction: action.stored()}
	switch action.Kind {
	case "output", "inspect":
		live, kept, callErr := s.terminalReadResult(ctx, job.uid, action)
		record.Result = kept
		record.State = "ran"
		if callErr != nil {
			record.State, record.Result = "failed", callErr.Error()
		}
		turn.Tools = append(turn.Tools, record)
		s.audit(job.uid, "gaffer-tool-call", map[string]any{"tool": tool.Name, "mode": "allow", "ok": callErr == nil, "conversation": c.ID, "turn": turn.ID})
		if callErr != nil {
			return "The tool failed and changed nothing it did not report: " + callErr.Error(), false, true, nil
		}
		return clipBytes(live, 12<<10), false, true, nil
	case "command":
		mode := s.terminalMode(job.uid, c.SessionID)
		decision := terminalDecision(mode, action.Kind)
		if !decision.Allowed {
			record.State, record.Code = "denied", decision.Code
			record.Result = "Not run: commands are not allowed in this session. Ask the user for permission."
			turn.Tools = append(turn.Tools, record)
			s.audit(job.uid, "gaffer-tool-denied", map[string]any{"tool": tool.Name, "code": decision.Code, "conversation": c.ID, "turn": turn.ID})
			return record.Result, false, true, nil
		}
		if tool.Mode == "ask" || decision.RequiresConfirmation {
			record.State, record.Mode, record.GrantRevision = "pending", "ask", s.terminalRevision(job.uid, c.SessionID)
			turn.Tools = append(turn.Tools, record)
			s.audit(job.uid, "gaffer-tool-proposed", map[string]any{"tool": tool.Name, "conversation": c.ID, "turn": turn.ID})
			return "This call was NOT run. It is shown to the user, who must approve it in the chat before it runs. Tell them plainly what you have asked to do and that it waits for their approval.", true, true, nil
		}
		callErr := s.runTerminalCommand(ctx, job.uid, action)
		record.State, record.Result = "ran", "The command was typed into the terminal."
		if callErr != nil {
			record.State, record.Result = "failed", callErr.Error()
		}
		turn.Tools = append(turn.Tools, record)
		s.audit(job.uid, "gaffer-tool-call", map[string]any{"tool": tool.Name, "mode": "allow", "ok": callErr == nil, "conversation": c.ID, "turn": turn.ID})
		if callErr != nil {
			return "The tool failed and changed nothing it did not report: " + callErr.Error(), false, true, nil
		}
		return record.Result, false, true, nil
	}
	return "", false, true, nil
}

func (s *Service) runTerminalCommand(ctx context.Context, uid int64, action TerminalAction) error {
	if s.terminalAccess == nil {
		return errors.New("this controller cannot run terminal commands just now.")
	}
	return s.terminalAccess.RunTerminalCommand(ctx, uid, action.SessionID, action.Command)
}
