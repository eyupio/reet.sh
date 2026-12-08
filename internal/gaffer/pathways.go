package gaffer

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A pathway is a person's saved, ordered line of stages. This file decides what
// a sound line is and manages the account's pathways.

const (
	CustomStage           = "custom"
	MaxPathwayStages      = 12
	MaxPathwayNameRunes   = 60
	MaxStageNameRunes     = 40
	MaxPathwayDescBytes   = 300
	MaxStagePromptBytes   = 4000
	MaxStageSkills        = 2
	MaxStageGuidanceBytes = 6000
)

// stageFixedBytes is what reet's own sentences take of a stage's opening
// prompt, whatever the stage: its instruction, the boundary, the notes for a
// stage done again (its sent-back reason kept at 400 bytes) or after a usage
// limit, the lead-ins and the names of the later stages. The largest measured
// is about 1,500 bytes. It does NOT reserve the outcome's images line, nor the
// names of a split stage's parts and of custom stages when they are at their
// longest (80 and 40 runes). Where those push a stage over, GuidanceFits can
// accept a skill that the stage then does not start with; the stage stops at
// start with its note, which names the cause. It is not larger because one
// full skill beside ten long acceptance criteria must still be accepted.
const stageFixedBytes = 1800

// GuidanceFits reports whether guidance bytes of skills can be sent whole in a
// stage's opening prompt: within the stage's skill limit, and with the stage's
// own prompt and brief (own bytes), the criteria and reet's own sentences still
// inside MaxOutcomePromptBytes.
func GuidanceFits(own int, criteria []string, guidance int) bool {
	list := make([]store.GafferCriterion, len(criteria))
	for i, c := range criteria {
		list[i].Text = c
	}
	return guidance <= MaxStageGuidanceBytes && own+len(criteriaPrompt(list))+guidance+stageFixedBytes <= MaxOutcomePromptBytes
}

// validPathwayOrder reports the first broken order rule for stage labels in
// order, or "" when the order is sound. Custom stages sit anywhere.
func validPathwayOrder(kinds []string) string {
	seen := map[string]bool{}
	for i, k := range kinds {
		if k == CustomStage {
			continue
		}
		if seen[k] {
			return "A stage can appear only once: " + k + " is there twice."
		}
		seen[k] = true
		if (k == "babysit" || k == "merge") && !slices.Contains(kinds[:i], "pr") {
			return "A " + k + " stage needs a pr stage before it."
		}
		if k == "merge" && i != len(kinds)-1 {
			return "The merge stage has to come last."
		}
		if k != "merge" && seen["verify"] && k != "verify" {
			return "The verify stage comes after every stage of work, before the merge."
		}
	}
	return ""
}

