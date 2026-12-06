package api

import (
	"encoding/json"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"slices"
	"strings"
	"testing"
)

func TestSkillBuddySessionOwnershipAndReceipts(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review security authentication"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	id := session["id"].(string)
	code, out, body := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"sessionId": id})
	if code != 200 || len(out["skills"].([]any)) == 0 {
		t.Fatalf("recommend %d %s", code, body)
	}
	for _, v := range out["skills"].([]any) {
		if v.(map[string]any)["instructions"] != nil {
			t.Fatal("eager instruction disclosure")
		}
	}
	code, out, body = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": id, "skillId": "builtin:review", "action": "drafted"})
	if code != 200 || !strings.Contains(out["text"].(string), "grants no additional permissions") {
		t.Fatalf("choose %d %s", code, body)
	}
	for range 2 {
		f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"sessionId": id})
	}
	rows, err := f.st.SkillBuddyRecordsFor(f.uid, "session:"+id)
	if err != nil {
		t.Fatal(err)
	}
	chosen := 0
	for _, r := range rows {
		if r.Skill.ID == "builtin:review" && r.Skill.State == "drafted" {
			chosen++
		}
	}
	if chosen != 1 {
		t.Fatalf("refresh lost or duplicated choice: %+v", rows)
	}
	code, _, _ = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": terminalbroker.ID(), "skillId": "builtin:review", "action": "drafted"})
	if code != 404 {
		t.Fatalf("unknown session %d", code)
	}
	code, _, _ = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": id, "skillId": "community:any", "action": "drafted"})
	if code != 400 {
		t.Fatalf("community executed %d", code)
	}
	// A saved skill too long for the composer says so when reviewed, and a
	// missing one is reported plainly rather than as a storage error.
	base := ""
	if _, err = f.st.SaveLibraryContentFor(f.uid, "", store.PrivateSkillWrite{RequestID: strings.Repeat("c", 32), ExpectedBase: &base, Name: "long", Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: long\ndescription: Long\n---\n" + strings.Repeat("x", 3000))}}}); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) != 1 {
		t.Fatalf("library %v %+v", err, items)
	}
	code, out, body = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": id, "skillId": "library:" + items[0].ID, "action": "inspect"})
	if code != 200 || out["tooLong"] != true {
		t.Fatalf("long skill inspect %d %s", code, body)
	}
	code, _, body = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": id, "skillId": "library:gone", "action": "inspect"})
	if code != 404 || strings.Contains(body, "private skill") || !strings.Contains(body, "no longer in your library") {
		t.Fatalf("missing skill %d %s", code, body)
	}
}

func TestSkillBuddyAdminOverridesAreScopedAndRevisionChecked(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	// The launch fixture's owner can maintain the instance defaults.
	code, out, body := f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	if code != 200 {
		t.Fatalf("admin read %d %s", code, body)
	}
	sk := skillbuddy.Builtins()[0]
	sk.Instructions = "Use the team's planning checklist."
	version := out["version"]
	code, _, body = f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": version, "skill": sk})
	if code != 200 {
		t.Fatalf("save %d %s", code, body)
	}
	got, _, err := f.srv.s.buddySystem()
	if err != nil || got[0].Instructions != sk.Instructions || got[0].Revision == "1" {
		t.Fatalf("override %+v %v", got, err)
	}
	if skillbuddy.Builtins()[0].Instructions == sk.Instructions {
		t.Fatal("repo default changed")
	}
	code, _, _ = f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": version, "skill": sk})
	if code != 409 {
		t.Fatalf("stale write %d", code)
	}
	if err = f.st.UpdateUserRole(f.uid, "member"); err != nil {
		t.Fatal(err)
	}
	code, _, _ = f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	if code != 403 {
		t.Fatalf("member admin read %d", code)
	}
}

func TestSkillBuddyMCPProgressiveLoadingAndAccountIsolation(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	access := mcpAccess{User: store.User{ID: f.uid, Role: "owner"}}
	out, err := f.srv.s.executeMCPBuddy(access, "reet_recommend_skills", map[string]any{"task": "Review authentication security", "stage": "review"})
	if err != nil {
		t.Fatal(err)
	}
	for _, sk := range out["skills"].([]skillbuddy.Skill) {
		if sk.Instructions != "" {
			t.Fatal("recommendations loaded instructions")
		}
	}
	out, err = f.srv.s.executeMCPBuddy(access, "reet_load_skill", map[string]any{"id": "builtin:review"})
	if err != nil || out["guidance"] == "" {
		t.Fatalf("load %v %v", out, err)
	}
	if _, err = f.srv.s.executeMCPBuddy(access, "reet_load_skill", map[string]any{"id": "library:foreign"}); err == nil {
		t.Fatal("foreign content loaded")
	}
	access.User.Role = "viewer"
	if _, err = f.srv.s.executeMCPBuddy(access, "reet_load_skill", map[string]any{"id": "builtin:review"}); err == nil {
		t.Fatal("viewer loaded skill")
	}
}

