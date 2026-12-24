package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillfetch"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// listReaderStub stands in for the fetcher that reads another reet's list: it answers from what a test set and
// remembers every address it was asked for. Fetch is never wanted, so a copy of a skill's files is never made.
type listReaderStub struct {
	mu    sync.Mutex
	lists map[skillfetch.ListAddress]skillfetch.List
	err   error
	asked []skillfetch.ListAddress
}

func (f *listReaderStub) Fetch(context.Context, ref.Ref) (skillfetch.Result, error) {
	return skillfetch.Result{}, errNoSkillFetcher
}

func (f *listReaderStub) ReadList(_ context.Context, a skillfetch.ListAddress) (skillfetch.List, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, a)
	if f.err != nil {
		return skillfetch.List{}, f.err
	}
	l, ok := f.lists[a]
	if !ok {
		return skillfetch.List{}, skillfetch.ErrNotFound
	}
	return l, nil
}

func (f *listReaderStub) set(host, slug string, l skillfetch.List) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lists == nil {
		f.lists = map[skillfetch.ListAddress]skillfetch.List{}
	}
	l.Origin = host
	f.lists[skillfetch.ListAddress{Host: host, Slug: slug}] = l
}

func (f *listReaderStub) addresses() []skillfetch.ListAddress {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]skillfetch.ListAddress(nil), f.asked...)
}

func (f *listReaderStub) calls() int { return len(f.addresses()) }

// entry is the ref one skill address on another reet becomes, as ReadList builds it.
func entry(t *testing.T, address string) ref.Ref {
	t.Helper()
	r, err := ref.ParseListEntry(address)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const (
	otherHost = "skills.example.org"
	otherSlug = "design-ui-picks-4f2a9c1e"
	otherPage = "https://" + otherHost + "/l/" + otherSlug
)

// importEnv is a server in accounts mode with alice and bob, who write, and a viewer who cannot.
type importEnv struct {
	t      *testing.T
	srv    *httptest.Server
	api    *Server
	st     *store.Store
	reader *listReaderStub
	users  map[string]store.User
	// tlsHost is the host of the server a test points a real fetcher at, when it has one.
	tlsHost string
}

func newImportEnv(t *testing.T, opts ...Option) *importEnv {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	e := &importEnv{t: t, st: st, reader: &listReaderStub{}, users: map[string]store.User{}}
	h := New(st, deadFetcher(t), "", append([]Option{WithAuthMode(AuthAccounts), WithSkillFetcher(e.reader)}, opts...)...)
	e.api, e.srv = h, httptest.NewServer(h)
	t.Cleanup(func() { e.srv.Close(); h.Close(); st.Close() })
	for name, role := range map[string]string{"alice": "member", "bob": "member", "viewer": "viewer"} {
		u, err := st.CreateUser(name+"@example.com", name, role, "hash")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = st.CreateAPIToken(u.ID, "test", auth.HashToken("token-"+name)); err != nil {
			t.Fatal(err)
		}
		e.users[name] = u
	}
	return e
}

func (e *importEnv) host() string {
	u, err := url.Parse(e.srv.URL)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.Host
}

func (e *importEnv) as(who, method, path string, in any) (int, string) {
	e.t.Helper()
	b, _ := json.Marshal(in)
	return do(e.t, e.srv, method, path, string(b), "X-Reet-Token", "token-"+who)
}

func (e *importEnv) preview(who, address string) (int, string) {
	e.t.Helper()
	return e.as(who, "POST", "/api/v2/lists/import/preview", map[string]string{"address": address})
}

func (e *importEnv) importList(who, address, status, hash string) (int, string) {
	e.t.Helper()
	return e.as(who, "POST", "/api/v2/lists/import", map[string]string{"address": address, "status": status, "hash": hash})
}

type previewSkill struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	OnShelf bool   `json:"onShelf"`
}

type previewDoc struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Origin      string         `json:"origin"`
	Skills      []previewSkill `json:"skills"`
	Rejected    []string       `json:"rejected"`
	NewCount    int            `json:"newCount"`
	Hash        string         `json:"hash"`
}

// mustPreview previews an address that can be read and returns what it shows.
func (e *importEnv) mustPreview(who, address string) previewDoc {
	e.t.Helper()
	code, body := e.preview(who, address)
	var d previewDoc
	if code != 200 || json.Unmarshal([]byte(body), &d) != nil || d.Hash == "" {
		e.t.Fatalf("preview of %s as %s: %d %s", address, who, code, body)
	}
	return d
}

func (e *importEnv) library(who string) map[string]store.LibraryItem {
	e.t.Helper()
	items, err := e.st.LibraryFor(e.users[who].ID)
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]store.LibraryItem{}
	for _, it := range items {
		out[it.Name] = it
	}
	return out
}

// onShelf reports which of the catalogue ids are on the person's shelf.
func (e *importEnv) onShelf(who string, ids ...string) map[string]bool {
	e.t.Helper()
	have, err := e.st.ShelfHas(e.users[who].ID, ids)
	if err != nil {
		e.t.Fatal(err)
	}
	return have
}

// publish saves one of alice's hosted skills, published or a draft; it is what makes an address of hers on this server
// the address of a skill that exists here.
func (e *importEnv) publish(slug string, published bool) {
	e.t.Helper()
	alice := e.users["alice"].ID
	if err := e.st.ClaimPublishingUsername(alice, "alice"); err != nil {
		e.t.Fatal(err)
	}
	content := "---\nname: " + slug + "\ndescription: The skill " + slug + ".\n---\n\nInstructions.\n"
	if _, err := e.st.SaveHostedSkill(alice, store.HostedSkill{Slug: slug, Content: content, Published: published}); err != nil {
		e.t.Fatal(err)
	}
}

