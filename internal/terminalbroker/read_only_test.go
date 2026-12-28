package terminalbroker

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Work asked for while an account could change its machines may come to send after the account became a viewer.
func TestAViewersMachinesAreSentNoChange(t *testing.T) {
	caps := vmMakeCapabilities()
	caps.RepoClone, caps.SetupRead, caps.SetupApply, caps.SetupRollback = true, true, true, true
	f := browseFixture(t, caps)
	if err := f.st.UpdateUserRole(f.uid, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-a41f"}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("a VM: %v", err)
	}
	if _, err := f.b.CloneRepo(t.Context(), f.uid, f.agent, terminalproto.RepoClone{Owner: "acme", Repo: "site"}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("a clone: %v", err)
	}
	for _, op := range []string{terminalproto.SetupOpApply, terminalproto.SetupOpRollback} {
		if _, err := f.b.SetupFleet(t.Context(), f.uid, f.agent, terminalproto.SetupFleet{Op: op}); !errors.Is(err, ErrNotSent) {
			t.Errorf("setup %s: %v", op, err)
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Errorf("sent %+v", sent)
	}

	a := applyFixture(t)
	if err := a.b.st.UpdateUserRole(a.uid, "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.b.SoftwareApply(t.Context(), a.uid, a.agent, reviewedApply()); !errors.Is(err, ErrNotSent) || a.sentCount() != 0 {
		t.Errorf("software: %v, sent %d", err, a.sentCount())
	}
}
