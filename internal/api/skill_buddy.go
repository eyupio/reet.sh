package api

import (
	"errors"
	"fmt"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"net/http"
	"strings"
)

type buddyContext struct {
	SessionID string `json:"sessionId"`
	OutcomeID string `json:"outcomeId"`
	Pipeline  string `json:"pipeline"`
	Stage     int    `json:"stage"`
	Task      string `json:"task"`
	SkillID   string `json:"skillId"`
	Action    string `json:"action"`
	Revision  string `json:"revision"`
	// Reference asks for the skill by name, for a session whose machine holds a
	// copy the agent loads, instead of adding its text.
	Reference bool `json:"reference"`
}

func (s *server) registerSkillBuddy(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/admin/system-skills", s.terminalAccess(s.requireAdmin(s.sameOriginRead(s.buddyAdminGet)), true))
	mux.HandleFunc("PUT /api/v2/admin/system-skills", s.terminalAccess(s.requireAdmin(s.buddyAdminSave), true))
	mux.HandleFunc("POST /api/v2/skill-buddy/recommendations", s.terminalAccess(s.buddyRecommendations, true))
	mux.HandleFunc("POST /api/v2/skill-buddy/choose", s.terminalAccess(s.buddyChoose, true))
	mux.HandleFunc("GET /api/v2/skill-buddy/insights", s.terminalAccess(s.sameOriginRead(s.buddyInsights), true))
	s.registerSkillPreferences(mux)
}

// buddyPlace is where a choice is made: a session, or one stage of a Factory
// pipeline. For a stage, held is what the stored stage holds (the one record of
// what its worker is sent), own the bytes of the stage's own prompt and brief,
// and criteria the pipeline's acceptance criteria. All three are empty for a
// session.
type buddyPlace struct {
	scope, stage, task string
	editable           bool
	held               []skillbuddy.Skill
	own                int
	criteria           []string
}

func (s *server) buddyScope(uid int64, in buddyContext) (at buddyPlace, err error) {
	if len(in.Task) > 4000 || (in.SessionID == "") == (in.OutcomeID == "") {
		err = errors.New("Choose one session or Factory stage.")
		return
	}
	if in.SessionID != "" {
		var row store.TerminalSession
		row, err = s.st.TerminalSessionFor(uid, in.SessionID)
		if err != nil {
			return
		}
		at.scope = "session:" + row.ID
		// A chat sends its whole draft as the task. Guidance already added to it
		// is not the person's task, so it is left out of matching: the text as
		// it was added, which the receipt holds even after the skill changed.
		words := in.Task
		if words != "" {
			records, e := s.st.SkillBuddyRecordsFor(uid, at.scope)
			if e != nil {
				err = e
				return
			}
			for _, rec := range records {
				if rec.Skill.State == "drafted" && rec.Skill.Instructions != "" {
					words = strings.ReplaceAll(words, skillbuddy.Prompt(rec.Skill), " ")
				}
			}
		}
		at.task = row.Title + " " + words
		at.editable = (row.State == "running" || row.State == "creating")
		// A Factory session uses its actual stage, not a guess from its title.
		outcomes, e := s.st.GafferOutcomesFor(uid)
		if e != nil {
			err = e
			return
		}
		for _, o := range outcomes {
			for _, p := range o.Sessions {
				for _, st := range p.Stages {
					if st.SessionID == row.ID {
						at.stage = st.Kind
						at.task += " " + p.Title
						if st.Kind == gaffer.CustomStage {
							at.stage, at.task = "", at.task+" "+st.Name+" "+st.Prompt
						}
						break
					}
				}
			}
		}
		return
	}
	var o store.GafferOutcome
	o, err = s.st.GafferOutcomeFor(uid, in.OutcomeID)
	if err != nil {
		return
	}
	for _, p := range o.Sessions {
		if p.Key == in.Pipeline && in.Stage >= 0 && in.Stage < len(p.Stages) {
			st := p.Stages[in.Stage]
			at.scope = fmt.Sprintf("factory:%s:%s:%d", o.ID, p.Key, in.Stage)
			at.stage = st.Kind
			at.task = p.Title + " " + p.Prompt + " " + st.Brief + " " + o.Objective
			// A pathway's own stage has no kind word to rank by; its name and prompt stand in (ranked locally only).
			if st.Kind == gaffer.CustomStage {
				at.stage, at.task = "", at.task+" "+st.Name+" "+st.Prompt
			}
			at.editable = o.ArchivedAt == 0 && st.State == "pending" && in.Stage > p.Stage
			at.held = st.SkillGuidance
			at.own = len(st.Prompt) + len(st.Brief)
			for _, c := range p.Criteria {
				at.criteria = append(at.criteria, c.Text)
			}
			return
		}
	}
	err = errors.New("That Factory stage is not available.")
	return
}