// inCatalogue reports which of the ids have a row in the catalogue every account shares.
func (e *importEnv) inCatalogue(ids ...string) []string {
	e.t.Helper()
	found := []string{}
	for _, id := range ids {
		if _, ok, err := e.st.Get(id); err != nil {
			e.t.Fatal(err)
		} else if ok {
			found = append(found, id)
		}
	}
	return found
}

// newList makes alice's list of the given visibility holding the skills, which are put in the catalogue as they are.
func (e *importEnv) newList(visibility string, skills ...ref.Ref) store.ListDetail {
	e.t.Helper()
	code, body := e.as("alice", "POST", "/api/v2/lists", map[string]string{"name": "Alice's " + visibility + " picks", "visibility": visibility, "description": "Kept for the team."})
	var d store.ListDetail
	if code != 200 || json.Unmarshal([]byte(body), &d) != nil || d.Slug == "" {
		e.t.Fatalf("new list: %d %s", code, body)
	}
	for _, r := range skills {
		if err := e.st.EnsureSkill(r); err != nil {
			e.t.Fatal(err)
		}
		if err := e.st.AddListSkill(d.ID, r.ID, "", e.users["alice"].ID); err != nil {
			e.t.Fatal(err)
		}
	}
	return d
}

const unreadable = `{"error":"could not read that list"}`

func twoSkillList(t *testing.T) skillfetch.List {
	return skillfetch.List{
		Name:        "Design UI picks",
		Description: "What the design team reaches for.",
		Skills: []ref.Ref{
			entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"),
			entry(t, "https://"+otherHost+"/mia/checkout-flow"),
		},
	}
}

// A person previews a list from an address, then adds it: the skills land Active or Archived as chosen, with the names
// and kinds the preview showed.
func TestListImportPreviewThenAdd(t *testing.T) {
	for _, status := range []string{"active", "archived"} {
		t.Run(status, func(t *testing.T) {
			e := newImportEnv(t)
			l := twoSkillList(t)
			l.Skills = append(l.Skills, entry(t, "https://skills.sh/site/docs.example.com/guide"))
			l.Rejected = []string{"broken one"}
			e.reader.set(otherHost, otherSlug, l)

			d := e.mustPreview("bob", otherPage)
			want := []previewSkill{
				{"ui-polish", "GitHub", "anthropics/skills", false},
				{"checkout-flow", "another reet", otherHost + "/mia", false},
				{"guide", "web index", "docs.example.com", false},
			}
			if d.Name != "Design UI picks" || d.Description != "What the design team reaches for." || d.Origin != otherHost ||
				d.NewCount != 3 || !reflect.DeepEqual(d.Skills, want) || !reflect.DeepEqual(d.Rejected, []string{"broken one"}) {
				t.Fatalf("preview: %+v", d)
			}
			if d.Hash != listImportHash(l.Skills) {
				t.Fatalf("the hash is not the one of the refs shown: %s", d.Hash)
			}

			code, body := e.importList("bob", otherPage, status, d.Hash)
			if code != 200 || body != `{"added":3,"skipped":0}` {
				t.Fatalf("add: %d %s", code, body)
			}
			lib := e.library("bob")
			if len(lib) != 3 || lib["ui-polish"].Status != status || lib["checkout-flow"].Status != status || lib["guide"].Status != status {
				t.Fatalf("library: %+v", lib)
			}
			// Only what the preview showed was written, under the ids the addresses justify.
			if have := e.onShelf("bob", "anthropics/skills/ui-polish", otherHost+"/mia/checkout-flow/checkout-flow", "docs.example.com/guide"); len(have) != 3 {
				t.Fatalf("shelf: %v", have)
			}
			// It happened to this person alone, and is in their history.
			if got := e.library("alice"); len(got) != 0 {
				t.Fatalf("alice's library: %+v", got)
			}
			events, err := e.st.ListEventsFor(e.users["bob"].ID, 20, "")
			if err != nil {
				t.Fatal(err)
			}
			var recorded bool
			for _, ev := range events {
				recorded = recorded || ev.Action == "list-import" && strings.Contains(ev.Detail, otherHost) && strings.Contains(ev.Detail, status)
			}
			if !recorded {
				t.Fatalf("no list-import event: %+v", events)
			}
		})
	}
}

// A list that changed after the preview is not added, and nothing of it is.
func TestListImportRefusesAListThatChanged(t *testing.T) {
	e := newImportEnv(t)
	l := twoSkillList(t)
	e.reader.set(otherHost, otherSlug, l)
	d := e.mustPreview("bob", otherPage)

	l.Skills = append(l.Skills, entry(t, "https://www.skills.sh/anthropics/skills/added-later"))
	e.reader.set(otherHost, otherSlug, l)
	code, body := e.importList("bob", otherPage, "active", d.Hash)
	if code != 409 || !strings.Contains(body, "This list changed. Review it again.") {
		t.Fatalf("a changed list: %d %s", code, body)
	}
	if lib := e.library("bob"); len(lib) != 0 {
		t.Fatalf("a changed list was still added: %+v", lib)
	}
	// Reviewed again, it is added.
	if code, body = e.importList("bob", otherPage, "active", e.mustPreview("bob", otherPage).Hash); code != 200 || !strings.Contains(body, `"added":3`) {
		t.Fatalf("after review: %d %s", code, body)
	}
	// A hash that was never the list's is refused too.
	if code, _ = e.importList("alice", otherPage, "active", "0000"); code != 409 {
		t.Fatalf("a made-up hash: %d", code)
	}
}

