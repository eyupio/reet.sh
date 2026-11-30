//go:build linux || darwin

package terminalhost

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// One look at tmux that outruns its time says tmux was slow, not that it is
// gone. The loop looks again on the next tick, and the manager stays open for
// the terminals it serves; closing it would leave them all unavailable until the
// agent reconnected, while the machine kept reporting itself healthy.
func TestARunThatMeetsASlowTmuxStaysOpen(t *testing.T) {
	m, _ := managerFixture(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "stalled")
	// The first look at the sessions stalls past the probe's time; every other call goes to the real tmux.
	script := "#!/bin/sh\ncase \"$*\" in *list-sessions*) if [ ! -e " + marker + " ]; then : > " + marker + "; exec sleep 5; fi;; esac\nexec " + m.tmux.Path + " \"$@\"\n"
	wrapper := filepath.Join(dir, "tmux-slow")
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m.tmux.Path = wrapper
	m.probeTimeout = 200 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- m.Run(ctx) }()
	// The stalled look, then at least one that answers.
	time.Sleep(1500 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("Run gave up on a slow tmux and returned %v", err)
	default:
	}
	if _, err := m.List(ctx); err != nil {
		t.Fatalf("the manager is unavailable after one slow look: %v", err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("observer did not stop")
	}
}
