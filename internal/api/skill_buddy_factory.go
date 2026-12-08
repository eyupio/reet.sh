package api

import (
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
)

// loadChosenStageSkills validates and loads any stage skills chosen explicitly
// by the person in the plan review. A nil SkillIDs leaves the stage alone for
// pathway or automatic resolution; an empty non-nil list clears its skills and
// stops automatic resolution from adding any.
func (s *server) loadChosenStageSkills(uid int64, sessions []gaffer.OutcomeSession) error {
	for i := range sessions {
		for j := range sessions[i].Stages {
			st := &sessions[i].Stages[j]
			if st.SkillIDs == nil {
				continue
			}
			ids := *st.SkillIDs
			label := st.Name
			if label == "" {
				label = st.Kind
			}
			if label == "" {
				label = "stage"
			}
			if !gaffer.SkillsShapeOK(ids) {
				return &gaffer.Invalid{Field: "stages", Message: "Choose up to " + strconv.Itoa(gaffer.MaxStageSkills) + " distinct skills for the " + label + " stage."}
			}
			st.Skills = nil
			size := 0
			for _, raw := range ids {
				id := strings.TrimSpace(raw)
				sk, err := s.stageSkill(uid, id)
				if err != nil {
					return &gaffer.Invalid{Field: "stages", Message: "The " + label + " stage’s skill cannot be used: " + err.Error()}
				}
				sk.State = "selected"
				n := len(skillbuddy.Prompt(sk))
				size += n
				if size > gaffer.MaxStageGuidanceBytes {
					return &gaffer.Invalid{Field: "stages", Message: "The " + label + " stage has more skill guidance than fits in 6,000 bytes. Use shorter skills."}
				}
				if !gaffer.GuidanceFits(len(st.Prompt)+len(st.Brief), sessions[i].Criteria, size) {
					return &gaffer.Invalid{Field: "stages", Message: "The " + label + " stage has more instructions and skill guidance than fit in one opening prompt. Use shorter skills."}
				}
				st.Skills = append(st.Skills, sk)
			}
		}
	}
	return nil
}

// resolveStageSkills fills stages the person left with no skills from their
// explicit preferences. A pin, favourite or matching tag is required: plain
// recommendations never enter a Factory stage on their own, so an account
// with no preferences keeps exactly the stages it approved.
//
// A pipeline with criteria is given its verify stage here, where skills can be
// loaded, so a pin or tag can reach it, and a verify stage with none takes the
// person's verify skills from their crew. The order for a stage with no skills
// of its own: what the plan, pathway or template gave it; the crew's verify
// skills, for a verify stage; then pins, then tag matches.
//
// A large or multi-file skill that reaches a stage by a match (the crew's
// verify skills or a tag) rather than a pin is attached only where the stage's
// agent reads its installed copy on the outcome's machine (where); otherwise
// it is skipped, as a skill that does not fit is. A pin is attached either
// way, since the stage's agent may be chosen later: the launch judges it.
func (s *server) resolveStageSkills(uid int64, objective string, sessions []gaffer.OutcomeSession, where stageWhere) {
	for i := range sessions {
		sessions[i].Stages = gaffer.WithVerifyStage(sessions[i].Stages, len(sessions[i].Criteria) > 0)
	}
	crew, err := s.st.GafferCrewFor(uid)
	if err == nil {
		// A stage that names no agent takes its tier's from the saved crew.
		// A work order's crew has already named its stages' agents.
		where.crew = crew
	}
	if err == nil && len(crew.VerifySkills) > 0 {
		for i := range sessions {
			for j := range sessions[i].Stages {
				if st := &sessions[i].Stages[j]; st.Kind == "verify" && st.SkillIDs == nil && len(st.Skills) == 0 {
					size := 0
					for _, id := range crew.VerifySkills {
						s.addStageSkill(uid, st, id, &size, len(st.Prompt)+len(st.Brief), sessions[i].Criteria, &where)
					}
				}
			}
		}
	}
	prefs, err := s.st.SkillPreferencesFor(uid)
	if err != nil {
		return
	}
	catalogue, err := s.buddyCatalogue(uid)
	if err != nil {
		return
	}
	for i := range sessions {
		for j := range sessions[i].Stages {
			st := &sessions[i].Stages[j]
			if st.SkillIDs != nil || len(st.Skills) > 0 {
				continue
			}
			stage := st.Kind
			if stage == gaffer.CustomStage {
				stage = ""
			}
			task := sessions[i].Title + " " + sessions[i].Prompt + " " + st.Name + " " + st.Prompt + " " + st.Brief + " " + objective
			res := skillbuddy.Resolve(skillbuddy.MatchContext{Task: task, Stage: stage, NoStageFromTask: true}, catalogue, prefs)
			if res.UsedDefault {
				continue
			}
			size := 0
			for _, picked := range res.Skills {
				if picked.Source == "personal" {
					matched := &where
					if picked.Reason == skillbuddy.PinnedReason {
						matched = nil
					}
					s.addStageSkill(uid, st, picked.ID, &size, len(st.Prompt)+len(st.Brief), sessions[i].Criteria, matched)
				}
			}
		}
	}
}

// stageWhere is where an outcome's stages will run, as far as it is known when
// their skills are settled: the machine's alias-resolved host, the outcome's
// agent and the person's crew. A stage's agent is what gaffer.StageAgent says:
// its own Tool, else its tier's in crew, else tool. Empty where nothing is
// known yet.
type stageWhere struct {
	host, tool string
	crew       store.GafferCrew
}

// outcomeWhere is the stageWhere of an outcome started in project with tool.
func (s *server) outcomeWhere(uid int64, project, tool string) stageWhere {
	fp, err := s.st.FolderProjectFor(uid, project)
	if err != nil || fp.Host == "" {
		return stageWhere{tool: tool}
	}
	host, err := s.st.ResolveMachineHostFor(uid, fp.Host)
	if err != nil {
		return stageWhere{tool: tool}
	}
	return stageWhere{host: host, tool: tool}
}

// existingOutcomeWhere is the stageWhere of a saved outcome.
func (s *server) existingOutcomeWhere(uid int64, agentID, tool string) stageWhere {
	host, err := s.agentMachine(uid, agentID)
	if err != nil {
		return stageWhere{tool: tool}
	}
	return stageWhere{host: host, tool: tool}
}

// addStageSkill gives a stage a skill the person can load now, while it has
// room for one more within the stage's skill and guidance limits, and within
// what its opening prompt can hold beside its own prompt, brief and criteria.
// matchedAt is set for a skill that came by a match, not a pin: one held by
// reference is then attached only where the stage's agent can read it.
func (s *server) addStageSkill(uid int64, st *gaffer.OutcomeStageInput, id string, size *int, own int, criteria []string, matchedAt *stageWhere) {
	if len(st.Skills) >= gaffer.MaxStageSkills {
		return
	}
	// A large skill is held by reference. A pinned one is judged at launch; a
	// matched one only where its agent can read it now.
	sk, err := s.stageSkill(uid, id)
	if err != nil {
		return
	}
	if matchedAt != nil && sk.Mode == skillbuddy.ModeInstalled {
		if s.stageSkillReachOn(uid, matchedAt.host, gaffer.StageAgent(*st, matchedAt.crew, matchedAt.tool), sk.Name) != "" {
			return
		}
	}
	n := len(skillbuddy.Prompt(sk))
	if !gaffer.GuidanceFits(own, criteria, *size+n) {
		return
	}
	sk.State = "selected"
	*size += n
	st.Skills = append(st.Skills, sk)
}
