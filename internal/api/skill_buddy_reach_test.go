package api

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// installOnMachine records, as a machine's scan does, that host has the skill
// name installed in agent's skills folder. A scan only joins skills the
// library has, so the skill is added first.
func installOnMachine(t *testing.T, f *launchAPI, host, agent, name string) {
	t.Helper()
	add := httptest.NewRequest("POST", "/api/skills", strings.NewReader(`{"input":"a/b/`+name+`"}`))
	add.Header.Set("Content-Type", "application/json")
	add.Header.Set("Authorization", "Bearer fixture-owner")
	added := httptest.NewRecorder()
	f.srv.ServeHTTP(added, add)
	if added.Code != 200 && added.Code != 409 {
		t.Fatal("add", added.Code, added.Body.String())
	}
	body, _ := json.Marshal(map[string]any{"items": []map[string]string{{"name": name, "source": "a/b", "host": host, "agent": agent}}})
	r := httptest.NewRequest("POST", "/api/import", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fixture-owner")
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("import", w.Code, w.Body.String())
	}
}

// librarySkillWithFiles saves a library skill whose bundle has a SKILL.md and
// the other files given, and returns its id.
func librarySkillWithFiles(t *testing.T, st *store.Store, uid int64, name, body string, more ...skillbundle.ContentFile) string {
	t.Helper()
	base := ""
	files := append([]skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: about " + name + "\n---\n" + body + "\n")}}, more...)
	write := store.PrivateSkillWrite{RequestID: hex.EncodeToString([]byte(name + strings.Repeat("-", 16)))[:32], ExpectedBase: &base, Name: name, Files: files}
	if _, err := st.SaveLibraryContentFor(uid, "", write); err != nil {
		t.Fatal(err)
	}
	items, err := st.LibraryFor(uid)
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

// bigBody is a SKILL.md body over the 12,000 bytes a skill may paste.
var bigBody = strings.Repeat("Check every line of the export against the ledger. ", 260)

func TestALargeSkillIsHeldByReference(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	big := librarySkillWithFiles(t, f.st, f.uid, "big-audit", bigBody)
	sk, err := f.srv.s.stageSkill(f.uid, big)
	if err != nil || sk.Mode != skillbuddy.ModeInstalled || sk.Instructions != "" || sk.Files != 1 || sk.Name != "big-audit" || sk.Revision == "" {
		t.Fatalf("a large skill on a stage: %+v %v", sk, err)
	}
	// A session and reet_load_skill still refuse it, with the skill beside the refusal.
	loaded, err := f.srv.s.buddyLoad(f.uid, big)
	var refused skillCannotLoad
	if !errors.As(err, &refused) || !strings.HasPrefix(refused.Error(), "This skill is too large") || loaded.Mode != skillbuddy.ModeInstalled || loaded.Instructions != "" {
		t.Fatalf("buddyLoad of a large skill: %+v %v", loaded, err)
	}
	prompt := skillbuddy.Prompt(sk)
	if len(prompt) >= 400 || !strings.Contains(prompt, "use the big-audit skill, which is installed on this machine") {
		t.Fatalf("the prompt of a skill held by reference: %d %q", len(prompt), prompt)
	}
	// Short enough to load, but longer than a stage's guidance can hold.
	medium := librarySkillWithFiles(t, f.st, f.uid, "medium-audit", strings.Repeat("Check the totals. ", 400))
	if sk, err = f.srv.s.stageSkill(f.uid, medium); err != nil || sk.Mode != skillbuddy.ModeInstalled || sk.Instructions != "" {
		t.Fatalf("a skill over a stage's guidance: %+v %v", sk, err)
	}
	if loaded, err = f.srv.s.buddyLoad(f.uid, medium); err != nil || loaded.Mode != "" || loaded.Instructions == "" {
		t.Fatalf("buddyLoad of a skill under 12,000 bytes: %+v %v", loaded, err)
	}
	two := librarySkillWithFiles(t, f.st, f.uid, "two-files", "Read notes.md first.", skillbundle.ContentFile{Path: "notes.md", Data: []byte("The notes.\n")})
	if sk, err = f.srv.s.stageSkill(f.uid, two); err != nil || sk.Mode != skillbuddy.ModeInstalled || sk.Files != 2 || sk.Instructions != "" {
		t.Fatalf("a skill with a file beside its SKILL.md: %+v %v", sk, err)
	}
	small := librarySkillWithFiles(t, f.st, f.uid, "small-one", "Check the edges.")
	if sk, err = f.srv.s.stageSkill(f.uid, small); err != nil || sk.Mode != "" || sk.Files != 1 || !strings.Contains(sk.Instructions, "Check the edges.") {
		t.Fatalf("a small skill: %+v %v", sk, err)
	}
	if sk, err = f.srv.s.stageSkill(f.uid, "builtin:review"); err != nil || sk.Mode != "" || sk.Instructions == "" {
		t.Fatalf("a built-in skill: %+v %v", sk, err)
	}
	// What the answer carries, which another reader reads by these names.
	raw, _ := json.Marshal(skillbuddy.Skill{ID: big, Name: "big-audit", Files: 1, Mode: skillbuddy.ModeInstalled})
	if !strings.Contains(string(raw), `"files":1`) || !strings.Contains(string(raw), `"mode":"installed"`) {
		t.Fatalf("json: %s", raw)
	}
	if raw, _ = json.Marshal(skillbuddy.Skill{ID: "builtin:review"}); strings.Contains(string(raw), `"files"`) || strings.Contains(string(raw), `"mode"`) {
		t.Fatalf("an empty files or mode is sent: %s", raw)
	}
}

func TestStageSkillReach(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	host := f.agent.Host
	installOnMachine(t, f, host, "claude", "big-audit")
	installOnMachine(t, f, host, "agents", "shared-audit")
	installOnMachine(t, f, "elsewhere", "opencode", "big-audit")
	reach := func(tool, name string) string { return f.srv.s.stageSkillReach(f.uid, f.agent.ID, tool, name) }
	if got := reach("claude", "big-audit"); got != "" {
		t.Fatalf("installed for Claude Code: %q", got)
	}
	if got := reach("claude", "Big-Audit"); got != "" {
		t.Fatalf("the name is matched without regard to case: %q", got)
	}
	want := "big-audit is not installed for OpenCode on " + host + " yet. Open Skills to see that machine's progress, then try again."
	if got := reach("opencode", "big-audit"); got != want {
		t.Fatalf("not installed for OpenCode on this machine (only on another):\n got %q\nwant %q", got, want)
	}
	if got := reach("codex", "big-audit"); got != "big-audit is not installed for Codex on "+host+" yet. Open Skills to see that machine's progress, then try again." {
		t.Fatalf("codex: %q", got)
	}
	for _, tool := range []string{"codex", "cline"} {
		if got := reach(tool, "shared-audit"); got != "" {
			t.Fatalf("%s reads the shared folder: %q", tool, got)
		}
	}
	if got := reach("claude", "shared-audit"); got == "" {
		t.Fatal("Claude Code was taken to read the shared folder")
	}
	want = "big-audit is too large to paste into a prompt, and reet does not yet check where Google Antigravity reads installed skills. Choose a stage run by Claude Code, Codex, Cline or OpenCode, or a shorter skill."
	if got := reach("antigravity", "big-audit"); got != want {
		t.Fatalf("antigravity: %q", got)
	}
	if got := f.srv.s.stageSkillReach(f.uid, "not-a-machine", "claude", "big-audit"); got != "big-audit needs its installed copy, and this outcome's machine is not one of your machines." {
		t.Fatalf("a machine that is not the account's: %q", got)
	}
	// A skill archived in the library is coming off every machine and does not count.
	items, err := f.st.LibraryFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Name == "big-audit" {
			if err = f.st.SetSkillStatusFor(f.uid, []string{it.ID}, store.SkillArchived, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := reach("claude", "big-audit"); !strings.HasPrefix(got, "big-audit is not installed for Claude Code on ") {
		t.Fatalf("an archived skill: %q", got)
	}
}

// startCaps lets the fixture's machine start structured sessions of OpenCode
// and Claude Code.
func startCaps() terminalproto.Capabilities {
	caps := chatCaps()
	caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions = true, true, true
	caps.Tools = []string{"claude", "opencode"}
	entries := []terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5"}, {Tool: "claude", Adapter: "claude-agent-acp", State: "available", MinimumVersion: "0.99.1"}}
	caps.ACPAgents = &entries
	return caps
}

// A stage that holds a skill by reference is not started on an agent that
// cannot read the installed copy: the person is told why, and nothing reaches
// the machine. The same launch on an agent that reads it starts (Review Focus 4:
// reach is judged for the agent that starts, whichever agent the skill was
// attached under).
func TestAStageIsNotStartedOnAnAgentThatCannotReachItsSkill(t *testing.T) {
	f := launchAPIFixture(t, startCaps())
	profile, err := f.st.ProfileFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"claude": true}
	if err = f.st.SaveProfileFor(f.uid, profile); err != nil {
		t.Fatal(err)
	}
	installOnMachine(t, f, f.agent.Host, "claude", "big-audit")
	starter := outcomeStarter{f.srv.s}
	launch := gaffer.OutcomeLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "opencode", Dir: "/tmp", Trust: true, Prompt: "Add the CSV export endpoint with tests.", InstalledSkills: []string{"big-audit"}}
	_, _, err = starter.StartOutcomeSession(t.Context(), f.uid, launch)
	want := "big-audit is not installed for OpenCode on " + f.agent.Host + " yet. Open Skills to see that machine's progress, then try again."
	if err == nil || err.Error() != want || errors.Is(err, gaffer.ErrLaunchUnknown) {
		t.Fatalf("an agent that cannot read the skill: %v", err)
	}
	if sent := f.sent(); len(sent) != 0 {
		t.Fatalf("something was sent to the machine: %+v", sent)
	}
	// The agent changed (a usage failover, or the stage was edited): the one that starts decides.
	launch.RequestID, launch.Tool = terminalbroker.ID(), "claude"
	if session, _, err := starter.StartOutcomeSession(t.Context(), f.uid, launch); err != nil || session == "" {
		t.Fatalf("an agent that reads the skill: %q %v", session, err)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Tool != "claude" {
		t.Fatalf("sent: %+v", sent)
	}
}

// A microVM sends no inventory, so its reach is read from its skills report: a
// stage starts in one that has the skill in its agent's own folder, and is told
// what to do, which is not to open Skills, where no VM is shown, in one that
// does not.
func TestAStageInAVMIsJudgedByTheVMsSkillsReport(t *testing.T) {
	f := launchAPIFixture(t, startCaps())
	host, err := f.srv.s.agentMachine(f.uid, f.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The machine under the VM has it; the VM is judged for itself.
	installOnMachine(t, f, host, "opencode", "big-audit")
	vm := enrolTestVM(t, f.st, f.uid, f.agent.ID)
	f.connect(t, vm, startCaps())
	report := func(folder, state string) {
		t.Helper()
		entries := []store.SkillReportEntry{{Folder: folder, Name: "big-audit", State: state, Digest: strings.Repeat("a", 64)}}
		if err := f.st.RecordSkillReportFor(f.uid, vm.ID, store.SkillReport{Version: "v1", Entries: entries}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	start := func() error {
		t.Helper()
		_, _, err := outcomeStarter{f.srv.s}.StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{AgentID: vm.ID, RequestID: terminalbroker.ID(), Title: "Review", Tool: "opencode", Dir: "/tmp", Trust: true, Prompt: "Review the code.", InstalledSkills: []string{"big-audit"}})
		return err
	}
	want := "big-audit is not installed for OpenCode on " + vm.Host + " yet. Try again in a moment. If it is still not there, run reet agent vm prepare on " + host + " and start a new outcome."
	for _, c := range []struct{ what, folder, state string }{
		{"no report yet", "", ""},
		{"only in the shared folder, which an OpenCode chat does not read", "~/.agents/skills", "installed"},
		{"an install that failed", "~/.config/opencode/skills", "failed"},
	} {
		if c.folder != "" {
			report(c.folder, c.state)
		}
		if err := start(); err == nil || err.Error() != want {
			t.Fatalf("%s:\n got %v\nwant %s", c.what, err, want)
		}
	}
	if sent := f.sent(); len(sent) != 0 {
		t.Fatalf("something was sent to the VM: %+v", sent)
	}
	report("~/.config/opencode/skills", "installed")
	if err := start(); err != nil {
		t.Fatalf("a VM that reported the skill: %v", err)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Tool != "opencode" {
		t.Fatalf("sent: %+v", sent)
	}
	// An Archived skill does not count, though the VM still has its copy.
	items, err := f.st.LibraryFor(f.uid)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	if err := f.st.SetSkillStatusFor(f.uid, []string{items[0].ID}, store.SkillArchived, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := start(); err == nil || err.Error() != want {
		t.Fatalf("an Archived skill:\n got %v\nwant %s", err, want)
	}
}

// pendingStageOutcome is an outcome on the fixture's machine whose review
// stage is still to come and is run by tool.
func pendingStageOutcome(t *testing.T, f *launchAPI, id, tool string, held ...skillbuddy.Skill) store.GafferOutcome {
	t.Helper()
	o, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{ID: id, AgentID: f.agent.ID, Tool: tool, Objective: "Ship the fix", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Fix login", Prompt: "Fix login and verify it", Stages: []store.GafferOutcomeStage{{Kind: "code", Tool: tool}, {Kind: "review", Tool: tool, SkillGuidance: held}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// A large skill is attached to a stage whose agent reads its installed copy,
// is refused with the reason where it does not, and the row says so first.
func TestALargeSkillIsAttachedWhereItsAgentCanReadIt(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	big := librarySkillWithFiles(t, f.st, f.uid, "big-audit", bigBody)
	installOnMachine(t, f, f.agent.Host, "claude", "big-audit")
	// The skill is pinned for review so the resolver lists it.
	if _, err := f.st.SaveSkillPreferencesFor(f.uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: big, Stage: "review"}}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id, tool, why string
	}{
		{strings.Repeat("1", 32), "claude", ""},
		{strings.Repeat("2", 32), "opencode", "big-audit is not installed for OpenCode on " + f.agent.Host + " yet. Open Skills to see that machine's progress, then try again."},
	} {
		o := pendingStageOutcome(t, f, c.id, c.tool)
		ctx := map[string]any{"outcomeId": o.ID, "pipeline": "a", "stage": 1}
		_, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/recommendations", ctx)
		if cannot, found := cannotLoadOf(t, raw, big); !found || cannot != c.why {
			t.Fatalf("%s: the row says %q (found %v): %s", c.tool, cannot, found, raw)
		}
		ctx["skillId"], ctx["action"] = big, "inspect"
		code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
		var seen struct {
			Text  string           `json:"text"`
			Skill skillbuddy.Skill `json:"skill"`
		}
		if code != 200 || json.Unmarshal([]byte(raw), &seen) != nil || seen.Skill.Mode != skillbuddy.ModeInstalled || !strings.Contains(seen.Text, "which is installed on this machine") {
			t.Fatalf("%s: inspect %d %s", c.tool, code, raw)
		}
		ctx["action"] = "selected"
		code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/skill-buddy/choose", ctx)
		now, _ := f.st.GafferOutcomeFor(f.uid, o.ID)
		held := now.Sessions[0].Stages[1].SkillGuidance
		if c.why == "" {
			if code != 200 || len(held) != 1 || held[0].Mode != skillbuddy.ModeInstalled || held[0].Instructions != "" {
				t.Fatalf("attach for Claude Code: %d %s %+v", code, raw, held)
			}
			continue
		}
		if code != 409 || !strings.Contains(raw, c.why) || len(held) != 0 {
			t.Fatalf("attach for OpenCode: %d %s %+v", code, raw, held)
		}
	}
}

// A pin is attached when the plan is approved, before the stage's agent is
// known, so a large skill can be pinned; the launch judges whether it can be used.
func TestALargeSkillCanBePinned(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	big := librarySkillWithFiles(t, f.st, f.uid, "big-audit", bigBody)
	body, _ := json.Marshal(skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: big, Stage: "review"}}})
	code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/profile/skill-preferences", string(body))
	if code != 200 {
		t.Fatalf("pin a large skill: %d %s", code, raw)
	}
	// Attached at approval, by reference.
	sessions := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Stages: []gaffer.OutcomeStageInput{{Kind: "code"}, {Kind: "review"}}}}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{})
	if got := sessions[0].Stages[1].Skills; len(got) != 1 || got[0].ID != big || got[0].Mode != skillbuddy.ModeInstalled || got[0].Instructions != "" {
		t.Fatalf("the pin at approval: %+v", got)
	}
}

// A large or multi-file skill that reaches a stage by a match (the crew's
// verify skills, a tag) is attached only where the stage's agent reads its
// installed copy on the outcome's machine; elsewhere it is skipped, as a skill
// that does not fit is, and the stage starts without it. A pin is attached
// either way: the launch judges it.
func TestAMatchedLargeSkillIsAttachedOnlyWhereItsAgentCanReadIt(t *testing.T) {
	f := launchAPIFixture(t, startCaps())
	ledger := librarySkillWithFiles(t, f.st, f.uid, "ledger-check", "Check the ledger.", skillbundle.ContentFile{Path: "notes.md", Data: []byte("Notes.\n")})
	if code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/gaffer/crew", map[string]any{"verifySkills": []string{ledger}}); code != 200 {
		t.Fatalf("a multi-file verify skill was not saved: %d %s", code, raw)
	}
	pinned := librarySkillWithFiles(t, f.st, f.uid, "pinned-audit", "Audit it.", skillbundle.ContentFile{Path: "notes.md", Data: []byte("Notes.\n")})
	body, _ := json.Marshal(skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{{SkillID: pinned, Stage: "review"}}})
	if code, _, raw := f.do(t, f.cookie, "PUT", "/api/v2/profile/skill-preferences", string(body)); code != 200 {
		t.Fatalf("pin: %d %s", code, raw)
	}
	project, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/work/export"})
	if err != nil {
		t.Fatal(err)
	}
	plan := func() []gaffer.OutcomeSession {
		sessions := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Criteria: []string{"It exports."}, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}, {Kind: "review"}, {Kind: "pr"}}}}
		// As a start does: the project names its machine by id.
		f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, f.srv.s.outcomeWhere(f.uid, project.ID, "claude"))
		return sessions
	}
	verifyOf := func(sessions []gaffer.OutcomeSession) gaffer.OutcomeStageInput {
		for _, st := range sessions[0].Stages {
			if st.Kind == "verify" {
				return st
			}
		}
		t.Fatalf("no verify stage: %+v", sessions[0].Stages)
		return gaffer.OutcomeStageInput{}
	}
	sessions := plan()
	if got := verifyOf(sessions).Skills; len(got) != 0 {
		t.Fatalf("a matched skill the agent cannot read was attached: %+v", got)
	}
	if got := sessions[0].Stages[1].Skills; len(got) != 1 || got[0].ID != pinned || got[0].Mode != skillbuddy.ModeInstalled {
		t.Fatalf("the pin was not held by reference: %+v", got)
	}
	// A stage with no skills starts.
	starter := outcomeStarter{f.srv.s}
	launch := gaffer.OutcomeLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Verify", Tool: "claude", Dir: "/tmp", Trust: true, Prompt: "Verify the export."}
	profile, err := f.st.ProfileFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	profile.ChatAgents = map[string]bool{"claude": true}
	if err = f.st.SaveProfileFor(f.uid, profile); err != nil {
		t.Fatal(err)
	}
	if session, _, err := starter.StartOutcomeSession(t.Context(), f.uid, launch); err != nil || session == "" {
		t.Fatalf("the stage without the skill did not start: %v", err)
	}
	// Elsewhere, or for an agent reet does not check, it is skipped too.
	other := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Criteria: []string{"It exports."}, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}}}}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", other, stageWhere{})
	if got := verifyOf(other).Skills; len(got) != 0 {
		t.Fatalf("a matched skill was attached with no machine known: %+v", got)
	}
	installOnMachine(t, f, f.agent.Host, "claude", "ledger-check")
	if got := verifyOf(plan()).Skills; len(got) != 1 || got[0].ID != ledger || got[0].Mode != skillbuddy.ModeInstalled || got[0].Instructions != "" {
		t.Fatalf("an installed matched skill was not held by reference: %+v", got)
	}
	opencode := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Criteria: []string{"It exports."}, Stages: []gaffer.OutcomeStageInput{{Kind: "code"}}}}
	f.srv.s.resolveStageSkills(f.uid, "Export the data", opencode, stageWhere{host: f.agent.Host, tool: "opencode"})
	if got := verifyOf(opencode).Skills; len(got) != 0 {
		t.Fatalf("a skill installed for Claude Code was attached for OpenCode: %+v", got)
	}
}

