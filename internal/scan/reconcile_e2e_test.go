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
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/api"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillfetch"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// e2eFetcher stands for GitHub: every public skill it is asked for is one
// SKILL.md named after the skill.
type e2eFetcher struct{}

func (e2eFetcher) Fetch(_ context.Context, r ref.Ref) (skillfetch.Result, error) {
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: " + r.Slug + "\ndescription: Fetched for the test\n---\nInstructions for " + r.Slug + ".\n")}}
	m, err := skillbundle.FromContents(files)
	return skillfetch.Result{Files: files, Manifest: m, Origin: "https://github.com/" + r.Source}, err
}

// e2eMachine is one enrolled machine: its home folder and enrollment file.
type e2eMachine struct{ name, home, config string }

func (m e2eMachine) skills() string { return filepath.Join(m.home, ".agents", "skills") }

// present reports whether the machine has name in ~/.agents/skills.
func (m e2eMachine) present(t *testing.T, name string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(m.skills(), name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

// backups counts the machine's backups of name from ~/.agents/skills.
func (m e2eMachine) backups(t *testing.T, name string) int {
	t.Helper()
	listed, err := listBackups(m.home)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range listed {
		if b.Name == name && b.Folder == m.skills() {
			n++
		}
	}
	return n
}

// legacySkillMachine seeds a grandfathered enrolment. New connections made
// through the real enrol command are deliberately scan-only instead.
func legacySkillMachine(t *testing.T, st *store.Store, uid int64, server, name, home, config string) {
	t.Helper()
	a, secret, err := st.EnrollSyncAgent(uid, name, "test")
	if err != nil {
		t.Fatal(err)
	}
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err = writePrivate(config, agentConfig{Server: server, Token: "e2e-owner", ID: a.ID, Secret: secret, Host: name, Hostname: hostname, Home: home, AllowApply: true}); err != nil {
		t.Fatal(err)
	}
}

// TestSkillsEndToEnd drives a real controller and real agents, one cycle at a
// time, each in a temporary home folder, and checks each step on disk.
func TestSkillsEndToEnd(t *testing.T) {
	t.Setenv("REET_TOKEN", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	// Skill content is private, so it needs an account: the owner's token.
	if _, err = st.CreateAPIToken(uid, "owner", auth.HashToken("e2e-owner")); err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "offline", 500) }))
	// The Skills page's changes are made as if the grace period were already
	// over, so the next poll carries them.
	settled := func() time.Time { return time.Now().Add(-store.SkillGrace - time.Second) }
	h := api.New(st, meta.Fetcher{Client: dead.Client(), PageBase: dead.URL + "/", APIBase: dead.URL}, "", api.WithAuthMode(api.AuthAccounts), api.WithSkillFetcher(e2eFetcher{}), api.WithSkillClock(settled))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close(); dead.Close() })
	enroll := func(name string) e2eMachine {
		t.Helper()
		m := e2eMachine{name: name, home: t.TempDir()}
		m.config = filepath.Join(m.home, ".config", "reet", "agent.json")
		t.Setenv("HOME", m.home)
		legacySkillMachine(t, st, uid, srv.URL, name, m.home, m.config)
		return m
	}
	cycle := func(machines ...e2eMachine) {
		t.Helper()
		for _, m := range machines {
			t.Setenv("HOME", m.home)
			if err := RunAgent([]string{"run", "--once", "--config", m.config}, io.Discard, "test"); err != nil {
				t.Fatalf("%s: %v", m.name, err)
			}
		}
	}
	healthOf := func(item string) store.SkillHealth {
		t.Helper()
		m, err := st.SkillHealthFor(uid, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return m[item]
	}
	// page sends one of the Skills page's requests and wants a 2xx answer.
	page := func(step, method, path, body string) string {
		t.Helper()
		code, out := agentTestRequest(t, srv.URL, method, path, body)
		if code/100 != 2 {
			t.Fatalf("%s: %s %s: %d %s", step, method, path, code, out)
		}
		return out
	}
	studio := enroll("studio")

	// 1. Add a skill by link: the controller fetches it, and one cycle
	// installs it.
	code, body := agentTestRequest(t, srv.URL, "POST", "/api/skills", `{"input":"https://www.skills.sh/vercel-labs/skills/find-skills"}`)
	if code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	var item, digest string
	for deadline := time.Now().Add(10 * time.Second); item == ""; {
		d, err := st.DesiredSkillsFor(uid, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.Active {
			if a.Name == "find-skills" {
				item, digest = a.Item, a.Digest
			}
		}
		if item == "" && time.Now().After(deadline) {
			t.Fatalf("the controller never got the skill's files: %+v", d)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cycle(studio)
	if !studio.present(t, "find-skills") || folderDigest(t, filepath.Join(studio.skills(), "find-skills")) != digest {
		t.Fatal("step 1: the added skill was not installed from reet's copy")
	}
	if h := healthOf(item); h.State != "ok" || h.Total != 1 {
		t.Fatalf("step 1: health %+v", h)
	}

	// 2. Archive it on the Skills page. Once the grace period is over, one
	// cycle backs it up and removes it.
	page("step 2", "POST", "/api/v2/skills/status", `{"ids":["`+item+`"],"status":"archived"}`)
	cycle(studio)
	if studio.present(t, "find-skills") || studio.backups(t, "find-skills") != 1 {
		t.Fatalf("step 2: archived skill present=%t, backups=%d", studio.present(t, "find-skills"), studio.backups(t, "find-skills"))
	}
	// Off every machine, as an Archived skill should be.
	if h := healthOf(item); h.State != "off" {
		t.Fatalf("step 2: health %+v", h)
	}

	// 3. Restore it: it is installed again.
	page("step 3", "POST", "/api/v2/skills/status", `{"ids":["`+item+`"],"status":"active"}`)
	cycle(studio)
	if !studio.present(t, "find-skills") || folderDigest(t, filepath.Join(studio.skills(), "find-skills")) != digest {
		t.Fatal("step 3: the restored skill was not installed again")
	}

	// 4. A skill put on a machine by hand is asked about, and left alone:
	// it is never copied into reet nor spread to another machine.
	cq := filepath.Join(studio.skills(), "cq")
	if err = os.MkdirAll(cq, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cq, "SKILL.md"), []byte("---\nname: cq\ndescription: Made on this machine\n---\nAsk questions.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	before := folderDigest(t, cq)
	cycle(studio)
	newOn := func(when string) {
		t.Helper()
		found, err := st.NewOnMachinesFor(uid)
		if err != nil || len(found) != 1 || found[0].Name != "cq" || len(found[0].Copies) != 1 || found[0].Copies[0].Host != "studio" {
			t.Fatalf("step 4, %s: new on a machine %+v %v", when, found, err)
		}
	}
	newOn("after one cycle")
	laptop := enroll("laptop")
	for range 3 {
		cycle(studio, laptop)
	}
	newOn("three cycles later")
	items, err := st.LibraryFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if strings.EqualFold(it.Name, "cq") {
			t.Fatalf("step 4: cq became a library item: %+v", it)
		}
	}
	needs, err := st.SkillsNeedingCopyFor(uid)
	if err != nil || len(needs) != 0 {
		t.Fatalf("step 4: copies planned %+v %v", needs, err)
	}
	if requests, _, err := st.RemoteImportsFor(uid); err != nil || len(requests) != 0 {
		t.Fatalf("step 4: captures asked for %+v %v", requests, err)
	}
	if d, err := st.DesiredSkillsFor(uid, time.Now()); err != nil || len(d.Active) != 1 || d.Active[0].Name != "find-skills" {
		t.Fatalf("step 4: desired %+v %v", d, err)
	}
	if !studio.present(t, "cq") || folderDigest(t, cq) != before {
		t.Fatal("step 4: the skill found on the machine was changed")
	}
	if laptop.present(t, "cq") || !laptop.present(t, "find-skills") {
		t.Fatalf("step 4: laptop has cq=%t find-skills=%t", laptop.present(t, "cq"), laptop.present(t, "find-skills"))
	}

	// 5. Keep it on the Skills page: reet takes its files from studio, and a
	// second home gets it. Studio's copy is left as it was.
	page("step 5", "POST", "/api/v2/skills/new", `{"names":["cq"],"action":"keep"}`)
	var cqItem, cqDigest string
	for range 6 {
		cycle(studio)
		d, err := st.DesiredSkillsFor(uid, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.Active {
			if a.Name == "cq" {
				cqItem, cqDigest = a.Item, a.Digest
			}
		}
		if cqItem != "" {
			break
		}
	}
	if cqItem == "" || cqDigest != before {
		t.Fatalf("step 5: reet did not get studio's copy of cq: item %q digest %q, studio's %q", cqItem, cqDigest, before)
	}
	cycle(studio, laptop)
	if !laptop.present(t, "cq") || folderDigest(t, filepath.Join(laptop.skills(), "cq")) != before {
		t.Fatal("step 5: the kept skill did not reach the second home")
	}
	if folderDigest(t, cq) != before || studio.backups(t, "cq") != 0 {
		t.Fatal("step 5: the kept skill's own copy was touched")
	}
	if found, err := st.NewOnMachinesFor(uid); err != nil || len(found) != 0 {
		t.Fatalf("step 5: still new on a machine: %+v %v", found, err)
	}
	if h := healthOf(cqItem); h.State != "ok" || h.Total != 2 {
		t.Fatalf("step 5: health %+v", h)
	}

	// 5b. cq is edited on the laptop: reet's copy is put back, with a
	// backup. Use this version takes the laptop's backup as cq's next
	// revision, and both machines get it.
	edited := filepath.Join(laptop.skills(), "cq", "SKILL.md")
	if err = os.WriteFile(edited, []byte("---\nname: cq\ndescription: Made on this machine\n---\nAsk sharper questions.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// The edit has been still for longer than a minute.
	dateTree(t, filepath.Dir(edited), time.Now().Add(-2*time.Minute))
	cycle(laptop)
	if folderDigest(t, filepath.Join(laptop.skills(), "cq")) != before || laptop.backups(t, "cq") != 1 {
		t.Fatalf("step 5b: the edit was not backed up and replaced: backups=%d", laptop.backups(t, "cq"))
	}
	laptopConfig, err := loadAgentConfig(laptop.config)
	if err != nil {
		t.Fatal(err)
	}
	page("step 5b", "POST", "/api/v2/skills/"+cqItem+"/use-version", `{"agentId":"`+laptopConfig.ID+`"}`)
	var newDigest string
	for range 6 {
		cycle(laptop)
		d, err := st.DesiredSkillsFor(uid, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.Active {
			if a.Name == "cq" && a.Digest != before {
				newDigest = a.Digest
			}
		}
		if newDigest != "" {
			break
		}
	}
	if newDigest == "" {
		t.Fatal("step 5b: the laptop's version never became cq's content")
	}
	cycle(studio, laptop)
	for _, m := range []e2eMachine{studio, laptop} {
		got, err := os.ReadFile(filepath.Join(m.skills(), "cq", "SKILL.md"))
		if err != nil || !strings.Contains(string(got), "Ask sharper questions.") || folderDigest(t, filepath.Join(m.skills(), "cq")) != newDigest {
			t.Fatalf("step 5b: %s has %q %v", m.name, got, err)
		}
	}

	// 6. Delete the skill on the Skills page: it is gone from disk on both
	// machines, with a backup, and once both have confirmed it, its name is
	// forgotten.
	page("step 6", "POST", "/api/v2/skills/delete", `{"ids":["`+item+`"]}`)
	if !onRemovalList(t, st, uid, "find-skills") {
		t.Fatal("step 6: the deleted name is not on the removal list")
	}
	cycle(studio)
	if studio.present(t, "find-skills") || studio.backups(t, "find-skills") != 2 {
		t.Fatalf("step 6: deleted skill present=%t, backups=%d", studio.present(t, "find-skills"), studio.backups(t, "find-skills"))
	}
	if !onRemovalList(t, st, uid, "find-skills") {
		t.Fatal("step 6: the name was forgotten before every machine confirmed it")
	}
	cycle(laptop)
	if laptop.present(t, "find-skills") || laptop.backups(t, "find-skills") != 1 {
		t.Fatalf("step 6: laptop present=%t, backups=%d", laptop.present(t, "find-skills"), laptop.backups(t, "find-skills"))
	}
	if onRemovalList(t, st, uid, "find-skills") {
		t.Fatal("step 6: the name was not forgotten after both machines confirmed it")
	}
	if !studio.present(t, "cq") {
		t.Fatal("step 6: the skill found on the machine went too")
	}

	// Real enrolment, even with local permission, is scan-only. A second
	// machine that leaves Legacy must not replay its genuine cached plan.
	newcomer := e2eMachine{name: "newcomer", home: t.TempDir()}
	newcomer.config = filepath.Join(newcomer.home, ".config", "reet", "agent.json")
	t.Setenv("HOME", newcomer.home)
	if err := RunAgent([]string{"enroll", "--server", srv.URL, "--token", "e2e-owner", "--env", newcomer.name, "--config", newcomer.config, "--allow-apply", "--skip-terminal-setup"}, io.Discard, "test"); err != nil {
		t.Fatal(err)
	}
	cycle(newcomer)
	if newcomer.present(t, "cq") {
		t.Fatal("new machine installed the active library")
	}
	t.Setenv("HOME", laptop.home)
	local, err := loadAgentConfig(laptop.config)
	if err != nil {
		t.Fatal(err)
	}
	cached := readDesiredSkills(laptop.config, local)
	if cached == nil {
		t.Fatal("fixture has no cached desired plan to test")
	}
	if err := st.SetMachineSkillPolicyFor(uid, local.ID, store.SkillPolicyLegacy, store.SkillPolicyBackup); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(laptop.skills(), "cq", "SKILL.md")
	if err := os.WriteFile(target, []byte("user edit after leaving Existing sync"), 0644); err != nil {
		t.Fatal(err)
	}
	cycle(laptop)
	if data, err := os.ReadFile(target); err != nil || string(data) != "user edit after leaving Existing sync" {
		t.Fatalf("cached plan changed local file: %q / %v", data, err)
	}
}

// TestAScanOnlyMachineFollowsTheLibraryOnceChosen enrols a machine as people
// do, reads what following would change there, chooses it, and checks that the
// next cycle did that and no more. Then it leaves and comes back.
func TestAScanOnlyMachineFollowsTheLibraryOnceChosen(t *testing.T) {
	t.Setenv("REET_TOKEN", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	if _, err = st.CreateAPIToken(uid, "owner", auth.HashToken("e2e-owner")); err != nil {
		t.Fatal(err)
	}
	settled := func() time.Time { return time.Now().Add(-store.SkillGrace - time.Second) }
	h := api.New(st, meta.Fetcher{}, "", api.WithAuthMode(api.AuthAccounts), api.WithSkillClock(settled))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close() })
	call := func(method, path, body string, want int) string {
		t.Helper()
		code, out := agentTestRequest(t, srv.URL, method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", method, path, code, out)
		}
		return out
	}

	// The library: one skill the machine has not, two it has with other files
	// (one of them linked to a folder elsewhere), one it has that is Archived.
	text := func(name, body string) string {
		return "---\nname: " + name + "\ndescription: For the test\n---\n" + body + "\n"
	}
	saved := map[string]store.PrivateSkillResult{}
	save := func(name, body string) {
		t.Helper()
		base := saved[name].Revision.ID
		out, err := st.SaveLibraryContentFor(uid, saved[name].Bundle.ID, store.PrivateSkillWrite{RequestID: "follow_library_" + name + "_" + body, ExpectedBase: &base, Name: name,
			Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte(text(name, body))}}})
		if err != nil {
			t.Fatal(err)
		}
		saved[name] = out
	}
	for _, name := range []string{"missing", "changed", "linked", "archived"} {
		save(name, "reet")
	}
	latest := func(name string) store.CoreSkillMember {
		t.Helper()
		core, err := st.CoreSkillsFor(uid)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range core.Options {
			if o.Name == name {
				return store.CoreSkillMember{Item: o.Item, Revision: o.Head}
			}
		}
		t.Fatalf("%s is not in the library", name)
		return store.CoreSkillMember{}
	}
	call("POST", "/api/v2/skills/status", `{"ids":["`+latest("archived").Item+`"],"status":"archived"}`, 200)

	m := e2eMachine{name: "newcomer", home: t.TempDir()}
	m.config = filepath.Join(m.home, ".config", "reet", "agent.json")
	t.Setenv("HOME", m.home)
	elsewhere := filepath.Join(t.TempDir(), "linked")
	symlink(t, elsewhere, filepath.Join(m.skills(), "linked"))
	for _, name := range []string{"changed", "linked", "archived", "own"} {
		dir := filepath.Join(m.skills(), name)
		if name == "linked" {
			dir = elsewhere
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text(name, "machine")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Nothing here was changed in the last minute.
	dateTree(t, m.skills(), time.Now().Add(-2*time.Minute))
	if err := RunAgent([]string{"enroll", "--server", srv.URL, "--token", "e2e-owner", "--env", m.name, "--config", m.config, "--allow-apply", "--skip-terminal-setup"}, io.Discard, "test"); err != nil {
		t.Fatal(err)
	}
	c, err := loadAgentConfig(m.config)
	if err != nil {
		t.Fatal(err)
	}
	cycle := func() {
		t.Helper()
		if err := RunAgent([]string{"run", "--once", "--config", m.config}, io.Discard, "test"); err != nil {
			t.Fatal(err)
		}
	}
	compare := func() store.SharedSkillComparison {
		t.Helper()
		var out store.SharedSkillComparison
		if err := json.Unmarshal([]byte(call("GET", "/api/v2/sync/skills/compare?agentId="+c.ID, "", 200)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	would := func(when string, want store.LibraryFollow) {
		t.Helper()
		got := compare().Library
		want.State, want.ReportedAt = "compared", got.ReportedAt
		if got.ReportedAt == 0 || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: following would change %+v; want %+v", when, got, want)
		}
	}
	choose := func(from, to store.SkillPolicy) {
		t.Helper()
		call("PATCH", "/api/v2/sync/skills/policy", `{"agentId":"`+c.ID+`","expected":"`+string(from)+`","policy":"`+string(to)+`"}`, 200)
	}
	has := func(when, name, body string) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(m.skills(), name, "SKILL.md")); err != nil || string(got) != text(name, body) {
			t.Fatalf("%s: %s is %q / %v; want the text %q", when, name, got, err, body)
		}
	}

	before := homeTree(t, m.skills())
	cycle()
	cycle()
	if after := homeTree(t, m.skills()); !reflect.DeepEqual(before, after) {
		t.Fatalf("Scan only changed the skills folder: %v; before %v", after, before)
	}
	would("in Scan only", store.LibraryFollow{Add: []string{"missing"}, Replace: []string{"changed", "linked"}, Remove: []store.LibraryFollowRemoval{{Name: "archived", Reason: "archived"}}, Leave: 1})

	own, target := homeTree(t, filepath.Join(m.skills(), "own")), homeTree(t, elsewhere)
	choose(store.SkillPolicyScan, store.SkillPolicyLegacy)
	cycle()
	has("after choosing it", "missing", "reet")
	has("after choosing it", "changed", "reet")
	has("after choosing it", "linked", "reet")
	if after := homeTree(t, elsewhere); !reflect.DeepEqual(target, after) {
		t.Fatalf("the folder a skill was linked to changed: %v; before %v", after, target)
	}
	if m.present(t, "archived") {
		t.Fatal("the Archived skill is still on the machine")
	}
	if after := homeTree(t, filepath.Join(m.skills(), "own")); !reflect.DeepEqual(own, after) {
		t.Fatalf("a skill reet does not know changed: %v; before %v", after, own)
	}
	kept, err := listBackups(m.home)
	if err != nil || len(kept) != 3 {
		t.Fatalf("kept copies: %+v / %v", kept, err)
	}
	for _, b := range kept {
		if got, err := os.ReadFile(filepath.Join(b.Path, "SKILL.md")); err != nil || string(got) != text(b.Name, "machine") || !strings.Contains(b.Path, ".reet-backups") {
			t.Fatalf("the kept copy of %s at %s is %q / %v", b.Name, b.Path, got, err)
		}
	}
	nothing := store.LibraryFollow{Add: []string{}, Replace: []string{}, Remove: []store.LibraryFollowRemoval{}, Leave: 1}
	would("once it follows", nothing)

	// Out of it, a change in reet stays in reet. Back in it, the change comes.
	choose(store.SkillPolicyLegacy, store.SkillPolicyScan)
	save("missing", "edited")
	left := homeTree(t, m.skills())
	cycle()
	if after := homeTree(t, m.skills()); !reflect.DeepEqual(left, after) {
		t.Fatalf("a machine that left the library was changed: %v; before %v", after, left)
	}
	changed := nothing
	changed.Replace = []string{"missing"}
	would("back in Scan only", changed)
	choose(store.SkillPolicyScan, store.SkillPolicyLegacy)
	cycle()
	has("on its return", "missing", "edited")

	// Follow Core gives it an older revision than the library's. Following the
	// library again brings that one up to date too.
	choose(store.SkillPolicyLegacy, store.SkillPolicyCore)
	save("from-core", "pinned")
	pin := latest("from-core")
	if err := st.SetCoreSkillsFor(uid, 0, []store.CoreSkillMember{pin}); err != nil {
		t.Fatal(err)
	}
	save("from-core", "newer")
	cycle()
	v := compare()
	add, err := json.Marshal(map[string]any{"agentId": c.ID, "name": "from-core", "revision": pin.Revision, "reportedAt": v.ReportedAt, "version": v.Core.Version})
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/v2/sync/skills/core-add", string(add), 202)
	cycle()
	has("from Core", "from-core", "pinned")
	changed.Replace = []string{"from-core"}
	would("in Follow Core", changed)
	dateTree(t, filepath.Join(m.skills(), "from-core"), time.Now().Add(-2*time.Minute))
	choose(store.SkillPolicyCore, store.SkillPolicyLegacy)
	cycle()
	has("back from Core", "from-core", "newer")
	would("back from Core", nothing)

	// A broken link stops the content report, in a folder that does not follow
	// and in a project too, though another project is scanned after it.
	c.Projects = []string{t.TempDir(), t.TempDir()}
	if err := writePrivate(m.config, c); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(m.home, ".codex"), filepath.Join(c.Projects[0], ".claude")} {
		broken := filepath.Join(dir, "skills", "broken")
		symlink(t, filepath.Join(m.home, "nowhere"), broken)
		if err := RunAgent([]string{"run", "--once", "--config", m.config}, io.Discard, "test"); err == nil {
			t.Fatalf("a cycle with %s reported a whole scan", broken)
		}
		if got := compare().Library; got.State != "incomplete" {
			t.Fatalf("with %s: %+v; want incomplete", broken, got)
		}
		if err := os.Remove(broken); err != nil {
			t.Fatal(err)
		}
		cycle()
		would("once the link is gone", nothing)
	}
}

func onRemovalList(t *testing.T, st *store.Store, uid int64, name string) bool {
	t.Helper()
	removals, err := st.SkillRemovalsFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range removals {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func agentTestRequest(t *testing.T, server, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, server+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Reet-Token", "e2e-owner")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// TestMachinesInstallSkillsWithoutAccounts runs the install path in the two
// sign-in modes that have no accounts: the machine fetches its skills with its
// own secret (and, with a shared token, that token), while the browser's
// private skill routes stay closed.
func TestMachinesInstallSkillsWithoutAccounts(t *testing.T) {
	for _, mode := range []api.AuthMode{api.AuthNone, api.AuthToken} {
		t.Run(string(mode), func(t *testing.T) {
			token := ""
			if mode == api.AuthToken {
				token = "e2e-owner"
			}
			t.Setenv("REET_TOKEN", token)
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			st, err := storetest.Open(t)
			if err != nil {
				t.Fatal(err)
			}
			uid, _ := st.DefaultOwner()
			dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "offline", 500) }))
			settled := func() time.Time { return time.Now().Add(-store.SkillGrace - time.Second) }
			h := api.New(st, meta.Fetcher{Client: dead.Client(), PageBase: dead.URL + "/", APIBase: dead.URL}, token, api.WithAuthMode(mode), api.WithSkillFetcher(e2eFetcher{}), api.WithSkillClock(settled))
			srv := httptest.NewServer(h)
			t.Cleanup(func() { srv.Close(); h.Close(); st.Close(); dead.Close() })

			home := t.TempDir()
			config := filepath.Join(home, ".config", "reet", "agent.json")
			t.Setenv("HOME", home)
			legacySkillMachine(t, st, uid, srv.URL, "studio", home, config)
			code, body := agentTestRequest(t, srv.URL, "POST", "/api/skills", `{"input":"https://www.skills.sh/vercel-labs/skills/find-skills"}`)
			if code != 200 {
				t.Fatalf("add: %d %s", code, body)
			}
			var item string
			for deadline := time.Now().Add(10 * time.Second); item == ""; {
				d, err := st.DesiredSkillsFor(uid, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				for _, a := range d.Active {
					if a.Name == "find-skills" {
						item = a.Item
					}
				}
				if item == "" && time.Now().After(deadline) {
					t.Fatalf("the controller never got the skill's files: %+v", d)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := RunAgent([]string{"run", "--once", "--config", config}, io.Discard, "test"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(home, ".agents", "skills", "find-skills", "SKILL.md")); err != nil {
				t.Fatal("not installed:", err)
			}
			if h, _ := st.SkillHealthFor(uid, time.Now()); h[item].State != "ok" {
				t.Fatalf("health %+v", h[item])
			}
			if code, _ := agentTestRequest(t, srv.URL, "GET", "/api/v2/skill-bundles", ""); code != 403 {
				t.Fatal("the browser route opened:", code)
			}
		})
	}
}

// TestKeepAgainAfterDeleteTakesTheNewCopy keeps a skill found on a machine,
// deletes it, and keeps a different skill of the same name: the machine is
// asked for its files a second time and reet ends up with the new ones.
func TestKeepAgainAfterDeleteTakesTheNewCopy(t *testing.T) {
	t.Setenv("REET_TOKEN", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := st.DefaultOwner()
	if _, err = st.CreateAPIToken(uid, "owner", auth.HashToken("e2e-owner")); err != nil {
		t.Fatal(err)
	}
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "offline", 500) }))
	settled := func() time.Time { return time.Now().Add(-store.SkillGrace - time.Second) }
	h := api.New(st, meta.Fetcher{Client: dead.Client(), PageBase: dead.URL + "/", APIBase: dead.URL}, "", api.WithAuthMode(api.AuthAccounts), api.WithSkillFetcher(e2eFetcher{}), api.WithSkillClock(settled))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close(); dead.Close() })

	m := e2eMachine{name: "studio", home: t.TempDir()}
	m.config = filepath.Join(m.home, ".config", "reet", "agent.json")
	t.Setenv("HOME", m.home)
	legacySkillMachine(t, st, uid, srv.URL, "studio", m.home, m.config)
	cycle := func(n int) {
		t.Helper()
		for range n {
			if err := RunAgent([]string{"run", "--once", "--config", m.config}, io.Discard, "test"); err != nil {
				t.Fatal(err)
			}
		}
	}
	write := func(text string) {
		t.Helper()
		dir := filepath.Join(m.skills(), "cq")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: cq\ndescription: Made on this machine\n---\n"+text+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	post := func(path, body string) {
		t.Helper()
		if code, out := agentTestRequest(t, srv.URL, "POST", path, body); code/100 != 2 {
			t.Fatalf("POST %s: %d %s", path, code, out)
		}
	}
	// keep asks for cq and cycles until reet lists it, returning its item.
	keep := func(rounds int) string {
		t.Helper()
		post("/api/v2/skills/new", `{"names":["cq"],"action":"keep"}`)
		for range rounds {
			cycle(1)
			d, err := st.DesiredSkillsFor(uid, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range d.Active {
				if a.Name == "cq" {
					return a.Item
				}
			}
		}
		return ""
	}
	write("First version.")
	cycle(1)
	first := keep(8)
	if first == "" {
		t.Fatal("the first Keep never got the machine's files")
	}
	post("/api/v2/skills/delete", `{"ids":["`+first+`"]}`)
	cycle(3)
	write("Second, different version.")
	cycle(1)
	second := keep(8)
	if second == "" {
		t.Fatal("the second Keep never got the machine's files")
	}
	if needs, _ := st.SkillsNeedingCopyFor(uid); len(needs) != 0 {
		t.Fatalf("still copying: %+v", needs)
	}
}
