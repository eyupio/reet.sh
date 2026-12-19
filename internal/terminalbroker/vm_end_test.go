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

func vmCopyCapabilities() terminalproto.Capabilities {
	caps := vmMakeCapabilities()
	caps.VMEnd, caps.VMHost.Copy = true, true
	return caps
}

// A bring waits two minutes for the guest and then lands its work, so the controller waits longer for its answer.
func TestAnEndWithABringWaitsForTheBringDeadline(t *testing.T) {
	if VMBringCallTimeout != 4*time.Minute+15*time.Second {
		t.Fatal(VMBringCallTimeout)
	}
	endAfter, bringAfter := VMEndCallTimeout, VMBringCallTimeout
	VMEndCallTimeout, VMBringCallTimeout = 100*time.Millisecond, 10*time.Second
	t.Cleanup(func() { VMEndCallTimeout, VMBringCallTimeout = endAfter, bringAfter })
	f := browseFixture(t, vmCopyCapabilities())
	work := terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: "reet/vm-vm-a", Files: 1}}
	// The machine answers after a plain end's deadline and well before a bring's.
	answered := make(chan error, 1)
	answerLate := func() {
		for deadline := time.Now().Add(5 * time.Second); len(f.heldReplies()) == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				answered <- errors.New("the machine was never asked")
				return
			}
		}
		time.Sleep(400 * time.Millisecond)
		held := f.heldReplies()[0]
		held.Body = work
		answered <- f.deliver(held)
	}
	go answerLate()
	got, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a", Bring: &terminalproto.VMBring{Dir: "/home/a/site"}})
	if err != nil || !reflect.DeepEqual(got, work) {
		t.Fatal(got, err)
	}
	<-answered
	f.mu.Lock()
	f.held = nil
	f.mu.Unlock()
	go answerLate()
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a"}); !errors.Is(err, ErrMachineTimeout) {
		t.Fatal("without a bring:", err)
	}
	if err := <-answered; err != nil {
		t.Fatal("the late answer was refused:", err)
	}
}

// Only a machine whose template brings work back is asked to: one that did not negotiate vm-copy-v1 would refuse the
// field as invalid, which ends its connection. The same holds for a copy.
func TestABringAndACopyAreAskedOnlyOfAMachineThatCopies(t *testing.T) {
	caps := vmCopyCapabilities()
	caps.VMHost.Copy = false
	old := browseFixture(t, caps)
	if _, err := old.b.EndVM(t.Context(), old.uid, old.agent, terminalproto.VMEnd{Name: "vm-a", Bring: &terminalproto.VMBring{Dir: "/home/a/site"}}); !errors.Is(err, ErrVMEndUnsupported) {
		t.Fatalf("a bring: %v, want unsupported", err)
	}
	if _, err := old.b.MakeVM(t.Context(), old.uid, old.agent, terminalproto.VMMake{Name: "vm-a", Copy: &terminalproto.VMCopy{Dir: "/home/a/site", Name: "site"}}); !errors.Is(err, ErrVMMakeUnsupported) {
		t.Fatalf("a copy: %v, want unsupported", err)
	}
	if len(old.sentRequests()) != 0 {
		t.Fatal("a machine was asked for what it did not offer")
	}
	f := browseFixture(t, vmCopyCapabilities())
	f.answering(func(b terminalproto.Body) terminalproto.Body {
		if _, ok := b.(terminalproto.VMMake); ok {
			return terminalproto.VMMakeResult{}
		}
		return terminalproto.VMEndResult{}
	})
	if _, err := f.b.EndVM(t.Context(), f.uid, f.agent, terminalproto.VMEnd{Name: "vm-a", Bring: &terminalproto.VMBring{Dir: "/home/a/site"}}); err != nil {
		t.Fatal("a bring:", err)
	}
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a", Copy: &terminalproto.VMCopy{Dir: "/home/a/site", Name: "site"}}); err != nil {
		t.Fatal("a copy:", err)
	}
}
