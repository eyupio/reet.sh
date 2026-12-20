//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const vmEndFeatures = vmFeatures + "," + terminalproto.VMEndFeature

// endedVMs records what a machine was asked to end.
type endedVMs struct {
	mu     sync.Mutex
	asked  []terminalproto.VMEnd
	result terminalproto.VMEndResult
}

func (e *endedVMs) end(_ context.Context, req terminalproto.VMEnd) terminalproto.VMEndResult {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, req)
	return e.result
}

func (e *endedVMs) uses(o *terminalhost.ManagerOptions) { o.EndVM = e.end }

func TestVMEndRequiresTheNegotiatedFeature(t *testing.T) {
	e := &endedVMs{}
	handle, _, _ := browseConnector(t, vmFeatures, e.uses)
	err := handle(t.Context(), message("vm-unasked-0000001", &terminalproto.VMEnd{Name: "vm-a"}))
	if !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal(err)
	}
	if len(e.asked) != 0 {
		t.Fatal("a VM was ended")
	}
}

// Without terminal access, or on a machine whose agent has no VMs, the
// request is denied and nothing is ended.
func TestVMEndRequiresTerminalAccess(t *testing.T) {
	e := &endedVMs{}
	for _, edit := range []func(*terminalhost.ManagerOptions){
		func(o *terminalhost.ManagerOptions) { e.uses(o); o.Consent = nil },
		func(o *terminalhost.ManagerOptions) { e.uses(o); o.Consent = func() error { return errors.New("off") } },
		nil,
	} {
		handle, got, _ := browseConnector(t, vmEndFeatures, edit)
		if err := handle(t.Context(), message("vm-denied-00000001", &terminalproto.VMEnd{Name: "vm-a"})); err != nil {
			t.Fatal(err)
		}
		if reply := next(t, got, "vm-denied-00000001"); reply.Body != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatal(reply.Body)
		}
	}
	if len(e.asked) != 0 {
		t.Fatal("a VM was ended")
	}
}

func TestVMEndAnswersWhatTheMachineSays(t *testing.T) {
	for _, tc := range []struct {
		keep bool
		want terminalproto.VMEndResult
	}{{false, terminalproto.VMEndResult{}}, {true, terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "vm-a could not be shut down."}}} {
		e := &endedVMs{result: tc.want}
		handle, got, _ := browseConnector(t, vmEndFeatures, e.uses)
		if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMEnd{Name: "vm-a", Keep: tc.keep})); err != nil {
			t.Fatal(err)
		}
		if reply := next(t, got, "vm-request-0000001"); reply.Body != tc.want {
			t.Fatal(reply.Body)
		}
		if len(e.asked) != 1 || e.asked[0] != (terminalproto.VMEnd{Name: "vm-a", Keep: tc.keep}) {
			t.Fatal(e.asked)
		}
	}
}

