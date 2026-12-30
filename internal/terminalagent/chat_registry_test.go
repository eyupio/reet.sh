//go:build linux || darwin

package terminalagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestFailedChatRestoreKeepsConversationID(t *testing.T) {
	home, layoutDir := t.TempDir(), t.TempDir()
	const id = "session-restore0123456789"
	const acpID = "ses_original000000000000000001"
	writeChatRegistry(t, layoutDir, chatRecord{
		ID: id, Title: "Retry me", Tool: "opencode", Dir: home, Trust: true,
		ACPSID: acpID, UpdatedAt: time.Now().UnixMilli(),
	})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layoutDir}})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	starts := 0
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		starts++
		if opts.Resume != acpID || opts.Dir != home {
			t.Fatalf("restore changed the conversation: id=%q dir=%q", opts.Resume, opts.Dir)
		}
		return nil, errors.New("temporarily unavailable")
	}
	sup.resumePersisted(sup.queueChats())
	out := &sent{}
	h := sup.attach(ctx, 1, out.send, true, true)
	snapshot, ok := h.snapshot(id)
	if !ok || snapshot.State != terminalproto.Exited || snapshot.ACPSessionID != acpID {
		t.Fatalf("failed restore discarded its history handle: %+v, present=%v", snapshot, ok)
	}
	if starts != 1 {
		t.Fatalf("restore attempts=%d, want one", starts)
	}
	records := newChatRegistry(filepath.Join(layoutDir, "structured-chats.json")).snapshot()
	if len(records) != 1 || records[0].ACPSID != acpID || records[0].Attempts != 1 {
		t.Fatalf("failed restore lost its retry record: %+v", records)
	}
	if notices := out.events("notice"); len(notices) != 1 || !strings.Contains(notices[0].Text, "Continue with history") {
		t.Fatalf("missing recovery guidance: %+v", notices)
	}
	// Ended by the person, it is not brought back at the next start.
	if got, err := h.end(id); err != nil || got.State != terminalproto.Exited {
		t.Fatalf("end = %+v, %v", got, err)
	}
	if left := newChatRegistry(filepath.Join(layoutDir, "structured-chats.json")).snapshot(); len(left) != 0 {
		t.Fatalf("an ended chat kept its restart record: %+v", left)
	}
}

func TestManualChatRecoveryReplacesRestartRecord(t *testing.T) {
	home, layoutDir := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	proc := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	const oldID, newID = "session-old0123456789", "session-new0123456789"
	path := writeChatRegistry(t, layoutDir, chatRecord{
		ID: oldID, Title: "Old", Tool: "opencode", Dir: home, Trust: true,
		ACPSID: proc.SessionID(), UpdatedAt: time.Now().UnixMilli(), Attempts: 1,
	})
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layoutDir}})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	starts := 0
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		starts++
		if opts.Resume != proc.SessionID() {
			t.Fatalf("recovery lost the original conversation: %q", opts.Resume)
		}
		return proc, nil
	}
	sup.sessions[oldID] = &chatSession{id: oldID, tool: "opencode", acpID: proc.SessionID(), state: terminalproto.Exited}
	h := sup.attach(ctx, 1, (&sent{}).send, true, true)
	in := terminalproto.Create{Title: "Recovered", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: home, ResumeACP: proc.SessionID()}
	if _, err := h.open("request-new0123456789", newID, in, true); err != nil {
		t.Fatal(err)
	}
	records := newChatRegistry(path).snapshot()
	if len(records) != 1 || records[0].ID != newID || records[0].ACPSID != proc.SessionID() {
		t.Fatalf("next restart would reopen multiple copies: %+v", records)
	}
	if _, err := h.open("request-new0123456789", newID, in, true); err != nil {
		t.Fatalf("retrying the same recovery operation was refused: %v", err)
	}
	if _, err := h.open("request-again0123456789", "session-again0123456789", in, true); !errors.Is(err, terminalhost.ErrOperationConflict) {
		t.Fatalf("duplicate recovery was not refused: %v", err)
	}
	// A restart sweep may already hold a snapshot of the superseded record.
	sup.resumeChat(chatRecord{ID: "session-stale0123456789", Title: "Old", Tool: "opencode", Dir: home, ACPSID: proc.SessionID(), Trust: true})
	if starts != 1 {
		t.Fatalf("started %d processes for one conversation", starts)
	}
	if proc.prompted != "" {
		t.Fatal("history recovery sent a prompt automatically")
	}
}

