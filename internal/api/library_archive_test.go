package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

// archiveCall sends a request whose body is raw bytes. A POST is sent as the
// web app sends an archive: gzip, with the import marker. Later headers win.
func archiveCall(t *testing.T, srv *httptest.Server, method, path string, body []byte, hdr ...string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/gzip")
		req.Header.Set("X-Reet-Import", "1")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// getBytes reads a route's raw body and fails the test on anything but 200.
func getBytes(t *testing.T, srv *httptest.Server, path string, hdr ...string) []byte {
	t.Helper()
	code, b := archiveCall(t, srv, http.MethodGet, path, nil, hdr...)
	if code != 200 {
		t.Fatalf("GET %s: %d %s", path, code, b)
	}
	return b
}

func postBytes(t *testing.T, srv *httptest.Server, path string, body []byte, hdr ...string) (int, string) {
	t.Helper()
	code, b := archiveCall(t, srv, http.MethodPost, path, body, hdr...)
	return code, string(b)
}

type archiveEntry struct {
	name string
	mode int64
	data []byte
	kind byte // tar.TypeReg when zero
	size int64
}

// tarGz builds an archive from entries exactly as given, unsafe ones included.
func tarGz(t *testing.T, entries ...archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		kind, mode := e.kind, e.mode
		if kind == 0 {
			kind = tar.TypeReg
		}
		if mode == 0 {
			mode = 0o644
		}
		h := &tar.Header{Name: e.name, Mode: mode, Typeflag: kind, Size: int64(len(e.data)), ModTime: time.Unix(1700000000, 0)}
		if kind != tar.TypeReg {
			h.Size = 0
			h.Linkname = "SKILL.md"
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if kind == tar.TypeReg {
			if _, err := tw.Write(e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// readArchive lists an archive's entries by name.
func readArchive(t *testing.T, archive []byte) map[string]*tar.Header {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	out := map[string]*tar.Header{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out[h.Name] = h
	}
}

func skillMD(name string) []byte {
	return []byte("---\nname: " + name + "\ndescription: About " + name + "\n---\nDo " + name + ".\n")
}

const emptyBackup = `{"version":2,"skills":[]}`

// savedSkill saves a skill with no link straight into uid's library and returns its item.
func savedSkill(t *testing.T, st *store.Store, uid int64, name, kind string, files ...skillbundle.ContentFile) string {
	t.Helper()
	base := ""
	files = append([]skillbundle.ContentFile{{Path: "SKILL.md", Data: skillMD(name)}}, files...)
	res, err := st.SaveLibraryContentFor(uid, "", store.PrivateSkillWrite{RequestID: "fixture_" + strings.Repeat(name, 3) + "_000000", ExpectedBase: &base, Name: name, Origin: store.PrivateSkillOrigin{Kind: kind}, Files: files})
	if err != nil {
		t.Fatalf("save %s: %v", name, err)
	}
	return libraryItemNamed(t, st, uid, name, res.Revision.ID).ID
}

// libraryItemNamed is uid's live library skill of that name; with a revision
// given, the one at that revision.
func libraryItemNamed(t *testing.T, st *store.Store, uid int64, name, revision string) store.LibraryItem {
	t.Helper()
	items, err := st.LibraryFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Name == name && (revision == "" || it.RevisionID == revision) {
			return it
		}
	}
	t.Fatalf("no library skill %s: %+v", name, items)
	return store.LibraryItem{}
}

func libraryNames(t *testing.T, st *store.Store, uid int64) map[string]string {
	t.Helper()
	items, err := st.LibraryFor(uid)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, it := range items {
		out[it.Name] = it.RevisionID
	}
	return out
}

type importReply struct {
	Restored  int      `json:"restored"`
	WithFiles int      `json:"withFiles"`
	Skipped   []string `json:"skipped"`
	Refused   []struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
	} `json:"refused"`
}

func decodeImport(t *testing.T, code int, body string) importReply {
	t.Helper()
	var r importReply
	if code != 200 || json.Unmarshal([]byte(body), &r) != nil {
		t.Fatalf("import: %d %s", code, body)
	}
	return r
}

// A skill added by link travels with its files: the other reet holds them at
// once, without fetching from the link and without waiting on the copy worker.
func TestALibraryArchiveCarriesFilesToAnotherAccount(t *testing.T) {
	a, b := newCopyEnv(t), newCopyEnv(t)
	do(t, a.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	a.settle()
	archive := getBytes(t, a.srv, "/api/v2/skills/export")
	b.fetch.set("", errors.New("offline")) // the other side must not need the link
	code, body := postBytes(t, b.srv, "/api/v2/skills/import", archive)
	// Read before the copy worker settles: a skill whose files came in the archive does not wait for it.
	d, _ := b.st.DesiredSkillsFor(b.uid, time.Now())
	if code != 200 || !strings.Contains(body, `"withFiles":1`) || len(d.Active) != 1 || d.Active[0].Revision == "" {
		t.Fatalf("%d %s desired=%+v", code, body, d)
	}
	b.settle()
	if calls := b.fetch.callCount(); calls != 0 {
		t.Fatalf("the import fetched from the link %d times", calls)
	}
	if r := decodeImport(t, code, body); r.Restored != 1 || len(r.Skipped) != 0 {
		t.Fatalf("reply: %+v", r)
	}
}

// A skill kept from a machine has no link. It arrives with its executable
// file's mode, its origin, and Archived when it was Archived.
func TestALibraryArchiveKeepsAKeptSkillsModeOriginAndArchivedStatus(t *testing.T) {
	a, b := newReconcileEnv(t), newReconcileEnv(t)
	item := savedSkill(t, a.st, a.uid, "deploy-tool", "capture", skillbundle.ContentFile{Path: "scripts/run.sh", Data: []byte("#!/bin/sh\necho hi\n"), Executable: true})
	if _, err := a.db(t).Exec(`UPDATE library_items SET origin='machine',origin_ref='machine:elitebook:/home/u/.claude/skills/deploy-tool' WHERE id=?`, item); err != nil {
		t.Fatal(err)
	}
	if err := a.st.SetSkillStatusFor(a.uid, []string{item}, store.SkillArchived, time.Now().Add(-store.SkillGrace)); err != nil {
		t.Fatal(err)
	}
	archive := getBytes(t, a.srv, "/api/v2/skills/export", "X-Reet-Token", "fixture-owner")
	entries := readArchive(t, archive)
	if h := entries["skills/deploy-tool/scripts/run.sh"]; h == nil || h.Mode != 0o755 {
		t.Fatalf("run.sh in the archive: %+v", h)
	}
	if h := entries["skills/deploy-tool/SKILL.md"]; h == nil || h.Mode != 0o644 {
		t.Fatalf("SKILL.md in the archive: %+v", h)
	}
	if entries["backup.json"] == nil || entries["skills/deploy-tool.reet.json"] == nil {
		t.Fatalf("entries: %v", entries)
	}
	code, body := postBytes(t, b.srv, "/api/v2/skills/import", archive, "X-Reet-Token", "fixture-owner")
	r := decodeImport(t, code, body)
	if r.Restored != 1 || r.WithFiles != 1 || len(r.Skipped) != 0 || len(r.Refused) != 0 {
		t.Fatalf("reply: %+v", r)
	}
	got := libraryItemNamed(t, b.st, b.uid, "deploy-tool", "")
	if got.Status != store.SkillArchived || got.RevisionID == "" {
		t.Fatalf("imported: %+v", got)
	}
	origin, ref, err := b.st.SkillOriginFor(b.uid, got.ID)
	if err != nil || origin != "machine" || ref != "machine:elitebook:/home/u/.claude/skills/deploy-tool" {
		t.Fatalf("origin %q %q %v", origin, ref, err)
	}
	rev, err := b.st.PrivateSkillRevisionFor(b.uid, got.BundleID, got.RevisionID)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]bool{}
	for _, f := range rev.Files {
		modes[f.Path] = f.Executable
	}
	if len(modes) != 2 || !modes["scripts/run.sh"] || modes["SKILL.md"] {
		t.Fatalf("files: %v", modes)
	}
}

// One account's archive imported into another account on the same reet: a
// name the second already has is left out and its own skill is untouched,
// the rest is imported, and the first account's library does not change.
func TestALibraryArchiveIntoAnotherAccountLeavesOutANameItHas(t *testing.T) {
	e := newReconcileEnv(t)
	savedSkill(t, e.st, e.uid, "alpha", "user")
	savedSkill(t, e.st, e.uid, "beta", "user")
	hash, _ := auth.HashPassword("long-enough-password")
	member, err := e.st.CreateUser("member@example.com", "Member", "member", hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.st.CreateAPIToken(member.ID, "member", auth.HashToken("member-token")); err != nil {
		t.Fatal(err)
	}
	theirs := savedSkill(t, e.st, member.ID, "beta", "user", skillbundle.ContentFile{Path: "notes.md", Data: []byte("mine\n")})
	before := libraryItemNamed(t, e.st, member.ID, "beta", "")
	owner := libraryNames(t, e.st, e.uid)

	archive := getBytes(t, e.srv, "/api/v2/skills/export", "X-Reet-Token", "fixture-owner")
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive, "X-Reet-Token", "member-token")
	r := decodeImport(t, code, body)
	if r.Restored != 1 || r.WithFiles != 1 || len(r.Skipped) != 1 || r.Skipped[0] != "beta" {
		t.Fatalf("reply: %+v", r)
	}
	got := libraryNames(t, e.st, member.ID)
	if len(got) != 2 || got["alpha"] == "" {
		t.Fatalf("member's library: %v", got)
	}
	if after := libraryItemNamed(t, e.st, member.ID, "beta", ""); after.ID != theirs || after.RevisionID != before.RevisionID {
		t.Fatalf("the member's own beta changed: %+v -> %+v", before, after)
	}
	if now := libraryNames(t, e.st, e.uid); len(now) != len(owner) || now["alpha"] != owner["alpha"] || now["beta"] != owner["beta"] {
		t.Fatalf("the owner's library changed: %v -> %v", owner, now)
	}
}

// Every file of an imported skill goes through the save's own check. A skill
// with a file reet will not hold is left out whole and says why; the others
// are imported.
func TestALibraryArchiveSkillWithARefusedFileIsLeftOut(t *testing.T) {
	e := newCopyEnv(t)
	archive := tarGz(t,
		archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
		archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
		archiveEntry{name: "skills/leaky/SKILL.md", data: skillMD("leaky")},
		archiveEntry{name: "skills/leaky/.env", data: []byte("TOKEN=x\n")},
	)
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	r := decodeImport(t, code, body)
	if r.Restored != 1 || r.WithFiles != 1 || len(r.Refused) != 1 || r.Refused[0].Name != "leaky" || !strings.Contains(r.Refused[0].Reason, ".env") {
		t.Fatalf("reply: %+v", r)
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 1 || got["good"] == "" {
		t.Fatalf("library: %v", got)
	}
}

// An archive is untrusted. A path that climbs out of its folder, or starts at
// the root, refuses the whole archive with a plain sentence, and nothing lands.
func TestALibraryArchiveWithAPathOutsideItsFolderIsRefused(t *testing.T) {
	for _, name := range []string{"skills/good/../../../etc/passwd", "/etc/passwd", "skills/good/../evil/SKILL.md"} {
		e := newCopyEnv(t)
		archive := tarGz(t,
			archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
			archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
			archiveEntry{name: name, data: []byte("x")},
		)
		code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
		if code != 400 || !strings.Contains(body, "outside") {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
			t.Fatalf("%s: something landed: %v", name, got)
		}
	}
}

// A link or another kind of entry that is not a plain file is ignored; the
// skill is imported from its plain files.
func TestALibraryArchiveIgnoresEntriesThatAreNotFiles(t *testing.T) {
	e := newCopyEnv(t)
	archive := tarGz(t,
		archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
		archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
		archiveEntry{name: "skills/good/link", kind: tar.TypeSymlink},
		archiveEntry{name: "skills/good/hard", kind: tar.TypeLink},
	)
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	r := decodeImport(t, code, body)
	if r.WithFiles != 1 {
		t.Fatalf("reply: %+v", r)
	}
	it := libraryItemNamed(t, e.st, e.uid, "good", "")
	rev, err := e.st.PrivateSkillRevisionFor(e.uid, it.BundleID, it.RevisionID)
	if err != nil || len(rev.Files) != 1 {
		t.Fatalf("files: %+v %v", rev.Files, err)
	}
}

// An entry larger than a skill's file may be is refused before it is read.
func TestALibraryArchiveWithAnOversizedEntryIsRefused(t *testing.T) {
	e := newCopyEnv(t)
	archive := tarGz(t,
		archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
		archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
		archiveEntry{name: "skills/good/big.bin", data: make([]byte, skillbundle.MaxBytes+1)},
	)
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	if code != 400 || !strings.Contains(body, "skills/good/big.bin") || !strings.Contains(body, "8 MiB") {
		t.Fatalf("%d %s", code, body)
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
		t.Fatalf("something landed: %v", got)
	}
}

// The unpacked size and the number of entries are bounded too.
func TestALibraryArchiveOverItsUnpackedLimitsIsRefused(t *testing.T) {
	e := newCopyEnv(t)
	entries := []archiveEntry{{name: "backup.json", data: []byte(emptyBackup)}}
	for _, n := range []string{"a", "b", "c", "d"} {
		entries = append(entries, archiveEntry{name: "skills/" + n + "/SKILL.md", data: skillMD(n)})
	}
	archive := tarGz(t, entries...)
	old := libraryArchiveMaxEntries
	libraryArchiveMaxEntries = 3
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	libraryArchiveMaxEntries = old
	if code != 400 || !strings.Contains(body, "more than 3") {
		t.Fatalf("entries: %d %s", code, body)
	}
	oldBytes := libraryArchiveMaxUnpacked
	libraryArchiveMaxUnpacked = 100
	code, body = postBytes(t, e.srv, "/api/v2/skills/import", archive)
	libraryArchiveMaxUnpacked = oldBytes
	if code != 400 || !strings.Contains(body, "unpacks to more than") {
		t.Fatalf("size: %d %s", code, body)
	}
	oldBody := libraryArchiveMaxBody
	libraryArchiveMaxBody = 100
	code, body = postBytes(t, e.srv, "/api/v2/skills/import", archive)
	libraryArchiveMaxBody = oldBody
	if code != 413 || !strings.Contains(body, "larger than") {
		t.Fatalf("body: %d %s", code, body)
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
		t.Fatalf("something landed: %v", got)
	}
}

// An archive cut short, or not an archive at all, is a 400 with a plain
// sentence, and nothing lands.
func TestATruncatedLibraryArchiveIsRefused(t *testing.T) {
	e := newCopyEnv(t)
	archive := tarGz(t,
		archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
		archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
		archiveEntry{name: "skills/good/notes.md", data: bytes.Repeat([]byte("words "), 4000)},
	)
	for name, body := range map[string][]byte{
		"cut short":  archive[:len(archive)/2],
		"not gzip":   []byte(`{"skills":[]}`),
		"no backup":  tarGz(t, archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")}),
		"bad backup": tarGz(t, archiveEntry{name: "backup.json", data: []byte("{")}),
	} {
		code, text := postBytes(t, e.srv, "/api/v2/skills/import", body)
		var reply struct {
			Error string `json:"error"`
		}
		if code != 400 || json.Unmarshal([]byte(text), &reply) != nil || !strings.HasSuffix(reply.Error, ".") || strings.Contains(reply.Error, "gzip:") || strings.Contains(reply.Error, "tar:") {
			t.Fatalf("%s: %d %s", name, code, text)
		}
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
		t.Fatalf("something landed: %v", got)
	}
}

// The import is a write like a restore: a viewer may not, another website may
// not, and a form that cannot add the import marker may not.
func TestALibraryArchiveIsGuardedAsARestoreIs(t *testing.T) {
	e := newReconcileEnv(t)
	hash, _ := auth.HashPassword("long-enough-password")
	viewer, err := e.st.CreateUser("viewer@example.com", "Viewer", "viewer", hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.st.CreateAPIToken(viewer.ID, "viewer", auth.HashToken("viewer-token")); err != nil {
		t.Fatal(err)
	}
	archive := tarGz(t, archiveEntry{name: "backup.json", data: []byte(emptyBackup)}, archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")})
	if code, body := archiveCall(t, e.srv, "GET", "/api/v2/skills/export", nil, "X-Reet-Token", "viewer-token"); code != 403 {
		t.Fatalf("viewer export: %d %s", code, body)
	}
	if code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive, "X-Reet-Token", "viewer-token"); code != 403 {
		t.Fatalf("viewer import: %d %s", code, body)
	}
	if code, body := archiveCall(t, e.srv, "GET", "/api/v2/skills/export", nil); code != 401 {
		t.Fatalf("export without signing in: %d %s", code, body)
	}
	if code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive); code != 401 {
		t.Fatalf("import without signing in: %d %s", code, body)
	}
	for name, hdr := range map[string][]string{
		"no marker":  {"X-Reet-Import", ""},
		"a form":     {"Content-Type", "multipart/form-data; boundary=x"},
		"cross-site": {"Sec-Fetch-Site", "cross-site"},
	} {
		code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive, append([]string{"X-Reet-Token", "fixture-owner"}, hdr...)...)
		if code != 415 && code != 403 {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
		t.Fatalf("something landed: %v", got)
	}
	if code, body := archiveCall(t, e.srv, "GET", "/api/v2/skills/export", nil, "X-Reet-Token", "fixture-owner"); code != 200 {
		t.Fatalf("owner export: %d %s", code, body)
	}
}

// rewriteArchive unpacks an archive, lets change pick each file's new data
// (nil leaves it out) and packs it again in the same order.
func rewriteArchive(t *testing.T, archive []byte, change func(name string, data []byte) []byte) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var out []archiveEntry
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if data = change(h.Name, data); data != nil {
			out = append(out, archiveEntry{name: h.Name, mode: h.Mode, data: data})
		}
	}
	return tarGz(t, out...)
}

// A skill the library already holds with its files is left exactly as it is:
// the archive's files, status and notes for it are not taken, and it is named
// as left out.
func TestALibraryArchiveLeavesASkillTheLibraryHoldsAsItIs(t *testing.T) {
	e := newCopyEnv(t)
	do(t, e.srv, "POST", "/api/skills", `{"input":"`+findSkills+`"}`)
	e.settle()
	before := libraryItemNamed(t, e.st, e.uid, "find-skills", "")
	if before.RevisionID == "" {
		t.Fatalf("no files to begin with: %+v", before)
	}
	shelf := ""
	for _, a := range before.Aliases {
		if a.Kind == "shelf" {
			shelf = a.Reference
		}
	}
	archive := rewriteArchive(t, getBytes(t, e.srv, "/api/v2/skills/export"), func(name string, data []byte) []byte {
		if name == "skills/find-skills/SKILL.md" {
			return append(data, []byte("Something else entirely.\n")...)
		}
		return data
	})
	if err := e.st.SetSkillStatusFor(e.uid, []string{before.ID}, store.SkillArchived, time.Now().Add(-store.SkillGrace)); err != nil {
		t.Fatal(err)
	}
	held := libraryItemNamed(t, e.st, e.uid, "find-skills", "")
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	r := decodeImport(t, code, body)
	if r.Restored != 0 || r.WithFiles != 0 || len(r.Skipped) != 1 || r.Skipped[0] != shelf || len(r.Refused) != 0 {
		t.Fatalf("reply: %+v (shelf %s)", r, shelf)
	}
	after := libraryItemNamed(t, e.st, e.uid, "find-skills", "")
	if after.ID != held.ID || after.RevisionID != held.RevisionID || after.Digest != held.Digest || after.Status != store.SkillArchived || after.Version != held.Version {
		t.Fatalf("the skill changed: %+v -> %+v", held, after)
	}
	rev, err := e.st.PrivateSkillRevisionFor(e.uid, after.BundleID, after.RevisionID)
	if err != nil || len(rev.Files) != 1 || strings.Contains(string(rev.Files[0].Data), "Something else") {
		t.Fatalf("files: %+v %v", rev.Files, err)
	}
}

// A skill folder is the skill its backup row names only when its name is the
// row's: a folder of another name is refused, and so is every folder when two
// claim one row. Neither brings the row back.
func TestALibraryArchiveFolderMustMatchItsRow(t *testing.T) {
	backup := []byte(`{"version":2,"skills":[{"id":"local/alpha","status":"active"}]}`)
	meta := []byte(`{"status":"active","skill":"local/alpha"}`)
	for name, folders := range map[string][]string{
		"another name": {"beta"},
		"two folders":  {"alpha", "ALPHA"},
	} {
		e := newCopyEnv(t)
		entries := []archiveEntry{{name: "backup.json", data: backup}}
		for _, f := range folders {
			entries = append(entries,
				archiveEntry{name: "skills/" + f + "/SKILL.md", data: skillMD(f)},
				archiveEntry{name: "skills/" + f + ".reet.json", data: meta})
		}
		code, body := postBytes(t, e.srv, "/api/v2/skills/import", tarGz(t, entries...))
		r := decodeImport(t, code, body)
		if r.Restored != 0 || r.WithFiles != 0 || len(r.Refused) != len(folders) {
			t.Fatalf("%s: reply: %+v", name, r)
		}
		for i, f := range folders {
			if r.Refused[i].Name != f || r.Refused[i].Reason == "" {
				t.Fatalf("%s: refused: %+v", name, r.Refused)
			}
		}
		if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
			t.Fatalf("%s: something landed: %v", name, got)
		}
	}
}

// Everything an import has to read counts against its limits: an entry it
// passes over counts as one it keeps, and so does anything after the end.
func TestALibraryArchiveCountsWhatItPassesOver(t *testing.T) {
	e := newCopyEnv(t)
	for _, name := range []string{"notes/big.bin", "skills/big.bin"} {
		archive := tarGz(t,
			archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
			archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
			archiveEntry{name: name, data: make([]byte, 400)},
		)
		old := libraryArchiveMaxUnpacked
		libraryArchiveMaxUnpacked = 300
		code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
		libraryArchiveMaxUnpacked = old
		if code != 400 || !strings.Contains(body, "unpacks to more than 300 bytes") {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	// A second gzip stream after the archive is read on as more of it.
	var tail bytes.Buffer
	gz := gzip.NewWriter(&tail)
	if _, err := gz.Write(make([]byte, 64<<10)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := append(tarGz(t,
		archiveEntry{name: "backup.json", data: []byte(emptyBackup)},
		archiveEntry{name: "skills/good/SKILL.md", data: skillMD("good")},
	), tail.Bytes()...)
	old := libraryArchiveMaxTrailing
	libraryArchiveMaxTrailing = 1 << 10
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive)
	libraryArchiveMaxTrailing = old
	var reply struct {
		Error string `json:"error"`
	}
	if code != 400 || json.Unmarshal([]byte(body), &reply) != nil || !strings.HasSuffix(reply.Error, ".") {
		t.Fatalf("trailing: %d %s", code, body)
	}
	if got := libraryNames(t, e.st, e.uid); len(got) != 0 {
		t.Fatalf("something landed: %v", got)
	}
}

// The archive is sent as it is built, without a length. A failure part-way
// never ends in a file that looks whole: before anything is sent it is a
// plain error, after that the download breaks off.
func TestALibraryArchiveIsStreamedAndBreaksOffOnAFailure(t *testing.T) {
	e := newReconcileEnv(t)
	big := make([]byte, 2<<20)
	_, _ = rand.Read(big)
	savedSkill(t, e.st, e.uid, "aaa-big", "user", skillbundle.ContentFile{Path: "big.bin", Data: big})
	broken := savedSkill(t, e.st, e.uid, "zzz-broken", "user")
	get := func() (*http.Response, []byte, error) {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/v2/skills/export", nil)
		req.Header.Set("X-Reet-Token", "fixture-owner")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return resp, b, err
	}
	resp, b, err := get()
	if err != nil || resp.StatusCode != 200 || resp.ContentLength != -1 || len(readArchive(t, b)) != 6 {
		t.Fatalf("export: %d length=%d err=%v", resp.StatusCode, resp.ContentLength, err)
	}
	if _, err := e.db(t).Exec(`UPDATE library_items SET revision_id='rev_gone' WHERE id=?`, broken); err != nil {
		t.Fatal(err)
	}
	resp, _, err = get()
	if resp.StatusCode == 200 && err == nil {
		t.Fatal("a failed export ended as a whole download")
	}
	if resp.StatusCode != 200 {
		t.Fatalf("the failure came before anything was sent (%d): the test needs it after", resp.StatusCode)
	}
}

// A skill may hold a file of any name reet accepts, the archive's own note
// name included: it travels as one of the skill's files, beside other skills.
func TestALibraryArchiveCarriesASkillsOwnFileOfTheNotesName(t *testing.T) {
	e := newReconcileEnv(t)
	own := []byte("{\"mine\":true}\n")
	savedSkill(t, e.st, e.uid, "alpha", "user", skillbundle.ContentFile{Path: ".reet.json", Data: own})
	savedSkill(t, e.st, e.uid, "beta", "user")
	hash, _ := auth.HashPassword("long-enough-password")
	member, err := e.st.CreateUser("member@example.com", "Member", "member", hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.st.CreateAPIToken(member.ID, "member", auth.HashToken("member-token")); err != nil {
		t.Fatal(err)
	}
	archive := getBytes(t, e.srv, "/api/v2/skills/export", "X-Reet-Token", "fixture-owner")
	code, body := postBytes(t, e.srv, "/api/v2/skills/import", archive, "X-Reet-Token", "member-token")
	r := decodeImport(t, code, body)
	if r.Restored != 2 || r.WithFiles != 2 || len(r.Skipped) != 0 || len(r.Refused) != 0 {
		t.Fatalf("reply: %+v", r)
	}
	got := libraryItemNamed(t, e.st, member.ID, "alpha", "")
	rev, err := e.st.PrivateSkillRevisionFor(member.ID, got.BundleID, got.RevisionID)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range rev.Files {
		files[f.Path] = string(f.Data)
	}
	if len(files) != 2 || files[".reet.json"] != string(own) {
		t.Fatalf("files: %v", files)
	}
}
