package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// setupMCPAs calls a setup tool as uid over a read connection.
func setupMCPAs(t *testing.T, f *setupFleetAPI, uid int64, name string, args map[string]any) (map[string]any, error) {
	t.Helper()
	user, ok, err := f.st.UserByID(uid)
	if err != nil || !ok {
		t.Fatalf("user %d: %v %v", uid, ok, err)
	}
	return f.srv.s.executeMCP(context.Background(), nil, mcpAccess{User: user, Connection: store.MCPConnection{ID: 7, Scope: "read"}}, "", name, args)
}

// A saved setup, saved from machine0 after reviewing machine1 only.
func savedSetupFixture(t *testing.T) (*setupFleetAPI, store.SavedSetup) {
	t.Helper()
	f := setupFleetFixture(t, 4)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	f.connect(t, 2, machine(planFor(false)))
	unchanged := planFor(false)
	unchanged.Files[0].State, unchanged.Files[0].Fields = "unchanged", nil
	f.connect(t, 3, machine(unchanged))
	return f, saveReview(t, f, f.review(t, 0, 1), "work")
}

// Comparing names machines, states and fields; it never carries a diff line, a
// fingerprint, a path or text, and it holds no read to copy from.
func TestMCPCompareSetupAnswersNamesStatesAndFieldsOnly(t *testing.T) {
	f, saved := savedSetupFixture(t)
	before, _, err := f.st.SavedSetupItemsFor(f.uid, saved.ID)
	if err != nil || len(before.Machines) != 2 {
		t.Fatalf("saved rows before: %+v %v", before.Machines, err)
	}
	out, err := setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID})
	if err != nil {
		t.Fatal(err)
	}
	setup, _ := out["setup"].(map[string]any)
	if setup["id"] != saved.ID || setup["name"] != "work" {
		t.Fatalf("setup: %v", out)
	}
	machines, _ := out["machines"].([]any)
	if len(machines) != 4 {
		t.Fatalf("machines: %v", out)
	}
	byName := map[string]map[string]any{}
	for _, m := range machines {
		row := m.(map[string]any)
		byName[row["name"].(string)] = row
	}
	if byName["machine1"]["state"] != "differs" || byName["machine3"]["state"] != "same" {
		t.Fatalf("states: %v", byName)
	}
	files, _ := byName["machine1"]["files"].([]any)
	if len(files) != 1 {
		t.Fatalf("files: %v", byName["machine1"])
	}
	file := files[0].(map[string]any)
	if file["state"] != "merge" || file["name"] != "settings.json" || fmt.Sprint(file["fields"]) != "[permissions]" {
		t.Fatalf("file: %v", file)
	}
	raw := fmt.Sprint(out)
	for _, unwanted := range []string{strings.Repeat("ab", 32), "fingerprint", "/home/t", "destination", "added", "removed", "Use British spelling"} {
		if strings.Contains(raw, unwanted) {
			t.Fatalf("the answer carries %q: %s", unwanted, raw)
		}
	}
	f.srv.s.setupReads.mu.Lock()
	held := len(f.srv.s.setupReads.reads)
	f.srv.s.setupReads.mu.Unlock()
	if held != 1 {
		// Only the review that was saved from is held; the compare added none.
		t.Fatalf("reads held: %d", held)
	}
	// The whole saved setup was reviewed, so machines never compared are now recorded.
	after, _, err := f.st.SavedSetupItemsFor(f.uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, m := range after.Machines {
		states[m.Host] = m.State
	}
	if states["machine2"] != "differs" || states["machine3"] != "same" || states["machine1"] != "differs" {
		t.Fatalf("recorded rows: %v", states)
	}
}

func TestMCPCompareSetupCanBeNarrowedToMachines(t *testing.T) {
	f, saved := savedSetupFixture(t)
	out, err := setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID, "machine_ids": []any{f.agents[2].ID, "nobody"}})
	if err != nil {
		t.Fatal(err)
	}
	machines, _ := out["machines"].([]any)
	if len(machines) != 2 || machines[0].(map[string]any)["name"] != "machine2" || machines[1].(map[string]any)["state"] != "left_out" {
		t.Fatalf("machines: %v", out)
	}
	after, _, _ := f.st.SavedSetupItemsFor(f.uid, saved.ID)
	for _, m := range after.Machines {
		if m.AgentID == "nobody" || m.Host == "machine3" {
			t.Fatalf("a machine that was not compared was recorded: %+v", after.Machines)
		}
	}
}

