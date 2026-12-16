package agenthealth

import (
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// VM only is said only to a controller that agreed vm-only-v1, and the machine's own report is never changed.
func TestVMOnlyIsReportedWhereItWasAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, want := range map[string]bool{"": false, terminalproto.VMOnlyFeature: true, "vm-only-v2": false} {
		cfg := vmMakeConfig()
		negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
		report := *cfg.vmHostNow
		report.Only = true
		cfg.vmHostNow = &report
		caps := capabilities(cfg)
		if caps.VMHost == nil || caps.VMHost.Only != want {
			t.Fatalf("%q: %+v, want only %v", advertised, caps.VMHost, want)
		}
		if !report.Only {
			t.Fatalf("%q: the machine's own report was changed", advertised)
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(advertised, err)
		}
	}
}
