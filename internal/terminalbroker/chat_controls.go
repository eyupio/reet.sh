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
	var log *chatLog
	if in.Action == "get" || in.Action == "set" {
		log = b.chatLog(uid, session)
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
	if in.Action == "steer" {
		err := b.settleYoloRecheck(ctx, uid, session, messageNotSent)
		if errors.Is(err, ErrACPBusy) {
			// From a steer that error leaves open whether the agent has the message, and here it does not.
			err = &ProjectNoYoloError{Sentence: "reet is still opening this chat again, so " + messageNotSent + ". Try again.", Unread: true}
		}
		if err != nil {
			return terminalproto.ACPControlResult{}, err
		}
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &in}, chatCallTimeout)
	if err != nil {
		b.forgetLostSet(log, uid, session, in, err)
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
		log.categories = map[string]string{}
		for _, o := range answer.Controls.Options {
			log.categories[o.ID] = o.Category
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
		// A confirmed model that differs from the stored one (a set, or the agent changing its own) leaves the
		// stored context size describing the old model's window.
		row, rerr := b.st.TerminalSessionFor(uid, session)
		if rerr != nil {
			return *answer, rerr
		}
		if answer.Controls.Model != "" && row.Model != answer.Controls.Model {
			if err = b.st.ClearTerminalSessionContext(uid, session); err != nil {
				return *answer, err
			}
		}
		if err = b.st.RecordTerminalControlsFor(uid, session, answer.Controls.Model, effort); err != nil {
			return *answer, err
		}
	}
	return *answer, nil
}

// forgetLostSet clears what a failed set may have changed. A request that was never written (callWithin's own
// ErrOffline, not a reply lost after the write) changed nothing, so the row stays. Anything else may have been
// applied: only the setting the set named is cleared, the model alone being cleared with a source, whose catalogue
// it replaces. A setting not seen in an earlier answer (the id "model" aside) cannot be named, so model and effort go.
func (b *Broker) forgetLostSet(log *chatLog, uid int64, session string, in terminalproto.ACPControl, err error) {
	var lost errReplyLost
	if in.Action != "set" || errors.Is(err, ErrOffline) && !errors.As(err, &lost) {
		return
	}
	category := log.categories[in.ConfigID]
	if category == "" && in.ConfigID == "model" {
		category = "model"
	}
	row, rerr := b.st.TerminalSessionFor(uid, session)
	if rerr != nil {
		return
	}
	model, effort := row.Model, row.Effort
	switch category {
	case "model":
		model = ""
	case "thought_level":
		effort = ""
	case "provider":
		model = ""
		_ = b.st.RecordTerminalProviderFor(uid, session, "")
	default:
		model, effort = "", ""
	}
	_ = b.st.RecordTerminalControlsFor(uid, session, model, effort)
}
