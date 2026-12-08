package api

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

// pathwayStart is an account with a default provider, a project and a saved
// pathway whose custom stage has a skill, behind a server that has remote
// sessions on.
func pathwayStart(t *testing.T) (*store.Store, *httptest.Server, *http.Client, string, string) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	h := New(st, meta.Fetcher{}, "bootstrap", WithAuthMode(AuthAccounts), WithPublicURL("http://localhost:8080"), WithGafferProviders(seal), WithRemoteTerminals(true))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close() })
	owner := &http.Client{Jar: mustJar(t)}
	if code, _ := gafferClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatalf("setup %d", code)
	}
	if _, err := h.s.gafferProviders.Save(gaffer.Principal{UserID: 1, CanUseLocal: true}, gaffer.Input{Name: "Brains", Kind: "openai_compatible", BaseURL: srv.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.EnrollSyncAgent(1, "machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateFolderProjectFor(1, store.FolderProject{Host: agent.ID, Dir: "/work/billing", Name: "billing", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.s.gafferProviders.SavePathway(1, store.GafferPathway{Name: "Careful", Enabled: true, Stages: []store.GafferPathwayStage{
		{Kind: "code"}, {Kind: "custom", Name: "Audit", Prompt: "Audit the logging.", Skills: []string{"builtin:review"}}, {Kind: "pr"},
	}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return st, srv, owner, project.ID, p.ID
}

func TestStartOutcomeOnAPathway(t *testing.T) {
	_, srv, owner, project, pathway := pathwayStart(t)
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"pathway":"` + pathway + `","sessions":[{"title":"Logs","prompt":"Tidy the logs. Do not merge."}]}`
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("start: %d %s", code, got)
	}
	var o struct {
		Sessions []struct {
			PathwayName string `json:"pathwayName"`
			Stages      []struct{ Kind, Name string }
		}
	}
	if err := json.Unmarshal([]byte(got), &o); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, st := range o.Sessions[0].Stages {
		if st.Name != "" {
			labels = append(labels, st.Name)
		} else {
			labels = append(labels, st.Kind)
		}
	}
	if strings.Join(labels, ",") != "code,Audit,pr" || o.Sessions[0].PathwayName != "Careful" {
		t.Fatalf("stages %v pathway %q: %s", labels, o.Sessions[0].PathwayName, got)
	}
}

func TestStartRefusesStagesWithAPathway(t *testing.T) {
	_, srv, owner, project, pathway := pathwayStart(t)
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"pathway":"` + pathway + `","sessions":[{"title":"Logs","prompt":"Tidy the logs. Do not merge.","stages":[{"kind":"code"}]}]}`
	if code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body); code != 422 || !strings.Contains(got, "not both") {
		t.Fatalf("stages and a pathway: %d %s", code, got)
	}
}

func pathwayBody(name string, extra string) string {
	return `{"name":"` + name + `","description":"","enabled":true,"stages":[{"kind":"code"},{"kind":"pr"}]` + extra + `}`
}

func TestPathwayCreateListAndStalePut(t *testing.T) {
	_, srv, owner, _, _ := pathwayStart(t)
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"id":"ignored","createdAt":5,"updatedAt":9,"name":"Quick","description":"","enabled":false,"stages":[{"kind":"code"}]}`)
	if code != 201 {
		t.Fatalf("create: %d %s", code, got)
	}
	var made struct {
		ID        string   `json:"id"`
		Enabled   bool     `json:"enabled"`
		UpdatedAt int64    `json:"updatedAt"`
		Problems  []string `json:"problems"`
	}
	if err := json.Unmarshal([]byte(got), &made); err != nil || made.ID == "ignored" || made.Enabled || made.Problems == nil || len(made.Problems) != 0 {
		t.Fatalf("created %v %s", err, got)
	}
	_, list := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways", "")
	if !strings.Contains(list, `"Quick"`) || !strings.Contains(list, `"Careful"`) || !strings.Contains(list, `"problems":[]`) {
		t.Fatalf("list: %s", list)
	}
	path := "/api/v2/gaffer/pathways/" + made.ID
	first := `{"id":"other","name":"First","enabled":true,"stages":[{"kind":"code"}],"updatedAt":` + strconv.FormatInt(made.UpdatedAt, 10) + `}`
	if code, got := gafferClient(t, owner, srv, "PUT", path, first); code != 200 || !strings.Contains(got, `"problems":[]`) {
		t.Fatalf("first put: %d %s", code, got)
	}
	second := strings.Replace(first, `"First"`, `"Second"`, 1)
	if code, got := gafferClient(t, owner, srv, "PUT", path, second); code != 409 || !strings.Contains(got, `"pathway_changed"`) {
		t.Fatalf("stale put: %d %s", code, got)
	}
	if _, got := gafferClient(t, owner, srv, "GET", path, ""); !strings.Contains(got, `"First"`) {
		t.Fatalf("get after stale put: %s", got)
	}
	if code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", pathwayBody("first", "")); code != 409 || !strings.Contains(got, `"pathway_name"`) {
		t.Fatalf("duplicate name: %d %s", code, got)
	}
	if code, _ := gafferClient(t, owner, srv, "DELETE", path, ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := gafferClient(t, owner, srv, "GET", path, ""); code != 404 {
		t.Fatalf("get deleted: %d", code)
	}
}

func TestPathwayInvalidStagesAndProblems(t *testing.T) {
	_, srv, owner, _, _ := pathwayStart(t)
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Bad","enabled":true,"stages":[{"kind":"pr"},{"kind":"code"},{"kind":"pr"}]}`)
	if code != 422 || !strings.Contains(got, `"stages"`) {
		t.Fatalf("invalid stages: %d %s", code, got)
	}
	// A skill that cannot be used is refused when the pathway is saved; a problem is for one that stops working later
	// (TestASkillIsCheckedWhenAPathwayOrCrewIsSaved).
	code, got = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Skilled","enabled":true,"stages":[{"kind":"code","skills":["no-such-skill"]}]}`)
	if code != 422 || !strings.Contains(got, "The code stage's skill cannot be used: ") || !strings.Contains(got, "Remove it from the stage.") {
		t.Fatalf("skilled: %d %s", code, got)
	}
}

