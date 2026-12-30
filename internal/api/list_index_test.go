package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// listIndexEnv is a server in accounts mode with two authors, alice and bob,
// who publish hosted skills, and alice's lists. Link sharing is on.
type listIndexEnv struct {
	t     *testing.T
	srv   *httptest.Server
	st    *store.Store
	alice store.User
	bob   store.User
}

func newListIndexEnv(t *testing.T) *listIndexEnv {
	t.Helper()
	srv, st := newAccountsSrvStore(t, "")
	e := &listIndexEnv{t: t, srv: srv, st: st}
	for name, dst := range map[string]*store.User{"alice": &e.alice, "bob": &e.bob} {
		u, err := st.CreateUser(name+"@example.com", name, "member", "hash")
		if err != nil {
			t.Fatal(err)
		}
		st.CreateAPIToken(u.ID, "test", auth.HashToken("token-"+name))
		if err := st.ClaimPublishingUsername(u.ID, name); err != nil {
			t.Fatal(err)
		}
		*dst = u
	}
	if err := st.SetSetting("link_lists_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	return e
}

// as calls the API as a person; an empty name is someone who is not signed in.
func (e *listIndexEnv) as(who, method, path string, in any) (int, string) {
	e.t.Helper()
	body := ""
	if in != nil {
		b, _ := json.Marshal(in)
		body = string(b)
	}
	if who == "" {
		return do(e.t, e.srv, method, path, body)
	}
	return do(e.t, e.srv, method, path, body, "X-Reet-Token", "token-"+who)
}

func (e *listIndexEnv) mustAs(who, method, path string, in any) string {
	e.t.Helper()
	code, body := e.as(who, method, path, in)
	if code != 200 {
		e.t.Fatalf("%s %s as %q: %d %s", method, path, who, code, body)
	}
	return body
}

// publish saves a published hosted skill for who and returns its address.
func (e *listIndexEnv) publish(who, slug, description string, files map[string][]byte) string {
	e.t.Helper()
	sk := store.HostedSkill{
		Content:   "---\nname: " + slug + "\ndescription: " + description + "\n---\n\nInstructions from " + who + " for " + slug + "\n",
		Files:     files,
		Published: true,
	}
	e.mustAs(who, "PUT", "/api/v2/hosting/skills/"+slug, sk)
	return e.srv.URL + "/" + who + "/" + slug
}

func (e *listIndexEnv) newList(visibility string) store.ListDetail {
	e.t.Helper()
	var d store.ListDetail
	body := e.mustAs("alice", "POST", "/api/v2/lists", map[string]string{"name": "A " + visibility + " list", "visibility": visibility})
	if json.Unmarshal([]byte(body), &d) != nil || d.Slug == "" {
		e.t.Fatalf("new %s list: %s", visibility, body)
	}
	return d
}

func (e *listIndexEnv) add(listID int64, input string) {
	e.t.Helper()
	e.mustAs("alice", "POST", fmt.Sprintf("/api/v2/lists/%d/skills", listID), map[string]string{"input": input})
}

// addRow puts a hosted catalogue row, which no one here published, on a list.
func (e *listIndexEnv) addRow(listID int64, host, username, slug string) {
	e.t.Helper()
	rf := ref.Ref{ID: "hosted/" + host + "/" + username + "/" + slug, Source: host + "/" + username, Slug: slug, SourceType: "hosted", URL: "https://" + host + "/" + username + "/" + slug}
	if err := e.st.EnsureSkill(rf); err != nil {
		e.t.Fatal(err)
	}
	if err := e.st.AddListSkill(listID, rf.ID, "", e.alice.ID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *listIndexEnv) sql(query string, args ...any) {
	e.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(e.st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	res, err := db.Exec(query, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		e.t.Fatalf("%s changed %d rows, want 1", query, n)
	}
}

// get reads an address as someone who is not signed in, with its headers.
func (e *listIndexEnv) get(path string) (int, string, http.Header) {
	e.t.Helper()
	res, err := http.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

type indexDoc struct {
	Skills []struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Files       []string `json:"files"`
	} `json:"skills"`
}

func (e *listIndexEnv) index(slug string) indexDoc {
	e.t.Helper()
	code, body, _ := e.get("/l/" + slug + "/.well-known/agent-skills/index.json")
	var doc indexDoc
	if code != 200 || json.Unmarshal([]byte(body), &doc) != nil {
		e.t.Fatalf("index of %s: %d %s", slug, code, body)
	}
	return doc
}

func indexNames(doc indexDoc) []string {
	names := []string{}
	for _, sk := range doc.Skills {
		names = append(names, sk.Name)
	}
	return names
}

func TestListIndexServesPublishedHostedSkills(t *testing.T) {
	e := newListIndexEnv(t)
	address := e.publish("alice", "reet-list-demo", "A skill on a list.", map[string][]byte{"references/help.md": []byte("Help"), "assets/data.bin": {0, 1, 255}})
	list := e.newList("public")
	e.add(list.ID, address)

	code, body, header := e.get("/l/" + list.Slug + "/.well-known/agent-skills/index.json")
	if code != 200 {
		t.Fatalf("signed-out read: %d %s", code, body)
	}
	if !strings.HasPrefix(header.Get("Content-Type"), "application/json") {
		t.Fatalf("content type: %s", header.Get("Content-Type"))
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatal(err)
	}
	if _, has := raw["$schema"]; has {
		t.Fatalf("the index names a schema: %s", body)
	}
	var doc indexDoc
	json.Unmarshal([]byte(body), &doc)
	if len(doc.Skills) != 1 || doc.Skills[0].Name != "reet-list-demo" || doc.Skills[0].Description == "" || !reflect.DeepEqual(doc.Skills[0].Files, []string{"SKILL.md", "assets/data.bin", "references/help.md"}) {
		t.Fatalf("index: %s", body)
	}
	// An entry is what the skill's own index says of it.
	_, own, _ := e.get("/alice/reet-list-demo/.well-known/agent-skills/index.json")
	var ownRaw map[string][]any
	json.Unmarshal([]byte(own), &ownRaw)
	if !reflect.DeepEqual(raw["skills"], any(ownRaw["skills"])) {
		t.Fatalf("list index %s is not the skill's own %s", body, own)
	}
}

func listDetail(t *testing.T, e *listIndexEnv, id int64) store.ListDetail {
	t.Helper()
	var d store.ListDetail
	if err := json.Unmarshal([]byte(e.mustAs("alice", "GET", fmt.Sprintf("/api/v2/lists/%d", id), nil)), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestListIndexLeavesOutWhatItCannotServe(t *testing.T) {
	e := newListIndexEnv(t)
	list := e.newList("public")
	e.add(list.ID, e.publish("alice", "reet-good-one", "The one that is served.", nil))

	e.add(list.ID, e.publish("alice", "reet-unpublished", "Taken down after it was listed.", nil))
	e.sql(`UPDATE hosted_skills SET published=0 WHERE slug='reet-unpublished'`)

	// Published here, but its catalogue row names another address of this server.
	e.publish("alice", "reet-old-alias", "Listed under an old address.", nil)
	e.addRow(list.ID, "old.example.com", "alice", "reet-old-alias")

	// No one here published it: it lives on another reet.
	e.addRow(list.ID, "reet.example.org", "zed", "elsewhere")

	e.add(list.ID, e.publish("alice", "reet-no-words", "Placeholder.", nil))
	e.sql(`UPDATE hosted_skills SET description='' WHERE slug='reet-no-words'`)

	// The CLI installs by name, so the earlier entry keeps it. (Alice's own library would answer to the name, so the
	// row Bob's page made is put on the list directly.)
	e.publish("bob", "reet-good-one", "Bob's skill with the same name.", nil)
	if err := e.st.AddListSkill(list.ID, "hosted/"+strings.TrimPrefix(e.srv.URL, "http://")+"/bob/reet-good-one", "", e.alice.ID); err != nil {
		t.Fatal(err)
	}

	e.add(list.ID, e.publish("alice", "reet-sixth", "Valid, and last.", nil))

	if got := len(listDetail(t, e, list.ID).Skills); got != 7 {
		t.Fatalf("the list holds %d skills, want the seven set up", got)
	}
	doc := e.index(list.Slug)
	if !reflect.DeepEqual(indexNames(doc), []string{"reet-good-one", "reet-sixth"}) {
		t.Fatalf("index names: %v", indexNames(doc))
	}
	if doc.Skills[0].Description != "The one that is served." {
		t.Fatalf("a later skill took the name: %+v", doc.Skills[0])
	}
	// The page and the index count the same skills.
	_, body, _ := e.get("/api/v2/public/lists/" + list.Slug)
	var detail store.ListDetail
	if err := json.Unmarshal([]byte(body), &detail); err != nil || detail.Installable != 2 {
		t.Fatalf("installable: %v %s", err, body)
	}
}

func TestListIndexIsGatedLikeThePublicList(t *testing.T) {
	e := newListIndexEnv(t)
	address := e.publish("alice", "reet-gated", "A skill on lists of every kind.", nil)
	fill := func(visibility string, in map[string]any) store.ListDetail {
		in["name"], in["visibility"] = "A "+visibility+" list", visibility
		var d store.ListDetail
		body := e.mustAs("alice", "POST", "/api/v2/lists", in)
		if json.Unmarshal([]byte(body), &d) != nil {
			t.Fatal(body)
		}
		e.add(d.ID, address)
		return d
	}
	var groups struct{ Groups []store.Group }
	json.Unmarshal([]byte(e.mustAs("alice", "POST", "/api/v2/groups", map[string]string{"name": "Eng", "kind": "team"})), &groups)

	public := fill("public", map[string]any{})
	link := fill("link", map[string]any{})
	closed := map[string]store.ListDetail{
		"personal": fill("personal", map[string]any{}),
		"private":  fill("private", map[string]any{}),
		"team":     fill("team", map[string]any{"audience": map[string]any{"groupId": groups.Groups[0].ID, "groupRole": "viewer"}}),
	}
	empty := e.newList("public")
	plain := e.newList("public")
	e.add(plain.ID, "a/b/plain-skill")

	paths := func(slug string) []string {
		return []string{"/l/" + slug + "/.well-known/agent-skills/index.json", "/l/" + slug + "/.well-known/agent-skills/reet-gated/SKILL.md"}
	}
	check := func(why, slug string, want int) {
		t.Helper()
		for _, path := range paths(slug) {
			code, body, header := e.get(path)
			if code != want {
				t.Errorf("%s: %s answered %d, want %d: %s", why, path, code, want, body)
			}
			if header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s: %s Cache-Control %q", why, path, header.Get("Cache-Control"))
			}
		}
	}
	check("public", public.Slug, 200)
	check("link, sharing on", link.Slug, 200)
	for kind, list := range closed {
		check(kind, list.Slug, 404)
	}
	check("no entry", empty.Slug, 404)
	check("only a skill that is not hosted here", plain.Slug, 404)
	check("no such list", "nothing-here", 404)
	if err := e.st.SetSetting("link_lists_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	check("link, sharing off", link.Slug, 404)
	check("public, sharing off", public.Slug, 200)
}

func TestListIndexFile(t *testing.T) {
	e := newListIndexEnv(t)
	e.publish("alice", "reet-listed", "On the list.", map[string][]byte{"references/help.md": []byte("Help text"), "assets/data.bin": {0, 1, 255}})
	e.publish("alice", "reet-unlisted", "Published, but not on the list.", map[string][]byte{"secret.md": []byte("Not for this list")})
	list := e.newList("public")
	e.add(list.ID, e.srv.URL+"/alice/reet-listed")

	base := "/l/" + list.Slug + "/.well-known/agent-skills/"
	for _, file := range []string{"SKILL.md", "references/help.md", "assets/data.bin"} {
		code, body, header := e.get(base + "reet-listed/" + file)
		wantCode, want, wantHeader := e.get("/alice/reet-listed/.well-known/agent-skills/reet-listed/" + file)
		if code != 200 || wantCode != 200 || body != want {
			t.Fatalf("%s: %d %q, the skill's own is %d %q", file, code, body, wantCode, want)
		}
		for _, name := range []string{"Content-Type", "Content-Disposition", "Content-Security-Policy", "X-Content-Type-Options", "Cache-Control"} {
			if header.Get(name) != wantHeader.Get(name) || header.Get(name) == "" {
				t.Errorf("%s %s: %q, the skill's own is %q", file, name, header.Get(name), wantHeader.Get(name))
			}
		}
	}
	for _, path := range []string{
		"reet-unlisted/SKILL.md", "reet-unlisted/secret.md", "reet-listed/secret.md", "wrong/SKILL.md", "reet-listed/missing.md",
		"reet-listed/../x", "reet-listed/..%2Fx", "reet-listed/references/../../reet-unlisted/SKILL.md",
	} {
		if code, body, _ := e.get(base + path); code != 404 {
			t.Errorf("%s answered %d: %s", path, code, body)
		}
	}
}

func TestListInstallableMatchesIndex(t *testing.T) {
	e := newListIndexEnv(t)
	inputs := []string{e.publish("alice", "reet-first", "One.", nil), e.publish("alice", "reet-second", "Two.", nil), "a/b/from-github"}
	public := e.newList("public")
	link := e.newList("link")
	personal := e.newList("personal")
	for _, list := range []store.ListDetail{public, link, personal} {
		for _, in := range inputs {
			e.add(list.ID, in)
		}
	}
	installable := func(body string) int {
		t.Helper()
		var d store.ListDetail
		if err := json.Unmarshal([]byte(body), &d); err != nil || !strings.Contains(body, `"installable"`) {
			t.Fatalf("detail: %v %s", err, body)
		}
		return d.Installable
	}
	for _, list := range []store.ListDetail{public, link} {
		_, body, _ := e.get("/api/v2/public/lists/" + list.Slug)
		if got, want := installable(body), len(e.index(list.Slug).Skills); got != 2 || got != want {
			t.Errorf("%s list: installable %d, index holds %d", list.Visibility, got, want)
		}
		if got := installable(e.mustAs("alice", "GET", fmt.Sprintf("/api/v2/lists/%d", list.ID), nil)); got != 2 {
			t.Errorf("%s list, as its owner sees it: installable %d", list.Visibility, got)
		}
	}
	if got := installable(e.mustAs("alice", "GET", fmt.Sprintf("/api/v2/lists/%d", personal.ID), nil)); got != 0 {
		t.Errorf("personal list: installable %d", got)
	}
	// With link sharing off the index is 404, so nothing installs from a link list.
	if err := e.st.SetSetting("link_lists_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	if got := installable(e.mustAs("alice", "GET", fmt.Sprintf("/api/v2/lists/%d", link.ID), nil)); got != 0 {
		t.Errorf("link list, sharing off: installable %d", got)
	}
}

// publicAddressEnv is a server in accounts mode whose public address is https://reet.example.com, and alice, who publishes
// on it. call makes a request as alice that came in by the Host it is given.
func publicAddressEnv(t *testing.T) (call func(host, method, path string, in any) (int, string), st *store.Store, alice store.User) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithPublicURL("https://reet.example.com"))
	t.Cleanup(func() { h.Close(); st.Close() })
	alice, _ = st.CreateUser("alice@example.com", "alice", "member", "hash")
	st.CreateAPIToken(alice.ID, "test", auth.HashToken("token-alice"))
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	call = func(host, method, path string, in any) (int, string) {
		t.Helper()
		var body []byte
		if in != nil {
			body, _ = json.Marshal(in)
		}
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Reet-Token", "token-alice")
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	return call, st, alice
}

// A skill is on this server when it is stored under the public address, however the request came in.
func TestListIndexKnowsTheServerByItsPublicAddress(t *testing.T) {
	call, _, _ := publicAddressEnv(t)
	sk := store.HostedSkill{Content: "---\nname: reet-x\ndescription: A hosted skill.\n---\n\nInstructions\n", Published: true}
	if code, body := call("reet.example.com", "PUT", "/api/v2/hosting/skills/reet-x", sk); code != 200 {
		t.Fatalf("publish: %d %s", code, body)
	}
	code, body := call("reet.example.com", "POST", "/api/v2/lists", map[string]string{"name": "Public", "visibility": "public"})
	var list store.ListDetail
	if code != 200 || json.Unmarshal([]byte(body), &list) != nil {
		t.Fatalf("list: %d %s", code, body)
	}
	if code, body := call("reet.example.com", "POST", fmt.Sprintf("/api/v2/lists/%d/skills", list.ID), map[string]string{"input": "https://reet.example.com/alice/reet-x"}); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	for _, host := range []string{"reet.example.com", "localhost:8080", "127.0.0.1:9000"} {
		code, body := call(host, "GET", "/l/"+list.Slug+"/.well-known/agent-skills/index.json", nil)
		if code != 200 || !strings.Contains(body, `"name":"reet-x"`) {
			t.Errorf("read at %s: %d %s", host, code, body)
		}
	}
}

// With a public address, the server's own host is that address's and no other: a skill stored under another host is left
// out of the index, the count and the files whatever Host the request carries, and one stored under the public host
// is served whatever Host the request carries.
func TestListIndexOwnHostIsThePublicAddressWhenThereIsOne(t *testing.T) {
	call, st, alice := publicAddressEnv(t)
	for _, slug := range []string{"reet-x", "reet-alias"} {
		sk := store.HostedSkill{Content: "---\nname: " + slug + "\ndescription: A hosted skill.\n---\n\nInstructions\n", Published: true}
		if code, body := call("reet.example.com", "PUT", "/api/v2/hosting/skills/"+slug, sk); code != 200 {
			t.Fatalf("publish %s: %d %s", slug, code, body)
		}
	}
	code, body := call("reet.example.com", "POST", "/api/v2/lists", map[string]string{"name": "Public", "visibility": "public"})
	var list store.ListDetail
	if code != 200 || json.Unmarshal([]byte(body), &list) != nil {
		t.Fatalf("list: %d %s", code, body)
	}
	if code, body := call("reet.example.com", "POST", fmt.Sprintf("/api/v2/lists/%d/skills", list.ID), map[string]string{"input": "https://reet.example.com/alice/reet-x"}); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	// The row an old address of this server made for a skill that is published here.
	alias := ref.Ref{ID: "hosted/old.example.com/alice/reet-alias", Source: "old.example.com/alice", Slug: "reet-alias", SourceType: "hosted", URL: "https://old.example.com/alice/reet-alias"}
	if err := st.EnsureSkill(alias); err != nil {
		t.Fatal(err)
	}
	if err := st.AddListSkill(list.ID, alias.ID, "", alice.ID); err != nil {
		t.Fatal(err)
	}
	// The host a request names, the alias among them, does not make its rows this server's.
	base := "/l/" + list.Slug + "/.well-known/agent-skills/"
	for _, host := range []string{"reet.example.com", "old.example.com", "localhost:8080"} {
		code, body := call(host, "GET", base+"index.json", nil)
		if code != 200 || !strings.Contains(body, `"name":"reet-x"`) || strings.Contains(body, "reet-alias") {
			t.Errorf("index at %s: %d %s", host, code, body)
		}
		var detail store.ListDetail
		if code, body := call(host, "GET", "/api/v2/public/lists/"+list.Slug, nil); code != 200 || json.Unmarshal([]byte(body), &detail) != nil || detail.Installable != 1 {
			t.Errorf("count at %s: %d %s", host, code, body)
		}
		if code, _ := call(host, "GET", base+"reet-x/SKILL.md", nil); code != 200 {
			t.Errorf("file of the skill under the public host, at %s: %d", host, code)
		}
		if code, _ := call(host, "GET", base+"reet-alias/SKILL.md", nil); code != 404 {
			t.Errorf("file of the skill under the alias, at %s: %d, want 404", host, code)
		}
	}
}

// With no public address the host of the request is the server's own, and no other is: what is stored under the host the
// request came in by is served, and what is stored under another is not.
func TestListIndexOwnHostIsTheRequestHostWhenThereIsNoPublicAddress(t *testing.T) {
	e := newListIndexEnv(t)
	list := e.newList("public")
	e.add(list.ID, e.publish("alice", "reet-here", "Stored under the host it was published by.", nil))
	e.publish("alice", "reet-there", "Stored under another host.", nil)
	e.addRow(list.ID, "other.example.com", "alice", "reet-there")

	path := "/l/" + list.Slug + "/.well-known/agent-skills/index.json"
	as := func(host string) (int, string) {
		t.Helper()
		req, err := http.NewRequest("GET", e.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for host, want := range map[string]string{strings.TrimPrefix(e.srv.URL, "http://"): "reet-here", "other.example.com": "reet-there"} {
		code, body := as(host)
		var doc indexDoc
		if code != 200 || json.Unmarshal([]byte(body), &doc) != nil || !reflect.DeepEqual(indexNames(doc), []string{want}) {
			t.Errorf("index at %s: %d %s, want only %s", host, code, body, want)
		}
	}
	if code, body := as("unrelated.example.com"); code != 404 {
		t.Errorf("index at a host nothing is stored under: %d %s", code, body)
	}
}

// A bundle's bytes are read for the one file asked for and for nothing else. Skill b's stored bundle is made one a full
// read cannot decode, so any read of it as a whole fails: the list JSON, the count and the index, which need only
// descriptions and file names, still answer, and a file of skill a is served without b being touched.
func TestListIndexAndCountReadNoBundles(t *testing.T) {
	e := newListIndexEnv(t)
	e.publish("alice", "reet-a", "Skill a.", map[string][]byte{"references/help.md": []byte("Help")})
	e.publish("alice", "reet-b", "Skill b.", map[string][]byte{"references/other.md": []byte("Other")})
	list := e.newList("public")
	e.add(list.ID, e.srv.URL+"/alice/reet-a")
	e.add(list.ID, e.srv.URL+"/alice/reet-b")
	e.sql(`UPDATE hosted_skills SET files='[]' WHERE slug='reet-b'`)
	if _, err := e.st.PublishedHostedSkill("alice", "reet-b"); err == nil {
		t.Fatal("the full read of the corrupted bundle worked, so this test proves nothing")
	}

	_, body, _ := e.get("/api/v2/public/lists/" + list.Slug)
	var detail store.ListDetail
	if err := json.Unmarshal([]byte(body), &detail); err != nil || detail.Installable != 2 {
		t.Fatalf("public list: %v %s", err, body)
	}
	if got := listDetail(t, e, list.ID).Installable; got != 2 {
		t.Fatalf("list as its owner reads it: installable %d", got)
	}
	doc := e.index(list.Slug)
	if !reflect.DeepEqual(indexNames(doc), []string{"reet-a", "reet-b"}) || !reflect.DeepEqual(doc.Skills[0].Files, []string{"SKILL.md", "references/help.md"}) {
		t.Fatalf("index: %+v", doc)
	}
	base := "/l/" + list.Slug + "/.well-known/agent-skills/"
	if code, body, _ := e.get(base + "reet-a/references/help.md"); code != 200 || body != "Help" {
		t.Fatalf("a file of skill a: %d %q", code, body)
	}
	// Its own bundle is the one the file route reads, so a file of skill b is where the damage shows.
	if code, _, _ := e.get(base + "reet-b/SKILL.md"); code != 500 {
		t.Fatalf("a file of the skill with the unreadable bundle: %d, want 500", code)
	}
}

// Past maxListIndexSkills a list's skills are not examined: not in the index, not counted, not served.
func TestListIndexExaminesAtMostTwoHundredSkills(t *testing.T) {
	e := newListIndexEnv(t)
	list := e.newList("public")
	for i := 0; i < maxListIndexSkills-1; i++ {
		e.addRow(list.ID, "reet.example.org", "zed", fmt.Sprintf("other-%d", i))
	}
	e.add(list.ID, e.publish("alice", "reet-in", "The last one examined.", nil))
	e.add(list.ID, e.publish("alice", "reet-past", "One past the ceiling.", nil))
	if got := len(listDetail(t, e, list.ID).Skills); got != maxListIndexSkills+1 {
		t.Fatalf("the list holds %d skills, want %d", got, maxListIndexSkills+1)
	}

	if got := indexNames(e.index(list.Slug)); !reflect.DeepEqual(got, []string{"reet-in"}) {
		t.Fatalf("index names: %v", got)
	}
	if got := listDetail(t, e, list.ID).Installable; got != 1 {
		t.Fatalf("installable %d, want 1", got)
	}
	base := "/l/" + list.Slug + "/.well-known/agent-skills/"
	if code, _, _ := e.get(base + "reet-in/SKILL.md"); code != 200 {
		t.Fatalf("a skill at the ceiling: %d", code)
	}
	if code, _, _ := e.get(base + "reet-past/SKILL.md"); code != 404 {
		t.Fatalf("a skill past the ceiling: %d", code)
	}
}

// A list hands out the built-in, as its own page does, not an older copy its author published under the same name.
func TestListIndexServesABuiltinAsItsOwnPageDoes(t *testing.T) {
	e := newListIndexEnv(t)
	owner, err := e.st.CreateUser("eyupio@example.com", "eyupio", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	e.st.CreateAPIToken(owner.ID, "test", auth.HashToken("token-eyupio"))
	if err := e.st.ClaimPublishingUsername(owner.ID, "eyupio"); err != nil {
		t.Fatal(err)
	}
	e.publish("eyupio", "reet-unslop", "An older copy.", map[string][]byte{"old.md": []byte("old")})
	list := e.newList("public")
	e.add(list.ID, e.srv.URL+"/eyupio/reet-unslop")
	base := "/l/" + list.Slug + "/.well-known/agent-skills/"
	for _, path := range []string{"index.json", "reet-unslop/SKILL.md", "reet-unslop/references/refs/meadow-3d.webp", "reet-unslop/old.md"} {
		code, body, _ := e.get(base + path)
		wantCode, want, _ := e.get("/eyupio/reet-unslop/.well-known/agent-skills/" + path)
		if code != wantCode || code == 200 && body != want {
			t.Errorf("%s: %d with %d bytes, the skill's own is %d with %d", path, code, len(body), wantCode, len(want))
		}
	}
}

// A skill on a list is added from its own page, whose index names its executable files; the list's index says the
// same, so a copy made through the list address keeps its scripts runnable, and a skill with none names none.
func TestListIndexNamesTheExecutableFiles(t *testing.T) {
	e := newListIndexEnv(t)
	item := keptSkillWithAScript(t, e.st, e.alice.ID)
	if _, err := e.st.PublishSkillFor(e.alice.ID, item, true); err != nil {
		t.Fatal(err)
	}
	plain := e.publish("alice", "reet-plain", "No scripts.", nil)
	list := e.newList("public")
	e.add(list.ID, e.srv.URL+"/alice/demo")
	e.add(list.ID, plain)

	_, body, _ := e.get("/l/" + list.Slug + "/.well-known/agent-skills/index.json")
	var doc struct {
		Skills []struct {
			Name       string
			Executable []string
		}
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil || len(doc.Skills) != 2 {
		t.Fatalf("index: %s", body)
	}
	for _, sk := range doc.Skills {
		want := []string(nil)
		if sk.Name == "demo" {
			want = []string{"scripts/run.sh"}
		}
		if !reflect.DeepEqual(sk.Executable, want) {
			t.Fatalf("%s names %v executable, want %v: %s", sk.Name, sk.Executable, want, body)
		}
	}
	if strings.Count(body, "executable") != 1 {
		t.Fatalf("a skill with none names some: %s", body)
	}
	// Each entry is what the skill's own index says of it.
	_, own, _ := e.get("/alice/demo/.well-known/agent-skills/index.json")
	var ownRaw, listRaw map[string][]any
	json.Unmarshal([]byte(own), &ownRaw)
	json.Unmarshal([]byte(body), &listRaw)
	if !reflect.DeepEqual(listRaw["skills"][0], ownRaw["skills"][0]) && !reflect.DeepEqual(listRaw["skills"][1], ownRaw["skills"][0]) {
		t.Fatalf("list index %s lacks the skill's own entry %s", body, own)
	}
}
