package gaffer

import (
	"slices"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What a stage that names no model or effort starts on.
//
// The browser fills a model and an effort the person did not choose from the
// favourite they marked as the agent's default (resolveLaunchDefaults in
// web/src/lib/models.ts). A stage made by the Factory page, a work order or an
// MCP client names none of its own unless someone chose, so without this it ran
// on the agent's own settings whatever the person had marked. What a stage
// names always wins.
//
// The server's rule is the browser's, with two differences. An effort is
// filled only where the machine's last report lists it for the model or, where
// it does not say what the model takes, for the agent's chat, so the launch rule (effortNotReported) never drops it and
// a machine that describes no agent options is not sent one it may refuse. And
// the browser leaves the effort empty for an agent whose catalogue says it
// takes none in a terminal (OpenCode), where a chat of that agent can take one
// and the server fills it.

// launchDefaults is one account's favourites, the machine's last report and
// the account's saved Cline source: everything the rule reads.
type launchDefaults struct {
	favourites  []store.ModelFavourite
	efforts     map[string]string
	caps        terminalproto.Capabilities
	clineSource string
	// modelEfforts is the levels the machine's model list gives a model. Nil says nothing of any.
	modelEfforts func(tool, model string) (levels []string, said bool)
}

func (s *Service) launchDefaultsFor(uid int64, agentID string) (launchDefaults, error) {
	favourites, err := s.store.ModelFavouritesFor(uid)
	if err != nil {
		return launchDefaults{}, err
	}
	profile, err := s.store.ProfileFor(uid)
	if err != nil {
		return launchDefaults{}, err
	}
	d := launchDefaults{favourites: favourites.Favourites, efforts: favourites.Efforts, clineSource: profile.DefaultClineSource,
		modelEfforts: func(tool, model string) ([]string, bool) { return s.modelEfforts(uid, agentID, tool, model) }}
	// A machine that has not reported offers no effort.
	if reported, err := s.store.RemoteCapabilitiesFor(uid, agentID); err == nil {
		d.caps = reported.Capabilities
	}
	return d, nil
}

// SessionDefaults is the model and effort a chat of tool on agentID starts
// on when the request names none: the agent's starred default, as a Factory
// stage gets it. A value the request names is kept.
func (s *Service) SessionDefaults(uid int64, agentID, tool, model, effort string) (string, string, error) {
	d, err := s.launchDefaultsFor(uid, agentID)
	if err != nil {
		return model, effort, err
	}
	model, effort = d.fill(tool, model, effort, "")
	return model, effort, nil
}

// presetStages gives every stage of pieces, and the backups it can move to,
// the model and effort its agent's default favourite carries, where they name
// none.
func (s *Service) presetStages(uid int64, agentID string, pieces []store.GafferOutcomeSession) error {
	d, err := s.launchDefaultsFor(uid, agentID)
	if err != nil {
		return err
	}
	for i := range pieces {
		for j := range pieces[i].Stages {
			d.preset(&pieces[i].Stages[j])
		}
	}
	return nil
}

// preset is presetStages for one stage.
func (d launchDefaults) preset(stage *store.GafferOutcomeStage) {
	stage.Model, stage.Effort = d.fill(stage.Tool, stage.Model, stage.Effort, stage.Provider)
	stage.Backup, stage.More = d.spares(stage.Backup, stage.More)
}

// fill is the model and effort a chat of tool starts on: the ones given, else
// the agent's default model and the agent's default effort. The effort is the
// agent's, not the model's, as in the browser: an agent can have one without
// the other.
func (d launchDefaults) fill(tool, model, effort, provider string) (string, string) {
	var favourite store.ModelFavourite
	if i := slices.IndexFunc(d.favourites, func(f store.ModelFavourite) bool { return f.AgentDefault && f.Tool == tool }); i >= 0 {
		favourite = d.favourites[i]
	}
	if kept := d.efforts[tool]; kept != "" {
		favourite.Effort = kept
	}
	// A Cline model belongs to the billing source it was chosen under: it is never put on another.
	otherSource := tool == "cline" && d.clineSource != "" && provider != d.clineSource
	if model == "" && !otherSource {
		model = favourite.Model
	}
	if effort == "" && d.offersEffort(tool, model, favourite.Effort) {
		effort = favourite.Effort
	}
	return model, effort
}

// offersEffort reports whether the machine's last report lists effort for a
// chat of tool on model: the one gate the launch rule uses, read the same way, so what is filled is never dropped when the stage starts.
func (d launchDefaults) offersEffort(tool, model, effort string) bool {
	if effort == "" || effort == "default" || !terminalproto.ChatTakesEffort(tool) {
		return false
	}
	if d.modelEfforts != nil && d.caps.ACP && d.caps.ACPStartOptions {
		if levels, said := d.modelEfforts(tool, model); said {
			return slices.Contains(levels, effort)
		}
	}
	said, _ := reportedEffort(d.caps, tool, effort)
	// OpenCode lists its levels only once a model is chosen; a refusal at start is retried on the default (outcome_effort.go).
	return said == effortListed || said == effortUnsaid && tool == "opencode" && d.caps.ACP && d.caps.ACPStartOptions && slices.Contains([]string{"low", "medium", "high"}, effort)
}

// spares is a stage's backups with their defaults filled in, as copies: a
// stage moved onto a backup starts on what the plan showed for it.
func (d launchDefaults) spares(backup *store.GafferStageAgent, more []store.GafferStageAgent) (*store.GafferStageAgent, []store.GafferStageAgent) {
	fill := func(a store.GafferStageAgent) store.GafferStageAgent {
		a.Model, a.Effort = d.fill(a.Tool, a.Model, a.Effort, a.Provider)
		return a
	}
	if backup != nil {
		one := fill(*backup)
		backup = &one
	}
	if more != nil {
		more = slices.Clone(more)
		for i := range more {
			more[i] = fill(more[i])
		}
	}
	return backup, more
}

// crew is the saved crew as its stages start: each tier's first choice and
// backups with the agent's defaults filled in. A stage is judged to be still
// its tier's crew member against this (raiseTier), not against the crew as
// saved, which names no model where the stage now has one.
func (d launchDefaults) crew(c store.GafferCrew) store.GafferCrew {
	for _, tier := range []*store.GafferCrewTier{&c.Light, &c.Standard, &c.Heavy} {
		tier.Model, tier.Effort = d.fill(tier.Tool, tier.Model, tier.Effort, tier.Provider)
		tier.Backup, tier.More = d.spares(tier.Backup, tier.More)
	}
	return c
}
