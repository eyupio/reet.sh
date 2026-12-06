package store

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillbundle"
)

const demoHosted = "---\nname: reet-demo\ndescription: A hosted skill.\n---\n\nFollow these instructions.\n"

// A skill someone else published is a source reet copies from; the author's
// own written skill is not a source for itself.
func TestForeignHostedSkillIsACopySourceButAnOwnOneIsNot(t *testing.T) {
	s := newStore(t)
	reader, _ := s.DefaultOwner()
	author, err := s.CreateUser("author@example.com", "Author", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ClaimPublishingUsername(author.ID, "author"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveHostedSkill(author.ID, HostedSkill{Slug: "reet-demo", Content: demoHosted, Published: true}); err != nil {
		t.Fatal(err)
	}
	r, err := ref.ParseAt("https://reet.test/author/reet-demo", "reet.test")
	if err != nil || r.SourceType != "hosted" {
		t.Fatalf("ref %+v %v", r, err)
	}
	if _, err = s.AddFor(author.ID, r, Patch{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddFor(reader, r, Patch{}); err != nil {
		t.Fatal(err)
	}
	mine := skillStateNamed(t, s, author.ID, "reet-demo")
	theirs := skillStateNamed(t, s, reader, "reet-demo")
	if got, ok, err := s.SkillSourceFor(author.ID, mine.id); err != nil || ok {
		t.Fatalf("the author's own skill has a source: %+v %v %v", got, ok, err)
	}
	got, ok, err := s.SkillSourceFor(reader, theirs.id)
	if err != nil || !ok || got.SourceType != "hosted" || got.Source != "reet.test/author" || got.Slug != "reet-demo" {
		t.Fatalf("source = %+v %v %v", got, ok, err)
	}
	if needs, err := s.SkillsNeedingCopyFor(reader); err != nil || !reflect.DeepEqual(needs, []SkillCopyNeed{{Item: theirs.id, Name: "reet-demo", Kind: "fetch"}}) {
		t.Fatalf("needs = %+v %v", needs, err)
	}
	if n, err := s.MarkUnsourcedSkillsFor(reader); err != nil || n != 0 {
		t.Fatalf("marked %d unsourced, %v", n, err)
	}
	files, err := s.PublishedHostedFiles("author", "reet-demo")
	if err != nil || len(files) != 1 || files[0].Path != "SKILL.md" || string(files[0].Data) != demoHosted {
		t.Fatalf("files = %+v %v", files, err)
	}
	if _, err = s.SaveHostedSkill(author.ID, HostedSkill{Slug: "reet-demo", Content: demoHosted}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PublishedHostedFiles("author", "reet-demo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unpublished: %v", err)
	}
}

// A script kept from a machine and published keeps its executable bit on the page, so a copy made from the page can run.
func TestPublishedFilesKeepExecutable(t *testing.T) {
	s, uid, a, _ := observationFixture(t)
	if err := s.ClaimPublishingUsername(uid, "writer"); err != nil {
		t.Fatal(err)
	}
	in := machineImportFixture(t)
	in.Files = []skillbundle.ContentFile{in.Files[0], {Path: "scripts/run.sh", Data: []byte("#!/bin/sh\necho hi\n"), Executable: true}}
	m, err := skillbundle.FromContents(in.Files)
	if err != nil {
		t.Fatal(err)
	}
	in.Digest = m.Digest
	out, err := s.SaveMachineSkillImportFor(uid, a.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	var item string
	if err = s.db.QueryRow(`SELECT id FROM library_items WHERE user_id=? AND bundle_id=?`, uid, out.Bundle.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PublishSkillFor(uid, item, true); err != nil {
		t.Fatal(err)
	}
	files, err := s.PublishedHostedFiles("writer", "demo")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range files {
		got[f.Path] = f.Executable
	}
	if !reflect.DeepEqual(got, map[string]bool{"SKILL.md": false, "scripts/run.sh": true}) {
		t.Fatalf("modes = %v", got)
	}
	exec, err := s.PublishedHostedExecutable("writer", "demo")
	if err != nil || !reflect.DeepEqual(exec, []string{"scripts/run.sh"}) {
		t.Fatalf("executable = %v %v", exec, err)
	}
	if exec, err = s.PublishedHostedExecutable("writer", "nothing"); err != nil || len(exec) != 0 {
		t.Fatalf("a skill that is not there has executable files: %v %v", exec, err)
	}
}

// The page names as executable only files it serves, never SKILL.md, and nothing once it is unpublished.
func TestPublishedExecutableNamesOnlyServedFilesOfAPublishedPage(t *testing.T) {
	s, uid, a, _ := observationFixture(t)
	if err := s.ClaimPublishingUsername(uid, "writer"); err != nil {
		t.Fatal(err)
	}
	in := machineImportFixture(t)
	in.Files = []skillbundle.ContentFile{in.Files[0], {Path: "scripts/run.sh", Data: []byte("#!/bin/sh\necho hi\n"), Executable: true}}
	m, err := skillbundle.FromContents(in.Files)
	if err != nil {
		t.Fatal(err)
	}
	in.Digest = m.Digest
	out, err := s.SaveMachineSkillImportFor(uid, a.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	var item string
	if err = s.db.QueryRow(`SELECT id FROM library_items WHERE user_id=? AND bundle_id=?`, uid, out.Bundle.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PublishSkillFor(uid, item, true); err != nil {
		t.Fatal(err)
	}
	// The head holds a script the page does not serve, and SKILL.md marked executable.
	if _, err = s.db.Exec(`INSERT INTO private_skill_revision_files(user_id,bundle_id,revision_id,path,digest,executable)
 SELECT f.user_id,f.bundle_id,f.revision_id,'scripts/unserved.sh',f.digest,1 FROM private_skill_revision_files f
 JOIN library_items i ON i.user_id=f.user_id AND i.bundle_id=f.bundle_id AND i.revision_id=f.revision_id
 WHERE i.id=? AND f.path='scripts/run.sh'`, item); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE private_skill_revision_files SET executable=1 WHERE path='SKILL.md'`); err != nil {
		t.Fatal(err)
	}
	exec, err := s.PublishedHostedExecutable("writer", "demo")
	if err != nil || !reflect.DeepEqual(exec, []string{"scripts/run.sh"}) {
		t.Fatalf("executable = %v %v, want only scripts/run.sh", exec, err)
	}
	if _, err = s.PublishSkillFor(uid, item, false); err != nil {
		t.Fatal(err)
	}
	if exec, err = s.PublishedHostedExecutable("writer", "demo"); err != nil || len(exec) != 0 {
		t.Fatalf("an unpublished page names executable files: %v %v", exec, err)
	}
}
