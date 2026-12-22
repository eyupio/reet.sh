package api

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

const hostedDemo = "---\nname: reet-demo\ndescription: A hosted skill.\n---\n\nFollow these instructions.\n"

// publishAsBob makes another account publish the skill reet-demo under bob and
// returns the link a person adds it by, and bob's account.
func publishAsBob(t *testing.T, e copyEnv) (string, int64) {
	t.Helper()
	bob, err := e.st.CreateUser("bob@example.com", "Bob", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err = e.st.ClaimPublishingUsername(bob.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	sk := store.HostedSkill{Slug: "reet-demo", Content: hostedDemo, Files: map[string][]byte{"references/help.md": []byte("Supporting text")}, Published: true}
	if _, err = e.st.SaveHostedSkill(bob.ID, sk); err != nil {
		t.Fatal(err)
	}
	return e.srv.URL + "/bob/reet-demo", bob.ID
}

// A skill added from someone else's published page has no machine to copy it
// from and no download to make: reet copies it from the page.
func TestForeignHostedSkillGetsTheFilesOfItsPublishedPage(t *testing.T) {
	e := newCopyEnv(t)
	link, _ := publishAsBob(t, e)
	if code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+link+`"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	e.settle()
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil || len(d.Active) != 1 || d.Active[0].Name != "reet-demo" || d.Active[0].Revision == "" {
		t.Fatalf("desired: %+v %v health %+v", d, err, e.health(t))
	}
	rev, err := e.st.PrivateSkillRevisionFor(e.uid, d.Active[0].Bundle, d.Active[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range rev.Files {
		got = append(got, f.Path)
	}
	if strings.Join(got, ",") != "SKILL.md,references/help.md" {
		t.Fatalf("files = %v", got)
	}
	origin, reference, err := e.st.SkillOriginFor(e.uid, d.Active[0].Item)
	if err != nil || origin != "imported" || reference != link {
		t.Fatalf("origin %q reference %q (want %q) %v", origin, reference, link, err)
	}
	if h := e.health(t); h.State == "getting" || h.State == "fetch-failed" || h.State == "copy-failed" {
		t.Fatalf("health: %+v", h)
	}
	if n := e.fetch.callCount(); n != 0 {
		t.Fatalf("a page of this server is not downloaded: %d fetches", n)
	}
	// Its original is the page, which is read, not downloaded.
	if code, body := do(t, e.srv, "GET", "/api/v2/skills/"+d.Active[0].Item+"/original", ""); code != 200 {
		t.Fatalf("original of a hosted skill: %d %s", code, body)
	}
}

// A page unpublished between adding the skill and the copy says so on the
// skill instead of leaving it silent.
func TestForeignHostedSkillUnpublishedBeforeTheCopySaysSo(t *testing.T) {
	e := newCopyEnv(t)
	link, bob := publishAsBob(t, e)
	rf, err := ref.ParseAt(link, strings.TrimPrefix(e.srv.URL, "http://"))
	if err != nil || rf.SourceType != "hosted" {
		t.Fatalf("ref %+v %v", rf, err)
	}
	if _, err = e.st.AddFor(e.uid, rf, store.Patch{}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.st.SaveHostedSkill(bob, store.HostedSkill{Slug: "reet-demo", Content: hostedDemo}); err != nil {
		t.Fatal(err)
	}
	e.api.s.kickSkillCopies(e.uid)
	e.settle()
	if h := e.health(t); h.State != "fetch-failed" || !strings.Contains(h.Reason, "no longer published") {
		t.Fatalf("health: %+v", h)
	}
	if d, _ := e.st.DesiredSkillsFor(e.uid, time.Now()); len(d.Active) != 0 {
		t.Fatalf("nothing is saved: %+v", d)
	}
}

func TestASkillFromAPageHereFollowsTheAuthorsUpdate(t *testing.T) {
	e := newCopyEnv(t)
	link, bob := publishAsBob(t, e)
	if code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+link+`"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	e.settle()
	sk := store.HostedSkill{Slug: "reet-demo", Content: strings.Replace(hostedDemo, "\n---\n", "\n---\nA new line\n", 1), Published: true}
	if _, err := e.st.SaveHostedSkill(bob, sk); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, e.srv, "GET", "/api/v2/skills/"+e.item(t)+"/original", "")
	if code != 200 || !strings.Contains(body, `"SKILL.md"`) {
		t.Fatalf("%d %s", code, body)
	}
	if n := e.fetch.callCount(); n != 0 {
		t.Fatalf("a page of this server is not downloaded: %d fetches", n)
	}
}

func TestABuiltInSkillCanBeAddedFromItsPage(t *testing.T) {
	e := newCopyEnv(t)
	code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+e.srv.URL+`/eyupio/reet-api-design"}`)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	e.settle()
	if h := e.health(t); h.State == "getting" || h.State == "fetch-failed" || h.State == "copy-failed" {
		t.Fatalf("health: %+v", h)
	}
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil || len(d.Active) != 1 || d.Active[0].Name != "reet-api-design" || d.Active[0].Revision == "" {
		t.Fatalf("desired: %+v %v", d, err)
	}
}