func (s *server) buddyCatalogue(uid int64) ([]skillbuddy.Skill, error) {
	out, _, err := s.buddySystem()
	if err != nil {
		return nil, err
	}
	// One copy of each skill, as the Skills page lists them: a machine's copy
	// of a skill the library also holds from its source would be the same
	// skill recommended twice, and the linked one is what machines are sent.
	items, err := s.st.LibraryViewFor(uid)
	if err != nil {
		return nil, err
	}
	ownedReferences := map[string]bool{}
	for _, it := range items {
		if it.Metadata != nil {
			ownedReferences[it.Metadata.ID] = true
		}
		if it.ItemType != store.LibrarySkill || it.Status != store.SkillActive {
			continue
		}
		desc := ""
		var tags []string
		favourite := false
		if it.Metadata != nil {
			desc = it.Metadata.Description
			favourite = it.Metadata.Liked
			for _, tag := range it.Metadata.Tags {
				if !tag.Hidden {
					tags = append(tags, tag.Name)
				}
			}
		}
		out = append(out, skillbuddy.Skill{ID: "library:" + it.ID, Name: it.Name, Description: desc, Source: "personal", Revision: it.RevisionID, Tags: tags, Favourite: favourite})
	}
	// Only explicitly public community metadata is searched; no private notes or files.
	_, community, err := s.st.Community()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, sk := range community {
		if seen[sk.ID] || ownedReferences[sk.ID] {
			continue
		}
		seen[sk.ID] = true
		out = append(out, skillbuddy.Skill{ID: "community:" + sk.ID, Name: sk.Name, Description: sk.Description, Source: "community", URL: "/community"})
	}
	return out, nil
}

// skillCannotLoad is a load refused for the skill itself (switched off, not
// Active, too large, no SKILL.md), as against a read that failed.
type skillCannotLoad string

func (e skillCannotLoad) Error() string { return string(e) }

// chatGuidanceBytes keeps room for the person's task in the session composer's 2,000 bytes.
const chatGuidanceBytes = 1500

// buddyLoadProblem says why a load failed without passing a storage error to the person.
func buddyLoadProblem(err error) (int, string) {
	var refused skillCannotLoad
	switch {
	case errors.As(err, &refused):
		return 400, refused.Error()
	case errors.Is(err, store.ErrPrivateSkillMissing):
		return 404, "That skill is no longer in your library."
	}
	return 500, "That skill could not be read."
}

func (s *server) buddyLoad(uid int64, id string) (skillbuddy.Skill, error) {
	system, _, err := s.buddySystem()
	if err != nil {
		return skillbuddy.Skill{}, err
	}
	for _, sk := range system {
		if sk.ID == id && sk.Source == "builtin" {
			if sk.Disabled {
				return skillbuddy.Skill{}, skillCannotLoad("An administrator switched this system skill off.")
			}
			return sk, nil
		}
	}
	if !strings.HasPrefix(id, "library:") {
		if strings.HasPrefix(id, "builtin:") || strings.HasPrefix(id, "community:") {
			return skillbuddy.Skill{}, skillCannotLoad("Add community skills to your library before using them.")
		}
		// A shelf id from reet_list_skills, such as local/name, is not a loadable id.
		return skillbuddy.Skill{}, skillCannotLoad("That is not an id a skill loads by. Use the id reet_recommend_skills gives: library:… for a skill in your library, builtin:… for a built-in one. reet_get_skill shows a shelf skill's libraryItemId, which follows library:.")
	}
	it, err := s.st.LibraryItemFor(uid, strings.TrimPrefix(id, "library:"))
	if err != nil {
		return skillbuddy.Skill{}, err
	}
	if it.Status != store.SkillActive || it.ItemType != store.LibrarySkill || it.RevisionID == "" {
		return skillbuddy.Skill{}, skillCannotLoad("This skill needs an Active saved copy in your library first.")
	}
	rev, err := s.st.PrivateSkillRevisionFor(uid, it.BundleID, it.RevisionID)
	if err != nil {
		return skillbuddy.Skill{}, err
	}
	for _, f := range rev.Files {
		if f.Path == "SKILL.md" {
			text := string(f.Data)
			if len(text) > 12000 {
				return skillbuddy.Skill{}, skillCannotLoad("This skill is too large for inline guidance. Use its installed version through Skills.")
			}
			return skillbuddy.Skill{ID: id, Name: it.Name, Source: "personal", Revision: rev.ID, Instructions: text, Files: len(rev.Files)}, nil
		}
	}
	return skillbuddy.Skill{}, skillCannotLoad("This saved skill has no SKILL.md.")
}

