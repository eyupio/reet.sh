package terminalagent

import (
	"errors"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine set to VM only starts no chat on itself, and says why in words the controller shows as they are.
func TestAVMOnlyMachineStartsNoChatOnItself(t *testing.T) {
	h, _, _ := testChatHost(t)
	h.sup.opts.HostAgents = func() error { return errors.New("VM only") }
	_, err := h.open("request-0123456789", "session-0123456789", terminalproto.Create{
		Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: h.sup.opts.Home,
	}, true)
	if !errors.Is(err, terminalhost.ErrVMOnly) {
		t.Fatalf("refused: %v", err)
	}
	for name, got := range map[string]terminalproto.Result{"terminal": result(err), "chat": chatResult(err)} {
		if got.Code != terminalproto.ACPUnavailable || !strings.Contains(got.Detail, "reet microVM") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A switch between terminal and chat starts an agent on the machine, so a VM-only machine refuses it before
// either side is stopped: the session that runs keeps running.
func TestAVMOnlyMachineRefusesASwitchBeforeEitherSideStops(t *testing.T) {
	h, _, _ := testChatHost(t)
	sw, shells := openSwapChat(t, h)
	h.sup.opts.HostAgents = func() error { return errors.New("VM only") }
	if _, err := sw.swap(t.Context(), "request-swap-000001", swapSession, toTerminal(h.sup.opts.Home)); !errors.Is(err, terminalhost.ErrVMOnly) {
		t.Fatalf("err = %v", err)
	}
	if shells.createCount() != 0 {
		t.Fatal("a terminal was started")
	}
	if s, ok := h.snapshot(swapSession); !ok || s.State != terminalproto.Running {
		t.Fatalf("the chat was disturbed: %+v %v", s, ok)
	}
}

// A controller from before acp-v1 does not know acp_unavailable and would drop the link on it, so it gets the plain
// launch failure every controller reads.
func TestAVMOnlyRefusalIsPlainForAControllerWithoutChats(t *testing.T) {
	if got := resultFor(terminalhost.ErrVMOnly, "launch-v1"); got != (terminalproto.Result{Code: terminalproto.LaunchFailed}) {
		t.Errorf("without acp-v1: %+v", got)
	}
	if got := resultFor(terminalhost.ErrVMOnly, "launch-v1,"+terminalproto.ACPFeature); got.Code != terminalproto.ACPUnavailable || got.Detail == "" {
		t.Errorf("with acp-v1: %+v", got)
	}
}