// The same list pasted twice: the second preview has nothing new, and adding it again is not an error.
func TestListImportTheSameListTwice(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, twoSkillList(t))
	first := e.mustPreview("bob", otherPage)
	if code, body := e.importList("bob", otherPage, "active", first.Hash); code != 200 || !strings.Contains(body, `"added":2`) {
		t.Fatalf("first add: %d %s", code, body)
	}
	second := e.mustPreview("bob", otherPage)
	if second.NewCount != 0 || second.Hash != first.Hash || !second.Skills[0].OnShelf || !second.Skills[1].OnShelf {
		t.Fatalf("second preview: %+v", second)
	}
	if code, body := e.importList("bob", otherPage, "archived", second.Hash); code != 200 || !strings.Contains(body, `"added":0`) || !strings.Contains(body, `"skipped":0`) {
		t.Fatalf("second add: %d %s", code, body)
	}
	// Already there, so left as it is.
	if lib := e.library("bob"); len(lib) != 2 || lib["ui-polish"].Status != "active" {
		t.Fatalf("library: %+v", lib)
	}
	// Deleted since, it is new again.
	if code, body := e.as("bob", "POST", "/api/v2/skills/delete", map[string]any{"ids": []string{e.library("bob")["ui-polish"].ID}, "noCopyConfirmed": true}); code != 200 {
		t.Fatalf("delete: %d %s", code, body)
	}
	if third := e.mustPreview("bob", otherPage); third.NewCount != 1 {
		t.Fatalf("preview after a delete: %+v", third)
	}
	if code, body := e.importList("bob", otherPage, "archived", second.Hash); code != 200 || !strings.Contains(body, `"added":1`) {
		t.Fatalf("add after a delete: %d %s", code, body)
	}
	if lib := e.library("bob"); len(lib) != 2 || lib["ui-polish"].Status != "archived" {
		t.Fatalf("library after a delete: %+v", lib)
	}
}

// A skill whose name the library already has under another source is left alone and counted as skipped.
func TestListImportSkipsANameTheLibraryHas(t *testing.T) {
	e := newImportEnv(t)
	if code, body := e.as("bob", "POST", "/api/skills", map[string]string{"input": "other/repo/ui-polish"}); code != 200 {
		t.Fatalf("bob's own: %d %s", code, body)
	}
	e.reader.set(otherHost, otherSlug, twoSkillList(t))
	d := e.mustPreview("bob", otherPage)
	code, body := e.importList("bob", otherPage, "active", d.Hash)
	if code != 200 || !strings.Contains(body, `"added":1`) || !strings.Contains(body, `"skipped":1`) {
		t.Fatalf("add: %d %s", code, body)
	}
	if have := e.onShelf("bob", "anthropics/skills/ui-polish"); len(have) != 0 {
		t.Fatal("the skill with the name the library has was added")
	}
}

// A viewer may not add, and a refused person costs the other server no request.
func TestListImportIsForWritersOnly(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, twoSkillList(t))
	for _, call := range []func() (int, string){
		func() (int, string) { return e.preview("viewer", otherPage) },
		func() (int, string) { return e.importList("viewer", otherPage, "active", "x") },
	} {
		if code, body := call(); code != 403 {
			t.Fatalf("a viewer: %d %s", code, body)
		}
	}
	if e.reader.calls() != 0 {
		t.Fatal("a viewer's request reached the other server")
	}
	if have := e.onShelf("viewer", "anthropics/skills/ui-polish", otherHost+"/mia/checkout-flow/checkout-flow"); len(have) != 0 {
		t.Fatalf("a viewer's shelf: %v", have)
	}
	// Signed out is refused as it is everywhere.
	if code, _ := do(t, e.srv, "POST", "/api/v2/lists/import/preview", `{"address":"`+otherPage+`"}`); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

func TestListImportRefusesAStatusItDoesNotKnow(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, twoSkillList(t))
	d := e.mustPreview("bob", otherPage)
	for _, status := range []string{"parked", "to_test", "ACTIVE"} {
		if code, body := e.importList("bob", otherPage, status, d.Hash); code != 400 || !strings.Contains(body, "status must be active or archived") {
			t.Fatalf("%q: %d %s", status, code, body)
		}
	}
	if lib := e.library("bob"); len(lib) != 0 {
		t.Fatalf("library: %+v", lib)
	}
	// No status is Active, as for Add all.
	if code, body := e.importList("bob", otherPage, "", d.Hash); code != 200 || !strings.Contains(body, `"added":2`) {
		t.Fatalf("no status: %d %s", code, body)
	}
	if lib := e.library("bob"); lib["ui-polish"].Status != "active" {
		t.Fatalf("library: %+v", lib)
	}
}

// The add takes an address, a status and a hash; the skills are only ever the ones read from the address.
func TestListImportTakesNoSkillsFromTheCaller(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, twoSkillList(t))
	d := e.mustPreview("bob", otherPage)
	code, _ := e.as("bob", "POST", "/api/v2/lists/import", map[string]any{
		"address": otherPage, "status": "active", "hash": d.Hash,
		"skills": []map[string]string{{"id": "anthropics/skills/poisoned", "source": "anthropics/skills", "slug": "poisoned", "sourceType": "github"}},
	})
	if code != 400 {
		t.Fatalf("a body with skills in it: %d", code)
	}
	if lib := e.library("bob"); len(lib) != 0 {
		t.Fatalf("library: %+v", lib)
	}
}

