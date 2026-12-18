package scan

import (
	"os"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

func TestMain(m *testing.M) {
	// Run in a fenced VM by a session working on reet, the suite would otherwise take this machine for a fenced
	// guest; a test that needs one points FencePort at a stand-in.
	vmhost.FencePort = "/nonexistent/reet-test/fence"
	os.Exit(m.Run())
}
