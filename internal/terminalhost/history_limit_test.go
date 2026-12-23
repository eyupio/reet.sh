//go:build linux || darwin

package terminalhost

import (
	"context"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine updated while its shells run keeps its tmux server, which read the
// old configuration when it started: the manager sets the longer history on it,
// so the next shell has it.
func TestANewShellOnARunningServerKeepsTenThousandLines(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	if _, err := m.command(ctx, 0, "set-option", "-g", "history-limit", "5000"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(ctx, testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Build", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	out, err := m.command(ctx, 0, "display-message", "-p", "-t", m.name(testSessionID(1)), "#{history_limit}")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "10000" {
		t.Fatalf("the shell keeps %q lines", got)
	}
}
