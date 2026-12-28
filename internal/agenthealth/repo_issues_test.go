package agenthealth

import (
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Issues are offered where repositories are listed: gh on the machine,
// terminal access on, and a controller that asks for them.
func TestRepoIssuesCapability(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for name, tc := range map[string]struct {
		edit func(*AgentConfig)
		want bool
	}{
		"everything":     {func(*AgentConfig) {}, true},
		"not negotiated": {func(c *AgentConfig) { c.repoIssues = false }, false},
		"gh not found":   {func(c *AgentConfig) { c.GHAvailable = func() bool { return false } }, false},
		"terminal access off": {func(c *AgentConfig) {
			c.TerminalEnabled, c.TerminalReadiness = false, terminalproto.DisabledLocally
		}, false},
	} {
		cfg := repoListConfig(t)
		cfg.repoIssues = true
		tc.edit(&cfg)
		caps := capabilities(cfg)
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil || caps.RepoIssues != tc.want {
			t.Errorf("%s: %v, err %v", name, caps.RepoIssues, err)
		}
	}
	cfg := AgentConfig{}
	if negotiateFeatures(&cfg, terminalproto.RepoIssuesFeature); !cfg.repoIssues || cfg.repoList {
		t.Fatal("the feature was not taken from the controller's list")
	}
}
