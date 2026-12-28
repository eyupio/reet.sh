//go:build linux || darwin

package terminalhost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/quote"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"golang.org/x/sys/unix"
)

// A pane's log is a copy of everything its terminal prints, written to a file
// under ~/.reet/desks/logs/ by reet's copier, which tmux's pipe-pane starts. It is off until someone turns
// it on for that session, stays on the machine, and stops by itself when the
// session ends or the file reaches paneLogMaxBytes. Nothing about it is kept
// in the registry: whether a log runs is read from tmux and which file it is
// from the folder, so it survives a restart of the agent with the tmux server.

// paneLogMaxBytes is where a log file stops; a variable so a test need not
// write 64 MiB.
var paneLogMaxBytes int64 = terminalproto.PaneLogMaxBytes

// PaneLogCopyCommand is the reet subcommand tmux runs to copy a pane's output
// into its log. It is not in the help: only reet starts it.
const PaneLogCopyCommand = "pane-log-copy"

// paneLogKeep is how long a finished log file is kept. A log can hold secrets
// and 64 MiB, so it goes sooner than a pane's history (deskHistoryKeep).
const paneLogKeep = 30 * 24 * time.Hour

// paneLogStamp is the time in a log file's name.
const paneLogStamp = "20060102T150405Z"

// paneLogBinary is the running reet binary; a variable so a test can fail it.
var paneLogBinary = os.Executable

func paneLogDir(home string) string { return filepath.Join(deskRoot(home), "logs") }

// paneLogCommand is what tmux runs with the pane's output on its standard
// input. pipe-pane takes one shell command and nothing else, so this is a
// shell string, but all the shell does is start reet's own copier
// (CopyPaneLog), which opens the file itself and follows no link. It is built
// here from the running binary's path, fixed words, the cap and the file's own
// path (which the machine chose), quoted for the shell, and holds nothing a
// controller sent. tmux expands formats and then dates in it first (as in
// status-left), so # and % are doubled. Without the binary there is no log:
// no other copier is tried.
func paneLogCommand(path string) (string, error) {
	binary, err := paneLogBinary()
	if err != nil {
		return "", fmt.Errorf("pane log: reet cannot find its own binary: %w", err)
	}
	if info, err := os.Stat(binary); err != nil || !filepath.IsAbs(binary) || !info.Mode().IsRegular() {
		return "", fmt.Errorf("pane log: reet's own binary is not at %s", binary)
	}
	// tmux undoes the doubling of # below except before [, which it keeps for
	// its styles: the shell would then be given a different path.
	if strings.Contains(binary, "#[") || strings.Contains(path, "#[") {
		return "", fmt.Errorf("%w: tmux cannot be given a path that holds #[", ErrUnsafePath)
	}
	command := "exec " + quote.Shell(binary) + " " + PaneLogCopyCommand + " " + strconv.FormatInt(paneLogMaxBytes, 10) + " " + quote.Shell(path)
	return strings.NewReplacer("#", "##", "%", "%%").Replace(command), nil
}

// CopyPaneLog is `reet pane-log-copy <cap> <file>`: it appends in to the log
// file reet already made until the file holds cap bytes or in ends. It opens
// the file itself and keeps the descriptor, so a path swapped for a link, or
// for anything but this user's own private plain file, is refused and nothing
// swapped later is written to. Each read is written at once.
func CopyPaneLog(args []string, in io.Reader) error {
	if len(args) != 2 {
		return errors.New("usage: reet " + PaneLogCopyCommand + " <cap> <file> (started by reet, not by hand)")
	}
	limit, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || limit <= 0 {
		return errors.New("pane log: invalid cap")
	}
	// Non-blocking so a path swapped for a FIFO fails instead of waiting.
	fd, err := unix.Open(args[1], unix.O_WRONLY|unix.O_APPEND|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("pane log: %w", err)
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return fmt.Errorf("pane log: %w", err)
	}
	if uint32(st.Mode)&unix.S_IFMT != unix.S_IFREG || uint32(st.Mode)&0o7777 != 0o600 || int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%w: the log is not this user's private plain file", ErrUnsafePath)
	}
	// Held while this copier lives, so a sweep (sweepPaneLogs) can tell a log
	// that is quiet from one that is finished, whoever started it.
	_ = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
	buf := make([]byte, 32<<10)
	for left := limit - st.Size; left > 0; {
		n, err := in.Read(buf[:min(int64(len(buf)), left)])
		for done := 0; done < n; {
			w, werr := unix.Write(fd, buf[done:n])
			if werr != nil && werr != unix.EINTR {
				return fmt.Errorf("pane log: %w", werr)
			}
			done += max(w, 0)
		}
		left -= int64(n)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("pane log: %w", err)
		}
	}
	return nil
}

// sweepPaneLogs removes this user's finished log files that have not changed
// for paneLogKeep. It runs when a log is turned on, after newPaneLog has
// checked the folders. Only plain files named as newPaneLog names them go; a
// link is neither removed nor followed. A log still being written is kept: a
// running session's files are skipped (its log may have been quiet that
// long), and so is a file a copier still holds its lock on, which covers a
// log another enrollment in the same home is writing.
func sweepPaneLogs(home string, running func(sessionID string) bool, now time.Time) {
	dir := paneLogDir(home)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".log")
		cut := len(name) - len(paneLogStamp) - 1
		if !ok || cut <= 0 || name[cut] != '-' {
			continue
		}
		if _, err := time.Parse(paneLogStamp, name[cut+1:]); err != nil || !terminalproto.ValidID(name[:cut]) || running(name[:cut]) {
			continue
		}
		info, err := entry.Info() // lstat: the entry itself, never a target
		if err != nil || !info.Mode().IsRegular() || ownedByCurrentUser(info) != nil || now.Sub(info.ModTime()) < paneLogKeep {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		if unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) == nil {
			_ = os.Remove(path)
		}
		_ = unix.Close(fd)
	}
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
		path := filepath.Join(dir, sessionID+"-"+at.UTC().Format(paneLogStamp)+".log")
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
		sweepPaneLogs(m.home, func(id string) bool { return r.Sessions[id].State == terminalproto.Running }, time.Now())
		copier, err := paneLogCommand(path)
		if err != nil {
			_ = os.Remove(path)
			return state, err
		}
		if _, err := m.command(ctx, 0, "pipe-pane", "-t", s.PaneID, copier); err != nil {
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
	state.Full = !running && full
	// Where the log is and how much it holds are told only where a status
	// read would be: not on a locked machine or one with terminal access off,
	// which may still stop a log.
	if m.open() == nil {
		state.Path, state.Bytes = path, size
	}
	return state, nil
}
