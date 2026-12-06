package api

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

func TestSkillPreferencesRoundTripValidationAndStale(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("pinnable", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: pinnable\ndescription: about pinnable\n---\nDo it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) == 0 {
		t.Fatal(items, err)
	}
	id := "library:" + items[0].ID

	path := "/api/v2/profile/skill-preferences"
	code, out, raw := f.do(t, f.cookie, "GET", path, nil)
	if code != 200 || out["version"] != float64(0) {
		t.Fatal("get", code, raw)
	}
	body := map[string]any{"version": 0, "pins": []map[string]any{{"skillId": id, "stage": "code", "scenario": "bugfix"}}}
	code, out, raw = f.do(t, f.cookie, "PUT", path, body)
	if code != 200 || out["version"] != float64(1) || len(out["pins"].([]any)) != 1 {
		t.Fatal("put", code, raw)
	}
	code, _, raw = f.do(t, f.cookie, "PUT", path, body)
	if code != 409 || !strings.Contains(raw, "changed") {
		t.Fatal("stale put", code, raw)
	}
	for _, bad := range []map[string]any{
		{"skillId": id, "stage": "deploy"},
		{"skillId": ""},
		{"skillId": "library:missing"},
		{"skillId": "builtin:code"},
	} {
		code, _, raw = f.do(t, f.cookie, "PUT", path, map[string]any{"version": 1, "pins": []map[string]any{bad}})
		if code != 400 && code != 422 {
			t.Fatalf("bad pin accepted %v: %d %s", bad, code, raw)
		}
	}
}

func TestADeadPinDoesNotBlockSavingAndIsDropped(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	for _, name := range []string{"alpha", "beta"} {
		base := ""
		if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite(name, skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: about " + name + "\n---\nDo it.\n")}, &base)); err != nil {
			t.Fatal(err)
		}
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	a, b := items[0], items[1]
	path := "/api/v2/profile/skill-preferences"
	pinA := map[string]any{"skillId": "library:" + a.ID, "stage": "code"}
	pinB := map[string]any{"skillId": "library:" + b.ID, "stage": "review"}
	code, first, raw := f.do(t, f.cookie, "PUT", path, map[string]any{"version": 0, "pins": []map[string]any{pinA}})
	if code != 200 {
		t.Fatalf("first save: %d %s", code, raw)
	}
	if err := f.st.SetSkillStatusFor(f.uid, []string{a.ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "PUT", path, map[string]any{"version": first["version"], "pins": []map[string]any{pinA, pinB}})
	if pins, _ := out["pins"].([]any); code != 200 || len(pins) != 1 || pins[0].(map[string]any)["skillId"] != "library:"+b.ID {
		t.Fatalf("save with a dead pin: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "PUT", path, map[string]any{"version": out["version"], "pins": []map[string]any{pinB, pinA}}); code != 422 {
		t.Fatalf("a new pin for an Archived skill: %d %s", code, raw)
	}
	if code, _, raw = f.do(t, f.cookie, "PUT", path, map[string]any{"version": first["version"], "pins": []map[string]any{pinB}}); code != 409 {
		t.Fatalf("a stale form: %d %s", code, raw)
	}
}

func storeWrite(name string, file skillbundle.ContentFile, base *string) store.PrivateSkillWrite {
	return store.PrivateSkillWrite{RequestID: hex.EncodeToString([]byte(name + strings.Repeat("-", 16)))[:32], ExpectedBase: base, Name: name, Files: []skillbundle.ContentFile{file}}
}

func TestFactoryApprovalAddsOnlyPinnedSkills(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("favourite", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: favourite\ndescription: about favourite\n---\nDo it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) == 0 {
		t.Fatal(items, err)
	}
	id := "library:" + items[0].ID
	sessions := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Stages: []gaffer.OutcomeStageInput{{Kind: "code"}}}}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{})
	if len(sessions[0].Stages[0].Skills) != 0 {
		t.Fatalf("a skill was added with no preference: %+v", sessions[0].Stages[0].Skills)
	}
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "code"}}}); err != nil {
		t.Fatal(err)
	}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{})
	if len(sessions[0].Stages[0].Skills) != 1 || sessions[0].Stages[0].Skills[0].ID != id || sessions[0].Stages[0].Skills[0].State != "selected" {
		t.Fatalf("pin not added: %+v", sessions[0].Stages[0].Skills)
	}
}

