package api

import (
	"encoding/hex"
	"strings"
	"testing"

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
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions)
	if len(sessions[0].Stages[0].Skills) != 0 {
		t.Fatalf("a skill was added with no preference: %+v", sessions[0].Stages[0].Skills)
	}
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "code"}}}); err != nil {
		t.Fatal(err)
	}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions)
	if len(sessions[0].Stages[0].Skills) != 1 || sessions[0].Stages[0].Skills[0].ID != id || sessions[0].Stages[0].Skills[0].State != "selected" {
		t.Fatalf("pin not added: %+v", sessions[0].Stages[0].Skills)
	}
}
