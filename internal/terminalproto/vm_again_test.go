package terminalproto

import "testing"

func TestVMAgainFeatureToken(t *testing.T) {
	for _, value := range []string{"", "vm-make-v1", "vm-again-v10", "prefix-vm-again-v1"} {
		if SupportsVMAgain(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsVMAgain("vm-end-v1, vm-again-v1") || VMAgainFeature != "vm-again-v1" {
		t.Fatal("feature not recognised")
	}
}

func TestAVMMadeAgainTravels(t *testing.T) {
	for _, body := range []Body{VMMake{Name: "vm-1", Again: true}, VMEndResult{DiskBytes: 1 << 30}} {
		raw, err := Encode(testMessage(body))
		if err != nil {
			t.Fatal(body.kind(), err)
		}
		got, err := Decode(raw)
		if err != nil {
			t.Fatal(body.kind(), err)
		}
		if make, ok := got.Body.(*VMMake); ok && *make != (VMMake{Name: "vm-1", Again: true}) {
			t.Fatalf("the request came back as %+v", *make)
		}
		if end, ok := got.Body.(*VMEndResult); ok && *end != (VMEndResult{DiskBytes: 1 << 30}) {
			t.Fatalf("the answer came back as %+v", *end)
		}
	}
}

func TestAKeptDiskSizeIsOnlyOnASuccess(t *testing.T) {
	for _, r := range []VMEndResult{{Reason: VMMakeBusy, DiskBytes: 1}, {Reason: VMMakeFailed, Detail: "It stayed.", DiskBytes: 1}, {DiskBytes: -1}, {DiskBytes: MaxCounter + 1}} {
		if r.valid() {
			t.Errorf("%+v accepted", r)
		}
	}
	if !(VMEndResult{DiskBytes: MaxCounter}).valid() {
		t.Error("a size was refused")
	}
}

func TestTheVMAgainCapabilityNeedsItsFeature(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally, VMAgain: true}
	if err := c.ValidateFor(VMMakeFeature); err == nil {
		t.Fatal("the capability was accepted without its feature")
	}
	if err := c.ValidateFor(VMAgainFeature); err != nil {
		t.Fatal(err)
	}
}
