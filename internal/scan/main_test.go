package scan

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// restartsAsked counts the restarts a fenced guest's agent asked for.
var restartsAsked int

func TestMain(m *testing.M) {
	// Run in a VM by a session working on reet, the suite would otherwise take this machine for a fenced guest, or
	// take away a fenced guest's own files; a test that needs a guest points these at stand-ins.
	vmhost.FencePort, vmhost.PortNames = "/nonexistent/reet-test/fence", "/nonexistent/reet-test/ports"
	vmGuestRoot = "/nonexistent/reet-test/root"
	// A restart would run the whole suite again in place of this one, forever.
	restartWithFenceEnv = func() error {
		if vmhost.InFencedGuest() {
			restartsAsked++
			vmhost.UseFenceEnv()
		}
		return nil
	}
	// Asking the test binary for its version would run the suite again.
	vmReetVersion = func() string { return "test (abc123)" }
	// Running the test binary as reet agent vm prepare would too; and the machine the suite runs on is not the
	// machine a test is about.
	vmRebuildRun = func(context.Context, string) error { return errors.New("no rebuild in tests") }
	vmMachineAgents = func() []string { return nil }
	vmHostSize = func() (int, int) { return 8, 16384 }
	os.Exit(m.Run())
}
