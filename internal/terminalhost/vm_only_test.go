package terminalhost

import (
	"context"
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine set to VM only starts no agent on itself, whatever it is asked; a plain shell still opens.
func TestAVMOnlyMachineStartsNoAgentOnItselfButStillAShell(t *testing.T) {
	m, _ := managerFixture(t)
	m.hostAgents = func() error { return errors.New("VM only") }
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude"}); !errors.Is(err, ErrVMOnly) {
		t.Fatalf("agent: %v", err)
	}
	if _, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); err != nil {
		t.Fatalf("shell: %v", err)
	}
}
