package terminalhost

import (
	"context"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// RunCommand types one literal command and one Enter into a running shell
// session. It sends the command unchanged with -l, so tmux treats it as a
// string rather than key names. The browser's attachment is untouched.
func (m *Manager) RunCommand(ctx context.Context, id, command string) error {
	if !terminalproto.ValidID(id) || (terminalproto.TerminalCommand{Command: command}).Validate() != nil {
		return terminalproto.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.open(); err != nil {
		return err
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return err
	}
	s, ok := r.Sessions[id]
	if !ok || s.State != terminalproto.Running || !paneID.MatchString(s.PaneID) {
		return ErrSessionMissing
	}
	if _, err := m.command(ctx, 0, "send-keys", "-t", s.PaneID, "-l", "--", command); err != nil {
		return err
	}
	_, err = m.command(ctx, 0, "send-keys", "-t", s.PaneID, "Enter")
	return err
}