// Publishing here refuses a file reet will not hold, so the test writes one
// into the page's row to stand for a page whose stored files include it.
func TestASkillFromAPageHereCopiedWithoutARefusedFileUpdatesWithoutIt(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	dir := st.Dir()
	f := &stubFetcher{body: "v1"}
	h := New(st, deadFetcher(t), "", WithSkillFetcher(f))
	h.s.originalTTL = 0
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close() })
	uid, _ := st.DefaultOwner()
	e := copyEnv{srv, h, st, uid, f}
	link, _ := publishAsBob(t, e)
	raw, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { raw.Close() })
	setPage := func(content string) {
		t.Helper()
		files, _ := json.Marshal(map[string][]byte{"references/help.md": []byte("Supporting text"), "assets/settings.json": []byte("{}")})
		if _, err := raw.Exec(`UPDATE hosted_skills SET content=?,files=? WHERE slug='reet-demo'`, content, string(files)); err != nil {
			t.Fatal(err)
		}
	}
	setPage(hostedDemo)
	if code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+link+`"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	e.settle()
	if h := e.health(t); h.State != "fetch-failed" || !h.CanSkipFile {
		t.Fatalf("before: %+v", h)
	}
	item := e.item(t)
	if code, body := do(t, e.srv, "POST", "/api/v2/skills/retry", `{"items":["`+item+`"],"withoutBlocked":true}`); code != 200 || !strings.Contains(body, `"retried":1`) {
		t.Fatalf("retry: %d %s", code, body)
	}
	e.settle()
	// Nothing changed since the copy: the original compares equal.
	if code, body := do(t, e.srv, "GET", "/api/v2/skills/"+item+"/original", ""); code != 200 || !strings.Contains(body, `"state":"equal"`) {
		t.Fatalf("original: %d %s", code, body)
	}
	// The author changes the page, still holding the refused file.
	setPage(strings.Replace(hostedDemo, "\n---\n", "\n---\nA new line\n", 1))
	code, body := do(t, e.srv, "GET", "/api/v2/skills/"+item+"/original", "")
	if code != 200 || !strings.Contains(body, `"SKILL.md"`) || strings.Contains(body, "settings.json") {
		t.Fatalf("compare: %d %s", code, body)
	}
	var r struct{ Digest, Revision string }
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	code, body = do(t, e.srv, "POST", "/api/v2/skills/"+item+"/original", `{"digest":"`+r.Digest+`","revision":"`+r.Revision+`"}`)
	if code != 200 {
		t.Fatalf("apply: %d %s", code, body)
	}
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil || len(d.Active) != 1 {
		t.Fatalf("desired: %+v %v", d, err)
	}
	rev, err := e.st.PrivateSkillRevisionFor(e.uid, d.Active[0].Bundle, d.Active[0].Revision)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range rev.Files {
		got = append(got, f.Path)
	}
	if strings.Join(got, ",") != "SKILL.md,references/help.md" || !strings.Contains(string(rev.Files[0].Data), "A new line") {
		t.Fatalf("files = %v", got)
	}
}

// A page its author has unpublished says so, instead of "Couldn't get the
// original", and leaves the skill's files as they were.
func TestASkillFromAPageHereWhoseAuthorUnpublishedItSaysSo(t *testing.T) {
	e := newCopyEnv(t)
	link, bob := publishAsBob(t, e)
	if code, body := do(t, e.srv, "POST", "/api/skills", `{"input":"`+link+`"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	e.settle()
	item := e.item(t)
	before, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil || len(before.Active) != 1 {
		t.Fatalf("desired: %+v %v", before, err)
	}
	if _, err = e.st.SaveHostedSkill(bob, store.HostedSkill{Slug: "reet-demo", Content: hostedDemo}); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, e.srv, "GET", "/api/v2/skills/"+item+"/original", "")
	if code != 502 || !strings.Contains(body, "The page is no longer published.") {
		t.Fatalf("%d %s", code, body)
	}
	after, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil || len(after.Active) != 1 || after.Active[0].Revision != before.Active[0].Revision {
		t.Fatalf("the skill is unchanged: %+v %v", after, err)
	}
}
