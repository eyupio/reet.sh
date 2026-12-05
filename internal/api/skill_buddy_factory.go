package api

import (
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

// resolveStageSkills fills stages the person left with no skills from their
// explicit preferences. A pin, favourite or matching tag is required: plain
// recommendations never enter a Factory stage on their own, so an account
// with no preferences keeps exactly the stages it approved.
//
// A pipeline with criteria is given its verify stage here, where skills can be
// loaded, and a verify stage with none takes the person's verify skills from
// their crew. Its pipeline's or pathway's own choice came first.
func (s *server) resolveStageSkills(uid int64, objective string, sessions []gaffer.OutcomeSession) {
	if crew, err := s.st.GafferCrewFor(uid); err == nil && len(crew.VerifySkills) > 0 {
		for i := range sessions {
			sessions[i].Stages = gaffer.WithVerifyStage(sessions[i].Stages, len(sessions[i].Criteria) > 0)
			for j := range sessions[i].Stages {
				if st := &sessions[i].Stages[j]; st.Kind == "verify" && len(st.Skills) == 0 {
					size := 0
					for _, id := range crew.VerifySkills {
						s.addStageSkill(uid, st, id, &size, len(st.Prompt)+len(st.Brief), sessions[i].Criteria)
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
			if len(st.Skills) > 0 {
				continue
			}
			stage := st.Kind
			if stage == gaffer.CustomStage {
				stage = ""
			}
			task := sessions[i].Title + " " + sessions[i].Prompt + " " + st.Name + " " + st.Prompt + " " + st.Brief + " " + objective
			res := skillbuddy.Resolve(skillbuddy.MatchContext{Task: task, Stage: stage}, catalogue, prefs)
			if res.UsedDefault {
				continue
			}
			size := 0
			for _, picked := range res.Skills {
				if picked.Source == "personal" {
					s.addStageSkill(uid, st, picked.ID, &size, len(st.Prompt)+len(st.Brief), sessions[i].Criteria)
				}
			}
		}
	}
}

// addStageSkill gives a stage a skill the person can load now, while it has
// room for one more within the stage's skill and guidance limits, and within
// what its opening prompt can hold beside its own prompt, brief and criteria.
func (s *server) addStageSkill(uid int64, st *gaffer.OutcomeStageInput, id string, size *int, own int, criteria []string) {
	if len(st.Skills) >= gaffer.MaxStageSkills {
		return
	}
	sk, err := s.buddyLoad(uid, id)
	if err != nil {
		return
	}
	n := len(skillbuddy.Prompt(sk))
	if !gaffer.GuidanceFits(own, criteria, *size+n) {
		return
	}
	sk.State = "selected"
	*size += n
	st.Skills = append(st.Skills, sk)
}