// A saved skill the load refuses (here, over 12,000 bytes) is recommended with
// the reason, on the page and over MCP, and one that loads carries none.
func TestRecommendationsSayWhyASavedSkillCannotBeLoaded(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	base := ""
	for i, c := range []struct {
		name string
		size int
	}{{"review-authentication-security-bugs-small", 500}, {"review-authentication-security-bugs-big", 13000}} {
		w := store.PrivateSkillWrite{RequestID: strings.Repeat(string(rune('d'+i)), 32), ExpectedBase: &base, Name: c.name, Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: " + c.name + "\ndescription: Checks a change\n---\n" + strings.Repeat("x", c.size))}}}
		if _, err := f.st.SaveLibraryContentFor(f.uid, "", w); err != nil {
			t.Fatal(err)
		}
	}
	reasons := func(skills []map[string]any) map[string]string {
		out := map[string]string{}
		for _, sk := range skills {
			if name, _ := sk["name"].(string); strings.HasPrefix(name, "review-authentication-security-bugs-") {
				out[strings.TrimPrefix(name, "review-authentication-security-bugs-")], _ = sk["cannotLoad"].(string)
			}
		}
		return out
	}
	check := func(where string, got map[string]string) {
		t.Helper()
		if len(got) != 2 || got["small"] != "" || !strings.Contains(got["big"], "too large for inline guidance") {
			t.Fatalf("%s: reasons %v, want only the big one refused as too large", where, got)
		}
	}

	access := mcpAccess{User: store.User{ID: f.uid, Role: "owner"}}
	out, err := f.srv.s.executeMCPBuddy(access, "reet_recommend_skills", map[string]any{"task": "Review authentication security", "stage": "review"})
	if err != nil {
		t.Fatal(err)
	}
	var viaMCP []map[string]any
	for _, sk := range out["skills"].([]skillbuddy.Skill) {
		viaMCP = append(viaMCP, map[string]any{"name": sk.Name, "cannotLoad": sk.CannotLoad})
	}
	check("mcp", reasons(viaMCP))

	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review authentication security"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	code, page, body := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"sessionId": session["id"].(string)})
	if code != 200 {
		t.Fatalf("recommend %d %s", code, body)
	}
	var viaPage []map[string]any
	for _, sk := range page["skills"].([]any) {
		viaPage = append(viaPage, sk.(map[string]any))
	}
	check("page", reasons(viaPage))
}

// A shelf id from reet_list_skills, or an unknown one, is not "a community
// skill to add": the note says which ids a load takes.
func TestSkillLoadSaysWhichIdsItTakes(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	access := mcpAccess{User: store.User{ID: f.uid, Role: "owner"}}
	for id, want := range map[string]string{
		"local/ponytail-help":       "reet_recommend_skills gives",
		"no-such-skill":             "reet_recommend_skills gives",
		"builtin:upstream-ponytail": "That built-in skill is switched off or no longer exists.",
		"community:upstream":        "Add community skills",
	} {
		_, err := f.srv.s.executeMCPBuddy(access, "reet_load_skill", map[string]any{"id": id})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want a note with %q", id, err, want)
		}
	}
}

