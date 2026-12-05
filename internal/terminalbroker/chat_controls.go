package terminalbroker

import (
	"context"
	"errors"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var ErrLiveControlsUnsupported = errors.New("Update reet on this machine to use live chat controls.")

var ErrChatCommandsUnsupported = errors.New("Update reet on this machine to see the agent's commands.")

// ChatControl uses session runtime capabilities, never static option guesses.
// Uncertain steering results are returned unchanged for queue reconciliation.
func (b *Broker) ChatControl(ctx context.Context, uid int64, session string, in terminalproto.ACPControl) (terminalproto.ACPControlResult, error) {
	if in.Action == "get" || in.Action == "set" {
		log := b.chatLog(uid, session)
		log.controlMu.Lock()
		defer log.controlMu.Unlock()
	}
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return terminalproto.ACPControlResult{}, err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return terminalproto.ACPControlResult{}, err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return terminalproto.ACPControlResult{}, ErrOffline
	}
	if in.Action == "commands" && !caps.Capabilities.ACPCommands {
		return terminalproto.ACPControlResult{}, ErrChatCommandsUnsupported
	}
	if _, ok := caps.Capabilities.ChatAgent(s.Tool); !ok || !caps.Capabilities.ACPLiveControls {
		return terminalproto.ACPControlResult{}, ErrLiveControlsUnsupported
	}
	if len(in.Images) > 0 && !caps.Capabilities.ACPImages {
		return terminalproto.ACPControlResult{}, ErrACPImagesUnsupported
	}
	if len(in.Text) > terminalproto.MaxChatPromptBytes && !caps.Capabilities.ACPLongPrompt {
		return terminalproto.ACPControlResult{}, ErrACPLongPromptUnsupported
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &in}, chatCallTimeout)
	if err != nil {
		if in.Action == "set" {
			_ = b.st.RecordTerminalControlsFor(uid, session, "", "")
		}
		return terminalproto.ACPControlResult{}, err
	}
	answer, ok := reply.Body.(*terminalproto.ACPControlResult)
	if !ok {
		if err := chatAck(reply, nil); err != nil {
			return terminalproto.ACPControlResult{}, err
		}
		return terminalproto.ACPControlResult{}, ErrACPBusy
	}
	readOrSet := in.Action == "set" || in.Action == "get"
	if readOrSet && !answer.Controls.Configuring {
		effort, provider := "", ""
		for _, o := range answer.Controls.Options {
			switch o.Category {
			case "thought_level":
				effort = o.Current
			case "provider":
				provider = o.Current
			}
		}
		// Only a confirmed source is kept; a chat that listed none leaves the recorded one.
		if provider != "" {
			if err = b.st.RecordTerminalProviderFor(uid, session, provider); err != nil {
				return *answer, err
			}
		}
		if err = b.st.RecordTerminalControlsFor(uid, session, answer.Controls.Model, effort); err != nil {
			return *answer, err
		}
	}
	return *answer, nil
}
