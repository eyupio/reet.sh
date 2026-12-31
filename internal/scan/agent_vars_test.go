package scan

import (
	"bytes"
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const varsMarker = "value-reet-marker-7f3a9c21d4-value"

const varsProject = "project-000000001"

func varsCommand(t *testing.T, config string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := RunAgent(append(append([]string{"vars"}, args...), "--config", config), &out, "test"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "reet-marker") {
		t.Fatalf("vars %v printed a value: %q", args, out.String())
	}
	return out.String()
}

func TestAgentVarsListsAndClearsWhatReetSaved(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	store := projectvars.Beside(config)
	if out := varsCommand(t, config, "list"); out != "No project variables in "+store.Dir+".\n" {
		t.Fatalf("%q", out)
	}
	save := vmChangeProjectVars(config)
	before := time.Now().UnixMilli()
	for _, v := range []terminalproto.ProjectVars{
		{Project: varsProject, Name: "OWTON_TOKEN", Value: varsMarker, Routes: []string{"owton.io", "api.example.com:8443/v1?header=X-Key"}},
		{Project: varsProject, Name: "DATABASE_URL", Value: varsMarker, Real: true},
		{Project: "project-000000002", Name: "OTHER", Value: varsMarker, Real: true},
	} {
		if got := save(v); got != (terminalproto.ProjectVarsResult{}) {
			t.Fatalf("%+v", got)
		}
	}
	saved, err := store.Read(varsProject)
	if err != nil || len(saved) != 2 || saved[0].Value != varsMarker || saved[0].SetAt < before || saved[0].SetAt > time.Now().UnixMilli() {
		t.Fatalf("saved %v %v", saved, err)
	}
	want := "Project variables in " + store.Dir + ":\n" + varsProject + "\n  DATABASE_URL  real value\n  OWTON_TOKEN  owton.io, api.example.com\n" +
		"project-000000002\n  OTHER  real value\n"
	if out := varsCommand(t, config, "list"); out != want {
		t.Fatalf("%q", out)
	}

	// New routes without the value are refused, and nothing changes.
	file := filepath.Join(store.Dir, varsProject+".json")
	was := fileBytes(t, file)
	got := save(terminalproto.ProjectVars{Project: varsProject, Name: "OWTON_TOKEN", Routes: []string{"evil.example.com"}})
	if got.Reason != terminalproto.VMMakeFailed || got.Detail != "The value for OWTON_TOKEN must be one line of text, from 1 to 8192 bytes." {
		t.Fatalf("%+v", got)
	}
	if !bytes.Equal(was, fileBytes(t, file)) {
		t.Fatal("a refusal changed the file")
	}
	if got := save(terminalproto.ProjectVars{Project: varsProject, Name: "PATH", Value: varsMarker, Real: true}); got.Reason != terminalproto.VMMakeFailed || !strings.Contains(got.Detail, "PATH") || strings.Contains(got.Detail, "reet-marker") {
		t.Fatalf("%+v", got)
	}

	if got := save(terminalproto.ProjectVars{Project: varsProject, Name: "DATABASE_URL", Remove: true}); got != (terminalproto.ProjectVarsResult{}) {
		t.Fatalf("%+v", got)
	}
	if left, err := store.Read(varsProject); err != nil || len(left) != 1 || left[0].Name != "OWTON_TOKEN" {
		t.Fatal(left, err)
	}

	// Loosened permissions stop a listing, not a clear.
	for _, path := range []string{store.Dir, file} {
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var loose bytes.Buffer
	err = RunAgent([]string{"vars", "list", "--config", config}, &loose, "test")
	if err == nil || !strings.Contains(err.Error(), store.Dir) {
		t.Fatalf("a folder others can read: %v", err)
	}
	if strings.Contains(loose.String()+err.Error(), "reet-marker") {
		t.Fatalf("printed a value: %q %v", loose.String(), err)
	}
	if out := varsCommand(t, config, "clear"); out != "Cleared the variables of 2 projects in "+store.Dir+".\n" {
		t.Fatalf("%q", out)
	}
	if left, err := filepath.Glob(filepath.Join(store.Dir, "*.json")); err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
	if out := varsCommand(t, config, "clear"); out != "No project variables in "+store.Dir+".\n" {
		t.Fatalf("%q", out)
	}
}

func TestAgentVarsHelpAndUsage(t *testing.T) {
	for _, args := range [][]string{{"vars", "--help"}, {"vars", "list", "--help"}} {
		var out bytes.Buffer
		if err := RunAgent(args, &out, "test"); err != nil || !strings.Contains(out.String(), "reet agent vars list|clear") {
			t.Fatalf("%v: %v %q", args, err, out.String())
		}
	}
	if !strings.Contains(agentUsage, "|vars|") {
		t.Fatal(agentUsage)
	}
	for _, args := range [][]string{{"vars"}, {"vars", "set"}, {"vars", "clear", "extra"}} {
		if err := RunAgent(args, io.Discard, "test"); err == nil || !strings.Contains(err.Error(), "usage: reet agent vars") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestProjectVarsAreDeniedWhenTerminalOffOrLocked(t *testing.T) {
	for name, off := range map[string]func(*agentConfig){
		"terminal off": func(c *agentConfig) { c.TerminalEnabled = false },
		"locked":       func(c *agentConfig) { c.Locked = true },
	} {
		config := enrolledMachine(t, "https://example.invalid")
		if err := editAgentConfig(config, func(c *agentConfig) error { off(c); return nil }); err != nil {
			t.Fatal(err)
		}
		got := vmChangeProjectVars(config)(terminalproto.ProjectVars{Project: varsProject, Name: "TOKEN", Value: varsMarker, Real: true})
		if got != (terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatalf("%s: %+v", name, got)
		}
		if _, err := os.Lstat(projectvars.Beside(config).Dir); !os.IsNotExist(err) {
			t.Fatalf("%s wrote: %v", name, err)
		}
		store := projectvars.Beside(config)
		if err := store.Put(varsProject, projectvars.Variable{Name: "TOKEN", Value: varsMarker, Real: true}); err != nil {
			t.Fatal(err)
		}
		got = vmChangeProjectVars(config)(terminalproto.ProjectVars{Project: varsProject, Name: "TOKEN", Remove: true})
		if got != (terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatalf("%s removal: %+v", name, got)
		}
		if left, err := store.Read(varsProject); err != nil || len(left) != 1 {
			t.Fatalf("%s removed it: %v %v", name, left, err)
		}
	}
	got := vmChangeProjectVars(filepath.Join(t.TempDir(), "agent.json"))(terminalproto.ProjectVars{Project: varsProject, Name: "TOKEN", Value: varsMarker, Real: true})
	if got.Reason != terminalproto.VMMakeFailed || got.Detail != "reet could not read this machine's enrolment." {
		t.Fatalf("%+v", got)
	}
}

// A mistyped --config must not read as this machine holding nothing.
func TestAgentVarsNamesTheFolderItLookedIn(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	store := projectvars.Beside(config)
	if err := store.Put(varsProject, projectvars.Variable{Name: "TOKEN", Value: varsMarker, Real: true}); err != nil {
		t.Fatal(err)
	}
	was := fileBytes(t, filepath.Join(store.Dir, varsProject+".json"))
	// A relative path is named in full.
	t.Chdir(t.TempDir())
	wrong, err := filepath.Abs("project-variables")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"clear", "list"} {
		if out := varsCommand(t, "agnet.json", mode); out != "No project variables in "+wrong+".\n" {
			t.Fatalf("%s: %q", mode, out)
		}
	}
	if !bytes.Equal(was, fileBytes(t, filepath.Join(store.Dir, varsProject+".json"))) {
		t.Fatal("cleared another folder")
	}
}

// A project whose last variable goes while list runs is left out, not an error.
func TestAgentVarsListSkipsAProjectThatHasGone(t *testing.T) {
	store := projectvars.Beside(filepath.Join(t.TempDir(), "agent.json"))
	if err := store.Put(varsProject, projectvars.Variable{Name: "TOKEN", Value: varsMarker, Real: true}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := listVars(&out, store, []string{"project-000000000", varsProject}); err != nil {
		t.Fatal(err)
	}
	if want := "Project variables in " + store.Dir + ":\n" + varsProject + "\n  TOKEN  real value\n"; out.String() != want {
		t.Fatalf("%q", out.String())
	}
	out.Reset()
	if err := listVars(&out, store, []string{"project-000000000"}); err != nil || out.String() != "No project variables in "+store.Dir+".\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}

// Through the agent's own wiring and dispatch: saved, answered, the connection still up, and nothing logged.
func TestProjectVarsThroughTheAgentsControlWiring(t *testing.T) {
	config, c := browseEnrollment(t)
	var logged bytes.Buffer
	oldLog, oldSlog := log.Writer(), slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&logged)
	t.Cleanup(func() { slog.SetDefault(oldSlog); log.SetOutput(oldLog) })

	// A start is looked at only where the terminals' folder and tmux are there; no server has to run for a refusal.
	layout, err := terminalhost.NewEnrollmentLayout(config, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := terminalhost.Ensure(layout); err != nil {
		t.Fatal(err)
	}
	got := make(chan terminalproto.Message, 4)
	headers := http.Header{terminalproto.FeatureHeader: {strings.Join([]string{terminalproto.ProjectVarsFeature, terminalproto.ProjectVarsStartFeature, terminalproto.LaunchFeature, terminalproto.ACPFeature}, ",")}}
	handle, cleanup := terminalControl(t.Context(), config, c, "test")(t.Context(), http.DefaultClient, headers, 1, func(_ context.Context, m terminalproto.Message) error { got <- m; return nil })
	defer cleanup()
	send := func(id, session string, body terminalproto.Body) terminalproto.Body {
		t.Helper()
		if err := handle(t.Context(), terminalproto.Message{Version: terminalproto.Version, Generation: 1, RequestID: id, SessionID: session, Body: body}); err != nil {
			t.Fatal(err)
		}
		select {
		case m := <-got:
			if m.RequestID != id {
				t.Fatalf("%+v", m)
			}
			if _, err := terminalproto.Encode(m); err != nil {
				t.Fatal(err)
			}
			return m.Body
		case <-time.After(10 * time.Second):
			t.Fatal("no answer")
		}
		return nil
	}
	ask := func(id string, body terminalproto.ProjectVars) terminalproto.ProjectVarsResult {
		t.Helper()
		r, ok := send(id, "", &body).(terminalproto.ProjectVarsResult)
		if !ok {
			t.Fatalf("%+v", r)
		}
		return r
	}
	set := terminalproto.ProjectVars{Project: varsProject, Name: "TOKEN", Value: varsMarker, Real: true}
	if r := ask("vars-request-000001", set); r != (terminalproto.ProjectVarsResult{}) {
		t.Fatalf("%+v", r)
	}
	t.Run("a start", func(t *testing.T) {
		if _, err := terminalhost.FindTmux(t.Context()); err != nil {
			t.Skip(err)
		}
		// What was saved is what a start reads: only the one that names it gets as far as its folder, which is not there.
		start := func(id, names string) terminalproto.Result {
			t.Helper()
			r, _ := send(id, "vars-session-000001", &terminalproto.Create{Title: "Claude", Cols: 80, Rows: 24, Tool: "claude", Dir: filepath.Join(c.Home, "gone"), Vars: varsProject, VarNames: names}).(terminalproto.Result)
			return r
		}
		if r := start("vars-request-000005", "TOKEN"); r.Code != terminalproto.LaunchFailed {
			t.Errorf("a start with the saved variable: %+v", r)
		}
		if r := start("vars-request-000006", "GONE"); r.Code != terminalproto.ACPUnavailable || !strings.Contains(r.Detail, "no value for GONE") {
			t.Errorf("a start with one that is not there: %+v", r)
		}
	})
	refused := set
	refused.Name = "PATH"
	if r := ask("vars-request-000004", refused); r.Reason != terminalproto.VMMakeFailed || !strings.Contains(r.Detail, "PATH") || strings.Contains(r.Detail, "reet-marker") {
		t.Fatalf("%+v", r)
	}
	if r := ask("vars-request-000002", terminalproto.ProjectVars{Project: varsProject, Remove: true}); r != (terminalproto.ProjectVarsResult{}) {
		t.Fatalf("%+v", r)
	}
	if _, err := projectvars.Beside(config).Read(varsProject); err != projectvars.ErrNone {
		t.Fatal(err)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.TerminalEnabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if r := ask("vars-request-000003", set); r.Reason != terminalproto.VMMakeDenied {
		t.Fatalf("%+v", r)
	}
	if _, err := projectvars.Beside(config).Read(varsProject); err != projectvars.ErrNone {
		t.Fatal(err)
	}
	if strings.Contains(logged.String(), "reet-marker") {
		t.Fatalf("logged a value: %q", logged.String())
	}
}