// A matched large skill is judged for the agent that will start its stage. A
// stage that names no agent takes its tier's from the person's crew, and the
// outcome's only when that tier names none: a review stage is heavy, so a
// skill installed for Claude Code alone is not attached when the heavy tier is
// Codex, though the outcome's agent is Claude Code, and is attached the other
// way round. A stage that names its own agent is judged for that one.
func TestAMatchedLargeSkillIsJudgedForTheAgentItsStageStartsWith(t *testing.T) {
	f := launchAPIFixture(t, startCaps())
	big := librarySkillWithFiles(t, f.st, f.uid, "review-audit", bigBody)
	installOnMachine(t, f, f.agent.Host, "claude", "review-audit")
	if err := f.st.AddSkillTagsFor(f.uid, "local/review-audit", []string{skillbuddy.TagStage + "review"}); err != nil {
		t.Fatal(err)
	}
	review := func(outcomeTool, heavy, own string) []skillbuddy.Skill {
		t.Helper()
		if _, err := f.st.SetGafferCrewFor(f.uid, store.GafferCrew{Heavy: store.GafferCrewTier{Tool: heavy}}); err != nil {
			t.Fatal(err)
		}
		sessions := []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add the export endpoint.", Stages: []gaffer.OutcomeStageInput{{Kind: "code"}, {Kind: "review", Tool: own}}}}
		f.srv.s.resolveStageSkills(f.uid, "Export the data", sessions, stageWhere{host: f.agent.Host, tool: outcomeTool})
		return sessions[0].Stages[1].Skills
	}
	if got := review("claude", "codex", ""); len(got) != 0 {
		t.Fatalf("a skill installed for Claude Code only was attached to a stage Codex will start: %+v", got)
	}
	if got := review("codex", "claude", ""); len(got) != 1 || got[0].ID != big || got[0].Mode != skillbuddy.ModeInstalled {
		t.Fatalf("a skill installed for the heavy tier's Claude Code was not attached: %+v", got)
	}
	if got := review("codex", "codex", "claude"); len(got) != 1 || got[0].ID != big {
		t.Fatalf("a stage naming Claude Code was not judged for it: %+v", got)
	}
	if got := review("claude", "claude", "codex"); len(got) != 0 {
		t.Fatalf("a stage naming Codex was judged for its tier's agent: %+v", got)
	}
	// A tier the crew leaves unset falls back to the outcome's agent.
	if got := review("claude", "", ""); len(got) != 1 || got[0].ID != big {
		t.Fatalf("a stage with no tier agent was not judged for the outcome's: %+v", got)
	}
}