// buddyFlagUnloadable says on each personal recommendation why a load of it would be refused, so the page and a client are not offered a choice that fails.
func (s *server) buddyFlagUnloadable(uid int64, skills []skillbuddy.Skill) {
	for i := range skills {
		var refused skillCannotLoad
		if skills[i].Source == "personal" {
			if _, err := s.buddyLoad(uid, skills[i].ID); errors.As(err, &refused) {
				skills[i].CannotLoad = refused.Error()
			}
		}
	}
}

// referencesFor sets Reference on each personal skill that a row the agent loads
// natively holds as that library item, to that row's sentence. A row for the
// project's own same-named skill has no library item and names nothing, and a
// built-in or community skill is never named this way.
func referencesFor(rows []SessionSkill, skills []skillbuddy.Skill) {
	named := map[string]string{}
	for _, row := range rows {
		if row.Native && row.Invocation != "" && row.LibraryItem != "" {
			if id := "library:" + row.LibraryItem; named[id] == "" {
				named[id] = row.Invocation
			}
		}
	}
	for i := range skills {
		if skills[i].Source == "personal" {
			skills[i].Reference = named[skills[i].ID]
		}
	}
}

// buddyReferences builds the session's skill list once and names the personal
// skills in it that its machine holds. A session whose machine cannot be read
// leaves every skill without a reference.
func (s *server) buddyReferences(uid int64, sessionID string, skills []skillbuddy.Skill) {
	if sessionID == "" || len(skills) == 0 {
		return
	}
	session, agentID, host, err := s.sessionMachine(uid, sessionID)
	if err != nil || host == "" {
		return
	}
	out, err := s.sessionSkillsFor(uid, session.Tool, session.Structured, agentID, host, session.Dir)
	if err != nil {
		return
	}
	referencesFor(out.Skills, skills)
}

