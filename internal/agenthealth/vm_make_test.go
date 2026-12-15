package agenthealth

import (
	"context"
	"net/http"
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmMakeConfig is a machine with terminal access and VMs on, whose controller
// knows both VM features.
func vmMakeConfig() AgentConfig {
	factory := func(context.Context, *http.Client, http.Header, int64, Sender) (func(context.Context, terminalproto.Message) error, func()) {
		return nil, func() {}
	}
	cfg := AgentConfig{
		TerminalSession: factory, TerminalEnabled: true, TerminalReadiness: terminalproto.Ready,
		TerminalAllowed: func() bool { return true },
		VMHost:          func() *terminalproto.VMHost { return vmReport() },
		vmHost:          true, vmMake: true,
	}
	cfg.vmHostNow = readVMHost(cfg)
	return cfg
}

func TestVMMakeFollowsTheControllerAdvertisement(t *testing.T) {
	for advertised, want := range map[string]bool{
		"":                                false,
		terminalproto.VMHostFeature:       false,
		terminalproto.VMMakeFeature:       true,
		"vm-host-v1, " + "vm-make-v1":     true,
		"vm-make-v2":                      false,
		terminalproto.RepoCloneFeature:    false,
		"launch-v1,vm-make-v1,vm-host-v1": true,
	} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if cfg.vmMake != want || terminalproto.SupportsVMMake(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: vmMake %v, features %q", advertised, cfg.vmMake, terminalFeatures(cfg))
		}
	}
}

// A machine offers to make VMs only while it reports hosting them, with
// terminal access on, to a controller that knows the request.
func TestVMMakeCapabilityFollowsTheMachinesVMs(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for _, tc := range []struct {
		name string
		edit func(*AgentConfig)
		want bool
	}{
		{"everything", func(*AgentConfig) {}, true},
		{"not negotiated", func(c *AgentConfig) { c.vmMake = false }, false},
		{"VMs off", func(c *AgentConfig) { c.vmHostNow = nil }, false},
		{"the report not negotiated", func(c *AgentConfig) { c.vmHost = false }, false},
		{"no terminal control", func(c *AgentConfig) { c.TerminalSession = nil }, false},
		{"terminal access off", func(c *AgentConfig) {
			c.TerminalEnabled, c.TerminalReadiness = false, terminalproto.DisabledLocally
		}, false},
		// What is missing is the controller's to read: the machine says it again when asked.
		{"something missing", func(c *AgentConfig) { c.vmHostNow = vmReport("passt is not installed.") }, true},
	} {
		cfg := vmMakeConfig()
		tc.edit(&cfg)
		caps := capabilities(cfg)
		if caps.VMMake != tc.want {
			t.Fatal(tc.name, caps.VMMake)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.name, err)
		}
	}
}

// VMs are read again for each request: turned off since the connection
// began, a request is denied here and reaches nothing.
func TestAVMMakeFollowsTheMachinesVMsAsTheyAreNow(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	ask := terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-00000001", Generation: 1, Body: &terminalproto.VMMake{Name: "vm-a"}}
	for _, tc := range []struct {
		name      string
		edit      func(*AgentConfig)
		forwarded bool
	}{
		{"everything on", func(*AgentConfig) {}, true},
		{"VMs turned off since", func(c *AgentConfig) { c.VMHost = func() *terminalproto.VMHost { return nil } }, false},
		{"VMs turned on since", func(c *AgentConfig) { c.vmHostNow = nil }, true},
		{"terminal access off", func(c *AgentConfig) { c.TerminalAllowed = func() bool { return false } }, false},
		{"not negotiated", func(c *AgentConfig) { c.vmMake = false }, true},
	} {
		cfg := vmMakeConfig()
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
			sent[0].Body != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatal(tc.name, forwarded, sent)
		}
	}
}

func TestVMMakeUnavailableIsBusy(t *testing.T) {
	ask := terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-00000001", Generation: 1, Body: &terminalproto.VMMake{Name: "vm-a"}}
	m, ok := unavailable(ask, terminalproto.VMMakeFeature)
	if !ok || m.Body != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}) || m.RequestID != ask.RequestID {
		t.Fatal(ok, m)
	}
	if _, err := terminalproto.Encode(m); err != nil {
		t.Fatal(err)
	}
	if _, ok := unavailable(ask, terminalproto.VMHostFeature); ok {
		t.Fatal("answered a request that was not negotiated")
	}
}
