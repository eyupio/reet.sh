//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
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

// The cap holds whichever block the shell's ulimit -f counts: a POSIX sh
// counts 512 bytes, bash run as itself 1,024 (as an older bash run as sh does).
func TestPaneLogCommandCapsUnderEitherBlockSize(t *testing.T) {
	paneLogMaxBytes = 2048
	t.Cleanup(func() { paneLogMaxBytes = terminalproto.PaneLogMaxBytes })
	for _, shell := range []string{"sh", "bash"} {
		bin, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		path := filepath.Join(t.TempDir(), "it's #{x} %d.log")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		// tmux undoes the doubling of # and % before the shell sees the command.
		command := strings.NewReplacer("##", "#", "%%", "%").Replace(paneLogCommand(path))
		cmd := exec.Command(bin, "-c", command)
		cmd.Stdin = strings.NewReader(strings.Repeat("x", 9000))
		_ = cmd.Run()
		if info, err := os.Stat(path); err != nil || info.Size() != 2048 {
			t.Fatalf("%s: the log is %v bytes, not the cap of 2048 (%v)", shell, info.Size(), err)
		}
		if _, err := os.Stat(path + ".probe"); err == nil {
			t.Fatalf("%s: the probe file was left behind", shell)
		}
	}
}
