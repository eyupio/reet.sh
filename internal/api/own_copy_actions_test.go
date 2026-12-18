package api

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

func (e reconcileEnv) pollOwnCopyActions(t *testing.T, actions bool) skillPollReply {
	t.Helper()
	headers := []string{"X-Reet-Remove-Copies", "1"}
	if actions {
		headers = append(headers, "X-Reet-Own-Copy-Actions", "1")
	}
	code, raw := e.call(t, "/api/v2/sync/poll", `{"skillsVersion":""}`, true, headers...)
	if code != 200 {
		t.Fatalf("poll: %d %s", code, raw)
	}
	var reply skillPollReply
	if err := json.Unmarshal([]byte(raw), &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func (e reconcileEnv) reportOwnCopy(t *testing.T, folder, name, digest string) {
	t.Helper()
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	e.reportSkills(t, store.SkillReport{Version: d.Version, Entries: []store.SkillReportEntry{{
		Folder: folder, Name: name, State: "failed", Digest: digest,
		Detail: "Codex has its own copy", Reason: "differs",
	}}})
}

// Compare asks a capable machine for the copy's files once, stores the upload,
// and shows a text diff, a binary marker and never HTML. Over 2 MB is refused.
func TestOwnCopyCompareIsBoundedAndDiffsFiles(t *testing.T) {
	e := newReconcileEnv(t)
	e.writtenSkill(t, "alpha")
	e.poll(t, "", true)
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var revision string
	for _, a := range d.Active {
		if a.Name == "alpha" {
			revision = a.Revision
		}
	}
	copyDigest := strings.Repeat("c", 64)
	e.reportOwnCopy(t, "~/.codex/skills", "alpha", copyDigest)
	body := `{"agentId":"` + e.agent.ID + `","folder":"~/.codex/skills","name":"alpha"}`
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/compare-copy", body); code != 202 {
		t.Fatalf("compare-copy: %d %s", code, raw)
	}
	// A connector without the new capability does not consume the read request.
	if reply := e.pollOwnCopyActions(t, false); len(reply.ReadCopies) != 0 {
		t.Fatalf("an older connector was handed a read: %+v", reply)
	}
	reply := e.pollOwnCopyActions(t, true)
	if len(reply.ReadCopies) != 1 || reply.ReadCopies[0].Folder != "~/.codex/skills" || reply.ReadCopies[0].Name != "alpha" {
		t.Fatalf("poll did not carry the read: %+v", reply.ReadCopies)
	}
	if again := e.pollOwnCopyActions(t, true); len(again.ReadCopies) != 0 {
		t.Fatalf("read handed over twice: %+v", again.ReadCopies)
	}
	files := []skillbundle.ContentFile{
		{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: Changed\n---\nChanged body\n")},
		{Path: "notes.txt", Data: []byte("a note\n")},
		{Path: "blob.bin", Data: []byte{0, 1, 255}},
	}
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	upload, _ := json.Marshal(store.OwnCopyReadResult{Folder: "~/.codex/skills", Name: "alpha", Digest: m.Digest, Files: files})
	if code, raw := e.call(t, "/api/v2/sync/skills/own-copy-files", string(upload), true); code != 200 {
		t.Fatalf("upload: %d %s", code, raw)
	}
	q := url.Values{"agentId": {e.agent.ID}, "folder": {"~/.codex/skills"}, "name": {"alpha"}}
	code, raw := e.owner(t, "GET", "/api/v2/sync/skills/compare-copy?"+q.Encode(), "")
	if code != 200 {
		t.Fatalf("comparison: %d %s", code, raw)
	}
	var cmp ownCopyComparisonResponse
	if err := json.Unmarshal([]byte(raw), &cmp); err != nil {
		t.Fatal(err)
	}
	if cmp.State != "compared" || cmp.CopyDigest != m.Digest || cmp.LibraryRevision != revision || len(cmp.Changes) != 3 {
		t.Fatalf("comparison: %+v", cmp)
	}
	byPath := map[string]ownCopyChange{}
	for _, c := range cmp.Changes {
		byPath[c.Path] = c
	}
	if c := byPath["SKILL.md"]; c.Kind != "modified" || c.Binary || !strings.Contains(c.Diff, "-Body.") || !strings.Contains(c.Diff, "+Changed body") {
		t.Fatalf("text diff: %+v", c)
	}
	if c := byPath["notes.txt"]; c.Kind != "added" || c.Binary || !strings.Contains(c.Diff, "+a note") {
		t.Fatalf("added file: %+v", c)
	}
	if c := byPath["blob.bin"]; c.Kind != "added" || !c.Binary || c.Diff != "binary file differs" {
		t.Fatalf("binary file: %+v", c)
	}

	// A copy over 2 MB is refused with a plain message.
	big := []skillbundle.ContentFile{
		{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: d\n---\n")},
		{Path: "big.bin", Data: make([]byte, 2<<20)},
	}
	bigBody, _ := json.Marshal(store.OwnCopyReadResult{Folder: "~/.codex/skills", Name: "alpha", Files: big})
	if code, raw := e.call(t, "/api/v2/sync/skills/own-copy-files", string(bigBody), true); code != 400 || !strings.Contains(raw, "2 MB") {
		t.Fatalf("over 2 MB upload: %d %s", code, raw)
	}
	// Remove anyway is queued separately and only sent to a capable connector.
	forceBody := `{"agentId":"` + e.agent.ID + `","folder":"~/.codex/skills","name":"alpha","force":true}`
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/remove-copy", forceBody); code != 202 {
		t.Fatalf("remove anyway: %d %s", code, raw)
	}
	if old := e.pollOwnCopyActions(t, false); len(old.ForceRemoveCopies) != 0 || len(old.RemoveCopies) != 0 {
		t.Fatalf("force removal leaked to an older connector: %+v", old)
	}
	if capable := e.pollOwnCopyActions(t, true); len(capable.ForceRemoveCopies) != 1 || !capable.ForceRemoveCopies[0].Force {
		t.Fatalf("force removal not sent: %+v", capable.ForceRemoveCopies)
	}
}

// Using the compared copy as the library's skill needs its digest and makes
// the library's next desired revision match the copy.
func TestUseOwnCopyAsLibraryMakesTheLibraryMatch(t *testing.T) {
	e := newReconcileEnv(t)
	e.writtenSkill(t, "alpha")
	e.poll(t, "", true)
	e.reportOwnCopy(t, "~/.codex/skills", "alpha", strings.Repeat("d", 64))
	body := `{"agentId":"` + e.agent.ID + `","folder":"~/.codex/skills","name":"alpha"}`
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/compare-copy", body); code != 202 {
		t.Fatalf("compare-copy: %d %s", code, raw)
	}
	e.pollOwnCopyActions(t, true)
	files := []skillbundle.ContentFile{
		{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: Mine\n---\nMine\n")},
		{Path: "extra.txt", Data: []byte("extra\n")},
	}
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	upload, _ := json.Marshal(store.OwnCopyReadResult{Folder: "~/.codex/skills", Name: "alpha", Digest: m.Digest, Files: files})
	if code, raw := e.call(t, "/api/v2/sync/skills/own-copy-files", string(upload), true); code != 200 {
		t.Fatalf("upload: %d %s", code, raw)
	}
	q := url.Values{"agentId": {e.agent.ID}, "folder": {"~/.codex/skills"}, "name": {"alpha"}}
	code, raw := e.owner(t, "GET", "/api/v2/sync/skills/compare-copy?"+q.Encode(), "")
	if code != 200 {
		t.Fatalf("compare: %d %s", code, raw)
	}
	var cmp ownCopyComparisonResponse
	if err := json.Unmarshal([]byte(raw), &cmp); err != nil {
		t.Fatal(err)
	}
	use := `{"agentId":"` + e.agent.ID + `","folder":"~/.codex/skills","name":"alpha","digest":"` + cmp.CopyDigest + `","revision":"` + cmp.LibraryRevision + `"}`
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/use-copy", use); code != 200 || !strings.Contains(raw, `"updated":true`) {
		t.Fatalf("use-copy: %d %s", code, raw)
	}
	// A stale digest is refused and changes nothing.
	stale := strings.Replace(use, cmp.CopyDigest, strings.Repeat("e", 64), 1)
	if code, _ := e.owner(t, "POST", "/api/v2/sync/skills/use-copy", stale); code != 409 {
		t.Fatalf("stale digest accepted: %d", code)
	}
	d, err := e.st.DesiredSkillsFor(e.uid, time.Now().Add(store.SkillGrace))
	if err != nil || len(d.Active) != 1 || d.Active[0].Digest != m.Digest {
		t.Fatalf("library does not match copy: %+v %v", d, err)
	}
}

// Dismissing a failed own-folder copy hides it from the Sync page until the
// reported copy digest changes.
func TestOwnCopyDismissAndUndoThroughTheAPI(t *testing.T) {
	e := newReconcileEnv(t)
	e.writtenSkill(t, "alpha")
	e.poll(t, "", true)
	d1, d2 := strings.Repeat("1", 64), strings.Repeat("2", 64)
	e.reportOwnCopy(t, "~/.codex/skills", "alpha", d1)
	state, _ := e.syncSkills(t)
	if len(state.Machines) != 1 || len(state.Machines[0].Failed) != 1 || state.Machines[0].Failed[0].Digest != d1 || state.Machines[0].Failed[0].Reason != "differs" {
		t.Fatalf("before dismiss: %+v", state.Machines)
	}
	dismiss := `{"agentId":"` + e.agent.ID + `","folder":"~/.codex/skills","name":"alpha","digest":"` + d1 + `"}`
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/dismiss-copy", dismiss); code != 200 {
		t.Fatalf("dismiss: %d %s", code, raw)
	}
	state, _ = e.syncSkills(t)
	if m := state.Machines[0]; m.State != "ok" || len(m.Failed) != 0 || len(m.Dismissed) != 1 || m.Dismissed[0].Digest != d1 {
		t.Fatalf("after dismiss: %+v", m)
	}
	e.reportOwnCopy(t, "~/.codex/skills", "alpha", d2)
	state, _ = e.syncSkills(t)
	if m := state.Machines[0]; m.State != "failed" || len(m.Failed) != 1 || m.Failed[0].Digest != d2 || len(m.Dismissed) != 0 {
		t.Fatalf("a changed copy stayed dismissed: %+v", m)
	}
	if code, raw := e.owner(t, "POST", "/api/v2/sync/skills/undo-dismiss-copy", `{"agentId":"`+e.agent.ID+`","folder":"~/.codex/skills","name":"alpha"}`); code != 200 {
		t.Fatalf("undo: %d %s", code, raw)
	}
}
