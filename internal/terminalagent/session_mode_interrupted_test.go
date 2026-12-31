//go:build linux || darwin

package terminalagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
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

// settleShells is the tmux a restarted connector settles an interrupted swap
// against. reconcile, when set, answers the nth Reconcile and may change the
// entries as a real reconcile does; listErr and forgetErr fail those calls.
type settleShells struct {
	*fakeShells
	reconcile          func(n int, f *fakeShells) error
	listErr, forgetErr error
	reconciles         atomic.Int32
}

func (s *settleShells) Reconcile(context.Context) error {
	n := int(s.reconciles.Add(1))
	if s.reconcile == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconcile(n, s.fakeShells)
}

func (s *settleShells) List(ctx context.Context) ([]terminalhost.ManagedSession, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.fakeShells.List(ctx)
}

func (s *settleShells) Forget(ctx context.Context, id string) error {
	if s.forgetErr != nil {
		return s.forgetErr
	}
	return s.fakeShells.Forget(ctx, id)
}

// restarted is a connector started again on what the last one left: every
// chat it starts, and what it sent the controller.
type restarted struct {
	sup     *chatSupervisor
	started chan acpagent.Options
	out     *sent
}

// restartConnector starts the next connector process on layout, settling
// against what open gives. Each chat it starts replays one message first,
// as session/load does.
func restartConnector(t *testing.T, home, layout string, open func() (swapSettler, error)) restarted {
	t.Helper()
	previous, wait, poll := swapRecoveryShells, swapSettleWait, swapSettlePoll
	swapRecoveryShells = func(context.Context, terminalhost.ManagerOptions) (swapSettler, func(), error) {
		shells, err := open()
		return shells, func() {}, err
	}
	swapSettleWait, swapSettlePoll = settleWaitInTests, 10*time.Millisecond
	t.Cleanup(func() { swapRecoveryShells, swapSettleWait, swapSettlePoll = previous, wait, poll })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var locked atomic.Bool
	lockAtStart := restartLockAtStart
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layout, Socket: restartSocket}, Locked: locked.Load})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	gate, beforeReplay := restartGate, restartBeforeReplay
	r := restarted{sup: sup, started: make(chan acpagent.Options, 4), out: &sent{}}
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		if gate != nil && opts.Resume != swapACP {
			<-gate
		}
		if lockAtStart {
			locked.Store(true)
		}
		r.started <- opts
		if beforeReplay != nil && opts.Resume == swapACP {
			<-beforeReplay
		}
		opts.OnEvent(acpagent.Event{Kind: "agent", MessageID: "msg_replayed", Text: "replayed"})
		return resumedChat{&fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: opts.OnEvent}, opts.Resume}, nil
	}
	if !restartDetached {
		sup.attach(ctx, 1, r.out.send, true, true)
	}
	sup.startResume()
	return r
}

// restartSocket is the tmux socket a restarted connector's layout names, and
// restartGate, when set, holds the start of every chat but the swapped one.
var (
	restartSocket string
	restartGate   chan struct{}
	// restartDetached starts the connector with no control connection.
	restartDetached bool
	// restartBeforeReplay, when set, holds the swapped chat's replay.
	restartBeforeReplay chan struct{}
	// restartLockAtStart locks the machine while a chat is being reopened.
	restartLockAtStart bool
)

// settleWaitInTests is how long a restarted connector in these tests asks tmux.
var settleWaitInTests = 300 * time.Millisecond

// on is an open that always gives shells.
func on(shells swapSettler) func() (swapSettler, error) {
	return func() (swapSettler, error) { return shells, nil }
}

// texts is every chat message text the restarted connector sent.
func (r restarted) texts() []string {
	r.out.mu.Lock()
	defer r.out.mu.Unlock()
	var out []string
	for _, m := range r.out.msgs {
		if e, ok := m.Body.(*terminalproto.ACPEvent); ok && e.Text != "" {
			out = append(out, e.Text)
		}
	}
	return out
}