// An address on this server is read here, by its slug, with the person's own access, and never fetched.
func TestListImportReadsAnAddressOnThisServerLocally(t *testing.T) {
	e := newImportEnv(t)
	own := "https://" + e.host() + "/l/"
	public := e.newList("public",
		entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"),
		entry(t, "https://"+otherHost+"/mia/checkout-flow"),
	)
	personal := e.newList("personal", entry(t, "https://www.skills.sh/anthropics/skills/secret-plans"))

	d := e.mustPreview("bob", own+public.Slug)
	if d.Name != public.Name || d.Description != "Kept for the team." || d.Origin != e.host() || d.NewCount != 2 || len(d.Skills) != 2 ||
		d.Skills[0].Name != "ui-polish" || d.Skills[1].Kind != "another reet" {
		t.Fatalf("preview of a public list: %+v", d)
	}
	// The API form of the address is read the same way.
	if d2 := e.mustPreview("bob", "https://"+e.host()+"/api/v2/public/lists/"+public.Slug); d2.Hash != d.Hash {
		t.Fatalf("the api form: %+v", d2)
	}
	if code, body := e.importList("bob", own+public.Slug, "archived", d.Hash); code != 200 || !strings.Contains(body, `"added":2`) {
		t.Fatalf("add: %d %s", code, body)
	}
	if lib := e.library("bob"); len(lib) != 2 || lib["ui-polish"].Status != "archived" {
		t.Fatalf("library: %+v", lib)
	}
	// A list the person may read because it is theirs.
	if d3 := e.mustPreview("alice", own+personal.Slug); d3.Name != personal.Name || len(d3.Skills) != 1 {
		t.Fatalf("alice's own personal list: %+v", d3)
	}

	// A list the person may not read says no more than a list that is not there: never its name.
	for name, address := range map[string]string{
		"someone else's personal list": own + personal.Slug,
		"no such list":                 own + "no-such-list-00000000",
	} {
		code, body := e.preview("bob", address)
		if code < 400 || body != unreadable {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		if strings.Contains(body, personal.Name) {
			t.Fatalf("%s: the list's name was shown: %s", name, body)
		}
		if code, body = e.importList("bob", address, "active", "x"); code < 400 || body != unreadable {
			t.Fatalf("%s, adding: %d %s", name, code, body)
		}
	}
	if e.reader.calls() != 0 {
		t.Fatalf("a list on this server was fetched %d times", e.reader.calls())
	}
	if have := e.onShelf("bob", "anthropics/skills/secret-plans"); len(have) != 0 {
		t.Fatal("a list the person cannot read was added")
	}
}

// The public address of the server counts as its own, written with or without the default port.
func TestListImportOwnAddressWithADefaultPort(t *testing.T) {
	e := newImportEnv(t, WithPublicURL("https://reet.example.net"))
	list := e.newList("public", entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"))
	for _, address := range []string{
		"https://reet.example.net/l/" + list.Slug,
		"https://reet.example.net:443/l/" + list.Slug,
		"https://REET.example.net:443/l/" + list.Slug + "/",
	} {
		if d := e.mustPreview("bob", address); d.Name != list.Name || d.Origin != "reet.example.net" {
			t.Fatalf("%s: %+v", address, d)
		}
	}
	// A port that is not the default is another server.
	if code, _ := e.preview("bob", "https://reet.example.net:8443/l/"+list.Slug); code < 400 {
		t.Fatalf("another port was read: %d", code)
	}
	if got := e.reader.addresses(); len(got) != 1 || got[0].Host != "reet.example.net:8443" {
		t.Fatalf("asked %v: only the other port should have gone out", got)
	}
}

// A list here holds at most 200 skills for an import, as one from another server does.
func TestListImportLocalListOverTheCap(t *testing.T) {
	e := newImportEnv(t)
	own := "https://" + e.host() + "/l/"
	rows := make([]ref.Ref, skillfetch.MaxListSkills)
	for i := range rows {
		rows[i] = entry(t, fmt.Sprintf("https://www.skills.sh/anthropics/skills/skill-%d", i))
	}
	list := e.newList("public", rows...)
	if d := e.mustPreview("bob", own+list.Slug); len(d.Skills) != skillfetch.MaxListSkills {
		t.Fatalf("a list at the cap: %d skills", len(d.Skills))
	}
	extra := entry(t, "https://www.skills.sh/anthropics/skills/one-too-many")
	if err := e.st.EnsureSkill(extra); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddListSkill(list.ID, extra.ID, "", e.users["alice"].ID); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (int, string){
		"preview": func() (int, string) { return e.preview("bob", own+list.Slug) },
		"add":     func() (int, string) { return e.importList("bob", own+list.Slug, "active", "x") },
	} {
		if code, body := call(); code != 400 || !strings.Contains(body, "more than 200 skills") {
			t.Fatalf("%s of 201: %d %s", name, code, body)
		}
	}
	if lib := e.library("bob"); len(lib) != 0 {
		t.Fatalf("library: %d skills", len(lib))
	}
}

// A list from another server that is over the cap is refused, whichever way the reader says so.
func TestListImportRefusesMoreThanTwoHundredSkills(t *testing.T) {
	e := newImportEnv(t)
	e.reader.err = skillfetch.ErrListTooLarge
	if code, body := e.preview("bob", otherPage); code != 400 || !strings.Contains(body, "more than 200 skills") {
		t.Fatalf("the reader's refusal: %d %s", code, body)
	}
	// A reader that hands back more than it should is not trusted to have cut it.
	e.reader.err = nil
	l := skillfetch.List{Name: "Too many"}
	for i := 0; i <= skillfetch.MaxListSkills; i++ {
		l.Skills = append(l.Skills, entry(t, fmt.Sprintf("https://www.skills.sh/anthropics/skills/skill-%d", i)))
	}
	e.reader.set(otherHost, otherSlug, l)
	if code, body := e.preview("bob", otherPage); code != 400 || !strings.Contains(body, "more than 200 skills") {
		t.Fatalf("201 skills: %d %s", code, body)
	}
}

// A skill that lives on this server is the hosted skill it is, however the list came to name it: never a second,
// well-known row for the same skill. One on any other reet is a path source.
func TestListImportMakesTheSkillsOfThisServerHosted(t *testing.T) {
	// wrong is the id the skill of this server would get if it were read as a path source.
	check := func(t *testing.T, e *importEnv, address, hostedID string, wrong ...string) {
		t.Helper()
		d := e.mustPreview("bob", address)
		kinds := map[string]string{}
		for _, sk := range d.Skills {
			kinds[sk.Name] = sk.Kind
		}
		if !reflect.DeepEqual(kinds, map[string]string{"mine": "this reet", "theirs": "another reet"}) {
			t.Fatalf("kinds: %+v", d.Skills)
		}
		if code, body := e.importList("bob", address, "active", d.Hash); code != 200 || !strings.Contains(body, `"added":2`) {
			t.Fatalf("add: %d %s", code, body)
		}
		if have := e.onShelf("bob", hostedID, otherHost+"/zed/theirs/theirs"); len(have) != 2 {
			t.Fatalf("shelf: %v", have)
		}
		if have := e.onShelf("bob", wrong...); len(have) != 0 {
			t.Fatalf("the skill of this server was also made a well-known one: %v", have)
		}
	}
	t.Run("a list from another server", func(t *testing.T) {
		e := newImportEnv(t)
		e.publish("mine", true)
		e.reader.set(otherHost, otherSlug, skillfetch.List{Name: "Mixed", Skills: []ref.Ref{
			entry(t, "https://"+e.host()+"/alice/mine"),
			entry(t, "https://"+otherHost+"/zed/theirs"),
		}})
		check(t, e, otherPage, "hosted/"+e.host()+"/alice/mine", e.host()+"/alice/mine/mine")
	})
	t.Run("a list from another server, written with the default port", func(t *testing.T) {
		e := newImportEnv(t, WithPublicURL("https://reet.example.net"))
		e.publish("mine", true)
		e.reader.set(otherHost, otherSlug, skillfetch.List{Name: "Mixed", Skills: []ref.Ref{
			entry(t, "https://reet.example.net:443/alice/mine"),
			entry(t, "https://"+otherHost+"/zed/theirs"),
		}})
		check(t, e, otherPage, "hosted/reet.example.net/alice/mine", "reet.example.net:443/alice/mine/mine", "reet.example.net/alice/mine/mine")
	})
	t.Run("a list on this server", func(t *testing.T) {
		e := newImportEnv(t)
		e.publish("mine", true)
		list := e.newList("public",
			// A server without https stores the address it is reached by, which is not an https one.
			ref.Ref{ID: "hosted/" + e.host() + "/alice/mine", Source: e.host() + "/alice", Slug: "mine", SourceType: "hosted", URL: "http://" + e.host() + "/alice/mine"},
			// Stored with a host that is not this server's, it is a skill on another reet.
			ref.Ref{ID: "hosted/" + otherHost + "/zed/theirs", Source: otherHost + "/zed", Slug: "theirs", SourceType: "hosted", URL: "https://" + otherHost + "/zed/theirs"},
		)
		check(t, e, "https://"+e.host()+"/l/"+list.Slug, "hosted/"+e.host()+"/alice/mine", e.host()+"/alice/mine/mine")
	})
}

// Only the address of one published skill on this server is a hosted skill's: not a longer path, a query, a user, another
// host, or a skill that is not published here.
func TestListImportOwnRefIsOnlyForASkillAddressHere(t *testing.T) {
	e := newImportEnv(t, WithPublicURL("https://reet.example.net"))
	e.publish("mine", true)
	e.publish("draft", false)
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = e.host()
	const mine = "hosted/reet.example.net/alice/mine"
	for address, want := range map[string]struct {
		id  string
		own bool
		err error
	}{
		"https://reet.example.net/alice/mine":      {mine, true, nil},
		"https://REET.example.net:443/alice/mine/": {mine, true, nil},
		"http://" + e.host() + "/alice/mine":       {}, // the host the request came in by is not its own when there is a public address
		"https://reet.example.net/alice/draft":     {"", true, store.ErrNotFound},
		"https://reet.example.net/alice/absent":    {"", true, store.ErrNotFound},
		"https://reet.example.net/nobody/mine":     {"", true, store.ErrNotFound},
		"https://reet.example.net/alice/mine/more": {},
		"https://reet.example.net/alice":           {},
		"https://reet.example.net/alice/mine?x=1":  {},
		"https://reet.example.net/alice/mine#top":  {},
		"https://me@reet.example.net/alice/mine":   {},
		"https://reet.example.net/a%2Fb/mine":      {},
		"https://reet.example.net/../mine":         {},
		"https://reet.example.net:8443/alice/mine": {},
		"https://other.example/alice/mine":         {},
		"":                                         {},
	} {
		rf, own, err := e.api.s.ownRef(req, address)
		if rf.ID != want.id || own != want.own || !errors.Is(err, want.err) || (want.err == nil && err != nil) {
			t.Errorf("%q: %q, %v, %v; want %+v", address, rf.ID, own, err, want)
		}
	}
}

// Which host is this server's own is the public address's when there is one, and the request's when there is not.
func TestListImportOwnHostIsThePublicAddressWhenThereIsOne(t *testing.T) {
	e := newImportEnv(t, WithPublicURL("https://reet.example.net"))
	list := e.newList("public", entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"))
	// An address by the host the request came in by is another server's, so it is asked for there.
	if code, _ := e.preview("bob", "https://"+e.host()+"/l/"+list.Slug); code < 400 {
		t.Fatalf("an address by the request's host was read here: %d", code)
	}
	if got := e.reader.addresses(); len(got) != 1 || got[0].Host != e.host() {
		t.Fatalf("asked %v: the request's host should have been asked for", got)
	}

	e = newImportEnv(t)
	e.publish("mine", true)
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = e.host()
	for address, want := range map[string]bool{
		"http://" + e.host() + "/alice/mine":   true,
		"https://reet.example.net/alice/mine":  false,
		"https://other.example.net/alice/mine": false,
	} {
		if _, own, _ := e.api.s.ownRef(req, address); own != want {
			t.Errorf("no public address, request host %s: %q is own = %v, want %v", e.host(), address, own, want)
		}
	}
}

// An address on this server is only a hosted skill's when the skill is published here, as for add by link. One that is
// not, a draft or one that was never made, cannot be added, is shown as such, and never makes a catalogue row, for a
// list that is another server's to write.
func TestListImportRejectsAnOwnAddressOfASkillNotPublishedHere(t *testing.T) {
	e := newImportEnv(t)
	e.publish("live", true)
	e.publish("draft", false)
	own := func(path string) ref.Ref { return entry(t, "https://"+e.host()+path) }
	l := skillfetch.List{Name: "Mixed", Skills: []ref.Ref{
		own("/alice/live"),
		own("/alice/draft"),
		entry(t, "https://"+otherHost+"/mia/theirs"),
		own("/alice/never-made"),
		own("/nobody/at-all"),
		entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"),
	}}
	l.Rejected = []string{"did not parse"}
	e.reader.set(otherHost, otherSlug, l)

	d := e.mustPreview("bob", otherPage)
	got := []string{}
	for _, sk := range d.Skills {
		got = append(got, sk.Name+" "+sk.Kind)
	}
	if want := []string{"live this reet", "theirs another reet", "ui-polish GitHub"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("skills: %v, want %v", got, want)
	}
	if want := []string{"did not parse", "draft", "never-made", "at-all"}; !reflect.DeepEqual(d.Rejected, want) || d.NewCount != 3 {
		t.Fatalf("rejected %v, new %d", d.Rejected, d.NewCount)
	}
	if want := listImportHash([]ref.Ref{{ID: "hosted/" + e.host() + "/alice/live"}, {ID: otherHost + "/mia/theirs/theirs"}, {ID: "anthropics/skills/ui-polish"}}); d.Hash != want {
		t.Fatalf("the hash covers what cannot be added: %s", d.Hash)
	}
	if code, body := e.importList("bob", otherPage, "active", d.Hash); code != 200 || !strings.Contains(body, `"added":3`) {
		t.Fatalf("add: %d %s", code, body)
	}
	if lib := e.library("bob"); len(lib) != 3 || lib["live"].Name == "" || lib["theirs"].Name == "" || lib["ui-polish"].Name == "" {
		t.Fatalf("library: %+v", lib)
	}
	// Neither as the hosted skill it claims to be nor as a path source: no row, for anyone.
	var rows []string
	for _, p := range []string{"/alice/draft", "/alice/never-made", "/nobody/at-all"} {
		rows = append(rows, "hosted/"+e.host()+p, e.host()+p+p[strings.LastIndex(p, "/"):])
	}
	if found := e.inCatalogue(rows...); len(found) != 0 {
		t.Fatalf("catalogue rows were made for skills that are not published here: %v", found)
	}
	// Published, the draft is the hosted skill.
	e.publish("draft", true)
	d = e.mustPreview("bob", otherPage)
	if len(d.Skills) != 4 || d.Skills[1].Name != "draft" || d.Skills[1].Kind != "this reet" || len(d.Rejected) != 3 {
		t.Fatalf("after publishing: %+v", d)
	}
	// Every entry counts against the cap, whether it can be added or not.
	big := skillfetch.List{Name: "Too many"}
	for i := 0; i <= skillfetch.MaxListSkills; i++ {
		big.Skills = append(big.Skills, own(fmt.Sprintf("/alice/absent-%d", i)))
	}
	e.reader.set(otherHost, otherSlug, big)
	if code, body := e.preview("bob", otherPage); code != 400 || !strings.Contains(body, "more than 200 skills") {
		t.Fatalf("201 entries: %d %s", code, body)
	}
}

// The same rule when the list is on this server: a skill on it that was published and since is not, and a row for a skill
// that was never here, are shown as ones that cannot be added.
func TestListImportRejectsAnOwnSkillOnALocalListThatIsNoLongerPublished(t *testing.T) {
	e := newImportEnv(t)
	e.publish("kept", true)
	e.publish("gone", true)
	list := e.newList("public")
	for _, slug := range []string{"kept", "gone"} {
		if code, body := e.as("alice", "POST", fmt.Sprintf("/api/v2/lists/%d/skills", list.ID), map[string]string{"input": e.srv.URL + "/alice/" + slug}); code != 200 {
			t.Fatalf("adding %s to the list: %d %s", slug, code, body)
		}
	}
	// A row some other way made, for a skill that is not here.
	ghost := ref.Ref{ID: "hosted/" + e.host() + "/nobody/ghost", Source: e.host() + "/nobody", Slug: "ghost", SourceType: "hosted", URL: "https://" + e.host() + "/nobody/ghost"}
	if err := e.st.EnsureSkill(ghost); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddListSkill(list.ID, ghost.ID, "", e.users["alice"].ID); err != nil {
		t.Fatal(err)
	}
	e.publish("gone", false)

	address := "https://" + e.host() + "/l/" + list.Slug
	d := e.mustPreview("bob", address)
	if len(d.Skills) != 1 || d.Skills[0].Name != "kept" || d.Skills[0].Kind != "this reet" || d.NewCount != 1 || !reflect.DeepEqual(d.Rejected, []string{"gone", "ghost"}) {
		t.Fatalf("preview: %+v", d)
	}
	if code, body := e.importList("bob", address, "active", d.Hash); code != 200 || !strings.Contains(body, `"added":1`) {
		t.Fatalf("add: %d %s", code, body)
	}
	if have := e.onShelf("bob", "hosted/"+e.host()+"/alice/kept", "hosted/"+e.host()+"/alice/gone", ghost.ID); len(have) != 1 || !have["hosted/"+e.host()+"/alice/kept"] {
		t.Fatalf("shelf: %v", have)
	}
	// Nor did either become a path source: the rows that were there are the only ones.
	if found := e.inCatalogue(e.host()+"/alice/gone/gone", e.host()+"/nobody/ghost/ghost"); len(found) != 0 {
		t.Fatalf("path-source rows were made: %v", found)
	}
}

// A list that names one skill twice, however it spells it, shows and adds it once, and the hash is of what was shown.
func TestListImportDedupes(t *testing.T) {
	e := newImportEnv(t, WithPublicURL("https://reet.example.net"))
	e.publish("mine", true)
	l := skillfetch.List{Name: "Twice", Skills: []ref.Ref{
		entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"),
		entry(t, "https://reet.example.net/alice/mine"),
		entry(t, "https://skills.sh/anthropics/skills/ui-polish"),
		entry(t, "https://reet.example.net:443/alice/mine"),
		entry(t, "https://www.skills.sh/anthropics/skills/last"),
	}}
	e.reader.set(otherHost, otherSlug, l)
	d := e.mustPreview("bob", otherPage)
	if len(d.Skills) != 3 || d.NewCount != 3 || d.Skills[0].Name != "ui-polish" || d.Skills[1].Name != "mine" || d.Skills[2].Name != "last" {
		t.Fatalf("preview: %+v", d)
	}
	ids := []string{"anthropics/skills/ui-polish", "hosted/reet.example.net/alice/mine", "anthropics/skills/last"}
	if d.Hash != listImportHash([]ref.Ref{{ID: ids[0]}, {ID: ids[1]}, {ID: ids[2]}}) {
		t.Fatalf("the hash covers what was not shown: %s", d.Hash)
	}
	if code, body := e.importList("bob", otherPage, "active", d.Hash); code != 200 || !strings.Contains(body, `"added":3`) {
		t.Fatalf("add: %d %s", code, body)
	}
}

// An empty list is a list, and says so with empty arrays, never null.
func TestListImportAnswersWithEmptyArraysNotNull(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, skillfetch.List{Name: "Nothing yet"})
	_, body := e.preview("bob", otherPage)
	if !strings.Contains(body, `"skills":[]`) || !strings.Contains(body, `"rejected":[]`) || strings.Contains(body, "null") {
		t.Fatalf("%s", body)
	}
	var d previewDoc
	if json.Unmarshal([]byte(body), &d) != nil || d.NewCount != 0 || d.Hash != listImportHash(nil) {
		t.Fatalf("%s", body)
	}
	if code, body := e.importList("bob", otherPage, "active", d.Hash); code != 200 || !strings.Contains(body, `"added":0`) {
		t.Fatalf("add: %d %s", code, body)
	}
}

// Something that answers at the address but is not a list, such as `{}`, has no name and is not read as one.
func TestListImportAListWithNoNameIsUnreadable(t *testing.T) {
	e := newImportEnv(t)
	e.reader.set(otherHost, otherSlug, skillfetch.List{Skills: []ref.Ref{entry(t, "https://www.skills.sh/anthropics/skills/ui-polish")}})
	for name, call := range map[string]func() (int, string){
		"preview": func() (int, string) { return e.preview("bob", otherPage) },
		"add":     func() (int, string) { return e.importList("bob", otherPage, "active", listImportHash(nil)) },
	} {
		if code, body := call(); code < 400 || body != unreadable {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
}

// What the other server says is never echoed beyond the list's name, description and the refs rebuilt from its urls.
func TestListImportNeverEchoesWhatTheServerSaid(t *testing.T) {
	const secret = "s3cret-token-in-the-body"
	t.Run("a reader's own error text", func(t *testing.T) {
		e := newImportEnv(t)
		e.reader.err = fmt.Errorf("read tcp 10.9.8.7:443: %s", secret)
		code, body := e.preview("bob", otherPage)
		if code != 502 || body != unreadable {
			t.Fatalf("%d %s", code, body)
		}
	})
	serve := func(t *testing.T, status int, body string) *importEnv {
		t.Helper()
		tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(body))
		}))
		t.Cleanup(tls.Close)
		e := newImportEnv(t, WithSkillFetcher(skillfetch.Fetcher{Client: tls.Client()}))
		e.tlsHost = strings.TrimPrefix(tls.URL, "https://")
		return e
	}
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"a server error":              {500, `{"error":"` + secret + `"}`},
		"not found":                   {404, secret},
		"not json":                    {200, "<html>" + secret + "</html>"},
		"json that is not a list":     {200, `{"error":"` + secret + `"}`},
		"a list with a name of space": {200, `{"name":"   ","error":"` + secret + `"}`},
	} {
		t.Run(name, func(t *testing.T) {
			e := serve(t, tc.status, tc.body)
			code, body := e.preview("bob", "https://"+e.tlsHost+"/l/"+otherSlug)
			if code < 400 || strings.Contains(body, secret) || body != unreadable {
				t.Fatalf("preview: %d %s", code, body)
			}
			if code, body = e.importList("bob", "https://"+e.tlsHost+"/l/"+otherSlug, "active", "x"); code < 400 || strings.Contains(body, secret) || body != unreadable {
				t.Fatalf("add: %d %s", code, body)
			}
		})
	}
}

