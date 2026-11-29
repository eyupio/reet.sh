//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
	"golang.org/x/sys/unix"
)

// A pane's log is a copy of everything its terminal prints, written to a file
// under ~/.reet/desks/logs/ by tmux's pipe-pane. It is off until someone turns
// it on for that session, stays on the machine, and stops by itself when the
// session ends or the file reaches paneLogMaxBytes. Nothing about it is kept
// in the registry: whether a log runs is read from tmux and which file it is
// from the folder, so it survives a restart of the agent with the tmux server.

// paneLogMaxBytes is where a log file stops; a variable so a test need not
// write 64 MiB. It is a multiple of 1,024 (see paneLogCommand).
var paneLogMaxBytes int64 = terminalproto.PaneLogMaxBytes

func paneLogDir(home string) string { return filepath.Join(deskRoot(home), "logs") }

// paneLogCommand is what tmux runs with the pane's output on its standard
// input. pipe-pane takes one shell command and nothing else, so this is a
// shell string; it is built here from fixed words and the file's own path
// (which the machine chose), quoted for the shell, and holds nothing a
// controller sent. tmux expands formats and then dates in it first (as in
// status-left), so # and % are doubled. The
// shell opens the file by its path, so it first refuses a path that has
// become a link since newPaneLog made the file. The cap is the kernel's own
// file size limit, so cat writes each read at once and the file stops at
// exactly the cap; head -c would hold output back in its buffer. ulimit -f
// counts 512-byte blocks in a POSIX sh and 1,024-byte blocks in an older bash
// run as sh (macOS), so the shell first measures its own block: a probe file
// beside the log, written under a limit of one block.
func paneLogCommand(path string) string {
	quoted := shellQuoteLiteral(path)
	probe := shellQuoteLiteral(path + ".probe")
	command := "test -f " + quoted + " && test ! -L " + quoted +
		" && umask 077 && rm -f " + probe + " && { (ulimit -f 1 && head -c 1024 /dev/zero > " + probe + ") 2>/dev/null; b=$(($(wc -c < " + probe + "))); rm -f " + probe + "; }" +
		" && test \"$b\" -ge 512 && ulimit -f $((" + strconv.FormatInt(paneLogMaxBytes, 10) + " / b)) && exec cat >> " + quoted
	return strings.NewReplacer("#", "##", "%", "%%").Replace(command)
}

// newPaneLog makes the session's next log file (0600, in 0700 folders). The
// name is the session id and the time, never anything a controller sent. The
// create is exclusive and follows no symlink.
func newPaneLog(home, sessionID string, at time.Time) (*os.File, error) {
	dir := paneLogDir(home)
	if err := privateDeskDirs(home, dir); err != nil {
		return nil, err
	}
	// Two logs of one session started in the same second: the later one takes
	// the next free second.
	for range 60 {
		path := filepath.Join(dir, sessionID+"-"+at.UTC().Format("20060102T150405Z")+".log")
		fd, err := unix.Open(path, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
		if err == nil {
			return os.NewFile(uintptr(fd), path), nil
		}
		if !errors.Is(err, unix.EEXIST) {
			return nil, err
		}
		at = at.Add(time.Second)
	}
	return nil, ErrOperationConflict
}

// lastPaneLog is the session's newest log file and its size, or "" when it
// has none. Only a plain file counts.
func lastPaneLog(home, sessionID string) (string, int64) {
	entries, err := os.ReadDir(paneLogDir(home))
	if err != nil {
		return "", 0
	}
	// ReadDir sorts by name, and the names sort by time.
	for i := len(entries) - 1; i >= 0; i-- {
		name := entries[i].Name()
		if !strings.HasPrefix(name, sessionID+"-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := entries[i].Info()
		if err != nil || !info.Mode().IsRegular() {
			return "", 0
		}
		return filepath.Join(paneLogDir(home), name), info.Size()
	}
	return "", 0
}

// PaneLog turns the log of a running terminal session on or off
// (terminalproto.PaneLogOn, PaneLogOff) or only reads it (PaneLogStatus), and
// reports the state after. A locked machine starts no log and does not say
// where one is; stopping one stays allowed, as ending a session does.
func (m *Manager) PaneLog(ctx context.Context, sessionID, action string) (terminalproto.PaneLogState, error) {
	state := terminalproto.PaneLogState{}
	if !terminalproto.ValidID(sessionID) || action != terminalproto.PaneLogOn && action != terminalproto.PaneLogOff && action != terminalproto.PaneLogStatus {
		return state, terminalproto.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return state, ErrManagerClosed
	}
	if action != terminalproto.PaneLogOff {
		if err := m.open(); err != nil {
			return state, err
		}
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return state, err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return state, err
	}
	s, ok := r.Sessions[sessionID]
	if !ok || s.State != terminalproto.Running || !paneID.MatchString(s.PaneID) {
		return state, ErrSessionMissing
	}
	out, err := m.command(ctx, 0, "display-message", "-p", "-t", s.PaneID, "#{pane_pipe}")
	if err != nil {
		return state, err
	}
	piped := strings.TrimSpace(string(out)) == "1"
	path, size := lastPaneLog(m.home, sessionID)
	// A file at the cap is finished, even while tmux has not yet noticed that
	// its copier left (it does at the pane's next output).
	full := path != "" && size >= paneLogMaxBytes
	running := piped && path != "" && !full
	stop := func() error {
		_, err := m.command(ctx, 0, "pipe-pane", "-t", s.PaneID)
		return err
	}
	switch {
	case action == terminalproto.PaneLogOn && running:
	case action == terminalproto.PaneLogOn && piped && path == "":
		// The pane is piped by something reet did not start: it is left alone.
		return state, ErrOperationConflict
	case action == terminalproto.PaneLogOn:
		if piped {
			if err := stop(); err != nil {
				return state, err
			}
		}
		file, err := newPaneLog(m.home, sessionID, time.Now())
		if err != nil {
			return state, err
		}
		path, size, full = file.Name(), 0, false
		_ = file.Close()
		if _, err := m.command(ctx, 0, "pipe-pane", "-t", s.PaneID, paneLogCommand(path)); err != nil {
			_ = os.Remove(path)
			return state, err
		}
		running = true
	case action == terminalproto.PaneLogOff && piped && path != "":
		if err := stop(); err != nil {
			return state, err
		}
		running = false
	}
	state.On = running
	state.Bytes = size
	state.Full = !running && full
	if !m.isLocked() {
		state.Path = path
	}
	return state, nil
}