// A VM is not ended beside one that is being made: they share the machine's
// one VM slot.
func TestAVMEndWhileOneIsMadeIsBusy(t *testing.T) {
	h, e := holdVM(t, terminalproto.VMMakeResult{}), &endedVMs{}
	handle, got, _ := browseConnector(t, vmEndFeatures, func(o *terminalhost.ManagerOptions) { h.uses(o); e.uses(o) })
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	waitVM(t, h)
	if err := handle(t.Context(), message("vm-request-0000002", &terminalproto.VMEnd{Name: "vm-b"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000002"); reply.Body != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}) {
		t.Fatal(reply.Body)
	}
	if len(e.asked) != 0 {
		t.Fatal("a VM was ended beside one being made")
	}
	h.open()
	next(t, got, "vm-request-0000001")
	if err := handle(t.Context(), message("vm-request-0000003", &terminalproto.VMEnd{Name: "vm-b"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000003"); reply.Body != (terminalproto.VMEndResult{}) {
		t.Fatal(reply.Body)
	}
}

// A copy, a bring and project work are taken only with the feature that names them.
func TestACopyAndABringAreSentOnlyWhereVMCopyWasAgreed(t *testing.T) {
	e := &endedVMs{}
	h := holdVM(t, terminalproto.VMMakeResult{})
	uses := func(o *terminalhost.ManagerOptions) {
		e.uses(o)
		h.uses(o)
		o.ProjectWork = func(context.Context, terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
			return terminalproto.ProjectWorkResult{}
		}
	}
	bodies := []terminalproto.Body{
		&terminalproto.VMMake{Name: "vm-a", Copy: &terminalproto.VMCopy{Dir: "/home/a/site", Name: "site"}},
		&terminalproto.VMEnd{Name: "vm-a", Bring: &terminalproto.VMBring{Dir: "/home/a/site"}},
		&terminalproto.ProjectWork{Action: "discard", Dir: "/home/a/site", Branch: "reet/vm-a"},
	}
	without := vmFeatures + "," + terminalproto.VMEndFeature
	with := without + "," + terminalproto.VMCopyFeature + "," + terminalproto.ProjectWorkFeature
	for i, body := range bodies {
		handle, _, _ := browseConnector(t, without, uses)
		if err := handle(t.Context(), message("vm-nocopy-00000001", body)); !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatalf("%T without its feature: %v", body, err)
		}
		handle, got, _ := browseConnector(t, with, uses)
		if err := handle(t.Context(), message("vm-copy-000000001", body)); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if i > 0 {
			next(t, got, "vm-copy-000000001")
		}
	}
	waitVM(t, h)
}

// Bringing work back waits two minutes for the guest and then lands it, so its answer has a deadline of its own.
func TestABringIsAnsweredWithinItsOwnDeadline(t *testing.T) {
	endAfter, bringAfter := vmEndAnswerAfter, vmBringAnswerAfter
	vmEndAnswerAfter, vmBringAnswerAfter = 100*time.Millisecond, 10*time.Second
	t.Cleanup(func() { vmEndAnswerAfter, vmBringAnswerAfter = endAfter, bringAfter })
	work := terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: "reet/vm-vm-a", Files: 1}}
	uses := func(o *terminalhost.ManagerOptions) {
		o.EndVM = func(context.Context, terminalproto.VMEnd) terminalproto.VMEndResult {
			time.Sleep(400 * time.Millisecond) // past a plain end's deadline
			return work
		}
	}
	handle, got, _ := browseConnector(t, vmEndFeatures+","+terminalproto.VMCopyFeature, uses)
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMEnd{Name: "vm-a", Bring: &terminalproto.VMBring{Dir: "/home/a/site"}})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000001"); !reflect.DeepEqual(reply.Body, work) {
		t.Fatal(reply.Body)
	}
	// The same wait without a bring is a plain end's, and times out.
	if err := handle(t.Context(), message("vm-request-0000002", &terminalproto.VMEnd{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000002"); reply.Body != (terminalproto.VMEndResult{Reason: terminalproto.VMMakeTimedOut}) {
		t.Fatal(reply.Body)
	}
	// The end holds the machine's one VM slot until it returns; the next test needs it.
	for deadline := time.Now().Add(10 * time.Second); len(vmSlot) > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the VM slot was never freed")
		}
	}
}

// A merge runs off the dispatcher in a slot of its own: a second one meanwhile is busy, and a VM being made does not
// hold it up.
func TestProjectWorkHasASlotOfItsOwn(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	started, release := make(chan struct{}, 1), make(chan struct{})
	uses := func(o *terminalhost.ManagerOptions) {
		h.uses(o)
		o.ProjectWork = func(context.Context, terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
			started <- struct{}{}
			<-release
			return terminalproto.ProjectWorkResult{}
		}
	}
	handle, got, _ := browseConnector(t, vmFeatures+","+terminalproto.ProjectWorkFeature, uses)
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	waitVM(t, h)
	merge := &terminalproto.ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet/vm-a"}
	if err := handle(t.Context(), message("work-request-00001", merge)); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := handle(t.Context(), message("work-request-00002", merge)); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "work-request-00002"); reply.Body != (terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeBusy}) {
		t.Fatal(reply.Body)
	}
	close(release)
	if reply := next(t, got, "work-request-00001"); reply.Body != (terminalproto.ProjectWorkResult{}) {
		t.Fatal(reply.Body)
	}
	h.open()
	next(t, got, "vm-request-0000001")
}
