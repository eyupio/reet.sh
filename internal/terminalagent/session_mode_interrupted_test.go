//go:build linux || darwin

package terminalagent

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// recordedSwapHost is testChatHost with a private layout, so its chats are
// written to the restart record a later connector process reads.
func recordedSwapHost(t *testing.T) (h *chatHost, home, layout string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	home, layout = t.TempDir(), t.TempDir()
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layout}})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		return &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: opts.OnEvent}, nil
	}
	return sup.attach(ctx, 1, (&sent{}).send, true, true), home, layout
}

// stopConnector is what a connector killed at this moment leaves on disk: a
// copy of its restart record, and of the terminals tmux keeps running.
func stopConnector(t *testing.T, layout string, shells *fakeShells) (string, *fakeShells) {
	t.Helper()
	left := t.TempDir()
	if data, err := os.ReadFile(filepath.Join(layout, "structured-chats.json")); err == nil {
		if err := os.WriteFile(filepath.Join(left, "structured-chats.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	tmux := newFakeShells()
	shells.mu.Lock()
	tmux.sessions = maps.Clone(shells.sessions)
	shells.mu.Unlock()
	return left, tmux
}

// resumedChat is a fake chat that reports the conversation it was opened on.
type resumedChat struct {
	*fakeChat
	id string
}

func (c resumedChat) SessionID() string { return c.id }

// restartConnector starts the next connector process on what the last one
// left, and reports every chat it starts.
func restartConnector(t *testing.T, home, layout string, tmux *fakeShells) <-chan acpagent.Options {
	t.Helper()
	previous := swapRecoveryShells
	swapRecoveryShells = func(context.Context, terminalhost.ManagerOptions) (swapSettler, func(), error) {
		return tmux, func() {}, nil
	}
	t.Cleanup(func() { swapRecoveryShells = previous })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layout}})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	started := make(chan acpagent.Options, 4)
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		started <- opts
		return resumedChat{&fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: opts.OnEvent}, opts.Resume}, nil
	}
	sup.attach(ctx, 1, (&sent{}).send, true, true)
	sup.startResume()
	return started
}

// recordedChatFields reads the restart record from disk, one map per chat by id.
func recordedChatFields(t *testing.T, layout string) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(layout, "structured-chats.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Chats []map[string]any `json:"chats"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, c := range file.Chats {
		out[c["id"].(string)] = c
	}
	return out
}

func waitForStart(t *testing.T, started <-chan acpagent.Options) acpagent.Options {
	t.Helper()
	select {
	case opts := <-started:
		return opts
	case <-time.After(5 * time.Second):
		t.Fatal("the next connector start reopened no chat")
		return acpagent.Options{}
	}
}

// A connector that stops after a swap to the TUI closed the chat and before
// the TUI started leaves no terminal: the next start reopens the chat.
func TestSwapToTerminalStoppedBetweenTheHalvesReopensTheChat(t *testing.T) {
	h, home, layout := recordedSwapHost(t)
	sw, shells := openSwapChat(t, h)
	shells.gate, shells.entered = make(chan struct{}), make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := sw.swap(context.Background(), "request-swap-000001", swapSession, toTerminal(home))
		done <- err
	}()
	<-shells.entered
	left, tmux := stopConnector(t, layout, shells)
	shells.mu.Lock()
	shells.createErr = errors.New("the connector stopped")
	shells.mu.Unlock()
	close(shells.gate)
	<-done

	opts := waitForStart(t, restartConnector(t, home, left, tmux))
	if opts.Resume != swapACP {
		t.Fatalf("reopened %q, want the chat's conversation %s", opts.Resume, swapACP)
	}
	if sessions, _ := tmux.List(t.Context()); len(sessions) != 0 {
		t.Fatalf("a terminal appeared: %+v", sessions)
	}
}

