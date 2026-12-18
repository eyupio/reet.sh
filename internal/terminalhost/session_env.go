package terminalhost

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// SessionEnvCommand is the hidden `reet session-env -- program args...`: how
// an agent is started on a VM. A pane's environment is the tmux server's,
// fixed when its service started, and anything added at a session's start
// would be an argument of tmux. So tmux starts reet, which reads the sign-ins
// the VM was handed and becomes the agent.
const SessionEnvCommand = "session-env"

// RunWithHandedEnv replaces this process with args' program, its arguments
// unchanged and its environment this one's plus HandedEnv. It returns only
// when it could not, and its error never holds a value.
func RunWithHandedEnv(args []string) error {
	if len(args) < 2 || args[0] != "--" || !filepath.IsAbs(args[1]) {
		return errors.New("usage: reet session-env -- /path/to/program [argument...]")
	}
	env := os.Environ()
	if err := syscall.Exec(args[1], args[1:], append(env, HandedEnv(env)...)); err != nil {
		return errors.New("reet session-env: " + args[1] + " could not be started: " + err.Error())
	}
	return nil
}

// handedArgv is how an agent's argv is given to tmux: unchanged on an
// ordinary machine, and through reet on a VM. A reet that cannot find its
// own binary starts the agent as it is, without its sign-ins.
func handedArgv(argv []string) []string {
	if len(argv) == 0 || !inVM() {
		return argv
	}
	binary, err := paneLogBinary()
	if err != nil || !filepath.IsAbs(binary) {
		return argv
	}
	return append([]string{binary, SessionEnvCommand, "--"}, argv...)
}

// LeaveGuestPathsForTest points the sign-ins file and the channel's devices
// at paths that do not exist. It is for tests' TestMain, here and in the
// packages that start sessions: run in a VM by a session working on reet,
// they would otherwise read the VM's real sign-ins and start their sessions
// through the test binary.
func LeaveGuestPathsForTest() {
	handedSignInsFile, vmGuestPort = "/nonexistent/reet-test/signins.json", "/nonexistent/reet-test/port"
	vmhost.FencePort, vmhost.PortNames = "/nonexistent/reet-test/fence", "/nonexistent/reet-test/ports"
}
