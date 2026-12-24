package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func tsSkill(id, name, slug string, envs ...store.Environment) store.Skill {
	return store.Skill{ID: id, Name: name, Slug: slug, Description: name + " desc", Environments: envs}
}

func tsEnv(host, agent string, seen int64) store.Environment {
	return store.Environment{Host: host, Agent: agent, LastSeen: seen}
}

func TestSkillInvocationIsASingleSafeLine(t *testing.T) {
	cases := []struct {
		name, in, desc, want string
	}{
		{"plain", "pdf", "", "Use the pdf skill."},
		{"with description", "pdf", "Fill\n  and merge   PDFs", "Use the pdf skill: Fill and merge PDFs."},
		{"keeps punctuation", "pdf", "Fill forms!", "Use the pdf skill: Fill forms!"},
		{"long description is cut", "pdf", strings.Repeat("word ", 100), "Use the pdf skill: " + strings.TrimSpace(strings.Repeat("word ", 56)) + "…"},
		{"empty", "", "", ""},
		{"newline", "a\nb", "", ""},
		{"tab", "a\tb", "", ""},
		{"escape", "a\x1b[2Jb", "", ""},
		{"81 runes", strings.Repeat("é", 81), "", ""},
		{"80 runes", strings.Repeat("é", 80), "", "Use the " + strings.Repeat("é", 80) + " skill."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := skillInvocation(c.in, c.desc); got != c.want {
				t.Fatalf("skillInvocation(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestBuildSessionSkillsSplitsNativeOtherAndNew(t *testing.T) {
	skills := []store.Skill{
		tsSkill("s1", "Zeta", "zeta", tsEnv("box", "claude", 10)),
		tsSkill("s2", "alpha", "alpha", tsEnv("box", "agents", 20)),
		tsSkill("s3", "Codex Only", "codex-only", tsEnv("box", "codex", 5)),
	}
	news := []store.NewSkill{{Name: "cq", Copies: []store.NewSkillCopy{{AgentID: "agent-box", Host: "box", Folder: "~/.agents/skills"}}}}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "", "agent-box", skills, news)
	if len(got.Skills) != 4 {
		t.Fatalf("got %d skills: %+v", len(got.Skills), got.Skills)
	}
	order := []string{"s2", "s1", "s3", "new:cq"}
	for i, id := range order {
		if got.Skills[i].ID != id {
			t.Fatalf("position %d = %q, want %q", i, got.Skills[i].ID, id)
		}
	}
	if s := got.Skills[0]; !s.Native || !s.OnMachine || s.Source != "machine" || s.Agent != "agents" || s.Invocation != "Use the alpha skill: alpha desc." {
		t.Fatalf("agents skill wrong: %+v", s)
	}
	if s := got.Skills[1]; !s.Native || s.Agent != "claude" || s.Invocation != "Use the Zeta skill: Zeta desc." {
		t.Fatalf("claude skill wrong: %+v", s)
	}
	if s := got.Skills[2]; s.Native || !s.OnMachine || s.Agent != "codex" || s.Invocation != "" {
		t.Fatalf("codex skill wrong: %+v", s)
	}
	if s := got.Skills[3]; s.Source != "new" || !s.OnMachine || !s.Native || s.Agent != "agents" || s.Invocation != "Use the cq skill." || s.Name != "cq" {
		t.Fatalf("new skill wrong: %+v", s)
	}
}

func TestBuildSessionSkillsIgnoresOtherMachinesAndMatchesHostCaseInsensitively(t *testing.T) {
	skills := []store.Skill{
		tsSkill("a", "here", "here", tsEnv("BOX", "claude", 1)),
		tsSkill("b", "elsewhere", "elsewhere", tsEnv("other", "claude", 99)),
	}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "", "", skills, nil)
	if len(got.Skills) != 1 || got.Skills[0].ID != "a" {
		t.Fatalf("got %+v", got.Skills)
	}
	if got.MachineSeen != 1 {
		t.Fatalf("MachineSeen = %d, want 1", got.MachineSeen)
	}
}

func TestBuildSessionSkillsListsOnlyThisMachinesNewSkillsOnce(t *testing.T) {
	skills := []store.Skill{tsSkill("a", "Mine", "mine", tsEnv("box", "claude", 1))}
	news := []store.NewSkill{
		{Name: "mine", Copies: []store.NewSkillCopy{{AgentID: "agent-box", Folder: "~/.claude/skills"}}},
		{Name: "other", Copies: []store.NewSkillCopy{{AgentID: "agent-elsewhere", Folder: "~/.claude/skills"}}},
		{Name: "here", Copies: []store.NewSkillCopy{{AgentID: "agent-elsewhere", Folder: "~/.claude/skills"}, {AgentID: "agent-box", Folder: "~/.cursor/skills"}}},
	}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "", "agent-box", skills, news)
	if len(got.Skills) != 2 || got.Skills[0].ID != "a" || got.Skills[1].ID != "new:here" || got.Skills[1].Native || got.Skills[1].Agent != "cursor" {
		t.Fatalf("got %+v", got.Skills)
	}
}

func TestBuildSessionSkillsMachineSeenAndEmpty(t *testing.T) {
	skills := []store.Skill{
		tsSkill("a", "a", "a", tsEnv("box", "claude", 5), tsEnv("box", "codex", 40)),
		tsSkill("b", "b", "b", tsEnv("box", "claude", 12), tsEnv("other", "claude", 500)),
	}
	if got := buildSessionSkills([]string{"claude", "agents"}, "box", "", "", skills, nil); got.MachineSeen != 40 {
		t.Fatalf("MachineSeen = %d, want 40", got.MachineSeen)
	}
	empty := buildSessionSkills([]string{"claude", "agents"}, "unscanned", "", "", nil, nil)
	if empty.MachineSeen != 0 || len(empty.Skills) != 0 || empty.Skills == nil {
		t.Fatalf("empty = %+v", empty)
	}
	b, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"skills":[]`) {
		t.Fatalf("json = %s", b)
	}
}

func TestBuildSessionSkillsListsAnUnsafeNameWithoutAnInvocation(t *testing.T) {
	skills := []store.Skill{tsSkill("a", "bad\nname", "bad", tsEnv("box", "claude", 1))}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "", "", skills, nil)
	if len(got.Skills) != 1 {
		t.Fatalf("got %+v", got.Skills)
	}
	if s := got.Skills[0]; !s.Native || s.Invocation != "" {
		t.Fatalf("got %+v", s)
	}
}

// skillsEndpointFixture starts a Claude session on the fixture's machine and
// returns a caller for the skills route plus the pieces tests need.
func skillsEndpointFixture(t *testing.T) (call func(login, id string) (int, SessionSkills), importSkill func(host, agent, name string), st *store.Store, uid int64, agent store.SyncAgent, session, cookie string) {
	t.Helper()
	srv, st, agent, _, token := privateFixture(t, AuthAccounts, "")
	uid, _ = st.DefaultOwner()
	cookie = terminalLogin(t, st, uid)
	caps, err := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	created, _, err := st.ReserveTerminalCreateFor(uid, agent.ID, terminalbroker.ID(), caps.Generation, terminalproto.Create{Title: "Skills", Tool: "claude", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	session = created.ID
	call = func(login, id string) (int, SessionSkills) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v2/terminal/sessions/"+id+"/skills", nil)
		r.Header.Set("Origin", "https://reet.example")
		if login != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: login})
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		var out SessionSkills
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err, w.Body.String())
			}
		}
		return w.Code, out
	}
	importSkill = func(host, agentName, name string) {
		t.Helper()
		// A scan only joins skills the library has: the skill is added first.
		add := httptest.NewRequest("POST", "/api/skills", strings.NewReader(`{"input":"a/b/`+name+`"}`))
		add.Header.Set("Content-Type", "application/json")
		add.Header.Set("Authorization", "Bearer "+token)
		added := httptest.NewRecorder()
		srv.ServeHTTP(added, add)
		if added.Code != 200 && added.Code != 409 {
			t.Fatal("add", added.Code, added.Body.String())
		}
		body, _ := json.Marshal(map[string]any{"items": []map[string]string{{"name": name, "source": "a/b", "host": host, "agent": agentName}}})
		r := httptest.NewRequest("POST", "/api/import", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("import", w.Code, w.Body.String())
		}
	}
	return
}

func TestTerminalSessionSkillsListsTheSessionsMachine(t *testing.T) {
	call, importSkill, _, _, agent, session, cookie := skillsEndpointFixture(t)
	importSkill(agent.Host, "claude", "pdf")
	importSkill("elsewhere", "claude", "not-here")
	code, got := call(cookie, session)
	if code != 200 || got.Host != agent.Host || len(got.Skills) != 1 {
		t.Fatalf("got %d %+v", code, got)
	}
	sk := got.Skills[0]
	if sk.Name != "pdf" || !sk.Native || !sk.OnMachine || sk.Invocation != "Use the pdf skill." {
		t.Fatalf("entry %+v", sk)
	}
}

func TestTerminalSessionSkillsFollowsAMachineAlias(t *testing.T) {
	call, importSkill, st, uid, agent, session, cookie := skillsEndpointFixture(t)
	// A skill recorded under an old name that was merged into the agent's host.
	importSkill("old-box", "claude", "legacy")
	if err := st.MergeMachinesFor(uid, "old-box", agent.Host); err != nil {
		t.Fatal(err)
	}
	// The agent's own host name is itself renamed: reports now live under the preferred name.
	importSkill(agent.Host, "claude", "current")
	if err := st.MergeMachinesFor(uid, agent.Host, "preferred"); err != nil {
		t.Fatal(err)
	}
	code, got := call(cookie, session)
	if code != 200 || got.Host != "preferred" {
		t.Fatalf("got %d %+v", code, got)
	}
	names := map[string]bool{}
	for _, sk := range got.Skills {
		names[sk.Name] = true
	}
	if !names["legacy"] || !names["current"] {
		t.Fatalf("skills %+v", got.Skills)
	}
}

func TestTerminalSessionSkillsRefusesAnotherAccountAndAnonymous(t *testing.T) {
	call, _, st, _, _, session, cookie := skillsEndpointFixture(t)
	other, err := st.CreateUser("skills-other@example.test", "Other", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	// Sibling routes answer a session the caller does not own with 403.
	if code, _ := call(terminalLogin(t, st, other.ID), session); code != 403 {
		t.Fatalf("other account got %d", code)
	}
	if code, _ := call(cookie, strings.Repeat("0", len(session))); code != 403 {
		t.Fatalf("unknown session got %d", code)
	}
	if code, _ := call("", session); code != 401 {
		t.Fatalf("anonymous got %d", code)
	}
}

func TestTerminalSessionSkillsListsNothingWhenTheMachineIsUnknown(t *testing.T) {
	call, importSkill, st, uid, agent, session, cookie := skillsEndpointFixture(t)
	importSkill(agent.Host, "claude", "pdf")
	if err := st.ClaimPublishingUsername(uid, "skills-author"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveHostedSkill(uid, store.HostedSkill{Slug: "mine", Description: "hosted desc", Content: "---\nname: mine\ndescription: hosted desc\n---\n\nSteps\n"}); err != nil {
		t.Fatal(err)
	}
	// Revoking an agent deletes its sessions with it, so the machine is made
	// unknown by blanking its host on a second connection to the same database.
	raw, err := sql.Open("sqlite", filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`UPDATE sync_agents SET host='' WHERE id=?`, agent.ID); err != nil {
		t.Fatal(err)
	}
	// A written skill is on every machine already, so it is not offered here.
	code, got := call(cookie, session)
	if code != 200 || got.Host != "" || got.MachineSeen != 0 || len(got.Skills) != 0 {
		t.Fatalf("got %d %+v", code, got)
	}
}

func tsProjectEnv(host, agent, project string, seen int64) store.Environment {
	return store.Environment{Host: host, Agent: agent, Project: project, LastSeen: seen}
}

func TestBuildSessionSkillsOnlyCountsProjectEnvironmentsForTheSessionsFolder(t *testing.T) {
	cases := []struct {
		name     string
		dir      string
		skills   []store.Skill
		wantIDs  []string
		wantSeen int64
	}{
		{"project skill inside the dir is listed and native", "/work/repoA/pkg",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoA", 7))}, []string{"p"}, 7},
		{"session in the project root itself", "/work/repoA",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoA", 7))}, []string{"p"}, 7},
		{"project skill for another folder is absent but still counts as scanned", "/work/repoA",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoB", 9))}, nil, 9},
		{"prefix trap: /work/repo is not /work/repo2", "/work/repo2",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repo", 3))}, nil, 3},
		{"prefix trap the other way", "/work/repo",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repo2", 3))}, nil, 3},
		{"trailing slash on the session folder", "/work/repoA/",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoA", 1))}, []string{"p"}, 1},
		{"empty dir hides project skills", "",
			[]store.Skill{tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoA", 4))}, nil, 4},
		{"global skill is unaffected by the dir", "",
			[]store.Skill{tsSkill("g", "glob", "glob", tsEnv("box", "claude", 2))}, []string{"g"}, 2},
		{"global and unrelated project environments list the skill once, from the global one", "/work/repoA",
			[]store.Skill{tsSkill("g", "both", "both", tsEnv("box", "codex", 2), tsProjectEnv("box", "claude", "/work/repoB", 50))}, []string{"g"}, 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := buildSessionSkills([]string{"claude", "agents"}, "box", c.dir, "", c.skills, nil)
			var ids []string
			for _, s := range got.Skills {
				ids = append(ids, s.ID)
			}
			if strings.Join(ids, ",") != strings.Join(c.wantIDs, ",") {
				t.Fatalf("ids = %v, want %v", ids, c.wantIDs)
			}
			if got.MachineSeen != c.wantSeen {
				t.Fatalf("MachineSeen = %d, want %d", got.MachineSeen, c.wantSeen)
			}
		})
	}
}

func TestBuildSessionSkillsListsAProjectSkillAsNativeAndAGlobalOneFromTheGlobalAgent(t *testing.T) {
	skills := []store.Skill{
		tsSkill("p", "proj", "proj", tsProjectEnv("box", "claude", "/work/repoA", 1)),
		tsSkill("both", "both", "both", tsEnv("box", "codex", 1), tsProjectEnv("box", "claude", "/work/repoA", 1)),
	}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "/work/repoA", "", skills, nil)
	if len(got.Skills) != 2 {
		t.Fatalf("got %+v", got.Skills)
	}
	for _, s := range got.Skills {
		if !s.Native || s.Agent != "claude" || s.Invocation == "" {
			t.Fatalf("entry %+v", s)
		}
	}
}

func projectSkill(agent, project, name string) store.ObservedProjectSkill {
	return store.ObservedProjectSkill{Agent: agent, Project: project, Name: name}
}

// A skill a repository holds for several agents is insertable when one of
// them is the session's, whichever copy is observed first.
func TestBuildSessionSkillsPrefersTheProjectCopyNativeToTheSession(t *testing.T) {
	got := buildSessionSkills([]string{"opencode", "agents"}, "box", "/work/my repo", "agent-box", nil, nil,
		projectSkill("claude", "/work/my repo", "release"), projectSkill("opencode", "/work/my repo", "release"))
	if len(got.Skills) != 1 {
		t.Fatalf("got %+v", got.Skills)
	}
	s := got.Skills[0]
	if !s.Native || s.Agent != "opencode" || s.Invocation != "Use the release skill." {
		t.Fatalf("release: %+v", s)
	}
	if strings.ContainsAny(s.ID, " /") {
		t.Fatalf("the option id carries the path: %q", s.ID)
	}
}

// A library skill on the machine only for another agent becomes insertable
// when the session's project has a copy native to the session's tool.
func TestBuildSessionSkillsUpgradesALibrarySkillWithANativeProjectCopy(t *testing.T) {
	skills := []store.Skill{tsSkill("lib", "release", "release", tsEnv("box", "claude", 1))}
	got := buildSessionSkills([]string{"opencode", "agents"}, "box", "/work/app", "agent-box", skills, nil, projectSkill("opencode", "/work/app", "release"))
	if len(got.Skills) != 1 {
		t.Fatalf("got %+v", got.Skills)
	}
	if s := got.Skills[0]; s.ID != "lib" || !s.Native || s.Agent != "opencode" || s.Invocation != "Use the release skill: release desc." {
		t.Fatalf("release: %+v", s)
	}
}

// A home-folder skill New on this machine keeps its row and its Keep when the
// repository has a skill of the same name, whose copy stays insertable.
func TestBuildSessionSkillsKeepsANewSkillBesideAProjectCopy(t *testing.T) {
	news := []store.NewSkill{{Name: "release", Copies: []store.NewSkillCopy{{AgentID: "agent-box", Folder: "~/.claude/skills"}}}}
	got := buildSessionSkills([]string{"claude", "agents"}, "box", "/work/app", "agent-box", nil, news, projectSkill("claude", "/work/app", "release"))
	if len(got.Skills) != 2 {
		t.Fatalf("got %+v", got.Skills)
	}
	project, found := got.Skills[0], got.Skills[1]
	if project.Source != "machine" || !project.Native || project.Invocation != "Use the release skill." {
		t.Fatalf("the project's copy: %+v", project)
	}
	if found.Source != "new" || found.ID != "new:release" {
		t.Fatalf("the new skill: %+v", found)
	}
}

func TestSessionReadsFollowsWhatEachAgentLoads(t *testing.T) {
	for _, c := range []struct {
		tool string
		chat bool
		agy  string
		want []string
		note bool
	}{
		{"claude", false, "", []string{"claude"}, false},
		{"codex", false, "", []string{"codex", "agents"}, false},
		{"cline", false, "", []string{"cline", "agents"}, false},
		{"opencode", false, "", []string{"opencode", "agents", "claude"}, false},
		{"opencode", true, "", []string{"opencode"}, true},
		{"antigravity", false, "1.5.25", []string{"antigravity", "agents"}, false},
		{"antigravity", false, "1.5.0", []string{"antigravity"}, true},
		{"antigravity", false, "", []string{"antigravity", "agents"}, true},
	} {
		reads, note := sessionReads(c.tool, c.chat, c.agy)
		if !slices.Equal(reads, c.want) || (note != "") != c.note {
			t.Errorf("%s chat=%v agy=%q: %v %q", c.tool, c.chat, c.agy, reads, note)
		}
	}
}

func TestBuildSessionSkillsCallsASkillNativeOnlyWhereTheAgentReads(t *testing.T) {
	skills := []store.Skill{tsSkill("s1", "alpha", "alpha", tsEnv("box", "agents", 20)),
		tsSkill("s2", "beta", "beta", tsEnv("box", "claude", 20)), tsSkill("s3", "gamma", "gamma", tsEnv("box", "opencode", 20))}
	native := func(reads ...string) (out []string) {
		for _, s := range buildSessionSkills(reads, "box", "", "a1", skills, nil).Skills {
			if s.Native && s.Invocation != "" {
				out = append(out, s.Name)
			}
		}
		return
	}
	if got := native("claude"); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("claude: %v", got)
	}
	if got := native("opencode"); !slices.Equal(got, []string{"gamma"}) {
		t.Fatalf("opencode chat: %v", got)
	}
	if got := native("codex", "agents"); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("codex: %v", got)
	}
}

func TestTerminalSessionSkillsDoesNotOfferADeletedSkill(t *testing.T) {
	call, importSkill, st, uid, agent, session, cookie := skillsEndpointFixture(t)
	importSkill(agent.Host, "claude", "pdf")
	items, _ := st.LibraryFor(uid)
	if err := st.DeleteSkillsFor(uid, []string{items[0].ID}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, got := call(cookie, session); code != 200 || len(got.Skills) != 0 {
		t.Fatalf("a deleted skill is still offered: %d %+v", code, got.Skills)
	}
}

func TestTerminalSessionSkillsTellsAnOpenCodeChatFromItsTerminal(t *testing.T) {
	note := func(caps terminalproto.Capabilities, body map[string]any) any {
		f := launchAPIFixture(t, caps)
		_, session, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), body))
		_, out, _ := f.do(t, f.cookie, "GET", "/api/v2/terminal/sessions/"+session["id"].(string)+"/skills", nil)
		return out["note"]
	}
	chat := map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Chat"}
	if got := note(chatCaps(), chat); got != "In a chat OpenCode loads only its own skills folder. Skills listed for other agents work in this session's terminal." {
		t.Fatalf("chat note %v", got)
	}
	if got := note(launchCaps("opencode"), map[string]any{"tool": "opencode", "dir": "/tmp", "title": "Terminal"}); got != nil {
		t.Fatalf("terminal note %v", got)
	}
}

func TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("alpha", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: alpha\ndescription: about alpha\n---\nDo it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	// An Active skill reet holds no copy of is due on no machine.
	if _, err := f.st.RestoreSnapshotFor(f.uid, store.Snapshot{Version: 2, Skills: []store.Skill{{ID: "a/b/ghost", Source: "a/b", Slug: "ghost", SourceType: "github", URL: "https://github.com/a/b"}}}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/machines/" + f.agent.ID + "/skills?tool=claude"
	code, out, raw := f.do(t, f.cookie, "GET", path, nil)
	if code != 200 || fmt.Sprint(out["missing"]) != "[alpha ghost]" || out["host"] != f.agent.Host || out["syncState"] != "scan-only" {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _, _ = f.do(t, "", "GET", path, nil); code == 200 {
		t.Fatal("answered without a login")
	}
	if code, _, raw = f.do(t, f.cookie, "GET", "/api/v2/machines/"+f.agent.ID+"/skills?tool=nonsense", nil); code != 400 || !strings.Contains(raw, "Choose an agent.") {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "GET", "/api/v2/machines/"+f.agent.ID+"/skills", nil); code != 400 {
		t.Fatalf("%d %s", code, raw)
	}
	if code, _, _ = f.do(t, f.cookie, "GET", "/api/v2/machines/"+strings.Repeat("x", 20)+"/skills?tool=claude", nil); code == 200 {
		t.Fatal("answered for a machine the account does not have")
	}
}

// A VM sends no inventory, so its list is what its skills report has in place.
func TestAVMsSkillsAreTheOnesItReported(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	items := map[string]string{}
	for _, name := range []string{"alpha", "beta", "delta", "gamma"} {
		items[name] = strings.TrimPrefix(librarySkillWithFiles(t, f.st, f.uid, name, "Do it."), "library:")
	}
	if err := f.st.SetSkillStatusFor(f.uid, []string{items["gamma"]}, store.SkillArchived, time.Now().Add(-2*store.SkillGrace)); err != nil {
		t.Fatal(err)
	}
	// What the machine under the VM has is not the VM's.
	installOnMachine(t, f, f.agent.Host, "opencode", "beta")
	vm := enrolTestVM(t, f.st, f.uid, f.agent.ID)
	list := func() (got []string, out SessionSkills) {
		t.Helper()
		code, _, raw := f.do(t, f.cookie, "GET", "/api/v2/machines/"+vm.ID+"/skills?tool=opencode&chat=1", nil)
		if err := json.Unmarshal([]byte(raw), &out); code != 200 || err != nil {
			t.Fatal(code, err, raw)
		}
		for _, sk := range out.Skills {
			got = append(got, fmt.Sprintf("%s native=%v agent=%s item=%v %q", sk.Name, sk.Native, sk.Agent, sk.LibraryItem == items[sk.Name], sk.Invocation))
		}
		return got, out
	}
	if got, out := list(); len(got) != 0 || out.MachineSeen != 0 || fmt.Sprint(out.Missing) != "[alpha beta delta]" {
		t.Fatalf("before its first report: %v %+v", got, out)
	}
	entry := func(folder, name, state string) store.SkillReportEntry {
		return store.SkillReportEntry{Folder: folder, Name: name, State: state, Digest: strings.Repeat("a", 64)}
	}
	const own, shared = "~/.config/opencode/skills", "~/.agents/skills"
	if err := f.st.RecordSkillReportFor(f.uid, vm.ID, store.SkillReport{Version: "v1", Entries: []store.SkillReportEntry{
		entry(shared, "alpha", "installed"), entry(own, "alpha", "edited"), entry(shared, "beta", "installed"), entry(own, "delta", "failed"), entry(own, "gamma", "installed"),
	}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, out := list()
	want := []string{`alpha native=true agent=opencode item=true "Use the alpha skill: about alpha."`, `beta native=false agent=agents item=true ""`}
	if !slices.Equal(got, want) || out.MachineSeen == 0 || out.Host != vm.Host || fmt.Sprint(out.Missing) != "[beta delta]" {
		t.Fatalf("got %q missing %v\nwant %q", got, out.Missing, want)
	}
}

func TestMachineSkillsCarriesTheNoteForTheChosenAgent(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	path := "/api/v2/machines/" + f.agent.ID + "/skills?tool=opencode"
	_, out, _ := f.do(t, f.cookie, "GET", path+"&chat=1", nil)
	if out["note"] != "In a chat OpenCode loads only its own skills folder. Skills listed for other agents work in this session's terminal." {
		t.Fatalf("chat note %v", out["note"])
	}
	if _, out, _ = f.do(t, f.cookie, "GET", path, nil); out["note"] != nil {
		t.Fatalf("terminal note %v", out["note"])
	}
}

func TestReloadNoteIsPerAgent(t *testing.T) {
	for tool, want := range map[string]string{"claude": "", "codex": "", "cline": "",
		"opencode": "Restart this session to pick up changes.", "copilot": "Run /skills reload in this session to pick up changes.",
		"antigravity": "Run /skills reload in this session to pick up changes.", "pi": "Run /reload in this session to pick up changes."} {
		if got := reloadNote(tool); got != want {
			t.Errorf("%s: %q", tool, got)
		}
	}
}

// pickerSkillFixture is installFixture with the library skill name imported on the
// machine's Claude folder, and the session's own row id for it.
func pickerSkillFixture(t *testing.T, name string) (f *installFx, rowID string, row SessionSkill) {
	t.Helper()
	f = installFixture(t)
	call := func(method, path, body string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+f.token)
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r)
		if w.Code != 200 && w.Code != 409 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	call("POST", "/api/skills", `{"input":"a/b/`+name+`"}`)
	body, _ := json.Marshal(map[string]any{"items": []map[string]string{{"name": name, "source": "a/b", "host": f.agent.Host, "agent": "claude"}}})
	call("POST", "/api/import", string(body))
	r := httptest.NewRequest("GET", "/api/v2/terminal/sessions/"+f.session+"/skills", nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	var out SessionSkills
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Skills) != 1 {
		t.Fatal(err, w.Body.String())
	}
	return f, out.Skills[0].ID, out.Skills[0]
}

func TestUsingAPickerSkillLeavesAReceipt(t *testing.T) {
	f, id, row := pickerSkillFixture(t, "pdf")
	item := f.itemNamed(t, "pdf")
	if item.ID == "" || row.LibraryItem != item.ID {
		t.Fatalf("row %+v does not name library item %+v", row, item)
	}
	path := "/api/v2/terminal/sessions/" + f.session + "/skills/used"
	if code, raw := f.post(path, `{"skillId":"`+id+`"}`, f.cookie, "https://reet.example"); code != 204 {
		t.Fatal(code, raw)
	}
	recs, err := f.st.SkillBuddyRecordsFor(f.uid, "session:"+f.session)
	if err != nil || len(recs) != 1 {
		t.Fatal(recs, err)
	}
	got := recs[0].Skill
	if got.ID != "library:"+item.ID || got.State != "drafted" || got.Revision != item.RevisionID || got.Reason != "Inserted from Skills." || got.Name != "pdf" {
		t.Fatalf("receipt %+v", got)
	}
	// Using it again keeps one receipt.
	if code, _ := f.post(path, `{"skillId":"`+id+`"}`, f.cookie, "https://reet.example"); code != 204 {
		t.Fatal(code)
	}
	if recs, _ = f.st.SkillBuddyRecordsFor(f.uid, "session:"+f.session); len(recs) != 1 {
		t.Fatal(recs)
	}
	// A row that is not in the list, a bad body, no cookie and a foreign origin are refused and leave nothing.
	for _, c := range []struct {
		name, body, cookie, origin string
		want                       int
	}{
		{"unknown row", `{"skillId":"nope"}`, f.cookie, "https://reet.example", 404},
		{"empty row", `{"skillId":""}`, f.cookie, "https://reet.example", 404},
		{"no cookie", `{"skillId":"` + id + `"}`, "", "https://reet.example", 401},
		{"foreign origin", `{"skillId":"` + id + `"}`, f.cookie, "https://evil.example", 403},
	} {
		if code, raw := f.post(path, c.body, c.cookie, c.origin); code != c.want {
			t.Fatalf("%s got %d %s", c.name, code, raw)
		}
	}
	other, err := f.st.CreateUser("used-other@example.test", "Other", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, raw := f.post(path, `{"skillId":"`+id+`"}`, terminalLogin(t, f.st, other.ID), "https://reet.example"); code != 403 {
		t.Fatalf("another account's session got %d %s", code, raw)
	}
}

func TestUsingAProjectOrNewSkillLeavesNoReceipt(t *testing.T) {
	f, _, _ := pickerSkillFixture(t, "pdf")
	path := "/api/v2/terminal/sessions/" + f.session + "/skills/used"
	if code, raw := f.post(path, `{"skillId":"new:thing"}`, f.cookie, "https://reet.example"); code != 404 {
		t.Fatal(code, raw)
	}
	if recs, _ := f.st.SkillBuddyRecordsFor(f.uid, "session:"+f.session); len(recs) != 0 {
		t.Fatal(recs)
	}
}

func TestAProjectSkillOfTheSameNameStopsALibrarySkillClaimingTheNativeCopy(t *testing.T) {
	lib := tsSkill("library:s1", "release", "release", tsEnv("box", "claude", 1))
	lib.LibraryItemID = "s1"
	skills := []store.Skill{lib}
	got := buildSessionSkills([]string{"opencode", "agents"}, "box", "/work/app", "agent-box", skills, nil, projectSkill("opencode", "/work/app", "release"))
	if len(got.Skills) != 1 || !got.Skills[0].Native || got.Skills[0].LibraryItem != "" {
		t.Fatalf("%+v", got.Skills)
	}
	buddy := []skillbuddy.Skill{{ID: "library:s1", Source: "personal"}}
	referencesFor(got.Skills, buddy)
	if buddy[0].Reference != "" {
		t.Fatalf("a different project copy was named for the library skill: %q", buddy[0].Reference)
	}
}

// Both copies native: which one the name loads is the agent's choice, so neither is claimed for the library skill.
func TestANativeProjectSkillOfTheSameNameStopsANativeLibrarySkillClaimingTheRow(t *testing.T) {
	lib := tsSkill("library:s1", "release", "release", tsEnv("box", "claude", 1))
	lib.LibraryItemID = "s1"
	got := buildSessionSkills([]string{"claude"}, "box", "/work/app", "agent-box", []store.Skill{lib}, nil, projectSkill("claude", "/work/app", "release"))
	if len(got.Skills) != 1 || !got.Skills[0].Native || got.Skills[0].Invocation == "" || got.Skills[0].LibraryItem != "" {
		t.Fatalf("%+v", got.Skills)
	}
}