// cleanPathway trims and checks p, returning it ready to save.
func cleanPathway(p store.GafferPathway) (store.GafferPathway, error) {
	p.Name, p.Description = strings.TrimSpace(p.Name), strings.TrimSpace(p.Description)
	if !terminalproto.ValidTitle(p.Name) || utf8.RuneCountInString(p.Name) > MaxPathwayNameRunes {
		return p, invalid("name", "Give the pathway a name of up to 60 plain characters.")
	}
	if p.Description != "" && (len(p.Description) > MaxPathwayDescBytes || !store.ValidWorkerText(p.Description)) {
		return p, invalid("description", "Keep the description to 300 bytes of plain text.")
	}
	if len(p.Stages) == 0 || len(p.Stages) > MaxPathwayStages {
		return p, invalid("stages", "A pathway needs 1 to 12 stages.")
	}
	stages := make([]store.GafferPathwayStage, len(p.Stages))
	kinds := make([]string, len(stages))
	var names []string
	for i, st := range p.Stages {
		st.Name, st.Prompt = strings.TrimSpace(st.Name), strings.TrimSpace(st.Prompt)
		kinds[i] = st.Kind
		if st.Kind == CustomStage {
			if !terminalproto.ValidTitle(st.Name) || utf8.RuneCountInString(st.Name) > MaxStageNameRunes {
				return p, invalid("stages", "Give each custom stage a name of up to 40 plain characters.")
			}
			if st.Name == "" || strings.EqualFold(st.Name, CustomStage) || slices.ContainsFunc(StageKinds, func(k string) bool { return strings.EqualFold(k, st.Name) }) {
				return p, invalid("stages", "A custom stage cannot be named after a built-in stage: "+st.Name+".")
			}
			if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, st.Name) }) {
				return p, invalid("stages", "Two custom stages are named "+st.Name+". Give each its own name.")
			}
			names = append(names, st.Name)
			if st.Prompt == "" {
				return p, invalid("stages", "The custom stage "+st.Name+" needs a prompt.")
			}
		} else if !slices.Contains(StageKinds, st.Kind) {
			return p, invalid("stages", "Stage "+st.Kind+" is not one reet knows.")
		} else if st.Name != "" {
			return p, invalid("stages", "Only a custom stage has its own name.")
		}
		if len(st.Prompt) > MaxStagePromptBytes || st.Prompt != "" && !terminalproto.ValidPrompt(st.Prompt) {
			return p, invalid("stages", "Keep each stage's prompt to 4,000 bytes of plain text.")
		}
		if st.Agent != nil && st.Tier != "" {
			return p, invalid("stages", "Give a stage a tier or an agent, not both.")
		}
		if st.Agent != nil {
			a := *st.Agent
			a.Model, a.Effort, a.Provider = strings.TrimSpace(a.Model), strings.TrimSpace(a.Effort), strings.TrimSpace(a.Provider)
			if !terminalproto.ReviewedChatTool(a.Tool) || a.Model != "" && !terminalproto.ValidModel(a.Model) || a.Effort != "" && !terminalproto.ValidModel(a.Effort) {
				return p, invalid("stages", "Choose an agent, model and effort reet offers for each stage.")
			}
			if a.Provider != "" && (!terminalproto.ToolTakesProvider(a.Tool) || !terminalproto.ValidProvider(a.Provider)) {
				return p, invalid("stages", "That agent does not take a provider.")
			}
			st.Agent = &a
		} else if st.Tier == "" {
			st.Tier = DefaultStageTier(st.Kind)
		} else if !validStageTier(st.Tier) {
			return p, invalid("stages", "A stage's tier is light, standard or heavy.")
		}
		if len(st.Skills) > MaxStageSkills {
			return p, invalid("stages", "A stage can use up to 2 skills.")
		}
		skills := make([]string, len(st.Skills))
		for j, id := range st.Skills {
			if skills[j] = strings.TrimSpace(id); skills[j] == "" || slices.Contains(skills[:j], skills[j]) {
				return p, invalid("stages", "A stage's skills must each be named once.")
			}
		}
		if len(skills) > 0 {
			st.Skills = skills
		}
		stages[i] = st
	}
	if msg := validPathwayOrder(kinds); msg != "" {
		return p, invalid("stages", msg)
	}
	p.Stages = stages
	return p, nil
}

func (s *Service) Pathways(uid int64) ([]store.GafferPathway, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return nil, err
	}
	return s.store.GafferPathwaysFor(uid)
}

func (s *Service) Pathway(uid int64, id string) (store.GafferPathway, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferPathway{}, err
	}
	return s.store.GafferPathwayFor(uid, id)
}

// SavePathway saves p after checking it. An empty ID makes a new pathway; an
// existing one is replaced only if it is still as it was at readAt.
func (s *Service) SavePathway(uid int64, p store.GafferPathway, readAt int64) (store.GafferPathway, error) {
	if _, err := s.chatPrincipal(uid); err != nil {
		return store.GafferPathway{}, err
	}
	p, err := cleanPathway(p)
	if err != nil {
		return p, err
	}
	if p.ID == "" {
		if p.ID, err = newChatID(); err != nil {
			return p, err
		}
	}
	return s.store.SaveGafferPathwayFor(uid, p, readAt)
}

func (s *Service) DeletePathway(uid int64, id string) error {
	if _, err := s.chatPrincipal(uid); err != nil {
		return err
	}
	return s.store.DeleteGafferPathwayFor(uid, id)
}

// pathwayStages turns p into stage inputs with each stage's skills loaded as
// they are approved now. Every reason it cannot is returned, one sentence each.
func pathwayStages(p store.GafferPathway, load SkillLoader) ([]OutcomeStageInput, []string) {
	var problems []string
	out := make([]OutcomeStageInput, len(p.Stages))
	for i, st := range p.Stages {
		in := OutcomeStageInput{Kind: st.Kind, Name: st.Name, Prompt: st.Prompt}
		if a := st.Agent; a != nil {
			in.Tool, in.Model, in.Effort, in.Provider = a.Tool, a.Model, a.Effort, a.Provider
		} else {
			in.Tier = st.Tier
		}
		label := st.Kind
		if st.Name != "" {
			label = st.Name
		}
		size := 0
		for _, id := range st.Skills {
			sk, err := load(id)
			if err != nil {
				problems = append(problems, fmt.Sprintf("The %s pathway cannot use the skill %s in its %s stage: %s", p.Name, skillLabel(st, id), label, err.Error()))
				continue
			}
			sk.State = "selected"
			size += len(skillbuddy.Prompt(sk))
			in.Skills = append(in.Skills, sk)
			if size > MaxStageGuidanceBytes {
				problems = append(problems, fmt.Sprintf("The %s pathway's %s stage has more guidance than fits in 6,000 bytes, with the skill %s. Use shorter skills.", p.Name, label, skillLabel(st, id)))
				break
			}
			if !GuidanceFits(len(st.Prompt), nil, size) {
				problems = append(problems, fmt.Sprintf("The %s pathway's %s stage has more instructions and guidance than fit in one opening prompt, with the skill %s. Shorten the stage's prompt or use shorter skills.", p.Name, label, skillLabel(st, id)))
				break
			}
		}
		out[i] = in
	}
	return out, problems
}