func TestMCPCompareSetupRefusesAnotherPersonsSetupAndTooManyMachines(t *testing.T) {
	f, saved := savedSetupFixture(t)
	other, err := f.st.CreateUser("setups-other@example.test", "Other", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = setupMCPAs(t, f, other.ID, "reet_compare_setup", map[string]any{"setup_id": saved.ID}); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Fatalf("another person's setup: %v", err)
	}
	list, err := setupMCPAs(t, f, other.ID, "reet_list_setups", map[string]any{})
	if err != nil || len(list["saved"].([]any)) != 0 {
		t.Fatalf("another person's list: %v %v", list, err)
	}
	ids := make([]any, 101)
	for i := range ids {
		ids[i] = fmt.Sprintf("m%d", i)
	}
	if _, err = setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID, "machine_ids": ids}); err == nil || !strings.Contains(err.Error(), "100") {
		t.Fatalf("101 machines: %v", err)
	}
	if _, err = setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": "nope"}); err == nil {
		t.Fatal("an unknown setup was compared")
	}
}

func TestMCPGetSetupCopyAnswersTheNewestOrOneByIDAndNeverAnotherPersons(t *testing.T) {
	f := setupFleetFixture(t, 2)
	copyOf := func(uid int64, source string, agent store.SyncAgent, undo bool) store.SetupBatch {
		t.Helper()
		batch, _, err := f.st.CreateSetupBatchFor(uid, "", store.SetupBatchSource{AgentID: "src", Host: source, ReadAt: 9}, []byte(`[{"content":"SECRET-TEXT"}]`), []store.SetupBatchMemberInput{
			{Position: 0, AgentID: agent.ID, Host: agent.Host, Fingerprint: strings.Repeat("cd", 32), Files: []store.SetupBatchFile{{Agent: "claude", Kind: "settings", Name: "settings.json", State: "merge"}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.st.SetupBatchMemberStart(uid, batch.ID, 0); err != nil {
			t.Fatal(err)
		}
		if err = f.st.SetSetupBatchMemberState(uid, batch.ID, 0, store.SoftwareMemberApplied, "", "restore-journal-1"); err != nil {
			t.Fatal(err)
		}
		if undo {
			if err = f.st.SetSetupBatchMemberUndone(uid, batch.ID, 0); err != nil {
				t.Fatal(err)
			}
		}
		return batch
	}
	first := copyOf(f.uid, "older-source", f.agents[0], true)
	second := copyOf(f.uid, "newer-source", f.agents[1], false)
	other, err := f.st.CreateUser("copies-mcp-other@example.test", "Other", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	otherAgent, _, err := f.st.EnrollSyncAgent(other.ID, "elsewhere", "test")
	if err != nil {
		t.Fatal(err)
	}
	foreign := copyOf(other.ID, "foreign-source", otherAgent, false)

	out, err := setupMCPAs(t, f, f.uid, "reet_get_setup_copy", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := out["copy"].(map[string]any)
	members, _ := got["members"].([]any)
	if got["id"] != second.ID || got["source_host"] != "newer-source" || got["state"] != "done" || len(members) != 1 {
		t.Fatalf("the newest copy: %v", out)
	}
	member := members[0].(map[string]any)
	if member["name"] != "machine1" || member["state"] != "applied" || member["undone"] != false {
		t.Fatalf("member: %v", member)
	}
	byID, err := setupMCPAs(t, f, f.uid, "reet_get_setup_copy", map[string]any{"copy_id": first.ID})
	if err != nil {
		t.Fatal(err)
	}
	got = byID["copy"].(map[string]any)
	member = got["members"].([]any)[0].(map[string]any)
	if got["id"] != first.ID || got["source_host"] != "older-source" || member["undone"] != true {
		t.Fatalf("the copy by id: %v", byID)
	}
	for _, raw := range []string{fmt.Sprint(out), fmt.Sprint(byID)} {
		for _, unwanted := range []string{"SECRET-TEXT", "restore-journal-1", strings.Repeat("cd", 32)} {
			if strings.Contains(raw, unwanted) {
				t.Fatalf("the answer carries %q: %s", unwanted, raw)
			}
		}
	}
	if _, err = setupMCPAs(t, f, f.uid, "reet_get_setup_copy", map[string]any{"copy_id": foreign.ID}); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Fatalf("another person's copy: %v", err)
	}
	nobody, err := f.st.CreateUser("copies-mcp-none@example.test", "None", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if none, err := setupMCPAs(t, f, nobody.ID, "reet_get_setup_copy", map[string]any{}); err != nil || none["copy"] != nil {
		t.Fatalf("a person with no copies: %v %v", none, err)
	}
}
