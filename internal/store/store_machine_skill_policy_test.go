package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMachineSkillPolicyExcludesNewMachineFromLegacyWorkAndCapture(t *testing.T) {
	s, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	uid, _ := s.DefaultOwner()
	a, _, err := s.EnrollSyncAgentVia(uid, "plane", "test", "", EnrolledBySession)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	if err := s.SetAgentSkillsProtocolFor(uid, a.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestSkillRetryFor(uid, a.ID, []string{"local-tool"}, at); err == nil {
		t.Fatal("scan-only retry was accepted")
	}
	for _, mode := range []SkillPolicy{SkillPolicyScan, SkillPolicyBackup, SkillPolicyCore} {
		if err := s.SetMachineSkillPolicyFor(uid, a.ID, a.SkillPolicy, mode); err != nil {
			t.Fatal(err)
		}
		a.SkillPolicy = mode
		machines, err := s.SyncMachinesFor(uid, at)
		if err != nil || len(machines) != 1 || machines[0].State != string(mode) || len(machines[0].Waiting) != 0 {
			t.Fatalf("%s: %+v / %v", mode, machines, err)
		}
		if _, err := s.CreateRemoteImportFor(uid, RemoteImportCreate{AgentID: a.ID, RequestKey: "test-request-policy", Name: "local-tool", SyncSkillID: "legacy-item"}); err != ErrRemoteImport {
			t.Fatalf("%s accepted legacy capture: %v", mode, err)
		}
	}
}

func TestAMachineCanBeSetToFollowTheLibraryAgain(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	set := func(from, to SkillPolicy) {
		t.Helper()
		if err := s.SetMachineSkillPolicyFor(uid, host.ID, from, to); err != nil {
			t.Fatalf("%s to %s: %v", from, to, err)
		}
		for _, id := range []string{host.ID, vm.ID} {
			if got, err := machineSkillPolicy(s.db, uid, id); err != nil || got != to {
				t.Fatalf("%s to %s: %s has %s / %v", from, to, id, got, err)
			}
		}
	}
	set(SkillPolicyLegacy, SkillPolicyScan)
	set(SkillPolicyScan, SkillPolicyLegacy)
	set(SkillPolicyLegacy, SkillPolicyScan)
	if err := s.SetMachineSkillPolicyFor(uid, vm.ID, SkillPolicyScan, SkillPolicyLegacy); !errors.Is(err, ErrVMSetting) {
		t.Fatalf("a VM was set by itself: %v", err)
	}
	if err := s.SetMachineSkillPolicyFor(uid, host.ID, SkillPolicyBackup, SkillPolicyLegacy); !errors.Is(err, ErrSkillPolicyChanged) {
		t.Fatalf("a stale page set the mode: %v", err)
	}
	if err := s.SetMachineSkillPolicyFor(uid, host.ID, SkillPolicyScan, "follow-library"); !errors.Is(err, ErrSkillPolicy) ||
		err.Error() != "Choose Scan only, Backup only, Follow Core or Follow library." {
		t.Fatalf("an unknown mode: %v", err)
	}
	set(SkillPolicyScan, SkillPolicyCore)
	for i, state := range []string{"waiting", "added"} {
		if _, err := s.db.Exec(`INSERT INTO skill_core_add_items(agent_id,user_id,id,position,version,reported_at,name,revision,state,expires_at) VALUES(?,?,?,?,1,1,?,'saved',?,?)`,
			host.ID, uid, state, i, state, state, now()+60000); err != nil {
			t.Fatal(err)
		}
	}
	set(SkillPolicyCore, SkillPolicyLegacy)
	got, err := s.CoreAddReceiptFor(uid, host.ID, time.Now())
	if err != nil || got == nil || got.Items[0].State != "changed" || got.Items[1].State != "added" {
		t.Fatalf("Core changes after leaving Follow Core: %+v / %v", got, err)
	}
}

func TestMachineSkillPolicyCodeEnrolAndInPlaceReplacement(t *testing.T) {
	s, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	uid, _ := s.DefaultOwner()
	issue := func(code string) {
		t.Helper()
		if err := s.CreateEnrolCode(uid, code, now()+60000, 5); err != nil {
			t.Fatal(err)
		}
	}
	issue("first")
	_, a, _, replaced, err := s.EnrolWithCode("first", "studio", "v1", "", "")
	if err != nil || replaced || a.SkillPolicy != SkillPolicyScan {
		t.Fatalf("code enrol: %+v / %t / %v", a, replaced, err)
	}
	if err := s.SetMachineSkillPolicyFor(uid, a.ID, SkillPolicyScan, SkillPolicyBackup); err != nil {
		t.Fatal(err)
	}
	issue("again")
	_, renewed, _, replaced, err := s.EnrolWithCode("again", "studio", "v2", "", a.ID)
	if err != nil || !replaced || renewed.ID != a.ID || renewed.SkillPolicy != SkillPolicyBackup {
		t.Fatalf("in-place re-enrol: %+v / %t / %v", renewed, replaced, err)
	}
}

func TestBackupOnlyStillRequiresReviewAndDoesNotAddToActiveSync(t *testing.T) {
	s, uid, a, env := observationFixture(t)
	if err := s.SetMachineSkillPolicyFor(uid, a.ID, SkillPolicyLegacy, SkillPolicyBackup); err != nil {
		t.Fatal(err)
	}
	instance := strings.Repeat("a", 48)
	if _, err := s.ClaimRemoteImportFor(uid, a.ID, instance); err != nil {
		t.Fatal(err)
	}
	r, err := s.CreateRemoteImportFor(uid, RemoteImportCreate{RequestKey: "backup_only_private_request_0001", AgentID: a.ID, EnvironmentID: env, Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	files := machineImportFixture(t).Files
	r = reviewRemote(t, s, uid, a, r, files)
	if r.State != "reviewing" || r.SyncSkillID != "" {
		t.Fatalf("backup bypassed review or joined existing sync: %+v", r)
	}
	if _, err := s.CommitRemoteImportFor(uid, a.ID, r.ID, instance, r.Preview.SourceDigest, files); err == nil {
		t.Fatal("backup was saved without review")
	}
	if _, err := s.ApproveRemoteImportFor(uid, r.ID, r.PreviewHash, nil); err != nil {
		t.Fatal(err)
	}
	if work, err := s.ClaimRemoteImportFor(uid, a.ID, instance); err != nil || work == nil || work.State != "uploading" {
		t.Fatalf("approved backup: %+v / %v", work, err)
	}
	result, err := s.CommitRemoteImportFor(uid, a.ID, r.ID, instance, r.Preview.SourceDigest, files)
	if err != nil || result.Revision.ID == "" {
		t.Fatalf("private backup: %+v / %v", result, err)
	}
	state, err := s.DesiredSkillsFor(uid, time.Now().Add(time.Hour))
	if err != nil || len(state.Active) != 0 || len(state.Remove) != 0 {
		t.Fatalf("backup affected Existing sync: %+v / %v", state, err)
	}
}

func TestBackupOnlyCanAppendToAnArchivedPrivateCopy(t *testing.T) {
	s, uid, a, first, files := remoteImportFixture(t)
	if err := s.SetMachineSkillPolicyFor(uid, a.ID, SkillPolicyLegacy, SkillPolicyBackup); err != nil {
		t.Fatal(err)
	}
	save := func(r RemoteImport) PrivateSkillResult {
		t.Helper()
		r = reviewRemote(t, s, uid, a, r, files)
		if r.State != "reviewing" {
			t.Fatalf("copy did not wait for review: %s", r.State)
		}
		if _, err := s.ApproveRemoteImportFor(uid, r.ID, r.PreviewHash, nil); err != nil {
			t.Fatal(err)
		}
		if work, err := s.ClaimRemoteImportFor(uid, a.ID, r.Instance); err != nil || work == nil || work.ID != r.ID || work.State != "uploading" {
			t.Fatalf("approved copy: %+v / %v", work, err)
		}
		res, err := s.CommitRemoteImportFor(uid, a.ID, r.ID, r.Instance, r.Preview.SourceDigest, files)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	original := save(first)
	files[0].Data = append(append([]byte(nil), files[0].Data...), []byte("\nUpdated instructions.\n")...)
	in := RemoteImportCreate{RequestKey: "backup_only_append_request_2", AgentID: a.ID, EnvironmentID: first.EnvironmentID, Name: first.Name, BundleID: original.Bundle.ID, ExpectedBase: original.Revision.ID}
	second, err := s.CreateRemoteImportFor(uid, in)
	if err != nil {
		t.Fatal(err)
	}
	revised := save(second)
	if revised.Bundle.ID != original.Bundle.ID || revised.Revision.Parent != original.Revision.ID || revised.Revision.ManifestDigest == original.Revision.ManifestDigest {
		t.Fatalf("not a new revision of the same copy: %+v", revised)
	}
	state, err := s.DesiredSkillsFor(uid, time.Now().Add(time.Hour))
	if err != nil || len(state.Active) != 0 || len(state.Remove) != 0 {
		t.Fatalf("append affected Existing sync: %+v / %v", state, err)
	}
	in.RequestKey, in.ExpectedBase = "backup_only_append_request_3", revised.Revision.ID
	third, err := s.CreateRemoteImportFor(uid, in)
	if err != nil {
		t.Fatal(err)
	}
	third = reviewRemote(t, s, uid, a, third, files)
	if _, err := s.ApproveRemoteImportFor(uid, third.ID, third.PreviewHash, nil); err != nil {
		t.Fatal(err)
	}
	if work, err := s.ClaimRemoteImportFor(uid, a.ID, first.Instance); err != nil || work == nil || work.ID != third.ID {
		t.Fatalf("third copy: %+v / %v", work, err)
	}
	item, err := libraryAliasID(s.db, uid, "bundle", original.Bundle.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetSkillStatusFor(uid, []string{item}, SkillActive, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommitRemoteImportFor(uid, a.ID, third.ID, third.Instance, third.Preview.SourceDigest, files); err != ErrRemoteImport {
		t.Fatalf("append to a now-Active skill: %v", err)
	}
	in.RequestKey = "backup_only_append_request_4"
	if _, err = s.CreateRemoteImportFor(uid, in); err != ErrRemoteImport {
		t.Fatalf("append to an Active skill: %v", err)
	}
	in.RequestKey, in.BundleID, in.ExpectedBase = "backup_only_new_copy_request_5", "", ""
	if _, err = s.CreateRemoteImportFor(uid, in); err != ErrRemoteImport {
		t.Fatalf("new copy silently bound to an Active skill: %v", err)
	}
}
