package terminalproto

import (
	"strings"
	"testing"
)

func TestDiskCleanupProtocolAllowsOnlyOpaquePermitAndBoundedResults(t *testing.T) {
	for _, body := range []Body{DiskCleanup{}, DiskCleanup{Token: strings.Repeat("a", 80)}, DiskCleanupResult{State: "applied", Removed: 1, RemovedBytes: 40}} {
		wire, err := Encode(testMessage(body))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Decode(wire)
		if err != nil || decoded.Body.kind() != body.kind() {
			t.Fatalf("decoded %+v %v", decoded, err)
		}
	}
	for _, body := range []Body{
		DiskCleanup{Token: "../path"},
		DiskCleanupResult{State: "preview", Token: strings.Repeat("a", 80)},
		DiskCleanupResult{State: "preview", Token: strings.Repeat("a", 80), Candidates: []CleanupCandidate{{Name: "../anything", Bytes: 5, ModifiedAt: 1}}},
		DiskCleanupResult{State: "applied", Removed: MaxCleanupCandidates + 1, RemovedBytes: 1},
	} {
		if _, err := Encode(testMessage(body)); err == nil {
			t.Fatalf("accepted %+v", body)
		}
	}
}