func TestSkillBuddyFutureStagePinsReviewedGuidanceAndRefusesADoneStage(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: strings.Repeat("b", 32), Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": "builtin:review", "action": "selected", "revision": "1"}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body)
	if code != 200 {
		t.Fatalf("select %d %s", code, raw)
	}
	o, err = f.st.GafferOutcomeFor(f.uid, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected := o.Sessions[0].Stages[1].SkillGuidance
	if len(selected) != 1 || selected[0].Revision != "1" || selected[0].Instructions == "" {
		t.Fatalf("not pinned: %+v", selected)
	}
	// A later system edit cannot rewrite the snapshot already selected.
	changed := reviewBuiltin()
	changed.Instructions = "Different future guidance."
	changed.Revision = "2"
	config, _ := json.Marshal(buddySystemConfig{Version: 1, Overrides: []skillbuddy.Skill{changed}})
	if err = f.st.SetSetting(buddySystemKey, string(config)); err != nil {
		t.Fatal(err)
	}
	code, _, _ = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body)
	if code != 409 {
		t.Fatalf("changed preview accepted %d", code)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if o.Sessions[0].Stages[1].SkillGuidance[0].Instructions != selected[0].Instructions {
		t.Fatal("selected guidance changed")
	}
	changed.Disabled = true
	config, _ = json.Marshal(buddySystemConfig{Version: 2, Overrides: []skillbuddy.Skill{changed}})
	if err = f.st.SetSetting(buddySystemKey, string(config)); err != nil {
		t.Fatal(err)
	}
	body["action"] = "dismissed"
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body)
	if code != 200 {
		t.Fatalf("disabled selection could not be removed: %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if len(o.Sessions[0].Stages[1].SkillGuidance) != 0 {
		t.Fatal("removed guidance retained")
	}
	// The stage in hand takes a skill for its next start while it is not done; a done stage does not.
	body["stage"] = 0
	body["skillId"] = "builtin:code"
	body["revision"] = "1"
	body["action"] = "selected"
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body)
	if code != 200 {
		t.Fatalf("the stage in hand refused a skill for its next start: %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if _, err = f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.Sessions[0].Stages[0].State = "done"; return true }); err != nil {
		t.Fatal(err)
	}
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body)
	if code != 409 || !strings.Contains(raw, "This stage is done, so its skills cannot be changed.") {
		t.Fatalf("a done stage rewritten %d %s", code, raw)
	}
}

func reviewBuiltin() skillbuddy.Skill {
	for _, sk := range skillbuddy.Builtins() {
		if sk.ID == "builtin:review" {
			return sk
		}
	}
	panic("missing review skill")
}

func TestImpeccableDistillInSessionAndFactory(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{
		"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Home page",
	}))
	if code != 200 {
		t.Fatalf("create session %d %s", code, raw)
	}
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{
		ID: strings.Repeat("d", 32), Objective: "Remove duplicate actions from the home page",
		Sessions: []store.GafferOutcomeSession{{
			Key: "a", Title: "Home page", Prompt: "Improve the empty state",
			Stages: []store.GafferOutcomeStage{{Kind: "plan"}, {Kind: "design"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const skillID = "builtin:impeccable-distill"
	for _, tc := range []struct {
		name, action string
		context      map[string]any
	}{
		{"session", "drafted", map[string]any{"sessionId": session["id"], "task": "Remove duplicate actions"}},
		{"factory", "selected", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, result, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", tc.context)
			if code != 200 {
				t.Fatalf("recommend %d %s", code, raw)
			}
			for _, item := range result["skills"].([]any) {
				sk := item.(map[string]any)
				if sk["id"] == skillID {
					tc.context["revision"] = sk["revision"]
					break
				}
			}
			if tc.context["revision"] == nil {
				t.Fatalf("missing %s: %s", skillID, raw)
			}
			tc.context["skillId"] = skillID
			tc.context["action"] = tc.action
			code, result, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", tc.context)
			if code != 200 || !strings.Contains(result["text"].(string), "Consolidate where possible") {
				t.Fatalf("choose %d %s", code, raw)
			}
		})
	}
	saved, err := f.st.GafferOutcomeFor(f.uid, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	pinned := saved.Sessions[0].Stages[1].SkillGuidance
	if len(pinned) != 1 || pinned[0].ID != skillID || pinned[0].Instructions == "" {
		t.Fatalf("guidance was not pinned: %+v", pinned)
	}
}

func TestSkillBuddyRanksACustomStageByItsPrompt(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: strings.Repeat("d", 32), Objective: "Ship", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Work", Prompt: "Do the work", PathwayID: "pw1", PathwayName: "Careful", Stages: []store.GafferOutcomeStage{{Kind: "code", State: "running"}, {Kind: "custom", Name: "Audit", Prompt: "Check security and authentication for holes."}}}}})
	if err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
	skills, _ := out["skills"].([]any)
	if code != 200 || len(skills) == 0 || out["stage"] != "" {
		t.Fatalf("recommend %d %s", code, raw)
	}
	at := map[string]int{}
	for i, v := range skills {
		at[v.(map[string]any)["id"].(string)] = i + 1
	}
	if at["builtin:upstream-security-diff"] == 0 || at["builtin:upstream-ponytail"] != 0 && at["builtin:upstream-security-diff"] > at["builtin:upstream-ponytail"] {
		t.Fatalf("a security stage did not rank the security skill above an unrelated one: %s", raw)
	}
}

// A chat's composer sends its whole draft as the task, guidance already added
// included. That guidance is not the person's task, and stays out of matching
// even after the skill it came from was changed.
func TestGuidanceAlreadyInTheDraftDoesNotSteerSuggestions(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review security"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	suggested := func(task string) []string {
		t.Helper()
		code, out, body := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"sessionId": session["id"], "task": task})
		if code != 200 {
			t.Fatalf("recommend %d %s", code, body)
		}
		ids := []string{}
		for _, v := range out["skills"].([]any) {
			if id := v.(map[string]any)["id"].(string); id != "builtin:code" {
				ids = append(ids, id)
			}
		}
		return ids
	}
	before := suggested("tidy the notes")
	if len(before) == 0 {
		t.Fatal("nothing suggested for the task")
	}
	code, out, body := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": session["id"], "skillId": "builtin:code", "action": "inspect"})
	if code != 200 {
		t.Fatalf("inspect %d %s", code, body)
	}
	revision := out["skill"].(map[string]any)["revision"]
	code, out, body = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": session["id"], "skillId": "builtin:code", "action": "drafted", "revision": revision})
	if code != 200 {
		t.Fatalf("draft %d %s", code, body)
	}
	drafted := out["text"].(string)
	var sk skillbuddy.Skill
	for _, b := range skillbuddy.Builtins() {
		if b.ID == "builtin:code" {
			sk = b
		}
	}
	sk.Instructions = "Plan the database migration, design the API and test accessibility."
	_, admin, _ := f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	if code, _, body = f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": admin["version"], "skill": sk}); code != 200 {
		t.Fatalf("change the skill %d %s", code, body)
	}
	if strings.Contains(drafted, sk.Instructions) {
		t.Fatal("the draft holds the new text; this test needs the old one")
	}
	after := suggested("tidy the notes\n\n" + drafted)
	if strings.Join(after, ",") != strings.Join(before, ",") {
		t.Fatalf("guidance in the draft steered the suggestions: %v, then %v", before, after)
	}
}

