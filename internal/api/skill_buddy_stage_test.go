package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/sealed"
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
	writeOutcome(t, f.st, f.uid, o.ID, func(now store.GafferOutcome) error {
		_, err := f.st.UpdateGafferOutcomeFor(f.uid, now.ID, now.Revision, func(n *store.GafferOutcome) bool {
			n.Sessions[0].Stages[1].State = "done"
			return true
		})
		return err
	})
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
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{})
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

// writeOutcome makes one write to an outcome on its current revision. The outcome supervisor writes an outcome that waits
// to start too (at start, on its tick, and when a request wakes it), which moves the revision: a writer that loses reads
// the outcome again and tries again, as the message it is given says.
func writeOutcome(t *testing.T, st *store.Store, uid int64, id string, write func(now store.GafferOutcome) error) {
	t.Helper()
	for try := 0; ; try++ {
		now, err := st.GafferOutcomeFor(uid, id)
		if err != nil {
			t.Fatal(err)
		}
		if err = write(now); err == nil {
			return
		}
		if !errors.Is(err, store.ErrGafferOutcomeBusy) || try == 20 {
			t.Fatal(err)
		}
	}
}

func archiveLibrarySkill(t *testing.T, f *launchAPI, id string) {
	t.Helper()
	it, err := f.st.LibraryItemFor(f.uid, strings.TrimPrefix(id, "library:"))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.st.SetSkillStatusFor(f.uid, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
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
	writeOutcome(t, f.st, f.uid, o.ID, func(now store.GafferOutcome) error {
		_, err := f.st.UpdateGafferOutcomeFor(f.uid, now.ID, now.Revision, func(n *store.GafferOutcome) bool {
			n.Sessions[0].Stages[1].State = "done"
			return true
		})
		return err
	})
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
	// The third skill is pinned for the review stage, so it is offered, and its row says why it cannot be used.
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: third, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	_, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
	if cannot, found := cannotLoadOf(t, raw, third); !found || cannot != "This stage already has two skills. Remove one to use this." {
		t.Fatalf("the unchosen row: found %v, cannotLoad %q: %s", found, cannot, raw)
	}
}

// cannotLoadOf is what a recommendation row says about why its skill cannot be used.
func cannotLoadOf(t *testing.T, raw, id string) (cannot string, found bool) {
	t.Helper()
	var got struct {
		Skills []struct{ ID, CannotLoad string } `json:"skills"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	for _, sk := range got.Skills {
		if sk.ID == id {
			return sk.CannotLoad, true
		}
	}
	return "", false
}

// A stage that is done or archived cannot have a skill removed, so its rows do
// not say "Remove one to use this." or offer a choice that is refused anyway.
func TestADoneStageDoesNotTellYouToRemoveASkill(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o := reviewStageOutcome(t, f, strings.Repeat("5", 32))
	small := stageLibrarySkill(t, f.st, "small-one", "Check the edges.")
	third := stageLibrarySkill(t, f.st, "small-two", "Check the corners.")
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1, "skillId": small, "action": "selected"}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("second skill %d %s", code, raw)
	}
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: third, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
		return raw
	}
	if cannot, found := cannotLoadOf(t, read(), third); !found || cannot == "" {
		t.Fatalf("while the stage can be changed the row says why: found %v %q", found, cannot)
	}
	for name, change := range map[string]func(*store.GafferOutcome){
		"done":              func(o *store.GafferOutcome) { o.Sessions[0].Stage = 1; o.Sessions[0].Stages[1].State = "done" },
		"archived pipeline": func(o *store.GafferOutcome) { o.Sessions[0].ArchivedAt = 1 },
		"archived outcome":  func(o *store.GafferOutcome) { o.ArchivedAt = 1 },
	} {
		now, err := f.st.GafferOutcomeFor(f.uid, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.st.UpdateGafferOutcomeFor(f.uid, o.ID, now.Revision, func(o *store.GafferOutcome) bool { change(o); return true }); err != nil {
			t.Fatal(err)
		}
		raw := read()
		if cannot, found := cannotLoadOf(t, raw, third); found && cannot != "" {
			t.Fatalf("%s: a stage that cannot be changed says %q", name, cannot)
		}
		// Put it back for the next case.
		now, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
		if _, err = f.st.UpdateGafferOutcomeFor(f.uid, o.ID, now.Revision, func(o *store.GafferOutcome) bool {
			o.ArchivedAt, o.Sessions[0].ArchivedAt, o.Sessions[0].Stage, o.Sessions[0].Stages[1].State = 0, 0, 0, "pending"
			return true
		}); err != nil {
			t.Fatal(err)
		}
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

// inHandOutcome is an outcome whose one pipeline "a" is at its first stage,
// code, in the state given, with a review stage to come.
func inHandOutcome(t *testing.T, f *launchAPI, id, state string, change func(*store.GafferOutcome)) store.GafferOutcome {
	t.Helper()
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: id, Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code"}, {Kind: "review"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = f.st.UpdateGafferOutcomeFor(f.uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		row := &o.Sessions[0]
		o.State, row.State, row.Stage = "following", "following", 0
		row.Stages[0].State, row.Stages[1].State = state, "pending"
		if change != nil {
			change(o)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestTheStageInHandTakesASkillForItsNextStart(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	for i, c := range []struct {
		name, state         string
		change              func(*store.GafferOutcome)
		code                int
		said                string
		editable, nextStart bool
	}{
		{"pending", "pending", nil, 200, "", true, false},
		{"running", "running", nil, 200, "", true, true},
		{"done", "done", nil, 409, "This stage is done, so its skills cannot be changed.", false, false},
		{"archived pipeline", "pending", func(o *store.GafferOutcome) { o.Sessions[0].ArchivedAt = 1 }, 409, "This pipeline is archived. Bring it back before changing its skills.", false, false},
		{"archived outcome", "pending", func(o *store.GafferOutcome) { o.ArchivedAt = 1 }, 409, "This outcome is archived. Bring it back before changing its skills.", false, false},
	} {
		o := inHandOutcome(t, f, strings.Repeat(string(rune('1'+i)), 32), c.state, c.change)
		ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0}
		_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
		var got struct{ Editable, NextStart, Live bool }
		if err := json.Unmarshal([]byte(raw), &got); err != nil || got.Editable != c.editable || got.NextStart != c.nextStart || got.Live {
			t.Fatalf("%s: the answer: %+v %v %s", c.name, got, err, raw)
		}
		ctx["skillId"], ctx["action"] = "builtin:review", "selected"
		code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
		if code != c.code || !strings.Contains(raw, c.said) {
			t.Fatalf("%s: choose %d %s, want %d with %q", c.name, code, raw, c.code, c.said)
		}
		now, _ := f.st.GafferOutcomeFor(f.uid, o.ID)
		if held := len(now.Sessions[0].Stages[0].SkillGuidance); (c.code == 200) != (held == 1) {
			t.Fatalf("%s: the stage holds %d skills after a %d", c.name, held, code)
		}
		// Taking it off follows the same rule.
		ctx["action"] = "dismissed"
		if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); c.code == 200 && code != 200 {
			t.Fatalf("%s: remove %d %s", c.name, code, raw)
		}
	}
}

// liveStage is a running stage in hand with a session a person has let Gaffer
// message, on a controller whose worker channel is a fake that queues.
func liveStage(t *testing.T, f *launchAPI) (store.GafferOutcome, string, string, store.WorkerGrant) {
	t.Helper()
	// The fixture's controller has no key to seal a provider with: give it one, and a worker channel that queues.
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	svc := gaffer.New(f.st, seal)
	t.Cleanup(svc.Close)
	svc.SetWorker(&workerAPIFake{st: f.st}, f.srv.s.terminalEnabled)
	f.srv.s.gafferProviders = svc
	code, session, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp", "title": "Fix login"}))
	if code != 200 {
		t.Fatalf("create session %d %s", code, raw)
	}
	sid := session["id"].(string)
	provider, err := f.srv.s.gafferProviders.Save(gaffer.Principal{UserID: f.uid, CanUseLocal: true}, gaffer.Input{Name: "Brains", Kind: "openai_compatible", BaseURL: "http://127.0.0.1:9", LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model", AllowStatus: true, AllowSessions: true, AllowCode: true})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := f.st.CreateGafferConversationFor(f.uid, store.GafferConversation{ID: strings.Repeat("9", 32), SessionID: sid, ProviderID: provider.ID})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := f.srv.s.gafferProviders.ConfigureWorker(f.uid, "gaffer", conv.ID, sid, store.WorkerGrant{Enabled: true, ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: "fake-model"})
	if err != nil {
		t.Fatal(err)
	}
	o := inHandOutcome(t, f, strings.Repeat("a", 32), "running", func(o *store.GafferOutcome) {
		o.Sessions[0].SessionID, o.Sessions[0].ConversationID = sid, conv.ID
	})
	return o, sid, conv.ID, grant.Grant
}

func TestASkillSentToTheRunningSessionIsKeptOnTheStage(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, sid, conv, grant := liveStage(t, f)
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0}
	_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
	var seen struct{ Editable, NextStart, Live bool }
	if err := json.Unmarshal([]byte(raw), &seen); err != nil || !seen.Editable || !seen.NextStart || !seen.Live {
		t.Fatalf("a running stage with a session: %+v %v %s", seen, err, raw)
	}
	ctx["skillId"], ctx["action"], ctx["requestId"] = "builtin:review", "sent", strings.Repeat("1", 32)
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code != 200 {
		t.Fatalf("send %d %s", code, raw)
	}
	review := reviewBuiltin()
	queue, err := f.st.TerminalQueueFor(f.uid, sid)
	if err != nil || len(queue) == 0 || queue[len(queue)-1].Text != skillbuddy.Prompt(review) {
		t.Fatalf("the worker's queue: %+v %v", queue, err)
	}
	now, _ := f.st.GafferOutcomeFor(f.uid, o.ID)
	if held := now.Sessions[0].Stages[0].SkillGuidance; len(held) != 1 || held[0].ID != "builtin:review" {
		t.Fatalf("the stage holds %+v", held)
	}
	records, _ := f.st.SkillBuddyRecordsFor(f.uid, "factory:"+o.ID+":a:0")
	var sent *store.SkillBuddyRecord
	for i := range records {
		if records[i].Skill.ID == "builtin:review" {
			sent = &records[i]
		}
	}
	if sent == nil || sent.Skill.State != "sent" || sent.SessionID != sid {
		t.Fatalf("the receipt: %+v", sent)
	}
	events, _ := f.st.ListEventsFor(f.uid, 20, "")
	told := false
	for _, e := range events {
		told = told || e.Action == "gaffer-pipeline-agent-told" && strings.Contains(e.Detail, `"skill":"builtin:review"`)
	}
	if !told {
		t.Fatalf("no event says a skill was sent: %+v", events)
	}
	// The page then shows it as sent, and it is still the stage's own.
	_, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0})
	if state, _, found := recommendationRow(t, raw, "builtin:review"); !found || state != "sent" {
		t.Fatalf("the row after sending: %v %q %s", found, state, raw)
	}
	// The same request again is answered from its receipt: one message is queued, not two.
	ctx["requestId"] = strings.Repeat("1", 32)
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("the same request again: %d %s", code, raw)
	}
	if again, _ := f.st.TerminalQueueFor(f.uid, sid); len(again) != len(queue) {
		t.Fatalf("the same request queued twice: %d then %d", len(queue), len(again))
	}
	// A request with no id of its own is refused before anything changes.
	ctx["skillId"], ctx["requestId"] = "builtin:test", "short"
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 400 {
		t.Fatalf("no request id: %d %s", code, raw)
	}
	// When the worker cannot be messaged the skill is still kept for the next start, and the answer says so.
	if _, err = f.srv.s.gafferProviders.ConfigureWorker(f.uid, "gaffer", conv, sid, store.WorkerGrant{Enabled: false, Revision: grant.Revision}); err != nil {
		t.Fatal(err)
	}
	ctx["requestId"] = strings.Repeat("2", 32)
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code < 400 || !strings.Contains(raw, " is kept for this stage's next start, but could not be sent to the running session: ") {
		t.Fatalf("a worker that cannot be messaged: %d %s", code, raw)
	}
	now, _ = f.st.GafferOutcomeFor(f.uid, o.ID)
	if held := now.Sessions[0].Stages[0].SkillGuidance; len(held) != 2 {
		t.Fatalf("the stage holds %+v", held)
	}
	records, _ = f.st.SkillBuddyRecordsFor(f.uid, "factory:"+o.ID+":a:0")
	for _, rec := range records {
		if rec.Skill.ID == "builtin:test" && rec.Skill.State != "selected" {
			t.Fatalf("a failed tell left the receipt %q, want selected", rec.Skill.State)
		}
	}
	// A stage with no running session has nothing to send to.
	pending := inHandOutcome(t, f, strings.Repeat("b", 32), "pending", nil)
	if code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", map[string]any{"outcomeId": pending.ID, "pipeline": "a", "stage": 0, "skillId": "builtin:review", "action": "sent", "requestId": strings.Repeat("3", 32)}); code != 409 || !strings.Contains(raw, "no running session") {
		t.Fatalf("a stage that is not running: %d %s", code, raw)
	}
}

func TestASkillTheWorkerCannotTakeIsNotReportedAsSent(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, sid, _, _ := liveStage(t, f)
	// The worker's chat is down, so the message is admitted as blocked rather than refused.
	down := &workerAPIFake{st: f.st}
	down.down.Store(true)
	f.srv.s.gafferProviders.SetWorker(down, f.srv.s.terminalEnabled)
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0, "skillId": "builtin:review", "action": "sent", "requestId": strings.Repeat("4", 32)}
	code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code != 409 || !strings.Contains(raw, " is kept for this stage's next start, but could not be sent to the running session: ") || strings.Contains(raw, "Sent") {
		t.Fatalf("a blocked send: %d %s", code, raw)
	}
	if queue, _ := f.st.TerminalQueueFor(f.uid, sid); len(queue) != 0 {
		t.Fatalf("a blocked message was queued: %+v", queue)
	}
	now, _ := f.st.GafferOutcomeFor(f.uid, o.ID)
	if held := now.Sessions[0].Stages[0].SkillGuidance; len(held) != 1 || held[0].ID != "builtin:review" {
		t.Fatalf("the stage holds %+v", held)
	}
	records, _ := f.st.SkillBuddyRecordsFor(f.uid, "factory:"+o.ID+":a:0")
	for _, rec := range records {
		if rec.Skill.ID == "builtin:review" && rec.Skill.State != "selected" {
			t.Fatalf("the receipt is %q, want selected", rec.Skill.State)
		}
	}
}

func TestAHeldSkillThatIsSwitchedOffIsMarked(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	read := func(o store.GafferOutcome) string {
		_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
		return raw
	}
	o := reviewStageOutcome(t, f, strings.Repeat("7", 32))
	if cannot, found := cannotLoadOf(t, read(o), "builtin:review"); !found || cannot != "" {
		t.Fatalf("a held built-in skill that loads is marked: found %v %q", found, cannot)
	}
	off := reviewBuiltin()
	off.Disabled = true
	config, _ := json.Marshal(buddySystemConfig{Version: 1, Overrides: []skillbuddy.Skill{off}})
	if err := f.st.SetSetting(buddySystemKey, string(config)); err != nil {
		t.Fatal(err)
	}
	want := "Switched off since it was chosen. The stage still holds its copy; remove it if it should not be sent."
	if cannot, found := cannotLoadOf(t, read(o), "builtin:review"); !found || cannot != want {
		t.Fatalf("switched off: found %v %q", found, cannot)
	}

	o2, held := heldLibraryStage(t, f, strings.Repeat("8", 32), "")
	if cannot, _ := cannotLoadOf(t, read(o2), held.ID); cannot != "" {
		t.Fatalf("a held library skill that loads is marked: %q", cannot)
	}
	// The resolver lists it too (it is pinned for the stage): that row is marked the same way.
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: held.ID, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	archiveLibrarySkill(t, f, held.ID)
	want = "No longer Active in your library. The stage still holds its copy; remove it if it should not be sent."
	if cannot, found := cannotLoadOf(t, read(o2), held.ID); !found || cannot != want {
		t.Fatalf("archived: found %v %q", found, cannot)
	}
	// Marking changes nothing the stage holds: it still sends its copy.
	for _, one := range []store.GafferOutcome{o, o2} {
		now, _ := f.st.GafferOutcomeFor(f.uid, one.ID)
		if g := now.Sessions[0].Stages[1].SkillGuidance; len(g) != 1 || g[0].Instructions == "" {
			t.Fatalf("the stage's copy after marking: %+v", g)
		}
	}
	// A done stage has no Remove, so it is not told to remove its skill.
	var done store.GafferOutcome
	writeOutcome(t, f.st, f.uid, o.ID, func(now store.GafferOutcome) (err error) {
		done, err = f.st.UpdateGafferOutcomeFor(f.uid, now.ID, now.Revision, func(next *store.GafferOutcome) bool {
			next.Sessions[0].Stages[1].State = "done"
			return true
		})
		return err
	})
	if cannot, found := cannotLoadOf(t, read(done), "builtin:review"); !found || cannot != "" {
		t.Fatalf("a done stage's held skill: found %v %q", found, cannot)
	}
}

// A held skill that is too large to paste is held by reference: it is not
// marked as gone, only, where the stage's agent cannot read its installed
// copy, with why.
func TestAHeldLargeSkillIsJudgedByItsReach(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	big := librarySkillWithFiles(t, f.st, f.uid, "big-audit", bigBody)
	installOnMachine(t, f, f.agent.Host, "claude", "big-audit")
	sk, err := f.srv.s.stageSkill(f.uid, big)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ id, tool, want string }{
		{strings.Repeat("3", 32), "claude", ""},
		{strings.Repeat("4", 32), "opencode", "big-audit is not installed for OpenCode on " + f.agent.Host + " yet. Open Skills to see that machine's progress, then try again."},
	} {
		o := pendingStageOutcome(t, f, c.id, c.tool, sk)
		_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1})
		if cannot, found := cannotLoadOf(t, raw, big); !found || cannot != c.want {
			t.Fatalf("%s: found %v %q", c.tool, found, cannot)
		}
	}
}

// A send whose message may have reached the worker (its receipt is uncertain)
// is refused with a code the page reads, so it keeps the request id: asked
// again it is answered from the same receipt, never sent a second time.
func TestASendThatMayHaveArrivedIsMarkedForTheSameRequest(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	o, sid, _, _ := liveStage(t, f)
	ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 0, "skillId": "builtin:review", "action": "sent", "requestId": strings.Repeat("5", 32)}
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx); code != 200 {
		t.Fatalf("send %d %s", code, raw)
	}
	queue, err := f.st.TerminalQueueFor(f.uid, sid)
	if err != nil || len(queue) == 0 {
		t.Fatal(queue, err)
	}
	// The controller that was delivering it stopped part way: whether the worker has it is not known.
	if ok, err := f.st.TransitionTerminalQueueFor(f.uid, sid, queue[len(queue)-1], "sending", "wait", "", "old-controller"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err = f.st.RecoverTerminalQueueFor(f.uid, sid, "this-controller"); err != nil {
		t.Fatal(err)
	}
	code, got, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
	if code != 409 || got["code"] != "send_uncertain" || !strings.Contains(raw, " is kept for this stage's next start, but could not be sent to the running session: ") {
		t.Fatalf("an uncertain send: %d %s", code, raw)
	}
	if again, _ := f.st.TerminalQueueFor(f.uid, sid); len(again) != len(queue) {
		t.Fatalf("the uncertain message was queued again: %d then %d", len(queue), len(again))
	}
}
