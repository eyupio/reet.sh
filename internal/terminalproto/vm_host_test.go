package terminalproto

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func vmHostReport() VMHost {
	return VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}
}

func TestVMHostValid(t *testing.T) {
	full := vmHostReport()
	full.TemplateAt = 1795000000
	for i := range MaxVMHostMissing {
		full.Missing = append(full.Missing, fmt.Sprintf("Reason %d, with ü and a path /home/a/.reet/vms.", i))
	}
	for i := range 16 {
		full.SignIns = append(full.SignIns, fmt.Sprintf("N%02d_KEY", i))
	}
	for name, ok := range map[string]VMHost{"empty": vmHostReport(), "full": full} {
		if !ok.Valid() {
			t.Errorf("%s is refused", name)
		}
	}
	change := func(f func(*VMHost)) VMHost {
		v := vmHostReport()
		f(&v)
		return v
	}
	for name, bad := range map[string]VMHost{
		"a 13th reason": change(func(v *VMHost) {
			v.Missing = make([]string, MaxVMHostMissing+1)
			for i := range v.Missing {
				v.Missing[i] = "x"
			}
		}),
		"an empty reason":       change(func(v *VMHost) { v.Missing = []string{""} }),
		"a long reason":         change(func(v *VMHost) { v.Missing = []string{strings.Repeat("x", 301)} }),
		"a reason of two lines": change(func(v *VMHost) { v.Missing = []string{"a\nb"} }),
		"a time before 1970":    change(func(v *VMHost) { v.TemplateAt = -1 }),
		"no VMs":                change(func(v *VMHost) { v.MaxVMs = 0 }),
		"no CPUs":               change(func(v *VMHost) { v.CPUs = 0 }),
		"no memory":             change(func(v *VMHost) { v.MemoryMiB = 0 }),
		"no disk":               change(func(v *VMHost) { v.DiskGiB = -3 }),
		"a name in small":       change(func(v *VMHost) { v.SignIns = []string{"gh_token"} }),
		"a name with a value":   change(func(v *VMHost) { v.SignIns = []string{"GH_TOKEN=ghp_x"} }),
		"names out of order":    change(func(v *VMHost) { v.SignIns = []string{"B", "A"} }),
		"a name twice":          change(func(v *VMHost) { v.SignIns = []string{"A", "A"} }),
		"17 names":              change(func(v *VMHost) { v.SignIns = append(append([]string{}, full.SignIns...), "ZZ") }),
	} {
		if bad.Valid() {
			t.Errorf("%s is taken", name)
		}
	}
}

func TestCapabilitiesCarryAVMHostOnlyWithItsFeature(t *testing.T) {
	caps := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally}
	if err := caps.ValidateFor(""); err != nil {
		t.Fatalf("the fixture itself: %v", err)
	}
	report := vmHostReport()
	report.Missing = []string{"passt is not installed."}
	caps.VMHost = &report
	if caps.ValidateFor("") == nil {
		t.Fatal("a report is taken on a connection that did not negotiate it")
	}
	if err := caps.ValidateFor(VMHostFeature); err != nil {
		t.Fatalf("with its feature: %v", err)
	}
	// A stored record is read back through Validate, which must know the feature from the field.
	if err := caps.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	b, err := json.Marshal(Handshake{ProtocolVersion: Version, RequestID: "request-0000000001", AgentInstanceID: "instance-000000001", Capabilities: caps})
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeHandshake(b)
	if err != nil || back.Capabilities.VMHost == nil || back.Capabilities.VMHost.Missing[0] != "passt is not installed." {
		t.Fatalf("after a round trip: %+v, %v", back.Capabilities.VMHost, err)
	}
	report.CPUs = 0
	if caps.ValidateFor(VMHostFeature) == nil || caps.Validate() == nil {
		t.Fatal("a report that is not valid is taken")
	}
	if !SupportsVMHost("launch-v1, "+VMHostFeature) || SupportsVMHost("launch-v1,vm-host-v10") {
		t.Fatal("SupportsVMHost")
	}
}
