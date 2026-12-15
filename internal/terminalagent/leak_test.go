//go:build linux || darwin

package terminalagent

import (
	"fmt"
	"os"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	// tmux starts the running binary as a pane log's copier. Under go test that
	// binary is this one, so it answers as reet's hidden subcommand does.
	if len(os.Args) > 1 && os.Args[1] == terminalhost.PaneLogCopyCommand {
		if err := terminalhost.CopyPaneLog(os.Args[2:], os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	// Run in a VM, these tests would start their sessions through this binary and read the VM's real sign-ins.
	terminalhost.LeaveGuestPathsForTest()
	goleak.VerifyTestMain(m)
}