// The person's verify skills reach the verify stage a pipeline with criteria is given, and only a verify stage that
// chose none: its pipeline's or pathway's own choice comes first, and a pipeline without criteria gets no verify stage.
func TestTheCrewsVerifySkillsReachAVerifyStageThatChoseNone(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("checker", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: checker\ndescription: about checker\n---\nCheck it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) == 0 {
		t.Fatal(items, err)
	}
	id := "library:" + items[0].ID
	if code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/gaffer/crew", map[string]any{"verifySkills": []string{id, id}}); code != 400 && code != 422 {
		t.Fatal("a skill named twice was saved", code, raw)
	}
	if code, out, raw := f.do(t, f.cookie, "PUT", "/api/v2/gaffer/crew", map[string]any{"verifySkills": []string{id}}); code != 200 || len(out["crew"].(map[string]any)["verifySkills"].([]any)) != 1 {
		t.Fatal("verify skills not saved", code, raw)
	}
	own := skillbuddy.Skill{ID: "builtin:own", Name: "own", State: "selected"}
	sessions := []gaffer.OutcomeSession{
		{Title: "Export", Prompt: "Add the export endpoint.", Criteria: []string{"It exports."}, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}, {Kind: "pr"}, {Kind: "merge"}}},
		{Title: "Chosen", Prompt: "Add the import endpoint.", Criteria: []string{"It imports."}, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}, {Kind: "verify", Skills: []skillbuddy.Skill{own}}}},
		{Title: "Plain", Prompt: "Tidy the docs.", Stages: []gaffer.OutcomeStageInput{{Kind: "code"}}},
	}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{})
	if got := sessions[0].Stages; len(got) != 4 || got[2].Kind != "verify" || len(got[2].Skills) != 1 || got[2].Skills[0].ID != id || got[2].Skills[0].State != "selected" || len(got[0].Skills) != 0 {
		t.Fatalf("the crew's verify skill did not reach the verify stage: %+v", got)
	}
	if got := sessions[1].Stages[1].Skills; len(got) != 1 || got[0].ID != own.ID {
		t.Fatalf("a verify stage's own skill was replaced: %+v", got)
	}
	if len(sessions[2].Stages) != 1 {
		t.Fatalf("a pipeline without criteria was given a verify stage: %+v", sessions[2].Stages)
	}
}

// A pin whose skill was archived still stands, so a chat recommendation must say it was skipped rather than pick
// nothing and leave the person guessing.
func TestChatRecommendationWarnsAboutASkippedPin(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	base := ""
	if _, err := f.st.SaveLibraryContentFor(f.uid, "", storeWrite("pinned", skillbundle.ContentFile{Path: "SKILL.md", Data: []byte("---\nname: pinned\ndescription: about pinned\n---\nDo it.\n")}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) == 0 {
		t.Fatal(items, err)
	}
	id := "library:" + items[0].ID
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "code"}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetSkillStatusFor(f.uid, []string{items[0].ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{
		ID: strings.Repeat("e", 32), Objective: "Fix the bug",
		Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix", Prompt: "Fix the bug", Stages: []store.GafferOutcomeStage{{Kind: "code"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0})
	if code != 200 {
		t.Fatalf("recommend %d %s", code, raw)
	}
	warnings, _ := out["warnings"].([]any)
	found := false
	for _, w := range warnings {
		if s, ok := w.(string); ok && strings.Contains(s, id) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no skipped-pin warning: %s", raw)
	}
}

func TestAPinRefusalGivesTheLoadsOwnReason(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	id := stageLibrarySkill(t, f.st, "shelved-pin", "Do it.")
	archiveLibrarySkill(t, f, id)
	code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/profile/skill-preferences", map[string]any{"version": 0, "pins": []map[string]any{{"skillId": id, "stage": "code"}}})
	if code != 422 || !strings.Contains(raw, "This skill needs an Active saved copy in your library first.") {
		t.Fatalf("pin of an archived skill: %d %s", code, raw)
	}
	code, _, raw = f.do(t, f.cookie, "PUT", "/api/v2/profile/skill-preferences", map[string]any{"version": 0, "pins": []map[string]any{{"skillId": "builtin:code", "stage": "code"}}})
	if code != 422 || !strings.Contains(raw, "A pinned skill must be an Active skill in your library.") {
		t.Fatalf("pin of a built-in skill: %d %s", code, raw)
	}
}
