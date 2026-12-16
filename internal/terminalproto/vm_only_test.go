package terminalproto

import "testing"

// A report that says VM only is for a controller that agreed vm-only-v1: an older one refuses a field it does not know.
func TestAVMOnlyReportNeedsItsFeature(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally,
		VMHost: &VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, Only: true}}
	if err := c.ValidateFor(VMHostFeature); err == nil {
		t.Fatal("VM only was accepted without its feature")
	}
	if err := c.ValidateFor(VMHostFeature + "," + VMOnlyFeature); err != nil {
		t.Fatal(err)
	}
	c.VMHost.Only = false
	if err := c.ValidateFor(VMHostFeature); err != nil {
		t.Fatal(err)
	}
}
