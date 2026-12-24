package store

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
)

func TestValidateHostedBundles(t *testing.T) {
	good := "---\nname: demo\ndescription: >-\n  A description\n  across lines.\n---\n\nInstructions.\n"
	valid := HostedSkill{Slug: "demo", Content: good}
	if err := ValidateHostedSkill(&valid); err != nil || valid.Description != "A description across lines." {
		t.Fatalf("valid frontmatter: %+v %v", valid, err)
	}
	cases := []HostedSkill{
		{Slug: "../bad", Content: good},
		{Slug: "other", Content: good},
		{Slug: "demo", Content: "# no frontmatter"},
		{Slug: "demo", Content: strings.Replace(good, "name: demo", "name: [demo]", 1)},
		{Slug: "demo", Content: strings.Replace(good, "name: demo", "name: demo\nname: demo", 1)},
		{Slug: "demo", Content: "---\nname: demo\ndescription: ok\n---\n"},
		{Slug: "demo", Content: good, Files: map[string][]byte{"SKILL.md": []byte("replace")}},
		{Slug: "demo", Content: good, Files: map[string][]byte{"../secret": nil}},
		{Slug: "demo", Content: good, Files: map[string][]byte{"/absolute": nil}},
		{Slug: "demo", Content: good, Files: map[string][]byte{"scripts\\bad.py": nil}},
		{Slug: "demo", Content: good, Files: map[string][]byte{"a/../bad": nil}},
		{Slug: "demo", Content: good, Files: map[string][]byte{".well-known/index.json": nil}},
		{Slug: "demo", Content: good, Files: map[string][]byte{"too-large": make([]byte, 2<<20)}},
	}
	for i, sk := range cases {
		if err := ValidateHostedSkill(&sk); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestHostedStorageSurvivesReopenAndShelfRestore(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("host@example.com", "Host", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimPublishingUsername(u.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	sk := HostedSkill{Slug: "demo", Content: "---\nname: demo\ndescription: Description\n---\n\nInstructions\n", Published: true, Files: map[string][]byte{"asset.bin": {0, 255}}}
	if _, err := st.SaveHostedSkill(u.ID, sk); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := st.PublishedHostedSkill("alice", "demo")
	if err != nil || string(got.Files["asset.bin"]) != string([]byte{0, 255}) || got.CreatedAt == 0 {
		t.Fatalf("reopened: %+v %v", got, err)
	}
	restored := Skill{ID: "hosted/reet.sh/alice/demo", SourceType: "hosted", URL: "https://reet.sh/alice/demo"}
	if _, err := st.RestoreSnapshotFor(u.ID, Snapshot{Skills: []Skill{restored}}); err != nil {
		t.Fatal(err)
	}
	shelf, ok, err := st.GetFor(u.ID, restored.ID)
	if err != nil || !ok || shelf.SourceType != "hosted" || shelf.Source != "reet.sh/alice" {
		t.Fatalf("restore: %+v %v", shelf, err)
	}
	restored.URL = "https://other.example/alice/demo"
	if _, err := st.RestoreSnapshotFor(u.ID, Snapshot{Skills: []Skill{restored}}); err == nil {
		t.Fatal("accepted mismatched hosted URL")
	}
}

func TestHostedPrefixNormalization(t *testing.T) {
	good := map[string]string{"": "", "reet": "reet-", "Reet--": "reet-", " acme ": "acme-", "my-team-": "my-team-"}
	for in, want := range good {
		got, err := NormalizeHostedPrefix(in)
		if err != nil || got != want {
			t.Errorf("NormalizeHostedPrefix(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"bad name", "a--b", "-lead", "way-too-long-prefix-that-exceeds-the-limit"} {
		if _, err := NormalizeHostedPrefix(in); err == nil {
			t.Errorf("NormalizeHostedPrefix(%q) accepted", in)
		}
	}
}

func TestHostedDraftHidesItsShelfProjectionAndKeepsItsData(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser("hide@example.com", "Hide", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPublishingUsername(u.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	sk := HostedSkill{Slug: "demo", Content: "---\nname: demo\ndescription: Description\n---\n\nInstructions\n", Published: true}
	if _, err := s.SaveHostedSkill(u.ID, sk); err != nil {
		t.Fatal(err)
	}
	rf, err := ref.ParseAt("https://reet.sh/alice/demo", "reet.sh")
	if err != nil {
		t.Fatal(err)
	}
	test := true
	if _, err := s.UpsertFor(u.ID, rf, Patch{Bookmarked: &test}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostedSkillVisible(rf.ID, true); err != nil {
		t.Fatal(err)
	}
	note := "Keep this note"
	if _, err := s.PatchFor(u.ID, rf.ID, Patch{Notes: &note}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSkillTagsFor(u.ID, rf.ID, []string{"keep"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.CreateList(u.ID, "Kit", "", "private")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddListSkill(list.ID, rf.ID, "", u.ID); err != nil {
		t.Fatal(err)
	}

	assertVisible := func(want int, when string) {
		t.Helper()
		shelf, counts, err := s.ListFor(u.ID, Filter{})
		if err != nil || len(shelf) != want || counts.All != want {
			t.Fatalf("%s: shelf=%+v counts=%+v err=%v", when, shelf, counts, err)
		}
		items, err := s.listSkills(list.ID)
		if err != nil || len(items) != want {
			t.Fatalf("%s: list=%+v err=%v", when, items, err)
		}
		shared, err := s.SharedListByID(list.ID)
		if err != nil || shared.SkillCount != want {
			t.Fatalf("%s: list count=%+v err=%v", when, shared, err)
		}
		open, openCounts, err := s.List(Filter{})
		if err != nil || len(open) != want || openCounts.All != want {
			t.Fatalf("%s: open shelf=%+v counts=%+v err=%v", when, open, openCounts, err)
		}
	}
	assertVisible(1, "published")
	if err := s.SetHostedSkillVisible(rf.ID, false); err != nil {
		t.Fatal(err)
	}
	assertVisible(0, "draft")
	renamedRef, err := ref.ParseAt("https://reet.sh/alice/demo-two", "reet.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameHostedSkill(u.ID, "demo", "demo-two", rf, renamedRef, 0); err != nil {
		t.Fatal(err)
	}
	assertVisible(0, "renamed draft")
	if err := s.SetHostedSkillVisible(renamedRef.ID, true); err != nil {
		t.Fatal(err)
	}
	assertVisible(1, "renamed published")
	shelf, _, err := s.ListFor(u.ID, Filter{})
	if err != nil || shelf[0].Notes != note {
		t.Fatalf("notes lost across the draft and rename: %+v %v", shelf, err)
	}
	if err := s.SetHostedSkillVisible(renamedRef.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHostedSkill(u.ID, "demo-two", renamedRef.ID); err != nil {
		t.Fatal(err)
	}
	assertVisible(0, "deleted")
}

func TestPublishedHostedSkillsListsOnlyPublicEnabledAuthors(t *testing.T) {
	st, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	alice, err := st.CreateUser("alice@example.com", "Alice", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveHostedSkill(alice.ID, HostedSkill{Slug: "demo", Content: "---\nname: demo\ndescription: Demo\n---\n\nInstructions\n", Published: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveHostedSkill(alice.ID, HostedSkill{Slug: "draft", Content: "---\nname: draft\ndescription: Draft\n---\n\nInstructions\n"}); err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreateUser("bob@example.com", "Bob", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimPublishingUsername(bob.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveHostedSkill(bob.ID, HostedSkill{Slug: "hidden", Content: "---\nname: hidden\ndescription: Hidden\n---\n\nInstructions\n", Published: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserDisabled(bob.ID, true); err != nil {
		t.Fatal(err)
	}
	refs, err := st.PublishedHostedSkills()
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].Username != "alice" || refs[0].Slug != "demo" {
		t.Fatalf("published refs = %+v", refs)
	}
}

// Hiding and deleting a written skill reach its catalogue row under every
// address the server was reached by, and nobody else's row.
func TestHostedHideAndDeleteCoverEveryAddress(t *testing.T) {
	s := newStore(t)
	alice, _ := s.CreateUser("a@example.com", "A", "member", "hash")
	malice, _ := s.CreateUser("m@example.com", "M", "member", "hash")
	if err := s.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPublishingUsername(malice.ID, "malice"); err != nil {
		t.Fatal(err)
	}
	sk := HostedSkill{Slug: "demo", Content: "---\nname: demo\ndescription: Description\n---\n\nInstructions\n", Published: true}
	for _, uid := range []int64{alice.ID, malice.ID} {
		if _, err := s.SaveHostedSkill(uid, sk); err != nil {
			t.Fatal(err)
		}
	}
	test := true
	add := func(uid int64, url, host string) ref.Ref {
		t.Helper()
		rf, err := ref.ParseAt(url, host)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpsertFor(uid, rf, Patch{Bookmarked: &test}); err != nil {
			t.Fatal(err)
		}
		return rf
	}
	public := add(alice.ID, "https://reet.example.com/alice/demo", "reet.example.com")
	local := add(alice.ID, "http://localhost:8080/alice/demo", "localhost:8080")
	add(alice.ID, "https://reet.example.com/alice/demo-two", "reet.example.com")
	add(malice.ID, "https://reet.example.com/malice/demo", "reet.example.com")
	hidden := func() map[string]bool {
		t.Helper()
		rows, err := s.db.Query(`SELECT id FROM skills WHERE hidden=1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var id string
			rows.Scan(&id)
			out[id] = true
		}
		return out
	}
	refs, err := s.HostedSkillRefs(alice.ID, "demo")
	if err != nil || len(refs) != 2 {
		t.Fatalf("refs: %+v %v", refs, err)
	}
	if err := s.HideHostedSkill(alice.ID, "demo"); err != nil {
		t.Fatal(err)
	}
	if got := hidden(); len(got) != 2 || !got[public.ID] || !got[local.ID] {
		t.Fatalf("hidden after hide: %v", got)
	}
	if err := s.SetHostedSkillVisible(public.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHostedSkillVisible(local.ID, true); err != nil {
		t.Fatal(err)
	}
	// The id is of an address the skill was never published from.
	if err := s.DeleteHostedSkill(alice.ID, "demo", "hosted/127.0.0.1/alice/demo"); err != nil {
		t.Fatal(err)
	}
	if got := hidden(); len(got) != 2 || !got[public.ID] || !got[local.ID] {
		t.Fatalf("hidden after delete: %v", got)
	}
}

// The summary names a skill's files without the bundle coming into Go: with the stored bundle made one that cannot be
// decoded, the full read fails and the summary does not.
func TestPublishedHostedSummaryNamesFilesWithoutTheBundle(t *testing.T) {
	st, err := openTemplateStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	alice, err := st.CreateUser("alice@example.com", "Alice", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimPublishingUsername(alice.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"references/help.md": []byte("Help"), "assets/data.bin": {0, 255}, "références.md": []byte("y")}
	save := func(slug string, published bool, files map[string][]byte) {
		t.Helper()
		sk := HostedSkill{Slug: slug, Content: "---\nname: " + slug + "\ndescription: About " + slug + "\n---\n\nInstructions\n", Published: published, Files: files}
		if _, err := st.SaveHostedSkill(alice.ID, sk); err != nil {
			t.Fatal(err)
		}
	}
	save("demo", true, files)
	save("bare", true, nil)
	save("draft", false, files)
	// A name reet refuses today, on a page saved before it did.
	files[`notes/say "hi".md`] = []byte("x")
	raw, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE hosted_skills SET files=? WHERE slug='demo'`, string(raw)); err != nil {
		t.Fatal(err)
	}

	full, err := st.PublishedHostedSkill("alice", "demo")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := st.PublishedHostedSummary("alice", "demo", true)
	if err != nil || sum.Slug != "demo" || sum.Description != "About demo" || !reflect.DeepEqual(sum.Files, full.IndexFiles()) || len(sum.Files) != 5 || sum.Files[0] != "SKILL.md" {
		t.Fatalf("summary with files: %+v %v, the skill's own %v", sum, err, full.IndexFiles())
	}
	if sum, err = st.PublishedHostedSummary("alice", "demo", false); err != nil || sum.Description != "About demo" || sum.Files != nil {
		t.Fatalf("summary without files: %+v %v", sum, err)
	}
	if sum, err = st.PublishedHostedSummary("alice", "bare", true); err != nil || !reflect.DeepEqual(sum.Files, []string{"SKILL.md"}) {
		t.Fatalf("a skill with no supporting files: %+v %v", sum, err)
	}
	// Found as the full read finds it: published, an author who is not disabled, and the right name.
	for _, c := range []struct{ user, slug string }{{"alice", "draft"}, {"alice", "nothing"}, {"bob", "demo"}} {
		if _, err := st.PublishedHostedSummary(c.user, c.slug, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s/%s: %v, want ErrNotFound", c.user, c.slug, err)
		}
	}
	if err := st.SetUserDisabled(alice.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishedHostedSummary("alice", "demo", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("a disabled author's skill: %v, want ErrNotFound", err)
	}
	if err := st.SetUserDisabled(alice.ID, false); err != nil {
		t.Fatal(err)
	}

	if _, err := st.db.Exec(`UPDATE hosted_skills SET files='[]' WHERE slug='demo'`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishedHostedSkill("alice", "demo"); err == nil {
		t.Fatal("the full read of an undecodable bundle worked")
	}
	if sum, err = st.PublishedHostedSummary("alice", "demo", true); err != nil || !reflect.DeepEqual(sum.Files, []string{"SKILL.md"}) {
		t.Fatalf("summary of an undecodable bundle: %+v %v", sum, err)
	}
}

func TestAPageRefusesTheFilesACopyRefuses(t *testing.T) {
	sk := canonicalHostedFixture("demo", "body")
	sk.Files = map[string][]byte{"assets/credentials.json": []byte("{}")}
	err := ValidateHostedSkill(&sk)
	want := "reet will not hold assets/credentials.json: files with that name usually carry settings or credentials. Rename it or take it out, then save again."
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v", err)
	}
}

// A name the private copy can't have is refused when the skill is saved, and the person is told which file and why.
func TestASaveRefusesTheNamesACopyRefuses(t *testing.T) {
	for _, c := range []struct {
		files []string
		says  string
	}{
		{[]string{"notes: draft.md"}, "“notes: draft.md”: a name can't have : in it"},
		{[]string{"a|b.md"}, "“a|b.md”: a name can't have | in it"},
		{[]string{`the "plan".md`}, `“the "plan".md”: a name can't have " in it`},
		{[]string{"a*.md"}, "“a*.md”: a name can't have * in it"},
		{[]string{"A.md", "a.md"}, "“a.md”: it clashes with A.md"},
		{[]string{"docs", "docs/a.md"}, "“docs/a.md”: it clashes with docs"},
		{[]string{"notes."}, "“notes.”: a name can't end in a dot or a space"},
		{[]string{"refs /a.md"}, "“refs /a.md”: a name can't end in a dot or a space"},
		{[]string{"nul.md"}, "“nul.md”: Windows keeps that name for itself"},
		{[]string{"a\u200bb.md"}, "“a\u200bb.md”: it has a character in it that can't be seen"},
		{[]string{strings.Repeat("a/", 33) + "b.md"}, "it is inside too many folders"},
		{[]string{"a#b.md"}, "a#b.md"},
		{[]string{".env"}, ".env"},
	} {
		sk := canonicalHostedFixture("demo", "body")
		sk.Files = map[string][]byte{}
		for _, name := range c.files {
			sk.Files[name] = nil
		}
		if err := ValidateHostedSkill(&sk); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%q: %v", c.files, err)
		}
	}
}

func TestLibraryCopyRuleIsTheOneTheSaveUses(t *testing.T) {
	for _, c := range []struct {
		folder, md string
		ok         bool
	}{
		{"pdf_tools", "---\nname: pdf_tools\ndescription: d\n---\nbody\n", true},
		{"frontend-design", "---\nname: Frontend Design\ndescription: d\n---\nbody\n", true},
		{"demo", "---\nname: demo\ndescription: d\n---\nbody\n", true},
		{"demo", "---\nname: other\ndescription: d\n---\nbody\n", false},
		{"notes", "# Notes\nno front matter\n", false},
	} {
		if err := ValidateLibrarySkillCopy(c.folder, []byte(c.md)); (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.folder, err, c.ok)
		}
	}
}

// draftFixture is a skill as Write a skill sends it, with the status its switch stands for.
func draftFixture(name, body, status string) HostedSkill {
	sk := canonicalHostedFixture(name, body)
	sk.Status = status
	return sk
}

func mustSaveHosted(t *testing.T, s *Store, uid int64, sk HostedSkill) HostedSkill {
	t.Helper()
	saved, err := s.SaveHostedSkill(uid, sk)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// neverSent fails when machines were told to install name at any moment from now to well past the grace period.
func neverSent(t *testing.T, s *Store, uid int64, name, when string) {
	t.Helper()
	now := time.Now()
	for _, after := range []time.Duration{0, SkillGrace / 2, SkillGrace, time.Hour} {
		if active, _ := desiredNames(desiredAt(t, s, uid, now.Add(after))); slices.Contains(active, name) {
			t.Fatalf("%s: %s after it, machines are told to install %v", when, after, active)
		}
	}
}

// Only publishing needs a username. A draft saved without one has its private copy and its library entry, keeps both
// when it is renamed, edited from the library and published once a name is claimed.
func TestADraftNeedsNoUsername(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	published := draftFixture("tidy", "First", "")
	published.Published = true
	if _, err := s.SaveHostedSkill(uid, published); !errors.Is(err, ErrPublishUsername) {
		t.Fatalf("saved public without a username: %v", err)
	}
	if ok, err := s.HostedSkillExists(uid, "tidy"); err != nil || ok {
		t.Fatal("the refused save kept something", err)
	}
	saved := mustSaveHosted(t, s, uid, draftFixture("tidy", "First", ""))
	item := skillStateNamed(t, s, uid, "tidy")
	if saved.ItemID != item.id || saved.Status != SkillActive || item.bundle == "" || item.revision == "" {
		t.Fatalf("saved %+v, item %+v", saved, item)
	}
	var sources int
	if err := s.db.QueryRow(`SELECT count(*) FROM hosted_sync_sources WHERE user_id=? AND slug='tidy' AND bundle_id=?`, uid, item.bundle).Scan(&sources); err != nil || sources != 1 {
		t.Fatalf("private sources: %d %v", sources, err)
	}
	if _, err := s.PublishSkillFor(uid, item.id, true); !errors.Is(err, ErrPublishUsername) {
		t.Fatalf("published without a username: %v", err)
	}
	renamed, err := s.RenameHostedSkill(uid, "tidy", "neat", ref.Ref{}, ref.Ref{}, 0)
	if err != nil || renamed.ItemID != item.id || renamed.Status != SkillActive {
		t.Fatalf("renamed: %+v %v", renamed, err)
	}
	if got := skillStateNamed(t, s, uid, "neat"); got.id != item.id {
		t.Fatalf("the rename made another item: %+v", got)
	}
	// Edited through its library entry, the draft Write a skill opens follows.
	if _, err = s.SetSkillContentFor(uid, item.id, contentFiles("neat", "Second"), PrivateSkillOrigin{Kind: "edit"}); err != nil {
		t.Fatal(err)
	}
	hosted, err := s.HostedSkillsFor(uid)
	if err != nil || len(hosted) != 1 || !strings.Contains(hosted[0].Content, "Second") || hosted[0].ItemID != item.id || hosted[0].Status != SkillActive {
		t.Fatalf("written skills: %+v %v", hosted, err)
	}
	if err = s.ClaimPublishingUsername(uid, "writer"); err != nil {
		t.Fatal(err)
	}
	if out, err := s.PublishSkillFor(uid, item.id, true); err != nil || !out.Published {
		t.Fatalf("publish: %+v %v", out, err)
	}
	if _, err = s.PublishedHostedSkill("writer", "neat"); err != nil {
		t.Fatal(err)
	}
	if items, err := s.LibraryFor(uid); err != nil || len(items) != 1 {
		t.Fatalf("library: %+v %v", items, err)
	}
}

// A draft saved off the machines reaches none until it is switched on, and nothing is asked of them.
func TestANewDraftStartsOffTheMachines(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	reportAgent(t, s, uid, "elitebook")
	saved := mustSaveHosted(t, s, uid, draftFixture("tidy", "Half", SkillArchived))
	if saved.Status != SkillArchived || saved.ItemID == "" || skillStateNamed(t, s, uid, "tidy").revision == "" {
		t.Fatalf("saved: %+v", saved)
	}
	neverSent(t, s, uid, "tidy", "a new draft that is off")
	mustSaveHosted(t, s, uid, draftFixture("tidy", "More", SkillArchived))
	neverSent(t, s, uid, "tidy", "saved again")
	if r := skillRemovals(t, s, uid); len(r) != 0 {
		t.Fatalf("machines are asked to remove a skill they never had: %+v", r)
	}
	on := time.Now()
	if err := s.SetSkillStatusFor(uid, []string{saved.ItemID}, SkillActive, on); err != nil {
		t.Fatal(err)
	}
	if active, _ := desiredNames(desiredAt(t, s, uid, on.Add(SkillGrace/2))); len(active) != 0 {
		t.Fatalf("sent inside the grace period: %v", active)
	}
	if active, _ := desiredNames(desiredAt(t, s, uid, on.Add(SkillGrace))); !reflect.DeepEqual(active, []string{"tidy"}) {
		t.Fatalf("switched on, machines are sent %v", active)
	}
}

func TestASaveWithoutAStatusIsActive(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	if saved := mustSaveHosted(t, s, uid, draftFixture("tidy", "Done", "")); saved.Status != SkillActive {
		t.Fatalf("saved: %+v", saved)
	}
	if active, _ := desiredNames(desiredAt(t, s, uid, time.Now())); !reflect.DeepEqual(active, []string{"tidy"}) {
		t.Fatalf("machines are sent %v", active)
	}
	if _, err := s.SaveHostedSkill(uid, draftFixture("other", "Done", "parked")); err == nil {
		t.Fatal("an unknown status was accepted")
	}
}

// The client sends whole records back, so a save of a skill that exists never moves it.
func TestStatusIsIgnoredForASkillThatExists(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	mustSaveHosted(t, s, uid, draftFixture("on", "One", SkillActive))
	mustSaveHosted(t, s, uid, draftFixture("off", "One", SkillArchived))
	if saved := mustSaveHosted(t, s, uid, draftFixture("on", "Two", SkillArchived)); saved.Status != SkillActive {
		t.Fatalf("a save switched a skill off: %+v", saved)
	}
	if saved := mustSaveHosted(t, s, uid, draftFixture("off", "Two", SkillActive)); saved.Status != SkillArchived {
		t.Fatalf("a save switched a skill on: %+v", saved)
	}
	neverSent(t, s, uid, "off", "a skill that is off")
}

// A skill deleted and written again starts with the status of the save, wherever it was deleted from: one that was on
// must not go back to the machines, half written, as a draft that is off. Machines may still hold what they had, so
// its name stays on the removal list.
func TestWritingADeletedSkillAgainUsesTheStatus(t *testing.T) {
	for from, remove := range map[string]func(*Store, int64, string, time.Time) error{
		"Skills": func(s *Store, uid int64, item string, at time.Time) error {
			return s.DeleteSkillsFor(uid, []string{item}, false, at)
		},
		"Write a skill": func(s *Store, uid int64, _ string, _ time.Time) error {
			return s.DeleteHostedSkill(uid, "tidy", "")
		},
	} {
		// Deleted a moment ago, and long enough ago that machines have taken it off.
		for _, ago := range []time.Duration{0, 2 * SkillGrace} {
			for _, body := range []string{"On", "Half"} { // the text as it was, and new text
				s := newStore(t)
				uid, _ := s.DefaultOwner()
				item := mustSaveHosted(t, s, uid, draftFixture("tidy", "On", "")).ItemID
				if err := remove(s, uid, item, time.Now().Add(-ago)); err != nil {
					t.Fatal(err)
				}
				if ago > 0 {
					if _, err := s.db.Exec(`UPDATE library_items SET deleted_at=? WHERE user_id=? AND id=?`, time.Now().Add(-ago).UnixMilli(), uid, item); err != nil {
						t.Fatal(err)
					}
				}
				saved := mustSaveHosted(t, s, uid, draftFixture("tidy", body, SkillArchived))
				if saved.Status != SkillArchived {
					t.Fatalf("%s: %+v", from, saved)
				}
				var live skillStateRow
				for _, r := range skillStatesNamed(t, s, uid, "tidy") {
					if r.deletedAt == 0 {
						live = r
					}
				}
				for _, after := range []time.Duration{0, SkillGrace / 2, SkillGrace, time.Hour} {
					for _, a := range desiredAt(t, s, uid, time.Now().Add(after)).Active {
						if a.Item == live.id {
							t.Fatalf("%s, deleted %s ago: %s after the save, machines are sent %+v", from, ago, after, a)
						}
					}
				}
				if _, ok := skillRemovals(t, s, uid)["tidy"]; !ok {
					t.Fatalf("%s: machines that still hold it are not asked to remove it", from)
				}
				if _, remove := desiredNames(desiredAt(t, s, uid, time.Now().Add(time.Hour))); !reflect.DeepEqual(remove, []string{"tidy"}) {
					t.Fatalf("%s: machines are told to remove %v", from, remove)
				}
			}
		}
	}
	// Without a status a restored skill keeps the one it had; with one it can start on.
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	for _, c := range []struct{ had, sent, want string }{
		{SkillActive, "", SkillActive}, {SkillArchived, "", SkillArchived}, {SkillArchived, SkillActive, SkillActive},
	} {
		name := "was-" + c.had + "-" + c.sent + "x"
		item := mustSaveHosted(t, s, uid, draftFixture(name, "One", c.had)).ItemID
		if err := s.DeleteSkillsFor(uid, []string{item}, false, time.Now()); err != nil {
			t.Fatal(err)
		}
		if saved := mustSaveHosted(t, s, uid, draftFixture(name, "Two", c.sent)); saved.ItemID != item || saved.Status != c.want {
			t.Fatalf("%+v: %+v", c, saved)
		}
	}
}

// A machine may have a skill of its own by the name of a draft that has never been on the machines. reet never put it
// there, so deleting the draft, bringing it back or renaming it must not take it off.
func TestADraftThatWasNeverOnLeavesAMachinesOwnSkillAlone(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	alone := func(when string) {
		t.Helper()
		if r := skillRemovals(t, s, uid); len(r) != 0 {
			t.Fatalf("%s: machines are asked to remove %+v", when, r)
		}
	}
	item := mustSaveHosted(t, s, uid, draftFixture("tidy", "Half", SkillArchived)).ItemID
	if err := s.DeleteSkillsFor(uid, []string{item}, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	alone("deleted from Skills")
	if err := s.UndeleteSkillsFor(uid, []string{item}); err != nil {
		t.Fatal(err)
	}
	alone("brought back")
	if _, err := s.RenameHostedSkill(uid, "tidy", "neat", ref.Ref{}, ref.Ref{}, 0); err != nil {
		t.Fatal(err)
	}
	alone("renamed")
	// Its private copy can fail to be made, and land later through the library.
	if _, err := s.db.Exec(`UPDATE library_items SET bundle_id='',revision_id='' WHERE user_id=? AND id=?`, uid, item); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSkillContentFor(uid, item, contentFiles("neat", "First copy"), PrivateSkillOrigin{Kind: "edit"}); err != nil {
		t.Fatal(err)
	}
	alone("given its first copy")
	if err := s.DeleteHostedSkill(uid, "neat", ""); err != nil {
		t.Fatal(err)
	}
	alone("deleted from Write a skill")

	// One that has been on is taken off under the name machines had it by, and only that one.
	item = mustSaveHosted(t, s, uid, draftFixture("used", "Done", "")).ItemID
	if err := s.SetSkillStatusFor(uid, []string{item}, SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameHostedSkill(uid, "used", "spent", ref.Ref{}, ref.Ref{}, 0); err != nil {
		t.Fatal(err)
	}
	neverSent(t, s, uid, "spent", "renamed just after it was switched off")
	if err := s.DeleteHostedSkill(uid, "spent", ""); err != nil {
		t.Fatal(err)
	}
	if r := skillRemovals(t, s, uid); len(r) != 1 || r["used"].Reason != "deleted" {
		t.Fatalf("removals: %+v", r)
	}
}

// Machines keep a skill for the grace period after it is switched off, so an Undo sends nothing. Text saved in that
// time is saved in reet only.
func TestTextSavedJustAfterSwitchingOffIsNotSent(t *testing.T) {
	for how, save := range map[string]func(*Store, int64, string) error{
		"Write a skill": func(s *Store, uid int64, _ string) error {
			_, err := s.SaveHostedSkill(uid, draftFixture("tidy", "Half", ""))
			return err
		},
		"its library entry": func(s *Store, uid int64, item string) error {
			_, err := s.SetSkillContentFor(uid, item, contentFiles("tidy", "Half"), PrivateSkillOrigin{Kind: "edit"})
			return err
		},
	} {
		s := newStore(t)
		uid, _ := s.DefaultOwner()
		item := mustSaveHosted(t, s, uid, draftFixture("tidy", "Done", "")).ItemID
		if err := s.SetSkillStatusFor(uid, []string{item}, SkillArchived, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := save(s, uid, item); err != nil {
			t.Fatal(err)
		}
		neverSent(t, s, uid, "tidy", how)
		if _, remove := desiredNames(desiredAt(t, s, uid, time.Now().Add(SkillGrace))); !reflect.DeepEqual(remove, []string{"tidy"}) {
			t.Fatalf("%s: machines are told to remove %v", how, remove)
		}
	}
}

// A machine's own skill that has the name of a draft that was never on is not that draft. Neither Keep nor Archive
// takes it for the draft, which would send the half-written text to every machine or put the machine's files in it.
// With the draft gone the machine's skill is new, and is kept as a skill of its own.
func TestANewSkillIsNotKeptAsADraftOfItsName(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	agent := reportAgent(t, s, uid, "elitebook")
	reportOf(t, s, uid, agent, time.Now(), unknownOn("Tidy", "d1"))
	draft := mustSaveHosted(t, s, uid, draftFixture("tidy", "Half", SkillArchived))
	before := skillStateNamed(t, s, uid, "tidy")
	for _, status := range []string{SkillActive, SkillArchived} {
		for _, from := range []string{"", agent} {
			if kept, err := s.KeepNewSkillsFor(uid, []string{"tidy"}, status, from, time.Now()); !errors.Is(err, ErrSkillNotNew) {
				t.Fatalf("%s from %q: %+v %v", status, from, kept, err)
			}
		}
	}
	if after := skillStateNamed(t, s, uid, "tidy"); !reflect.DeepEqual(after, before) {
		t.Fatalf("the refused decision changed the draft: %+v, was %+v", after, before)
	}
	neverSent(t, s, uid, "tidy", "a refused Keep")
	if found, err := s.NewOnMachinesFor(uid); err != nil || len(found) != 0 {
		t.Fatalf("offered as new: %+v %v", found, err)
	}

	if err := s.DeleteHostedSkill(uid, "tidy", ""); err != nil {
		t.Fatal(err)
	}
	if found, err := s.NewOnMachinesFor(uid); err != nil || len(found) != 1 {
		t.Fatalf("new once the draft is gone: %+v %v", found, err)
	}
	kept, err := s.KeepNewSkillsFor(uid, []string{"tidy"}, SkillActive, "", time.Now())
	if err != nil || kept[0].Item == draft.ItemID {
		t.Fatalf("kept: %+v %v", kept, err)
	}
	neverSent(t, s, uid, "tidy", "kept, with no copy of its files yet")
}
