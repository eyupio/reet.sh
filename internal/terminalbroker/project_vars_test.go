package terminalbroker

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const varMarker = "reet-marker-7f3a9c21d4"

func projectVarsCapabilities() terminalproto.Capabilities {
	caps := browseCapabilities()
	caps.ProjectVars = true
	return caps
}

func aProjectVar() terminalproto.ProjectVars {
	return terminalproto.ProjectVars{Project: ID(), Name: "OWTON_TOKEN", Value: varMarker, Routes: []string{"owton.io"}}
}

func TestSetProjectVarsIsForwardedExactlyAndNeedsTheCapability(t *testing.T) {
	f := browseFixture(t, projectVarsCapabilities())
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.ProjectVarsResult{} })
	req := aProjectVar()
	got, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, req)
	if err != nil || got != (terminalproto.ProjectVarsResult{}) {
		t.Fatal(got, err)
	}
	if sent := f.sentRequests(); len(sent) != 1 || !reflect.DeepEqual(sent[0], req) {
		t.Fatalf("not forwarded exactly: %v", sent)
	}
	if err := f.b.ProjectVarsReady(f.uid, f.agent); err != nil {
		t.Fatal("ready:", err)
	}
	if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, terminalproto.ProjectVars{Project: ID(), Name: "lower", Value: varMarker, Real: true}); !errors.Is(err, terminalproto.ErrInvalid) || strings.Contains(err.Error(), varMarker) {
		t.Fatalf("a bad name: %v", err)
	}

	refused := func(what string, f *browsePeer, want error) {
		t.Helper()
		before := len(f.sentRequests())
		if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, req); !errors.Is(err, want) || Unheard(err) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		if err := f.b.ProjectVarsReady(f.uid, f.agent); !errors.Is(err, want) {
			t.Errorf("%s, asked whether it is ready: %v, want %v", what, err, want)
		}
		if len(f.sentRequests()) != before {
			t.Errorf("%s: it was sent all the same", what)
		}
	}
	refused("an older reet", browseFixture(t, browseCapabilities()), ErrProjectVarsUnsupported)
	f.peer.Capabilities(false)
	refused("terminal access off", f, ErrProjectVarsOff)
	f.peer.Close()
	refused("offline", f, ErrOffline)
}

func TestSetProjectVarsReturnsTheMachinesRefusal(t *testing.T) {
	f := browseFixture(t, projectVarsCapabilities())
	for _, want := range []terminalproto.ProjectVarsResult{
		{Reason: terminalproto.VMMakeBusy}, {Reason: terminalproto.VMMakeDenied},
		{Reason: terminalproto.VMMakeFailed, Detail: "A project holds at most 16 variables."},
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return want })
		if got, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, aProjectVar()); err != nil || got != want {
			t.Fatalf("%s: %+v %v", want.Reason, got, err)
		}
	}
	// A machine says denied for locked to a controller from before the lock.
	for _, code := range []terminalproto.ResultCode{terminalproto.Locked, terminalproto.Denied} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.Result{Code: code} })
		if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, aProjectVar()); !errors.Is(err, ErrLocked) || Unheard(err) {
			t.Fatalf("%s: %v, want locked", code, err)
		}
	}
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
	if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, aProjectVar()); !Unheard(err) {
		t.Fatalf("an answer to another question: %v", err)
	}
}

// Whatever ends the wait once the message has gone, what the machine did is not known.
func TestALostProjectVarsReplyIsUnheard(t *testing.T) {
	ordinary := ProjectVarsCallTimeout
	ProjectVarsCallTimeout = 50 * time.Millisecond
	t.Cleanup(func() { ProjectVarsCallTimeout = ordinary })
	f := browseFixture(t, projectVarsCapabilities())
	if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, aProjectVar()); !Unheard(err) {
		t.Fatalf("no answer in time: %v", err)
	}
	ProjectVarsCallTimeout = 5 * time.Second
	stopped, stop := context.WithCancel(t.Context())
	f.answering(func(terminalproto.Body) terminalproto.Body { stop(); return nil })
	if _, err := f.b.SetProjectVars(stopped, f.uid, f.agent, aProjectVar()); !Unheard(err) {
		t.Fatalf("the caller stopped waiting: %v", err)
	}
	// The late answer costs the machine nothing.
	late := f.heldReplies()[0]
	late.Body = terminalproto.ProjectVarsResult{}
	if err := f.deliver(late); err != nil {
		t.Fatal("a late answer was refused:", err)
	}
	// deliver fails to encode this, as a connection that breaks in the middle of a send would.
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.ProjectVarsResult{Detail: "a detail without a reason"}
	})
	if _, err := f.b.SetProjectVars(t.Context(), f.uid, f.agent, aProjectVar()); !Unheard(err) {
		t.Fatalf("a send that failed part way: %v", err)
	}
}
