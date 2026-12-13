//go:build linux || darwin

package scan

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/api"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

func TestCoreAddOneEnrolmentEndToEnd(t *testing.T) {
	t.Setenv("REET_TOKEN", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	uid, _ := st.DefaultOwner()
	if _, err = st.CreateAPIToken(uid, "owner", auth.HashToken("e2e-owner")); err != nil {
		t.Fatal(err)
	}
	h := api.New(st, meta.Fetcher{}, "", api.WithAuthMode(api.AuthAccounts))
	defer h.Close()
	srv := httptest.NewServer(h)
	defer srv.Close()
	enrol := func(name string) (e2eMachine, agentConfig) {
		t.Helper()
		home, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		m := e2eMachine{name: name, home: home, config: filepath.Join(home, "agent.json")}
		t.Setenv("HOME", home)
		legacySkillMachine(t, st, uid, srv.URL, name, home, m.config)
		c, err := loadAgentConfig(m.config)
		if err != nil {
			t.Fatal(err)
		}
		if err = st.SetMachineSkillPolicyFor(uid, c.ID, store.SkillPolicyLegacy, store.SkillPolicyCore); err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(m.skills(), 0o700); err != nil {
			t.Fatal(err)
		}
		return m, c
	}
	a, ca := enrol("studio")
	b, cb := enrol("travel")
	cycle := func(m e2eMachine, c agentConfig) {
		t.Helper()
		t.Setenv("HOME", m.home)
		last := time.Time{}
		if err := agentCycle(context.Background(), c, m.config, io.Discard, "test", &last, false); err != nil {
			t.Fatal(err)
		}
	}
	base := ""
	skills := map[string]string{}
	for _, name := range []string{"helper", "occupied", "stale", "blocked", "batch-first", "batch-occupied", "batch-last", "batch-local"} {
		files := []skillbundle.ContentFile{
			{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: Fixture skill.\n---\nA test.\n")},
			{Path: "check.sh", Data: []byte("#!/bin/sh\nexit 7\n"), Executable: true},
		}
		saved, err := st.SaveLibraryContentFor(uid, "", store.PrivateSkillWrite{
			RequestID: "core_add_request_" + name, ExpectedBase: &base, Name: name, Files: files,
		})
		if err != nil {
			t.Fatal(err)
		}
		skills[name] = saved.Revision.ManifestDigest
	}
	core, err := st.CoreSkillsFor(uid)
	if err != nil || len(core.Options) != len(skills) {
		t.Fatalf("Core options: %+v / %v", core, err)
	}
	pins := make([]store.CoreSkillMember, 0, len(core.Options))
	for _, opt := range core.Options {
		pins = append(pins, store.CoreSkillMember{Item: opt.Item, Revision: opt.Head})
	}
	if err = st.SetCoreSkillsFor(uid, 0, pins); err != nil {
		t.Fatal(err)
	}
	cycle(a, ca)
	cycle(b, cb)
	request := func(agent, name string, staleReport bool, want int) {
		t.Helper()
		v, err := st.CompareSharedSkillFilesFor(uid, agent, time.Now())
		if err != nil || v.State != "compared" {
			t.Fatalf("comparison: %+v / %v", v, err)
		}
		for _, row := range v.Core.Entries {
			if row.Name != name {
				continue
			}
			reported := v.ReportedAt
			if staleReport {
				reported--
			}
			raw, _ := json.Marshal(map[string]any{"agentId": agent, "name": name, "revision": row.Revision, "reportedAt": reported, "version": v.Core.Version})
			code, body := agentTestRequest(t, srv.URL, "POST", "/api/v2/sync/skills/core-add", string(raw))
			if code != want {
				t.Fatalf("request %s: %d / %s", name, code, body)
			}
			return
		}
		t.Fatalf("missing preview entry for %s: %+v", name, v.Core)
	}
	receipt := func(agent, want string) {
		t.Helper()
		got, err := st.CoreAddReceiptFor(uid, agent, time.Now())
		if err != nil || got == nil || got.State != want {
			t.Fatalf("receipt: %+v / %v; want %s", got, err, want)
		}
	}
	request(cb.ID, "helper", true, 409)
	request(cb.ID, "helper", false, 202)
	pending, err := st.CoreAddReceiptFor(uid, cb.ID, time.Now())
	if err != nil || pending == nil {
		t.Fatalf("pending request: %+v / %v", pending, err)
	}
	var foreign *store.CoreAddGrant
	if err := agentRequest(ca, coreAddClaimPath, map[string]string{"id": pending.ID}, &foreign, "test"); err != nil || foreign != nil {
		t.Fatalf("granted to another enrolled connector: %+v / %v", foreign, err)
	}
	cycle(a, ca)
	receipt(cb.ID, "waiting")
	if a.present(t, "helper") || b.present(t, "helper") {
		t.Fatal("nothing may run on a different enrolment")
	}
	cycle(b, cb)
	receipt(cb.ID, "added")
	var replay *store.CoreAddGrant
	if err := agentRequest(cb, coreAddClaimPath, map[string]string{"id": pending.ID}, &replay, "test"); err != nil || replay != nil {
		t.Fatalf("replayed a used grant: %+v / %v", replay, err)
	}
	installed, err := skillbundle.Scan(filepath.Join(b.skills(), "helper"), skillbundle.Limits{})
	if err != nil || installed.Digest != skills["helper"] || a.present(t, "helper") {
		t.Fatalf("added wrong bytes, modes or target: %+v / %v", installed, err)
	}
	request(cb.ID, "occupied", false, 202)
	// A plain file is invisible to skill inventories but still occupies the path.
	local := filepath.Join(b.skills(), "occupied")
	if err := os.WriteFile(local, []byte("keep this"), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	receipt(cb.ID, "occupied")
	if raw, _ := os.ReadFile(local); string(raw) != "keep this" {
		t.Fatal("an existing file changed")
	}
	// One confirmation selects an exact subset. If a selected destination
	// becomes occupied, the later entries can still succeed.
	localFolder := filepath.Join(b.skills(), "batch-local")
	if err := os.Mkdir(localFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	localEdit := "---\nname: batch-local\ndescription: Keep the local edit.\n---\nDo not replace.\n"
	if err := os.WriteFile(filepath.Join(localFolder, "SKILL.md"), []byte(localEdit), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	v, err := st.CompareSharedSkillFilesFor(uid, cb.ID, time.Now())
	if err != nil || v.State != "compared" {
		t.Fatal(v, err)
	}
	revs := map[string]string{}
	for _, m := range core.Options {
		revs[m.Name] = m.Head
	}
	batch := func(want int, names ...string) store.CoreAddBatchReceipt {
		t.Helper()
		var choices []store.CoreAddChoice
		for _, name := range names {
			choices = append(choices, store.CoreAddChoice{Name: name, Revision: revs[name]})
		}
		raw, _ := json.Marshal(map[string]any{"agentId": cb.ID, "version": v.Core.Version, "reportedAt": v.ReportedAt, "choices": choices})
		code, body := agentTestRequest(t, srv.URL, "POST", "/api/v2/sync/skills/core-add", string(raw))
		if code != want {
			t.Fatalf("batch %v: %d / %s", names, code, body)
		}
		var result store.CoreAddBatchReceipt
		if want == 202 && json.Unmarshal([]byte(body), &result) != nil {
			t.Fatal(body)
		}
		return result
	}
	batch(422, "batch-first", "batch-first")
	batch(409, "batch-first", "batch-local")
	approval := batch(202, "batch-first", "batch-occupied", "batch-last")
	if again := batch(202, "batch-first", "batch-occupied", "batch-last"); again.ID != approval.ID {
		t.Fatal("duplicate approval queued another batch")
	}
	batch(409, "blocked")
	if err := os.WriteFile(filepath.Join(b.skills(), "batch-occupied"), []byte("retain me"), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(a, ca)
	if a.present(t, "batch-first") || b.present(t, "batch-first") {
		t.Fatal("wrong machine processed batch")
	}
	cycle(b, cb)
	if b.present(t, "batch-last") {
		t.Fatal("first poll should deliver only one granted copy")
	}
	cycle(b, cb)
	cycle(b, cb)
	result, err := st.CoreAddReceiptFor(uid, cb.ID, time.Now())
	if err != nil || result == nil || result.State != "finished" || len(result.Items) != 3 {
		t.Fatalf("batch did not finish: %+v / %v", result, err)
	}
	for i, want := range []string{"added", "occupied", "added"} {
		if result.Items[i].State != want {
			t.Fatalf("item %d: %+v", i, result.Items[i])
		}
	}
	for _, name := range []string{"batch-first", "batch-last"} {
		got, err := skillbundle.Scan(filepath.Join(b.skills(), name), skillbundle.Limits{})
		if err != nil || got.Digest != skills[name] {
			t.Fatalf("%s: exact pinned files not added", name)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(localFolder, "SKILL.md")); string(data) != localEdit {
		t.Fatal("local edit changed")
	}

	request(cb.ID, "blocked", false, 202)
	cb.AllowApply = false
	if err := writePrivate(b.config, cb); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	receipt(cb.ID, "blocked")
	if b.present(t, "blocked") {
		t.Fatal("wrote without local consent")
	}
	request(cb.ID, "stale", false, 202)
	if err = st.SetCoreSkillsFor(uid, 1, nil); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	receipt(cb.ID, "changed")
	if b.present(t, "stale") {
		t.Fatal("wrote an outdated Core revision")
	}
}
