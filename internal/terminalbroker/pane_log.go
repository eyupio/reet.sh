package terminalbroker

import (
	"context"
	"errors"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	// ErrPaneLogUnsupported means the machine did not negotiate pane-log-v1:
	// its reet is too old to log a pane.
	ErrPaneLogUnsupported = errors.New("update reet on that machine to log a pane's output")
	// ErrPaneLogFailed means the machine could not start, stop or read the log.
	ErrPaneLogFailed = errors.New("that machine could not log this pane's output")
)

// PaneLog turns the log of the account's own running terminal session on or
// off on its machine, or reads its state. The log itself never comes here:
// the answer is whether it runs, where the machine keeps it and its size.
func (b *Broker) PaneLog(ctx context.Context, uid int64, session, action string) (store.TerminalSession, terminalproto.PaneLogState, error) {
	body := terminalproto.PaneLog{Action: action}
	state := terminalproto.PaneLogState{}
	if !terminalproto.ValidID(session) || action != terminalproto.PaneLogOn && action != terminalproto.PaneLogOff && action != terminalproto.PaneLogStatus {
		return store.TerminalSession{}, state, terminalproto.ErrInvalid
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return s, state, err
	}
	if s.Structured || s.State != terminalproto.Running {
		return s, state, store.ErrRemoteNotFound
	}
	// Stopping a log only ends a recording, so it reaches a machine whose
	// terminal access is off or that is locked, as ending a session does.
	p, err := b.peer(uid, s.AgentID, action != terminalproto.PaneLogOff)
	if err != nil {
		return s, state, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return s, state, ErrOffline
	}
	if !caps.Capabilities.PaneLog {
		return s, state, ErrPaneLogUnsupported
	}
	reply, err := p.call(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: body})
	if err != nil {
		return s, state, err
	}
	if answer, ok := reply.Body.(*terminalproto.PaneLogState); ok {
		return s, *answer, nil
	}
	if r, ok := reply.Body.(*terminalproto.Result); ok && r.Code == terminalproto.NotFound {
		return s, state, store.ErrRemoteNotFound
	}
	return s, state, ErrPaneLogFailed
}
