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
