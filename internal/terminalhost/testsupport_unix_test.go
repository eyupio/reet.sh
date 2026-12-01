//go:build linux || darwin

package terminalhost

import (
	"context"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// ReadAttention is readAttentionWithEnv with no environment and no folder.
func ReadAttention(ctx context.Context, tmux, session string, socket ...string) (activityAt, bellAt int64, err error) {
	return readAttentionWithEnv(ctx, tmux, session, nil, "", socket...)
}

// readShellHistory is readShellHistoryWithPane for a machine's shared files.
func readShellHistory(ctx context.Context, home string) terminalproto.CommandHistorySnapshot {
	return readShellHistoryWithPane(ctx, home, nil)
}

// pendingDeskForgets is how many second removals are still waiting.
func (m *Manager) pendingDeskForgets() int {
	m.deskMu.Lock()
	defer m.deskMu.Unlock()
	return len(m.deskForget)
}
