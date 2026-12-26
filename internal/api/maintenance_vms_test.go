package api

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const aDay = 24 * time.Hour

// swept runs the scheduled clean-ups as they would run on that day from now, and answers what the microVMs' did last.
func (f *browseAPI) swept(t *testing.T, day int) sweepSummary {
	t.Helper()
	f.srv.s.runScheduledMaintenance(time.Now().Add(time.Duration(day) * aDay))
	last := f.srv.s.lastSweep(maintVMs)
	if last == nil {
		t.Fatal("it never ran")
	}
	last.At = 0
	return *last
}

// A VM shut down with its work before finished ones were destroyed is the net's: counted at its first run, and
// destroyed once nothing has used it for a week, whether or not the worktrees are cleaned up too.
func TestTheScheduledCleanUpDestroysAVMThatWasLeft(t *testing.T) {
	f, vm, p := keptVM(t, vmEndCaps())
	if code, _, raw := f.browser().do(t, f.cookie, "PUT", "/api/v2/maintenance/worktrees", `{"enabled":false}`); code != 200 {
		t.Fatal(code, raw)
	}
	if got := f.swept(t, 0); got != (sweepSummary{}) {
		t.Fatalf("a VM used today: %+v", got)
	}
	if got := f.swept(t, 6); got != (sweepSummary{}) {
		t.Fatalf("a VM used this week: %+v", got)
	}
	if got := f.swept(t, 8); got != (sweepSummary{Removed: 1}) {
		t.Fatalf("a VM nothing has used for a week: %+v", got)
	}
	if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1"}) {
		t.Fatalf("the host was asked %+v", sent)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err == nil || len(f.enrolled(t)) != 1 {
		t.Fatal("the VM or its project is still there")
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-destroy"); len(rows) != 1 || rows[0]["agent"] != vm.ID {
		t.Fatalf("the record of it: %v", rows)
	}
}

// One that was due before there was such a task is said first and destroyed a run later: its disk was promised.
func TestTheFirstScheduledCleanUpOnlyCounts(t *testing.T) {
	f, _, _ := keptVM(t, vmEndCaps())
	if got := f.swept(t, 30); got != (sweepSummary{Due: 1}) || len(f.vmEndsSent()) != 0 {
		t.Fatalf("the first run: %+v, asked %+v", got, f.vmEndsSent())
	}
	if got := f.swept(t, 30); got != (sweepSummary{Due: 1}) {
		t.Fatalf("again before its interval: %+v", got)
	}
	if got := f.swept(t, 31); got != (sweepSummary{Removed: 1}) {
		t.Fatalf("the next run: %+v", got)
	}
}

// One a person started again has nothing newer to its name than before, and still gets its wait for a session to begin.
func TestTheScheduledCleanUpLeavesAVMThatWasJustStartedAgain(t *testing.T) {
	f, vm, _ := keptVM(t, vmEndCaps())
	f.swept(t, 0)
	if err := f.st.ClearVMKept(f.uid, vm.ID); err != nil {
		t.Fatal(err)
	}
	f.srv.s.vmStartedAgain(f.uid, vm.ID, time.Now().Add(30*aDay))
	if got := f.swept(t, 30); got != (sweepSummary{}) || len(f.vmEndsSent()) != 0 {
		t.Fatalf("just started: %+v, asked %+v", got, f.vmEndsSent())
	}
	if got := f.swept(t, 31); got != (sweepSummary{Removed: 1}) {
		t.Fatalf("a day later, still unused: %+v", got)
	}
}

