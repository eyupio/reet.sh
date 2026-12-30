package terminalproto

import "testing"

func TestARequestsAgeIsBoundedAndOnlyOnARequest(t *testing.T) {
	request := ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Command: "ls"}
	for age, ok := range map[int64]bool{0: true, 120_000: true, 24 * 60 * 60 * 1000: true, 24*60*60*1000 + 1: false, -1: false} {
		request.WaitingMs = age
		if request.valid() != ok {
			t.Errorf("an age of %d ms: valid = %v", age, !ok)
		}
	}
	if (ACPEvent{Kind: "status", State: "idle", WaitingMs: 1}).valid() {
		t.Error("a status took an age")
	}
}