func TestASessionCanAddASkillAgainAfterItsGuidanceChanges(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review security"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	choose := func(action, revision string) (int, map[string]any) {
		code, out, _ := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": session["id"], "skillId": "builtin:review", "action": action, "revision": revision})
		return code, out
	}
	code, out := choose("inspect", "")
	if code != 200 {
		t.Fatalf("first inspect %d %v", code, out)
	}
	old := out["skill"].(map[string]any)["revision"].(string)
	if out["changed"] == true {
		t.Fatalf("an unchosen skill reads as changed: %v", out)
	}
	if code, out = choose("drafted", old); code != 200 {
		t.Fatalf("draft %d %v", code, out)
	}
	// Nothing has changed yet: the receipt and the library agree.
	if code, out = choose("inspect", ""); code != 200 || out["changed"] == true {
		t.Fatalf("an unchanged draft reads as changed %d %v", code, out)
	}
	var sk skillbuddy.Skill
	for _, b := range skillbuddy.Builtins() {
		if b.ID == "builtin:review" {
			sk = b
		}
	}
	sk.Instructions = "NEW ADMIN TEXT for review."
	_, admin, _ := f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	if code, _, body = f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": admin["version"], "skill": sk}); code != 200 {
		t.Fatalf("change the skill %d %s", code, body)
	}
	code, out = choose("inspect", "")
	skill, _ := out["skill"].(map[string]any)
	if code != 200 || out["changed"] != true || skill["revision"] == old || !strings.Contains(out["text"].(string), "NEW ADMIN TEXT") {
		t.Fatalf("inspect %d %v", code, out)
	}
	if code, out = choose("drafted", skill["revision"].(string)); code != 200 {
		t.Fatalf("add again %d %v", code, out)
	}
	if !strings.Contains(out["text"].(string), "NEW ADMIN TEXT") {
		t.Fatalf("adding again gave the old text: %v", out)
	}
	if code, out = choose("inspect", ""); code != 200 || out["changed"] == true {
		t.Fatalf("after adding again it still reads as changed %d %v", code, out)
	}
	if code, out = choose("dismissed", ""); code != 200 {
		t.Fatalf("remove %d %v", code, out)
	}
}

func TestReferencesForNamesOnlyAPersonalSkillWithANativeRow(t *testing.T) {
	rows := []SessionSkill{{Name: "Long", Native: true, Invocation: "Use the Long skill.", LibraryItem: "1"}, {Name: "other", LibraryItem: "2"},
		{Name: "same", Native: true, Invocation: "Use the repo's same skill."}}
	skills := []skillbuddy.Skill{{ID: "library:1", Name: "long", Source: "personal"}, {ID: "library:2", Name: "other", Source: "personal"},
		{ID: "builtin:x", Name: "Long", Source: "builtin"}, {ID: "library:3", Name: "same", Source: "personal"}}
	referencesFor(rows, skills)
	// The project's own skill of the same name has no library item, so the
	// library skill is not named by it.
	if skills[0].Reference != "Use the Long skill." || skills[1].Reference != "" || skills[2].Reference != "" || skills[3].Reference != "" {
		t.Fatalf("%+v", skills)
	}
}

