package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
)

// stageLibrarySkill saves a personal skill with the given body and returns the
// id a stage loads it by.
func stageLibrarySkill(t *testing.T, st *store.Store, name, body string) string {
	t.Helper()
	base := ""
	text := "---\nname: " + name + "\ndescription: about " + name + "\n---\n" + body + "\n"
	if _, err := st.SaveLibraryContentFor(1, "", storeWrite(name, skillbundle.ContentFile{Path: "SKILL.md", Data: []byte(text)}, &base)); err != nil {
		t.Fatal(err)
	}
	items, err := st.LibraryFor(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Name == name {
			return "library:" + it.ID
		}
	}
	t.Fatalf("skill %q was not saved", name)
	return ""
}

// recommendationRow is the row for a skill in a stage's recommendations answer.
func recommendationRow(t *testing.T, raw, id string) (state string, editable bool, found bool) {
	t.Helper()
	var got struct {
		Skills []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"skills"`
		Editable bool `json:"editable"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	for _, sk := range got.Skills {
		if sk.ID == id {
			return sk.State, got.Editable, true
		}
	}
	return "", got.Editable, false
}

func TestSkillsAttachedAtApprovalLeaveReceipts(t *testing.T) {
	st, srv, owner, project, _ := pathwayStart(t)
	id := stageLibrarySkill(t, st, "pinned-review", "Check the tenant boundary.")
	if _, err := st.SaveSkillPreferencesFor(1, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: id, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	body := `{"objective":"Tidy the logs.","projectId":"` + project + `","tool":"opencode","maxReviews":8,"hours":24,"confirmed":true,"sessions":[{"title":"Logs","prompt":"Tidy the logs. Do not merge.","stages":[{"kind":"code"},{"kind":"review"},{"kind":"pr"}]}]}`
	code, got := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes", body)
	if code != 201 {
		t.Fatalf("start: %d %s", code, got)
	}
	var o struct {
		ID       string
		Sessions []struct{ Key string }
	}
	if err := json.Unmarshal([]byte(got), &o); err != nil {
		t.Fatal(err)
	}
	key := o.Sessions[0].Key
	if !stageSkillShown(t, st, o.ID, key, 1, id) {
		t.Fatal("no receipt for the pinned skill on the review stage")
	}
	code, got = gafferClient(t, owner, srv, "POST", "/api/v2/skill-buddy/recommendations", `{"outcomeId":"`+o.ID+`","pipeline":"`+key+`","stage":1}`)
	if code != 200 {
		t.Fatalf("recommendations: %d %s", code, got)
	}
	state, editable, found := recommendationRow(t, got, id)
	if !found || state != "selected" || !editable {
		t.Fatalf("the pinned skill's row: found %v state %q editable %v: %s", found, state, editable, got)
	}
}

// reviewStageOutcome is an outcome made before receipts were left for every
// skill: its review stage holds the built-in review skill and has no receipt.
func reviewStageOutcome(t *testing.T, f *launchAPI, id string) store.GafferOutcome {
	t.Helper()
	review := reviewBuiltin()
	review.State = ""
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: id, Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review", SkillGuidance: []skillbuddy.Skill{review}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestAStageWithNoReceiptStillShowsItsSkills(t *testing.T) { // an outcome made before receipts, or one purged after 90 days
	f := launchAPIFixture(t, chatCaps())
	o := reviewStageOutcome(t, f, strings.Repeat("c", 32))
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
	if code != 200 {
		t.Fatalf("recommendations %d %s", code, raw)
	}
	if state, _, found := recommendationRow(t, raw, "builtin:review"); !found || state != "selected" {
		t.Fatalf("the held skill's row: found %v state %q: %s", found, state, raw)
	}
	ctx["skillId"], ctx["action"] = "builtin:review", "dismissed"
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("dismiss %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if n := len(o.Sessions[0].Stages[1].SkillGuidance); n != 0 {
		t.Fatalf("the stage still holds %d skills", n)
	}
	// The stage no longer holds it, so the dismissed receipt is not a held row.
	_, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
	if state, _, found := recommendationRow(t, raw, "builtin:review"); found && state == "selected" {
		t.Fatalf("a removed skill still reads as chosen: %s", raw)
	}
}

func TestAReceiptForASkillTheStageDoesNotHoldIsNotChosen(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o := reviewStageOutcome(t, f, strings.Repeat("e", 32))
	// Take the skill off the stage behind the receipt's back.
	if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(n *store.GafferOutcome) bool {
		n.Sessions[0].Stages[1].SkillGuidance = nil
		return true
	}); err != nil {
		t.Fatal(err)
	}
	sk := reviewBuiltin()
	sk.State = "selected"
	if err := f.st.RecordSkillBuddyFor(f.uid, "factory:"+o.ID+":a:1", "", "review", sk); err != nil {
		t.Fatal(err)
	}
	_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
	if state, _, found := recommendationRow(t, raw, "builtin:review"); found && state != "suggested" {
		t.Fatalf("a receipt for a skill the stage does not hold shows as %q: %s", state, raw)
	}
}

func TestInspectGivesTheCurrentTextOfAChangedSkill(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o := reviewStageOutcome(t, f, strings.Repeat("b", 32))
	// The stage was sent back: the skill it holds is the one chosen at revision 1.
	body := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": "builtin:review", "action": "selected", "revision": "1"}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body); code != 200 {
		t.Fatalf("choose %d %s", code, raw)
	}
	inspect := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": "builtin:review", "action": "inspect"}
	code, same, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	if code != 200 {
		t.Fatalf("inspect %d %s", code, raw)
	}
	if _, given := same["changed"]; given {
		t.Fatalf("an unchanged skill says it changed: %s", raw)
	}
	changed := reviewBuiltin()
	changed.Instructions = "Different future guidance."
	changed.Revision = "2"
	config, _ := json.Marshal(buddySystemConfig{Version: 1, Overrides: []skillbuddy.Skill{changed}})
	if err := f.st.SetSetting(buddySystemKey, string(config)); err != nil {
		t.Fatal(err)
	}
	code, got, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	if code != 200 {
		t.Fatalf("inspect %d %s", code, raw)
	}
	skill, _ := got["skill"].(map[string]any)
	if got["changed"] != true || skill["revision"] != "2" || !strings.Contains(got["text"].(string), "Different future guidance.") || len(got) != 3 {
		t.Fatalf("inspect of a changed skill: %s", raw)
	}
	// Choosing the current revision replaces the held copy, it does not add a second.
	body["revision"] = "2"
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", body); code != 200 {
		t.Fatalf("choose current %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	held := o.Sessions[0].Stages[1].SkillGuidance
	if len(held) != 1 || held[0].Revision != "2" {
		t.Fatalf("the stage holds %+v", held)
	}
	// A stage that is not editable shows the stored text as before.
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(n *store.GafferOutcome) bool {
		n.Sessions[0].Stages[1].State = "running"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	config, _ = json.Marshal(buddySystemConfig{Version: 2, Overrides: []skillbuddy.Skill{func() skillbuddy.Skill { c := changed; c.Revision = "3"; return c }()}})
	if err := f.st.SetSetting(buddySystemKey, string(config)); err != nil {
		t.Fatal(err)
	}
	code, got, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	if _, given := got["changed"]; code != 200 || given {
		t.Fatalf("a stage that cannot change says it can: %d %s", code, raw)
	}
	if skill, _ = got["skill"].(map[string]any); skill["revision"] != "2" {
		t.Fatalf("the stored text was not shown: %s", raw)
	}
}

func TestAReaskedLaunchStillMarksSkillsPrepared(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	scope := "factory:" + strings.Repeat("a", 32) + ":a:0"
	sk := reviewBuiltin()
	sk.State = "selected"
	if err := f.st.RecordSkillBuddyFor(f.uid, scope, "", "code", sk); err != nil {
		t.Fatal(err)
	}
	starter := outcomeStarter{f.srv.s}
	launch := gaffer.OutcomeLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "opencode", Dir: "/tmp", Trust: true, Prompt: "Add the CSV export endpoint.", SkillScope: scope}
	session, _, err := starter.StartOutcomeSession(t.Context(), f.uid, launch)
	if err != nil || session == "" {
		t.Fatalf("start: %q %v", session, err)
	}
	receipt := func() (string, string) {
		rows, err := f.st.SkillBuddyRecordsFor(f.uid, scope)
		if err != nil || len(rows) != 1 {
			t.Fatalf("receipts: %v %v", rows, err)
		}
		return rows[0].Skill.State, rows[0].SessionID
	}
	if state, got := receipt(); state != "prepared" || got != session {
		t.Fatalf("after the start: %q %q", state, got)
	}
	if err = f.st.RecordSkillBuddyFor(f.uid, scope, "", "code", sk); err != nil {
		t.Fatal(err)
	}
	again, _, err := starter.StartOutcomeSession(t.Context(), f.uid, launch)
	if err != nil || again != session {
		t.Fatalf("start again: %q %v", again, err)
	}
	if state, got := receipt(); state != "prepared" || got != session {
		t.Fatalf("after the second start: %q %q", state, got)
	}
}

// A pipeline with ten long criteria leaves a stage little room: a skill that would be cut is refused by name, and one
// that fits is still taken.
func TestAStageSaysWhyASkillDoesNotFit(t *testing.T) { // Review Focus 2
	f := launchAPIFixture(t, chatCaps())
	var criteria []store.GafferCriterion
	for i := 0; i < 10; i++ {
		criteria = append(criteria, store.GafferCriterion{ID: strings.Repeat(string(rune('a'+i)), 8), Text: strings.Repeat("c", 300), Revision: 1})
	}
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: strings.Repeat("d", 32), Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login", Criteria: criteria, Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	big := stageLibrarySkill(t, f.st, "big-checks", strings.Repeat("Check every edge. ", 250))
	small := stageLibrarySkill(t, f.st, "small-checks", "Check the edges.")
	choose := func(id string) (int, string) {
		code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": id, "action": "selected"})
		return code, raw
	}
	code, raw := choose(big)
	if code != 409 || !strings.Contains(raw, "big-checks does not fit on this stage: its skills, its own instructions and the pipeline's acceptance criteria share one opening prompt. Remove a skill, or choose a shorter one.") {
		t.Fatalf("a skill that cannot fit: %d %s", code, raw)
	}
	if code, raw = choose(small); code != 200 {
		t.Fatalf("a skill that fits was refused: %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if got := o.Sessions[0].Stages[1].SkillGuidance; len(got) != 1 || got[0].Name != "small-checks" {
		t.Fatalf("the stage holds %+v", got)
	}
}

// A skill the person's preferences would add is left off a stage with no room for it, rather than cut at the start.
func TestAPreferredSkillThatCannotFitIsLeftOff(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	id := stageLibrarySkill(t, f.st, "long-preferred", strings.Repeat("Check every edge. ", 250))
	crew := []string{id}
	if code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/gaffer/crew", map[string]any{"verifySkills": crew}); code != 200 {
		t.Fatal(code, raw)
	}
	var ten []string
	for i := 0; i < 10; i++ {
		ten = append(ten, strings.Repeat("c", 300))
	}
	sessions := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add it.", Criteria: ten, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}}}}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions)
	for _, st := range sessions[0].Stages {
		if st.Kind == "verify" && len(st.Skills) != 0 {
			t.Fatalf("a skill with no room was attached: %+v", st.Skills)
		}
	}
}

// heldLibraryStage makes an outcome whose review stage holds a library skill and has no receipt, then archives the
// skill, so it no longer loads. revision is the revision the stage's copy was taken at.
func heldLibraryStage(t *testing.T, f *launchAPI, outcome, revision string) (store.GafferOutcome, skillbuddy.Skill) {
	t.Helper()
	id := stageLibrarySkill(t, f.st, "held-"+outcome[:4], "Check the tenant boundary.")
	held, err := f.srv.s.buddyLoad(f.uid, id)
	if err != nil {
		t.Fatal(err)
	}
	if revision != "" {
		held.Revision = revision
	}
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: outcome, Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review", SkillGuidance: []skillbuddy.Skill{held}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return o, held
}

func archiveLibrarySkill(t *testing.T, f *launchAPI, id string) {
	t.Helper()
	it, err := f.st.LibraryItemFor(f.uid, strings.TrimPrefix(id, "library:"))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.st.SetLibraryStatusFor(f.uid, it.ID, store.SkillArchived, it.Version); err != nil {
		t.Fatal(err)
	}
}

func TestAHeldSkillThatNoLongerLoadsCanStillBeRemoved(t *testing.T) { // no receipt, and the library skill since archived
	f := launchAPIFixture(t, chatCaps())
	o, held := heldLibraryStage(t, f, strings.Repeat("f", 32), "")
	archiveLibrarySkill(t, f, held.ID)
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": held.ID, "action": "dismissed"}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("remove %d %s", code, raw)
	}
	o, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if n := len(o.Sessions[0].Stages[1].SkillGuidance); n != 0 {
		t.Fatalf("the stage still holds %d skills", n)
	}
}

