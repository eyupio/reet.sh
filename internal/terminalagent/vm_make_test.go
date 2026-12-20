//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const vmFeatures = allFeatures + "," + terminalproto.VMMakeFeature

// heldVM is a machine's VM making for one test: each call records the name,
// says it started, and waits for open (or its context) before answering.
type heldVM struct {
	again   []bool
	mu      sync.Mutex
	names   []string
	ended   []error // each call's context as it returned
	started chan struct{}
	release chan struct{}
	result  terminalproto.VMMakeResult
	open    func()
}

func holdVM(t *testing.T, result terminalproto.VMMakeResult) *heldVM {
	h := &heldVM{started: make(chan struct{}, 8), release: make(chan struct{}), result: result}
	var once sync.Once
	h.open = func() { once.Do(func() { close(h.release) }) }
	t.Cleanup(h.open)
	return h
}

func (h *heldVM) make(ctx context.Context, req terminalproto.VMMake) terminalproto.VMMakeResult {
	h.mu.Lock()
	h.names = append(h.names, req.Name)
	h.again = append(h.again, req.Again)
	h.mu.Unlock()
	h.started <- struct{}{}
	select {
	case <-h.release:
	case <-ctx.Done():
	}
	h.mu.Lock()
	h.ended = append(h.ended, ctx.Err())
	h.mu.Unlock()
	return h.result
}

func (h *heldVM) calls() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.names)
}

func (h *heldVM) uses(o *terminalhost.ManagerOptions) { o.MakeVM = h.make }

func waitVM(t *testing.T, h *heldVM) {
	t.Helper()
	select {
	case <-h.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the VM was never started")
	}
}

func TestVMMakeRequiresTheNegotiatedFeature(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	handle, _, _ := browseConnector(t, allFeatures, h.uses)
	err := handle(t.Context(), message("vm-unasked-0000001", &terminalproto.VMMake{Name: "vm-a"}))
	if !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal(err)
	}
	if h.calls() != 0 {
		t.Fatal("a VM was made")
	}
}

func TestVMMakeRequiresTerminalAccess(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	for _, consent := range []func() error{nil, func() error { return errors.New("off") }} {
		handle, got, _ := browseConnector(t, vmFeatures, func(o *terminalhost.ManagerOptions) { h.uses(o); o.Consent = consent })
		if err := handle(t.Context(), message("vm-denied-00000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
			t.Fatal(err)
		}
		if reply := next(t, got, "vm-denied-00000001"); reply.Body != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}) {
			t.Fatal(reply.Body)
		}
	}
	if h.calls() != 0 {
		t.Fatal("a VM was made")
	}
}

// Where the machine's agent has no VMs to make (macOS, or a build without
// them) the request is denied, not an error that ends the connection.
func TestAMachineThatCannotMakeVMsDeniesOne(t *testing.T) {
	handle, got, _ := browseConnector(t, vmFeatures, nil)
	if err := handle(t.Context(), message("vm-nothing-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-nothing-0000001"); reply.Body != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}) {
		t.Fatal(reply.Body)
	}
}

func TestVMMakeAnswersWhatTheMachineSays(t *testing.T) {
	for _, want := range []terminalproto.VMMakeResult{{}, {Reason: terminalproto.VMMakeFailed, Detail: "vm-a did not enrol."}} {
		h := holdVM(t, want)
		h.open()
		handle, got, _ := browseConnector(t, vmFeatures, h.uses)
		if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
			t.Fatal(err)
		}
		if reply := next(t, got, "vm-request-0000001"); reply.Body != want {
			t.Fatal(reply.Body)
		}
		if h.calls() != 1 || h.names[0] != "vm-a" {
			t.Fatal(h.names)
		}
	}
}

// One VM is made at a time on a machine, whichever connection asks.
func TestASecondVMMakeIsBusy(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	handle, got, _ := browseConnector(t, vmFeatures, h.uses)
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	waitVM(t, h)
	if err := handle(t.Context(), message("vm-request-0000002", &terminalproto.VMMake{Name: "vm-b"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000002"); reply.Body != (terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}) {
		t.Fatal(reply.Body)
	}
	h.open()
	if reply := next(t, got, "vm-request-0000001"); reply.Body != (terminalproto.VMMakeResult{}) {
		t.Fatal(reply.Body)
	}
	if h.calls() != 1 {
		t.Fatal(h.names)
	}
	// And the slot is free again.
	if err := handle(t.Context(), message("vm-request-0000003", &terminalproto.VMMake{Name: "vm-c"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000003"); reply.Body != (terminalproto.VMMakeResult{}) {
		t.Fatal(reply.Body)
	}
}

// Work that is too slow is told to stop before the controller is told it
// timed out: what it made is its own to remove, and nobody else would.
func TestASlowVMMakeIsToldToStopBeforeItTimesOut(t *testing.T) {
	answerAfter, stopBefore := vmMakeAnswerAfter, vmMakeStopBefore
	vmMakeAnswerAfter, vmMakeStopBefore = 600*time.Millisecond, 400*time.Millisecond
	t.Cleanup(func() { vmMakeAnswerAfter, vmMakeStopBefore = answerAfter, stopBefore })
	// It answers what it did when told to stop, which is what the controller hears.
	h := holdVM(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "vm-a did not answer."})
	handle, got, _ := browseConnector(t, vmFeatures, h.uses)
	if err := handle(t.Context(), message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	if reply := next(t, got, "vm-request-0000001"); reply.Body != h.result {
		t.Fatal(reply.Body)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.ended) != 1 || !errors.Is(h.ended[0], context.DeadlineExceeded) {
		t.Fatal("the work was not told to stop:", h.ended)
	}
}

// The work is the connection's: when the connection ends, the work is told,
// which is how a VM nobody is waiting for gets removed. Nothing is answered.
func TestAVMMakeEndsWithItsConnection(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	handle, got, _ := browseConnector(t, vmFeatures, h.uses)
	ctx, cancel := context.WithCancel(t.Context())
	if err := handle(ctx, message("vm-request-0000001", &terminalproto.VMMake{Name: "vm-a"})); err != nil {
		t.Fatal(err)
	}
	waitVM(t, h)
	cancel()
	deadline := time.Now().Add(10 * time.Second)
	for {
		h.mu.Lock()
		ended := append([]error(nil), h.ended...)
		h.mu.Unlock()
		if len(ended) == 1 {
			if !errors.Is(ended[0], context.Canceled) {
				t.Fatal("the work ended for another reason:", ended[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the work was not told its connection ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case reply := <-got:
		t.Fatalf("answered on a connection that ended: %+v", reply.Body)
	case <-time.After(100 * time.Millisecond):
	}
}
