package terminalhost

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func withCreate(repo string, dirs ...terminalproto.WithDir) terminalproto.Create {
	in := worktreeCreate(repo, testRun)
	in.With = terminalproto.EncodeWith(dirs)
	return in
}

func TestManagerWithMakesAWorktreePerRepositoryAndTellsTheAgent(t *testing.T) {
	m, opts, _, record, repo, realHome := worktreeManager(t)
	lib := newRepo(t, opts.Home, "code/lib")
	docs := filepath.Join(opts.Home, "docs") // a plain folder: no worktree
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	in := withCreate(repo,
		terminalproto.WithDir{Dir: lib, Label: terminalproto.WithChange, Worktree: true},
		terminalproto.WithDir{Dir: docs, Label: terminalproto.WithReference})
	s, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in)
	if err != nil || s.State != terminalproto.Running {
		t.Fatal(s, err)
	}
	site, libTree := wantPath(realHome, "p", "site", testRun), wantPath(realHome, "p", "lib", testRun)
	realDocs, _ := filepath.EvalSymlinks(docs)
	got := readRecord(t, record)
	note := "Besides the folder you start in, these folders are part of this task:\n- " + libTree + " (change)\n- " + realDocs + " (reference)"
	want := []string{"--add-dir", libTree, "--add-dir", realDocs, "--", note, site}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("agent argv and cwd:\n got %q\nwant %q", got, want)
	}
	if got := testGit(t, libTree, "symbolic-ref", "HEAD"); got != "refs/heads/reet/p-"+testRun {
		t.Fatal(got)
	}
	// A plain folder is handed over as it is.
	if _, err := os.Lstat(filepath.Join(docs, ".git")); err == nil {
		t.Fatal("a plain folder gained a repository")
	}
}

func TestManagerWithUndoesEveryWorktreeWhenOneFails(t *testing.T) {
	m, opts, _, _, repo, realHome := worktreeManager(t)
	lib := newRepo(t, opts.Home, "code/lib")
	writeFile(t, filepath.Join(lib, ".git", "MERGE_HEAD"), testGit(t, lib, "rev-parse", "HEAD")+"\n")
	calls := recordingTmux(t, m)
	_, err := m.Create(context.Background(), testRequestID(1), testSessionID(1),
		withCreate(repo, terminalproto.WithDir{Dir: lib, Label: terminalproto.WithChange, Worktree: true}))
	refusedWith(t, err, terminalproto.WorktreeRepoBusy)
	if len(newSessionCalls(calls())) != 0 {
		t.Fatal("tmux started")
	}
	if _, err := os.Lstat(wantPath(realHome, "p", "site", testRun)); err == nil {
		t.Fatal("the first worktree was left behind")
	}
	if b := reetBranches(t, repo); len(b) != 0 {
		t.Fatal(b)
	}
}

func TestManagerWithRefusesTheSameFolderTwice(t *testing.T) {
	m, opts, _, _, repo, _ := worktreeManager(t)
	alias := filepath.Join(opts.Home, "alias")
	if err := os.Symlink(repo, alias); err != nil {
		t.Fatal(err)
	}
	in := withCreate(repo, terminalproto.WithDir{Dir: alias, Label: terminalproto.WithReference})
	in.Worktree, in.Project = "", ""
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatal("a folder given twice was accepted", err)
	}
}

func TestManagerWithRefusesALinkNamedDifferentlyFromItsRepository(t *testing.T) {
	m, opts, _, _, repo, _ := worktreeManager(t)
	lib := newRepo(t, opts.Home, "code/lib")
	link := filepath.Join(opts.Home, "lib-link")
	if err := os.Symlink(lib, link); err != nil {
		t.Fatal(err)
	}
	in := withCreate(repo, terminalproto.WithDir{Dir: link, Label: terminalproto.WithChange, Worktree: true})
	if _, err := m.Create(context.Background(), testRequestID(1), testSessionID(1), in); err == nil || !strings.Contains(err.Error(), "linked folder") {
		t.Fatal("a renamed link was accepted", err)
	}
}

func TestLaunchArgvWithOnlyClaudeTakesTheFlag(t *testing.T) {
	look := func(name string) (string, error) { return "/bin/" + name, nil }
	dirs := []terminalproto.WithDir{{Dir: "/home/u/a", Label: terminalproto.WithReference}}
	for tool, flag := range map[string]bool{"claude": true, "codex": false} {
		in := terminalproto.Create{Title: "t", Cols: 80, Rows: 24, Tool: tool, Dir: "/home/u/x", Prompt: "fix the bug", With: terminalproto.EncodeWith(dirs)}
		argv, err := launchArgvWith(in, look, "", []string{"/home/u/a"})
		if err != nil {
			t.Fatal(tool, err)
		}
		if has := strings.Contains(strings.Join(argv, " "), "--add-dir /home/u/a"); has != flag {
			t.Fatalf("%s argv %q", tool, argv)
		}
		last := argv[len(argv)-1]
		if !strings.HasPrefix(last, "fix the bug\n\nBesides") || !strings.HasSuffix(last, "- /home/u/a (reference)") {
			t.Fatalf("%s prompt %q", tool, last)
		}
	}
	// A count that does not match the list is refused, not guessed at.
	in := terminalproto.Create{Title: "t", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/u/x", With: terminalproto.EncodeWith(dirs)}
	if _, err := launchArgvWith(in, look, "", nil); err == nil {
		t.Fatal("mismatched paths accepted")
	}
}
