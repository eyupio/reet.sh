package scan

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestReetChangesOnlyTheVMLimitsItNamesAndOnlyWhileVMsAreOn(t *testing.T) {
	config, _ := vmMachine(t)
	set := vmChangeLimits(config)
	if got := set(terminalproto.VMLimits{MaxVMs: 4}); got.Reason != terminalproto.VMMakeDenied {
		t.Fatalf("with VMs off: %+v", got)
	}
	vmOK(t, config, "on")
	if got := set(terminalproto.VMLimits{MaxVMs: 4, DiskGiB: 12}); got != (terminalproto.VMLimitsResult{}) {
		t.Fatalf("%+v", got)
	}
	want := vmSettings{MaxVMs: 4, CPUs: 2, MemoryMiB: 4096, DiskGiB: 12}
	if got := loaded(t, config).VMs.limits(); got != want.limits() {
		t.Fatalf("saved %+v", got)
	}
	for limits, why := range map[terminalproto.VMLimits]string{
		{MaxVMs: 17}: "VMs at once must be from 1 to 16, not 17",
		{CPUs: 9}:    "this machine has 8 CPUs, so a VM cannot have 9", // main_test.go's machine
	} {
		if got := set(limits); got.Reason != terminalproto.VMMakeFailed || got.Detail != why {
			t.Fatalf("%+v: %+v", limits, got)
		}
	}
	if got := loaded(t, config).VMs.limits(); got != want.limits() {
		t.Fatalf("a refusal changed them: %+v", got)
	}
}
