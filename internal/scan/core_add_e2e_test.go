//go:build linux || darwin

package scan

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	bundles := map[string]string{}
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
		bundles[name] = saved.Bundle.ID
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

	// Pin a second revision in the same bundle. Reet may update only the
	// machine with a confirmed prior install, and only the exact old files.
	var helper store.CoreSkillOption
	for _, opt := range core.Options {
		if opt.Name == "helper" {
			helper = opt
		}
	}
	nextBody := "---\nname: helper\ndescription: Fixture skill.\n---\nUpdated.\n"
	next, err := st.SaveLibraryContentFor(uid, bundles[helper.Name], store.PrivateSkillWrite{
		RequestID: "core_update_helper_2", ExpectedBase: &helper.Head, Name: helper.Name,
		Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte(nextBody)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range pins {
		if pins[i].Item == helper.Item {
			pins[i].Revision = next.Revision.ID
		}
	}
	if err := st.SetCoreSkillsFor(uid, 1, pins); err != nil {
		t.Fatal(err)
	}
	update := func(wantStatus int) store.CoreAddBatchReceipt {
		t.Helper()
		view, err := st.CompareSharedSkillFilesFor(uid, cb.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		wantAction := "update"
		if wantStatus == 409 {
			wantAction = "review"
		}
		for _, e := range view.Core.Entries {
			if e.Name == "helper" && (e.Action != wantAction || wantStatus == 202 && e.FromRevision != helper.Head) {
				t.Fatalf("unexpected update preview: %+v", e)
			}
		}
		raw, _ := json.Marshal(map[string]any{"agentId": cb.ID, "version": view.Core.Version, "reportedAt": view.ReportedAt,
			"choices": []store.CoreAddChoice{{Name: "helper", Revision: next.Revision.ID, FromRevision: helper.Head}}})
		code, body := agentTestRequest(t, srv.URL, "POST", "/api/v2/sync/skills/core-add", string(raw))
		if code != wantStatus {
			t.Fatalf("update request: %d / %s; want %d", code, body, wantStatus)
		}
		var out store.CoreAddBatchReceipt
		if wantStatus == 202 && json.Unmarshal([]byte(body), &out) != nil {
			t.Fatal(body)
		}
		return out
	}
	restore := func(agent, updateID, to, from string, staleReport bool, wantStatus int) store.CoreRestoreReceipt {
		t.Helper()
		view, err := st.CompareSharedSkillFilesFor(uid, cb.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		reported := view.ReportedAt
		if staleReport {
			reported--
		}
		raw, _ := json.Marshal(map[string]any{"agentId": agent, "updateId": updateID, "name": "helper", "revision": to, "fromRevision": from,
			"version": view.Core.Version, "reportedAt": reported})
		code, body := agentTestRequest(t, srv.URL, "POST", "/api/v2/sync/skills/core-restore", string(raw))
		if code != wantStatus {
			t.Fatalf("restore request: %d / %s; want %d", code, body, wantStatus)
		}
		var out store.CoreRestoreReceipt
		if wantStatus == 202 && json.Unmarshal([]byte(body), &out) != nil {
			t.Fatal(body)
		}
		return out
	}
	update(202)
	if id, err := st.NextCoreAddFor(uid, cb.ID, time.Now(), false); err != nil || id != "" {
		t.Fatal("old connector was offered a replacement", id, err)
	}
	target := filepath.Join(b.skills(), "helper")
	originalBytes, err := os.ReadFile(filepath.Join(target, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(originalBytes), "A test.", "Local edit after approval.", 1)
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	receipt(cb.ID, "local-changed")
	if refused, _ := st.CoreAddReceiptFor(uid, cb.ID, time.Now()); refused != nil {
		restore(cb.ID, refused.ID, helper.Head, next.Revision.ID, false, 409) // an update that did not confirm proves no backup
	}
	if data, _ := os.ReadFile(filepath.Join(target, "SKILL.md")); string(data) != edited {
		t.Fatal("late edit was overwritten")
	}
	cycle(b, cb)
	update(409)
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), originalBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	confirmed := update(202)
	cycle(a, ca)
	receipt(cb.ID, "waiting")
	cycle(b, cb)
	receipt(cb.ID, "updated")
	backup := filepath.Join(b.skills(), ".reet-core-backups", confirmed.ID, "previous")
	for folder, digest := range map[string]string{target: next.Revision.ManifestDigest, backup: skills["helper"]} {
		got, err := skillbundle.Scan(folder, skillbundle.Limits{})
		if err != nil || got.Digest != digest {
			t.Fatalf("wrong installed or saved files %s: %+v / %v", folder, got, err)
		}
	}
	if a.present(t, "helper") {
		t.Fatal("update touched a different enrolment")
	}
	cycle(b, cb)

	// Restore the previous version from that confirmed receipt: this machine,
	// this skill, the exact two versions, and nothing while anything differs.
	restored := func(want string) {
		t.Helper()
		got, err := st.CoreRestoreReceiptFor(uid, cb.ID, time.Now())
		if err != nil || got == nil || got.State != want {
			t.Fatalf("restore receipt: %+v / %v; want %s", got, err, want)
		}
	}
	holds := func(folder, digest string) {
		t.Helper()
		got, err := skillbundle.Scan(folder, skillbundle.Limits{})
		if err != nil || got.Digest != digest {
			t.Fatalf("%s does not hold %s: %+v / %v", folder, digest, got, err)
		}
	}
	write := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old, now := helper.Head, next.Revision.ID
	restore(ca.ID, confirmed.ID, old, now, false, 409)                 // another machine's receipt
	restore(cb.ID, "AAAAAAAAAAAAAAAAAAAAAAAAAA", old, now, false, 409) // no such receipt
	restore(cb.ID, "../helper", old, now, false, 422)                  // not a receipt id at all
	restore(cb.ID, confirmed.ID, now, old, false, 409)                 // not the versions the receipt names
	restore(cb.ID, confirmed.ID, old, now, true, 409)                  // an older preview
	write(filepath.Join(target, "SKILL.md"), edited)
	cycle(b, cb)
	restore(cb.ID, confirmed.ID, old, now, false, 409) // a local edit the scan has seen
	write(filepath.Join(target, "SKILL.md"), nextBody)
	cycle(b, cb)
	if got, err := st.CoreRestoreReceiptFor(uid, cb.ID, time.Now()); err != nil || got != nil {
		t.Fatal("a refused restore left a receipt", got, err)
	}

	first := restore(cb.ID, confirmed.ID, old, now, false, 202)
	if again := restore(cb.ID, confirmed.ID, old, now, false, 202); again.ID != first.ID {
		t.Fatal("the same request made a second restore")
	}
	request(cb.ID, "blocked", false, 409) // one writer at a time
	write(filepath.Join(target, "SKILL.md"), edited)
	cycle(b, cb)
	restored("local-changed")
	if data, _ := os.ReadFile(filepath.Join(target, "SKILL.md")); string(data) != edited {
		t.Fatal("an edit made after approval was overwritten")
	}
	holds(backup, skills["helper"])
	write(filepath.Join(target, "SKILL.md"), nextBody)
	cycle(b, cb)

	restore(cb.ID, confirmed.ID, old, now, false, 202)
	write(filepath.Join(backup, "SKILL.md"), "not what the update set aside")
	cycle(b, cb)
	restored("backup-changed")
	holds(target, next.Revision.ManifestDigest)
	write(filepath.Join(backup, "SKILL.md"), string(originalBytes))
	cycle(b, cb)

	wanted := restore(cb.ID, confirmed.ID, old, now, false, 202)
	if id, err := st.NextCoreAddFor(uid, cb.ID, time.Now(), true); err != nil || id != "" {
		t.Fatal("a restore was offered as an addition", id, err)
	}
	// A connector from before restore existed is offered nothing it would not understand.
	poll, _ := http.NewRequest("POST", srv.URL+"/api/v2/sync/poll", strings.NewReader(`{}`))
	poll.Header.Set("Content-Type", "application/json")
	setAgentHeaders(poll.Header, cb, "test")
	poll.Header.Set("X-Reet-Skills-Protocol", "2")
	poll.Header.Set("X-Reet-Core-Add", "1")
	poll.Header.Set("X-Reet-Core-Update", "1")
	if res, err := http.DefaultClient.Do(poll); err != nil {
		t.Fatal(err)
	} else {
		reply, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || strings.Contains(string(reply), `"coreAdd"`) {
			t.Fatalf("an older connector was offered a restore: %d %s", res.StatusCode, reply)
		}
	}
	cycle(a, ca)
	restored("waiting")
	cycle(b, cb)
	restored("restored")
	holds(target, skills["helper"])
	holds(filepath.Join(b.skills(), ".reet-core-backups", wanted.ID, "previous"), next.Revision.ManifestDigest)
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		t.Fatal("the restored folder is still where the update kept it", err)
	}
	if a.present(t, "helper") {
		t.Fatal("restore touched a different enrolment")
	}
	if after, err := st.CoreSkillsFor(uid); err != nil || after.Version != 2 || !slices.ContainsFunc(after.Members, func(m store.CoreSkillMember) bool {
		return m.Name == "helper" && m.Revision == now
	}) {
		t.Fatalf("restore changed Core: %+v / %v", after, err)
	}
	cycle(b, cb)
	restore(cb.ID, confirmed.ID, old, now, false, 409) // spent: Reet no longer holds that update as installed
	// Core still pins the newer version, and this machine is offered it again, from what it now has.
	update(202)
	cycle(b, cb)
	receipt(cb.ID, "updated")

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
	if err = st.SetCoreSkillsFor(uid, 2, nil); err != nil {
		t.Fatal(err)
	}
	cycle(b, cb)
	receipt(cb.ID, "changed")
	if b.present(t, "stale") {
		t.Fatal("wrote an outdated Core revision")
	}
}
