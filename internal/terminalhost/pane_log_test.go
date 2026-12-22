//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
	"golang.org/x/sys/unix"
)

// typed sends one line to the session's shell.
func typed(t *testing.T, m *Manager, s ManagedSession, line string) {
	t.Helper()
	if _, err := m.command(context.Background(), 0, "send-keys", "-t", s.PaneID, "-l", line); err != nil {
		t.Fatal(err)
	}
	if _, err := m.command(context.Background(), 0, "send-keys", "-t", s.PaneID, "Enter"); err != nil {
		t.Fatal(err)
	}
}

// paneLogSettles asks for the log's state until want holds, and returns it.
func paneLogSettles(t *testing.T, m *Manager, id string, want func(terminalproto.PaneLogState) bool) terminalproto.PaneLogState {
	t.Helper()
	var state terminalproto.PaneLogState
	var err error
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if state, err = m.PaneLog(context.Background(), id, terminalproto.PaneLogStatus); err == nil && want(state) {
			return state
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the log did not settle: %+v %v", state, err)
	return state
}

// A pane's output is copied to a private file only once it is turned on, into
// a home whose name the shell and tmux would both read as syntax.
func TestPaneLogCopiesOutputToAPrivateFileOnlyWhenOn(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	m.home = filepath.Join(m.home, "it's #{pane_id} %d $HOME")
	if err := os.Mkdir(m.home, 0o700); err != nil {
		t.Fatal(err)
	}
	s := createManaged(t, m, 1)
	typed(t, m, s, "echo before-the-log")
	state, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogStatus)
	if err != nil || state != (terminalproto.PaneLogState{}) {
		t.Fatalf("a session nobody logged: %+v %v", state, err)
	}
	if _, err := os.Stat(paneLogDir(m.home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a status read made the log folder", err)
	}

	on, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn)
	if err != nil || !on.On || on.Full || filepath.Dir(on.Path) != paneLogDir(m.home) || !strings.HasPrefix(filepath.Base(on.Path), s.ID+"-") {
		t.Fatalf("turning the log on: %+v %v", on, err)
	}
	if info, err := os.Lstat(on.Path); err != nil || info.Mode() != 0o600 {
		t.Fatalf("the log file is not a private plain file: %v %v", info, err)
	}
	if info, err := os.Lstat(paneLogDir(m.home)); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the log folder is not private: %v %v", info, err)
	}
	typed(t, m, s, "echo in-the-log")
	paneLogSettles(t, m, s.ID, func(got terminalproto.PaneLogState) bool {
		data, _ := os.ReadFile(on.Path)
		return got.On && got.Path == on.Path && got.Bytes > 0 && strings.Contains(string(data), "in-the-log")
	})
	if data, _ := os.ReadFile(on.Path); strings.Contains(string(data), "before-the-log") {
		t.Fatal("output from before the log was turned on is in it")
	}
	if again, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn); err != nil || again.Path != on.Path || !again.On {
		t.Fatalf("turning it on twice started a second log: %+v %v", again, err)
	}

	off, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOff)
	if err != nil || off.On || off.Full || off.Path != on.Path {
		t.Fatalf("turning the log off: %+v %v", off, err)
	}
	typed(t, m, s, "echo after-the-log")
	if _, err := m.History(ctx, s.ID, 50); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if data, _ := os.ReadFile(on.Path); strings.Contains(string(data), "after-the-log") {
		t.Fatal("output from after the log was turned off is in it")
	}
}

