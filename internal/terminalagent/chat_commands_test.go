//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type fakeCommandsChat struct {
	*fakeChat
	commands []terminalproto.ACPCommand
}

func (f *fakeCommandsChat) Controls() terminalproto.ACPControls {
	return terminalproto.ACPControls{Model: "stub/model", Options: []terminalproto.ACPSetting{}}
}
func (f *fakeCommandsChat) SetOption(context.Context, string, string) error { return nil }
func (f *fakeCommandsChat) Steer(context.Context, string, []acpagent.Attachment) (string, error) {
	return "rejected", nil
}
func (f *fakeCommandsChat) Commands() []terminalproto.ACPCommand { return f.commands }

func TestCommandsActionAnswersTheAnnouncedList(t *testing.T) {
	sup := newChatSupervisor(t.Context(), terminalhost.ManagerOptions{Home: t.TempDir()})
	h := &chatHost{sup: sup, link: &chatLink{}}
	want := []terminalproto.ACPCommand{{Name: "review", Description: "Review changes", Hint: "branch"}}
	sup.mu.Lock()
	sup.sessions["session-0123456789"] = &chatSession{id: "session-0123456789", state: terminalproto.Running, process: &fakeCommandsChat{fakeChat: &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}, commands: want}}
	sup.mu.Unlock()
	answer, err := h.control(t.Context(), "session-0123456789", terminalproto.ACPControl{Action: "commands"})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(answer.Commands) != fmt.Sprint(want) {
		t.Fatalf("commands = %+v", answer.Commands)
	}
	// The list travels alone: a full model catalogue beside it could not fit
	// one frame.
	if answer.Controls.Model != "" || answer.Controls.Options == nil {
		t.Fatalf("controls rode along with the commands: %+v", answer.Controls)
	}
	m := terminalproto.Message{Version: terminalproto.Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1, Body: &answer}
	if _, err := terminalproto.Encode(m); err != nil {
		t.Fatal(err)
	}
	other, err := h.control(t.Context(), "session-0123456789", terminalproto.ACPControl{Action: "get"})
	if err != nil || other.Commands != nil {
		t.Fatalf("a get carried commands: %+v %v", other, err)
	}
}

// A chat that is reopening after a restart has no process yet. That is "not
// now", so the controller keeps the messages queued for it.
func TestAChatBeingRestoredIsBusyNotClosed(t *testing.T) {
	sup := newChatSupervisor(t.Context(), terminalhost.ManagerOptions{Home: t.TempDir()})
	h := &chatHost{sup: sup, link: &chatLink{}}
	sup.mu.Lock()
	sup.sessions["session-0123456789"] = &chatSession{id: "session-0123456789", state: terminalproto.Running, busy: true}
	sup.mu.Unlock()
	if _, err := h.control(t.Context(), "session-0123456789", terminalproto.ACPControl{Action: "get"}); !errors.Is(err, terminalhost.ErrOperationConflict) {
		t.Fatalf("got %v, want a conflict", err)
	}
}

// A controller that did not negotiate acp-commands-v1 never asks for the list,
// so one that does is a protocol error and is never answered with it.
func TestCommandsActionNeedsItsFeature(t *testing.T) {
	in := &terminalproto.ACPControl{Action: "commands"}
	live := terminalproto.ACPFeature + "," + terminalproto.ACPLiveControlsFeature
	if bodyFeatureError(in, terminalproto.ParseFeatures(live)) == nil {
		t.Fatal("commands accepted without acp-commands-v1")
	}
	if err := bodyFeatureError(in, terminalproto.ParseFeatures(live+","+terminalproto.ACPCommandsFeature)); err != nil {
		t.Fatal(err)
	}
	if err := bodyFeatureError(&terminalproto.ACPControl{Action: "get"}, terminalproto.ParseFeatures(live)); err != nil {
		t.Fatal(err)
	}
}

// A provider on a reattach or a switch arrives only on a generation that negotiated acp-provider-keep-v1.
func TestProviderOnReattachOrSwitchNeedsItsFeature(t *testing.T) {
	live := terminalproto.LaunchFeature + "," + terminalproto.ACPFeature + "," + terminalproto.ACPHistoryFeature + "," + terminalproto.ChatReattachFeature + "," + terminalproto.SessionModeFeature
	id := "1793848855723_8zvJS_cli"
	for name, body := range map[string]terminalproto.Body{
		"reattach": &terminalproto.ChatReattach{Tool: "cline", Dir: "/tmp", ACPSessionID: id, Provider: "openrouter"},
		"switch":   &terminalproto.SessionMode{To: terminalproto.SessionModeChat, Tool: "cline", Dir: "/tmp", ACPSessionID: id, Provider: "openrouter"},
	} {
		if bodyFeatureError(body, terminalproto.ParseFeatures(live)) == nil {
			t.Fatalf("%s: a provider was accepted without acp-provider-keep-v1", name)
		}
		if err := bodyFeatureError(body, terminalproto.ParseFeatures(live+","+terminalproto.ACPProviderKeepFeature)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
