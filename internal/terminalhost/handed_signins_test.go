package terminalhost

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

// handed points this test at a sign-ins file with content and mode, as a
// guest's would be, and answers its path.
func handed(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "signins.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	handedAt(t, path)
	return path
}

func handedAt(t *testing.T, path string) {
	t.Helper()
	old := handedSignInsFile
	handedSignInsFile = path
	t.Cleanup(func() { handedSignInsFile = old })
}

// This suite may itself be run in a VM, by a session working on reet: it
// must read no real sign-in, which a failing test would print.
func TestTheSuiteReadsNoRealSignIn(t *testing.T) {
	if handedSignInsFile == vmhost.SignInsFile || vmGuestPort == vmhost.GuestPort || vmhost.FencePort == "/dev/virtio-ports/reet.1" || vmhost.PortNames == "/sys/class/virtio-ports" {
		t.Fatal("the tests read this machine's own sign-ins file or channel device")
	}
}

func TestAHandedSignInIsRead(t *testing.T) {
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	if got := handedSignIn("GH_TOKEN"); got != "" {
		t.Fatalf("no file: %q", got)
	}
	handed(t, `{"GH_TOKEN":"handed","OTHER":"x"}`, 0o600)
	if got := handedSignIn("GH_TOKEN"); got != "handed" {
		t.Fatalf("got %q", got)
	}
	if got := handedSignIn("MISSING"); got != "" {
		t.Fatalf("a name that is not there: %q", got)
	}
}

func TestAHandedSignInIsReadOnlyFromThisUsersPrivateFile(t *testing.T) {
	good := `{"GH_TOKEN":"handed"}`
	for name, set := range map[string]func(t *testing.T){
		"readable by its group": func(t *testing.T) { handed(t, good, 0o640) },
		"readable by anyone":    func(t *testing.T) { handed(t, good, 0o644) },
		"a link": func(t *testing.T) {
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(handed(t, good, 0o600), link); err != nil {
				t.Fatal(err)
			}
			handedAt(t, link)
		},
		"a folder":         func(t *testing.T) { handedAt(t, t.TempDir()) },
		"not sign-ins":     func(t *testing.T) { handed(t, "not json", 0o600) },
		"a two-line value": func(t *testing.T) { handed(t, `{"GH_TOKEN":"two\nlines"}`, 0o600) },
		"an empty value":   func(t *testing.T) { handed(t, `{"GH_TOKEN":""}`, 0o600) },
		"too long":         func(t *testing.T) { handed(t, good+strings.Repeat(" ", 513<<10), 0o600) },
	} {
		t.Run(name, func(t *testing.T) {
			set(t)
			if got := handedSignIn("GH_TOKEN"); got != "" {
				t.Fatalf("read %q", got)
			}
		})
	}
}

func TestGitThatReachesGitHubCarriesTheHandedSignIn(t *testing.T) {
	// What the agent itself was started with is not a handed sign-in.
	t.Setenv("GH_TOKEN", "ambient")
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	if got := networkGitEnv(); !slices.Equal(got, []string{"GIT_TERMINAL_PROMPT=0"}) {
		t.Fatalf("no file: %q", got)
	}
	handed(t, `{"GH_TOKEN":"handed"}`, 0o600)
	if got := networkGitEnv(); !slices.Equal(got, []string{"GIT_TERMINAL_PROMPT=0", "GH_TOKEN=handed"}) {
		t.Fatalf("got %q", got)
	}
}

func TestExecGHListCarriesTheHandedSignIn(t *testing.T) {
	bin := shortTempDir(t)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nenv\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("GH_TOKEN", "ambient")
	handed(t, `{"GH_TOKEN":"handed"}`, 0o600)
	out, err := ExecGHList(t.Context(), "api", "user/repos")
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(string(out), "\n"); !slices.Contains(lines, "GH_TOKEN=handed") || slices.Contains(lines, "GH_TOKEN=ambient") {
		t.Fatalf("gh saw %q", out)
	}
}

