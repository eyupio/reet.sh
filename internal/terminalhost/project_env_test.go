//go:build linux || darwin

package terminalhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const (
	varsProject = "project-000000001"
	varsMarker  = "reet-marker-7f3a9c21d4"
	varsValue   = varsMarker + `=b "c" $HOME 'd' \e #{x}; `
)

// varsStore keeps a project's variables, given as name then value, away from what a test searches.
func varsStore(t *testing.T, pairs ...string) projectvars.Store {
	t.Helper()
	store := projectvars.Store{Dir: filepath.Join(shortTempDir(t), "project variables")}
	for i := 0; i < len(pairs); i += 2 {
		if err := store.Put(varsProject, projectvars.Variable{Name: pairs[i], Value: pairs[i+1], Real: true}); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

// markerNowhere looks for a value in every file under the folders, but for those in may.
func markerNowhere(t *testing.T, may []string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || slices.Contains(may, path) {
				return nil
			}
			if data, _ := os.ReadFile(path); bytes.Contains(data, []byte(varsMarker)) {
				t.Errorf("%s holds a value", path)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProjectEnvPutsTheProjectsValueInPlaceOfAnother(t *testing.T) {
	store := varsStore(t, "TOKEN", varsValue, "OTHER", "o")
	got, err := ProjectEnv(store, varsProject, "OTHER,TOKEN", []string{"TOKEN=old", "A=1", "TOKEN=older", "TOKENS=2"})
	if want := []string{"A=1", "TOKENS=2", "OTHER=o", "TOKEN=" + varsValue}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q, %v; want %q", got, err, want)
	}
}

func TestSessionEnvGivesTheProjectsVariables(t *testing.T) {
	store := varsStore(t, "TOKEN", varsValue, "UNLISTED", varsMarker)
	signIns := handed(t, `{"GH_TOKEN":"the machine's"}`, 0o600)
	show := `printf '%s|%s|%s|%s' "$TOKEN" "$GH_TOKEN" "$UNLISTED" "$1"`
	given := []string{"--project", varsProject, "--vars", "TOKEN", "--store", store.Dir}
	out, err := sessionEnv(t, signIns, append(given, "--", "/bin/sh", "-c", show, "sh", "--project")...)
	if want := varsValue + "|the machine's||--project"; err != nil || out != want {
		t.Fatalf("%q, %v; want %q", out, err, want)
	}
	loose := varsStore(t, "TOKEN", varsValue)
	if err := os.Chmod(filepath.Join(loose.Dir, varsProject+".json"), 0o644); err != nil {
		t.Fatal(err)
	}
	for what, args := range map[string][]string{
		"none there":       {"--project", "project-000000002", "--vars", "TOKEN", "--store", store.Dir},
		"one missing":      {"--project", varsProject, "--vars", "TOKEN,GONE", "--store", store.Dir},
		"a loose file":     {"--project", varsProject, "--vars", "TOKEN", "--store", loose.Dir},
		"no project":       {"--project", "", "--vars", "TOKEN", "--store", store.Dir},
		"no names":         {"--project", varsProject, "--vars", "", "--store", store.Dir},
		"names not given":  {"--project", varsProject, "--store", store.Dir},
		"a relative store": {"--project", varsProject, "--vars", "TOKEN", "--store", "store"},
		"no store":         {"--project", varsProject, "--vars", "TOKEN"},
	} {
		out, err := sessionEnv(t, signIns, append(args, "--", "/bin/sh", "-c", "echo ran")...)
		if err == nil || strings.Contains(out, "ran") || strings.Contains(out, varsMarker) || !strings.Contains(out, args[1]) && !strings.Contains(out, "usage") {
			t.Errorf("%s: %q, %v", what, out, err)
		}
	}
}

// varsManager is a manager with a store, whose claude writes the variable it was given into the file record.
func varsManager(t *testing.T, store projectvars.Store) (m *Manager, opts ManagerOptions, record string) {
	t.Helper()
	m, opts = managerFixture(t)
	m.projectVars, m.shell = store, "/bin/sh"
	record = filepath.Join(shortTempDir(t), "token")
	agent := filepath.Join(filepath.Dir(record), "claude")
	if err := os.WriteFile(agent, []byte("#!/bin/sh\nprintf '%s' \"$TOKEN\" > '"+record+".tmp'\nmv '"+record+".tmp' '"+record+"'\nexec sleep 60\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	m.lookPath = func(name string) (string, error) {
		if name == "claude" {
			return agent, nil
		}
		return "", errors.New("not found")
	}
	return m, opts, record
}

func TestATerminalGetsItsProjectsVars(t *testing.T) {
	store := varsStore(t, "TOKEN", varsValue)
	m, opts, record := varsManager(t, store)
	calls := recordingTmux(t, m)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := []string{self, SessionEnvCommand, "--project", varsProject, "--vars", "TOKEN", "--store", store.Dir, "--"}
	agent := terminalproto.Create{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude", Vars: varsProject, VarNames: "TOKEN"}
	if s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), agent); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	if got := waitFileHas(t, record, varsMarker); got != varsValue {
		t.Errorf("the agent got %q, want %q", got, varsValue)
	}
	plain := terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30, Vars: varsProject, VarNames: "TOKEN"}
	if s, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), plain); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	shown := record + "-shell"
	typeInShell(t, m, testSessionID(2), `printf '%s' "$TOKEN" > `+shown+`.tmp; mv `+shown+`.tmp `+shown)
	if got := waitFileHas(t, shown, varsMarker); got != varsValue {
		t.Errorf("the plain terminal got %q, want %q", got, varsValue)
	}
	created := newSessionCalls(calls())
	if len(created) != 2 || !reflect.DeepEqual(created[0][len(created[0])-len(wrapper)-1:len(created[0])-1], wrapper) ||
		!reflect.DeepEqual(created[1][len(created[1])-len(wrapper)-2:], append(slices.Clone(wrapper), "/bin/sh", "-l")) {
		t.Errorf("launch arguments: %q", created)
	}
	// A repeat of a request is the same one, though the variables have gone since.
	if err := store.Remove(varsProject, ""); err != nil {
		t.Fatal(err)
	}
	if s, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), plain); err != nil || s.ID != testSessionID(2) || len(newSessionCalls(calls())) != 2 {
		t.Errorf("a repeated create: %+v, %v", s, err)
	}
	for _, args := range [][]string{{"show-environment", "-g"}, {"show-environment", "-t", "=" + m.name(testSessionID(1))}, {"show-environment", "-t", "=" + m.name(testSessionID(2))}} {
		if out, err := m.command(context.Background(), 256<<10, args...); err != nil || bytes.Contains(out, []byte(varsMarker)) {
			t.Errorf("%q: %q, %v", args, out, err)
		}
	}
	if strings.Contains(strings.Join(slices.Concat(calls()...), "\n"), varsMarker) {
		t.Error("tmux was given a value")
	}
	markerNowhere(t, []string{record, shown}, opts.Home, opts.Layout.Dir, filepath.Dir(record))
}

