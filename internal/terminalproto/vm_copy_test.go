package terminalproto

import (
	"errors"
	"strings"
	"testing"
)

func TestVMMessagesRefuseWhatTheyCannotMean(t *testing.T) {
	copyOf := &VMCopy{Dir: "/home/a/site", Name: "site"}
	good := []Body{VMMake{Name: "vm-a", Copy: copyOf}, VMEnd{Name: "vm-a", Bring: &VMBring{Dir: "/home/a/site"}},
		VMEndResult{Work: &VMWork{Branch: "reet/vm-a", Files: 2, Names: []string{"a.go"}}},
		ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet/vm-a"}, ProjectWork{Action: "discard", Dir: "/home/a/site", Patch: "/home/a/site.reet-vm-a.patch"},
		VMEndResult{Work: &VMWork{Branch: "reet-vm-a", Files: 1}}, ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet-vm-a"}}
	for _, b := range good {
		if _, err := Encode(testMessage(b)); err != nil {
			t.Fatalf("%+v: %v", b, err)
		}
	}
	names := make([]string, MaxVMWorkNames+1)
	for i := range names {
		names[i] = "f"
	}
	bad := []Body{
		VMMake{Name: "vm-a", Again: true, Copy: copyOf}, VMMake{Name: "vm-a", Copy: &VMCopy{Dir: "site", Name: "site"}},
		VMEnd{Name: "vm-a", Keep: true, Bring: &VMBring{Dir: "/home/a/site"}}, VMEnd{Name: "vm-a", Bring: &VMBring{Dir: "site"}},
		VMEndResult{Reason: VMMakeDenied, Work: &VMWork{}}, VMEndResult{Work: &VMWork{Names: names}},
		VMEndResult{Work: &VMWork{Branch: "main"}}, VMEndResult{Work: &VMWork{Names: []string{"a\nb"}}},
		VMEndResult{Work: &VMWork{Branch: "reet_vm-a"}}, ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet-vm-a/b"},
		ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "main"}, ProjectWork{Action: "merge", Dir: "/home/a/site"},
		ProjectWork{Action: "burn", Dir: "/home/a/site", Branch: "reet/vm-a"},
		ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet/vm-a", Patch: "/x.patch"},
		ProjectWork{Action: "merge", Dir: "/home/a/site", Patch: "x.patch"}, ProjectWorkResult{Reason: VMMakeBusy, Detail: "no"},
	}
	for _, b := range bad {
		if _, err := Encode(testMessage(b)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: %v", b, err)
		}
	}
}

func TestVMWorkNameIsAPlainFolderName(t *testing.T) {
	for dir, want := range map[string]string{"/home/a/site": "site", "/home/a/site/": "site", "/home/a/..": "work", "//": "work", "/home/a/.hidden": "work", "/": "work", "/home/a/a\nb": "work", "/home/a/" + strings.Repeat("x", 101): "work"} {
		if got := VMWorkName(dir); got != want {
			t.Fatalf("%q: %q, want %q", dir, got, want)
		}
	}
}

func TestVMCopyFeaturesAreValidatedForCapabilities(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "a", HealthEnabled: true, Readiness: DisabledLocally,
		VMHost: &VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, Copy: true}}
	if c.ValidateFor(VMHostFeature) == nil || c.ValidateFor(VMHostFeature+","+VMCopyFeature) != nil {
		t.Fatal("VMHost.Copy needs vm-copy-v1")
	}
	c.VMHost.Copy, c.ProjectWork = false, true
	if c.ValidateFor(VMHostFeature) == nil || c.ValidateFor(VMHostFeature+","+ProjectWorkFeature) != nil {
		t.Fatal("ProjectWork needs project-work-v1")
	}
	if !SupportsVMCopy("a, vm-copy-v1") || SupportsVMCopy("vm-copy-v2") || !SupportsProjectWork(ProjectWorkFeature) {
		t.Fatal("feature names")
	}
}
