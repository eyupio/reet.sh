package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type installFx struct {
	srv     *Server
	st      *store.Store
	uid     int64
	agent   store.SyncAgent
	session string
	cookie  string
	env     string
	token   string
}

// installFixture is the Phase 1 session fixture plus a complete recent scan of
// the machine's user-level claude folder, two published hosted skills and a draft.
func installFixture(t *testing.T, existingSync ...bool) *installFx {
	t.Helper()
	srv, st, agent, _, token := privateFixture(t, AuthAccounts, "", existingSync...)
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	caps, err := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	created, _, err := st.ReserveTerminalCreateFor(uid, agent.ID, terminalbroker.ID(), caps.Generation, terminalproto.Create{Title: "Skills", Tool: "claude", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClaimPublishingUsername(uid, "install-author"); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"pdf", "docx", "draft"} {
		if _, err := st.SaveHostedSkill(uid, store.HostedSkill{Slug: slug, Description: "Fixture", Content: "---\nname: " + slug + "\ndescription: Fixture\n---\n\nBody", Published: slug != "draft"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.TouchEnvironmentFor(uid, agent.Host, "claude", "", "/home/u/.claude/skills"); err != nil {
		t.Fatal(err)
	}
	env := store.EnvironmentIDFor(uid, agent.Host, "claude", "")
	if err := st.RecordInventoryFor(uid, env, true, store.MachineInfo{}); err != nil {
		t.Fatal(err)
	}
	return &installFx{srv: srv, st: st, uid: uid, agent: agent, session: created.ID, cookie: cookie, env: env, token: token}
}

// itemNamed is the person's live library item called name.
// post sends one request to the fixture's server as the browser would.
func (f *installFx) post(path, body, cookie, origin string) (int, string) {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (f *installFx) itemNamed(t *testing.T, name string) store.LibraryItem {
	t.Helper()
	items, err := f.st.LibraryFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Name == name {
			return it
		}
	}
	return store.LibraryItem{}
}

// catalogue reads the session's slash-command catalogue as the browser does.
func (f *installFx) catalogue(t *testing.T) SessionSkills {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v2/terminal/sessions/"+f.session+"/skills", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var out SessionSkills
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err, w.Body.String())
	}
	return out
}

// rescanInstall reports one installed skill the way the connector's post-apply
// rescan does for a private install: the skill is in its folder, with no
// skills-CLI lock source to name it.
func (f *installFx) rescanInstall(t *testing.T, name string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"items":        []map[string]string{{"name": name, "host": f.agent.Host, "agent": "claude"}},
		"environments": []map[string]any{{"host": f.agent.Host, "agent": "claude", "project": "", "path": ".claude/skills", "skills": []string{name}}},
	})
	r := httptest.NewRequest("POST", "/api/import", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func sessionSkillByID(skills []SessionSkill, id string) *SessionSkill {
	for i := range skills {
		if skills[i].ID == id {
			return &skills[i]
		}
	}
	return nil
}

func sessionSkillByName(skills []SessionSkill, name string) *SessionSkill {
	for i := range skills {
		if skills[i].Name == name && skills[i].Source == "machine" {
			return &skills[i]
		}
	}
	return nil
}

// The picker lists what the session's agent can use on its machine: skills reet
// knows there, then those New on this machine, each with a way to Keep it. The
// person's written skills that are not on the machine are not listed: every
// Active one is on every machine already, and Archived ones are not offered.
func TestTerminalSessionSkillsListsNewOnThisMachine(t *testing.T) {
	f := installFixture(t, true)
	if err := f.st.SetAgentSkillsProtocolFor(f.uid, f.agent.ID, store.CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	other, _, err := f.st.EnrollSyncAgent(f.uid, "elsewhere", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.st.SetAgentSkillsProtocolFor(f.uid, other.ID, store.CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	report := func(agent string, entries ...store.SkillReportEntry) {
		t.Helper()
		if err := f.st.RecordSkillReportFor(f.uid, agent, store.SkillReport{Version: "v1", Entries: entries}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	digest := strings.Repeat("c", 64)
	report(f.agent.ID,
		store.SkillReportEntry{Folder: "~/.claude/skills", Name: "cq", State: "unknown", Digest: digest},
		store.SkillReportEntry{Folder: "~/.cursor/skills", Name: "cursor-only", State: "unknown", Digest: digest})
	report(other.ID, store.SkillReportEntry{Folder: "~/.claude/skills", Name: "not-here", State: "unknown", Digest: digest})
	f.rescanInstall(t, "pdf")

	got := f.catalogue(t)
	for _, s := range got.Skills {
		if strings.HasPrefix(s.ID, "reet:") {
			t.Fatalf("a written skill is still offered to install: %+v", got.Skills)
		}
	}
	if s := sessionSkillByName(got.Skills, "pdf"); s == nil || !s.Native || s.Invocation != "Use the pdf skill." {
		t.Fatalf("pdf on the machine: %+v (all %+v)", s, got.Skills)
	}
	cq := sessionSkillByID(got.Skills, "new:cq")
	if cq == nil || cq.Source != "new" || cq.Name != "cq" || !cq.Native || !cq.OnMachine || cq.Agent != "claude" || cq.Invocation != "Use the cq skill." {
		t.Fatalf("cq: %+v (all %+v)", cq, got.Skills)
	}
	cursor := sessionSkillByID(got.Skills, "new:cursor-only")
	if cursor == nil || cursor.Native || cursor.Agent != "cursor" || cursor.Invocation != "" {
		t.Fatalf("cursor-only: %+v", cursor)
	}
	if s := sessionSkillByID(got.Skills, "new:not-here"); s != nil {
		t.Fatalf("a skill new on another machine is listed: %+v", s)
	}
	// An Archived skill is coming off every machine and is not offered.
	if err = f.st.SetSkillStatusFor(f.uid, []string{f.itemNamed(t, "pdf").ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	if s := sessionSkillByName(f.catalogue(t).Skills, "pdf"); s != nil {
		t.Fatalf("an Archived skill is offered: %+v", s)
	}
}

// A session in a project lists that project's own skills, as the machine
// observes them, though the library has none of them: they belong to the
// repository, so the picker never makes a library item of them and they need
// no Keep.
func TestTerminalSessionSkillsListsObservedProjectSkills(t *testing.T) {
	f := installFixture(t)
	caps, err := f.st.BeginRemoteConnectionFor(f.uid, f.agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	created, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent.ID, terminalbroker.ID(), caps.Generation, terminalproto.Create{Title: "App", Tool: "claude", Dir: "/work/app/src", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	f.session = created.ID
	scope := func(project, path string) {
		t.Helper()
		if err := f.st.TouchEnvironmentFor(f.uid, f.agent.Host, "claude", project, path); err != nil {
			t.Fatal(err)
		}
		if err := f.st.RecordInventoryFor(f.uid, store.EnvironmentIDFor(f.uid, f.agent.Host, "claude", project), true, store.MachineInfo{}); err != nil {
			t.Fatal(err)
		}
	}
	scope("/work/app", "/work/app/.claude/skills")
	scope("/work/other", "/work/other/.claude/skills")
	before, err := f.st.LibraryFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := f.st.PrepareContentObservationFor(f.uid, f.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	observed := func(name string) contentobs.Skill {
		return contentobs.Skill{Name: name, SchemaVersion: skillbundle.SchemaVersion, Algorithm: skillbundle.Algorithm, ModeSemantics: skillbundle.ModeSemantics, Complete: true, Digest: strings.Repeat("a", 64), Files: 1, Bytes: 12}
	}
	report := contentobs.Report{SchemaVersion: 1, ScanID: grant.ScanID, ObservedAt: time.Now().UnixMilli(), Scopes: []contentobs.Scope{
		{Agent: "claude", Project: "/work/app", Complete: true, Skills: []contentobs.Skill{observed("app-release")}},
		{Agent: "claude", Project: "/work/other", Complete: true, Skills: []contentobs.Skill{observed("other-only")}},
	}}
	if err = f.st.RecordContentObservationFor(f.uid, f.agent.ID, report); err != nil {
		t.Fatal(err)
	}
	got := f.catalogue(t)
	app := sessionSkillByName(got.Skills, "app-release")
	if app == nil || !app.Native || !app.OnMachine || app.Agent != "claude" || app.Invocation != "Use the app-release skill." {
		t.Fatalf("the project's skill: %+v (all %+v)", app, got.Skills)
	}
	if s := sessionSkillByName(got.Skills, "other-only"); s != nil {
		t.Fatalf("another project's skill is listed: %+v", s)
	}
	after, err := f.st.LibraryFor(f.uid)
	if err != nil || len(after) != len(before) {
		t.Fatalf("listing made library items: %d -> %d %v", len(before), len(after), err)
	}
}

// R46: an Archived library skill is not offered, but a repository's own copy
// of that name belongs to the repository and is listed.
func TestTerminalSessionSkillsListsTheProjectCopyOfAnArchivedSkill(t *testing.T) {
	f := installFixture(t)
	caps, err := f.st.BeginRemoteConnectionFor(f.uid, f.agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	created, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent.ID, terminalbroker.ID(), caps.Generation, terminalproto.Create{Title: "App", Tool: "claude", Dir: "/work/app", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	f.session = created.ID
	f.rescanInstall(t, "pdf")
	if err = f.st.SetSkillStatusFor(f.uid, []string{f.itemNamed(t, "pdf").ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err = f.st.TouchEnvironmentFor(f.uid, f.agent.Host, "claude", "/work/app", "/work/app/.claude/skills"); err != nil {
		t.Fatal(err)
	}
	if err = f.st.RecordInventoryFor(f.uid, store.EnvironmentIDFor(f.uid, f.agent.Host, "claude", "/work/app"), true, store.MachineInfo{}); err != nil {
		t.Fatal(err)
	}
	grant, err := f.st.PrepareContentObservationFor(f.uid, f.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	skill := contentobs.Skill{Name: "pdf", SchemaVersion: skillbundle.SchemaVersion, Algorithm: skillbundle.Algorithm, ModeSemantics: skillbundle.ModeSemantics, Complete: true, Digest: strings.Repeat("a", 64), Files: 1, Bytes: 12}
	if err = f.st.RecordContentObservationFor(f.uid, f.agent.ID, contentobs.Report{SchemaVersion: 1, ScanID: grant.ScanID, ObservedAt: time.Now().UnixMilli(), Scopes: []contentobs.Scope{{Agent: "claude", Project: "/work/app", Complete: true, Skills: []contentobs.Skill{skill}}}}); err != nil {
		t.Fatal(err)
	}
	got := f.catalogue(t)
	pdf := sessionSkillByName(got.Skills, "pdf")
	if pdf == nil || !strings.HasPrefix(pdf.ID, "project:") || !pdf.Native || pdf.Invocation != "Use the pdf skill." {
		t.Fatalf("the repository's pdf: %+v (all %+v)", pdf, got.Skills)
	}
}
