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
// names always wins. The effort is filled only where the machine's last report
// lists it for the agent's chat, as the browser offers none the machine did
// not list: an older machine would refuse the start for it.

// startEfforts are the levels a chat can be asked for when its agent describes
// no thought-level setting: START_EFFORTS in web/src/lib/terminal/launchOptions.ts.
var startEfforts = []string{"low", "medium", "high"}

// launchDefaults is one account's favourites, the machine's last report and
// the account's saved Cline source: everything the rule reads.
type launchDefaults struct {
	favourites  []store.ModelFavourite
	caps        terminalproto.Capabilities
	clineSource string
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
	d := launchDefaults{favourites: favourites.Favourites, clineSource: profile.DefaultClineSource}
	// A machine that has not reported offers no effort.
	if reported, err := s.store.RemoteCapabilitiesFor(uid, agentID); err == nil {
		d.caps = reported.Capabilities
	}
	return d, nil
}

// presetStages gives every stage of pieces the model and effort its agent's
// default favourite carries, where the stage names none.
func (s *Service) presetStages(uid int64, agentID string, pieces []store.GafferOutcomeSession) error {
	d, err := s.launchDefaultsFor(uid, agentID)
	if err != nil {
		return err
	}
	for i := range pieces {
		for j := range pieces[i].Stages {
			stage := &pieces[i].Stages[j]
			stage.Model, stage.Effort = d.fill(stage.Tool, stage.Model, stage.Effort, stage.Provider)
		}
	}
	return nil
}

// fill is the model and effort a chat of tool starts on: the ones given, else
// those of the favourite marked as the agent's default. The effort is the
// agent's, not the model's, as in the browser.
func (d launchDefaults) fill(tool, model, effort, provider string) (string, string) {
	i := slices.IndexFunc(d.favourites, func(f store.ModelFavourite) bool { return f.AgentDefault && f.Tool == tool })
	if i < 0 {
		return model, effort
	}
	favourite := d.favourites[i]
	// A Cline model belongs to the billing source it was chosen under: it is never put on another.
	otherSource := tool == "cline" && d.clineSource != "" && provider != d.clineSource
	if model == "" && !otherSource {
		model = favourite.Model
	}
	if effort == "" && d.offersEffort(tool, favourite.Effort) {
		effort = favourite.Effort
	}
	return model, effort
}

// offersEffort reports whether the machine's last report shows that tool's
// chat takes this effort at start. It is launchEfforts for a chat in
// web/src/lib/terminal/launchOptions.ts.
func (d launchDefaults) offersEffort(tool, effort string) bool {
	if effort == "" || effort == "default" || !terminalproto.ChatTakesEffort(tool) || !d.caps.ACPStartOptions {
		return false
	}
	chat, ok := d.caps.ChatAgent(tool)
	if !ok {
		return false
	}
	for _, option := range chat.Options {
		if option.Category == terminalproto.AgentOptionThoughtLevel {
			return slices.Contains(option.Values, effort)
		}
	}
	return slices.Contains(startEfforts, effort)
}