// A log stops at its cap and says so; turning it on again starts a new file.
func TestPaneLogStopsAtItsCap(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	paneLogMaxBytes = 1024
	t.Cleanup(func() { paneLogMaxBytes = terminalproto.PaneLogMaxBytes })
	s := createManaged(t, m, 1)
	first, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn)
	if err != nil || !first.On {
		t.Fatal(first, err)
	}
	typed(t, m, s, "echo "+strings.Repeat("x", 3000))
	full := paneLogSettles(t, m, s.ID, func(got terminalproto.PaneLogState) bool { return got.Full })
	if full.On || full.Bytes != 1024 || full.Path != first.Path {
		t.Fatalf("a full log: %+v", full)
	}
	second, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn)
	if err != nil || !second.On || second.Full || second.Path == first.Path || second.Bytes != 0 {
		t.Fatalf("a new log after a full one: %+v %v", second, err)
	}
	if info, err := os.Stat(first.Path); err != nil || info.Size() != 1024 {
		t.Fatal("the full log was changed", info, err)
	}
}

// A locked machine starts no log and does not say where one is, but stops one.
func TestALockedMachineOnlyStopsAPaneLog(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	s := createManaged(t, m, 1)
	locked := true
	m.locked = func() bool { return locked }
	for _, action := range []string{terminalproto.PaneLogOn, terminalproto.PaneLogStatus} {
		if _, err := m.PaneLog(ctx, s.ID, action); !errors.Is(err, ErrLocked) {
			t.Fatalf("%s while locked: %v", action, err)
		}
	}
	if _, err := os.Stat(paneLogDir(m.home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a refused log left a folder", err)
	}
	locked = false
	if on, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn); err != nil || !on.On {
		t.Fatal(on, err)
	}
	locked = true
	off, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOff)
	if err != nil || off.On || off.Path != "" {
		t.Fatalf("stopping a log while locked: %+v %v", off, err)
	}
	locked = false
	paneLogSettles(t, m, s.ID, func(got terminalproto.PaneLogState) bool { return !got.On && got.Path != "" })
}

// The log folder is never reached through a link, and a session that is not
// running has no log.
func TestPaneLogFollowsNoLinkAndNeedsARunningSession(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	s := createManaged(t, m, 1)
	elsewhere := shortTempDir(t)
	if err := os.MkdirAll(deskRoot(m.home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, paneLogDir(m.home)); err != nil {
		t.Fatal(err)
	}
	if state, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn); !errors.Is(err, ErrUnsafePath) || state.On {
		t.Fatalf("a log folder that is a link: %+v %v", state, err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatal("a log was written through the link", entries)
	}
	if state := paneLogSettles(t, m, s.ID, func(terminalproto.PaneLogState) bool { return true }); state.On {
		t.Fatal("the refused log runs", state)
	}
	if _, err := m.PaneLog(ctx, testSessionID(9), terminalproto.PaneLogOn); !errors.Is(err, ErrSessionMissing) {
		t.Fatal("a session that does not exist:", err)
	}
	if _, err := m.PaneLog(ctx, s.ID, "tail"); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal("an unknown action:", err)
	}
}

