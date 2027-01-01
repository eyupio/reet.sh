package agenthealth

import (
	"context"
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Offered to a controller that agreed it, with or without VMs.
func TestProjectVarsAreOfferedWhereTheyWereAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, agreed := range map[string]bool{"": false, terminalproto.ProjectVarsFeature: true, "project-vars-v2": false} {
		for _, vms := range []bool{true, false} {
			cfg := vmMakeConfig()
			negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
			if !vms {
				cfg.vmHostNow = nil
			}
			caps := capabilities(cfg)
			if caps.ProjectVars != agreed {
				t.Fatalf("%q, VMs on %v: %v", advertised, vms, caps.ProjectVars)
			}
			if caps.ProjectVarsStart {
				t.Fatalf("%q: starts offered without their feature", advertised)
			}
			if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
				t.Fatal(advertised, err)
			}
			if err := caps.Validate(); err != nil {
				t.Fatal(advertised, err)
			}
			full, ok := unavailable(terminalproto.Message{Body: &terminalproto.ProjectVars{}}, terminalFeatures(cfg))
			if ok != agreed || ok && full.Body != (terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy}) {
				t.Fatalf("%q: a full queue answered %v %+v", advertised, ok, full.Body)
			}
		}
	}
}

// Giving a start its variables is agreed apart from keeping them, and follows terminal access as that does.
func TestStartsWithProjectVarsAreOfferedWhereTheyWereAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	cfg := vmMakeConfig()
	negotiateFeatures(&cfg, terminalproto.ProjectVarsFeature+","+terminalproto.ProjectVarsStartFeature)
	caps := capabilities(cfg)
	if !caps.ProjectVars || !caps.ProjectVarsStart {
		t.Fatalf("%+v", caps)
	}
	if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
		t.Fatal(err)
	}
	cfg.TerminalEnabled = false
	if caps := capabilities(cfg); caps.ProjectVarsStart {
		t.Fatal("offered with terminal access off")
	}
}

// Giving a VM its variables is agreed apart from giving them to sessions. It is offered with VMs off too: a machine with
// them off is not one whose reet is too old.
func TestVMsWithProjectVarsAreOfferedWhereTheyWereAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	const starts = terminalproto.ProjectVarsFeature + "," + terminalproto.ProjectVarsStartFeature
	for advertised, agreed := range map[string]bool{starts: false, starts + "," + terminalproto.ProjectVarsVMFeature: true} {
		cfg := vmMakeConfig()
		negotiateFeatures(&cfg, advertised)
		cfg.vmHostNow = nil
		caps := capabilities(cfg)
		if caps.ProjectVarsVM != agreed {
			t.Errorf("%q: %v", advertised, caps.ProjectVarsVM)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Error(advertised, err)
		}
		cfg.TerminalEnabled = false
		if capabilities(cfg).ProjectVarsVM {
			t.Error("offered with terminal access off")
		}
	}
}

// Terminal access turned off since the connection began refuses the change.
func TestProjectVarsAreDeniedWithTerminalAccessOff(t *testing.T) {
	cfg := vmMakeConfig()
	negotiateFeatures(&cfg, terminalproto.ProjectVarsFeature)
	cfg.TerminalAllowed = func() bool { return false }
	var sent []terminalproto.Message
	gate := gateMachineRequests(cfg, func(context.Context, terminalproto.Message) error { t.Fatal("passed on"); return nil },
		func(_ context.Context, m terminalproto.Message) error { sent = append(sent, m); return nil })
	if err := gate(t.Context(), terminalproto.Message{Body: &terminalproto.ProjectVars{}}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].Body != (terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}) {
		t.Fatalf("%+v", sent)
	}
}
