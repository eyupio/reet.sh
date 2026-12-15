package terminalbroker

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func vmEndCapabilities() terminalproto.Capabilities {
	caps := browseCapabilities()
	caps.VMEnd = true
	return caps
}

func TestEndVMIsForwardedExactlyAndNeedsTheCapability(t *testing.T) {
	f := browseFixture(t, vmEndCapabilities())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	for _, req := range []terminalproto.VMEnd{{Name: "vm-a41f"}, {Name: "vm-a41f", Keep: true}} {
		got, err := f.b.EndVM(t.Context(), f.uid, f.agent, req)
		if err != nil || got != (terminalproto.VMEndResult{}) {
			t.Fatal(got, err)
		}
		if sent := f.sentRequests(); !reflect.DeepEqual(sent[len(sent)-1], req) {
			t.Fatalf("request not forwarded exactly: %+v", sent)
		}
	}

	// A machine that makes VMs and runs a reet from before this request.
	old := browseFixture(t, vmMakeCapabilities())
	if _, err := old.b.EndVM(t.Context(), old.uid, old.agent, terminalproto.VMEnd{Name: "vm-a41f"}); !errors.Is(err, ErrVMEndUnsupported) {
		t.Fatalf("err = %v, want unsupported", err)
	}
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "../a"}); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("a bad name: %v", err)
	}
	if len(old.sentRequests()) != 0 || len(f.sentRequests()) != 2 {
		t.Fatal("something was sent that should not have been")
	}
}

// Every refusal is the machine's answer, for the caller to word; none is an error.
func TestEndVMReturnsTheMachinesRefusal(t *testing.T) {
	f := browseFixture(t, vmEndCapabilities())
	for _, want := range []terminalproto.VMEndResult{
		{Reason: terminalproto.VMMakeBusy}, {Reason: terminalproto.VMMakeDenied}, {Reason: terminalproto.VMMakeTimedOut},
		{Reason: terminalproto.VMMakeFailed, Detail: "vm-a41f could not be removed."},
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return want })
		got, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a41f"})
		if err != nil || got != want {
			t.Fatalf("%s: %+v %v", want.Reason, got, err)
		}
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMMakeResult{} })
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a41f"}); !errors.Is(err, ErrMachineAnswer) {
		t.Fatalf("an answer to another question: %v", err)
	}
}

func TestEndVMOnALockedMachineSaysLocked(t *testing.T) {
	f := browseFixture(t, vmEndCapabilities())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Locked} })
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a41f"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want locked", err)
	}
}

// A shutdown waits a minute for the guest: an answer that comes after the
// call gave up is counted and dropped, and the machine's connection is kept.
func TestALateVMEndAnswerIsDroppedAndTheConnectionKept(t *testing.T) {
	if VMEndCallTimeout != 2*time.Minute+15*time.Second {
		t.Fatal(VMEndCallTimeout)
	}
	ordinary := VMEndCallTimeout
	VMEndCallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { VMEndCallTimeout = ordinary })
	f := browseFixture(t, vmEndCapabilities())
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a41f"}); !errors.Is(err, ErrMachineTimeout) {
		t.Fatal("timeout", err)
	}
	held := f.heldReplies()
	if len(held) != 1 {
		t.Fatal("held", held)
	}
	before := f.b.LateReplies()
	held[0].Body = terminalproto.VMEndResult{}
	if err := f.deliver(held[0]); err != nil {
		t.Fatal("a late answer was refused:", err)
	}
	if f.b.LateReplies() != before+1 {
		t.Fatal("late replies counted", f.b.LateReplies()-before)
	}
	VMEndCallTimeout = 2 * time.Second
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-b"}); err != nil {
		t.Fatal("the connection after a late answer:", err)
	}
}
