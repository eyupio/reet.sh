package agenthealth

import (
	"runtime"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Changing the limits, and how many VMs run, are for only a controller that agreed it, and only while VMs are on.
func TestVMLimitsAreOfferedWhereTheyWereAgreed(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("terminal control is Linux and macOS only")
	}
	for advertised, agreed := range map[string]bool{"": false, terminalproto.VMLimitsFeature: true, "vm-limits-v2": false} {
		for _, on := range []bool{true, false} {
			cfg := vmMakeConfig()
			negotiateFeatures(&cfg, "vm-host-v1,"+advertised)
			running := 2
			report := *cfg.vmHostNow
			report.Running = &running
			cfg.vmHostNow = &report
			if !on {
				cfg.vmHostNow = nil
			}
			caps := capabilities(cfg)
			if caps.VMLimits != (agreed && on) {
				t.Fatalf("%q, VMs on %v: %v", advertised, on, caps.VMLimits)
			}
			if on && (caps.VMHost.Running != nil) != agreed {
				t.Fatalf("%q: running %v", advertised, caps.VMHost.Running)
			}
			if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
				t.Fatal(advertised, err)
			}
		}
	}
}