// tmux starts the running binary as a pane log's copier. Under go test that
// binary is this one, so it answers as reet's hidden subcommand does.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == PaneLogCopyCommand {
		if err := CopyPaneLog(os.Args[2:], os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	// Run in a VM, the suite would otherwise read the VM's real sign-ins; a test points these where it needs them.
	LeaveGuestPathsForTest()
	if len(os.Args) > 1 && os.Args[1] == SessionEnvCommand {
		// The child a test starts cannot be handed the test's variables, so it is told the file by name.
		if file := os.Getenv("REET_TEST_SIGNINS"); file != "" {
			handedSignInsFile = file
		}
		if port := os.Getenv("REET_TEST_VMPORT"); port != "" {
			vmGuestPort = port
		}
		fmt.Fprintln(os.Stderr, RunWithHandedEnv(os.Args[2:]))
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// The command tmux is given starts the running binary, from a path and into a
// file whose names the shell and tmux would both read as syntax, and the
// copier stops at the cap, counting what the file already holds.
func TestPaneLogCommandStartsTheBinaryItRunsAs(t *testing.T) {
	paneLogMaxBytes = 2048
	t.Cleanup(func() { paneLogMaxBytes, paneLogBinary = terminalproto.PaneLogMaxBytes, os.Executable })
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(shortTempDir(t), "it's \"#{x}\" %d $HOME")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "reet copy")
	if err := os.Link(self, binary); err != nil {
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(binary, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	paneLogBinary = func() (string, error) { return binary, nil }
	path := filepath.Join(dir, "a.log")
	if err := os.WriteFile(path, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	command, err := paneLogCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	// tmux undoes the doubling of # and % before the shell sees the command.
	cmd := exec.Command("sh", "-c", strings.NewReplacer("##", "#", "%%", "%").Replace(command))
	cmd.Stdin = strings.NewReader(strings.Repeat("x", 9000))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the copier failed: %v %s", err, out)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 2048 || !strings.HasPrefix(string(data), "keptxxx") {
		t.Fatalf("the log is %d bytes, not the cap of 2048 after what it held (%v)", len(data), err)
	}
}

// The copier writes only to this user's own private plain file, opened by
// itself: a link, a file others can read, a folder and a missing file (it
// never makes one) are refused, and nothing is written through any of them.
func TestPaneLogCopierRefusesAnythingButThePrivateFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(dir, "shared.log")
	if err := os.WriteFile(shared, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Chmod, not the create mode: a umask of 077 would otherwise leave it 0600, which the copier rightly accepts.
	if err := os.Chmod(shared, 0o644); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo.log")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.log")
	for _, path := range []string{link, shared, fifo, dir, missing} {
		if err := CopyPaneLog([]string{"1024", path}, strings.NewReader("secret")); err == nil {
			t.Fatalf("%s was written to", path)
		}
	}
	for _, path := range []string{target, shared} {
		if info, err := os.Stat(path); err != nil || info.Size() != 0 {
			t.Fatalf("%s was changed: %v %v", path, info, err)
		}
	}
	if _, err := os.Lstat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the copier made a file", err)
	}
	for _, args := range [][]string{nil, {"0", target}, {"many", target}, {"1024", target, "more"}} {
		if err := CopyPaneLog(args, strings.NewReader("x")); err == nil {
			t.Fatalf("%q was accepted", args)
		}
	}
	if err := CopyPaneLog([]string{"4", target}, strings.NewReader("abcdefgh")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "abcd" {
		t.Fatalf("the private file holds %q, not the first 4 bytes", data)
	}
}

// Without its own binary reet starts no log: nothing else copies in its
// place, the pane is not piped and no file is left.
func TestPaneLogIsRefusedWithoutTheRunningBinary(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	s := createManaged(t, m, 1)
	t.Cleanup(func() { paneLogBinary = os.Executable })
	for name, binary := range map[string]func() (string, error){
		"unknown": func() (string, error) { return "", errors.New("no path") },
		"gone":    func() (string, error) { return filepath.Join(m.home, "reet"), nil },
	} {
		paneLogBinary = binary
		if state, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn); err == nil || state.On {
			t.Fatalf("%s: a log started: %+v", name, state)
		}
		if entries, _ := os.ReadDir(paneLogDir(m.home)); len(entries) != 0 {
			t.Fatalf("%s: the refused log left a file: %v", name, entries)
		}
	}
	paneLogBinary = os.Executable
	if state, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogStatus); err != nil || state.On {
		t.Fatalf("the refused log runs: %+v %v", state, err)
	}
}