// olderRegistry is registry.json as a reet from before variables reads it: a field that it does not know closes terminal
// control on the machine, so going back to that reet needs a file without one.
type olderRegistry struct {
	Version      int                       `json:"version"`
	EnrollmentID string                    `json:"enrollmentId"`
	Sessions     map[string]ManagedSession `json:"sessions"`
	Operations   map[string]struct {
		RequestID string `json:"requestId"`
		SessionID string `json:"sessionId"`
		Kind      string `json:"kind"`
		Create    *struct {
			Title string                `json:"title"`
			Cols  int                   `json:"cols"`
			Rows  int                   `json:"rows"`
			Tool  string                `json:"tool"`
			Dir   string                `json:"dir"`
			Desk  terminalproto.DeskRef `json:"desk"`
		} `json:"create"`
		Complete bool `json:"complete"`
	} `json:"operations"`
}

func TestAnOlderReetReadsTheRegistryOfTerminalsWithVars(t *testing.T) {
	m, opts, record := varsManager(t, varsStore(t, "TOKEN", varsValue))
	calls := recordingTmux(t, m)
	in := terminalproto.Create{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude", Vars: varsProject, VarNames: "TOKEN"}
	first, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in)
	if err != nil {
		t.Fatal(err)
	}
	if got := waitFileHas(t, record, varsMarker); got != varsValue {
		t.Errorf("the agent got %q", got)
	}
	data, err := os.ReadFile(m.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var older olderRegistry
	if err := d.Decode(&older); err != nil || len(older.Operations) != 1 {
		t.Errorf("an older reet: %+v, %v", older, err)
	}
	// The receipt still answers the same request, also after a restart, and still refuses another.
	again, err := NewManager(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	again.lookPath, again.projectVars = m.lookPath, m.projectVars
	if s, err := again.Create(context.Background(), testRequestID(1), testSessionID(1), in); err != nil || s.ID != first.ID || len(newSessionCalls(calls())) != 1 {
		t.Errorf("a repeat: %+v, %v", s, err)
	}
	in.Title = "Another"
	if _, err := again.Create(context.Background(), testRequestID(1), testSessionID(1), in); !errors.Is(err, ErrOperationConflict) {
		t.Errorf("another request under its id: %v", err)
	}
}

func TestADeskShellWithVarsKeepsItsHistory(t *testing.T) {
	m, home := deskShellFixture(t, "bash", map[string]string{".bash_profile": "PS1='ready> '\n"})
	m.projectVars = varsStore(t, "TOKEN", varsValue)
	in := terminalproto.Create{Title: "Shell", Cols: 120, Rows: 40, Desk: terminalproto.DeskRef{Pane: deskPaneA}, Vars: varsProject, VarNames: "TOKEN"}
	if s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	shown := filepath.Join(shortTempDir(t), "shown")
	line := `printf '%s' "$TOKEN" > ` + shown
	typeInShell(t, m, testSessionID(1), line)
	if got := waitFileHas(t, shown, varsMarker); got != varsValue {
		t.Errorf("the desk's shell got %q", got)
	}
	waitFileHas(t, deskHistoryFile(home, m.shell, deskPaneA), line)
	markerNowhere(t, nil, home)
}

// A start that cannot be given its variables is refused, by project, before tmux is asked for anything.
func TestATerminalWhoseVarsCannotBeGivenIsRefused(t *testing.T) {
	kept := varsStore(t, "TOKEN", varsValue)
	loose := varsStore(t, "TOKEN", varsValue)
	if err := os.Chmod(filepath.Join(loose.Dir, varsProject+".json"), 0o644); err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		store  projectvars.Store
		binary func() (string, error)
		says   string
	}{
		"none there":        {varsStore(t), os.Executable, "no value for TOKEN. Add it again."},
		"one missing":       {varsStore(t, "OTHER", varsValue), os.Executable, "no value for TOKEN. Add it again."},
		"a loose file":      {loose, os.Executable, "private to you"},
		"no reet":           {kept, func() (string, error) { return "", errors.New("gone") }, "its own program"},
		"no store at all":   {projectvars.Store{}, os.Executable, ""},
		"a relative reet":   {kept, func() (string, error) { return "reet", nil }, "its own program"},
		"a reet since gone": {kept, func() (string, error) { return "/nonexistent/reet", nil }, "its own program"},
	} {
		t.Run(what, func(t *testing.T) {
			m, opts, record := varsManager(t, c.store)
			calls := recordingTmux(t, m)
			paneLogBinary = c.binary
			t.Cleanup(func() { paneLogBinary = os.Executable })
			for i, in := range []terminalproto.Create{{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude", Vars: varsProject, VarNames: "TOKEN"}, {Title: "Shell", Cols: 100, Rows: 30, Vars: varsProject, VarNames: "TOKEN"}} {
				_, err := m.Create(context.Background(), testRequestID(i+1), testSessionID(i+1), in)
				var refused ProjectVarsError
				if !errors.As(err, &refused) || refused.Project != varsProject || !strings.Contains(err.Error(), varsProject) || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), varsMarker) {
					t.Errorf("%s: %v", in.Title, err)
				}
			}
			if got := calls(); len(got) != 0 {
				t.Errorf("tmux was asked %q", got)
			}
			if _, err := os.Stat(record); err == nil {
				t.Error("the agent ran")
			}
			if r, err := m.loadRegistry(); err != nil || len(r.Sessions)+len(r.Operations) != 0 {
				t.Errorf("a refusal left %+v, %v", r, err)
			}
			markerNowhere(t, nil, opts.Home, opts.Layout.Dir)
		})
	}
}