func TestATooLongSkillNotOnTheMachineIsRefusedByName(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Long skill"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	base := ""
	text := "---\nname: long\ndescription: about long\n---\n" + strings.Repeat("Do it carefully.\n", 180)
	if len(text) < 3000 {
		t.Fatalf("fixture too short: %d", len(text))
	}
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("long", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte(text)}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) != 1 {
		t.Fatalf("library %v %v", items, err)
	}
	id := "library:" + items[0].ID
	choose := func(action string, extra map[string]any) (int, map[string]any, string) {
		in := map[string]any{"sessionId": session["id"], "skillId": id, "action": action}
		for k, v := range extra {
			in[k] = v
		}
		return f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", in)
	}
	code, out, body := choose("inspect", nil)
	if code != 200 || out["tooLong"] != true {
		t.Fatalf("inspect %d %s", code, body)
	}
	skill := out["skill"].(map[string]any)
	if _, has := skill["reference"]; has || skill["files"] != float64(1) {
		t.Fatalf("a skill the machine lacks has a reference or the wrong file count: %v", skill)
	}
	if code, _, body = choose("drafted", map[string]any{"reference": true}); code != 409 || !strings.Contains(body, "This skill is not on this session's machine for this agent.") {
		t.Fatalf("reference %d %s", code, body)
	}
	if code, _, body = choose("drafted", nil); code != 400 {
		t.Fatalf("plain %d %s", code, body)
	}
}

func TestSkillsUsedInAProjectLeadItsNextSession(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	project, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	start := func(extra map[string]any) string {
		t.Helper()
		body := map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Plain work"}
		for k, v := range extra {
			body[k] = v
		}
		code, session, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), body))
		if code != 200 {
			t.Fatalf("create %d %s", code, raw)
		}
		return session["id"].(string)
	}
	base := ""
	if _, err = f.st.SaveLibraryContentFor(f.uid, "", store.PrivateSkillWrite{RequestID: strings.Repeat("d", 32), ExpectedBase: &base, Name: "house-style", Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: house-style\ndescription: House style\n---\nKeep to it.")}}}); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) != 1 {
		t.Fatalf("library %v %+v", err, items)
	}
	used := "library:" + items[0].ID
	first := start(map[string]any{"projectId": project.ID})
	if err = f.st.RecordSkillBuddyFor(f.uid, "session:"+first, first, "", skillbuddy.Skill{ID: used, Name: "house-style", Source: "personal", State: "drafted"}); err != nil {
		t.Fatal(err)
	}
	ids := func(session string) (got []string, reasons map[string]string) {
		t.Helper()
		code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"sessionId": session})
		if code != 200 {
			t.Fatalf("recommend %d %s", code, raw)
		}
		reasons = map[string]string{}
		for _, v := range out["skills"].([]any) {
			m := v.(map[string]any)
			got = append(got, m["id"].(string))
			reasons[m["id"].(string)], _ = m["reason"].(string)
		}
		if len(got) > 4 {
			t.Fatalf("more than four: %v", got)
		}
		return
	}
	second := start(map[string]any{"projectId": project.ID})
	got, reasons := ids(second)
	if len(got) == 0 || got[0] != used || reasons[used] != "Used in this project before." {
		t.Fatalf("project skill not first: %v %v", got, reasons)
	}
	if got, _ = ids(start(nil)); slices.Contains(got, used) {
		t.Fatalf("a session outside the project was led by it: %v", got)
	}
}

func TestADisabledSystemSkillSaysItIsSwitchedOff(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, session, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Review security"}))
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	var sk skillbuddy.Skill
	for _, b := range skillbuddy.Builtins() {
		if b.ID == "builtin:review" {
			sk = b
		}
	}
	sk.Disabled = true
	_, admin, _ := f.do(t, f.cookie, "GET", "/api/v2/admin/system-skills", nil)
	if code, _, body = f.do(t, f.cookie, "PUT", "/api/v2/admin/system-skills", map[string]any{"version": admin["version"], "skill": sk}); code != 200 {
		t.Fatalf("switch off %d %s", code, body)
	}
	code, _, body = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"sessionId": session["id"], "skillId": "builtin:review", "action": "inspect"})
	if code != 400 || !strings.Contains(body, "An administrator switched this system skill off.") {
		t.Fatalf("inspect a switched-off skill %d %s", code, body)
	}
}