func TestPathwayRoutesAreTheOwningAccountsOnly(t *testing.T) {
	st, srv, owner := templateServer(t)
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", pathwayBody("Mine", ""))
	if code != 201 {
		t.Fatalf("create: %d %s", code, got)
	}
	var made struct {
		ID        string
		UpdatedAt int64
	}
	if err := json.Unmarshal([]byte(got), &made); err != nil {
		t.Fatal(err)
	}
	stamp := `,"updatedAt":` + strconv.FormatInt(made.UpdatedAt, 10)
	path := "/api/v2/gaffer/pathways/" + made.ID
	password, _ := auth.HashPassword("long-enough-password")
	clients := map[string]*http.Client{}
	for _, role := range []string{"member", "viewer"} {
		user, err := st.CreateUser(role+"@example.test", role, role, password)
		if err != nil {
			t.Fatal(err)
		}
		clients[role] = &http.Client{Jar: mustJar(t)}
		if code, _ := gafferClient(t, clients[role], srv, "POST", "/api/v2/auth/sign-in", `{"email":"`+user.Email+`","password":"long-enough-password"}`); code != 200 {
			t.Fatal(code)
		}
	}
	for _, route := range []struct{ method, path, body string }{
		{"GET", "/api/v2/gaffer/pathways", ""}, {"POST", "/api/v2/gaffer/pathways", pathwayBody("Other", "")},
		{"GET", path, ""}, {"PUT", path, pathwayBody("Mine", stamp)}, {"DELETE", path, ""},
	} {
		if code, _ := gafferClient(t, &http.Client{}, srv, route.method, route.path, route.body); code != 401 {
			t.Fatalf("signed out %s %s: %d", route.method, route.path, code)
		}
		if code, _ := gafferClient(t, clients["viewer"], srv, route.method, route.path, route.body); code != 403 {
			t.Fatalf("read-only %s %s: %d", route.method, route.path, code)
		}
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		body := ""
		if method == "PUT" {
			body = pathwayBody("Mine", stamp)
		}
		if code, got := gafferClient(t, clients["member"], srv, method, path, body); code != 404 || strings.Contains(got, "Mine") {
			t.Fatalf("other account %s: %d %s", method, code, got)
		}
	}
	if code, _ := gafferClient(t, owner, srv, "PUT", path, pathwayBody("Mine", "")); code != 409 {
		t.Fatalf("put without a read time: %d", code)
	}
	if code, _ := gafferClient(t, owner, srv, "GET", path, ""); code != 200 {
		t.Fatalf("owner after: %d", code)
	}
}

// stageSkillShown says whether the Skills panel of a pipeline's stage holds a
// selected receipt for the skill.
func stageSkillShown(t *testing.T, st *store.Store, outcome, key string, stage int, skill string) bool {
	t.Helper()
	rows, err := st.SkillBuddyRecordsFor(1, "factory:"+outcome+":"+key+":"+strconv.Itoa(stage))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Skill.ID == skill && r.Skill.State == "selected" {
			return true
		}
	}
	return false
}

