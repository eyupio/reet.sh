package terminalhost

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	if handedSignInsFile == vmhost.SignInsFile || vmGuestPort == vmhost.GuestPort {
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
