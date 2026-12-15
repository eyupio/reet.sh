package main

import (
	"os"
	"os/exec"
	"testing"
)

// A VM's tmux starts an agent as `reet session-env -- agent args...`. Every
// word after the command is the agent's, and Cline's own include --tui, which
// reet otherwise takes for itself and opens its interactive home.
func TestSessionEnvPassesEveryArgumentToTheAgent(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestCLIProbe$", "--", "session-env", "--",
		"/bin/sh", "-c", `printf '%s|' "$@"`, "sh", "--auto-approve", "false", "--tui", "--non-interactive", "--no-animation")
	cmd.Env = append(cleanHomeEnvironment(os.Environ()), "REET_CLI_PROBE=1", "REET_RETURN_HOME=stale")
	out, err := cmd.CombinedOutput()
	if want := "--auto-approve|false|--tui|--non-interactive|--no-animation|"; err != nil || string(out) != want {
		t.Fatalf("the agent got %q, %v; want %q", out, err, want)
	}
}
