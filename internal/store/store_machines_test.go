package store

import (
	"slices"
	"testing"

	"github.com/eyupio/reet.sh/internal/syncproof"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestMachineMergePreservesInventoriesAndAliases(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	owner, _ := s.DefaultOwner()
	member, err := s.CreateUser("other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	a, b := mustRef(t, "o/r/alpha"), mustRef(t, "o/r/beta")
	for _, r := range []struct {
		id   string
		slug string
	}{{a.ID, "alpha"}, {b.ID, "beta"}} {
		_, err := s.UpsertFor(owner, mustRef(t, "o/r/"+r.slug), Patch{})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, host := range []string{"ns3142913", "PROD_Snicket", "reference", "follower"} {
		if err := s.TouchEnvironmentFor(owner, host, "agents", "", ".agents/skills"); err != nil {
			t.Fatal(err)
		}
		if err := s.RecordInventoryFor(owner, EnvironmentIDFor(owner, host, "agents", ""), true, MachineInfo{OS: "linux"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordEnvironmentFor(owner, a.ID, "ns3142913", "agents", "", "old-path", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEnvironmentFor(owner, b.ID, "PROD_Snicket", "agents", "", "new-path", ""); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"ns3142913", "PROD_Snicket"} {
		if err := s.TouchEnvironmentFor(owner, host, "claude", "/work/project", "project-path"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.TouchEnvironmentFor(owner, "ns3142913", "opencode", "", "extra-path"); err != nil {
		t.Fatal(err)
	}
	oldID, newID := EnvironmentIDFor(owner, "ns3142913", "agents", ""), EnvironmentIDFor(owner, "PROD_Snicket", "agents", "")
	if _, err := s.db.Exec(`UPDATE environment_scans SET scanned_at=1000 WHERE env_id=?`, oldID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE environment_scans SET scanned_at=2000 WHERE env_id=?`, newID); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchEnvironmentFor(member.ID, "ns3142913", "agents", "", "other-path"); err != nil {
		t.Fatal(err)
	}
	before, err := s.ExportFor(owner, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MergeMachinesFor(owner, "ns3142913", "PROD_Snicket"); err != nil {
		t.Fatal(err)
	}
	envs, err := s.SyncEnvironmentsFor(owner)
	if err != nil {
		t.Fatal(err)
	}
	machines, err := s.GroupMachinesFor(owner, envs)
	if err != nil {
		t.Fatal(err)
	}
	var prod *Machine
	for i := range machines {
		if machines[i].Host == "ns3142913" {
			t.Fatal("duplicate host remains")
		}
		if machines[i].Host == "PROD_Snicket" {
			prod = &machines[i]
		}
	}
	if prod == nil || len(prod.Groups) != 3 || prod.SkillCount != 1 || !slices.Contains(prod.Aliases, "ns3142913") {
		t.Fatalf("merged groups/counts: %+v", prod)
	}
	installed, err := s.EnvironmentSkillsFor(owner, newID)
	if err != nil || len(installed) != 1 || installed[0].ID != b.ID {
		t.Fatalf("inventories were unioned or newest was lost: %+v %v", installed, err)
	}
	others, _ := s.ListEnvironmentsFor(member.ID)
	if len(others) != 1 || others[0].Host != "ns3142913" {
		t.Fatal("cross-account modification")
	}
	// A later old-name scan and restore reuse the canonical namespace.
	if err := s.RecordEnvironmentFor(owner, a.ID, "ns3142913", "agents", "", "", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.EnvironmentSkillsFor(owner, newID)
	if len(got) != 2 {
		t.Fatalf("old-name report not redirected: %+v", got)
	}
	if _, err := s.RestoreSnapshotFor(owner, before); err != nil {
		t.Fatal(err)
	}
	restoredEnvs, _ := s.ListEnvironmentsFor(owner)
	for _, env := range restoredEnvs {
		if env.Host == "ns3142913" {
			t.Fatal("restore resurrected the merged hostname")
		}
	}
	filtered, _, err := s.ListFor(owner, Filter{Machine: "ns3142913"})
	if err != nil || len(filtered) != 2 {
		t.Fatalf("legacy filter did not resolve: %v %v", filtered, err)
	}
	if err := s.MergeMachinesFor(owner, "PROD_Snicket", "Preferred"); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeMachinesFor(owner, "Preferred", "ns3142913"); err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"PROD_Snicket", "preferred", "ns3142913"} {
		canonical, err := s.ResolveMachineHostFor(owner, alias)
		if err != nil || canonical != "ns3142913" {
			t.Fatalf("alias chain not flat: %s %s %v", alias, canonical, err)
		}
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := s.ResolveMachineHostFor(owner, "PROD_Snicket")
	if err != nil || canonical != "ns3142913" {
		t.Fatal("aliases did not survive restart")
	}
	if _, err := s.ForgetMachineFor(owner, "PROD_Snicket"); err != nil {
		t.Fatal(err)
	}
	envs, _ = s.SyncEnvironmentsFor(owner)
	for _, env := range envs {
		if env.Host == "ns3142913" {
			t.Fatal("forget left machine groups")
		}
	}
	skill, ok, _ := s.GetFor(owner, a.ID)
	if !ok || skill.ID != a.ID {
		t.Fatal("forget removed shelf entries")
	}
	if err := s.RegisterMachineFor(owner, MachineInfo{Host: "PROD_Snicket", Server: true}); err != nil {
		t.Fatal(err)
	}
	envs, _ = s.SyncEnvironmentsFor(owner)
	for _, env := range envs {
		if env.Agent == "reet-server" && env.Host != "ns3142913" {
			t.Fatal("heartbeat resurrected old name")
		}
	}
}

// The proof a controller gives is keyed by the stored hash, and the machine
// makes it from its own secret, so the two must hash alike.
func TestTheStoredSecretHashIsWhatTheMachineComputesForItsProof(t *testing.T) {
	st, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	owner, err := st.CreateUser("owner@example.com", "Owner", "owner", "x")
	if err != nil {
		t.Fatal(err)
	}
	agent, secret, err := st.EnrollSyncAgent(owner.ID, "studio", "test")
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.AgentSecretHash(agent.ID)
	if err != nil || !ok || got != syncproof.HashSecret(secret) {
		t.Fatalf("stored %q, machine computes %q (%v %v)", got, syncproof.HashSecret(secret), ok, err)
	}
	if _, ok, _ := st.AgentSecretHash("no-such-machine"); ok {
		t.Fatal("an unknown machine has a hash")
	}
	if _, err := st.db.Exec(`UPDATE users SET disabled_at=1 WHERE id=?`, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.AgentSecretHash(agent.ID); ok {
		t.Fatal("a disabled account's machine has a usable record")
	}
}

func TestRemovingAMachineRemovesItsTranscripts(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	_ = s.AppendTerminalChatEventFor(uid, sess.ID, 1, 1, []byte(`{"kind":"user","text":"hello"}`))
	if ids, err := s.MachineAgentIDsFor(uid, "laptop"); err != nil || len(ids) != 1 || ids[0] != a.ID {
		t.Fatal(ids, err)
	}
	if _, err := s.ForgetMachineFor(uid, "laptop"); err != nil {
		t.Fatal(err)
	}
	var events int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM terminal_chat_events WHERE user_id=?`, uid).Scan(&events)
	if events != 0 {
		t.Fatalf("transcript rows left behind: %d", events)
	}
}

func TestEveryLiveSessionOfAMachineIsFoundBeyondTheListingCap(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	want := map[string]bool{}
	for i := 0; i < 105; i++ {
		got, created, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
		if err != nil || !created {
			t.Fatal(err)
		}
		want[got.ID] = true
	}
	other, oc := terminalAgent(t, s, uid, "desktop")
	createTerminal(t, s, uid, other, oc)
	ids, err := s.LiveTerminalSessionIDsOn(uid, []string{a.ID})
	if err != nil || len(ids) != len(want) {
		t.Fatalf("found %d of %d: %v", len(ids), len(want), err)
	}
	for _, id := range ids {
		if !want[id] {
			t.Fatalf("session %s is not on the machine", id)
		}
	}
	if listed, _ := s.TerminalSessionsFor(uid); len(listed) >= len(want) {
		t.Fatalf("the listing is no longer capped (%d), so this test proves nothing", len(listed))
	}
}
