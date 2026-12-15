package agenthealth

import (
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestVMAgainFollowsTheControllerAdvertisement(t *testing.T) {
	for advertised, want := range map[string]bool{
		"":                                 false,
		terminalproto.VMMakeFeature:        false,
		terminalproto.VMAgainFeature:       true,
		"vm-end-v1, " + "vm-again-v1":      true,
		"vm-again-v2":                      false,
		"launch-v1,vm-again-v1,vm-host-v1": true,
	} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if cfg.vmAgain != want || terminalproto.SupportsVMAgain(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: vmAgain %v, features %q", advertised, cfg.vmAgain, terminalFeatures(cfg))
		}
	}
}

// A machine starts a kept VM for its controller where it would make one:
// while it reports hosting VMs, with terminal access on.
func TestVMAgainCapabilityFollowsTheMachinesVMs(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for _, tc := range []struct {
		name string
		edit func(*AgentConfig)
		want bool
	}{
		{"everything", func(*AgentConfig) {}, true},
		{"not negotiated", func(c *AgentConfig) { c.vmAgain = false }, false},
		{"VMs off", func(c *AgentConfig) { c.vmHostNow = nil }, false},
		{"terminal access off", func(c *AgentConfig) {
			c.TerminalEnabled, c.TerminalReadiness = false, terminalproto.DisabledLocally
		}, false},
	} {
		cfg := vmMakeConfig()
		cfg.vmAgain = true
		tc.edit(&cfg)
		caps := capabilities(cfg)
		if caps.VMAgain != tc.want {
			t.Errorf("%s: VMAgain %v, want %v", tc.name, caps.VMAgain, tc.want)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.name, err)
		}
	}
}