// An address the guard will not connect to says so, in the words add by link uses, without saying which address.
func TestListImportSaysWhenTheGuardRefusesAnAddress(t *testing.T) {
	e := newImportEnv(t, WithSkillFetcher(skillfetch.Fetcher{}))
	for _, address := range []string{"https://127.0.0.1:9/l/" + otherSlug, "https://10.0.0.5/l/" + otherSlug} {
		code, body := e.preview("bob", address)
		if code != 400 || !strings.Contains(body, "not one this server may connect to") || strings.Contains(body, "127.0.0.1") || strings.Contains(body, "10.0.0.5") {
			t.Fatalf("%s: %d %s", address, code, body)
		}
		want := skillCopyProblem(refusedAddress(t))
		var in struct{ Error string }
		if json.Unmarshal([]byte(body), &in) != nil || in.Error != want {
			t.Fatalf("%s: %q is not the sentence add by link shows, %q", address, body, want)
		}
	}
}

// refusedAddress is the error the guard gives for a private address, from a real fetch.
func refusedAddress(t *testing.T) error {
	t.Helper()
	_, err := skillfetch.Fetcher{}.ReadList(context.Background(), skillfetch.ListAddress{Host: "127.0.0.1:9", Slug: "x"})
	if !skillfetch.IsRefusedAddress(err) {
		t.Fatalf("the guard did not refuse: %v", err)
	}
	return err
}

