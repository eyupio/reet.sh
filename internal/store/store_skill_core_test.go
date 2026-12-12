package store

import (
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestCoreSkillsPinVersionsAndPreviewExactMachine(t *testing.T) {
	s, uid, agent, _ := observationFixture(t)
	newSkill := func(name, suffix string) PrivateSkillResult {
		t.Helper()
		out, err := s.SaveLibraryContentFor(uid, "", namedPrivateWrite(name, "core_skill_request_"+suffix))
		if err != nil {
			t.Fatal(err)
		}
		out.ItemID, err = libraryAliasID(s.db, uid, "bundle", out.Bundle.ID)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	pinned := newSkill("pinned", "1")
	missing := newSkill("missing", "2")
	conflict := newSkill("conflict", "3")
	newSkill("not-core", "4")
	if err := s.SetSkillStatusFor(uid, []string{pinned.ItemID}, SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	before := desiredAt(t, s, uid, time.Now().Add(SkillGrace))
	core, err := s.CoreSkillsFor(uid)
	if err != nil || core.Version != 0 || len(core.Members) != 0 || len(core.Options) != 4 {
		t.Fatalf("fresh Core: %+v / %v", core, err)
	}
	pin := func(r PrivateSkillResult) CoreSkillMember {
		return CoreSkillMember{Item: r.ItemID, Revision: r.Revision.ID}
	}
	for _, bad := range [][]CoreSkillMember{{pin(pinned), pin(pinned)}, {{Item: pinned.ItemID, Revision: missing.Revision.ID}}} {
		if err := s.SetCoreSkillsFor(uid, 0, bad); !errors.Is(err, ErrCoreSkillSelection) {
			t.Fatalf("accepted invalid pins: %v", err)
		}
	}
	other, err := s.CreateUser("core-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetCoreSkillsFor(other.ID, 0, []CoreSkillMember{pin(pinned)}); !errors.Is(err, ErrCoreSkillSelection) {
		t.Fatalf("accepted a pin from another account: %v", err)
	}
	members := []CoreSkillMember{pin(pinned), pin(missing), pin(conflict)}
	if err = s.SetCoreSkillsFor(uid, 0, members); err != nil {
		t.Fatal(err)
	}
	if err = s.SetCoreSkillsFor(uid, 0, nil); !errors.Is(err, ErrCoreSkillsChanged) {
		t.Fatalf("stale write: %v", err)
	}
	if got := desiredAt(t, s, uid, time.Now().Add(SkillGrace)); !reflect.DeepEqual(before, got) {
		t.Fatalf("saving Core changed Existing sync: %v / %v", before, got)
	}

	update := namedPrivateWrite("pinned", "core_skill_new_version")
	update.ExpectedBase = &pinned.Revision.ID
	update.Files[0].Data = append(update.Files[0].Data, []byte("Changed instructions.\n")...)
	newer, err := s.SaveLibraryContentFor(uid, pinned.Bundle.ID, update)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.withTx(func(tx *sql.Tx) error { return reclaimPrivateSkillStorage(tx, uid, 0) }); err != nil {
		t.Fatal(err)
	}
	core, err = s.CoreSkillsFor(uid)
	if err != nil || core.Version != 1 || len(core.Options[3].Revisions) != 2 || core.Members[2].Revision != pinned.Revision.ID || core.Options[3].Head != newer.Revision.ID {
		t.Fatalf("pin followed head or was reclaimed: %+v / %v", core, err)
	}
	if err = s.SetMachineSkillPolicyFor(uid, agent.ID, SkillPolicyLegacy, SkillPolicyCore); err != nil {
		t.Fatal(err)
	}
	if err = s.SetAgentSkillsProtocolFor(uid, agent.ID, CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	g, err := s.PrepareContentObservationFor(uid, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := observationReport(g)
	seen := r.Scopes[0].Skills[0]
	seen.Name, seen.Digest = "pinned", pinned.Revision.ManifestDigest
	diff, local := seen, seen
	diff.Name, diff.Digest = "conflict", strings.Repeat("c", 64)
	local.Name = "local-tool"
	r.Scopes[0].Skills = []contentobs.Skill{seen, diff, local}
	if err = s.RecordContentObservationFor(uid, agent.ID, r); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	read := func(at time.Time) SharedSkillComparison {
		t.Helper()
		v, err := s.CompareSharedSkillFilesFor(uid, agent.ID, at)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := read(at)
	want := []FirstSkillSyncEntry{
		{Name: "conflict", Action: "review", Path: "~/.agents/skills/conflict", Revision: conflict.Revision.ID},
		{Name: "local-tool", Action: "leave", Path: "~/.agents/skills/local-tool"},
		{Name: "missing", Action: "candidate", Path: "~/.agents/skills/missing", Revision: missing.Revision.ID},
		{Name: "pinned", Action: "match", Path: "~/.agents/skills/pinned", Revision: pinned.Revision.ID},
	}
	if v.Core.Access != "inventory-only" || v.Core.Count != 3 || !reflect.DeepEqual(v.Core.Entries, want) {
		t.Fatalf("Core preview: %+v; want %+v", v.Core, want)
	}
	instance := strings.Repeat("a", 48)
	if _, err = s.BeginRemoteConnectionFor(uid, agent.ID, instance, terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", Readiness: terminalproto.DisabledLocally, Locked: true}); err != nil {
		t.Fatal(err)
	}
	if v = read(at); v.Core.Access != "locked" || v.Core.Entries[2].Action != "review" {
		t.Fatalf("locked machine: %+v", v.Core)
	}
	if v = read(at.Add(time.Duration(contentobs.FreshMillis+1) * time.Millisecond)); len(v.Core.Entries) != 0 || v.State != "stale" {
		t.Fatalf("stale reports planned file actions: %+v", v)
	}
	if err = s.DeleteSkillsFor(uid, []string{pinned.ItemID}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if v = read(at); v.Core.Entries[3].Action != "review" || v.Core.Entries[3].Revision != pinned.Revision.ID {
		t.Fatalf("deleted source: %+v", v.Core)
	}
	if err = s.SetCoreSkillsFor(uid, 1, nil); err != nil {
		t.Fatal(err)
	}
	if v = read(at); v.Core.Count != 0 || len(v.Core.Entries) != 0 {
		t.Fatalf("cleared Core: %+v", v.Core)
	}
}
