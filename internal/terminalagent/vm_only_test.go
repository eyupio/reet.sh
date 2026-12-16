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
