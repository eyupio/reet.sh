package api

import (
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

// resolveStageSkills fills stages the person left with no skills from their
// explicit preferences. A pin, favourite or matching tag is required: plain
// recommendations never enter a Factory stage on their own, so an account
// with no preferences keeps exactly the stages it approved.
func (s *server) resolveStageSkills(uid int64, objective string, sessions []gaffer.OutcomeSession) {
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
				if picked.Source != "personal" || len(st.Skills) >= 2 {
					continue
				}
				sk, err := s.buddyLoad(uid, picked.ID)
				if err != nil {
					continue
				}
				n := len(skillbuddy.Prompt(sk))
				if size+n > gaffer.MaxStageGuidanceBytes {
					continue
				}
				sk.State = "selected"
				size += n
				st.Skills = append(st.Skills, sk)
			}
		}
	}
}