// A command line is read by anybody on the machine, so what starts a session is checked there too.
func TestVarsAreNotOnTheCommandLine(t *testing.T) {
	m, _, record := varsManager(t, varsStore(t, "TOKEN", varsValue))
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude", Vars: varsProject, VarNames: "TOKEN"}); err != nil {
		t.Fatal(err)
	}
	waitFileHas(t, record, varsMarker)
	out, err := exec.Command("ps", "-A", "-ww", "-o", "args=").Output()
	if err != nil {
		t.Skip("no ps here:", err)
	}
	if bytes.Contains(out, []byte(varsMarker)) {
		t.Error("a process shows a value")
	}
}

// guestVars is a VM whose host handed it values, with a store that has never held one.
func guestVars(t *testing.T, values map[string]string) projectvars.Store {
	t.Helper()
	asVM(t)
	b, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	handed(t, string(b), 0o600)
	return projectvars.Store{Dir: filepath.Join(shortTempDir(t), "project-variables")}
}

func TestHandedVarsAreTheVMsProjects(t *testing.T) {
	store := guestVars(t, map[string]string{"GH_TOKEN": "g", "OTHER": "o", "TOKEN": varsValue, vmhost.ProjectVarsName: "TOKEN"})
	vars, err := HandedVars(t.Context())
	if err != nil || len(vars) != 1 || vars[0].Name != "TOKEN" || vars[0].Value != varsValue {
		t.Fatalf("%v, %v", vars, err)
	}
	// They are given apart, in place of what is set, and never as the machine's sign-ins.
	for _, entry := range HandedEnv(nil) {
		if strings.HasPrefix(entry, "TOKEN=") || strings.HasPrefix(entry, "REET_") {
			t.Errorf("among the sign-ins: %s", entry)
		}
	}
	if store.Ever() {
		t.Error("reading them made the store")
	}
	guestVars(t, map[string]string{"GH_TOKEN": "g"})
	if vars, err := HandedVars(t.Context()); err != nil || len(vars) != 0 {
		t.Errorf("a VM of no project with any: %v, %v", vars, err)
	}
	guestVars(t, map[string]string{"TOKEN": varsValue, vmhost.ProjectVarsName: "GONE,TOKEN"})
	if _, err := HandedVars(t.Context()); err == nil || !strings.Contains(err.Error(), "GONE") || strings.Contains(err.Error(), varsMarker) {
		t.Errorf("one named and not there: %v", err)
	}
	// Nothing came, and its host never said that any would.
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	signInsAwaited.Do(func() {})
	if _, err := HandedVars(t.Context()); err != nil {
		t.Errorf("one with none coming: %v", err)
	}
}

