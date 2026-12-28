//go:build linux || darwin

package terminalhost

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func waitFollowDir(t *testing.T, m *Manager, id, start, want string) {
	t.Helper()
	var got string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if got = m.FollowDir(t.Context(), id, start); got == want {
			return
		}
	}
	t.Fatalf("followed %q, want %q", got, want)
}

// A shell is followed into the checkout it is in, from any folder of it, and
// a folder that is no checkout leaves the session where it began. Claude Code
// in the pane is followed by what its own files say, since its process does
// not move.
func TestFollowDirShellThenClaude(t *testing.T) {
	m, opts := managerFixture(t)
	s := createManaged(t, m, 1)
	home, err := filepath.EvalSymlinks(opts.Home)
	if err != nil {
		t.Fatal(err)
	}
	main, tree, plain := filepath.Join(home, "app"), filepath.Join(home, "app-fix"), filepath.Join(home, "notes")
	for _, d := range []string{filepath.Join(main, ".git"), filepath.Join(main, "web", "src"), filepath.Join(tree, "docs"), plain} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A linked worktree has a .git file, not a folder.
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+main+"/.git/worktrees/app-fix\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFollowDir(t, m, s.ID, "", "")
	typeInShell(t, m, s.ID, "cd "+shellQuote(filepath.Join(main, "web", "src")))
	waitFollowDir(t, m, s.ID, "", main)
	typeInShell(t, m, s.ID, "cd "+shellQuote(plain))
	waitFollowDir(t, m, s.ID, tree, tree)
	typeInShell(t, m, s.ID, "cd "+shellQuote(main))
	waitFollowDir(t, m, s.ID, "", main)

	pid, err := m.command(context.Background(), 0, "display-message", "-p", "-t", "="+m.name(s.ID)+":", "#{pane_pid}")
	if err != nil {
		t.Fatal(err)
	}
	const conversation = "11111111-2222-3333-4444-555555555555"
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(home, ".claude", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// This test's own process is not in the pane, so its record is not the session's.
	write(fmt.Sprintf("sessions/%d.json", os.Getpid()), `{"sessionId":"99999999-2222-3333-4444-555555555555"}`)
	write("projects/-other/99999999-2222-3333-4444-555555555555.jsonl", `{"cwd":"`+plain+`"}`)
	write("sessions/"+strings.TrimSpace(string(pid))+".json", `{"sessionId":"`+conversation+`","cwd":"`+main+`"}`)
	log := `{"type":"user","cwd":"` + main + `"}` + "\n" +
		`{"type":"user","cwd":"` + filepath.Join(tree, "docs") + `","isSidechain":false}` + "\n" +
		`{"type":"assistant","cwd":"` + main + `","isSidechain":true}` + "\n" +
		`{"type":"last-prompt"}` + "\n" + `{"type":"user","cwd":"/ho`
	write("projects/-home-app/"+conversation+".jsonl", log)
	waitFollowDir(t, m, s.ID, "", tree)
	// More than the searched tail in front of it changes nothing.
	write("projects/-home-app/"+conversation+".jsonl", strings.Repeat("x", claudeTailBytes)+"\n"+log)
	waitFollowDir(t, m, s.ID, "", tree)
	// The agent removed its worktree: the pane's own folder is next.
	if err := os.RemoveAll(tree); err != nil {
		t.Fatal(err)
	}
	waitFollowDir(t, m, s.ID, "", main)
}

func TestDepthBelowCountsParents(t *testing.T) {
	self, parent := int32(os.Getpid()), int32(os.Getppid())
	if a, b := depthBelow(t.Context(), self, parent), depthBelow(t.Context(), parent, self); a != 1 || b != maxPaneDepth {
		t.Fatalf("child %d, parent %d", a, b)
	}
}

func TestCheckoutRootStaysBelowHome(t *testing.T) {
	home, outside := t.TempDir(), t.TempDir()
	for _, d := range []string{filepath.Join(home, ".git"), filepath.Join(home, "docs"), filepath.Join(outside, ".git")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", "docs", home, filepath.Join(home, "docs"), filepath.Join(home, "gone"), outside, filepath.Join(home, "link")} {
		if got := checkoutRoot(home, dir); got != "" {
			t.Errorf("%q followed to %q", dir, got)
		}
	}
}

func TestInspectSaysWhichFolderItFollowed(t *testing.T) {
	home, repo := inspectRepo(t)
	id := strings.Repeat("a", 32)
	r := InspectSession(t.Context(), home, terminalproto.Inspect{Dir: repo, View: "status", Session: id})
	assertInspect(t, r)
	if r.Dir != repo || r.Branch != "main" {
		t.Fatalf("followed %+v", r)
	}
	if r = InspectSession(t.Context(), home, terminalproto.Inspect{Dir: repo, View: "status"}); r.Dir != "" {
		t.Fatalf("an older controller would refuse this answer: %+v", r)
	}
	// No folder is never read as the home folder.
	if r = InspectSession(t.Context(), home, terminalproto.Inspect{View: "files", Session: id}); r.Reason != "unavailable" || r.Files != nil {
		t.Fatalf("no folder %+v", r)
	}
}
