package terminalproto

import (
	"strings"
	"testing"
)

func TestTerminalCommandIsLiteralBoundedAndFeatureGated(t *testing.T) {
	if SupportsTerminalCommand("inspect-v1, terminal-command-v1") != true || SupportsTerminalCommand("inspect-v1") {
		t.Fatal("feature negotiation")
	}
	cmd := TerminalCommand{Command: "printf 'hello' && exit 1"}
	msg := Message{Version: Version, RequestID: "terminal-command-01", SessionID: strings.Repeat("s", 16), Generation: 1, Body: cmd}
	raw, err := Encode(msg)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Body.(*TerminalCommand).Command; got != cmd.Command {
		t.Fatalf("command changed: %q", got)
	}
	for _, bad := range []string{"", "line\x00two", strings.Repeat("a", MaxTerminalCommandBytes+1)} {
		if (TerminalCommand{Command: bad}).Validate() == nil {
			t.Fatalf("accepted invalid command %q", bad)
		}
	}
}
