package terminalbroker

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestProjectWorkIsForwardedExactlyAndNeedsTheCapability(t *testing.T) {
	if ProjectWorkCallTimeout.Seconds() != 30 {
		t.Fatal(ProjectWorkCallTimeout)
	}
	caps := vmEndCapabilities()
	caps.ProjectWork = true
	f := browseFixture(t, caps)
	req := terminalproto.ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "reet/vm-a"}
	refusal := terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeFailed, Detail: "The work does not merge cleanly into main. Merge reet/vm-a yourself."}
	for _, want := range []terminalproto.ProjectWorkResult{{}, refusal} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return want })
		got, err := f.b.ProjectWork(t.Context(), f.uid, f.agent, req)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if sent := f.sentRequests(); len(sent) != 2 || !reflect.DeepEqual(sent[0], req) {
		t.Fatalf("sent %+v", sent)
	}
	if _, err := f.b.ProjectWork(t.Context(), f.uid, f.agent, terminalproto.ProjectWork{Action: "merge", Dir: "/home/a/site", Branch: "main"}); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("another branch: %v", err)
	}
	// A machine that ends VMs and runs a reet from before this request.
	old := browseFixture(t, vmEndCapabilities())
	if _, err := old.b.ProjectWork(t.Context(), old.uid, old.agent, req); !errors.Is(err, ErrProjectWorkUnsupported) {
		t.Fatalf("err = %v, want unsupported", err)
	}
	if len(old.sentRequests()) != 0 || len(f.sentRequests()) != 2 {
		t.Fatal("something was sent that should not have been")
	}
}