func TestPathwaySkillsShowInTheStagesSkillsPanel(t *testing.T) {
	st, srv, owner, project, pathway := pathwayStart(t)
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"pathway":"` + pathway + `","sessions":[{"title":"Logs","prompt":"Tidy the logs. Do not merge."}]}`
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("start: %d %s", code, got)
	}
	var o struct {
		ID       string
		Revision int64
		Sessions []struct{ Key string }
	}
	if err := json.Unmarshal([]byte(got), &o); err != nil {
		t.Fatal(err)
	}
	if !stageSkillShown(t, st, o.ID, o.Sessions[0].Key, 1, "builtin:review") {
		t.Fatalf("start: the custom stage's skill is not in its Skills panel")
	}
	add := `{"revision":` + strconv.FormatInt(o.Revision, 10) + `,"confirmed":true,"pathway":"` + pathway + `","sessions":[{"title":"Metrics","prompt":"Tidy the metrics. Do not merge."}]}`
	code, got = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+o.ID+"/sessions", add)
	if code != 200 {
		t.Fatalf("add: %d %s", code, got)
	}
	if err := json.Unmarshal([]byte(got), &o); err != nil {
		t.Fatal(err)
	}
	if len(o.Sessions) != 2 || !stageSkillShown(t, st, o.ID, o.Sessions[1].Key, 1, "builtin:review") {
		t.Fatalf("add: the custom stage's skill is not in its Skills panel: %s", got)
	}
}

func TestAFullSizePathwayIsAccepted(t *testing.T) {
	_, srv, owner, _, _ := pathwayStart(t)
	// Quotes and newlines take two bytes each once JSON escapes them.
	prompt := strings.Repeat("\"q\"\n", 1000)
	stages := make([]map[string]string, 12)
	for i := range stages {
		stages[i] = map[string]string{"kind": "custom", "name": "Stage " + strconv.Itoa(i), "prompt": prompt}
	}
	body, err := json.Marshal(map[string]any{"name": "Big", "enabled": true, "stages": stages})
	if err != nil {
		t.Fatal(err)
	}
	if code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", string(body)); code != 201 {
		t.Fatalf("full-size pathway: %d %s", code, got)
	}
}

func TestPathwaySkillsListsWhatAStageCanLoad(t *testing.T) {
	st, srv, owner := templateServer(t)
	save := func(uid int64, name string) store.PrivateSkillResult {
		t.Helper()
		base := ""
		res, err := st.SaveLibraryContentFor(uid, "", store.PrivateSkillWrite{RequestID: hex.EncodeToString([]byte(name + strings.Repeat("-", 16)))[:32], ExpectedBase: &base, Name: name, Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: About " + name + "\n---\nDo " + name + ".\n")}}})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	save(1, "zeta-kept")
	save(1, "shelved")
	other, err := st.CreateUser("other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	save(other.ID, "theirs")
	items, err := st.LibraryFor(1)
	if err != nil {
		t.Fatal(err)
	}
	var it store.LibraryItem
	for _, x := range items {
		if x.Name == "shelved" {
			it = x
		}
	}
	if err := st.SetSkillStatusFor(1, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	code, got := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/skills", "")
	if code != 200 {
		t.Fatalf("skills: %d %s", code, got)
	}
	var out struct {
		Skills []struct {
			ID, Name, Description string
			Bytes                 int
		}
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		t.Fatal(err)
	}
	var names []string
	for i, sk := range out.Skills {
		names = append(names, sk.Name)
		if i > 0 && strings.ToLower(out.Skills[i-1].Name) > strings.ToLower(sk.Name) {
			t.Errorf("not sorted by name: %v", names)
		}
		if sk.ID == "builtin:review" {
			for _, b := range skillbuddy.Builtins() {
				if b.ID == sk.ID && sk.Bytes != len(skillbuddy.Prompt(b)) {
					t.Errorf("built-in bytes %d, want %d", sk.Bytes, len(skillbuddy.Prompt(b)))
				}
			}
		}
		if sk.Name == "zeta-kept" && sk.Bytes <= len("Do zeta-kept.") {
			t.Errorf("library skill bytes: %+v", sk)
		}
	}
	has := func(name string) bool {
		for _, n := range names {
			if n == name {
				return true
			}
		}
		return false
	}
	if !has("zeta-kept") || has("shelved") || has("theirs") || !strings.Contains(got, `"builtin:review"`) {
		t.Fatalf("listed %v", names)
	}
	if code, _ := gafferClient(t, &http.Client{}, srv, "GET", "/api/v2/gaffer/pathways/skills", ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

// A skill is left out of the shelf only when it cannot be loaded (switched
// off); a failed read answers 500, so the editor never calls a skill gone that
// is not.
func TestPathwaySkillsLeavesOutOnlyWhatCannotLoad(t *testing.T) {
	st, srv, owner := templateServer(t)
	off, err := json.Marshal(buddySystemConfig{Version: 1, Overrides: []skillbuddy.Skill{{ID: "builtin:review", Name: "Review", Source: "builtin", Disabled: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(buddySystemKey, string(off)); err != nil {
		t.Fatal(err)
	}
	code, got := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/skills", "")
	if code != 200 || strings.Contains(got, `"builtin:review"`) || !strings.Contains(got, `"builtin:`) {
		t.Fatalf("unloadable skills: %d %s", code, got)
	}
	was := pathwaySkillLoad
	t.Cleanup(func() { pathwaySkillLoad = was })
	pathwaySkillLoad = func(s *server, uid int64, id string) (skillbuddy.Skill, error) {
		return skillbuddy.Skill{}, errors.New("database is locked")
	}
	if code, got := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/skills", ""); code != 500 || strings.Contains(got, "skills\":") {
		t.Fatalf("a failed read: %d %s", code, got)
	}
}

