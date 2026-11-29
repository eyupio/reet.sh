package agenthealth

import (
	"context"
	"net/http"
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A machine claims pane-log-v1 only to a controller that advertised it, and
// reports the capability only with it and terminal control: an older
// controller's strict decoder never sees the field. It is still reported with
// terminal access off or the machine locked, so a running log can be stopped.
func TestPaneLogFollowsTheControllerAdvertisementAndTerminalControl(t *testing.T) {
	for advertised, want := range map[string]bool{"": false, terminalproto.DeskShellFeature: false, terminalproto.PaneLogFeature: true, "pane-log-v2": false} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if cfg.paneLog != want || terminalproto.SupportsPaneLog(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: paneLog %v, features %q", advertised, cfg.paneLog, terminalFeatures(cfg))
		}
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	factory := func(context.Context, *http.Client, http.Header, int64, Sender) (func(context.Context, terminalproto.Message) error, func()) {
		return nil, func() {}
	}
	for _, tc := range []struct {
		name string
		edit func(*AgentConfig)
		want bool
	}{
		{"everything", func(*AgentConfig) {}, true},
		{"not negotiated", func(c *AgentConfig) { c.paneLog = false }, false},
		{"no terminal control", func(c *AgentConfig) { c.TerminalSession = nil }, false},
		{"terminal access off", func(c *AgentConfig) { c.TerminalEnabled = false }, true},
		{"locked", func(c *AgentConfig) { c.locked = true }, true},
	} {
		cfg := AgentConfig{TerminalSession: factory, TerminalEnabled: true, TerminalReadiness: terminalproto.Ready, paneLog: true}
		tc.edit(&cfg)
		caps := capabilities(cfg)
		if caps.PaneLog != tc.want {
			t.Fatal(tc.name, caps.PaneLog)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.name, err)
		}
	}
}