// A pipeline that can still be tried again in its VM keeps the disk: a run that comes before the look has shut the VM
// down leaves it, however long ago it was last used, and its week starts when it is shut down.
func TestTheScheduledCleanUpLeavesAVMToBeShutDownForAnotherTry(t *testing.T) {
	for name, state := range map[string][2]string{"failed": {"started", "failed"}, "left unstarted by a stop": {"stopped", "starting"}} {
		t.Run(name, func(t *testing.T) {
			f, vm, _, o := vmToRetry(t, terminalproto.VMEndResult{DiskBytes: 1 << 30})
			if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
				o.State, o.Sessions[0].State = state[0], state[1]
				return true
			}); err != nil {
				t.Fatal(err)
			}
			f.writes(t, `UPDATE folder_projects SET created_at=?`, time.Now().Add(-8*aDay).UnixMilli())
			f.swept(t, -2) // the first run only counts
			f.srv.s.sweepTemporaryProjects(time.Now())
			f.srv.s.sweepTemporaryProjects(time.Now().Add(2 * time5))
			f.srv.s.runScheduledMaintenance(time.Now().Add(2 * time5))
			if got := *f.srv.s.lastSweep(maintVMs); got.Removed+got.Failed != 0 || len(f.vmEndsSent()) != 0 {
				t.Fatalf("before it was shut down: %+v, asked %+v", got, f.vmEndsSent())
			}
			f.srv.s.sweepTemporaryProjects(time.Now().Add(temporaryGrace))
			if sent := f.vmEndsSent(); len(sent) != 1 || sent[0] != (terminalproto.VMEnd{Name: "vm-1", Keep: true}) {
				t.Fatalf("the look asked %+v", sent)
			}
			f.peers[vm.ID].Close()
			<-f.peers[vm.ID].Done()
			if got := f.swept(t, 6); got != (sweepSummary{}) || len(f.vmEndsSent()) != 1 {
				t.Fatalf("six days after it was shut down: %+v, asked %+v", got, f.vmEndsSent())
			}
			if got := f.swept(t, 8); got != (sweepSummary{Removed: 1}) || len(f.enrolled(t)) != 1 {
				t.Fatalf("eight days after: %+v, asked %+v", got, f.vmEndsSent())
			}
		})
	}
}

// The list's Destroy takes only a VM nothing uses at that moment, whatever the page last read. Machines' own Destroy,
// which says how many sessions run there first, still takes one in use.
func TestDestroyingAnUnusedVMLeavesOneThatCameIntoUse(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
	f.openSession(t, vm.ID, browseTestHome, terminalproto.Running, "")
	destroy := func(body string) (int, map[string]any) {
		code, out, _ := f.browser().do(t, f.cookie, "PATCH", "/api/v2/sync/agents", `{"id":"`+vm.ID+`","action":"destroy"`+body+`}`)
		return code, out
	}
	if code, out := destroy(`,"unused":true`); code != 409 || out["error"] != "It came into use, so it was left. 1 session is running in it." || len(f.vmEndsSent()) != 0 {
		t.Fatal(code, out, f.vmEndsSent())
	}
	if code, out := destroy(""); code != 200 || len(f.vmEndsSent()) != 1 {
		t.Fatal(code, out, f.vmEndsSent())
	}
}

