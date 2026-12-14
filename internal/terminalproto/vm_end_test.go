package terminalproto

import (
	"strings"
	"testing"
)

func TestVMEndFeatureToken(t *testing.T) {
	for _, value := range []string{"", "vm-make-v1", "vm-end-v10", "prefix-vm-end-v1"} {
		if SupportsVMEnd(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsVMEnd("vm-make-v1, vm-end-v1") || VMEndFeature != "vm-end-v1" {
		t.Fatal("feature not recognised")
	}
}

func TestVMEndIsValidByItsName(t *testing.T) {
	for _, name := range []string{"vm-a41f", "a", strings.Repeat("a", 31)} {
		if !(VMEnd{Name: name}).valid() || !(VMEnd{Name: name, Keep: true}).valid() {
			t.Errorf("%q refused", name)
		}
	}
	for _, name := range []string{"", "Vm", "-a", "a/b", "a.b", "..", strings.Repeat("a", 32)} {
		if (VMEnd{Name: name}).valid() {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestVMEndResultValid(t *testing.T) {
	for _, r := range []VMEndResult{
		{}, {Reason: VMMakeBusy}, {Reason: VMMakeDenied}, {Reason: VMMakeTimedOut}, {Reason: VMMakeFailed},
		{Reason: VMMakeFailed, Detail: "vm-a could not be removed."},
	} {
		if !r.valid() {
			t.Errorf("%+v refused", r)
		}
	}
	for _, r := range []VMEndResult{
		{Reason: "gone"}, {Detail: "done"}, {Reason: VMMakeBusy, Detail: "busy"},
		{Reason: VMMakeFailed, Detail: "one\ntwo"}, {Reason: VMMakeFailed, Detail: strings.Repeat("a", MaxVMMakeDetail+1)},
	} {
		if r.valid() {
			t.Errorf("%+v accepted", r)
		}
	}
}

func TestVMEndTravels(t *testing.T) {
	for _, body := range []Body{VMEnd{Name: "vm-a41f", Keep: true}, VMEndResult{Reason: VMMakeFailed, Detail: "vm-a41f could not be removed."}} {
		raw, err := Encode(testMessage(body))
		if err != nil {
			t.Fatal(body.kind(), err)
		}
		got, err := Decode(raw)
		if err != nil {
			t.Fatal(body.kind(), err)
		}
		if got.Body.kind() != body.kind() {
			t.Fatalf("%s came back as %s", body.kind(), got.Body.kind())
		}
		if end, ok := got.Body.(*VMEnd); ok && *end != (VMEnd{Name: "vm-a41f", Keep: true}) {
			t.Fatalf("the request came back as %+v", *end)
		}
	}
	withSession := testMessage(VMEnd{Name: "a"})
	withSession.SessionID = testID
	if _, err := Encode(withSession); err == nil {
		t.Fatal("a session was accepted on a VM request")
	}
}

func TestTheVMEndCapabilityNeedsItsFeature(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally, VMEnd: true}
	if err := c.ValidateFor(VMMakeFeature); err == nil {
		t.Fatal("the capability was accepted without its feature")
	}
	if err := c.ValidateFor(VMEndFeature); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}
