package terminalproto

import (
	"strings"
	"testing"
)

func TestVMMakeFeatureToken(t *testing.T) {
	for _, value := range []string{"", "vm-host-v1", "vm-make-v10", "prefix-vm-make-v1"} {
		if SupportsVMMake(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsVMMake("vm-host-v1, vm-make-v1") || VMMakeFeature != "vm-make-v1" {
		t.Fatal("feature not recognised")
	}
}

func TestVMMakeNamesAreAHostsOwn(t *testing.T) {
	for _, name := range []string{"vm-a41f", "a", "0", strings.Repeat("a", 31)} {
		if !(VMMake{Name: name}).valid() {
			t.Errorf("%q refused", name)
		}
	}
	for _, name := range []string{"", "Vm", "-a", "a/b", "a.b", "a b", "..", strings.Repeat("a", 32), "a\n"} {
		if (VMMake{Name: name}).valid() {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestVMMakeResultValid(t *testing.T) {
	for _, r := range []VMMakeResult{
		{},
		{Reason: VMMakeBusy}, {Reason: VMMakeDenied}, {Reason: VMMakeTimedOut}, {Reason: VMMakeFailed},
		{Reason: VMMakeFailed, Detail: "vm-a did not enrol."},
		{Reason: VMMakeFailed, Detail: strings.Repeat("é", MaxVMMakeDetail)},
	} {
		if !r.valid() {
			t.Errorf("%+v refused", r)
		}
	}
	for _, r := range []VMMakeResult{
		{Reason: "full"},
		{Detail: "made"},
		{Reason: VMMakeBusy, Detail: "busy"},
		{Reason: VMMakeFailed, Detail: "one\ntwo"},
		{Reason: VMMakeFailed, Detail: strings.Repeat("a", MaxVMMakeDetail+1)},
	} {
		if r.valid() {
			t.Errorf("%+v accepted", r)
		}
	}
}

func TestVMMakeTravels(t *testing.T) {
	for _, body := range []Body{VMMake{Name: "vm-a41f"}, VMMakeResult{Reason: VMMakeFailed, Detail: "vm-a41f did not enrol."}} {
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
	}
	// A machine's own operation: it belongs to no session.
	withSession := testMessage(VMMake{Name: "a"})
	withSession.SessionID = testID
	if _, err := Encode(withSession); err == nil {
		t.Fatal("a session was accepted on a VM request")
	}
	if _, err := Decode([]byte(`{"version":1,"type":"vm_make","requestId":"` + testID + `","generation":1,"body":{"name":"a","disk":"x"}}`)); err == nil {
		t.Fatal("an unknown field was accepted")
	}
	if _, err := Decode([]byte(`{"version":1,"type":"vm_make","requestId":"` + testID + `","generation":1,"body":{"name":"a"}}`)); err != nil {
		t.Fatal("the same request without it:", err)
	}
}

func TestTheVMMakeCapabilityNeedsItsFeature(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally, VMMake: true}
	if err := c.ValidateFor(""); err == nil {
		t.Fatal("the capability was accepted without its feature")
	}
	if err := c.ValidateFor(VMMakeFeature); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}
