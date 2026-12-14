package store

import (
	"strings"
	"testing"
	"time"
)

// vmUnder enrols a machine named studio by code and one VM under it. Both
// follow the library on the current skills protocol and were seen at reportT0,
// so every count of machines that follow would take the VM if it took VMs.
func vmUnder(t *testing.T, s *Store, uid int64) (host, vm SyncAgent) {
	t.Helper()
	future := time.Now().Add(15 * time.Minute).UnixMilli()
	if err := s.CreateEnrolCode(uid, "host-code", future, 20); err != nil {
		t.Fatal(err)
	}
	_, host, _, _, err := s.EnrolWithCode("host-code", "studio", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE sync_agents SET skill_policy='legacy',skills_protocol=2,last_seen=? WHERE id=?`, reportT0.UnixMilli(), host.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateVMEnrolCode(uid, host.ID, "vm-1", "vm-code", future, 8); err != nil {
		t.Fatal(err)
	}
	if _, vm, _, _, err = s.EnrolWithCode("vm-code", "guest", "test", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE sync_agents SET skills_protocol=2,last_seen=? WHERE id=?`, reportT0.UnixMilli(), vm.ID); err != nil {
		t.Fatal(err)
	}
	return host, vm
}

func TestAVMIsLeftOutOfWhereMachinesAreListed(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := savedWrittenSkill(t, s, uid, "demo", false)
	d := itemDigest(t, s, uid, item.id)
	host, vm := vmUnder(t, s, uid)
	if vm.ParentID != host.ID || vm.SkillPolicy != SkillPolicyLegacy {
		t.Fatalf("the VM: %+v", vm)
	}
	unknown := SkillReportEntry{Folder: "~/.claude/skills", Name: "cq", State: "unknown", Digest: "d1"}
	reportOf(t, s, uid, host.ID, reportT0, installedAt("demo", d))
	reportOf(t, s, uid, vm.ID, reportT0, installedAt("demo", d), unknown)

	if got, _ := s.SyncAgentsFor(uid); len(got) != 1 || got[0].ID != host.ID {
		t.Errorf("machines: %+v", got)
	}
	if got, _ := s.SyncAgentsWithVMsFor(uid); len(got) != 2 {
		t.Errorf("machines and VMs: %+v", got)
	}
	if got, err := s.SyncMachinesFor(uid, reportT0); err != nil || len(got) != 1 || got[0].AgentID != host.ID {
		t.Errorf("the Sync page's machines: %+v %v", got, err)
	}
	if fleet, _ := s.ContextFleetFor(uid); fleet.Machines != 1 {
		t.Errorf("Context counts %d machines", fleet.Machines)
	}
	if page, err := s.SkillsPageFor(uid, SkillActive, reportT0); err != nil || page.Machines != 1 || len(page.NewOnMachines) != 0 {
		t.Errorf("the Skills page: %d machines, new %+v, %v", page.Machines, page.NewOnMachines, err)
	}
	if got, _ := s.FenceMachines(); len(got) != 1 || got[0].ID != host.ID {
		t.Errorf("the fence's machines: %+v", got)
	}
	if !s.MachineReportsDiskPressure(uid, host.ID) || s.MachineReportsDiskPressure(uid, vm.ID) {
		t.Error("disk pressure is recorded for a machine and not for a VM")
	}
	if got, _ := s.NewOnMachinesFor(uid); len(got) != 0 {
		t.Errorf("a skill only a VM has is offered as new: %+v", got)
	}
	h := healthOf(t, s, uid, item.id, reportT0)
	if h.Total != 1 || strings.Contains(strings.Join(h.Hosts, " "), "vm-1") {
		t.Errorf("skill health counts %d machines, hosts %v", h.Total, h.Hosts)
	}
	for _, m := range h.Machines {
		if m.Host != "studio" {
			t.Errorf("skill health names %q", m.Host)
		}
	}
	saved, err := s.SaveSetupFor(uid, "work", SetupBatchSource{Host: "studio"}, []byte(`[]`), []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetSavedSetupForNewMachinesFor(uid, saved.ID, true); err != nil {
		t.Fatal(err)
	}
	list, _ := s.SavedSetupsFor(uid)
	if len(list) != 1 || len(list[0].NewMachines) != 1 || list[0].NewMachines[0].AgentID != host.ID {
		t.Errorf("a saved setup's new machines: %+v", list)
	}
}

func TestADeletedSkillIsForgottenWithoutItsVMsConfirming(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := savedWrittenSkill(t, s, uid, "demo", false)
	d := itemDigest(t, s, uid, item.id)
	host, vm := vmUnder(t, s, uid)
	reportOf(t, s, uid, host.ID, reportT0, installedAt("demo", d))
	reportOf(t, s, uid, vm.ID, reportT0, installedAt("demo", d))
	if err := s.DeleteSkillsFor(uid, []string{item.id}, false, reportT0); err != nil {
		t.Fatal(err)
	}
	// Only the VM confirms: that is not every machine.
	reportOf(t, s, uid, vm.ID, reportT0.Add(time.Minute))
	if r := skillRemovals(t, s, uid); r["demo"].Reason != "deleted" {
		t.Fatalf("a VM's confirmation alone forgot the name: %+v", r)
	}
	// The host confirms: every machine has, whatever a VM says.
	reportOf(t, s, uid, vm.ID, reportT0.Add(2*time.Minute), installedAt("demo", d))
	reportOf(t, s, uid, host.ID, reportT0.Add(3*time.Minute))
	if r := skillRemovals(t, s, uid); len(r) != 0 {
		t.Fatalf("the host confirmed and the name stayed: %+v", r)
	}
}