func TestChatRecoveryRefusesConversationInUse(t *testing.T) {
	for _, state := range []terminalproto.SessionState{terminalproto.Creating, terminalproto.Running, terminalproto.Exited} {
		t.Run(string(state), func(t *testing.T) {
			h, proc, _ := testChatHost(t)
			t.Cleanup(h.sup.Close)
			h.sup.sessions["session-existing0123456789"] = &chatSession{
				tool: "opencode", acpID: proc.SessionID(), state: state, stray: state == terminalproto.Exited,
			}
			starts := 0
			h.sup.start = func(context.Context, acpagent.Options) (chatProcess, error) {
				starts++
				return proc, nil
			}
			_, err := h.open("request-another0123456789", "session-another0123456789", terminalproto.Create{
				Title: "Again", Tool: "opencode", Structured: true, Dir: h.sup.opts.Home, ResumeACP: proc.SessionID(),
			}, true)
			if !errors.Is(err, terminalhost.ErrOperationConflict) || starts != 0 {
				t.Fatalf("loaded a conversation still in use: err=%v starts=%d", err, starts)
			}
		})
	}
}

func writeChatRegistry(t *testing.T, dir string, recs ...chatRecord) string {
	t.Helper()
	path := filepath.Join(dir, "structured-chats.json")
	data, err := json.Marshal(chatRegistryFile{Version: 1, Chats: recs})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSupervisorResumesPersistedChat(t *testing.T) {
	home := t.TempDir()
	layoutDir := t.TempDir()
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "session-0123456789"
	const acpID = "ses_resume000000000000000000001"
	writeChatRegistry(t, layoutDir, chatRecord{
		ID: id, Title: "Recovered", Tool: "opencode", Dir: work, Model: "test/model", Effort: "high",
		Trust: true, ACPSID: acpID, UpdatedAt: time.Now().UnixMilli(),
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	proc := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	resumed := make(chan acpagent.Options, 1)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layoutDir}})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		resumed <- opts
		return proc, nil
	}
	out := &sent{}
	h := sup.attach(ctx, 1, out.send, true, true)
	sup.startResume()

	var opts acpagent.Options
	select {
	case opts = <-resumed:
	case <-time.After(5 * time.Second):
		t.Fatal("persisted chat was not resumed")
	}
	if opts.Resume != acpID {
		t.Fatalf("resume id %q", opts.Resume)
	}
	if opts.Effort != "high" {
		t.Fatalf("saved effort lost: %q", opts.Effort)
	}
	if opts.Dir != work {
		t.Fatalf("resume dir %q", opts.Dir)
	}

	// The provisional row is already Running during session/load. Its real
	// startup receipt follows process installation and the registry write.
	waitUntil(t, "restored chat startup", func() bool { return out.hasSession(terminalproto.Running) })
	if _, err := h.end(id); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(layoutDir, "structured-chats.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file chatRegistryFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Chats) != 0 {
		t.Fatalf("ended chat still recorded: %+v", file.Chats)
	}
}

func TestSupervisorRemembersAndResumesAcrossProcesses(t *testing.T) {
	home := t.TempDir()
	layoutDir := t.TempDir()
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	layout := terminalhost.Layout{Dir: layoutDir}

	ctx1, cancel1 := context.WithCancel(context.Background())
	t.Cleanup(cancel1)
	first := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	sup1 := newChatSupervisor(ctx1, terminalhost.ManagerOptions{Home: home, Layout: layout})
	t.Cleanup(sup1.Close)
	sup1.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup1.start = func(_ context.Context, _ acpagent.Options) (chatProcess, error) { return first, nil }
	h1 := sup1.attach(ctx1, 1, (&sent{}).send, true, true)
	const id = "session-0123456789"
	if _, err := h1.open("request-0123456789", id, terminalproto.Create{
		Title: "Remembered", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: work,
	}, true); err != nil {
		t.Fatal(err)
	}
	cancel1()
	sup1.Close()

	ctx2, cancel2 := context.WithCancel(context.Background())
	t.Cleanup(cancel2)
	second := &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}
	resumed := make(chan acpagent.Options, 1)
	sup2 := newChatSupervisor(ctx2, terminalhost.ManagerOptions{Home: home, Layout: layout})
	t.Cleanup(sup2.Close)
	sup2.lookPath = func(string) (string, error) { return "/bin/true", nil }
	sup2.start = func(_ context.Context, opts acpagent.Options) (chatProcess, error) {
		resumed <- opts
		return second, nil
	}
	sup2.startResume()
	select {
	case opts := <-resumed:
		if opts.Resume != first.SessionID() {
			t.Fatalf("resume id %q, want %q", opts.Resume, first.SessionID())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("remembered chat was not resumed")
	}
}

// chosenModeChat is a chat process whose mode can be switched and read back.
type chosenModeChat struct{ *fakeChat }

func (c *chosenModeChat) SetMode(_ context.Context, mode string) error {
	c.mu.Lock()
	c.mode = mode
	c.mu.Unlock()
	return nil
}

