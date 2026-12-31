package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/eyupio/reet.sh/internal/projectvars"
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

func TestSessionEnvGivesAProjectsVars(t *testing.T) {
	store := projectvars.Store{Dir: t.TempDir()}
	if err := os.Chmod(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const value = `reet-marker-7f3a9c21d4=b "c" $HOME 'd'`
	if err := store.Put("project-000000001", projectvars.Variable{Name: "OWTON_TOKEN", Value: value, Real: true}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCLIProbe$", "--", "session-env", "--project", "project-000000001", "--vars", "OWTON_TOKEN", "--store", store.Dir, "--",
		"/bin/sh", "-c", `printf '%s|%s' "$OWTON_TOKEN" "$1"`, "sh", "--tui")
	cmd.Env = append(cleanHomeEnvironment(os.Environ()), "REET_CLI_PROBE=1", "OWTON_TOKEN=old")
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != value+"|--tui" {
		t.Fatalf("the program got %q, %v", out, err)
	}
}
