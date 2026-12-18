package scan

import (
	"os"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

func TestMain(m *testing.M) {
	// Run in a VM by a session working on reet, the suite would otherwise take this machine for a fenced guest, or
	// take away a fenced guest's own files; a test that needs a guest points these at stand-ins.
	vmhost.FencePort, vmhost.PortNames = "/nonexistent/reet-test/fence", "/nonexistent/reet-test/ports"
	vmGuestRoot = "/nonexistent/reet-test/root"
	os.Exit(m.Run())
}
