//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const queuedA, queuedB = "session-queued-a0123456", "session-queued-b0123456"

// queuedRestore restarts a connector that was running two chats and holds the
// first one's start. It returns that chat's id, the id of the one still waiting
// behind it, and the gate that lets the first go on.
func queuedRestore(t *testing.T, opts terminalhost.ManagerOptions) (sup *chatSupervisor, h *chatHost, out *sent, first, waiting string, gate chan struct{}, starts *atomic.Int32) {
	t.Helper()
	opts.Home, opts.Layout = t.TempDir(), terminalhost.Layout{Dir: t.TempDir()}
	acp := map[string]string{"ses_original00000000000000000a": queuedA, "ses_original00000000000000000b": queuedB}
	var records []chatRecord
	for conversation, id := range acp {
		records = append(records, chatRecord{ID: id, Title: "Chat", Tool: "opencode", Dir: opts.Home, Trust: true, ACPSID: conversation, UpdatedAt: time.Now().UnixMilli()})
	}
	writeChatRegistry(t, opts.Layout.Dir, records...)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sup = newChatSupervisor(ctx, opts)
	t.Cleanup(sup.Close)
	sup.lookPath = func(string) (string, error) { return "/bin/true", nil }
	started := make(chan string, 2)
	gate, starts = make(chan struct{}), &atomic.Int32{}
	sup.start = func(ctx context.Context, o acpagent.Options) (chatProcess, error) {
		starts.Add(1)
		started <- acp[o.Resume]
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return resumedChat{&fakeChat{done: make(chan struct{}, 1), closed: make(chan struct{}), onEvent: o.OnEvent}, o.Resume}, nil
	}
	sup.startResume()
	select {
	case first = <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no chat was reopened")
	}
	waiting = queuedA
	if first == queuedA {
		waiting = queuedB
	}
	out = &sent{}
	h = sup.attach(ctx, 1, out.send, true, true)
	return
}

// A restarted machine reopens its chats one after another. One still waiting
// for its turn is reported running: a chat left out of the snapshot is recorded
// as lost, and Gaffer then ran its stage again in a new session.
func TestAChatWaitingToBeReopenedIsReportedRunning(t *testing.T) {
	sup, h, _, first, waiting, gate, starts := queuedRestore(t, terminalhost.ManagerOptions{})
	for _, id := range []string{first, waiting} {
		if s, ok := h.snapshot(id); !ok || s.State != terminalproto.Running || s.ACPSessionID == "" {
			t.Fatalf("%s: snapshot %+v, present=%v", id, s, ok)
		}
	}
	close(gate)
	waitUntil(t, "both chats reopened", func() bool { return h.idle(first) && h.idle(waiting) })
	if n := starts.Load(); n != 2 {
		t.Fatalf("starts = %d, want one a chat", n)
	}
	if n := (&ChatSupervisor{s: sup}).Running(); n != 2 {
		t.Fatalf("running = %d", n)
	}
}

// The person can end a chat that is still waiting, and it then stays ended.
func TestAChatEndedWhileWaitingToBeReopenedIsNotStarted(t *testing.T) {
	sup, h, _, first, waiting, gate, starts := queuedRestore(t, terminalhost.ManagerOptions{})
	// Twice: a controller that lost the reply asks again.
	for range 2 {
		if got, err := h.end(waiting); err != nil || got.State != terminalproto.Exited {
			t.Fatalf("end = %+v, %v", got, err)
		}
	}
	if _, err := h.end(first); !errors.Is(err, terminalhost.ErrOperationConflict) {
		t.Fatalf("ending the chat that is starting = %v", err)
	}
	close(gate)
	waitUntil(t, "the first chat reopened", func() bool { return h.idle(first) })
	sup.Close() // waits for the reopening to finish
	if n := starts.Load(); n != 1 {
		t.Fatalf("starts = %d: an ended chat was started", n)
	}
	records := newChatRegistry(filepath.Join(sup.opts.Layout.Dir, "structured-chats.json")).snapshot()
	if len(records) != 1 || records[0].ID != first {
		t.Fatalf("records = %+v", records)
	}
}

// What a chat needs is checked when its turn comes, not when it was queued, and
// the controller is told of one that is then not reopened.
func TestAQueuedChatIsHeldToALockTakenWhileItWaits(t *testing.T) {
	var locked atomic.Bool
	sup, h, out, first, waiting, gate, starts := queuedRestore(t, terminalhost.ManagerOptions{Locked: locked.Load})
	locked.Store(true)
	close(gate)
	waitUntil(t, "the waiting chat reported exited", func() bool {
		s, ok := h.snapshot(waiting)
		return ok && s.State == terminalproto.Exited && out.hasSession(terminalproto.Exited)
	})
	if n := starts.Load(); n != 1 {
		t.Fatalf("starts = %d: a locked machine started a chat", n)
	}
	if _, ok := h.snapshot(first); ok {
		t.Fatal("the chat the lock stopped is still there")
	}
	if records := sup.registry.snapshot(); len(records) != 2 {
		t.Fatalf("the lock lost a record: %+v", records)
	}
}
