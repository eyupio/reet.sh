//go:build linux || darwin

package terminalagent

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const vmAgainFeatures = vmEndFeatures + "," + terminalproto.VMAgainFeature

// Starting a VM again is its own feature: a connection that agreed only to
// making VMs is never taken to have asked for it.
func TestAVMMadeAgainNeedsItsFeature(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	h.open()
	handle, _, _ := browseConnector(t, vmEndFeatures, h.uses)
	err := handle(t.Context(), message("vm-unasked-0000001", &terminalproto.VMMake{Name: "vm-a", Again: true}))
	if !errors.Is(err, terminalproto.ErrInvalid) || h.calls() != 0 {
		t.Fatal(err, h.calls())
	}
	handle, got, _ := browseConnector(t, vmAgainFeatures, h.uses)
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a", Again: true})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000001"); reply.Body != (terminalproto.VMMakeResult{}) {
		t.Fatal(reply.Body)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.again) != 1 || !h.again[0] || h.names[0] != "vm-a" {
		t.Fatal(h.names, h.again)
	}
}

// A controller from before the feature refuses an answer with a field it does
// not know, so the size is sent only where the feature was agreed.
func TestAKeptDiskSizeIsSentOnlyWithItsFeature(t *testing.T) {
	for features, want := range map[string]int64{vmEndFeatures: 0, vmAgainFeatures: 1 << 30} {
		e := &endedVMs{result: terminalproto.VMEndResult{DiskBytes: 1 << 30}}
		handle, got, _ := browseConnector(t, features, e.uses)
		if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMEnd{Name: "vm-a", Keep: true})); err != nil {
			t.Fatal(err)
		}
		if reply := next(t, got, "vm-request-0000001"); reply.Body != (terminalproto.VMEndResult{DiskBytes: want}) {
			t.Fatalf("with %q: %+v", features, reply.Body)
		}
	}
}
