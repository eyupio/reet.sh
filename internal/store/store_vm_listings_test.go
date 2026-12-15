package store

import (
	"errors"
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
	if h.Total != 1 {
		t.Errorf("skill health counts %d machines", h.Total)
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

func TestAVMsSkillModeIsItsHosts(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	if _, err := s.db.Exec(`UPDATE sync_agents SET skill_policy=? WHERE user_id=?`, SkillPolicyScan, uid); err != nil {
		t.Fatal(err)
	}
	mode := func(id string) SkillPolicy {
		t.Helper()
		p, err := machineSkillPolicy(s.db, uid, id)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := s.SetMachineSkillPolicyFor(uid, vm.ID, SkillPolicyScan, SkillPolicyBackup); !errors.Is(err, ErrVMSetting) || mode(vm.ID) != SkillPolicyScan {
		t.Fatalf("a VM's own mode: %v, now %s", err, mode(vm.ID))
	}
	if err := s.SetMachineSkillPolicyFor(uid, host.ID, SkillPolicyScan, SkillPolicyBackup); err != nil {
		t.Fatal(err)
	}
	if mode(host.ID) != SkillPolicyBackup || mode(vm.ID) != SkillPolicyBackup {
		t.Fatalf("after the host's change: host %s, VM %s", mode(host.ID), mode(vm.ID))
	}
}

func TestAVMsNameIsNotMergedAndFollowsItsHost(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	named := func(id string) string {
		t.Helper()
		var h string
		if err := s.db.QueryRow(`SELECT host FROM sync_agents WHERE id=?`, id).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	var refused MergeRefused
	for _, pair := range [][2]string{{"vm-1.studio", "other"}, {"other", "vm-1.studio"}} {
		if err := s.MergeMachinesFor(uid, pair[0], pair[1]); !errors.As(err, &refused) || !strings.Contains(err.Error(), "is a VM") {
			t.Errorf("merging %s into %s: %v", pair[0], pair[1], err)
		}
	}
	if named(vm.ID) != "vm-1.studio" || named(host.ID) != "studio" {
		t.Fatalf("a refused merge renamed something: %s, %s", named(host.ID), named(vm.ID))
	}
	if err := s.MergeMachinesFor(uid, "studio", "workshop"); err != nil {
		t.Fatal(err)
	}
	if named(host.ID) != "workshop" || named(vm.ID) != "vm-1.workshop" {
		t.Fatalf("after renaming the host: %s, %s", named(host.ID), named(vm.ID))
	}
	if vms, _ := s.VMsOf(uid, host.ID); len(vms) != 1 || vms[0].ID != vm.ID {
		t.Fatalf("the renamed host's VMs: %+v", vms)
	}
}

func TestAVMIsNotAMemberOfASoftwareBatch(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	batch, _, err := s.CreateSoftwareBatchFor(uid, "batch_request_0001", "opencode", []SoftwareBatchMemberInput{pendingMember(0, host), pendingMember(1, vm)})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range batch.Members {
		if want := map[bool]string{true: SoftwareMemberExcluded, false: SoftwareMemberPending}[m.AgentID == vm.ID]; m.State != want {
			t.Errorf("%s is %s (%s), want %s", m.Host, m.State, m.Code, want)
		}
	}
	// A VM is not a machine a Core addition can be asked for.
	if _, err := s.RequestCoreAddBatchFor(uid, vm.ID, CoreAddBatchRequest{}, reportT0); !errors.Is(err, ErrRemoteNotFound) {
		t.Errorf("a Core addition for a VM: %v", err)
	}
	// Nor one whose earlier version can be put back, however well formed the request.
	if _, err := s.RequestCoreRestoreFor(uid, vm.ID, CoreRestoreRequest{UpdateID: "AAAA", Name: "helper",
		Revision: strings.Repeat("a", 32), FromRevision: strings.Repeat("b", 32), Version: 1, ReportedAt: 1}, reportT0); !errors.Is(err, ErrRemoteNotFound) {
		t.Errorf("a restore for a VM: %v", err)
	}
}

// A skill edited inside a VM is not offered as the version to use, and asking
// for it by hand makes nothing: a VM has no machine card to gain.
func TestAVMsEditIsNotOfferedAsTheVersionToUse(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	item := savedWrittenSkill(t, s, uid, "demo", false)
	_, vm := vmUnder(t, s, uid)
	reportOf(t, s, uid, vm.ID, reportT0, SkillReportEntry{Folder: "~/.claude/skills", Name: "demo", State: "edited", Digest: itemDigest(t, s, uid, item.id), Backup: "~/.claude/skills.backups/2027-01-15-demo"})
	if got, err := s.SkillBackupsFor(uid, "", reportT0); err != nil || len(got) != 0 {
		t.Errorf("backups offered: %+v %v", got, err)
	}
	page, err := s.SkillsPageFor(uid, SkillActive, reportT0)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range page.Skills {
		if row.EditedOn != nil {
			t.Errorf("%s is offered from %+v", row.Name, row.EditedOn)
		}
	}
	if _, err := s.RequestSkillUseVersionFor(uid, item.id, vm.ID, reportT0); !errors.Is(err, ErrSkillMachineMissing) {
		t.Errorf("using a VM's version: %v", err)
	}
	var environments int
	if err := s.db.QueryRow(`SELECT count(*) FROM environments WHERE user_id=?`, uid).Scan(&environments); err != nil || environments != 0 {
		t.Errorf("%d environments after the refusal, %v", environments, err)
	}
}

// Pausing a host stops skill work on its VMs too, and a VM made while its
// host is paused starts paused.
func TestAHostsPauseReachesItsVMs(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	paused := func(id string) bool {
		t.Helper()
		var p bool
		if err := s.db.QueryRow(`SELECT paused FROM sync_agents WHERE id=?`, id).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := s.ControlSyncAgent(uid, host.ID, "pause"); err != nil || !paused(host.ID) || !paused(vm.ID) {
		t.Fatalf("after pausing the host: %v, host %v, VM %v", err, paused(host.ID), paused(vm.ID))
	}
	if _, err := s.CreateVMEnrolCode(uid, host.ID, "vm-2", "vm-code-2", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, second, _, _, err := s.EnrolWithCode("vm-code-2", "guest", "test", "", "")
	if err != nil || !paused(second.ID) || !second.Paused {
		t.Fatalf("a VM made under a paused host: %+v %v", second, err)
	}
	if err := s.ControlSyncAgent(uid, host.ID, "resume"); err != nil || paused(host.ID) || paused(vm.ID) || paused(second.ID) {
		t.Fatalf("after resuming the host: %v", err)
	}
}

// A host is not renamed when a VM of its would take a name a machine has, or
// one that is another name for a machine: removing the VM by that name would
// remove the machine.
func TestAHostIsNotRenamedOntoAMachinesNameThroughItsVM(t *testing.T) {
	for name, take := range map[string]func(*testing.T, *Store, int64){
		"an alias": func(t *testing.T, s *Store, uid int64) {
			if _, err := s.db.Exec(`INSERT INTO machine_aliases(user_id,alias,host) VALUES(?,?,?)`, uid, "vm-1.workshop", "desk"); err != nil {
				t.Fatal(err)
			}
		},
		"an enrolled machine": func(t *testing.T, s *Store, uid int64) {
			if _, _, err := s.EnrollSyncAgentVia(uid, "vm-1.workshop", "test", "", EnrolledByCode); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			uid, _ := s.DefaultOwner()
			host, vm := vmUnder(t, s, uid)
			if _, _, err := s.EnrollSyncAgentVia(uid, "desk", "test", "", EnrolledByCode); err != nil {
				t.Fatal(err)
			}
			take(t, s, uid)
			var refused MergeRefused
			if err := s.MergeMachinesFor(uid, "studio", "workshop"); !errors.As(err, &refused) || !strings.Contains(err.Error(), "vm-1.workshop") {
				t.Fatalf("renaming the host: %v", err)
			}
			var hostName, vmName string
			if err := s.db.QueryRow(`SELECT (SELECT host FROM sync_agents WHERE id=?),(SELECT host FROM sync_agents WHERE id=?)`, host.ID, vm.ID).Scan(&hostName, &vmName); err != nil || hostName != "studio" || vmName != "vm-1.studio" {
				t.Fatalf("a refused rename left %s and %s, %v", hostName, vmName, err)
			}
		})
	}
}
