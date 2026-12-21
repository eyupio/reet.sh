package api

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// vmTemplateCaps is a host with VMs on that makes its template again for its controller.
func vmTemplateCaps(again bool) terminalproto.Capabilities {
	caps := vmEndCaps()
	caps.VMHost = &terminalproto.VMHost{MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, Agents: []string{"claude"}, Lacks: []string{"codex"}}
	caps.VMTemplate = again
	if !again {
		caps.VMHost.Agents, caps.VMHost.Lacks = nil, nil
	}
	return caps
}

func TestAMachineIsAskedToMakeItsTemplateAgain(t *testing.T) {
	f := vmDestroyFixture(t, vmTemplateCaps(true))
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMTemplateResult{} })
	code, out := f.control(t, f.agent, "template")
	if code != 200 {
		t.Fatal(code, out)
	}
	sent := 0
	for _, body := range f.sentRequests() {
		if _, ok := body.(terminalproto.VMTemplate); ok {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("the host was asked %+v", f.sentRequests())
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-template"); len(rows) != 1 || rows[0]["host"] != "studio" || rows[0]["agent"] != f.agent {
		t.Fatalf("the record of it: %v", rows)
	}
	// What the machine says, it says in its words.
	setup := "Its template was made with a --setup script, which reet keeps no copy of, so it is not made again from here. On the machine, run reet agent vm prepare --setup FILE."
	cannot := "studio cannot make its template again from here: its reet is from before this, VMs are off on it, or terminal access is off. Run reet agent vm prepare on it."
	for result, want := range map[terminalproto.VMTemplateResult]string{
		{Reason: terminalproto.VMMakeFailed, Detail: setup}: setup,
		{Reason: terminalproto.VMMakeDenied}:                cannot,
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return result })
		if code, out := f.control(t, f.agent, "template"); code != 409 || out["error"] != want {
			t.Fatal(result, code, out)
		}
	}
	if code, out := f.control(t, "no-such-machine", "template"); code != 400 || out["error"] != "Only a machine that hosts VMs has a template to make again." {
		t.Fatal(code, out)
	}
}

func TestAMachineFromBeforeIsNotAskedToMakeItsTemplateAgain(t *testing.T) {
	f := vmDestroyFixture(t, vmTemplateCaps(false))
	code, out := f.control(t, f.agent, "template")
	if code != 409 || out["error"] != "studio cannot make its template again from here: its reet is from before this, VMs are off on it, or terminal access is off. Run reet agent vm prepare on it." || len(f.sentRequests()) != 0 {
		t.Fatal(code, out, f.sentRequests())
	}
}
