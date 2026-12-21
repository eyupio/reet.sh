package agenthealth

import (
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Copy is said only to a controller that agreed vm-copy-v1, and the machine's own report is never changed.
func TestCopyIsReportedWhereItWasAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, want := range map[string]bool{"": false, terminalproto.VMCopyFeature: true, "vm-copy-v2": false} {
		cfg := vmMakeConfig()
		negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
		report := *cfg.vmHostNow
		report.Copy = true
		cfg.vmHostNow = &report
		caps := capabilities(cfg)
		if caps.VMHost == nil || caps.VMHost.Copy != want {
			t.Fatalf("%q: %+v, want copy %v", advertised, caps.VMHost, want)
		}
		if !report.Copy {
			t.Fatalf("%q: the machine's own report was changed", advertised)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(advertised, err)
		}
	}
}

// Copy and VM only are agreed apart: a controller that agreed one keeps it while the other is taken out.
func TestCopyAndVMOnlyAreAgreedApart(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, want := range map[string][2]bool{
		terminalproto.VMCopyFeature: {true, false},
		terminalproto.VMOnlyFeature: {false, true},
	} {
		cfg := vmMakeConfig()
		negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
		report := *cfg.vmHostNow
		report.Copy, report.Only = true, true
		cfg.vmHostNow = &report
		caps := capabilities(cfg)
		if caps.VMHost == nil || caps.VMHost.Copy != want[0] || caps.VMHost.Only != want[1] {
			t.Fatalf("%q: %+v, want copy and only %v", advertised, caps.VMHost, want)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(advertised, err)
		}
	}
}

// Merging a VM's work is offered only to a controller that agreed project-work-v1, by a machine whose terminal control
// can do it, while terminal access is on.
func TestProjectWorkIsReportedWhereItWasAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for _, tc := range []struct {
		name       string
		advertised string
		edit       func(*AgentConfig)
		want       bool
	}{
		{"agreed and wired", terminalproto.ProjectWorkFeature, func(*AgentConfig) {}, true},
		{"not agreed", "vm-copy-v1", func(*AgentConfig) {}, false},
		{"another version", "project-work-v2", func(*AgentConfig) {}, false},
		{"not wired", terminalproto.ProjectWorkFeature, func(c *AgentConfig) { c.ProjectWork = false }, false},
		{"no terminal control", terminalproto.ProjectWorkFeature, func(c *AgentConfig) { c.TerminalSession = nil }, false},
		{"terminal access off", terminalproto.ProjectWorkFeature, func(c *AgentConfig) {
			c.TerminalEnabled, c.TerminalReadiness = false, terminalproto.DisabledLocally
		}, false},
	} {
		cfg := vmMakeConfig()
		cfg.ProjectWork = true
		tc.edit(&cfg)
		negotiateFeatures(&cfg, tc.advertised)
		caps := capabilities(cfg)
		if caps.ProjectWork != tc.want {
			t.Fatal(tc.name, caps.ProjectWork)
		}
		// The dispatcher serves it wherever it was agreed and wired, so a refusal can still be answered.
		if served := terminalproto.SupportsProjectWork(terminalFeatures(cfg)); served != (tc.advertised == terminalproto.ProjectWorkFeature && cfg.ProjectWork) {
			t.Fatal(tc.name, terminalFeatures(cfg))
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.name, err)
		}
	}
}

// The template's agents, and making it again, are said only to a controller that agreed vm-agents-v1.
func TestTemplateAgentsAreReportedWhereTheyWereAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, want := range map[string]bool{"": false, terminalproto.VMAgentsFeature: true, "vm-agents-v2": false} {
		cfg := vmMakeConfig()
		negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
		report := *cfg.vmHostNow
		report.Agents, report.Lacks, report.Rebuilding, report.RebuildFailed = []string{"claude"}, []string{"codex"}, true, "It could not."
		cfg.vmHostNow = &report
		caps := capabilities(cfg)
		if caps.VMHost == nil || caps.VMHost.HasAgents() != want || caps.VMTemplate != want {
			t.Fatalf("%q: %+v template %v, want %v", advertised, caps.VMHost, caps.VMTemplate, want)
		}
		if !report.HasAgents() {
			t.Fatalf("%q: the machine's own report was changed", advertised)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(advertised, err)
		}
	}
}
