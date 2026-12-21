package store

import (
	"testing"
	"time"
)

// An installation from before the permission gets it switched off for the
// connections it already has, and migrating again changes nothing.
func TestMCPMigrationAddsMergeApprovalSwitchedOff(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("old-merge@example.test", "Old", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE mcp_connections DROP COLUMN approve_merges`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO mcp_connections(user_id,name,hash,scope,created_at,expires_at) VALUES(?,?,?,?,?,?)`, u.ID, "Old client", "old-merge-hash", "write", 1, time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.migrateMCP(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.MCPConnections(u.ID)
	if err != nil || len(list) != 1 || list[0].ApproveMerges {
		t.Fatalf("migrated: %+v %v", list, err)
	}
}

func TestMCPMigrationAddsCrewChoiceSwitchedOff(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("old-crew@example.test", "Old", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE mcp_connections DROP COLUMN choose_crew`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO mcp_connections(user_id,name,hash,scope,created_at,expires_at) VALUES(?,?,?,?,?,?)`, u.ID, "Old client", "old-crew-hash", "write", 1, time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.migrateMCP(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.MCPConnections(u.ID)
	if err != nil || len(list) != 1 || list[0].ChooseCrew {
		t.Fatalf("migrated: %+v %v", list, err)
	}
}

// Factory access belongs to the account: every management connection gets it, a read only one never does, it is off
// until the owner allows it, and one account cannot change another's.
func TestMCPFactoryAccessIsTheAccountsAndOffUntilAllowed(t *testing.T) {
	s := newStore(t)
	owner, err := s.CreateUser("owner@example.test", "Owner", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateUser("other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []User{owner, other} {
		if err = s.SetMCPEnabled(u.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	exp := time.Now().Add(time.Hour).UnixMilli()
	a, _ := s.CreateMCPConnection(owner.ID, "Desk", "write", "a-hash", exp)
	b, _ := s.CreateMCPConnection(owner.ID, "Laptop", "write", "b-hash", exp)
	r, _ := s.CreateMCPConnection(owner.ID, "Reader", "read", "r-hash", exp)
	o, _ := s.CreateMCPConnection(other.ID, "Theirs", "write", "o-hash", exp)
	_, _, _ = a, b, r
	got := func(hash string) FactoryAccess {
		t.Helper()
		_, c, ok, err := s.MCPUser(hash, time.Now().UnixMilli())
		if err != nil || !ok {
			t.Fatalf("%s: %v %v", hash, ok, err)
		}
		return FactoryAccess{c.ApproveMerges, c.ChooseCrew, c.FactoryDecisions, c.ControlFactory, c.StopWorkers}
	}
	if got("a-hash") != (FactoryAccess{}) {
		t.Fatal("a new connection has Factory access")
	}
	all := FactoryAccess{true, true, true, true, true}
	if err = s.SetMCPFactoryAccess(owner.ID, all); err != nil {
		t.Fatal(err)
	}
	if got("a-hash") != all || got("b-hash") != all {
		t.Fatal("every management connection should get the account's access")
	}
	if got("r-hash") != (FactoryAccess{}) || got("o-hash") != (FactoryAccess{}) {
		t.Fatal("a read only connection or another account's got it")
	}
	if list, err := s.MCPConnections(owner.ID); err != nil || len(list) != 3 || !list[0].ControlFactory && !list[1].ControlFactory {
		t.Fatalf("the list disagrees with the credential check: %+v %v", list, err)
	}
	if err = s.SetMCPFactoryAccess(owner.ID, FactoryAccess{}); err != nil || got("a-hash") != (FactoryAccess{}) {
		t.Fatalf("switching off: %v", err)
	}
	_ = o
}

// Moving the switches from each connection to the account keeps one only when every live management connection had it.
func TestMCPMigrationMovesFactorySwitchesToTheAccountFailClosed(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("old-switches@example.test", "Old", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetMCPEnabled(u.ID, true); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(time.Hour).UnixMilli()
	for _, c := range []struct {
		hash         string
		merges, crew int
	}{{"x", 1, 1}, {"y", 0, 1}} {
		if _, err = s.db.Exec(`INSERT INTO mcp_connections(user_id,name,hash,scope,created_at,expires_at,approve_merges,choose_crew) VALUES(?,?,?,?,?,?,?,?)`, u.ID, c.hash, c.hash, "write", 1, exp, c.merges, c.crew); err != nil {
			t.Fatal(err)
		}
	}
	for _, col := range []string{"approve_merges", "choose_crew", "factory_decisions", "control_factory", "stop_workers"} {
		if _, err = s.db.Exec(`ALTER TABLE mcp_access DROP COLUMN ` + col); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err = s.migrateMCP(); err != nil {
			t.Fatal(err)
		}
	}
	// May stop Factory workers was never a connection's, so it starts off.
	if f, err := s.MCPFactoryAccess(u.ID); err != nil || f != (FactoryAccess{ChooseCrew: true}) {
		t.Fatalf("migrated: %+v %v", f, err)
	}
}

// An installation from before any Factory switch, on either table, still opens: the account's switches are filled
// from connection columns that the same migration has to add first.
func TestMCPMigrationFromBeforeAnyFactorySwitch(t *testing.T) {
	s := newStore(t)
	for _, c := range []struct{ table, col string }{
		{"mcp_access", "approve_merges"}, {"mcp_access", "choose_crew"}, {"mcp_access", "factory_decisions"}, {"mcp_access", "control_factory"}, {"mcp_access", "stop_workers"},
		{"mcp_connections", "approve_merges"}, {"mcp_connections", "choose_crew"}, {"mcp_connections", "factory_decisions"}, {"mcp_connections", "control_factory"},
	} {
		if _, err := s.db.Exec(`ALTER TABLE ` + c.table + ` DROP COLUMN ` + c.col); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := s.migrateMCP(); err != nil {
			t.Fatal(err)
		}
	}
}

// An installation from before the client record still opens, and a connection starts with no client seen.
func TestMCPMigrationAddsLastClient(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("old-client@example.test", "Old", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE mcp_connections DROP COLUMN last_client`); err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateMCPConnection(u.ID, "Old client", "read", "old-client-hash", time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.migrateMCP(); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.MCPConnections(u.ID)
	if err != nil || len(list) != 1 || list[0].LastClient != "" {
		t.Fatalf("migrated: %+v %v", list, err)
	}
	if err = s.SetMCPConnectionClient(u.ID, c.ID, "Cursor 0.50"); err != nil {
		t.Fatal(err)
	}
	if list, err = s.MCPConnections(u.ID); err != nil || list[0].LastClient != "Cursor 0.50" {
		t.Fatalf("client not stored: %+v %v", list, err)
	}
}