// buddyProjectFirst puts the skills used in the session's project before, two at
// most, ahead of the recommendations the task gave, keeping the list at four. A
// session with no project, or a project nobody used a skill in, is unchanged.
func (s *server) buddyProjectFirst(uid int64, sessionID string, catalogue, shown []skillbuddy.Skill) []skillbuddy.Skill {
	if sessionID == "" {
		return shown
	}
	session, err := s.st.TerminalSessionFor(uid, sessionID)
	if err != nil || session.ProjectID == nil {
		return shown
	}
	used, err := s.st.SkillBuddyProjectSkillsFor(uid, *session.ProjectID, sessionID)
	if err != nil || len(used) == 0 {
		return shown
	}
	listed := map[string]bool{}
	for _, sk := range shown {
		listed[sk.ID] = true
	}
	var lead []skillbuddy.Skill
	for _, id := range used {
		if len(lead) == 2 {
			break
		}
		if listed[id] {
			continue
		}
		for _, sk := range catalogue {
			if sk.ID == id && !sk.Disabled {
				sk.Reason = "Used in this project before."
				lead = append(lead, sk)
				break
			}
		}
	}
	out := append(lead, shown...)
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func (s *server) buddyRecommendations(w http.ResponseWriter, r *http.Request) {
	var in buddyContext
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	at, err := s.buddyScope(uid, in)
	if err != nil {
		writeErr(w, 404, "That session or Factory stage is not available.")
		return
	}
	scope, stage, task, editable := at.scope, at.stage, at.task, at.editable
	catalogue, err := s.buddyCatalogue(uid)
	if err != nil {
		writeErr(w, 500, "Skills could not be read.")
		return
	}
	prefs, prefsErr := s.st.SkillPreferencesFor(uid)
	if prefsErr != nil {
		prefs = skillbuddy.SkillPreferences{}
	}
	resolved := skillbuddy.Resolve(skillbuddy.MatchContext{Task: task, Stage: stage}, catalogue, prefs)
	recommendations := s.buddyProjectFirst(uid, in.SessionID, catalogue, resolved.Shown())
	if err = s.st.RecordSkillBuddySuggestionsFor(uid, scope, in.SessionID, stage, recommendations); err != nil {
		writeErr(w, 500, "Suggestions could not be saved.")
		return
	}
	records, err := s.st.SkillBuddyRecordsFor(uid, scope)
	if err != nil {
		writeErr(w, 500, "Skill choices could not be read.")
		return
	}
	byID := map[string]store.SkillBuddyRecord{}
	for _, rec := range records {
		byID[rec.Skill.ID] = rec
	}
	// A Factory stage's own record decides what the page shows as chosen: a
	// skill is chosen exactly when the stage holds it, whatever a receipt says
	// or whether a receipt was ever left for it.
	factory := in.OutcomeID != ""
	held := map[string]bool{}
	for _, sk := range at.held {
		held[sk.ID] = true
	}
	for i := range recommendations {
		recommendations[i].Instructions = ""
		rec, ok := byID[recommendations[i].ID]
		if ok {
			recommendations[i].State = rec.Skill.State
			delete(byID, recommendations[i].ID)
		}
		if factory {
			switch {
			case held[recommendations[i].ID]:
				recommendations[i].State = heldState(rec.Skill.State)
			case recommendations[i].State == "selected" || recommendations[i].State == "prepared":
				recommendations[i].State = "suggested"
			}
		}
	}
	s.buddyFlagUnloadable(uid, recommendations)
	s.buddyReferences(uid, in.SessionID, recommendations)
	if factory {
		// A held skill the resolver did not suggest is listed from the stage.
		listed := map[string]bool{}
		for _, sk := range recommendations {
			listed[sk.ID] = true
		}
		for _, sk := range at.held {
			if listed[sk.ID] {
				continue
			}
			sk.Instructions = ""
			sk.State = heldState(byID[sk.ID].Skill.State)
			recommendations = append(recommendations, sk)
		}
	} else {
		// Keep selected guidance visible even after a task's wording changes.
		for _, rec := range records {
			if _, ok := byID[rec.Skill.ID]; ok && (rec.Skill.State == "selected" || rec.Skill.State == "drafted" || rec.Skill.State == "prepared") {
				sk := rec.Skill
				sk.Instructions = ""
				recommendations = append(recommendations, sk)
			}
		}
	}
	writeJSON(w, 200, map[string]any{"skills": recommendations, "stage": stage, "editable": editable, "scope": scope, "warnings": resolved.Warnings, "usedDefault": resolved.UsedDefault})
}

// heldState is how a skill a stage holds reads: as its receipt says when that
// is selected or prepared, otherwise selected.
func heldState(receipt string) string {
	if receipt == "prepared" {
		return receipt
	}
	return "selected"
}

func (s *server) buddyChoose(w http.ResponseWriter, r *http.Request) {
	var in buddyContext
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	at, err := s.buddyScope(uid, in)
	if err != nil {
		writeErr(w, 404, "That session or Factory stage is not available.")
		return
	}
	scope, stage, editable := at.scope, at.stage, at.editable
	if in.Action == "inspect" {
		records, e := s.st.SkillBuddyRecordsFor(uid, scope)
		if e != nil {
			writeErr(w, 500, "Skill choices could not be read.")
			return
		}
		for _, rec := range records {
			if rec.Skill.ID == in.SkillID && rec.Skill.Instructions != "" && (rec.Skill.State == "selected" || rec.Skill.State == "prepared" || rec.Skill.State == "drafted") {
				// A skill that was edited since it was chosen: when a choice can
				// still be made, show its current text, so the person reads what
				// choosing again would send.
				if editable && in.SkillID != "" && rec.Skill.Revision != "" {
					if current, e := s.buddyLoad(uid, in.SkillID); e == nil && current.Revision != rec.Skill.Revision {
						writeJSON(w, 200, map[string]any{"text": skillbuddy.Prompt(current), "skill": current, "changed": true})
						return
					}
				}
				writeJSON(w, 200, map[string]any{"text": skillbuddy.Prompt(rec.Skill), "skill": rec.Skill})
				return
			}
		}
		sk, err := s.buddyLoad(uid, in.SkillID)
		if err != nil {
			code, problem := buddyLoadProblem(err)
			writeErr(w, code, problem)
			return
		}
		text := skillbuddy.Prompt(sk)
		if in.SessionID != "" {
			named := []skillbuddy.Skill{sk}
			s.buddyReferences(uid, in.SessionID, named)
			sk = named[0]
		}
		writeJSON(w, 200, map[string]any{"text": text, "skill": sk, "tooLong": in.SessionID != "" && len(text) > chatGuidanceBytes})
		return
	}
	if !editable {
		if in.SessionID != "" {
			writeErr(w, 409, "This session is not running. Continue it before adding guidance.")
		} else {
			writeErr(w, 409, "This stage has already started. Open its session to add guidance.")
		}
		return
	}
	if in.Action != "drafted" && in.Action != "selected" && in.Action != "dismissed" {
		writeErr(w, 400, "Choose or dismiss a skill.")
		return
	}
	if in.OutcomeID != "" && in.Action == "drafted" || in.SessionID != "" && in.Action == "selected" {
		writeErr(w, 400, "Invalid skill action for this work.")
		return
	}
	sk, text, refused := s.buddyApply(uid, in, scope, stage)
	if refused != nil {
		writeErr(w, refused.code, refused.text)
		return
	}
	writeJSON(w, 200, map[string]any{"text": text, "skill": sk})
}

// buddyRefusal is a choice that was not made, with the status the page's route
// answers it with. saved says the choice itself was made but its receipt was not.
type buddyRefusal struct {
	code  int
	text  string
	saved bool
}

// buddyApply makes a choice of a skill for a session or for a Factory stage
// that buddyScope found editable: it loads the skill, checks the revision the
// person reviewed, pins the skill to a stage that has not started, and records
// the receipt. The Factory page and reet_choose_stage_skill both make a stage's
// choice through it.
func (s *server) buddyApply(uid int64, in buddyContext, scope, stage string) (skillbuddy.Skill, string, *buddyRefusal) {
	if in.SessionID != "" && in.Action == "drafted" && in.Reference {
		return s.buddyApplyReference(uid, in, scope, stage)
	}
	sk, err := s.buddyLoad(uid, in.SkillID)
	if err != nil && in.Action == "dismissed" {
		records, e := s.st.SkillBuddyRecordsFor(uid, scope)
		if e != nil {
			return sk, "", &buddyRefusal{code: 500, text: "Skill choices could not be read."}
		}
		for _, rec := range records {
			if rec.Skill.ID == in.SkillID {
				sk = rec.Skill
				err = nil
				break
			}
		}
	}
	if err != nil {
		code, problem := buddyLoadProblem(err)
		return sk, "", &buddyRefusal{code: code, text: problem}
	}
	if in.Action != "dismissed" && in.Revision != "" && in.Revision != sk.Revision {
		return sk, "", &buddyRefusal{code: 409, text: "This skill changed. Review its current guidance before choosing it."}
	}
	text := skillbuddy.Prompt(sk)
	if in.SessionID != "" && in.Action == "drafted" && len(text) > chatGuidanceBytes {
		return sk, text, &buddyRefusal{code: 400, text: "Use this skill through the session's Skills picker; its instructions are too long for the composer."}
	}
	if in.OutcomeID != "" {
		if _, e := s.st.GafferOutcomeFor(uid, in.OutcomeID); e != nil {
			return sk, text, &buddyRefusal{code: 404, text: "Outcome unavailable."}
		}
		changed := false
		// The controller records its own progress on the outcome as it runs, so
		// the choice is applied to the record as it now stands, read again when
		// the controller wrote in between; the stage is judged on that record.
		e := store.ErrGafferOutcomeBusy
		for attempt := 0; errors.Is(e, store.ErrGafferOutcomeBusy) && attempt < 5; attempt++ {
			o, err := s.st.GafferOutcomeFor(uid, in.OutcomeID)
			if err != nil {
				e = err
				break
			}
			changed = false
			_, e = s.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(next *store.GafferOutcome) bool {
				for i := range next.Sessions {
					p := &next.Sessions[i]
					if p.Key != in.Pipeline || in.Stage <= p.Stage || in.Stage >= len(p.Stages) {
						continue
					}
					st := &p.Stages[in.Stage]
					if st.State != "pending" {
						return false
					}
					guidance := []skillbuddy.Skill{}
					size := 0
					for _, old := range st.SkillGuidance {
						if old.ID != sk.ID {
							guidance = append(guidance, old)
							size += len(skillbuddy.Prompt(old))
						}
					}
					if in.Action == "selected" {
						if len(guidance) >= gaffer.MaxStageSkills || size+len(text) > gaffer.MaxStageGuidanceBytes {
							return false
						}
						guidance = append(guidance, sk)
					}
					st.SkillGuidance = guidance
					changed = true
					return true
				}
				return false
			})
		}
		if e != nil || !changed {
			return sk, text, &buddyRefusal{code: 409, text: "The stage changed, or its guidance exceeds two skills / 6,000 bytes. Refresh and choose again."}
		}
	}
	sk.State = in.Action
	if err = s.st.RecordSkillBuddyFor(uid, scope, in.SessionID, stage, sk); err != nil {
		return sk, text, &buddyRefusal{code: 500, text: "The skill receipt could not be saved. Refresh before trying again.", saved: in.OutcomeID != ""}
	}
	return sk, text, nil
}