// A skill too large to paste, or with files beside its SKILL.md, is on the
// shelf: a pathway saves it and a stage holds it by reference, so it counts
// the bytes of the sentence that points the agent at its installed copy.
func TestPathwaySkillsListALargeSkillAtItsByReferenceSize(t *testing.T) {
	st, srv, owner := templateServer(t)
	base := ""
	if _, err := st.SaveLibraryContentFor(1, "", store.PrivateSkillWrite{RequestID: strings.Repeat("b", 32), ExpectedBase: &base, Name: "huge", Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: huge\ndescription: Too long\n---\n" + strings.Repeat("x", 13000))}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveLibraryContentFor(1, "", store.PrivateSkillWrite{RequestID: strings.Repeat("c", 32), ExpectedBase: &base, Name: "bundled", Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: bundled\ndescription: Has notes\n---\n" + strings.Repeat("y", 4000))}, {Path: "notes.md", Data: []byte("Notes.\n")}}}); err != nil {
		t.Fatal(err)
	}
	code, got := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/skills", "")
	if code != 200 {
		t.Fatalf("skills: %d %s", code, got)
	}
	var out struct {
		Skills []struct {
			ID, Name string
			Bytes    int
		}
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, row := range out.Skills {
		if row.Name != "huge" && row.Name != "bundled" {
			continue
		}
		seen[row.Name] = true
		sk, err := (&server{st: st}).stageSkill(1, row.ID)
		if err != nil || sk.Mode != skillbuddy.ModeInstalled {
			t.Fatalf("%s on a stage: %+v %v", row.Name, sk, err)
		}
		if want := len(skillbuddy.Prompt(sk)); row.Bytes != want || row.Bytes > 1000 {
			t.Fatalf("%s counts %d bytes, want its by-reference sentence's %d", row.Name, row.Bytes, want)
		}
	}
	if !seen["huge"] || !seen["bundled"] {
		t.Fatalf("a large or multi-file skill is missing from the shelf: %s", got)
	}
}

// switchPathwayOff saves the pathway as it is with Enabled false.
func switchPathwayOff(t *testing.T, st *store.Store, uid int64, id string) {
	t.Helper()
	p, err := st.GafferPathwayFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Enabled = false
	if _, err := st.SaveGafferPathwayFor(uid, p, p.UpdatedAt); err != nil {
		t.Fatal(err)
	}
}

// dismissStageSkill records that the person dismissed a skill from a stage's
// Skills panel.
func dismissStageSkill(t *testing.T, st *store.Store, uid int64, outcome, key string, stage int, skill string) {
	t.Helper()
	if err := st.RecordSkillBuddyFor(uid, "factory:"+outcome+":"+key+":"+strconv.Itoa(stage), "", "custom", skillbuddy.Skill{ID: skill, Name: "Review", State: "dismissed"}); err != nil {
		t.Fatal(err)
	}
}

// A start asked again under its request ID is answered with the outcome it
// already made, even once the pathway is switched off, and leaves the skills
// the person dismissed since dismissed.
func TestARetriedPathwayStartAnswersTheFirstOutcome(t *testing.T) {
	st, srv, owner, project, pathway := pathwayStart(t)
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"requestId":"` + strings.Repeat("ab", 16) + `","pathway":"` + pathway + `","sessions":[{"title":"Logs","prompt":"Tidy the logs. Do not merge."}]}`
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("start: %d %s", code, got)
	}
	var first struct {
		ID       string
		Sessions []struct{ Key string }
	}
	if err := json.Unmarshal([]byte(got), &first); err != nil {
		t.Fatal(err)
	}
	dismissStageSkill(t, st, 1, first.ID, first.Sessions[0].Key, 1, "builtin:review")
	if code, got = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body); code != 201 || !strings.Contains(got, first.ID) {
		t.Fatalf("retry: %d %s", code, got)
	}
	if stageSkillShown(t, st, first.ID, first.Sessions[0].Key, 1, "builtin:review") {
		t.Fatal("the retry selected a skill the person dismissed")
	}
	switchPathwayOff(t, st, 1, pathway)
	if code, got = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body); code != 201 || !strings.Contains(got, first.ID) {
		t.Fatalf("retry once the pathway is off: %d %s", code, got)
	}
}

func TestPathwayProblemsUseAPersonsWords(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "audit-skill", "Audit it.")
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Audited","enabled":true,"stages":[{"kind":"code","skills":["`+id+`"]}]}`)
	if code != 201 {
		t.Fatalf("create: %d %s", code, got)
	}
	var made struct{ ID string }
	if err := json.Unmarshal([]byte(got), &made); err != nil {
		t.Fatal(err)
	}
	it, err := st.LibraryItemFor(1, strings.TrimPrefix(id, "library:"))
	if err != nil {
		t.Fatal(err)
	}
	if err = st.SetSkillStatusFor(1, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	code, got = gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/"+made.ID, "")
	var view struct{ Problems []string }
	if err = json.Unmarshal([]byte(got), &view); err != nil || code != 200 || len(view.Problems) != 1 {
		t.Fatalf("pathway: %d %s", code, got)
	}
	if strings.Contains(view.Problems[0], "private skill unavailable") || !strings.HasSuffix(view.Problems[0], "This skill needs an Active saved copy in your library first.") {
		t.Fatalf("problem: %s", view.Problems[0])
	}
	// A library skill that is no longer there is refused when the pathway is saved, in the same words and with no storage error.
	gone := "library:" + strings.Repeat("f", 32)
	code, got = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Gone","enabled":true,"stages":[{"kind":"code","skills":["`+gone+`"]}]}`)
	if code != 422 || !strings.Contains(got, "That skill is no longer in your library.") || strings.Contains(got, "private skill") || strings.Contains(got, "sql") {
		t.Fatalf("a skill that is gone: %d %s", code, got)
	}
}

