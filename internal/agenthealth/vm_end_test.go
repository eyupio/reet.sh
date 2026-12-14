package agenthealth

import (
	"context"
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func vmEndConfig() AgentConfig {
	cfg := vmMakeConfig()
	cfg.vmEnd = true
	return cfg
}

func vmEndAsk(keep bool) terminalproto.Message {
	return terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-00000001", Generation: 1, Body: &terminalproto.VMEnd{Name: "vm-a", Keep: keep}}
}

func TestVMEndFollowsTheControllerAdvertisement(t *testing.T) {
	for advertised, want := range map[string]bool{
		"":                               false,
		terminalproto.VMMakeFeature:      false,
		terminalproto.VMEndFeature:       true,
		"vm-make-v1, " + "vm-end-v1":     true,
		"vm-end-v2":                      false,
		"launch-v1,vm-end-v1,vm-host-v1": true,
	} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if cfg.vmEnd != want || terminalproto.SupportsVMEnd(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: vmEnd %v, features %q", advertised, cfg.vmEnd, terminalFeatures(cfg))
		}
	}
}

// Turning VMs off stops new ones, not the ending of old ones: a machine
// that has the VM code ends a VM whenever terminal access is on.
func TestVMEndCapabilityNeedsTerminalAccessNotVMsOn(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for _, tc := range []struct {
		name string
		edit func(*AgentConfig)
		want bool
	}{
		{"everything", func(*AgentConfig) {}, true},
		{"not negotiated", func(c *AgentConfig) { c.vmEnd = false }, false},
		{"VMs off", func(c *AgentConfig) { c.vmHostNow = nil }, true},
		{"the report not negotiated", func(c *AgentConfig) { c.vmHost = false }, true},
		{"a machine with no VM code", func(c *AgentConfig) { c.VMHost = nil }, false},
		{"no terminal control", func(c *AgentConfig) { c.TerminalSession = nil }, false},
		{"terminal access off", func(c *AgentConfig) {
			c.TerminalEnabled, c.TerminalReadiness = false, terminalproto.DisabledLocally
		}, false},
	} {
		cfg := vmEndConfig()
		tc.edit(&cfg)
		caps := capabilities(cfg)
		if caps.VMEnd != tc.want {
			t.Fatal(tc.name, caps.VMEnd)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.name, err)
		}
	}
}

func TestAVMEndWithTerminalAccessOffIsDenied(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for _, tc := range []struct {
		name      string
		edit      func(*AgentConfig)
		forwarded bool
	}{
		{"everything on", func(*AgentConfig) {}, true},
		{"VMs turned off since", func(c *AgentConfig) { c.VMHost = func() *terminalproto.VMHost { return nil } }, true},
		{"terminal access off", func(c *AgentConfig) { c.TerminalAllowed = func() bool { return false } }, false},
	} {
		cfg, ask := vmEndConfig(), vmEndAsk(false)
		tc.edit(&cfg)
		var forwarded int
		var sent []terminalproto.Message
		gate := gateMachineRequests(cfg, func(context.Context, terminalproto.Message) error { forwarded++; return nil },
			func(_ context.Context, m terminalproto.Message) error { sent = append(sent, m); return nil })
		if err := gate(t.Context(), ask); err != nil {
			t.Fatal(tc.name, err)
		}
		if tc.forwarded {
			if forwarded != 1 || len(sent) != 0 {
				t.Fatal(tc.name, forwarded, sent)
			}
			continue
		}
		if forwarded != 0 || len(sent) != 1 || sent[0].RequestID != ask.RequestID ||
			sent[0].Body != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatal(tc.name, forwarded, sent)
		}
	}
}

func TestVMEndUnavailableIsBusy(t *testing.T) {
	ask := vmEndAsk(false)
	m, ok := unavailable(ask, terminalproto.VMEndFeature)
	if !ok || m.Body != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}) || m.RequestID != ask.RequestID {
		t.Fatal(ok, m)
	}
	if _, err := terminalproto.Encode(m); err != nil {
		t.Fatal(err)
	}
	if _, ok := unavailable(ask, terminalproto.VMMakeFeature); ok {
		t.Fatal("answered a request that was not negotiated")
	}
}

// A lock keeps what is on the machine: a VM is shut down, which stops what
// runs in it, and none is destroyed.
func TestALockedMachineShutsAVMDownAndDestroysNone(t *testing.T) {
	for keep, served := range map[bool]bool{true: true, false: false} {
		gate, forwarded, sent := lockGate(t, true, true)
		if err := gate(t.Context(), vmEndAsk(keep)); err != nil {
			t.Fatal(keep, err)
		}
		if (len(*forwarded) == 1) != served || (len(*sent) == 1) == served {
			t.Errorf("ending a VM (keep %v) while locked: served %v, refused %v", keep, *forwarded, *sent)
		}
	}
}
