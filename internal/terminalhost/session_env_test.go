package terminalhost

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// On a VM an agent is started through reet, which gives it the sign-ins the
// VM was handed: tmux is given only reet's path, fixed words and the agent's
// own arguments, never a value.
func TestASessionOnAVMStartsThroughReet(t *testing.T) {
	m, opts := managerFixture(t)
	asVM(t)
	agent, _ := fakeAgent(t)
	m.lookPath = func(name string) (string, error) {
		if name == "claude" {
			return agent, nil
		}
		return "", errors.New("not found")
	}
	calls := recordingTmux(t, m)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	prompt := "x -- --help \"q\" $(id)\nand -rf"
	in := terminalproto.Create{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude", Model: "sonnet", Prompt: prompt}
	if s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	want := []string{"-S", opts.Layout.Socket, "new-session", "-d", "-s", m.name(testSessionID(1)), "-x", "100", "-y", "30", "-c", opts.Home, "-e", "HOME=" + opts.Home,
		self, SessionEnvCommand, "--", agent, "--model", "sonnet", "--", prompt}
	if created := newSessionCalls(calls()); len(created) != 1 || !reflect.DeepEqual(created[0], want) {
		t.Fatalf("launch arguments:\n got %q\nwant %q", created, want)
	}
}

// VMs are for agent sessions: a plain shell there starts as it does anywhere.
func TestAPlainShellOnAVMIsNotWrapped(t *testing.T) {
	m, opts := managerFixture(t)
	asVM(t)
	calls := recordingTmux(t, m)
	if s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	want := []string{"-S", opts.Layout.Socket, "new-session", "-d", "-s", m.name(testSessionID(1)), "-x", "80", "-y", "24", "-c", opts.Home, "-e", "HOME=" + opts.Home}
	if created := newSessionCalls(calls()); len(created) != 1 || !reflect.DeepEqual(created[0], want) {
		t.Fatalf("launch arguments:\n got %q\nwant %q", created, want)
	}
	// A desk pane's shell has a command of its own where its shell keeps a history, and is still a plain shell.
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed on this machine, so a desk pane's shell was not run")
	}
	m.shell = bash
	desk := terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24, Desk: terminalproto.DeskRef{Pane: testDeskPane}}
	if s, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), desk); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	created := newSessionCalls(calls())
	if len(created) != 2 || len(created[1]) <= len(want) || slices.Contains(created[1], SessionEnvCommand) {
		t.Fatalf("a desk pane's shell: %q", created)
	}
}

// sessionEnv runs this binary as reet's hidden subcommand (TestMain answers
// it), with file as the guest's sign-ins, and answers what the program printed.
func sessionEnv(t *testing.T, file string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{SessionEnvCommand}, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "REET_TEST_SIGNINS=" + file}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestRunWithHandedEnvBecomesTheProgram(t *testing.T) {
	file := handed(t, `{"ANTHROPIC_API_KEY":"a","PATH":"/x"}`, 0o600)
	odd := "it's \"q\" $(id)\nand -- more"
	show := `printf '%s|%s|%s' "$ANTHROPIC_API_KEY" "$PATH" "$1"`
	out, err := sessionEnv(t, file, "--", "/bin/sh", "-c", show, "sh", odd)
	if err != nil || out != "a|/usr/bin:/bin|"+odd {
		t.Fatalf("with sign-ins: %q, %v", out, err)
	}
	// A VM handed nothing starts its agent all the same.
	out, err = sessionEnv(t, filepath.Join(t.TempDir(), "none"), "--", "/bin/sh", "-c", show, "sh", odd)
	if err != nil || out != "|/usr/bin:/bin|"+odd {
		t.Fatalf("with none: %q, %v", out, err)
	}
}

func TestRunWithHandedEnvRefusesWhatIsNotACommand(t *testing.T) {
	for _, args := range [][]string{nil, {"--"}, {"/bin/sh", "-c", "true"}, {"--", "sh", "-c", "true"}, {"--", "/nonexistent/program"}} {
		if out, err := sessionEnv(t, "", args...); err == nil || !strings.Contains(out, "session-env") {
			t.Fatalf("%q ran: %q, %v", args, out, err)
		}
	}
}

// One saved before its name was refused is refused at the start, by every way that a terminal gets it.
func TestAVariableSavedBeforeItsNameWasRefusedStopsTheStart(t *testing.T) {
	const project = "project-000000001"
	store := projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
	if err := os.Mkdir(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, project+".json"), []byte(`[{"name":"CODEX_API_KEY","value":"reet-marker-7f3a9c21d4","real":true},{"name":"TOKEN","value":"x","real":true}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"the check": CheckProjectVars(t.Context(), store, project, "CODEX_API_KEY,TOKEN"),
		"the start": RunWithHandedEnv([]string{"--project", project, "--vars", "CODEX_API_KEY,TOKEN", "--store", store.Dir, "--", "/nonexistent/program"}),
	} {
		var refused ProjectVarsError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), "A project cannot set CODEX_API_KEY") || strings.Contains(err.Error(), "marker") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := CheckProjectVars(t.Context(), store, project, "TOKEN"); err != nil {
		t.Error("one that is not given stops nothing:", err)
	}
}
