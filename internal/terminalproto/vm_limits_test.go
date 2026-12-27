package terminalproto

import "testing"

func TestVMLimitsAskForAtLeastOneLimitAndNoneBelowZero(t *testing.T) {
	for limits, want := range map[VMLimits]bool{
		{}:                     false,
		{MaxVMs: 4}:            true,
		{CPUs: 2, DiskGiB: 10}: true,
		{MaxVMs: 4, CPUs: -1}:  false,
		{MemoryMiB: 1<<20 + 1}: false,
	} {
		if limits.valid() != want {
			t.Errorf("%+v: valid %v", limits, !want)
		}
	}
}