// ghOnPath puts a gh on PATH, as ghCredentialArgs looks for one, and answers its path.
func ghOnPath(t *testing.T) string {
	t.Helper()
	bin := shortTempDir(t)
	gh := filepath.Join(bin, "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return gh
}

func TestHandedEnvAddsWhatTheSessionLacks(t *testing.T) {
	gh := ghOnPath(t)
	handed(t, `{"GH_TOKEN":"g","ANTHROPIC_API_KEY":"a","PATH":"/x"}`, 0o600)
	got := HandedEnv([]string{"PATH=/bin", "HOME=/h"})
	want := []string{
		"ANTHROPIC_API_KEY=a", "GH_TOKEN=g",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=credential.https://github.com.helper", "GIT_CONFIG_VALUE_0=!'" + gh + "' auth git-credential",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// Settings a session's environment already gives git are numbered from 0 too: adding ours would replace them.
func TestHandedEnvLeavesGitSettingsThatAreThere(t *testing.T) {
	ghOnPath(t)
	handed(t, `{"GH_TOKEN":"g"}`, 0o600)
	if got := HandedEnv([]string{"GIT_CONFIG_COUNT=2"}); !slices.Equal(got, []string{"GH_TOKEN=g"}) {
		t.Fatalf("got %q", got)
	}
	// A GH_TOKEN the session has is its own: nothing is added for it.
	if got := HandedEnv([]string{"GH_TOKEN=own"}); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

// A VM's agent is connected before the VM has written its sign-ins: the first
// session waits for them while the unit that takes them is at work, and no
// later one does.
func TestASessionWaitsWhileItsVMIsTakingItsSignIns(t *testing.T) {
	awaited, wait, coming := signInsAwaited, signInsWait, signInsComing
	t.Cleanup(func() { signInsAwaited, signInsWait, signInsComing = awaited, wait, coming })
	path := filepath.Join(t.TempDir(), "signins.json")
	handedAt(t, path)
	asks := 0
	start := func(limit time.Duration, answer func() bool) {
		signInsAwaited, signInsWait, asks = new(sync.Once), limit, 0
		signInsComing = func() (bool, bool) { asks++; return answer(), true }
	}
	still, over := func() bool { return true }, func() bool { return false }

	start(time.Minute, still)
	if got := HandedEnv(nil); len(got) != 0 || asks != 0 {
		t.Fatalf("an ordinary machine: %d entries after %d asks", len(got), asks)
	}
	asVM(t)
	start(time.Minute, over)
	if got := HandedEnv(nil); len(got) != 0 || asks != 1 {
		t.Fatalf("a VM that was handed nothing: %d entries after %d asks", len(got), asks)
	}
	start(time.Millisecond, still)
	HandedEnv(nil)
	if HandedEnv(nil); asks != 1 {
		t.Fatalf("a VM that never takes them was waited for again: %d asks", asks)
	}
	start(time.Minute, func() bool {
		if asks == 2 {
			if err := os.WriteFile(path, []byte(`{"EXAMPLE_API_KEY":"k"}`), 0o600); err != nil {
				t.Error(err)
			}
		}
		return true
	})
	if got := HandedEnv(nil); !slices.Equal(got, []string{"EXAMPLE_API_KEY=k"}) {
		t.Fatalf("the first session has %d entries", len(got))
	}
}

func TestHandedEnvIsNothingWithoutAFile(t *testing.T) {
	ghOnPath(t)
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	if got := HandedEnv([]string{"PATH=/bin"}); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

// fenced makes this machine a fenced VM's guest for the test.
func fenced(t *testing.T) {
	t.Helper()
	port := filepath.Join(t.TempDir(), "reet.1")
	if err := os.WriteFile(port, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := vmhost.FencePort
	vmhost.FencePort = port
	t.Cleanup(func() { vmhost.FencePort = old })
}

func TestHandedEnvInAFencedGuestAddsTheProxyEnvironment(t *testing.T) {
	ghOnPath(t)
	handed(t, `{"A_KEY":"a"}`, 0o600)
	if got := HandedEnv(nil); !slices.Equal(got, []string{"A_KEY=a"}) {
		t.Fatalf("unfenced: %q", got)
	}
	fenced(t)
	got := HandedEnv([]string{"NO_PROXY=own"})
	want := []string{"A_KEY=a"}
	for _, entry := range vmhost.FenceEnv {
		if !strings.HasPrefix(entry, "NO_PROXY=") { // the session's own is kept
			want = append(want, entry)
		}
	}
	if !slices.Equal(got, want) || !slices.Contains(got, "HTTPS_PROXY=http://127.0.0.1:3128") {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	// With nothing handed at all, a fenced session still goes out by the bridge.
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	if got := HandedEnv(nil); !slices.Equal(got, vmhost.FenceEnv) {
		t.Fatalf("nothing handed: %q", got)
	}
}

// The agent's own git and gh run with HOME, PATH and LANG only: in a fenced guest they need the proxy as well, or a
// clone into the VM goes direct, where there is no network device, and fails.
func TestGitAndGHInAFencedGuestGoOutByTheProxy(t *testing.T) {
	handedAt(t, filepath.Join(t.TempDir(), "none"))
	for name, env := range map[string]func() []string{"git": networkGitEnv, "gh": ghEnvironment} {
		if slices.Contains(env(), "HTTPS_PROXY=http://127.0.0.1:3128") {
			t.Fatalf("%s unfenced: %q", name, env())
		}
	}
	fenced(t)
	for name, env := range map[string]func() []string{"git": networkGitEnv, "gh": ghEnvironment} {
		for _, entry := range vmhost.FenceEnv {
			if !slices.Contains(env(), entry) {
				t.Fatalf("%s fenced lacks %s: %q", name, entry, env())
			}
		}
	}
}

// REET_ names are reet's own, such as the proxy's authority: a session is never handed one.
func TestHandedEnvNeverHandsAReetName(t *testing.T) {
	ghOnPath(t)
	handed(t, `{"A_KEY":"a","REET_EGRESS_CA":"c","REET_OTHER":"o"}`, 0o600)
	if got := HandedEnv(nil); !slices.Equal(got, []string{"A_KEY=a"}) {
		t.Fatalf("unfenced: %q", got)
	}
	fenced(t)
	for _, entry := range HandedEnv(nil) {
		if strings.HasPrefix(entry, "REET_") {
			t.Fatalf("fenced: handed %q", entry)
		}
	}
}

// git reads the helper from the environment alone: nothing is written in the guest.
func TestGitTakesTheHelperFromHandedEnv(t *testing.T) {
	gh := ghOnPath(t)
	handed(t, `{"GH_TOKEN":"g"}`, 0o600)
	cmd := exec.Command("git", "config", "--get", "credential.https://github.com.helper")
	cmd.Dir = t.TempDir()
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir()}, HandedEnv(nil)...)
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "!'"+gh+"' auth git-credential" {
		t.Fatalf("git said %q, %v", out, err)
	}
}