// A plain terminal is given no sign-ins, so it does not wait for them: its host has not said that variables come.
func TestAPlainTerminalDoesNotWaitForSignIns(t *testing.T) {
	m, _, _ := varsManager(t, projectvars.Store{Dir: filepath.Join(shortTempDir(t), "project-variables")})
	asVM(t)
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	awaited, coming := signInsAwaited, signInsComing
	t.Cleanup(func() { signInsAwaited, signInsComing = awaited, coming })
	signInsAwaited, signInsComing = new(sync.Once), func() (bool, bool) {
		t.Error("the unit that takes the sign-ins was asked about")
		return false, true
	}
	if s, err := m.Create(t.Context(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	waited := true
	if signInsAwaited.Do(func() { waited = false }); waited {
		t.Error("it waited for the sign-ins")
	}
}

// tokenHanded is the guest's file where TOKEN was handed as its project's.
func tokenHanded(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"TOKEN": varsValue, vmhost.ProjectVarsName: "TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// varsComing makes this VM one whose host said that it would hand it variables, by the port or only by its name in the
// kernel. unit answers for the unit that takes them, by how often it has been asked.
func varsComing(t *testing.T, linked bool, unit func(asks int) (coming, known bool)) {
	t.Helper()
	dir := t.TempDir()
	port, names := filepath.Join(dir, "reet.2"), filepath.Join(dir, "ports")
	if linked {
		if err := os.WriteFile(port, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	} else if err := errors.Join(os.MkdirAll(filepath.Join(names, "vport1p3"), 0o700), os.WriteFile(filepath.Join(names, "vport1p3", "name"), []byte("reet.2\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	oldPort, oldNames, oldComing := vmhost.VarsPort, vmhost.PortNames, signInsComing
	t.Cleanup(func() { vmhost.VarsPort, vmhost.PortNames, signInsComing = oldPort, oldNames, oldComing })
	asks := 0
	vmhost.VarsPort, vmhost.PortNames = port, names
	signInsComing = func() (bool, bool) { asks++; return unit(asks) }
	signInsAwaited.Do(func() {}) // the one wait for the sign-ins is over, and does not stand in for this one
}

func TestASessionWaitsForVarsThatAreComing(t *testing.T) {
	both := tokenHanded(t)
	arrive := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Error(err)
		}
	}
	for what, c := range map[string]struct {
		linked bool
		unit   func(path string, asks int) (coming, known bool)
		says   string // "" for given
	}{
		"while the unit runs": {true, func(path string, asks int) (bool, bool) {
			if asks == 3 {
				arrive(path, both)
			}
			return true, true
		}, ""},
		"while the unit cannot be asked about": {true, func(path string, asks int) (bool, bool) {
			if asks == 3 {
				arrive(path, both)
			}
			return false, false
		}, ""},
		"that came as the unit ended": {true, func(path string, _ int) (bool, bool) {
			arrive(path, both)
			return false, true
		}, ""},
		"by the kernel's name for the port": {false, func(path string, _ int) (bool, bool) {
			arrive(path, both)
			return true, true
		}, ""},
		"that never came":        {true, func(string, int) (bool, bool) { return false, true }, "then start it on Machines in reet"},
		"with only the sign-ins": {true, func(path string, _ int) (bool, bool) { arrive(path, `{"GH_TOKEN":"g"}`); return false, true }, "then start it on Machines in reet"},
		"in a file that is not believed": {true, func(path string, _ int) (bool, bool) {
			arrive(path, both)
			if err := os.Chmod(path, 0o644); err != nil {
				t.Error(err)
			}
			return false, true
		}, "then start it on Machines in reet"},
	} {
		t.Run(what, func(t *testing.T) {
			asVM(t)
			path := filepath.Join(t.TempDir(), "signins.json")
			handedAt(t, path)
			varsComing(t, c.linked, func(asks int) (bool, bool) { return c.unit(path, asks) })
			for range 2 { // each session, and not only a process's first
				vars, err := HandedVars(t.Context())
				var refused ProjectVarsError
				switch {
				case c.says == "" && (err != nil || len(vars) != 1 || vars[0].Value != varsValue):
					t.Fatalf("%v, %v", vars, err)
				case c.says != "" && (!errors.As(err, &refused) || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), varsMarker)):
					t.Fatal(err)
				}
			}
		})
	}
	// Whoever asked has gone, or reet is ending.
	asVM(t)
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	ctx, cancel := context.WithCancel(t.Context())
	varsComing(t, true, func(int) (bool, bool) { cancel(); return true, true })
	var refused ProjectVarsError
	if _, err := HandedVars(ctx); !errors.As(err, &refused) || !strings.Contains(err.Error(), "in a minute") {
		t.Fatal(err)
	}
}

// The values come between the read that failed and the check. The failure stands: what was read decides how it is wrapped.
func TestATerminalIsNotStartedOnAReadThatFailed(t *testing.T) {
	asVM(t)
	path := filepath.Join(t.TempDir(), "signins.json")
	handedAt(t, path)
	varsComing(t, true, func(int) (bool, bool) { return false, true })
	m, _, _ := varsManager(t, projectvars.Store{Dir: filepath.Join(shortTempDir(t), "project-variables")})
	calls := recordingTmux(t, m)
	content := tokenHanded(t)
	m.yoloConsent = func() error {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Error(err)
		}
		return nil
	}
	_, err := m.Create(t.Context(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30})
	var refused ProjectVarsError
	if !errors.As(err, &refused) || len(calls()) != 0 {
		t.Fatalf("%v, tmux was asked %q", err, calls())
	}
}

func TestPlainTerminalInAFencedVMGetsTheProxy(t *testing.T) {
	store := guestVars(t, map[string]string{"GH_TOKEN": "private"})
	fenced(t)
	m, _, record := varsManager(t, store)
	if _, err := m.Create(t.Context(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	typeInShell(t, m, testSessionID(1), `printf 'ready|%s|%s|%s|%s' "$HTTPS_PROXY" "$NODE_EXTRA_CA_CERTS" "$NODE_USE_ENV_PROXY" "$GH_TOKEN" > `+record+`.tmp; mv `+record+`.tmp `+record)
	if got := waitFileHas(t, record, "ready"); got != "ready|http://127.0.0.1:3128|/etc/ssl/certs/ca-certificates.crt|1|" {
		t.Errorf("the plain terminal got %q", got)
	}
}

// Each kind of session, and what the VM's host handed it: the project's to all of them, the sign-ins to agents alone.
func TestSessionsOnAVMGetItsProjectsVars(t *testing.T) {
	fenced(t)
	values := map[string]string{"GH_TOKEN": "the machine's", "TOKEN": varsValue, vmhost.ProjectVarsName: "TOKEN"}
	store := guestVars(t, values)
	m, opts, record := varsManager(t, store)
	// The pane's reet is another process, which is told the file by name.
	wrapper := filepath.Join(filepath.Dir(record), "reet")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nREET_TEST_SIGNINS='"+handedSignInsFile+"' exec '"+self+"' \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	paneLogBinary = func() (string, error) { return wrapper, nil }
	t.Cleanup(func() { paneLogBinary = os.Executable })
	agent := filepath.Join(filepath.Dir(record), "claude")
	show := `printf '%s|%s|%s' "$TOKEN" "$GH_TOKEN" "$REET_PROJECT_VARS" > `
	if err := os.WriteFile(agent, []byte("#!/bin/sh\n"+show+"'"+record+".tmp'\nmv '"+record+".tmp' '"+record+"'\nexec sleep 60\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	calls := recordingTmux(t, m)
	if s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), terminalproto.Create{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude"}); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	if got := waitFileHas(t, record, varsMarker); got != varsValue+"|the machine's|" {
		t.Errorf("the agent got %q", got)
	}
	if s, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}); err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	shown := record + "-shell"
	typeInShell(t, m, testSessionID(2), `printf '%s|%s|%s|%s' "$TOKEN" "$GH_TOKEN" "$REET_PROJECT_VARS" "$https_proxy" > `+shown+`.tmp; mv `+shown+`.tmp `+shown)
	if got := waitFileHas(t, shown, varsMarker); got != varsValue+"|||http://127.0.0.1:3128" {
		t.Errorf("the plain terminal got %q", got)
	}
	created := newSessionCalls(calls())
	if len(created) != 2 || !reflect.DeepEqual(created[0][len(created[0])-4:], []string{wrapper, SessionEnvCommand, "--", agent}) ||
		!reflect.DeepEqual(created[1][len(created[1])-6:], []string{wrapper, SessionEnvCommand, "--shell", "--", "/bin/sh", "-l"}) {
		t.Errorf("launch arguments: %q", created)
	}
	for _, args := range [][]string{{"show-environment", "-g"}, {"show-environment", "-t", "=" + m.name(testSessionID(1))}, {"show-environment", "-t", "=" + m.name(testSessionID(2))}} {
		if out, err := m.command(context.Background(), 256<<10, args...); err != nil || bytes.Contains(out, []byte(varsMarker)) {
			t.Errorf("%q: %q, %v", args, out, err)
		}
	}
	if strings.Contains(strings.Join(slices.Concat(calls()...), "\n"), varsMarker) {
		t.Error("tmux was given a value")
	}
	markerNowhere(t, []string{record, shown}, opts.Home, opts.Layout.Dir, filepath.Dir(record))
}

func TestADeskShellOnAVMGetsItsProjectsVars(t *testing.T) {
	store := guestVars(t, map[string]string{"GH_TOKEN": "the machine's", "TOKEN": varsValue, vmhost.ProjectVarsName: "TOKEN"})
	m, _ := deskShellFixture(t, "bash", map[string]string{".bash_profile": "PS1='ready> '\n"})
	m.projectVars = store
	calls := recordingTmux(t, m)
	in := terminalproto.Create{Title: "Shell", Cols: 120, Rows: 40, Desk: terminalproto.DeskRef{Pane: deskPaneA}}
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err != nil {
		t.Fatal(err)
	}
	if created := newSessionCalls(calls()); len(created) != 1 || !slices.Contains(created[0], SessionEnvCommand) || !slices.Contains(created[0], "--shell") {
		t.Fatalf("launch arguments: %q", created)
	}
}

func TestASessionOnAVMThatCannotGetItsProjectsVarsIsRefused(t *testing.T) {
	values := map[string]string{"TOKEN": varsValue, vmhost.ProjectVarsName: "TOKEN"}
	for what, c := range map[string]struct {
		spoil func(*testing.T, projectvars.Store)
		says  string
	}{
		"no reet": {func(t *testing.T, _ projectvars.Store) {
			paneLogBinary = func() (string, error) { return "", errors.New("gone") }
			t.Cleanup(func() { paneLogBinary = os.Executable })
		}, "its own program"},
		"one not handed": {func(t *testing.T, _ projectvars.Store) {
			guestVars(t, map[string]string{vmhost.ProjectVarsName: "TOKEN"})
		}, "TOKEN"},
		"nothing handed at this start": {func(t *testing.T, _ projectvars.Store) {
			varsComing(t, true, func(int) (bool, bool) { return false, true })
			handedAt(t, filepath.Join(t.TempDir(), "none"))
		}, "then start it on Machines in reet"},
	} {
		t.Run(what, func(t *testing.T) {
			store := guestVars(t, values)
			m, _, _ := varsManager(t, store)
			calls := recordingTmux(t, m)
			c.spoil(t, store)
			for i, in := range []terminalproto.Create{{Title: "Claude", Cols: 100, Rows: 30, Tool: "claude"}, {Title: "Shell", Cols: 100, Rows: 30}} {
				_, err := m.Create(context.Background(), testRequestID(i+1), testSessionID(i+1), in)
				var refused ProjectVarsError
				if !errors.As(err, &refused) || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), varsMarker) {
					t.Errorf("%s: %v", in.Title, err)
				}
			}
			if err := CheckProjectVars(t.Context(), store, "", ""); err == nil {
				t.Error("a switch would find out once its first side has stopped")
			}
			if got := calls(); len(got) != 0 {
				t.Errorf("tmux was asked %q", got)
			}
		})
	}
}

// A terminal is refused for one that the VM was not handed, and never told the project's id: the VM holds one project's.
func TestATerminalOnAVMNeedsEachVarThatIsListed(t *testing.T) {
	store := guestVars(t, map[string]string{"OLD": "o", "TOKEN": varsValue, vmhost.ProjectVarsName: "OLD,TOKEN"})
	m, _, _ := varsManager(t, store)
	calls := recordingTmux(t, m)
	in := terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30, Vars: varsProject, VarNames: "ADDED,TOKEN"}
	const want = "reet could not give this session the variables of project " + varsProject + ". The machine that hosts this microVM did not hand it ADDED. Stop the microVM and then start it on Machines in reet, which offers that after about five minutes."
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err == nil || err.Error() != want || len(calls()) != 0 {
		t.Fatalf("%v, tmux was asked %q", err, calls())
	}
	in.VarNames = "TOKEN"
	if _, err := m.Create(context.Background(), testRequestID(2), testSessionID(2), in); err != nil {
		t.Fatal(err)
	}
	if created := newSessionCalls(calls()); len(created) != 1 || !slices.Contains(created[0], SessionEnvCommand) || slices.Contains(created[0], "--project") {
		t.Errorf("launch arguments: %q", created)
	}
}