// startWithStages starts one pipeline with criteria and the given stages, and
// returns each stage's kind and the ids of the skills it holds, in order.
func startWithStages(t *testing.T, srv *httptest.Server, owner *http.Client, project, stages string) (id, key string, got [][]string, kinds []string) {
	t.Helper()
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Export","prompt":"Add the export endpoint. Do not merge.","criteria":["It exports."],"stages":` + stages + `}]}`
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("start: %d %s", code, raw)
	}
	var o struct {
		ID       string
		Sessions []struct {
			Key    string
			Stages []struct {
				Kind          string
				SkillGuidance []struct{ ID string }
			}
		}
	}
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	for _, stage := range o.Sessions[0].Stages {
		var ids []string
		for _, sk := range stage.SkillGuidance {
			ids = append(ids, sk.ID)
		}
		got, kinds = append(got, ids), append(kinds, stage.Kind)
	}
	return o.ID, o.Sessions[0].Key, got, kinds
}

func TestAVerifyPinReachesTheVerifyStage(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "verify-evidence", "Give evidence for every criterion.")
	if _, err := st.SaveSkillPreferencesFor(1, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "verify"}}}); err != nil {
		t.Fatal(err)
	}
	outcome, key, held, kinds := startWithStages(t, srv, owner, project, `[{"kind":"code"},{"kind":"pr"},{"kind":"merge"}]`)
	if len(kinds) != 4 || kinds[2] != "verify" || len(held[2]) != 1 || held[2][0] != id || len(held[0])+len(held[1])+len(held[3]) != 0 {
		t.Fatalf("the pin did not reach the verify stage only: %v %v", kinds, held)
	}
	if !stageSkillShown(t, st, outcome, key, 2, id) {
		t.Fatal("the verify stage's skill is not in its Skills panel")
	}
	crewSkill := stageLibrarySkill(t, st, "crew-verify", "Check it the crew's way.")
	if code, raw := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["`+crewSkill+`"]}`); code != 200 {
		t.Fatalf("crew: %d %s", code, raw)
	}
	_, _, held, kinds = startWithStages(t, srv, owner, project, `[{"kind":"code"},{"kind":"pr"},{"kind":"merge"}]`)
	if len(kinds) != 4 || kinds[2] != "verify" || len(held[2]) != 1 || held[2][0] != crewSkill {
		t.Fatalf("the crew's verify skill did not come before the pin: %v %v", kinds, held)
	}
}

func TestASkillIsCheckedWhenAPathwayOrCrewIsSaved(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	stages := func(skill string) string {
		return `{"name":"Checked","enabled":true,"stages":[{"kind":"code","skills":["` + skill + `"]}]}`
	}
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", stages("library:0123456789abcdef"))
	if code != 422 || !strings.Contains(raw, "The code stage's skill cannot be used: That skill is no longer in your library. Remove it from the stage.") {
		t.Fatalf("a missing skill was saved on a pathway: %d %s", code, raw)
	}
	code, raw = gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["builtin:no-such"]}`)
	if code != 422 || !strings.Contains(raw, "A verify skill cannot be used: That built-in skill is switched off or no longer exists.") {
		t.Fatalf("a missing verify skill was saved: %d %s", code, raw)
	}
	id := stageLibrarySkill(t, st, "audit-notes", "Note what you audited.")
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Checked","enabled":true,"stages":[{"kind":"code","skills":["`+id+`"],"skillNames":{"`+id+`":"forged"}}]}`)
	if code != 201 || !strings.Contains(raw, `"skillNames":{"`+id+`":"audit-notes"}`) {
		t.Fatalf("a good skill: %d %s", code, raw)
	}
	var saved struct{ ID string }
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatal(err)
	}
	it, err := st.LibraryItemFor(1, strings.TrimPrefix(id, "library:"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSkillStatusFor(1, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	code, raw = gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/pathways/"+saved.ID, "")
	if code != 200 || !strings.Contains(raw, `"skillNames":{"`+id+`":"audit-notes"}`) || !strings.Contains(raw, "the skill audit-notes in its code stage") {
		t.Fatalf("the problem does not name the archived skill: %d %s", code, raw)
	}
}

// A template is a saved plan: it starts exactly what it saved, so a pin made
// since does not reach it. The docs say so in the table of skill holders.
func TestATemplateStartsOnlyTheSkillsItSaved(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "review-pinned", "Review it closely.")
	outcome, _, _, _ := startWithStages(t, srv, owner, project, `[{"kind":"code"},{"kind":"review"}]`)
	started, err := st.GafferOutcomeFor(1, outcome)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateGafferOutcomeFor(1, outcome, started.Revision, func(o *store.GafferOutcome) bool {
		o.State, o.Sessions[0].State = "settled", "done"
		return true
	}); err != nil {
		t.Fatalf("settle: %v", err)
	}
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/templates", `{"requestId":"`+strings.Repeat("1", 32)+`","outcomeId":"`+outcome+`","name":"Export"}`)
	if code != 201 {
		t.Fatalf("save: %d %s", code, raw)
	}
	var tpl struct{ ID string }
	if err := json.Unmarshal([]byte(raw), &tpl); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveSkillPreferencesFor(1, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/templates/"+tpl.ID+"/launch", `{"requestId":"`+strings.Repeat("2", 32)+`","version":1,"projectId":"`+project+`","tool":"opencode","confirmed":true}`)
	if code != 201 && code != 200 {
		t.Fatalf("launch: %d %s", code, raw)
	}
	var o struct {
		Sessions []struct {
			Stages []struct {
				Kind          string
				SkillGuidance []struct{ ID string }
			}
		}
	}
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	for _, stage := range o.Sessions[0].Stages {
		if stage.Kind == "review" && len(stage.SkillGuidance) != 0 {
			t.Fatalf("a pin reached a template's review stage: %s", raw)
		}
	}
}

func archiveStoredSkill(t *testing.T, st *store.Store, id string) {
	t.Helper()
	it, err := st.LibraryItemFor(1, strings.TrimPrefix(id, "library:"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSkillStatusFor(1, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// Once a skill a saved pathway holds is archived, switching the pathway off or
// editing anything else on it still saves; only a skill newly added is
// checked, and a copy is a create, which checks every skill.
func TestOnlyANewlyAddedSkillIsCheckedWhenAPathwayIsEdited(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "audit-notes", "Note what you audited.")
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Checked","enabled":true,"stages":[{"kind":"code","skills":["`+id+`"]},{"kind":"pr"}]}`)
	if code != 201 {
		t.Fatalf("create: %d %s", code, raw)
	}
	var saved struct {
		ID        string
		UpdatedAt int64
	}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatal(err)
	}
	archiveStoredSkill(t, st, id)
	put := func(stages string, enabled bool) (int, string) {
		return gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/pathways/"+saved.ID,
			`{"name":"Checked","enabled":`+strconv.FormatBool(enabled)+`,"updatedAt":`+strconv.FormatInt(saved.UpdatedAt, 10)+`,"stages":`+stages+`}`)
	}
	code, raw = put(`[{"kind":"code","skills":["`+id+`"]},{"kind":"pr"}]`, false)
	if code != 200 || !strings.Contains(raw, `"skillNames":{"`+id+`":"audit-notes"}`) {
		t.Fatalf("switching a pathway off with an archived skill: %d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatal(err)
	}
	// The same skill on another stage is not newly added to the pathway.
	code, raw = put(`[{"kind":"code"},{"kind":"pr","skills":["`+id+`"]}]`, false)
	if code != 200 {
		t.Fatalf("moving a stored skill to another stage: %d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatal(err)
	}
	// A skill that is new is checked.
	code, raw = put(`[{"kind":"code","skills":["library:0123456789abcdef"]},{"kind":"pr","skills":["`+id+`"]}]`, false)
	if code != 422 || !strings.Contains(raw, "The code stage's skill cannot be used: That skill is no longer in your library. Remove it from the stage.") {
		t.Fatalf("a new missing skill was saved: %d %s", code, raw)
	}
	// A copy is a create: every skill is checked.
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Checked copy","enabled":false,"stages":[{"kind":"code"},{"kind":"pr","skills":["`+id+`"]}]}`)
	if code != 422 || !strings.Contains(raw, "The pr stage's skill cannot be used: ") {
		t.Fatalf("a copy holding an archived skill was saved: %d %s", code, raw)
	}
}

func TestAPathwaySkillsShapeIsJudgedBeforeAnySkillIsLoaded(t *testing.T) {
	_, srv, owner, _, _ := pathwayStart(t)
	for _, c := range []struct{ skills, want string }{
		{`["library:0123456789abcdef",""]`, "A stage's skills must each be named once."},
		{`["library:0123456789abcdef","library:0123456789abcdef"]`, "A stage's skills must each be named once."},
		{`["library:0123456789abcdef","library:0123456789abcdee","library:0123456789abcded"]`, "A stage can use up to 2 skills."},
	} {
		code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Shape","enabled":true,"stages":[{"kind":"code","skills":`+c.skills+`}]}`)
		if code != 422 || !strings.Contains(raw, c.want) {
			t.Fatalf("%s: %d %s", c.skills, code, raw)
		}
	}
	// A stage with neither a kind nor a name is still named in the sentence.
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", `{"name":"Shape","enabled":true,"stages":[{"kind":"","skills":["library:0123456789abcdef"]}]}`)
	if code != 422 || strings.Contains(raw, "The  stage") || !strings.Contains(raw, "The unnamed stage's skill cannot be used: ") {
		t.Fatalf("an unlabelled stage: %d %s", code, raw)
	}
}

func TestOnlyANewVerifySkillIsCheckedWhenTheCrewIsSaved(t *testing.T) {
	st, srv, owner, _, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "crew-verify", "Check it the crew's way.")
	if code, raw := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["`+id+`"]}`); code != 200 {
		t.Fatalf("crew: %d %s", code, raw)
	}
	archiveStoredSkill(t, st, id)
	if code, raw := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["`+id+`"],"balanceBelow":40}`); code != 200 {
		t.Fatalf("another crew setting with an archived verify skill: %d %s", code, raw)
	}
	code, raw := gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["`+id+`","builtin:no-such"]}`)
	if code != 422 || !strings.Contains(raw, "A verify skill cannot be used: That built-in skill is switched off or no longer exists.") {
		t.Fatalf("a new missing verify skill was saved: %d %s", code, raw)
	}
	code, raw = gafferClient(t, owner, srv, "PUT", "/api/v2/gaffer/crew", `{"verifySkills":["",""]}`)
	if code != 422 || strings.Contains(raw, "cannot be used") || !strings.Contains(raw, "Name each verify skill once.") {
		t.Fatalf("blank verify skills: %d %s", code, raw)
	}
}

func TestThePlanCheckListsEachStagesSkills(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "pinned-review", "Check the tenant boundary.")
	if _, err := st.SaveSkillPreferencesFor(1, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Export","prompt":"Add the export endpoint. Do not merge.","stages":[{"kind":"code"},{"kind":"review"}]}]}`
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", body)
	if code != 200 {
		t.Fatalf("check: %d %s", code, raw)
	}
	var got struct {
		Pipelines []struct {
			Title  string
			Stages []struct {
				Stage  string
				Skills []struct{ ID, Name string }
			}
		}
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Pipelines) != 1 || got.Pipelines[0].Title != "Export" || len(got.Pipelines[0].Stages) != 2 {
		t.Fatalf("the plan: %s", raw)
	}
	stages := got.Pipelines[0].Stages
	if stages[0].Stage != "code" || len(stages[0].Skills) != 0 || !strings.Contains(raw, `"skills":[]`) {
		t.Fatalf("the code stage holds skills, or its list is not empty: %s", raw)
	}
	if stages[1].Stage != "review" || len(stages[1].Skills) != 1 || stages[1].Skills[0].ID != id || stages[1].Skills[0].Name != "pinned-review" {
		t.Fatalf("the review stage does not list the pin: %s", raw)
	}
	code, raw = gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes", "")
	if code != 200 || strings.Contains(raw, `"objective"`) {
		t.Fatalf("the check saved an outcome: %d %s", code, raw)
	}
	// A plan the create route would refuse is refused the same way.
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", strings.Replace(body, `"confirmed":true`, `"confirmed":false`, 1))
	if code != 422 {
		t.Fatalf("an unconfirmed plan: %d %s", code, raw)
	}
}

func TestOutcomeCreateAndCheckAcceptPerStageSkillsAndPathwayOverrides(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	pinnedID := stageLibrarySkill(t, st, "pinned-review", "Check the tenant boundary.")
	extraID := stageLibrarySkill(t, st, "extra-code", "Write clear table-driven tests.")
	if _, err := st.SaveSkillPreferencesFor(1, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: pinnedID, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	// Standard stages: code gets explicit extraID, review explicitly clears pinnedID with skills:[].
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Export","prompt":"Add the export endpoint. Do not merge.","stages":[{"kind":"code","tool":"claude","model":"claude-sonnet-4-6","effort":"high","skills":["` + extraID + `"]},{"kind":"review","skills":[]}]}]}`
	code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", body)
	if code != 200 {
		t.Fatalf("check custom skills: %d %s", code, raw)
	}
	var checked struct {
		Pipelines []struct {
			Title  string
			Stages []struct {
				Stage  string
				Skills []struct{ ID, Name string }
			}
		}
	}
	if err := json.Unmarshal([]byte(raw), &checked); err != nil {
		t.Fatal(err)
	}
	if len(checked.Pipelines) != 1 || len(checked.Pipelines[0].Stages) != 2 {
		t.Fatalf("unexpected check shape: %s", raw)
	}
	if got := checked.Pipelines[0].Stages[0].Skills; len(got) != 1 || got[0].ID != extraID {
		t.Fatalf("code stage skills = %+v, want [%s]", got, extraID)
	}
	if got := checked.Pipelines[0].Stages[1].Skills; len(got) != 0 {
		t.Fatalf("review stage explicit empty skills should suppress pin, got %+v", got)
	}
	// Create persists the custom stage agent, model, effort and skills.
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("create with custom stage skills: %d %s", code, raw)
	}
	var created store.GafferOutcome
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	codeStage := created.Sessions[0].Stages[0]
	reviewStage := created.Sessions[0].Stages[1]
	if codeStage.Tool != "claude" || codeStage.Model != "claude-sonnet-4-6" || codeStage.Effort != "high" {
		t.Fatalf("code stage worker not persisted: %+v", codeStage)
	}
	if len(codeStage.SkillGuidance) != 1 || codeStage.SkillGuidance[0].ID != extraID {
		t.Fatalf("code stage guidance = %+v", codeStage.SkillGuidance)
	}
	if len(reviewStage.SkillGuidance) != 0 {
		t.Fatalf("review stage guidance should be empty, got %+v", reviewStage.SkillGuidance)
	}
	// Refusals: missing skill, duplicate skills, more than 3 skills.
	badSkill := `{"objective":"Tidy.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Bad","prompt":"Work.","stages":[{"kind":"code","skills":["builtin:no-such"]}]}]}`
	if code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", badSkill); code != 422 || !strings.Contains(raw, "cannot be used") {
		t.Fatalf("missing skill should be 422: %d %s", code, raw)
	}
	dupSkill := `{"objective":"Tidy.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Dup","prompt":"Work.","stages":[{"kind":"code","skills":["` + extraID + `","` + extraID + `"]}]}]}`
	if code, raw := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", dupSkill); code != 422 || !strings.Contains(raw, "distinct skills") {
		t.Fatalf("duplicate skills should be 422: %d %s", code, raw)
	}

	// Pathway mode with per-stage worker and skill overrides.
	pwBody := `{"name":"Customisable","enabled":true,"stages":[{"kind":"code","tier":"standard","skills":["` + extraID + `"]},{"kind":"review","tier":"heavy"}]}`
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/pathways", pwBody)
	if code != 201 {
		t.Fatalf("create pathway: %d %s", code, raw)
	}
	var pw struct{ ID string }
	if err := json.Unmarshal([]byte(raw), &pw); err != nil {
		t.Fatal(err)
	}
	pwOutcome := `{"objective":"Pathway override.","pathway":"` + pw.ID + `","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Overridden","prompt":"Do the work.","stageOverrides":[{"index":0,"tool":"codex","model":"gpt-5","effort":"medium","skills":[]},{"index":1,"skills":["` + extraID + `"]}]}]}`
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/check", pwOutcome)
	if code != 200 {
		t.Fatalf("check pathway overrides: %d %s", code, raw)
	}
	checked.Pipelines = nil
	if err := json.Unmarshal([]byte(raw), &checked); err != nil {
		t.Fatal(err)
	}
	if len(checked.Pipelines[0].Stages[0].Skills) != 0 {
		t.Fatalf("pathway stage 0 skills should be cleared, got %+v", checked.Pipelines[0].Stages[0].Skills)
	}
	if got := checked.Pipelines[0].Stages[1].Skills; len(got) != 1 || got[0].ID != extraID {
		t.Fatalf("pathway stage 1 skills = %+v, want [%s]", got, extraID)
	}
	code, raw = gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", pwOutcome)
	if code != 201 {
		t.Fatalf("create pathway overrides: %d %s", code, raw)
	}
	created = store.GafferOutcome{}
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	st0, st1 := created.Sessions[0].Stages[0], created.Sessions[0].Stages[1]
	if st0.Tool != "codex" || st0.Model != "gpt-5" || st0.Effort != "medium" || len(st0.SkillGuidance) != 0 {
		t.Fatalf("pathway stage 0 override not saved: %+v", st0)
	}
	if len(st1.SkillGuidance) != 1 || st1.SkillGuidance[0].ID != extraID {
		t.Fatalf("pathway stage 1 skill override not saved: %+v", st1)
	}
}