// SkillsShapeOK reports whether a list of skill ids is one a stage or crew can
// hold: no more than MaxStageSkills, none blank, none named twice. A caller
// that would load the skills checks this first, so a malformed list is refused
// in the save's own words rather than by a skill that happens to be missing.
func SkillsShapeOK(ids []string) bool {
	if len(ids) > MaxStageSkills {
		return false
	}
	for j, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return false
		}
		for _, other := range ids[:j] {
			if strings.TrimSpace(other) == id {
				return false
			}
		}
	}
	return true
}

// skillLabel is a stage's skill by the name it had when the pathway was saved,
// or its id when none was kept.
func skillLabel(st store.GafferPathwayStage, id string) string {
	if name := st.SkillNames[id]; name != "" {
		return name
	}
	return id
}

// PathwayProblems lists what would refuse a start on p, for the "!" mark in
// the pathway list: one sentence each, none when it is sound.
func (s *Service) PathwayProblems(p store.GafferPathway, load SkillLoader) []string {
	_, problems := pathwayStages(p, load)
	return problems
}

// UsePathway gives every session the pathway's stages as it is saved now,
// with each stage's skills loaded. A session that already has stages, a
// missing or disabled pathway and a stage whose skills cannot be had or do not
// fit are refused, and nothing is changed.
func (s *Service) UsePathway(uid int64, id string, sessions []OutcomeSession, load SkillLoader) error {
	if _, err := s.chatPrincipal(uid); err != nil {
		return err
	}
	for _, item := range sessions {
		if len(item.Stages) > 0 {
			return invalid("pathway", "A pipeline takes a pathway or its own stages, not both.")
		}
	}
	p, err := s.store.GafferPathwayFor(uid, id)
	if errors.Is(err, store.ErrNotFound) {
		return invalid("pathway", "That pathway is not available. Choose another.")
	}
	if err != nil {
		return err
	}
	if !p.Enabled {
		return invalid("pathway", "The "+p.Name+" pathway is switched off. Switch it on to use it.")
	}
	stages, problems := pathwayStages(p, load)
	if len(problems) > 0 {
		return invalid("pathway", problems[0])
	}
	for i := range sessions {
		cloned := make([]OutcomeStageInput, len(stages))
		for j, st := range stages {
			st.Skills = slices.Clone(st.Skills)
			cloned[j] = st
		}
		if err := applyPathwayStageOverrides(cloned, sessions[i].StageOverrides); err != nil {
			return err
		}
		sessions[i].Stages = cloned
		sessions[i].Pathway = &store.GafferPathwayRef{ID: p.ID, Name: p.Name}
	}
	return nil
}

// applyPathwayStageOverrides applies per-stage worker and skill overrides to a
// cloned pathway stage list for one planned pipeline.
func applyPathwayStageOverrides(stages []OutcomeStageInput, overrides []OutcomeStageOverride) error {
	if len(overrides) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(overrides))
	for _, ov := range overrides {
		if ov.Index < 0 || ov.Index >= len(stages) {
			return invalid("stageOverrides", "That stage override does not match a stage in this pathway.")
		}
		if seen[ov.Index] {
			return invalid("stageOverrides", "Override each stage of a pathway at most once.")
		}
		seen[ov.Index] = true
		st := &stages[ov.Index]
		tool := strings.TrimSpace(ov.Tool)
		model := strings.TrimSpace(ov.Model)
		effort := strings.TrimSpace(ov.Effort)
		provider := strings.TrimSpace(ov.Provider)
		if tool != "" {
			st.Tool, st.Model, st.Effort, st.Provider = tool, model, effort, provider
			st.Backup, st.More = nil, nil
		} else if model != "" || effort != "" || provider != "" {
			return invalid("stageOverrides", "Choose an agent when overriding a stage’s model, effort or billing source.")
		}
		if ov.SkillIDs != nil {
			ids := slices.Clone(*ov.SkillIDs)
			st.SkillIDs = &ids
			st.Skills = nil
		}
	}
	return nil
}
