package terminalbroker

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func vmMakeCapabilities() terminalproto.Capabilities {
	caps := browseCapabilities()
	caps.VMHost = &terminalproto.VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}
	caps.VMMake = true
	return caps
}

func TestMakeVMIsForwardedExactlyAndNeedsTheCapability(t *testing.T) {
	f := browseFixture(t, vmMakeCapabilities())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	req := terminalproto.VMMake{Name: "vm-a41f"}
	got, err := f.b.MakeVM(t.Context(), f.uid, f.agent, req)
	if err != nil || got != (terminalproto.VMMakeResult{}) {
		t.Fatal(got, err)
	}
	if sent := f.sentRequests(); len(sent) != 1 || !reflect.DeepEqual(sent[0], req) {
		t.Fatalf("request not forwarded exactly: %+v", sent)
	}

	// A machine that hosts VMs and runs a reet from before the request.
	caps := vmMakeCapabilities()
	caps.VMMake = false
	old := browseFixture(t, caps)
	if _, err := old.b.MakeVM(t.Context(), old.uid, old.agent, req); !errors.Is(err, ErrVMMakeUnsupported) {
		t.Fatalf("err = %v, want unsupported", err)
	}
	if len(old.sentRequests()) != 0 {
		t.Fatal("a VM was asked of a machine that did not offer to make one")
	}
}

// Every refusal is the machine's answer, for the caller to word; none is an error.
func TestMakeVMReturnsTheMachinesRefusal(t *testing.T) {
	f := browseFixture(t, vmMakeCapabilities())
	for _, want := range []terminalproto.VMMakeResult{
		{Reason: terminalproto.VMMakeBusy}, {Reason: terminalproto.VMMakeDenied}, {Reason: terminalproto.VMMakeTimedOut},
		{Reason: terminalproto.VMMakeFailed, Detail: "vm-a41f did not enrol."},
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return want })
		got, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a41f"})
		if err != nil || got != want {
			t.Fatalf("%s: %+v %v", want.Reason, got, err)
		}
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneBusy}
	})
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a41f"}); !errors.Is(err, ErrMachineAnswer) {
		t.Fatalf("an answer to another question: %v", err)
	}
}

func TestMakeVMRefusesABadNameBeforeAnythingIsSent(t *testing.T) {
	f := browseFixture(t, vmMakeCapabilities())
	for _, name := range []string{"", "../a", "A", "a b"} {
		if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: name}); !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatalf("%q: %v", name, err)
		}
	}
	if len(f.sentRequests()) != 0 {
		t.Fatal("a bad name was sent")
	}
}

func TestMakeVMOnALockedMachineSaysLocked(t *testing.T) {
	f := browseFixture(t, vmMakeCapabilities())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Locked} })
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a41f"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want locked", err)
	}
}

func TestMakeVMCallTimeoutOutlastsTheMachinesBound(t *testing.T) {
	if VMMakeCallTimeout != 3*time.Minute+15*time.Second {
		t.Fatal(VMMakeCallTimeout)
	}
}

// A VM takes minutes: an answer that comes after the call gave up is counted
// and dropped, and the machine's connection is kept.
func TestALateVMMakeAnswerIsDroppedAndTheConnectionKept(t *testing.T) {
	ordinary := VMMakeCallTimeout
	VMMakeCallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { VMMakeCallTimeout = ordinary })
	f := browseFixture(t, vmMakeCapabilities())
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a41f"}); !errors.Is(err, ErrMachineTimeout) {
		t.Fatal("timeout", err)
	}
	held := f.heldReplies()
	if len(held) != 1 {
		t.Fatal("held", held)
	}
	before := f.b.LateReplies()
	held[0].Body = terminalproto.VMMakeResult{}
	if err := f.deliver(held[0]); err != nil {
		t.Fatal("a late answer was refused:", err)
	}
	if f.b.LateReplies() != before+1 {
		t.Fatal("late replies counted", f.b.LateReplies()-before)
	}
	VMMakeCallTimeout = 2 * time.Second
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-b"}); err != nil {
		t.Fatal("the connection after a late answer:", err)
	}
}

// Starting a kept VM again is asked only of a machine that offered it: one
// from before vm-again-v1 would refuse a field it does not know.
func TestMakeVMAgainNeedsItsCapability(t *testing.T) {
	req := terminalproto.VMMake{Name: "vm-a41f", Again: true}
	old := browseFixture(t, vmMakeCapabilities())
	if _, err := old.b.MakeVM(t.Context(), old.uid, old.agent, req); !errors.Is(err, ErrVMMakeUnsupported) {
		t.Fatalf("err = %v, want unsupported", err)
	}
	if len(old.sentRequests()) != 0 {
		t.Fatal("a machine was asked for what it did not offer")
	}
	caps := vmMakeCapabilities()
	caps.VMAgain = true
	f := browseFixture(t, caps)
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	if got, err := f.b.MakeVM(t.Context(), f.uid, f.agent, req); err != nil || got != (terminalproto.VMMakeResult{}) {
		t.Fatal(got, err)
	}
	if sent := f.sentRequests(); len(sent) != 1 || !reflect.DeepEqual(sent[0], req) {
		t.Fatalf("request not forwarded exactly: %+v", sent)
	}
}