// A connector that stops after a swap to the chat ended the TUI and before the
// chat started leaves no chat: the next start opens it, and forgets the
// ended terminal so the id is reported once.
func TestSwapToChatStoppedBetweenTheHalvesOpensTheChat(t *testing.T) {
	h, home, layout := recordedSwapHost(t)
	shells := newFakeShells()
	if _, err := shells.Create(t.Context(), "request-0123456789", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
		t.Fatal(err)
	}
	shells.forgetGate, shells.forgetEntered = make(chan struct{}), make(chan struct{}, 1)
	sw := &agentSwitch{chats: h, shells: shells}
	done := make(chan error, 1)
	go func() {
		_, err := sw.swap(context.Background(), "request-swap-000001", swapSession, toChat(home))
		done <- err
	}()
	<-shells.forgetEntered
	left, tmux := stopConnector(t, layout, shells)
	close(shells.forgetGate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	opts := waitForStart(t, restartConnector(t, home, left, tmux))
	if opts.Resume != swapACP || !opts.Trust {
		t.Fatalf("opened %q trust %v, want %s with the switch's trust", opts.Resume, opts.Trust, swapACP)
	}
	if sessions, _ := tmux.List(t.Context()); len(sessions) != 0 {
		t.Fatalf("the ended terminal was kept beside the chat: %+v", sessions)
	}
}

// A swap whose TUI runs when the connector starts again (the swap to the TUI
// started it, or the swap to the chat had not ended it) keeps the TUI: the
// chat is not opened beside it on the same conversation. A TUI whose state
// cannot be read is left alone too, and the chat is kept for the next start.
func TestInterruptedSwapKeepsTheTerminalThatRuns(t *testing.T) {
	for _, tc := range []struct {
		name         string
		reconcileErr error
		keep         bool
	}{{"running", nil, false}, {"unreadable", terminalhost.ErrNotRunning, true}} {
		t.Run(tc.name, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			const other = "session-other00001"
			const otherACP = "ses_fake000000000000000000000002"
			now := time.Now().UnixMilli()
			data, err := json.Marshal(map[string]any{"version": 1, "chats": []map[string]any{
				{"id": swapSession, "title": "Chat", "tool": "opencode", "dir": home, "acpSessionId": swapACP, "trust": true, "updatedAt": now - 1000, "swapping": true},
				{"id": other, "title": "Other", "tool": "opencode", "dir": home, "acpSessionId": otherACP, "trust": true, "updatedAt": now},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(layout, "structured-chats.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			tmux := newFakeShells()
			tmux.reconcileErr = tc.reconcileErr
			if _, err := tmux.Create(t.Context(), "request-0123456789", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
				t.Fatal(err)
			}

			// Records reopen oldest first: once the other chat starts, the swapped one has been decided.
			if opts := waitForStart(t, restartConnector(t, home, layout, tmux)); opts.Resume != otherACP {
				t.Fatalf("opened %q beside the running TUI", opts.Resume)
			}
			if s, ok := tmux.sessions[swapSession]; !ok || s.State != terminalproto.Running {
				t.Fatalf("the TUI was touched: %+v", tmux.sessions)
			}
			rec, kept := recordedChatFields(t, layout)[swapSession]
			if kept != tc.keep || kept && rec["swapping"] != true {
				t.Fatalf("swapped chat's record = %v (kept %v), want kept %v and still marked", rec, kept, tc.keep)
			}
		})
	}
}

// A swap that finishes, or rolls back, leaves the record as a plain chat
// record: none for a TUI, an unmarked one for a chat.
func TestFinishedSwapLeavesNoMark(t *testing.T) {
	h, home, layout := recordedSwapHost(t)
	sw, shells := openSwapChat(t, h)
	recorded := func(want bool) {
		t.Helper()
		rec, ok := recordedChatFields(t, layout)[swapSession]
		if ok != want || ok && rec["swapping"] != nil {
			t.Fatalf("record = %v (present %v), want present %v and unmarked", rec, ok, want)
		}
	}
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toTerminal(home)); err != nil {
		t.Fatal(err)
	}
	recorded(false)
	if _, err := sw.swap(t.Context(), "request-swap-000002", swapSession, toChat(home)); err != nil {
		t.Fatal(err)
	}
	recorded(true)
	// A TUI that fails to start: the chat is restored, and so is its record.
	shells.createErr = terminalhost.ErrNotRunning
	if _, err := sw.swap(t.Context(), "request-swap-000003", swapSession, toTerminal(home)); !errors.Is(err, terminalhost.ErrNotRunning) {
		t.Fatalf("err = %v", err)
	}
	recorded(true)
	// A chat that fails to start: the TUI is restored, and the chat has no record.
	shells.createErr = nil
	if _, err := h.end(swapSession); err != nil {
		t.Fatal(err)
	}
	h.sup.forget(swapSession)
	if _, err := shells.Create(t.Context(), "request-0123456780", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
		t.Fatal(err)
	}
	h.sup.start = func(context.Context, acpagent.Options) (chatProcess, error) { return nil, errors.New("no chat") }
	if _, err := sw.swap(t.Context(), "request-swap-000004", swapSession, toChat(home)); err == nil {
		t.Fatal("the chat started")
	}
	recorded(false)
	if s, ok := shells.sessions[swapSession]; !ok || s.State != terminalproto.Running {
		t.Fatalf("the TUI was not restored: %+v", shells.sessions)
	}
}