func TestTheScheduledCleanUpLeavesWhatIsNotItsToEnd(t *testing.T) {
	copied := func(t *testing.T) (*browseAPI, store.SyncAgent, store.FolderProject) {
		f, vm, _, p := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
		if err := f.st.MarkVMKept(f.uid, vm.ID, "It did not come back.", 0, time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
		return f, vm, p
	}
	kept := func(t *testing.T) (*browseAPI, store.SyncAgent, store.FolderProject) { return keptVM(t, vmEndCaps()) }
	for name, c := range map[string]struct {
		vm     func(*testing.T) (*browseAPI, store.SyncAgent, store.FolderProject)
		change func(*testing.T, *browseAPI, store.SyncAgent, store.FolderProject)
		want   sweepSummary
	}{
		"in use": {kept, func(t *testing.T, f *browseAPI, vm store.SyncAgent, _ store.FolderProject) {
			f.openSession(t, vm.ID, browseTestHome+"/elsewhere", terminalproto.Running, "")
		}, sweepSummary{}},
		"a project the person kept": {kept, func(t *testing.T, f *browseAPI, _ store.SyncAgent, p store.FolderProject) {
			if _, err := f.st.KeepFolderProjectFor(f.uid, p.ID); err != nil {
				t.Fatal(err)
			}
		}, sweepSummary{}},
		"made by hand": {kept, func(t *testing.T, f *browseAPI, _ store.SyncAgent, p store.FolderProject) {
			if err := f.st.DeleteFolderProjectFor(f.uid, p.ID, p.Version); err != nil {
				t.Fatal(err)
			}
		}, sweepSummary{}},
		"a copied folder whose work did not come back": {copied, func(*testing.T, *browseAPI, store.SyncAgent, store.FolderProject) {}, sweepSummary{}},
		"a host that is not connected": {kept, func(_ *testing.T, f *browseAPI, _ store.SyncAgent, _ store.FolderProject) {
			f.peers[f.agent].Close()
			<-f.peers[f.agent].Done()
		}, sweepSummary{Unreachable: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			f, vm, p := c.vm(t)
			c.change(t, f, vm, p)
			f.swept(t, 0)
			if got := f.swept(t, 60); got != c.want || len(f.vmEndsSent()) != 0 {
				t.Fatalf("%+v, asked %+v", got, f.vmEndsSent())
			}
		})
	}
	t.Run("turned off", func(t *testing.T) {
		f, _, _ := keptVM(t, vmEndCaps())
		f.swept(t, 0)
		if code, out, raw := f.browser().do(t, f.cookie, "PUT", "/api/v2/maintenance/vms", `{"enabled":false}`); code != 200 || out["vms"].(map[string]any)["enabled"] != false || out["worktrees"].(map[string]any)["enabled"] != true {
			t.Fatal(code, raw)
		}
		if got := f.swept(t, 60); got != (sweepSummary{}) {
			t.Fatalf("%+v", got)
		}
	})
}

// The list a person cleans up from has every VM there is, what uses it and why it stays, the longest unused first.
func TestEveryVMIsListedWithWhatUsesItAndWhyItStays(t *testing.T) {
	f, shut, _ := keptVM(t, vmEndCaps())
	used := f.addVM(t, f.agent, "vm-2")
	f.connect(t, used.ID, cloneRemoveCaps())
	f.openSession(t, used.ID, browseTestHome, terminalproto.Running, "")
	byHand := f.addVM(t, f.agent, "vm-3")
	gone := f.addVM(t, f.agent, "vm-4")
	f.connect(t, gone.ID, cloneRemoveCaps())
	f.openSession(t, gone.ID, browseTestHome, terminalproto.Ended, "")
	if err := f.st.MarkVMGone(f.uid, gone.ID); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.browser().do(t, f.cookie, "GET", "/api/v2/maintenance/vms", nil)
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 3 {
		t.Fatal(code, raw)
	}
	byID := map[string]map[string]any{}
	for _, item := range items {
		byID[item.(map[string]any)["id"].(string)] = item.(map[string]any)
	}
	if first := items[0].(map[string]any); first["id"] != byHand.ID || first["lastUsed"] != 0.0 {
		t.Errorf("the first: %v", first)
	}
	for id, want := range map[string]map[string]any{
		shut.ID:   {"name": "vm-1", "host": "studio", "hostId": f.agent, "state": "off", "usedBy": "", "because": vmKeptBecause, "automatic": true, "diskBytes": float64(1 << 30)},
		used.ID:   {"name": "vm-2", "state": "running", "usedBy": "1 session is running in it.", "because": "", "automatic": false},
		byHand.ID: {"name": "vm-3", "state": "away", "usedBy": "", "because": "It belongs to no start or pipeline, so only you remove it.", "automatic": false},
	} {
		for field, value := range want {
			if byID[id][field] != value {
				t.Errorf("%v: %s is %v, not %v", want["name"], field, byID[id][field], value)
			}
		}
	}
}
