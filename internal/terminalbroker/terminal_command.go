package terminalbroker

import (
	"context"
	"errors"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// ErrTerminalCommandUnsupported means the machine did not negotiate
	// terminal-command-v1; nothing was sent.
	ErrTerminalCommandUnsupported = errors.New("machine does not support terminal commands")
	// ErrTerminalCommandDenied means the session is not an owned raw terminal
	// session, or the machine refused the command.
	ErrTerminalCommandDenied = errors.New("terminal command refused")
)

// TerminalCommandCallTimeout is the controller's deadline for one literal
// command and its single Enter. Typing is local; this only waits for the ack.
var TerminalCommandCallTimeout = 10 * time.Second

// RunTerminalCommand types one exact command and one Enter into an owned raw
// terminal session. It never reads or changes the browser's terminal stream.
func (b *Broker) RunTerminalCommand(ctx context.Context, uid int64, sessionID, command string) error {
	req := terminalproto.TerminalCommand{Command: command}
	if req.Validate() != nil || !terminalproto.ValidID(sessionID) {
		return terminalproto.ErrInvalid
	}
	s, err := b.st.TerminalSessionFor(uid, sessionID)
	if err != nil || s.Structured {
		return ErrTerminalCommandDenied
	}
	if archived, err := b.st.TerminalArchivedFor(uid, sessionID); err != nil || archived {
		return ErrTerminalCommandDenied
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	if !caps.Capabilities.TerminalCommand {
		return ErrTerminalCommandUnsupported
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: sessionID, Body: req}, TerminalCommandCallTimeout)
	body, err := p.answer(ctx, reply, err)
	if err != nil {
		return err
	}
	result, ok := body.(*terminalproto.Result)
	if !ok {
		return ErrMachineAnswer
	}
	if result.Code != terminalproto.OK {
		return ErrTerminalCommandDenied
	}
	return nil
}