// The adapter loads a conversation in its start mode. After a connector restart
// the chat must be back in the mode the person chose, which the controller
// still shows.
func TestRestartPutsAChatBackInItsChosenMode(t *testing.T) {
	home := t.TempDir()
	layout := terminalhost.Layout{Dir: t.TempDir()}
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	process := func(mode string) *chosenModeChat {
		return &chosenModeChat{&fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), mode: mode}}
	}
	supervisor := func(p *chosenModeChat) (*chatSupervisor, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: layout})
		t.Cleanup(sup.Close)
		sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
		sup.start = func(context.Context, acpagent.Options) (chatProcess, error) { return p, nil }
		return sup, cancel
	}

	sup1, cancel1 := supervisor(process("act"))
	h1 := sup1.attach(context.Background(), 1, (&sent{}).send, true, true)
	const id = "session-0123456789"
	if _, err := h1.open("request-0123456789", id, terminalproto.Create{
		Title: "Planned", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: work,
	}, true); err != nil {
		t.Fatal(err)
	}
	if err := h1.setAgentMode(context.Background(), id, "plan"); err != nil {
		t.Fatal(err)
	}
	cancel1()
	sup1.Close()

	second := process("act")
	sup2, _ := supervisor(second)
	sup2.startResume()
	waitUntil(t, "the restored chat to return to its chosen mode", func() bool { return second.Mode() == "plan" })
}

func TestRestartReopensAClineChatOnItsKeptSource(t *testing.T) {
	home := t.TempDir()
	layout := terminalhost.Layout{Dir: t.TempDir()}
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	sup := newChatSupervisor(ctx, terminalhost.ManagerOptions{Home: home, Layout: layout})
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	got := make(chan acpagent.Options, 1)
	sup.start = func(_ context.Context, o acpagent.Options) (chatProcess, error) {
		got <- o
		return &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}, nil
	}
	sup.registry.remember(chatRecord{ID: "session-0123456789", Title: "Cline", Tool: "cline", Dir: work, ACPSID: "1793848855723_8zvJS_cli", Provider: "openrouter"})
	sup.registry.setControls("session-0123456789", terminalproto.ACPControls{Options: []terminalproto.ACPSetting{{ID: "provider", Category: "provider", Current: "cline-pass"}}})
	sup.startResume()
	select {
	case o := <-got:
		if o.Provider != "cline-pass" || o.Resume != "1793848855723_8zvJS_cli" {
			t.Fatalf("reopened with %+v", o)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the chat was not reopened")
	}
}

type reportingChat struct {
	*fakeChat
	state terminalproto.ACPControls
}

func (c *reportingChat) Controls() terminalproto.ACPControls             { return c.state }
func (c *reportingChat) SetOption(context.Context, string, string) error { return nil }
func (c *reportingChat) Steer(context.Context, string, []acpagent.Attachment) (string, error) {
	return "rejected", nil
}
func (c *reportingChat) Commands() []terminalproto.ACPCommand { return nil }

func TestRegistryFollowsAModelTheAgentChangedItself(t *testing.T) {
	home, layoutDir := t.TempDir(), t.TempDir()
	const id = "session-0123456789"
	sup := newChatSupervisor(t.Context(), terminalhost.ManagerOptions{Home: home, Layout: terminalhost.Layout{Dir: layoutDir}})
	t.Cleanup(sup.Close)
	proc := &reportingChat{fakeChat: &fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{})}}
	cs := &chatSession{id: id, state: terminalproto.Running, process: proc, model: "sonnet"}
	sup.mu.Lock()
	sup.sessions[id] = cs
	sup.mu.Unlock()
	sup.registry.remember(chatRecord{ID: id, Title: "Chat", Tool: "opencode", Dir: home, Model: "sonnet", ACPSID: "ses_original000000000000000001"})
	// Read back from the file, as a restarted connector would.
	read := func() chatRecord {
		for _, rec := range newChatRegistry(sup.registry.path).snapshot() {
			if rec.ID == id {
				return rec
			}
		}
		return chatRecord{Model: "missing"}
	}
	model := func() string { return read().Model }
	report := func(m string) {
		proc.state = terminalproto.ACPControls{Model: m, Options: []terminalproto.ACPSetting{}}
		sup.publish(cs, acpagent.Event{Kind: "settings"})
	}
	report("opus")
	if got := model(); got != "opus" {
		t.Fatalf("record model = %q after the agent changed it", got)
	}
	stamp := read().UpdatedAt
	time.Sleep(5 * time.Millisecond) // UpdatedAt is in milliseconds
	report("opus")
	if read().UpdatedAt != stamp {
		t.Fatal("an update that changed nothing rewrote the record")
	}
	report("not a model\n")
	if got := model(); got != "opus" {
		t.Fatalf("an invalid reported model was stored: %q", got)
	}
	sup.mu.Lock()
	cs.changing = true
	sup.mu.Unlock()
	report("haiku")
	if got := model(); got != "opus" {
		t.Fatalf("an update during a set reet made wrote the record: %q", got)
	}
	sup.mu.Lock()
	cs.changing, cs.quiet = false, true
	sup.mu.Unlock()
	report("haiku")
	if got := model(); got != "opus" {
		t.Fatalf("an update from a swapped-out process wrote the record: %q", got)
	}
}
