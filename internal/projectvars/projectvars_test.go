package projectvars

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const (
	project = "project-0123456789abcdef"
	marker  = "reet-marker-7f3a9c21d4"
	// The marker alone is too short to stand in for.
	secret = marker + "b1e8d64c0a9f5372"
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Beside(filepath.Join(t.TempDir(), "agent.json"))
}

func routed(name, value string) Variable {
	return Variable{Name: name, Value: value, Routes: []string{"owton.io"}, SetAt: 5}
}

func real(name, value string) Variable {
	return Variable{Name: name, Value: value, Real: true, SetAt: 5}
}

func put(t *testing.T, s Store, v Variable) {
	t.Helper()
	if err := s.Put(project, v); err != nil {
		t.Fatal(err)
	}
}

func TestPutThenReadGivesTheValueBack(t *testing.T) {
	s := newStore(t)
	if _, err := s.Read(project); !errors.Is(err, ErrNone) {
		t.Fatalf("before any save: %v", err)
	}
	b := real("B_URL", `postgres://u:p=q@h/db?x="$y" '`+marker)
	a := routed("A_TOKEN", secret)
	put(t, s, b)
	put(t, s, a)
	got, err := s.Read(project)
	for i := range got {
		got[i].ID = ""
	}
	if err != nil || !reflect.DeepEqual(got, []Variable{a, b}) {
		t.Fatalf("read %#v, %v", got, err)
	}
	a.Value = secret + "2"
	put(t, s, a)
	if got, _ = s.Read(project); len(got) != 2 || got[0].Value != a.Value {
		t.Fatal("replacing did not replace")
	}
	if ids, err := s.Projects(); err != nil || !reflect.DeepEqual(ids, []string{project}) {
		t.Fatal(ids, err)
	}
	if err := s.Remove(project, "A_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Read(project); len(got) != 1 || got[0].Name != "B_URL" {
		t.Fatal("remove one", got)
	}
	if err := s.Remove(project, "B_URL"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(project); !errors.Is(err, ErrNone) {
		t.Fatal("after the last one", err)
	}
}

func TestRemoveAndClear(t *testing.T) {
	s := newStore(t)
	// Absent is no error, and makes nothing.
	for _, err := range []error{s.Remove(project, ""), s.Remove(project, "A"), s.Clear()} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := s.Projects(); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	if _, err := os.Lstat(s.Dir); err == nil {
		t.Fatal("removing made the folder")
	}
	put(t, s, routed("A", secret))
	if err := s.Remove(project, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(project); !errors.Is(err, ErrNone) {
		t.Fatal(err)
	}
	put(t, s, routed("A", secret))
	// What a write cut short leaves behind holds values too, and a loose folder does not stop clearing.
	if err := os.WriteFile(filepath.Join(s.Dir, ".tmp-1"), []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.Dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != lockName {
		t.Fatal("left behind", entries, err)
	}
}

// loosen is what chmod -R does to the whole folder.
func loosen(t *testing.T, s Store) {
	t.Helper()
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.Chmod(filepath.Join(s.Dir, e.Name()), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(s.Dir, 0755); err != nil {
		t.Fatal(err)
	}
}

func TestLoosenedPermissionsDoNotStopRemoval(t *testing.T) {
	for name, remove := range map[string]func(Store) error{
		"clear":      Store.Clear,
		"remove all": func(s Store) error { return s.Remove(project, "") },
	} {
		s := newStore(t)
		put(t, s, routed("A", secret))
		loosen(t, s)
		if err := remove(s); err != nil {
			t.Fatal(name, err)
		}
		if _, err := os.Lstat(filepath.Join(s.Dir, project+".json")); err == nil {
			t.Fatal(name, "left the file")
		}
	}
}

func TestALinkedLockIsRefused(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	elsewhere := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(elsewhere, nil, 0644); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(s.Dir, lockName)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, lock); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err == nil {
		t.Fatal("cleared through a linked lock")
	}
	if info, _ := os.Stat(elsewhere); info.Mode().Perm() != 0644 {
		t.Fatal("changed the link's target", info.Mode())
	}
}

func TestRemovingOneFromALoosenedFile(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	put(t, s, routed("B", secret))
	loosen(t, s)
	if _, err := s.Read(project); err == nil {
		t.Fatal("read a loose file")
	}
	if err := s.Put(project, routed("C", secret)); err == nil {
		t.Fatal("saved into a loose folder")
	}
	if err := s.Remove(project, "A"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(s.Dir, project+".json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode(), err)
	}
	if err := os.Chmod(s.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(project); err != nil || len(got) != 1 || got[0].Name != "B" || got[0].Value != secret {
		t.Fatal(got, err)
	}
}

func TestRemovingByNameFromADamagedFile(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	if err := os.WriteFile(filepath.Join(s.Dir, project+".json"), []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	err := s.Remove(project, "A")
	if err == nil || strings.Contains(err.Error(), marker) || !strings.Contains(err.Error(), "Remove all of") {
		t.Fatal(err)
	}
	if err := s.Remove(project, ""); err != nil {
		t.Fatal(err)
	}
}

func TestClearTriesEveryEntry(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	// It sorts before the variables file and cannot be deleted.
	if err := os.MkdirAll(filepath.Join(s.Dir, "0stray", "x"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err == nil {
		t.Fatal("wants an error for what it left")
	}
	if _, err := os.Lstat(filepath.Join(s.Dir, project+".json")); err == nil {
		t.Fatal("left the variables")
	}
}

func TestLeftOversAreSweptWhateverTheFolderIsCalled(t *testing.T) {
	s := Beside(filepath.Join(t.TempDir(), "a[b]", "agent.json"))
	put(t, s, routed("A", secret))
	left := filepath.Join(s.Dir, tempPrefix+"1")
	if err := os.WriteFile(left, []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	put(t, s, routed("B", secret))
	if _, err := os.Lstat(left); err == nil {
		t.Fatal("left a value behind")
	}
}

func TestFilesArePrivate(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	for path, want := range map[string]os.FileMode{s.Dir: 0700, filepath.Join(s.Dir, project+".json"): 0600} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode().Perm() != want {
			t.Fatal(path, info.Mode(), err)
		}
	}
}

func TestALooseOrLinkedFileIsRefused(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, s Store, file string) error{
		"group readable": func(_ *testing.T, _ Store, f string) error { return os.Chmod(f, 0640) },
		"world readable": func(_ *testing.T, _ Store, f string) error { return os.Chmod(f, 0644) },
		"loose folder":   func(_ *testing.T, s Store, _ string) error { return os.Chmod(s.Dir, 0750) },
		"linked file": func(t *testing.T, _ Store, f string) error {
			elsewhere := filepath.Join(t.TempDir(), "v.json")
			if err := os.Rename(f, elsewhere); err != nil {
				return err
			}
			return os.Symlink(elsewhere, f)
		},
		"linked folder": func(t *testing.T, s Store, _ string) error {
			elsewhere := filepath.Join(t.TempDir(), "v")
			if err := os.Rename(s.Dir, elsewhere); err != nil {
				return err
			}
			return os.Symlink(elsewhere, s.Dir)
		},
		"damaged": func(_ *testing.T, _ Store, f string) error { return os.WriteFile(f, []byte(marker), 0600) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			put(t, s, routed("A", secret))
			if err := spoil(t, s, filepath.Join(s.Dir, project+".json")); err != nil {
				t.Fatal(err)
			}
			got, err := s.Read(project)
			if err == nil || errors.Is(err, ErrNone) || got != nil {
				t.Fatalf("read a spoilt store: %v", err)
			}
			for _, err := range []error{err, s.Put(project, routed("B", secret))} {
				if err == nil || strings.Contains(err.Error(), marker) {
					t.Fatal("wants a refusal with no value:", err)
				}
			}
		})
	}
}

func TestTwoPutsAtOnceBothSurvive(t *testing.T) {
	s := newStore(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := s.Put(project, routed(fmt.Sprintf("V%d", i%15), secret)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, err := s.Read(project); err != nil || len(got) != 15 {
		t.Fatal(len(got), err)
	}
}

func TestTheSeventeenthIsRefused(t *testing.T) {
	s := newStore(t)
	for i := range 16 {
		put(t, s, routed(fmt.Sprintf("V%d", i), secret))
	}
	put(t, s, routed("V3", secret+"new")) // replacing is not adding
	err := s.Put(project, routed("ONE_MORE", secret))
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Fatal(err)
	}
	if got, _ := s.Read(project); len(got) != 16 {
		t.Fatal(len(got))
	}
}

func TestARefusalNeverHoldsTheValue(t *testing.T) {
	s := newStore(t)
	for name, v := range map[string]Variable{
		"name is NAME=value": routed("A="+marker, secret),
		"refused name":       routed("PATH", secret),
		"two lines":          routed("A", secret+"\nx"),
		"too long":           routed("A", secret+strings.Repeat("x", 8192)),
		"neither":            {Name: "A", Value: marker},
		"both":               {Name: "A", Value: marker, Real: true, Routes: []string{"owton.io"}},
		"value as a route":   {Name: "A", Value: marker, Routes: []string{marker}},
		"value in a route":   {Name: "A", Value: marker, Routes: []string{"owton.io?" + marker}},
		"value as a port":    {Name: "A", Value: marker, Routes: []string{"owton.io:" + marker}},
		"cannot be faked":    routed("A", "has "+marker),
	} {
		err := s.Put(project, v)
		if err == nil || strings.Contains(err.Error(), marker) {
			t.Error(name, err)
		}
	}
	if err := s.Put(marker+"/x", routed("A", secret)); err == nil || strings.Contains(err.Error(), marker) {
		t.Error(err)
	}
	v := routed("A_NAME", secret)
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "variable", v)
	for _, shown := range []string{fmt.Sprint(v), fmt.Sprintf("%v %+v %#v %s %q", v, v, v, v, v), fmt.Sprintf("%v %#v", &v, []Variable{v}), log.String()} {
		if strings.Contains(shown, marker) || !strings.Contains(shown, "A_NAME") {
			t.Error(shown)
		}
	}
}

func TestAProjectIdIsNeverAPath(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"../x", "a/b", "", "../../../../etc/passwd", "0123456789abcdef/../x"} {
		if err := s.Put(id, routed("A", secret)); err == nil {
			t.Error("put", id)
		}
		if _, err := s.Read(id); err == nil || errors.Is(err, ErrNone) {
			t.Error("read", id, err)
		}
		if err := s.Remove(id, ""); err == nil {
			t.Error("remove", id)
		}
	}
}

func TestEveryRefusedName(t *testing.T) {
	names := strings.Fields(`PATH HOME SHELL USER LOGNAME TMPDIR TERM ENV BASH_ENV IFS PROMPT_COMMAND PYTHONPATH
		PYTHONSTARTUP PERL5OPT RUBYOPT NODE_OPTIONS BUN_OPTIONS JAVA_TOOL_OPTIONS LD_PRELOAD DYLD_INSERT_LIBRARIES GIT_DIR
		SSH_AUTH_SOCK TMUX TMUX_PANE REET_SERVER HTTPS_PROXY HTTP_PROXY ALL_PROXY NO_PROXY FTP_PROXY SSL_CERT_FILE
		SSL_CERT_DIR NODE_TLS_REJECT_UNAUTHORIZED AWS_CA_BUNDLE GH_TOKEN GITHUB_TOKEN ANTHROPIC_API_KEY
		ANTHROPIC_AUTH_TOKEN ANTHROPIC_BASE_URL ANTHROPIC_CUSTOM_HEADERS CLAUDE_CODE_OAUTH_TOKEN OPENAI_API_KEY
		OPENAI_BASE_URL ZDOTDIR CLAUDE_CONFIG_DIR CODEX_HOME GH_CONFIG_DIR lower 1A`)
	for _, entry := range vmhost.FenceEnv {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, name)
	}
	for _, p := range agentaccounts.OpenCodeProviders {
		names = append(append(names, p.Key), p.Also...)
	}
	for _, name := range names {
		if err := CheckName(name); err == nil {
			t.Error("accepted", name)
		}
	}
	for _, name := range []string{"OWTON_TOKEN", "DATABASE_URL", "PATHS", "MY_HOME", "ENVIRONMENT"} {
		if err := CheckName(name); err != nil {
			t.Error(err)
		}
	}
}

// The page says why as a name is typed, from these alone, so they must refuse what CheckName does.
func TestRefusedIsWhatCheckNameRefuses(t *testing.T) {
	names, starts := Refused()
	if len(names) < 40 || len(starts) < 10 {
		t.Fatalf("%d names and %d starts", len(names), len(starts))
	}
	for name, why := range names {
		if err := CheckName(name); err == nil || err.Error() != "A project cannot set "+name+": "+why+"." {
			t.Errorf("%s: %v", name, err)
		}
	}
	for start, why := range starts {
		if err := CheckName(start + "X"); err == nil || err.Error() != "A project cannot set "+start+"X: "+why+"." {
			t.Errorf("%s: %v", start, err)
		}
	}
}

// Each is one that an agent reet starts reads to choose its account, provider or settings.
func TestAProjectCannotSetWhatAnAgentRuns(t *testing.T) {
	for _, name := range strings.Fields(`OPENCODE_CONFIG OPENCODE_PERMISSION CLINE_API_KEY CLINE_DIR CLINEPASS_API_KEY CODEX_API_KEY
		DEFAULT_AUTH_REQUEST INITIAL_AGENT_MODE CLAUDE_CODE_USE_BEDROCK ANTHROPIC_BEDROCK_BASE_URL ANTHROPIC_MODEL XDG_DATA_HOME
		XDG_CONFIG_HOME GOOGLE_GEMINI_BASE_URL ANTIGRAVITY_PERM_GRANTS ANTIGRAVITY_APP_DATA_DIR AGY_CLI_DISABLE_AUTO_UPDATE
		COPILOT_ALLOW_ALL COPILOT_HOME`) {
		if err := CheckName(name); err == nil || !strings.HasPrefix(err.Error(), "A project cannot set "+name+": ") || !strings.Contains(err.Error(), "agent") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The advice that a sign-in has a place of its own is kept.
	if err := CheckName("ANTHROPIC_API_KEY"); err == nil || !strings.Contains(err.Error(), "machine sign-in") {
		t.Error(err)
	}
	for _, name := range strings.Fields(`CODEX CLAUDE MY_CLINE_TOKEN INCLINE_KEY OPENCODER_KEY CLAUDETTE_KEY GOOGLE_MAPS_KEY GH_HOST OLLAMA_HOST AWS_REGION OPENAI_MODEL ANTHROPICS BUN_ENV AGYLE_KEY`) {
		if err := CheckName(name); err != nil {
			t.Error(err)
		}
	}
}

// One saved before its name was refused stops every start, so it must be possible to remove it.
func TestAVariableWhoseNameIsRefusedNowCanBeRemoved(t *testing.T) {
	for _, name := range []string{"GH_CONFIG_DIR", "BUN_OPTIONS", "AGY_CLI_DISABLE_AUTO_UPDATE"} {
		s := newStore(t)
		put(t, s, real("KEPT", "kept value"))
		data, err := json.Marshal([]Variable{real("KEPT", "kept value"), real(name, secret)})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.file(project), data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := s.Put(project, real(name, secret)); err == nil {
			t.Error("saved again:", name)
		}
		if err := s.Remove(project, name); err != nil {
			t.Error(err)
		}
		if left, err := s.Read(project); err != nil || len(left) != 1 || left[0].Name != "KEPT" {
			t.Errorf("%s: left %v, %v", name, left, err)
		}
	}
}

func TestRoutes(t *testing.T) {
	for _, ok := range []string{"owton.io", "api.example.com/v1", "api.example.com?header=X-Token", "api.example.com:8443?query=key"} {
		if err := CheckRoutes([]string{ok}); err != nil {
			t.Error(ok, err)
		}
	}
	for _, bad := range []string{"10.0.0.1", "10.0.0.1:443", "127.1", "0x7f.0x1", "[::1]", "[::1]:443", "::1", "*", "*.example.com",
		"localhost", "a.localhost", "box", "box.", "https://owton.io", "me@owton.io", "owton.io/a b", ""} {
		if err := CheckRoutes([]string{"owton.io", bad}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := CheckRoutes(nil); err == nil {
		t.Error("accepted none")
	}
	four := []string{"a.io", "b.io", "c.io", "d.io"}
	if err := CheckRoutes(four); err != nil {
		t.Error(err)
	}
	if err := CheckRoutes(append(four, "e.io")); err == nil {
		t.Error("accepted five")
	}
}

func TestAValueThatCannotBeStoodInForNeedsReal(t *testing.T) {
	const plain = "password"
	if vmegress.CanFake(plain) == nil {
		t.Fatal("the test needs a value that cannot be faked")
	}
	s := newStore(t)
	err := s.Put(project, routed("A", plain))
	if err == nil || !strings.Contains(err.Error(), "Real value") || strings.Contains(err.Error(), plain) {
		t.Fatal(err)
	}
	put(t, s, real("A", plain))
}

// Current is for a microVM's proxy, which must not send a value that it cannot tell is still that variable's.
func TestCurrentGivesOnlyWhatIsCertainlyThere(t *testing.T) {
	s := newStore(t)
	const other = "project-fedcba9876543210"
	put(t, s, routed("A", secret))
	put(t, s, routed("B", secret+"b"))
	first, err := s.Current(project, "A")
	if err != nil || first.Value != secret || first.ID == "" {
		t.Fatalf("%q %q, %v", first.Name, first.ID, err)
	}
	put(t, s, routed("A", secret+"2"))
	if v, err := s.Current(project, "A"); err != nil || v.Value != secret+"2" || v.ID != first.ID {
		t.Fatalf("replaced: %v, the same one: %v", err, v.ID == first.ID)
	}
	if err := s.Remove(project, "A"); err != nil {
		t.Fatal(err)
	}
	put(t, s, routed("A", secret+"3"))
	if v, err := s.Current(project, "A"); err != nil || v.ID == first.ID {
		t.Fatalf("removed and added again: %v, taken for the one before: %v", err, v.ID == first.ID)
	}
	for _, ask := range [][2]string{{project, "C"}, {other, "A"}, {"../x", "A"}, {project, ""}} {
		if v, err := s.Current(ask[0], ask[1]); err == nil || v.Value != "" {
			t.Errorf("%v is there", ask)
		}
	}
	file := s.file(project)
	whole, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	const entry = `{"name":"A","value":"` + secret + `","routes":["example.com"],"setAt":5`
	for what, text := range map[string]string{
		"empty":                   "",
		"null":                    "null",
		"half written":            string(whole[:len(whole)/2]),
		"with more after it":      string(whole) + "[]",
		"of another shape":        `{"version":2,"variables":` + string(whole) + `}`,
		"with a field of a later": `[` + entry + `,"until":7}]`,
		"with two of the name":    `[` + entry + `},` + entry + `}]`,
		"with no site":            `[{"name":"A","value":"` + secret + `"}]`,
		"with no value":           `[{"name":"A","routes":["example.com"]}]`,
		"with a broad site":       `[{"name":"A","value":"` + secret + `","routes":["*.example.com"]}]`,
	} {
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if v, err := s.Current(project, "A"); err == nil || v.Value != "" || strings.Contains(err.Error(), marker) {
			t.Errorf("a file %s gave %v, %v", what, v, err)
		}
	}
	if err := errors.Join(os.WriteFile(file, whole, 0600), os.Chmod(file, 0644)); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Current(project, "A"); err == nil || v.Value != "" {
		t.Error("a file others can read was used")
	}
}

// One saved by an older reet has no id, and must not stay without one: it would be taken for whatever has its name next.
func TestAVariableWithoutAnIDIsGivenOneWhenItIsReplaced(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	if err := os.WriteFile(s.file(project), []byte(`[{"name":"A","value":"`+secret+`","routes":["example.com"],"setAt":5}]`), 0600); err != nil {
		t.Fatal(err)
	}
	put(t, s, routed("A", secret+"2"))
	if v, err := s.Current(project, "A"); err != nil || v.ID == "" {
		t.Fatalf("%q, %v", v.ID, err)
	}
}

// A proxy asks at each request, so Current does not make a stand-in to see whether one can be made: Check does, before a
// variable is saved and before a VM starts with it.
func TestCurrentDoesNotAskForAStandIn(t *testing.T) {
	s := newStore(t)
	put(t, s, routed("A", secret))
	if err := os.WriteFile(s.file(project), []byte(`[{"name":"A","value":"short","routes":["example.com"],"setAt":5}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Current(project, "A"); err != nil || v.Value != "short" || Check(v) == nil {
		t.Fatal(err)
	}
}
