package terminalbroker

import (
	"context"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// Names the versions in nativeOpenCodeVersions (internal/acpagent/native_view.go); change both together.
	openCodeViewReason = "The shared terminal view needs OpenCode 1.19.5 or 1.19.6 on the machine."
	updateViewReason   = "Update reet on the machine to use the shared terminal view."
	viewNotOpened      = "the terminal view was not opened"
	runningViewReason  = "The shared terminal view opens only while the session is running and its machine is connected."
)

// NativeViewInfo is scoped by the same account/session and live connector as
// attachments. Availability describes this process, not just installed software.
func (b *Broker) NativeViewInfo(ctx context.Context, uid int64, session string) (terminalproto.NativeViewResult, error) {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return terminalproto.NativeViewResult{}, ErrDenied
	}
	if s.Tool != "opencode" {
		return terminalproto.NativeViewResult{Reason: terminalproto.ToolName(s.Tool) + " has no shared terminal view."}, nil
	}
	if !s.Structured || s.State != terminalproto.Running {
		return terminalproto.NativeViewResult{Reason: runningViewReason}, nil
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return terminalproto.NativeViewResult{}, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation || !caps.Capabilities.NativeView {
		return terminalproto.NativeViewResult{Reason: updateViewReason}, nil
	}
	reply, err := p.call(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: terminalproto.NativeView{}})
	if err != nil {
		return terminalproto.NativeViewResult{}, err
	}
	if answer, ok := reply.Body.(*terminalproto.NativeViewResult); ok {
		if !answer.Available && answer.Reason == "" {
			answer.Reason = openCodeViewReason
		}
		return *answer, nil
	}
	return terminalproto.NativeViewResult{Reason: openCodeViewReason}, nil
}
