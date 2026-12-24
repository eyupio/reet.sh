package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

func TestHostedSkillsPublicationAndOwnership(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	bob, _ := st.CreateUser("other@example.com", "Other", "member", "hash")
	viewer, _ := st.CreateUser("viewer@example.com", "Viewer", "viewer", "hash")
	tokens := map[int64]string{}
	for _, u := range []store.User{alice, bob, viewer} {
		token := fmt.Sprintf("hosted-%d", u.ID)
		tokens[u.ID] = token
		st.CreateAPIToken(u.ID, "test", auth.HashToken(token))
	}
	call := func(uid int64, method, path string, in any) (int, string) {
		t.Helper()
		body := ""
		if in != nil {
			b, _ := json.Marshal(in)
			body = string(b)
		}
		if uid == 0 {
			return do(t, srv, method, path, body)
		}
		return do(t, srv, method, path, body, "X-Reet-Token", tokens[uid])
	}
	expect := func(uid int64, method, path string, in any, want int) string {
		t.Helper()
		code, body := call(uid, method, path, in)
		if code != want {
			t.Fatalf("%s %s as %d: %d %s; want %d", method, path, uid, code, body, want)
		}
		return body
	}
	expect(0, "GET", "/api/v2/hosting", nil, 401)
	expect(0, "POST", "/api/v2/hosting/username", map[string]string{"username": "anon"}, 401)
	expect(viewer.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "viewer"}, 403)
	expect(alice.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "api"}, 400)
	expect(alice.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "docs"}, 400)
	expect(alice.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "alice"}, 200)
	// A page that can't read reet afterwards still knows whose name it is: only another person's has the code.
	if body := expect(bob.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "alice"}, 409); !strings.Contains(body, `"code":"username-taken"`) {
		t.Fatalf("a taken username: %s", body)
	}
	if body := expect(alice.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "new-name"}, 409); strings.Contains(body, "username-taken") {
		t.Fatalf("a second username: %s", body)
	}
	expect(bob.ID, "POST", "/api/v2/hosting/username", map[string]string{"username": "bob"}, 200)
	sk := store.HostedSkill{Content: "---\nname: reet-demo\ndescription: |\n  A hosted skill.\n---\n\nFollow these instructions. <script>alert(1)</script>\n", Files: map[string][]byte{"references/help.md": []byte("Supporting text"), "assets/data.bin": {0, 1, 255}}}
	expect(alice.ID, "PUT", "/api/v2/hosting/skills/reet-demo", sk, 200)
	expect(viewer.ID, "PUT", "/api/v2/hosting/skills/reet-demo", sk, 403)
	if body := expect(bob.ID, "GET", "/api/v2/hosting", nil, 200); strings.Contains(body, "Follow these instructions") {
		t.Fatal("another account read a draft")
	}
	paths := []string{"/alice/reet-demo", "/alice/reet-demo/SKILL.md", "/alice/reet-demo/.well-known/agent-skills/index.json", "/alice/reet-demo/.well-known/agent-skills/reet-demo/references/help.md"}
	for _, path := range paths {
		expect(0, "GET", path, nil, 404)
	}
	expect(bob.ID, "DELETE", "/api/v2/hosting/skills/reet-demo", nil, 404)
	sk.Published = true
	expect(alice.ID, "PUT", "/api/v2/hosting/skills/reet-demo", sk, 200)
	page := expect(0, "GET", "/alice/reet-demo", nil, 200)
	if strings.Contains(page, "<script>alert") || !strings.Contains(page, "npx skills@1.7.4 add "+srv.URL+"/alice/reet-demo") || !strings.Contains(page, "Run `npx skills@1.7.4 use &#34;"+srv.URL+"/alice/reet-demo&#34; --skill &#34;reet-demo&#34;` and follow the generated skill instructions now.") {
		t.Fatalf("unsafe page or wrong install command: %s", page)
	}
	for _, want := range []string{
		`name="robots" content="index,follow"`,
		`rel="canonical" href="` + srv.URL + `/alice/reet-demo"`,
		`property="og:url" content="` + srv.URL + `/alice/reet-demo"`,
		`property="og:image" content="` + srv.URL + `/og-image.png"`,
		`"@type":"SoftwareSourceCode"`,
		`"@type":"BreadcrumbList"`,
		`"dateModified":"20`,
		` · updated <time datetime="20`,
		`href="/community"`,
		`href="/skill-page.css"`,
		`src="/skill-page.js"`,
		`id="way-install"`,
		`id="way-prompt"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("hosted page missing %s", want)
		}
	}
	// Its look and its one script come from this origin; nothing inline may run or style it.
	res, err := http.Get(srv.URL + "/alice/reet-demo")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "style-src 'self'") || strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("hosted page policy: %s", csp)
	}
	if strings.Contains(page, "<script>") || strings.Contains(page, " style=") {
		t.Error("hosted page carries an inline script or style its policy would block")
	}
	if body := expect(0, "GET", "/alice/reet-demo/SKILL.md", nil, 200); body != sk.Content {
		t.Fatal("changed skill contents")
	}
	raw := expect(0, "GET", "/alice/reet-demo/.well-known/agent-skills/index.json", nil, 200)
	var index struct {
		Skills []struct {
			Name, Description string
			Files             []string
		}
	}
	if json.Unmarshal([]byte(raw), &index) != nil || len(index.Skills) != 1 || index.Skills[0].Name != "reet-demo" || len(index.Skills[0].Files) != 3 {
		t.Fatalf("invalid CLI index: %s", raw)
	}
	if body := expect(0, "GET", paths[3], nil, 200); body != "Supporting text" {
		t.Fatal(body)
	}
	if body := expect(0, "GET", "/alice/reet-demo/.well-known/agent-skills/reet-demo/assets/data.bin", nil, 200); body != string([]byte{0, 1, 255}) {
		t.Fatal("binary file was corrupted")
	}
	expect(0, "GET", "/alice/reet-demo/.well-known/agent-skills/wrong/SKILL.md", nil, 404)
	// The same name in another namespace cannot replace the first author's skill.
	other := sk
	other.Content = strings.Replace(sk.Content, "Follow these instructions.", "Other author's instructions.", 1)
	expect(bob.ID, "PUT", "/api/v2/hosting/skills/reet-demo", other, 200)
	if body := expect(0, "GET", "/alice/reet-demo/SKILL.md", nil, 200); body != sk.Content {
		t.Fatal("another author replaced the skill")
	}
	// Bob's library already has a reet-demo of his own, so he cannot add
	// Alice's under the same name until he deletes his.
	expect(bob.ID, "POST", "/api/skills", map[string]string{"input": srv.URL + "/alice/reet-demo"}, 409)
	expect(bob.ID, "DELETE", "/api/v2/hosting/skills/reet-demo", nil, 200)
	// Both the URL and its copied command add the same hosted reference.
	for _, input := range []string{srv.URL + "/alice/reet-demo", "npx skills add " + srv.URL + "/alice/reet-demo"} {
		body := expect(bob.ID, "POST", "/api/skills", map[string]string{"input": input}, 200)
		if !strings.Contains(body, `"sourceType":"hosted"`) {
			t.Fatal(body)
		}
	}
	var shelf listResp
	raw = expect(bob.ID, "GET", "/api/skills", nil, 200)
	json.Unmarshal([]byte(raw), &shelf)
	var aliceSkill store.Skill
	for _, item := range shelf.Skills {
		if strings.HasSuffix(item.Source, "/alice") {
			aliceSkill = item
		}
	}
	if aliceSkill.ID == "" || aliceSkill.SourceType != "hosted" || aliceSkill.Status != store.SkillActive {
		t.Fatalf("hosted references not deduplicated or not Active: %s", raw)
	}
	if got := installCommand(aliceSkill); got != "npx skills@1.7.4 add "+srv.URL+"/alice/reet-demo --skill reet-demo" {
		t.Fatal(got)
	}
	// The skills CLI matches on the skill's own name, so a name that is not the
	// folder name is offered as well, quoted for a shell.
	named := store.Skill{Name: "SVG Logo Designer", Slug: "svg-logo-designer", Source: "rknall/claude-skills", SourceType: "github"}
	if got := installCommand(named); got != "npx skills@1.7.4 add https://github.com/rknall/claude-skills --skill svg-logo-designer 'SVG Logo Designer'" {
		t.Fatal(got)
	}
	shelfHas := func(uid int64, skillID string) bool {
		t.Helper()
		return strings.Contains(expect(uid, "GET", "/api/skills", nil, 200), `"id":"`+skillID+`"`)
	}
	if !shelfHas(alice.ID, aliceSkill.ID) || !shelfHas(bob.ID, aliceSkill.ID) {
		t.Fatal("published skill missing from a shelf")
	}
	sk.Published = false
	expect(alice.ID, "PUT", "/api/v2/hosting/skills/reet-demo", sk, 200)
	if shelfHas(alice.ID, aliceSkill.ID) || shelfHas(bob.ID, aliceSkill.ID) {
		t.Fatal("unpublished skill stayed on a shelf")
	}
	for _, path := range paths {
		expect(0, "GET", path, nil, 404)
	}
	expect(bob.ID, "POST", "/api/skills", map[string]string{"input": srv.URL + "/alice/reet-demo"}, 400)
	sk.Published = true
	expect(alice.ID, "PUT", "/api/v2/hosting/skills/reet-demo", sk, 200)
	if !shelfHas(alice.ID, aliceSkill.ID) || !shelfHas(bob.ID, aliceSkill.ID) {
		t.Fatal("republished skill did not return to its shelves")
	}
	if err := st.SetUserDisabled(alice.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		expect(0, "GET", path, nil, 404)
	}
	st.SetUserDisabled(alice.ID, false)
	expect(alice.ID, "DELETE", "/api/v2/hosting/skills/reet-demo", nil, 200)
	if shelfHas(alice.ID, aliceSkill.ID) || shelfHas(bob.ID, aliceSkill.ID) {
		t.Fatal("deleted skill stayed on a shelf")
	}
	for _, path := range paths {
		expect(0, "GET", path, nil, 404)
	}
	// Account deletion leaves the username reserved against install-link takeover.
	if err := st.DeleteUser(alice.ID); err != nil {
		t.Fatal(err)
	}
	newcomer, _ := st.CreateUser("new@example.com", "New", "member", "hash")
	if err := st.ClaimPublishingUsername(newcomer.ID, "alice"); err != store.ErrNamespaceTaken {
		t.Fatalf("deleted username was reusable: %v", err)
	}
}

func TestHostedRoutingPreservesApplicationPages(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hosted")) })
	spa := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("spa")) })
	handler := WithHostedPages(api, spa)
	for path, want := range map[string]string{"/": "spa", "/account": "spa", "/machines": "spa", "/machines?view=compare": "spa", "/sync": "spa", "/sync/advanced": "spa", "/sync/advanced?machine=dev": "spa", "/sync/advanced/": "spa", "/sync/other": "hosted", "/sync/advanced/more": "hosted", "/setups": "spa", "/machines/demo": "hosted", "/projects": "spa", "/projects/0123456789abcdef0123456789abcdef": "spa", "/projects/abc/": "spa", "/hosting": "spa", "/lists/1": "spa", "/factory": "spa", "/prompts": "spa", "/usage": "spa", "/desks": "spa", "/desks/0123456789abcdef0123456789abcdef": "spa", "/desks/0123456789abcdef0123456789abcdef/": "spa", "/desks/a/b": "spa", "/api/skills": "spa", "/alice/reet-demo": "hosted", "/alice/reet-demo/.well-known/agent-skills/index.json": "hosted", "/l/abc": "spa", "/l/abc/": "spa", "/l/abc/other": "spa", "/l/abc/.well-known": "spa", "/l/abc/.well-known/agent-skills": "spa", "/l/abc/.well-known/agent-skills/index.json": "hosted", "/l/abc/.well-known/agent-skills/reet-x/SKILL.md": "hosted", "/l/abc/.well-known/agent-skills/reet-x/references/help.md": "hosted", "/l/.well-known/agent-skills/index.json": "spa"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Body.String() != want {
			t.Errorf("%s routed to %s", path, response.Body.String())
		}
	}
}

func TestHostedPrefixPreferenceRenameAndShelf(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	token := "hosted-prefix-token"
	st.CreateAPIToken(alice.ID, "test", auth.HashToken(token))
	call := func(method, path, body string) (int, string) {
		return do(t, srv, method, path, body, "X-Reet-Token", token)
	}
	expect := func(method, path, body string, want int) string {
		t.Helper()
		code, out := call(method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s; want %d", method, path, code, out, want)
		}
		return out
	}
	expect("POST", "/api/v2/hosting/username", `{"username":"alice"}`, 200)
	// The default profile prefixes new hosted skills with reet-.
	out := expect("PUT", "/api/v2/hosting/skills/demo", `{"content":"---\nname: demo\ndescription: A skill.\n---\n\nInstructions.\n","files":{}}`, 400)
	if !strings.Contains(out, `"skill names must start with reet-. Add the prefix or change it in Account → Profile."`) {
		t.Fatalf("save without the prefix says %s", out)
	}
	// A custom prefix replaces the default.
	expect("PATCH", "/api/v2/profile", `{"hostedPrefix":"acme"}`, 200)
	expect("PUT", "/api/v2/hosting/skills/acme-demo", `{"content":"---\nname: acme-demo\ndescription: A skill.\n---\n\nInstructions.\n","files":{}}`, 200)
	expect("PUT", "/api/v2/hosting/skills/acme-demo", `{"content":"---\nname: acme-demo\ndescription: A skill.\n---\n\nInstructions.\n","files":{},"published":true}`, 200)
	var shelf listResp
	json.Unmarshal([]byte(expect("GET", "/api/skills", "", 200)), &shelf)
	if len(shelf.Skills) != 1 || shelf.Skills[0].Status != store.SkillActive || shelf.Skills[0].SourceType != "hosted" {
		t.Fatalf("published skill not added as Active: %+v", shelf.Skills)
	}
	oldID := shelf.Skills[0].ID
	var created struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal([]byte(expect("POST", "/api/v2/lists", `{"name":"Try list"}`, 200)), &created)
	expect("POST", fmt.Sprintf("/api/v2/lists/%d/skills", created.ID), fmt.Sprintf(`{"input":%q}`, srv.URL+"/alice/acme-demo"), 200)
	// Renaming keeps the prefix, rewrites the bundle name and moves references.
	body := expect("POST", "/api/v2/hosting/skills/acme-demo/rename", `{"name":"acme-renamed"}`, 200)
	if !strings.Contains(body, `"slug":"acme-renamed"`) || !strings.Contains(body, "name: acme-renamed") {
		t.Fatalf("rename did not rewrite the bundle: %s", body)
	}
	expect("GET", "/alice/acme-demo", "", 404)
	expect("GET", "/alice/acme-renamed", "", 200)
	shelf = listResp{}
	json.Unmarshal([]byte(expect("GET", "/api/skills", "", 200)), &shelf)
	if len(shelf.Skills) != 1 || shelf.Skills[0].ID == oldID || shelf.Skills[0].Slug != "acme-renamed" {
		t.Fatalf("rename did not move the shelf reference: %+v", shelf.Skills)
	}
	var detail struct {
		Skills []store.Skill `json:"skills"`
	}
	json.Unmarshal([]byte(expect("GET", fmt.Sprintf("/api/v2/lists/%d", created.ID), "", 200)), &detail)
	if len(detail.Skills) != 1 || detail.Skills[0].Slug != "acme-renamed" {
		t.Fatalf("rename did not move the list reference: %+v", detail.Skills)
	}
	out = expect("POST", "/api/v2/hosting/skills/acme-renamed/rename", `{"name":"bare"}`, 400)
	if !strings.Contains(out, `"skill names must start with acme-. Add the prefix or change it in Account → Profile."`) {
		t.Fatalf("rename without the prefix says %s", out)
	}
	// Turning the prefix off allows bare names for new skills.
	expect("PATCH", "/api/v2/profile", `{"hostedPrefix":""}`, 200)
	expect("PUT", "/api/v2/hosting/skills/bare", `{"content":"---\nname: bare\ndescription: A skill.\n---\n\nInstructions.\n","files":{}}`, 200)
}

// One live library item per name: adding a link, writing a skill or uploading
// content under a name the library already has is refused with 409.
func TestLibraryNameAlreadyTakenIsAConflict(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	owner, _ := st.CreateUser("names@example.com", "Names", "member", "hash")
	st.CreateAPIToken(owner.ID, "test", auth.HashToken("names-token"))
	call := func(method, path string, in any) (int, string) {
		t.Helper()
		body := ""
		if s, ok := in.(string); ok {
			body = s
		} else if in != nil {
			b, _ := json.Marshal(in)
			body = string(b)
		}
		return do(t, srv, method, path, body, "X-Reet-Token", "names-token")
	}
	// Written skills take the account's default name prefix, so the name is one.
	name := store.DefaultHostedPrefix + "notes"
	if code, body := call("POST", "/api/skills", `{"input":"https://www.skills.sh/someone/skills/`+name+`"}`); code != 200 {
		t.Fatalf("first add: %d %s", code, body)
	}
	if code, body := call("POST", "/api/skills", `{"input":"https://www.skills.sh/someone-else/skills/`+name+`"}`); code != 409 || !strings.Contains(body, "already in your library") {
		t.Fatalf("a second source of the name: %d %s", code, body)
	}
	if code, body := call("POST", "/api/v2/hosting/username", map[string]string{"username": "names"}); code != 200 {
		t.Fatalf("username: %d %s", code, body)
	}
	written := store.HostedSkill{Content: "---\nname: " + name + "\ndescription: Mine\n---\nBody\n"}
	if code, body := call("PUT", "/api/v2/hosting/skills/"+name, written); code != 409 {
		t.Fatalf("a written skill took a library name: %d %s", code, body)
	}
}

// A machine copy of an Archived skill, reported with a source other than the
// skill's own, is a sighting: no scan, first or repeated, makes it Active or
// takes its name off the removal list. Only a person's stage action does.
func TestRepeatScanOfAnArchivedSkillLeavesItArchived(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	owner, _ := st.CreateUser("scans@example.com", "Scans", "member", "hash")
	st.CreateAPIToken(owner.ID, "test", auth.HashToken("scan-token"))
	if err := st.ClaimPublishingUsername(owner.ID, "scanner"); err != nil {
		t.Fatal(err)
	}
	name := store.DefaultHostedPrefix + "scanned"
	if _, err := st.SaveHostedSkill(owner.ID, store.HostedSkill{Slug: name, Content: "---\nname: " + name + "\ndescription: Written\n---\nBody\n"}); err != nil {
		t.Fatal(err)
	}
	items, err := st.LibraryFor(owner.ID)
	if err != nil || len(items) != 1 || items[0].RevisionID == "" {
		t.Fatal("written skill missing its copy", items, err)
	}
	item := items[0]
	if err = st.SetSkillStatusFor(owner.ID, []string{item.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	scan := `{"items":[{"name":"` + name + `","source":"someone/else","host":"laptop","agent":"claude","path":"/home/u/.claude/skills"}]}`
	for i := 1; i <= 3; i++ {
		if code, body := do(t, srv, "POST", "/api/import", scan, "X-Reet-Token", "scan-token"); code != 200 {
			t.Fatalf("scan %d: %d %s", i, code, body)
		}
		got, err := st.LibraryItemFor(owner.ID, item.ID)
		if err != nil || got.Status != store.SkillArchived {
			t.Fatalf("scan %d changed the status: %+v %v", i, got, err)
		}
		removals, err := st.SkillRemovalsFor(owner.ID)
		if err != nil || len(removals) != 1 || removals[0].Name != name || removals[0].Reason != "archived" {
			t.Fatalf("scan %d changed the removal list: %+v %v", i, removals, err)
		}
	}
}

// A written skill cannot take a name the library already has: saving a new one
// and renaming one onto it are both 409.
func TestHostedSaveAndRenameRefuseATakenLibraryName(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	token := "hosted-taken-token"
	st.CreateAPIToken(alice.ID, "test", auth.HashToken(token))
	expect := func(method, path, body string, want int) {
		t.Helper()
		if code, out := do(t, srv, method, path, body, "X-Reet-Token", token); code != want {
			t.Fatalf("%s %s: %d %s; want %d", method, path, code, out, want)
		}
	}
	expect("POST", "/api/v2/hosting/username", `{"username":"alice"}`, 200)
	expect("PATCH", "/api/v2/profile", `{"hostedPrefix":""}`, 200)
	if _, err := st.UpsertFor(alice.ID, ref.Ref{ID: "a/b/Taken-Name", Source: "a/b", Slug: "Taken-Name", SourceType: "github", URL: "https://www.skills.sh/a/b/Taken-Name"}, store.Patch{}); err != nil {
		t.Fatal(err)
	}
	content := func(name string) string {
		return fmt.Sprintf(`{"content":"---\nname: %s\ndescription: A skill.\n---\n\nInstructions.\n","files":{}}`, name)
	}
	expect("PUT", "/api/v2/hosting/skills/taken-name", content("taken-name"), 409)
	expect("PUT", "/api/v2/hosting/skills/mine", content("mine"), 200)
	expect("POST", "/api/v2/hosting/skills/mine/rename", `{"name":"taken-name"}`, 409)
}

// hostedHostEnv is a server with one author, alice, whose requests can name
// the address they came in by.
func hostedHostEnv(t *testing.T) (call func(host, method, path string, in any) int, visible func() []string, st *store.Store, uid int64, h *Server) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	h = New(st, deadFetcher(t), "", WithAuthMode(AuthAccounts))
	t.Cleanup(func() { h.Close(); st.Close() })
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	st.CreateAPIToken(alice.ID, "test", auth.HashToken("hosted-host"))
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	call = func(host, method, path string, in any) int {
		t.Helper()
		var body []byte
		if in != nil {
			body, _ = json.Marshal(in)
		}
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Reet-Token", "hosted-host")
		if host == "reet.example.com" {
			req.Header.Set("X-Forwarded-Proto", "https")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Logf("%s %s at %s: %d %s", method, path, host, rec.Code, rec.Body.String())
		}
		return rec.Code
	}
	visible = func() []string {
		t.Helper()
		shelf, _, err := st.ListFor(alice.ID, store.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, sk := range shelf {
			ids = append(ids, sk.ID)
		}
		return ids
	}
	return call, visible, st, alice.ID, h
}

// A skill published at the public address is unpublished, saved again and
// deleted while browsing by another one. Its catalogue row is the same row
// throughout.
func TestHostedSkillIsOneRowFromEveryAddress(t *testing.T) {
	call, visible, _, _, _ := hostedHostEnv(t)
	sk := store.HostedSkill{Content: "---\nname: reet-x\ndescription: A hosted skill.\n---\n\nInstructions\n", Published: true}
	const id = "hosted/reet.example.com/alice/reet-x"
	if code := call("reet.example.com", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	if got := visible(); len(got) != 1 || got[0] != id {
		t.Fatalf("published: %v", got)
	}
	sk.Published = false
	if code := call("localhost:8080", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("unpublish: %d", code)
	}
	if got := visible(); len(got) != 0 {
		t.Fatalf("unpublished from another address, still in the catalogue: %v", got)
	}
	sk.Published = true
	if code := call("localhost:8080", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("publish again: %d", code)
	}
	if got := visible(); len(got) != 1 || got[0] != id {
		t.Fatalf("saved again from another address: %v", got)
	}
	if code := call("127.0.0.1:8080", "POST", "/api/v2/hosting/skills/reet-x/rename", map[string]string{"name": "reet-y"}); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if got := visible(); len(got) != 1 || got[0] != "hosted/reet.example.com/alice/reet-y" {
		t.Fatalf("renamed from another address: %v", got)
	}
	if code := call("127.0.0.1:8080", "DELETE", "/api/v2/hosting/skills/reet-y", nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if got := visible(); len(got) != 0 {
		t.Fatalf("deleted from another address, still in the catalogue: %v", got)
	}
}

// With a public address configured the row is named by it however the author
// browses, and a row made under an older address moves to it with its notes.
func TestHostedSkillRowUsesThePublicAddress(t *testing.T) {
	call, visible, st, uid, h := hostedHostEnv(t)
	sk := store.HostedSkill{Content: "---\nname: reet-x\ndescription: A hosted skill.\n---\n\nInstructions\n", Published: true}
	if code := call("localhost:8080", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	const old = "hosted/localhost:8080/alice/reet-x"
	if got := visible(); len(got) != 1 || got[0] != old {
		t.Fatalf("published before the public address was set: %v", got)
	}
	note := "Keep this note"
	if _, err := st.PatchFor(uid, old, store.Patch{Notes: &note}); err != nil {
		t.Fatal(err)
	}
	if err := h.ConfigureTerminalOrigin("https://reet.example.com"); err != nil {
		t.Fatal(err)
	}
	if code := call("localhost:8080", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("save again: %d", code)
	}
	shelf, _, err := st.ListFor(uid, store.Filter{})
	if err != nil || len(shelf) != 1 || shelf[0].ID != "hosted/reet.example.com/alice/reet-x" || shelf[0].Notes != note {
		t.Fatalf("after the public address was set: %+v %v", shelf, err)
	}
	// A new skill is named by the public address from the start.
	sk.Content = strings.Replace(sk.Content, "name: reet-x", "name: reet-new", 1)
	if code := call("localhost:8080", "PUT", "/api/v2/hosting/skills/reet-new", sk); code != 200 {
		t.Fatalf("publish a new skill: %d", code)
	}
	if got := visible(); len(got) != 2 || strings.Contains(strings.Join(got, " "), "localhost") {
		t.Fatalf("published with a public address: %v", got)
	}
}

func TestBuiltinSkillsServedPublicly(t *testing.T) {
	srv, _ := newAccountsSrvStore(t, "")
	for _, slug := range []string{"reet-repo-maintenance", "ruthless-ux-ui-designer"} {
		code, md := do(t, srv, "GET", "/eyupio/"+slug+"/SKILL.md", "")
		if code != 200 || !strings.Contains(md, "description:") {
			t.Fatalf("%s SKILL.md: %d", slug, code)
		}
		code, page := do(t, srv, "GET", "/eyupio/"+slug, "")
		if code != 200 {
			t.Fatalf("%s page: %d", slug, code)
		}
		// A skill shipped in the binary has no saved update time: its page must not claim one ("updated 1 Jan 1970").
		if strings.Contains(page, "1970") || strings.Contains(page, "dateModified") || strings.Contains(page, "updated <time") {
			t.Errorf("%s page claims an update date it does not have", slug)
		}
	}
	if code, _ := do(t, srv, "GET", "/eyupio/not-a-skill/SKILL.md", ""); code != 404 {
		t.Fatalf("unknown built-in: %d", code)
	}
}

// keptSkillWithAScript keeps a machine's skill "demo" for uid, one of whose files is an executable script, and returns
// its library item. It is not published.
func keptSkillWithAScript(t *testing.T, st *store.Store, uid int64) string {
	t.Helper()
	agent, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	files := []skillbundle.ContentFile{
		{Path: "SKILL.md", Data: []byte("---\nname: demo\ndescription: Machine instructions\n---\nUse this skill.\n")},
		{Path: "scripts/run.sh", Data: []byte("#!/bin/sh\necho hi\n"), Executable: true},
	}
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	if err = st.TouchEnvironmentFor(uid, "laptop", "agents", "", ""); err != nil {
		t.Fatal(err)
	}
	if err = st.RecordInventoryFor(uid, store.EnvironmentIDFor(uid, "laptop", "agents", ""), true, store.MachineInfo{}); err != nil {
		t.Fatal(err)
	}
	base := ""
	out, err := st.SaveMachineSkillImportFor(uid, agent.ID, store.MachineSkillImport{SchemaVersion: 1, RequestID: "machine_import_000001", ExpectedBase: &base, Agent: "agents", Name: "demo", Digest: m.Digest, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	library, err := st.LibraryFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	item := ""
	for _, it := range library {
		if it.BundleID == out.Bundle.ID {
			item = it.ID
		}
	}
	if item == "" {
		t.Fatal("the kept skill is not in the library")
	}
	return item
}

// The index of a page says which of its files are executable, so a copy made from it can run them; a page with none
// carries no such field.
func TestHostedIndexNamesTheExecutableFiles(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	item := keptSkillWithAScript(t, st, alice.ID)
	if _, err := st.PublishSkillFor(alice.ID, item, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveHostedSkill(alice.ID, store.HostedSkill{Slug: "plain", Content: "---\nname: plain\ndescription: d\n---\nbody\n", Published: true}); err != nil {
		t.Fatal(err)
	}
	index := func(slug string) string {
		code, body := do(t, srv, "GET", "/alice/"+slug+"/.well-known/agent-skills/index.json", "")
		if code != 200 {
			t.Fatalf("%s: %d %s", slug, code, body)
		}
		return body
	}
	var got struct {
		Skills []struct {
			Files      []string
			Executable []string
		}
	}
	if err := json.Unmarshal([]byte(index("demo")), &got); err != nil || len(got.Skills) != 1 || strings.Join(got.Skills[0].Executable, ",") != "scripts/run.sh" || len(got.Skills[0].Files) != 2 {
		t.Fatalf("index = %s", index("demo"))
	}
	if strings.Contains(index("plain"), "executable") {
		t.Fatalf("a page with no executable file names some: %s", index("plain"))
	}
}

// An index never lists an executable file that is not among its files, and never SKILL.md.
func TestHostedIndexNamesNoExecutableItDoesNotServe(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	alice, _ := st.CreateUser("author@example.com", "Author", "member", "hash")
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	item := keptSkillWithAScript(t, st, alice.ID)
	if _, err := st.PublishSkillFor(alice.ID, item, true); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`INSERT INTO private_skill_revision_files(user_id,bundle_id,revision_id,path,digest,executable) SELECT user_id,bundle_id,revision_id,'scripts/unserved.sh',digest,1 FROM private_skill_revision_files WHERE path='scripts/run.sh'`,
		`UPDATE private_skill_revision_files SET executable=1 WHERE path='SKILL.md'`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	code, body := do(t, srv, "GET", "/alice/demo/.well-known/agent-skills/index.json", "")
	var got struct {
		Skills []struct {
			Files      []string
			Executable []string
		}
	}
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil || len(got.Skills) != 1 || strings.Join(got.Skills[0].Executable, ",") != "scripts/run.sh" {
		t.Fatalf("index: %d %s", code, body)
	}
}

// Only publishing needs a username, on both routes that publish, and a draft started off the machines stays off until
// the Skills page's own route switches it on.
func TestHostedDraftNeedsNoUsernameAndStartsWithItsStatus(t *testing.T) {
	e := newReconcileEnv(t)
	expect := func(method, path, body string, want int) string {
		t.Helper()
		code, out := e.owner(t, method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s; want %d", method, path, code, out, want)
		}
		return out
	}
	body := func(name, more string) string {
		return `{"content":"---\nname: ` + name + `\ndescription: A skill.\n---\n\nInstructions.\n","files":{}` + more + `}`
	}
	type saved struct {
		Slug, Status, ItemID string
		Published            bool
	}
	read := func(raw string) (sk saved) {
		t.Helper()
		if err := json.Unmarshal([]byte(raw), &sk); err != nil {
			t.Fatal(err)
		}
		return sk
	}
	sent := func() []string {
		t.Helper()
		d, err := e.st.DesiredSkillsFor(e.uid, time.Now().Add(store.SkillGrace))
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, a := range d.Active {
			names = append(names, a.Name)
		}
		return names
	}
	const username = `"error":"Choose a publishing username first; it is the first part of every public address."`
	if out := expect("PUT", "/api/v2/hosting/skills/reet-one", body("reet-one", `,"published":true`), 400); !strings.Contains(out, `"code":"username-needed"`) || !strings.Contains(out, username) {
		t.Fatal(out)
	}
	expect("PUT", "/api/v2/hosting/skills/reet-one", body("reet-one", `,"status":"x"`), 400)
	one := read(expect("PUT", "/api/v2/hosting/skills/reet-one", body("reet-one", `,"status":"archived"`), 200))
	if one.Status != "archived" || one.ItemID == "" || one.Published {
		t.Fatalf("draft: %+v", one)
	}
	if out := expect("POST", "/api/v2/skills/"+one.ItemID+"/publish", `{"public":true}`, 409); !strings.Contains(out, `"code":"username-needed"`) || !strings.Contains(out, username) {
		t.Fatal(out)
	}
	expect("POST", "/api/v2/hosting/skills/reet-one/rename", `{"name":"bare"}`, 400)
	if two := read(expect("POST", "/api/v2/hosting/skills/reet-one/rename", `{"name":"reet-two"}`, 200)); two.Slug != "reet-two" || two.ItemID != one.ItemID || two.Status != "archived" {
		t.Fatalf("renamed: %+v", two)
	}
	var hosting struct{ Skills []saved }
	if json.Unmarshal([]byte(expect("GET", "/api/v2/hosting", "", 200)), &hosting) != nil || len(hosting.Skills) != 1 || hosting.Skills[0].ItemID != one.ItemID || hosting.Skills[0].Status != "archived" {
		t.Fatalf("hosting: %+v", hosting)
	}
	if got := sent(); len(got) != 0 {
		t.Fatalf("machines were sent %v", got)
	}
	// Edited from the library, the draft has no public page to have fallen behind.
	revision := struct{ Revision string }{}
	json.Unmarshal([]byte(expect("GET", "/api/v2/skills/"+one.ItemID+"/content", "", 200)), &revision)
	files, _ := json.Marshal([]skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: reet-two\ndescription: A skill.\n---\n\nFrom the library.\n")}})
	if out := expect("PUT", "/api/v2/skills/"+one.ItemID+"/content", `{"revision":"`+revision.Revision+`","files":`+string(files)+`}`, 200); strings.Contains(out, "publicProblem") {
		t.Fatal(out)
	}
	if out := expect("GET", "/api/v2/hosting", "", 200); !strings.Contains(out, "From the library.") {
		t.Fatalf("Write a skill kept the text from before: %s", out)
	}

	// Publishing changes who can read it, never what the machines have.
	expect("POST", "/api/v2/hosting/username", `{"username":"writer"}`, 200)
	for _, public := range []string{"true", "false", "true"} {
		expect("POST", "/api/v2/skills/"+one.ItemID+"/publish", `{"public":`+public+`}`, 200)
	}
	three := read(expect("PUT", "/api/v2/hosting/skills/reet-three", body("reet-three", `,"published":true,"status":"archived"`), 200))
	if !three.Published || three.Status != "archived" {
		t.Fatalf("saved published and off: %+v", three)
	}
	for _, sk := range []saved{one, three} {
		if it := e.item(t, sk.ItemID); it.Status != "archived" {
			t.Fatalf("publishing switched it on: %+v", it)
		}
	}
	if got := sent(); len(got) != 0 {
		t.Fatalf("publishing sent machines %v", got)
	}
	// The library entry is the owner's business, not a reader's.
	for _, path := range []string{"/writer/reet-three", "/writer/reet-three/.well-known/agent-skills/index.json"} {
		_, page := do(t, e.srv, "GET", path, "")
		if !strings.Contains(page, "reet-three") || strings.Contains(page, "itemId") || strings.Contains(page, three.ItemID) || strings.Contains(page, `"status"`) || strings.Contains(page, "archived") {
			t.Fatalf("%s: %s", path, page)
		}
	}
	expect("POST", "/api/v2/skills/status", `{"ids":["`+three.ItemID+`"],"status":"active"}`, 200)
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now().Add(2*store.SkillGrace))
	if err != nil || len(d.Active) != 1 || d.Active[0].Name != "reet-three" || len(d.Remove) != 0 {
		t.Fatalf("switched on: %+v %v", d, err)
	}
}

// A machine has its own skill by the name of a draft that is off. Nothing a machine sends, and neither decision about
// a new skill, by the route or by an agent, touches the draft or sends it out.
func TestKeepLeavesADraftOfTheNameAlone(t *testing.T) {
	e := newReconcileEnv(t)
	code, raw := e.owner(t, "PUT", "/api/v2/hosting/skills/reet-tidy", `{"content":"---\nname: reet-tidy\ndescription: A skill.\n---\n\nHalf written.\n","files":{},"status":"archived"}`)
	var draft store.HostedSkill
	if code != 200 || json.Unmarshal([]byte(raw), &draft) != nil {
		t.Fatalf("save: %d %s", code, raw)
	}
	e.poll(t, "", true)
	e.report(t, e.agent.ID, store.SkillReportEntry{Folder: "~/.agents/skills", Name: "reet-tidy", State: "unknown", Digest: strings.Repeat("a", 64)})
	e.scanImport(t, []string{"reet-tidy"})
	for _, action := range []string{"keep", "archive"} {
		if code, raw = e.owner(t, "POST", "/api/v2/skills/new", `{"names":["reet-tidy"],"action":"`+action+`"}`); code != 409 || !strings.Contains(raw, `"code":"not-new"`) {
			t.Fatalf("%s: %d %s", action, code, raw)
		}
	}
	e.settle()
	if requests, _, err := e.st.RemoteImportsFor(e.uid); err != nil || len(requests) != 0 {
		t.Fatalf("the machine was asked for its files: %+v %v", requests, err)
	}
	if it := e.item(t, draft.ItemID); it.Status != "archived" {
		t.Fatalf("the draft: %+v", it)
	}
	if code, raw = e.owner(t, "GET", "/api/v2/hosting", ""); code != 200 || !strings.Contains(raw, "Half written.") {
		t.Fatalf("the draft's text: %d %s", code, raw)
	}
	if d, err := e.st.DesiredSkillsFor(e.uid, time.Now().Add(time.Minute)); err != nil || len(d.Active) != 0 || len(d.Remove) != 0 {
		t.Fatalf("machines are told %+v %v", d, err)
	}
	if p := e.page(t, "archived"); len(p.NewOnMachines) != 0 || p.row(t, "reet-tidy").Status != "archived" {
		t.Fatalf("page: %+v", p)
	}
}
