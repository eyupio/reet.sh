//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The machine's cap counts terminals and chats together: a chat is refused
// when the two total 32, started below it, and a session a swap is moving
// keeps the slot it had.
func TestAChatIsRefusedWhenTerminalsAndChatsFillTheMachine(t *testing.T) {
	h, _, _ := testChatHost(t)
	shells := terminalhost.MaxLiveSessions
	var countErr error
	h.shells = func(moving []string) (int, error) { return shells + len(moving), countErr }
	in := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: h.sup.opts.Home}
	if _, err := h.open("request-0123456789", "session-0123456789", in, true); !errors.Is(err, terminalhost.ErrSessionCapacity) {
		t.Fatalf("a chat on a full machine: %v", err)
	}
	if r := chatResult(terminalhost.ErrSessionCapacity); r.Code != terminalproto.Capacity {
		t.Fatalf("the refusal is reported as %q", r.Code)
	}
	if n, _, _ := h.sup.liveFor("session-0123456789"); n != 0 {
		t.Fatalf("a refused chat kept a slot: %d", n)
	}
	shells--
	if _, err := h.open("request-0123456789", "session-0123456789", in, true); err != nil {
		t.Fatalf("a chat below the cap: %v", err)
	}
	if _, err := h.open("request-1123456789", "session-1123456789", in, true); !errors.Is(err, terminalhost.ErrSessionCapacity) {
		t.Fatalf("31 terminals and a chat left room for another chat: %v", err)
	}
	// A terminal on its way to a chat is live nowhere for a moment and keeps
	// its slot: with 30 terminals, one chat and that swap, nothing else starts.
	shells--
	h.sup.mu.Lock()
	h.sup.markSwapLocked("session-2123456789", "Moving")
	h.sup.mu.Unlock()
	if _, err := h.open("request-3123456789", "session-3123456789", in, true); !errors.Is(err, terminalhost.ErrSessionCapacity) {
		t.Fatalf("a chat took the slot of a session changing kind: %v", err)
	}
	h.sup.mu.Lock()
	delete(h.sup.swapping, "session-2123456789")
	h.sup.mu.Unlock()
	shells++
	// Terminals that could not be counted in time refuse the chat as busy.
	countErr = context.DeadlineExceeded
	if _, err := h.open("request-4123456789", "session-4123456789", in, true); !errors.Is(err, terminalhost.ErrOperationConflict) {
		t.Fatalf("a chat started without the terminals counted: %v", err)
	}
	countErr = nil
	// A swap's start gets past the cap: it fails on the start itself.
	stopped := errors.New("stopped")
	h.sup.start = func(context.Context, acpagent.Options) (chatProcess, error) { return nil, stopped }
	h.sup.mu.Lock()
	h.sup.markSwapLocked("session-1123456789", "Chat")
	h.sup.mu.Unlock()
	if _, err := h.open("request-1123456789", "session-1123456789", in, true); !errors.Is(err, stopped) {
		t.Fatalf("a session changing kind was held to the cap: %v", err)
	}
}