// Turning a log on removes finished log files a month old, and only those:
// not a recent one, not a running session's, not a link or what it points at,
// and nothing reet did not name.
func TestTurningALogOnRemovesOnlyOldFinishedLogs(t *testing.T) {
	m, _ := managerFixture(t)
	ctx := context.Background()
	s := createManaged(t, m, 1)
	first, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn)
	if err != nil || !first.On {
		t.Fatal(first, err)
	}
	if _, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOff); err != nil {
		t.Fatal(err)
	}
	dir := paneLogDir(m.home)
	old := time.Now().Add(-paneLogKeep - time.Hour)
	aged := func(name string, at time.Time) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); err != nil {
			if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	gone := aged(testSessionID(7)+"-20260101T000000Z.log", old)
	keep := []string{
		aged(testSessionID(7)+"-20260102T000000Z.log", time.Now().Add(-paneLogKeep+time.Hour)), // not old enough
		aged(filepath.Base(first.Path), old),                                                   // a running session's
		aged("notes.txt", old),
		aged(testSessionID(7)+"-20260101T000000Z.log.probe", old),
		aged(testSessionID(7)+"-yesterday.log", old),
		aged("short-20260101T000000Z.log", old), // not a session id
	}
	elsewhere := filepath.Join(shortTempDir(t), "target")
	if err := os.WriteFile(elsewhere, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(elsewhere, old, old); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, testSessionID(8)+"-20260101T000000Z.log")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, testSessionID(9)+"-20260101T000000Z.log")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(folder, old, old); err != nil {
		t.Fatal(err)
	}

	if state, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogStatus); err != nil || state.On {
		t.Fatal(state, err)
	}
	if _, err := os.Lstat(gone); err != nil {
		t.Fatal("a status read removed a log", err)
	}
	second, err := m.PaneLog(ctx, s.ID, terminalproto.PaneLogOn)
	if err != nil || !second.On || second.Path == first.Path {
		t.Fatal(second, err)
	}
	if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the old finished log was kept", err)
	}
	for _, path := range append(keep, link, elsewhere, folder, second.Path) {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("%s was removed: %v", path, err)
		}
	}
}

// tmux keeps "##[" as it is, so a path holding "#[" would reach the shell
// changed: such a log is refused, not started on a file nothing writes to.
func TestPaneLogCommandRefusesAPathTmuxWouldChange(t *testing.T) {
	if _, err := paneLogCommand(filepath.Join(t.TempDir(), "a#[b]c.log")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("a path holding #[: %v", err)
	}
	if _, err := paneLogCommand(filepath.Join(t.TempDir(), "a#b[c].log")); err != nil {
		t.Fatalf("a path holding # and [ apart: %v", err)
	}
}

// A log some copier still holds is not swept however old it looks: that is
// how a quiet log of another enrollment in the same home is told from a
// finished one.
func TestTheSweepKeepsALogACopierStillHolds(t *testing.T) {
	home := t.TempDir()
	dir := paneLogDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * paneLogKeep)
	held := filepath.Join(dir, testSessionID(1)+"-"+old.UTC().Format(paneLogStamp)+".log")
	done := filepath.Join(dir, testSessionID(2)+"-"+old.UTC().Format(paneLogStamp)+".log")
	for _, path := range []string{held, done} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	in, out := io.Pipe()
	copied := make(chan error, 1)
	go func() { copied <- CopyPaneLog([]string{"1024", held}, in) }()
	// The copier takes its lock before its first read; one byte through says it has.
	if _, err := out.Write([]byte("y")); err != nil {
		t.Fatal(err)
	}
	// Wait for that byte to be in the file, then make the file look old again.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if info, err := os.Stat(held); err == nil && info.Size() == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the copier wrote nothing")
		}
	}
	if err := os.Chtimes(held, old, old); err != nil {
		t.Fatal(err)
	}
	sweepPaneLogs(home, func(string) bool { return false }, time.Now())
	if _, err := os.Stat(held); err != nil {
		t.Fatal("a log a copier still holds was removed:", err)
	}
	if _, err := os.Stat(done); err == nil {
		t.Fatal("a finished old log was kept")
	}
	_ = out.Close()
	if err := <-copied; err != nil {
		t.Fatal(err)
	}
	sweepPaneLogs(home, func(string) bool { return false }, time.Now())
	if _, err := os.Stat(held); err == nil {
		t.Fatal("the log was kept after its copier left")
	}
}