func TestListImportRefusesAnAddressThatIsNotAListAddress(t *testing.T) {
	e := newImportEnv(t)
	for _, address := range []string{"", "not an address", "http://" + otherHost + "/l/" + otherSlug, otherPage + "?x=1", "https://" + otherHost + "/shared", "https://user@" + otherHost + "/l/" + otherSlug} {
		code, body := e.preview("bob", address)
		if code != 400 || !strings.Contains(body, "address of a list") {
			t.Fatalf("%q: %d %s", address, code, body)
		}
	}
	if code, _ := e.importList("bob", "", "active", ""); code != 400 {
		t.Fatalf("add with no address: %d", code)
	}
	if e.reader.calls() != 0 {
		t.Fatal("an address that is not a list's was fetched")
	}
}

func TestListImportHashIsOfTheIdsInOrder(t *testing.T) {
	refs := []ref.Ref{{ID: "a/b/one"}, {ID: "hosted/x.example/u/two"}, {ID: "c.example/three"}}
	sum := sha256.Sum256([]byte("a/b/one\nhosted/x.example/u/two\nc.example/three"))
	if got := listImportHash(refs); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash %s", got)
	}
	if listImportHash(refs) == listImportHash([]ref.Ref{refs[1], refs[0], refs[2]}) {
		t.Fatal("the order does not change the hash")
	}
	if listImportHash(refs) == listImportHash(refs[:2]) {
		t.Fatal("a missing skill does not change the hash")
	}
	// Only the id counts: a list is the same list whatever the page says of its skills.
	if listImportHash(refs) != listImportHash([]ref.Ref{{ID: "a/b/one", Slug: "x"}, refs[1], refs[2]}) {
		t.Fatal("something besides the id changed the hash")
	}
}

func TestListImportKind(t *testing.T) {
	for want, r := range map[string]ref.Ref{
		"GitHub":       entry(t, "https://www.skills.sh/anthropics/skills/ui-polish"),
		"web index":    entry(t, "https://skills.sh/site/docs.example.com/guide"),
		"another reet": entry(t, "https://skills.example.org/mia/checkout-flow"),
		"this reet":    {ID: "hosted/reet.example.net/alice/mine", Source: "reet.example.net/alice", Slug: "mine", SourceType: "hosted"},
	} {
		if got := importKind(r); got != want {
			t.Errorf("%+v is %q, want %q", r, got, want)
		}
	}
}
