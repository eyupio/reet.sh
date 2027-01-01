package terminalbroker

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmVarsHost is a machine that makes VMs, serves saying whether it gives them variables, with the project Site, which has
// TOKEN, and a VM in the making for it.
func vmVarsHost(t *testing.T, serves bool) (*browsePeer, store.FolderProject) {
	t.Helper()
	caps := vmMakeCapabilities()
	caps.VMAgain, caps.ProjectVars, caps.ProjectVarsStart, caps.ProjectVarsVM = true, true, true, serves
	f := browseFixture(t, caps)
	site, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/srv/site", Name: "Site", IsRepo: true, Origin: "acme/site"})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(f.st.VMMaking(f.uid, f.agent, "vm-1", site.ID, ""),
		f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: site.ID, Host: f.agent, Name: "TOKEN", Real: true, SetAt: 1})); err != nil {
		t.Fatal(err)
	}
	return f, site
}

func TestAVMIsGivenWhatItsProjectListsOnceTheRemovedOnesAreGone(t *testing.T) {
	f, site := vmVarsHost(t, true)
	if err := f.st.RemovingProjectVariablesFor(f.uid, site.ID, "", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	fails := errors.New("still there")
	f.b.OnProjectStart(func(context.Context, int64, string, string) error { return fails })
	for what, from := range map[string][2]string{"by its project": {site.ID, ""}, "by its repository": {"", "acme/site"}} {
		if _, _, err := f.b.VMVars(t.Context(), f.uid, f.agent, from[0], from[1]); !errors.Is(err, fails) {
			t.Errorf("%s: %v", what, err)
		}
	}
	f.b.OnProjectStart(func(_ context.Context, uid int64, project, agent string) error {
		if uid != f.uid || project != site.ID || agent != f.agent {
			t.Error("asked for", uid, project, agent)
		}
		return errors.Join(f.st.ForgetProjectVariableFor(uid, project, agent, "TOKEN"),
			f.st.SaveProjectVariableFor(uid, store.ProjectVariable{ProjectID: project, Host: agent, Name: "LATER", Real: true, SetAt: 2}))
	})
	if project, names, err := f.b.VMVars(t.Context(), f.uid, f.agent, site.ID, ""); err != nil || project != site.ID || names != "LATER" {
		t.Error(project, names, err)
	}
	if project, names, err := f.b.VMVars(t.Context(), f.uid, f.agent, "gone", ""); err != nil || project != "" || names != "" {
		t.Error("a project that is gone:", project, names, err)
	}
}

func TestAMachineTooOldToGiveAVMVarsIsNotAsked(t *testing.T) {
	f, site := vmVarsHost(t, false)
	const want = "studio's reet is too old to give a microVM Site's variables. Update it."
	_, _, err := f.b.VMVars(t.Context(), f.uid, f.agent, site.ID, "")
	if err == nil || err.Error() != want {
		t.Error(err)
	}
	if _, err = f.b.MakeVM(t.Context(), f.uid, f.agent, terminalproto.VMMake{Name: "vm-1", Project: site.ID, VarNames: "TOKEN"}); err == nil || err.Error() != want || len(f.sentRequests()) != 0 {
		t.Errorf("%v, sent %+v", err, f.sentRequests())
	}
	// One that is away is not one that is too old.
	f.peer.Close()
	<-f.peer.Done()
	if _, _, err := f.b.VMVars(t.Context(), f.uid, f.agent, site.ID, ""); !errors.Is(err, ErrOffline) {
		t.Error(err)
	}
}

// What a VM was asked to start with is on record while nothing says that it was not.
func TestAVMIsOnRecordUnlessItSurelyDidNotStart(t *testing.T) {
	for reason, listed := range map[terminalproto.VMMakeReason]bool{
		"": true, terminalproto.VMMakeTimedOut: true,
		terminalproto.VMMakeBusy: false, terminalproto.VMMakeDenied: false,
		// It may say that the VM started and could not be shut down again.
		terminalproto.VMMakeFailed: true,
	} {
		f, site := vmVarsHost(t, true)
		req := terminalproto.VMMake{Name: "vm-1", Project: site.ID, VarNames: "TOKEN"}
		reply := terminalproto.VMMakeResult{Reason: reason}
		if reason == terminalproto.VMMakeFailed {
			reply.Detail = "vm-1 started and did not take its project's variables. It could not be shut down again: busy"
		}
		f.answering(func(terminalproto.Body) terminalproto.Body { return reply })
		if got, err := f.b.MakeVM(t.Context(), f.uid, f.agent, req); err != nil || got != reply {
			t.Fatal(got, err)
		}
		if sent := f.sentRequests(); len(sent) != 1 || !reflect.DeepEqual(sent[0], req) {
			t.Errorf("sent %+v", sent)
		}
		if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: site.ID, Host: f.agent, Name: "TOKEN", Real: true, SetAt: 2}); err != nil {
			t.Fatal(err)
		}
		held, err := f.st.VMsHoldingOldVariablesFor(f.uid, site.ID)
		if err != nil || (len(held) == 1) != listed || listed && !strings.HasSuffix(held[0].ID, "/vm-1") {
			t.Errorf("%q: listed %+v, %v", reason, held, err)
		}
	}
}

// However many variables there are to delete, the wait for them is one.
func TestTheRemovalsBeforeAVMHaveOneDeadline(t *testing.T) {
	f, site := vmVarsHost(t, true)
	f.b.OnProjectStart(func(ctx context.Context, _ int64, _, _ string) error {
		if at, ok := ctx.Deadline(); !ok || time.Until(at) > ProjectVarsCallTimeout {
			t.Error("deadline", at, ok)
		}
		return nil
	})
	if _, _, err := f.b.VMVars(t.Context(), f.uid, f.agent, site.ID, ""); err != nil {
		t.Fatal(err)
	}
}