// buddyApplyReference adds a personal skill to a session's draft by name: the
// text is the sentence that asks the agent to use its own copy, which only a
// skill the session's machine holds for that agent has. The skill's own text is
// not loaded, so one too long to load can be named too.
func (s *server) buddyApplyReference(uid int64, in buddyContext, scope, stage string) (skillbuddy.Skill, string, *buddyRefusal) {
	catalogue, err := s.buddyCatalogue(uid)
	if err != nil {
		return skillbuddy.Skill{}, "", &buddyRefusal{code: 500, text: "Skills could not be read."}
	}
	var sk skillbuddy.Skill
	for _, c := range catalogue {
		if c.ID == in.SkillID && c.Source == "personal" {
			sk = c
		}
	}
	if sk.ID == "" {
		return sk, "", &buddyRefusal{code: 404, text: "That skill is no longer in your library."}
	}
	named := []skillbuddy.Skill{sk}
	s.buddyReferences(uid, in.SessionID, named)
	if named[0].Reference == "" {
		return sk, "", &buddyRefusal{code: 409, text: "This skill is not on this session's machine for this agent."}
	}
	sk, text := named[0], named[0].Reference
	sk.Reference, sk.State = "", "drafted"
	if err = s.st.RecordSkillBuddyFor(uid, scope, in.SessionID, stage, sk); err != nil {
		return sk, text, &buddyRefusal{code: 500, text: "The skill receipt could not be saved. Refresh before trying again."}
	}
	return sk, text, nil
}

func (s *server) buddyInsights(w http.ResponseWriter, r *http.Request) {
	records, err := s.st.SkillBuddyRecordsFor(s.uid(r), "")
	if err != nil {
		writeErr(w, 500, "Skill insights could not be read.")
		return
	}
	usage := map[string]store.TerminalSessionUsage{}
	for i := range records {
		records[i].Skill.Instructions = ""
		if id := records[i].SessionID; id != "" {
			if _, exists := usage[id]; !exists {
				u, e := s.st.TerminalSessionUsageFor(s.uid(r), id)
				if e != nil {
					writeErr(w, 500, "Session usage could not be read.")
					return
				}
				usage[id] = u
			}
		}
	}
	writeJSON(w, 200, map[string]any{"records": records, "limit": 500, "retentionDays": 90, "sessionUsage": usage})
}
