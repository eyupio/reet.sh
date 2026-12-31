//go:build linux || darwin

package terminalagent

import (
	"context"
	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type liveChatControls interface {
	Controls() terminalproto.ACPControls
	SetOption(context.Context, string, string) error
	Steer(context.Context, string, []acpagent.Attachment) (string, error)
	Commands() []terminalproto.ACPCommand
}

func (h *chatHost) control(ctx context.Context, session string, in terminalproto.ACPControl) (terminalproto.ACPControlResult, error) {
	cs := h.find(session)
	if cs == nil {
		return terminalproto.ACPControlResult{}, terminalhost.ErrSessionMissing
	}
	h.sup.mu.Lock()
	process, state, quiet, hide := cs.process, cs.state, cs.quiet, cs.hide
	h.sup.mu.Unlock()
	// A chat reopening after a restart is recorded as running before it has a process.
	if quiet || state != terminalproto.Running || process == nil {
		return terminalproto.ACPControlResult{}, terminalhost.ErrOperationConflict
	}
	controls, ok := process.(liveChatControls)
	if !ok {
		return terminalproto.ACPControlResult{}, terminalhost.ErrLaunchUnavailable
	}
	answer := terminalproto.ACPControlResult{}
	var err error
	switch in.Action {
	case "commands":
		// Alone, without the controls snapshot: a full model catalogue and a
		// full command list together would not fit one frame.
		answer.Controls.Options = []terminalproto.ACPSetting{}
		answer.Commands = hide.commands(controls.Commands())
		return answer, nil
	case "get":
	case "set":
		wasWorking := process.Working()
		h.sup.mu.Lock()
		busyBlocking := cs.busy && !wasWorking
		inUse := cs.changing || cs.quiet
		if inUse || busyBlocking {
			h.sup.mu.Unlock()
			return answer, terminalhost.ErrOperationConflict
		}
		cs.changing = true
		h.sup.mu.Unlock()
		defer func() { h.sup.mu.Lock(); cs.changing = false; h.sup.mu.Unlock() }()

		err = controls.SetOption(ctx, in.ConfigID, in.Value)
		if err != nil {
			answer.Error = "The agent did not confirm that setting. Check its current value before trying again."
			err = nil
		}
		readback := hide.controls(controls.Controls())
		h.sup.mu.Lock()
		cs.model = readback.Model
		cs.effort = ""
		for _, o := range readback.Options {
			if o.Category == "thought_level" {
				cs.effort = o.Current
			}
		}
		if p := providerOf(readback.Options); p != "" {
			cs.provider = p
		}
		h.sup.mu.Unlock()
		if h.sup.registry != nil {
			h.sup.registry.setControls(session, readback)
		}
		h.sup.mu.Lock()
		cs.changing = false
		h.sup.mu.Unlock()
	case "steer":
		var images []acpagent.Attachment
		if len(in.Images) > 0 {
			if !process.ImagesSupported() {
				return answer, errAttachmentUnavailable
			}
			images, err = h.sup.readAttachments(in.Images)
			if err != nil {
				return answer, err
			}
		}
		answer.Outcome, err = controls.Steer(ctx, in.Text, images)
		// An uncertain steer needs a typed outcome, not an error that a caller
		// might mistake for proof that the message was never consumed.
		if answer.Outcome == "unknown" {
			err = nil
		}
	}
	answer.Controls = h.forConnection(hide.controls(controls.Controls()))
	h.sup.mu.Lock()
	answer.Controls.Working = answer.Controls.Working || cs.busy
	answer.Controls.Configuring = answer.Controls.Configuring || cs.changing
	h.sup.mu.Unlock()
	return answer, err
}

// forConnection shapes a controls snapshot for this connection. A controller
// that negotiated acp-model-catalogue-v1 reads the whole model list; an older
// one keeps the 16 values its decoder and frame budget were sized for. A
// controller that did not negotiate acp-provider-v1 never sees the provider
// setting, and one without acp-background-v1 never sees the background count.
// The session keeps every value and setting either way, so a
// reconnect with the feature gets the full snapshot without asking the agent
// again.
func (h *chatHost) forConnection(state terminalproto.ACPControls) terminalproto.ACPControls {
	if !h.link.background {
		state.Background = 0
	}
	if h.link.catalogue && h.link.provider {
		return state
	}
	options := make([]terminalproto.ACPSetting, 0, len(state.Options))
	for _, option := range state.Options {
		if option.Category == "provider" && !h.link.provider {
			continue
		}
		if option.Category == "model" && !h.link.catalogue && len(option.Values) > terminalproto.MaxACPThoughtLevelValues {
			option.Values = option.Values[:terminalproto.MaxACPThoughtLevelValues]
		}
		options = append(options, option)
	}
	state.Options = options
	return state
}