// writeMarkedRecord writes the restart record a swap left marked as moving to
// mode to, after attempts failed starts, beside an unmarked chat when other.
func writeMarkedRecord(t *testing.T, home, layout, to string, attempts int) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"version": 1, "chats": []map[string]any{
		{"id": swapSession, "title": "Chat", "tool": "opencode", "dir": home, "acpSessionId": swapACP, "trust": true,
			"updatedAt": time.Now().UnixMilli(), "swapping": to, "attempts": attempts},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout, "structured-chats.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// tmuxWith is a fake tmux holding the swapped session's terminal entry in state.
func tmuxWith(t *testing.T, state terminalproto.SessionState) *settleShells {
	t.Helper()
	f := newFakeShells()
	f.sessions[swapSession] = terminalhost.ManagedSession{ID: swapSession, Title: "Chat", Tool: "opencode", State: state, CreatedAt: 1, UpdatedAt: 1}
	return &settleShells{fakeShells: f}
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
		Chats     []map[string]any `json:"chats"`
		VarsChats []map[string]any `json:"varsChats"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, c := range append(file.Chats, file.VarsChats...) {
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

// leftUnsettled waits until the restarted connector has given up on the swap
// for this start, and checks it opened no chat and left the record marked
// with attempts failed starts counted, or dropped it when keep is false.
func leftUnsettled(t *testing.T, r restarted, layout string, attempts float64, keep bool) {
	t.Helper()
	waitUntil(t, "the swap left for the next start", func() bool {
		rec, ok := recordedChatFields(t, layout)[swapSession]
		return !keep && !ok || keep && ok && rec["attempts"] == attempts
	})
	if rec, ok := recordedChatFields(t, layout)[swapSession]; ok && rec["swapping"] != terminalproto.SessionModeTerminal {
		t.Fatalf("record lost its mark: %v", rec)
	}
	if len(r.started) != 0 {
		t.Fatal("a chat was opened while the TUI could not be checked")
	}
}

// A connector that stops after a swap to the TUI closed the chat and before
// the TUI started leaves no terminal: the next start reopens the chat, which
// the controller still shows, so its replay is dropped.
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

	r := restartConnector(t, home, left, on(&settleShells{fakeShells: tmux}))
	if opts := waitForStart(t, r.started); opts.Resume != swapACP {
		t.Fatalf("reopened %q, want the chat's conversation %s", opts.Resume, swapACP)
	}
	waitUntil(t, "the reopened chat's notice", func() bool { return len(r.texts()) > 0 })
	if got := r.texts(); len(got) != 1 || !strings.HasPrefix(got[0], "This chat was restored after reet restarted") {
		t.Fatalf("sent %q, want only the restored notice and no replay", got)
	}
	if sessions, _ := tmux.List(t.Context()); len(sessions) != 0 {
		t.Fatalf("a terminal appeared: %+v", sessions)
	}
	if rec := recordedChatFields(t, left)[swapSession]; rec == nil || rec["swapping"] != nil {
		t.Fatalf("reopened chat's record = %v, want it unmarked", rec)
	}
}

// A connector that stops after a swap to the chat ended the TUI and before the
// chat started leaves no chat: the next start opens it with its replay, since
// the controller showed a TUI, says so, and forgets the ended terminal so the
// id is reported once.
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

	r := restartConnector(t, home, left, on(&settleShells{fakeShells: tmux}))
	if opts := waitForStart(t, r.started); opts.Resume != swapACP || !opts.Trust {
		t.Fatalf("opened %q trust %v, want %s with the switch's trust", opts.Resume, opts.Trust, swapACP)
	}
	waitUntil(t, "the opened chat's notice", func() bool { return len(r.texts()) > 1 })
	got := r.texts()
	if len(got) != 2 || got[0] != "replayed" || strings.Contains(got[1], "restored") || !strings.Contains(got[1], "from the agent’s TUI to Gaffer") {
		t.Fatalf("sent %q, want the replay, then a notice that does not call the chat restored", got)
	}
	// The chat is announced with its conversation before the agent starts, so
	// the controller can adopt the row as a chat before the replay arrives.
	announced, replayed := -1, -1
	r.out.mu.Lock()
	for i, m := range r.out.msgs {
		switch b := m.Body.(type) {
		case *terminalproto.SessionChanged:
			if announced < 0 && b.State == terminalproto.Running && b.ACPSessionID == swapACP {
				announced = i
			}
		case *terminalproto.ACPEvent:
			if b.Text == "replayed" {
				replayed = i
			}
		}
	}
	r.out.mu.Unlock()
	if announced < 0 || announced > replayed {
		t.Fatalf("announced at %d, replay at %d: want the announcement first", announced, replayed)
	}
	if sessions, _ := tmux.List(t.Context()); len(sessions) != 0 {
		t.Fatalf("the ended terminal was kept beside the chat: %+v", sessions)
	}
}

// A lock taken while a chat from the TUI is reopening stops it, and the
// controller, already told of the chat, is told it ended; the record stays.
func TestSwapToChatStoppedByALockIsReportedEnded(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeChat, 0)
	restartLockAtStart = true
	t.Cleanup(func() { restartLockAtStart = false })
	r := restartConnector(t, home, layout, on(tmuxWith(t, terminalproto.Ended)))
	waitForStart(t, r.started)
	waitUntil(t, "the chat reported ended", func() bool {
		r.out.mu.Lock()
		defer r.out.mu.Unlock()
		for _, m := range r.out.msgs {
			if b, ok := m.Body.(*terminalproto.SessionChanged); ok && m.SessionID == swapSession && b.State == terminalproto.Exited {
				return true
			}
		}
		return false
	})
	if recordedChatFields(t, layout)[swapSession] == nil {
		t.Fatal("the lock dropped the record")
	}
}

// A connection that attaches after the chat from the TUI started, but before
// its agent replays, is told of the chat before the replay goes out live.
func TestSwapToChatAnnouncedOnALinkThatAttachesBeforeTheReplay(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeChat, 0)
	hold := make(chan struct{})
	restartDetached, restartBeforeReplay = true, hold
	t.Cleanup(func() { restartDetached, restartBeforeReplay = false, nil })
	r := restartConnector(t, home, layout, on(tmuxWith(t, terminalproto.Ended)))
	waitForStart(t, r.started)
	r.sup.attach(t.Context(), 1, r.out.send, true, true)
	close(hold)
	waitUntil(t, "the replay sent", func() bool { return len(r.texts()) > 0 })
	r.out.mu.Lock()
	defer r.out.mu.Unlock()
	if b, ok := r.out.msgs[0].Body.(*terminalproto.SessionChanged); !ok || b.State != terminalproto.Running || b.ACPSessionID != swapACP {
		t.Fatalf("first message %#v, want the chat announced", r.out.msgs[0].Body)
	}
}

// A chat reopened from the TUI before the control connection attaches buffers
// its replay; the connection that attaches is told of the chat before the
// replay, so the controller adopts the row before reading it.
func TestSwapToChatRecoveredBeforeTheLinkIsAnnouncedFirst(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeChat, 0)
	restartDetached = true
	t.Cleanup(func() { restartDetached = false })
	tmux := tmuxWith(t, terminalproto.Ended)
	r := restartConnector(t, home, layout, on(tmux))
	waitForStart(t, r.started)
	waitUntil(t, "the replay and notice buffered", func() bool {
		r.sup.mu.Lock()
		defer r.sup.mu.Unlock()
		cs := r.sup.sessions[swapSession]
		return cs != nil && len(cs.outbox) >= 2
	})
	r.sup.attach(t.Context(), 1, r.out.send, true, true)
	r.out.mu.Lock()
	defer r.out.mu.Unlock()
	if len(r.out.msgs) < 3 {
		t.Fatalf("sent %d messages, want the announcement and two events", len(r.out.msgs))
	}
	if b, ok := r.out.msgs[0].Body.(*terminalproto.SessionChanged); !ok || b.State != terminalproto.Running || b.ACPSessionID != swapACP {
		t.Fatalf("first message %#v, want the chat announced", r.out.msgs[0].Body)
	}
	for _, m := range r.out.msgs[1:] {
		if _, ok := m.Body.(*terminalproto.SessionChanged); ok {
			t.Fatalf("announced again after the replay began: %#v", m.Body)
		}
	}
}

// A swap whose TUI runs when the connector starts again (the swap to the TUI
// started it, or the swap to the chat had not ended it) keeps the TUI: no chat
// is opened beside it on the same conversation, and the record goes.
func TestInterruptedSwapKeepsTheTerminalThatRuns(t *testing.T) {
	for _, to := range []string{terminalproto.SessionModeTerminal, terminalproto.SessionModeChat} {
		t.Run(to, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			writeMarkedRecord(t, home, layout, to, 0)
			tmux := tmuxWith(t, terminalproto.Running)
			r := restartConnector(t, home, layout, on(tmux))
			waitUntil(t, "the record dropped", func() bool { return recordedChatFields(t, layout)[swapSession] == nil })
			if len(r.started) != 0 {
				t.Fatal("a chat was opened beside the running TUI")
			}
			if tmux.sessions[swapSession].State != terminalproto.Running {
				t.Fatalf("the TUI was touched: %+v", tmux.sessions)
			}
			// The controller, told while the swap was hidden that the session
			// is the chat, is told it runs as the TUI: running, no agent session id.
			waitUntil(t, "the TUI reported", func() bool {
				r.out.mu.Lock()
				defer r.out.mu.Unlock()
				for _, m := range r.out.msgs {
					if b, ok := m.Body.(*terminalproto.SessionChanged); ok && m.SessionID == swapSession && b.State == terminalproto.Running && b.ACPSessionID == "" {
						return true
					}
				}
				return false
			})
			if r.sup.hold(swapSession) {
				r.sup.unhold(swapSession)
			} else {
				t.Fatal("the session is still hidden after it was reported")
			}
		})
	}
}

// After a reboot tmux may start after reet: the connector keeps asking, and
// once tmux answers that the TUI is gone (its entry lost) the chat reopens.
func TestInterruptedSwapWaitsForTmuxAfterAReboot(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
	tmux := tmuxWith(t, terminalproto.Running)
	tmux.reconcile = func(n int, f *fakeShells) error {
		if n < 3 {
			return terminalhost.ErrNotRunning
		}
		s := f.sessions[swapSession]
		s.State = terminalproto.Lost
		f.sessions[swapSession] = s
		return nil
	}
	r := restartConnector(t, home, layout, on(tmux))
	if opts := waitForStart(t, r.started); opts.Resume != swapACP {
		t.Fatalf("reopened %q", opts.Resume)
	}
	if len(tmux.sessions) != 0 {
		t.Fatalf("the lost terminal was kept beside the chat: %+v", tmux.sessions)
	}
}

// A swap that stopped after the TUI's entry was written and before tmux
// started it: tmux reports the entry lost, and the chat reopens.
func TestInterruptedSwapWhoseTUINeverStartedReopensTheChat(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
	tmux := tmuxWith(t, terminalproto.Creating)
	tmux.reconcile = func(_ int, f *fakeShells) error {
		s := f.sessions[swapSession]
		s.State = terminalproto.Lost
		f.sessions[swapSession] = s
		return nil
	}
	if opts := waitForStart(t, restartConnector(t, home, layout, on(tmux)).started); opts.Resume != swapACP {
		t.Fatalf("reopened %q", opts.Resume)
	}
}

// A TUI whose terminal registry cannot be read is never taken for gone: a
// registry that cannot be listed, an ended entry that cannot be forgotten, a
// registry locked or unreadable, a tmux that would not run. The connector asks
// again until its wait runs out, opens no chat, and leaves the record marked
// for the next start, counting the attempt.
func TestInterruptedSwapThatCannotBeCheckedWaitsForTheNextStart(t *testing.T) {
	// asked counts the asks: opens of the manager, or reconciles of one that opened.
	var asked func() int32
	for _, tc := range []struct {
		name string
		open func() (swapSettler, error)
	}{
		{"list fails", func() (swapSettler, error) {
			tmux := tmuxWith(t, terminalproto.Running)
			tmux.listErr = terminalhost.ErrRegistry
			asked = tmux.reconciles.Load
			return tmux, nil
		}},
		{"forget fails", func() (swapSettler, error) {
			tmux := tmuxWith(t, terminalproto.Ended)
			tmux.forgetErr = terminalhost.ErrOperationConflict
			asked = tmux.reconciles.Load
			return tmux, nil
		}},
		{"registry locked", func() (swapSettler, error) { return nil, context.DeadlineExceeded }},
		{"registry unreadable", func() (swapSettler, error) { return nil, terminalhost.ErrRegistry }},
		{"tmux -V timed out", func() (swapSettler, error) {
			return nil, fmt.Errorf("%w: could not run tmux -V", terminalhost.ErrTmuxUnavailable)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
			var opens atomic.Int32
			asked = opens.Load
			r := restartConnector(t, home, layout, func() (swapSettler, error) {
				opens.Add(1)
				return tc.open()
			})
			leftUnsettled(t, r, layout, 1, true)
			if asked() < 2 {
				t.Fatalf("asked %d times, want it asked again before giving up", asked())
			}
		})
	}
}

// The third start that cannot check the TUI drops the record: the bound on
// failed reopens is the same as for any chat.
func TestInterruptedSwapIsDroppedAfterThreeStartsThatCannotCheck(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, maxChatResumeAttempts-1)
	open := func() (swapSettler, error) { return nil, terminalhost.ErrRegistry }
	leftUnsettled(t, restartConnector(t, home, layout, open), layout, 0, false)
}

// A connector whose terminal was never set up, or a machine with no tmux
// installed and no tmux server socket, runs no TUI: the chat reopens at once.
// tmux missing from PATH while a server socket is there is not proof.
func TestInterruptedSwapOnAMachineWithoutTmuxReopensTheChat(t *testing.T) {
	missing := fmt.Errorf("%w: tmux was not found on PATH", terminalhost.ErrTmuxUnavailable)
	for _, tc := range []struct {
		name         string
		err          error
		notInstalled bool
		socket       bool
		opens        bool
	}{
		{"terminal disabled", terminalhost.ErrTerminalDisabled, false, false, true},
		{"never set up", &fs.PathError{Op: "lstat", Path: "/nowhere", Err: fs.ErrNotExist}, false, false, true},
		{"no tmux and no server", missing, true, false, true},
		{"no tmux but a server socket", missing, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
			previous := tmuxNotInstalled
			tmuxNotInstalled = func() bool { return tc.notInstalled }
			t.Cleanup(func() { tmuxNotInstalled, restartSocket = previous, "" })
			if tc.socket {
				restartSocket = activeSocket(t)
			}
			r := restartConnector(t, home, layout, func() (swapSettler, error) { return nil, tc.err })
			if !tc.opens {
				leftUnsettled(t, r, layout, 1, true)
				return
			}
			if opts := waitForStart(t, r.started); opts.Resume != swapACP {
				t.Fatalf("reopened %q", opts.Resume)
			}
		})
	}
}

// activeSocket is a listening unix socket only this user may use, as a tmux
// server's is.
func activeSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "reet-sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// While tmux does not answer the connector keeps asking, past the wait that
// bounds an unreadable registry, with the session hidden and busy (an end or
// a switch is refused and retried) and no chat opened; once tmux answers it
// decides. It opens the terminal manager once for all its asks.
func TestInterruptedSwapWaitsForASilentTmuxWithoutABound(t *testing.T) {
	for _, tc := range []struct {
		name  string
		runs  bool
		opens bool
	}{{"the TUI runs", true, false}, {"no TUI", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
			tmux := tmuxWith(t, terminalproto.Running)
			answer := make(chan struct{})
			tmux.reconcile = func(_ int, f *fakeShells) error {
				select {
				case <-answer:
				default:
					return terminalhost.ErrNotRunning
				}
				if !tc.runs {
					delete(f.sessions, swapSession)
				}
				return nil
			}
			var opens atomic.Int32
			r := restartConnector(t, home, layout, func() (swapSettler, error) {
				opens.Add(1)
				return tmux, nil
			})
			// Past the bound an unreadable registry gets.
			waitUntil(t, "asks past the bound", func() bool { return int(tmux.reconciles.Load())*10 > 2*int(settleWaitInTests/time.Millisecond) })
			if r.sup.hold(swapSession) {
				t.Fatal("an end was let through while the swap is settled")
			}
			if len(r.started) != 0 {
				t.Fatal("a chat was opened while tmux was silent")
			}
			if rec := recordedChatFields(t, layout)[swapSession]; rec["swapping"] != terminalproto.SessionModeTerminal || rec["attempts"] != 0.0 {
				t.Fatalf("record = %v, want it marked and no attempt counted", rec)
			}
			close(answer)
			if tc.opens {
				if opts := waitForStart(t, r.started); opts.Resume != swapACP {
					t.Fatalf("reopened %q", opts.Resume)
				}
			} else {
				waitUntil(t, "the record dropped", func() bool { return recordedChatFields(t, layout)[swapSession] == nil })
				if len(r.started) != 0 {
					t.Fatal("a chat was opened beside the running TUI")
				}
			}
			if opens.Load() != 1 {
				t.Fatalf("opened the terminal manager %d times, want once", opens.Load())
			}
		})
	}
	t.Run("the supervisor closes", func(t *testing.T) {
		home, layout := t.TempDir(), t.TempDir()
		writeMarkedRecord(t, home, layout, terminalproto.SessionModeTerminal, 0)
		tmux := tmuxWith(t, terminalproto.Running)
		tmux.reconcile = func(int, *fakeShells) error { return terminalhost.ErrNotRunning }
		r := restartConnector(t, home, layout, on(tmux))
		waitUntil(t, "a first ask", func() bool { return tmux.reconciles.Load() > 0 })
		r.sup.Close()
		if rec := recordedChatFields(t, layout)[swapSession]; rec["swapping"] != terminalproto.SessionModeTerminal || rec["attempts"] != 0.0 {
			t.Fatalf("record = %v, want it left marked for the next start", rec)
		}
	})
}

// Every interrupted swap is settled before the other chats are reopened one by
// one, so a TUI that runs is decided while their agents are still starting.
func TestInterruptedSwapIsNotHeldBehindOtherChatsStarting(t *testing.T) {
	home, layout := t.TempDir(), t.TempDir()
	now := time.Now().UnixMilli()
	data, err := json.Marshal(map[string]any{"version": 1, "chats": []map[string]any{
		{"id": "session-other00001", "title": "One", "tool": "opencode", "dir": home, "acpSessionId": "ses_fake000000000000000000000002", "updatedAt": now - 2000},
		{"id": "session-other00002", "title": "Two", "tool": "opencode", "dir": home, "acpSessionId": "ses_fake000000000000000000000003", "updatedAt": now - 1000},
		{"id": swapSession, "title": "Chat", "tool": "opencode", "dir": home, "acpSessionId": swapACP, "updatedAt": now, "swapping": terminalproto.SessionModeTerminal},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout, "structured-chats.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	restartGate = make(chan struct{})
	gate := restartGate
	t.Cleanup(func() { restartGate = nil })
	r := restartConnector(t, home, layout, on(tmuxWith(t, terminalproto.Running)))
	var opened sync.Once
	open := func() { opened.Do(func() { close(gate) }) }
	t.Cleanup(open) // runs before the supervisor closes, so a failure does not hang
	// The other chats' starts are held: the swap must settle meanwhile.
	waitUntil(t, "the record dropped while the others start", func() bool { return recordedChatFields(t, layout)[swapSession] == nil })
	if len(r.started) != 0 {
		t.Fatal("a chat started before the gate opened")
	}
	open()
	waitForStart(t, r.started)
	waitForStart(t, r.started)
}

// While the connector waits on tmux, its reconcile reports the session once,
// running, as the controller last saw it: with its conversation when the swap
// was leaving a chat, without when it was leaving the TUI. The terminal entry
// is not listed beside it.
func TestInterruptedSwapIsReportedAsItWasWhileItWaits(t *testing.T) {
	for _, tc := range []struct {
		to, acp string
	}{{terminalproto.SessionModeTerminal, swapACP}, {terminalproto.SessionModeChat, ""}} {
		t.Run(tc.to, func(t *testing.T) {
			home, layout := t.TempDir(), t.TempDir()
			writeMarkedRecord(t, home, layout, tc.to, 0)
			tmux := tmuxWith(t, terminalproto.Running)
			tmux.reconcile = func(int, *fakeShells) error { return terminalhost.ErrNotRunning }
			r := restartConnector(t, home, layout, on(tmux))
			h := &chatHost{sup: r.sup, link: &chatLink{history: true}}
			snapshot, err := (&agentSwitch{chats: h, shells: tmux.fakeShells}).reconcile(t.Context(), terminalproto.ACPHistoryFeature)
			if err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Sessions) != 1 || snapshot.Sessions[0].State != terminalproto.Running || snapshot.Sessions[0].ACPSessionID != tc.acp {
				t.Fatalf("reported %+v, want one running entry with conversation %q", snapshot.Sessions, tc.acp)
			}
		})
	}
}

// A mark that does not reach the disk stops the swap before either side is
// stopped, in both directions, with a sentence the person can read.
func TestSwapThatCannotBeRecordedStopsNothing(t *testing.T) {
	t.Run("chat to terminal", func(t *testing.T) {
		h, home, layout := recordedSwapHost(t)
		sw, shells := openSwapChat(t, h)
		blockRegistryWrites(t, layout)
		if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toTerminal(home)); !errors.Is(err, errSwapNotRecorded) {
			t.Fatalf("err = %v", err)
		}
		if shells.createCount() != 0 {
			t.Fatal("a terminal was started")
		}
		if !h.idle(swapSession) {
			t.Fatal("the chat was stopped or left quiet")
		}
	})
	t.Run("terminal to chat", func(t *testing.T) {
		h, home, layout := recordedSwapHost(t)
		shells := newFakeShells()
		if _, err := shells.Create(t.Context(), "request-0123456789", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
			t.Fatal(err)
		}
		blockRegistryWrites(t, layout)
		sw := &agentSwitch{chats: h, shells: shells}
		if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toChat(home)); !errors.Is(err, errSwapNotRecorded) {
			t.Fatalf("err = %v", err)
		}
		if shells.ends != 0 || shells.sessions[swapSession].State != terminalproto.Running {
			t.Fatalf("the TUI was stopped: ends %d, %+v", shells.ends, shells.sessions)
		}
		if _, ok := h.snapshot(swapSession); ok {
			t.Fatal("a chat was started")
		}
	})
	if r := chatResult(errSwapNotRecorded); r.Code != terminalproto.ACPUnavailable || !strings.Contains(r.Detail, "nothing was stopped") {
		t.Fatalf("result = %+v", r)
	}
}

// blockRegistryWrites makes every later write of the restart record fail.
func blockRegistryWrites(t *testing.T, layout string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(layout, "structured-chats.json.tmp"), 0700); err != nil {
		t.Fatal(err)
	}
}

// A chat idle for longer than the record's age bound, switched and cut short,
// is not dropped as stale at the next start: the mark refreshes its age.
func TestSwapMarkRefreshesTheRecordsAge(t *testing.T) {
	r := newChatRegistry(filepath.Join(t.TempDir(), "structured-chats.json"))
	old := time.Now().Add(-maxChatResumeAge - time.Hour).UnixMilli()
	r.chats[swapSession] = chatRecord{ID: swapSession, Title: "Chat", Tool: "opencode", Dir: "/tmp", ACPSID: swapACP, UpdatedAt: old}
	if err := r.setSwapping(swapSession, terminalproto.SessionModeTerminal, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := r.snapshot(); len(got) != 1 || got[0].Swapping != terminalproto.SessionModeTerminal {
		t.Fatalf("snapshot = %+v, want the marked chat kept", got)
	}
}

// A TUI that outlived SIGKILL while the supervisor was closing (an upgrade)
// leaves no record behind: the next start must not open a chat beside it.
func TestSwapToChatWhoseTUISurvivesAClosingSupervisorLeavesNoRecord(t *testing.T) {
	h, home, layout := recordedSwapHost(t)
	shells := newFakeShells()
	if _, err := shells.Create(t.Context(), "request-0123456789", swapSession, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", LaunchSession: swapACP}); err != nil {
		t.Fatal(err)
	}
	previousExit, previousTerminate := swapShellExitTimeout, terminateShellGroups
	swapShellExitTimeout = 10 * time.Millisecond
	terminateShellGroups = func([]int) bool {
		h.sup.Close()
		return false
	}
	t.Cleanup(func() { swapShellExitTimeout, terminateShellGroups = previousExit, previousTerminate })
	sw := &agentSwitch{chats: h, shells: livePanes{shells}}
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toChat(home)); !errors.Is(err, errAgentStillRunning) {
		t.Fatalf("err = %v", err)
	}
	if rec, ok := recordedChatFields(t, layout)[swapSession]; ok {
		t.Fatalf("record left for the next start: %v", rec)
	}
}

// livePanes reports the test's own process group as the TUI's pane, so the
// swap finds it still running.
type livePanes struct{ *fakeShells }

func (livePanes) PaneProcesses(context.Context, string) ([]int, error) {
	return []int{syscall.Getpgrp()}, nil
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

// An announcement sent on a link that a newer attach has replaced tells only
// the old peer: the chat stays marked so the newer link is told before its
// replay, and the stale flush stops instead of announcing again and again.
func TestAnAnnouncementOnAReplacedLinkLeavesTheChatUnannounced(t *testing.T) {
	sup := newChatSupervisor(t.Context(), terminalhost.ManagerOptions{Home: t.TempDir(), Layout: terminalhost.Layout{Dir: t.TempDir()}})
	t.Cleanup(sup.Close)
	sent := func(context.Context, terminalproto.Message) error { return nil }
	old, current := &chatLink{generation: 1, send: sent}, &chatLink{generation: 2, send: sent}
	cs := &chatSession{id: swapSession, tool: "opencode", acpID: swapACP, unannounced: true}
	sup.mu.Lock()
	sup.sessions[swapSession] = cs
	sup.link = current
	sup.mu.Unlock()
	done := make(chan struct{})
	go func() { sup.flush(&chatHost{sup: sup, link: old}); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stale flush did not stop")
	}
	sup.mu.Lock()
	defer sup.mu.Unlock()
	if !cs.unannounced {
		t.Fatal("an announcement to the replaced link cleared the mark")
	}
}