func TestInspectReadsTheHeldCopyOfASkillThatNoLongerLoads(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, held := heldLibraryStage(t, f, strings.Repeat("9", 32), "")
	archiveLibrarySkill(t, f, held.ID)
	inspect := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": held.ID, "action": "inspect"}
	code, got, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	if code != 200 || !strings.Contains(got["text"].(string), "Check the tenant boundary.") {
		t.Fatalf("inspect of a skill that no longer loads: %d %s", code, raw)
	}
	if _, given := got["changed"]; given {
		t.Fatalf("a skill that no longer loads says it changed: %s", raw)
	}
}

func TestInspectOfAHeldSkillWithNoReceiptSaysWhenItChanged(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	// The stage's copy was taken at an older revision than the library now holds, and no receipt was left for it.
	o, held := heldLibraryStage(t, f, strings.Repeat("8", 32), "an-older-revision")
	inspect := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": held.ID, "action": "inspect"}
	code, got, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	skill, _ := got["skill"].(map[string]any)
	if code != 200 || got["changed"] != true || len(got) != 3 || skill["revision"] == "an-older-revision" {
		t.Fatalf("inspect of a held skill that was edited: %d %s", code, raw)
	}
	// A receipt for another text does not stand in for what the stage holds.
	stale := held
	stale.Instructions, stale.State = "A receipt's own words.", "selected"
	if err := f.st.RecordSkillBuddyFor(f.uid, "factory:"+o.ID+":a:1", "", "review", stale); err != nil {
		t.Fatal(err)
	}
	// Once the stage can no longer change, the held text is what it shows.
	if _, err := f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(n *store.GafferOutcome) bool {
		n.Sessions[0].Stages[1].State = "running"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	code, got, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", inspect)
	if _, given := got["changed"]; code != 200 || given || strings.Contains(raw, "A receipt's own words.") || !strings.Contains(got["text"].(string), "Check the tenant boundary.") {
		t.Fatalf("inspect of a held skill on a stage that cannot change: %d %s", code, raw)
	}
}

// twoLongSkillsStage is a review stage holding one 3,500 byte library skill, with another of the same size not held.
func twoLongSkillsStage(t *testing.T, f *launchAPI, outcome string) (store.GafferOutcome, string, string) {
	t.Helper()
	a := stageLibrarySkill(t, f.st, "long-a", strings.Repeat("a", 3500))
	b := stageLibrarySkill(t, f.st, "long-b", strings.Repeat("b", 3500))
	held, err := f.srv.s.buddyLoad(f.uid, a)
	if err != nil {
		t.Fatal(err)
	}
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: outcome, Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review", SkillGuidance: []skillbuddy.Skill{held}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return o, a, b
}

func TestAStageSkillThatDoesNotFitSaysSo(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, _, b := twoLongSkillsStage(t, f, strings.Repeat("7", 32))
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: b, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
	var got struct {
		Skills []struct{ ID, CannotLoad string } `json:"skills"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil || code != 200 {
		t.Fatalf("recommendations %d %s", code, raw)
	}
	found := false
	for _, sk := range got.Skills {
		if sk.ID == b {
			found = true
			if sk.CannotLoad != "Does not fit on this stage beside its instructions and other skills." {
				t.Fatalf("the row for the skill that does not fit: %q", sk.CannotLoad)
			}
		}
	}
	if !found {
		t.Fatalf("no row for the pinned skill: %s", raw)
	}
	ctx["skillId"], ctx["action"] = b, "selected"
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code != 409 || !strings.Contains(raw, "long-b does not fit: a stage's skills hold 6,000 bytes of guidance together. Remove a skill, or choose a shorter one.") {
		t.Fatalf("choose: %d %s", code, raw)
	}
}

func TestAFullStageSaysItHasTwoSkills(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o := reviewStageOutcome(t, f, strings.Repeat("6", 32))
	small := stageLibrarySkill(t, f.st, "small-one", "Check the edges.")
	third := stageLibrarySkill(t, f.st, "small-two", "Check the corners.")
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": small, "action": "selected"}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("second skill %d %s", code, raw)
	}
	ctx["skillId"] = third
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code != 409 || !strings.Contains(raw, "This stage already has two skills. Remove one, then choose small-two.") {
		t.Fatalf("third skill: %d %s", code, raw)
	}
	delete(ctx, "skillId")
	delete(ctx, "action")
	_, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
	if strings.Contains(raw, third) && !strings.Contains(raw, "This stage already has two skills. Remove one to use this.") {
		t.Fatalf("the unchosen row does not say why: %s", raw)
	}
}

func TestABuiltInSkillThatIsGoneSaysSo(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	_, err := f.srv.s.buddyLoad(f.uid, "builtin:no-such")
	var refused skillCannotLoad
	if !errors.As(err, &refused) || refused.Error() != "That built-in skill is switched off or no longer exists." {
		t.Fatalf("load: %v", err)
	}
}
