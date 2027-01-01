package api

import (
	"cmp"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The crew a work order may suggest: for a project's machine, each agent it
// can run as a Factory chat, the models its list holds and the efforts it
// offers. It is built from what the controller
// already keeps for Launch readiness, with no round trip to the machine, and
// says nothing about plan usage or which account is signed in.

// crewModelCap is how many of an agent's models the options name.
const crewModelCap = 12

type crewOption struct {
	Tool string `json:"tool"`
	Name string `json:"name"`
	// Models are the machine's list, favourites first, cut to crewModelCap;
	// MoreModels counts the rest. ModelsListed is false when the machine has
	// not listed this agent's models, so a model named for it is not checked.
	// ModelsPartial is true when the list is not every name the agent takes:
	// a model not in it is then checked only when the stage starts. Only
	// OpenCode's list can be whole: Claude Code takes `opus` and full ids alike.
	Models        []string `json:"models"`
	MoreModels    int      `json:"moreModels"`
	ModelsListed  bool     `json:"modelsListed"`
	ModelsPartial bool     `json:"modelsPartial"`
	// Efforts are the thinking levels the agent offers here. EffortsListed is
	// false when the machine names none for it, whether it does not describe
	// its agents' options or described none: an effort is then not checked
	// here, and the stage starts on the agent's default if it is not offered.
	Efforts       []string `json:"efforts"`
	EffortsListed bool     `json:"effortsListed"`
	// ModelEfforts are the levels of each of Models whose own differ from
	// Efforts, by the machine's list; an empty list is a model that takes none.
	ModelEfforts map[string][]string `json:"modelEfforts,omitempty"`
	// SignInNotFound is that the machine read the places the agent keeps a
	// sign-in and found none. It does not mean signed out: the agent may be
	// signed in another way. It is told to an MCP client and not to the page
	// or the outside-agent prompt, which say nothing about sign-ins.
	SignInNotFound bool     `json:"-"`
	all            []string // every model the list holds
	ordered        []string // Models without the cap
	// levels are the efforts of every model whose list says which it takes.
	levels map[string][]string
}

// errCrewProject is a project that is not the account's.
var errCrewProject = errors.New("That project is not available to this account. reet_list_factory_projects lists the projects there are.")

func (s *server) crewOptions(uid int64, projectID string) (options []crewOption, savedTiers []string, note string, err error) {
	project, err := s.st.FolderProjectFor(uid, projectID)
	if errors.Is(err, store.ErrFolderProjectNotFound) {
		return nil, nil, "", errCrewProject
	}
	if err != nil {
		return nil, nil, "", err
	}
	crew, err := s.st.GafferCrewFor(uid)
	if err != nil {
		return nil, nil, "", err
	}
	options, note, err = s.crewOptionsOn(uid, project.Host)
	return options, savedCrewTiers(crew), note, err
}

func savedCrewTiers(crew store.GafferCrew) []string {
	savedTiers := []string{}
	for _, tier := range []string{"light", "standard", "heavy"} {
		if crew.Tier(tier).Tool != "" {
			savedTiers = append(savedTiers, tier)
		}
	}
	return savedTiers
}

func reportedChatEfforts(caps terminalproto.Capabilities, chat terminalproto.ACPAgent) []string {
	levels := []string{}
	if caps.ACPStartOptions && caps.ACPAgentOptions {
		for _, o := range chat.Options {
			if o.Category == terminalproto.AgentOptionThoughtLevel {
				for _, v := range o.Values {
					if v != "" && v != "default" && !slices.Contains(levels, v) {
						levels = append(levels, v)
					}
				}
			}
		}
	}
	return levels
}

// crewOptionsOn is crewOptions for one machine, or one microVM.
func (s *server) crewOptionsOn(uid int64, agentID string) (options []crewOption, note string, err error) {
	options = []crewOption{}
	reported, err := s.st.RemoteCapabilitiesFor(uid, agentID)
	if errors.Is(err, store.ErrRemoteNotFound) || err == nil && !reported.Capabilities.ACP {
		return options, "This project's machine has not said which agents it can run, so leave crew out of the work order.", nil
	}
	if err != nil {
		return nil, "", err
	}
	s.kickModels(uid, agentID)
	caps := reported.Capabilities
	noSignIn := map[string]bool{}
	if kept, ok, err := s.st.MachineAccountsFor(uid, agentID); err != nil {
		return nil, "", err
	} else if ok {
		for _, a := range kept.Accounts {
			noSignIn[a.Tool] = a.State == terminalproto.AccountNone
		}
	}
	favourites, err := s.st.ModelFavouritesFor(uid)
	if err != nil {
		return nil, "", err
	}
	unlisted := false
	for _, tool := range terminalproto.LaunchTools() {
		chat, ok := caps.ChatAgent(tool)
		if !ok {
			continue
		}
		opt := crewOption{Tool: tool, Name: terminalproto.ToolName(tool), Models: []string{}, Efforts: []string{}, SignInNotFound: noSignIn[tool]}
		opt.Efforts = reportedChatEfforts(caps, chat)
		row, found, err := s.st.MachineModelsFor(uid, agentID, tool)
		if err != nil {
			return nil, "", err
		}
		// A read that failed keeps the last good list, which then refuses nothing.
		listed := row.State == store.MachineModelsListed
		if found && (listed || row.State == store.MachineModelsFailed && len(row.Models) > 0) {
			opt.ModelsListed, opt.ModelsPartial = true, row.More || !listed || tool != "opencode"
			opt.levels = map[string][]string{}
			for _, m := range row.Models {
				opt.all = append(opt.all, m.ID)
				if m.Efforts != nil {
					opt.levels[m.ID] = m.Efforts
				}
			}
			var first, rest []string
			for _, f := range favourites.Favourites {
				if f.Tool == tool && (opt.ModelsPartial || slices.Contains(opt.all, f.Model)) && !slices.Contains(first, f.Model) {
					first = append(first, f.Model)
				}
			}
			for _, m := range opt.all {
				if !slices.Contains(first, m) {
					rest = append(rest, m)
				}
			}
			opt.ordered = append(first, rest...)
			opt.Models = opt.ordered[:min(len(opt.ordered), crewModelCap)]
			opt.MoreModels = len(opt.ordered) - len(opt.Models)
			for _, m := range opt.Models {
				if own, differs := opt.ownEfforts(m); differs {
					if opt.ModelEfforts == nil {
						opt.ModelEfforts = map[string][]string{}
					}
					opt.ModelEfforts[m] = own
				}
			}
		} else {
			unlisted = true
		}
		opt.EffortsListed = len(opt.Efforts) > 0
		unlisted = unlisted || !opt.EffortsListed || opt.ModelsPartial
		options = append(options, opt)
	}
	if unlisted {
		note = "Where an agent's models or efforts are not listed, or its model list is partial, the machine has not listed them all: one named for that agent that is not listed is checked only when the stage starts."
	}
	return options, note, nil
}

// ownEfforts is the levels the machine's list gives model, and whether they
// differ from the agent's: false too when the list does not say.
func (o crewOption) ownEfforts(model string) (levels []string, differs bool) {
	levels, said := o.levels[model]
	return levels, said && !slices.Equal(levels, o.Efforts)
}

// crewProblems checks every first choice and backup of a work order's crew
// against the options, and names each item that the machine cannot take
// with what to choose from. It never drops an item.
func crewProblems(crew map[string]gaffer.WorkOrderMember, options []crewOption) []string {
	problems := []string{}
	for _, tier := range []string{"light", "standard", "heavy"} {
		member, ok := crew[tier]
		if !ok {
			continue
		}
		who := append([]gaffer.WorkOrderMember{member}, member.Backups...)
		for n, one := range who {
			place := "the " + tier + " tier"
			if n > 0 {
				place = "backup " + strconv.Itoa(n) + " of the " + tier + " tier"
			}
			problems = append(problems, crewMemberProblems(one, place, options)...)
		}
	}
	return problems
}

// slashModelTools are the agents whose model names hold a slash as a matter of
// course (provider/model), so a slash in their models is never remarked on.
var slashModelTools = []string{"opencode", "cline"}

// crewNotes is advice, never a problem: for each first choice or backup that names an effort for an agent that
// lists none, it says the effort is not checked, and for one whose model the machine's list says does not take the
// effort, that the stage starts on another. For each one whose
// model holds a slash on an agent that lists its efforts, where the last part
// is not one of them, it says that part was read as part of the model name. A
// mistyped effort ("gpt-6.1-sol/extreme") is read that way, and an agent whose
// models are not listed would only refuse it when the stage starts. line is the
// line of the crew: header. A model the machine itself lists is never noted.
func crewNotes(crew map[string]gaffer.WorkOrderMember, options []crewOption, line int) []string {
	notes := []string{}
	for _, tier := range []string{"light", "standard", "heavy"} {
		member, ok := crew[tier]
		if !ok {
			continue
		}
		for n, one := range append([]gaffer.WorkOrderMember{member}, member.Backups...) {
			at := slices.IndexFunc(options, func(o crewOption) bool { return o.Tool == one.Tool })
			who := tier
			if n > 0 {
				who += " backup " + strconv.Itoa(n)
			}
			var levels []string
			said := false
			if at >= 0 {
				levels, said = options[at].levels[one.Model]
			}
			if said && terminalproto.CrewEffortWord(one.Effort) && !slices.Contains(levels, one.Effort) {
				// An effort the agent does not offer either is a problem already (crewMemberProblems).
				if !options[at].EffortsListed || slices.Contains(options[at].Efforts, one.Effort) {
					note := "the machine's list gives " + one.Model + " these efforts: " + strings.Join(levels, ", ") + ". “" + one.Effort + "” is not one, so the stage starts on the nearest lower level, or on the agent's default."
					if len(levels) == 0 {
						note = "the machine's list says " + one.Model + " takes no effort, so the stage starts on the agent's default, not “" + one.Effort + "”."
					}
					notes = append(notes, "Line "+strconv.Itoa(line)+", "+who+": "+note)
				}
			} else if at >= 0 && !said && one.Effort != "" && !options[at].EffortsListed {
				notes = append(notes, "Line "+strconv.Itoa(line)+", "+who+": "+options[at].Name+" lists no efforts on this machine, so “"+one.Effort+"” is not checked. The stage starts on the nearest level the agent offers, or on its own default.")
			}
			cut := strings.LastIndex(one.Model, "/")
			if at < 0 || cut < 0 || slices.Contains(slashModelTools, one.Tool) {
				continue
			}
			opt, last := options[at], one.Model[cut+1:]
			if !opt.EffortsListed || slices.Contains(opt.Efforts, last) || slices.Contains(opt.all, one.Model) {
				continue
			}
			notes = append(notes, "Line "+strconv.Itoa(line)+", "+who+": “"+last+"” was read as part of the model name “"+one.Model+"”, not as an effort. "+opt.Name+" offers these efforts: "+strings.Join(opt.Efforts, ", ")+". If you meant one, correct it; the start still goes ahead as written.")
		}
	}
	return notes
}

// crewMemberProblems is what the options say one agent, model and effort,
// chosen for place, cannot be. A stage changed over MCP is checked by it too.
func crewMemberProblems(one gaffer.WorkOrderMember, place string, options []crewOption) []string {
	var names, problems []string
	for _, o := range options {
		names = append(names, o.Name+" ("+o.Tool+")")
	}
	at := slices.IndexFunc(options, func(o crewOption) bool { return o.Tool == one.Tool })
	if at < 0 {
		line := terminalproto.ToolName(one.Tool) + " for " + place + " is not an agent this project's machine can run as a Factory chat now."
		if len(names) == 0 {
			line += " The machine has not said which agents it can run, so leave crew out."
		} else {
			line += " Choose one of: " + strings.Join(names, ", ") + "."
		}
		return []string{line}
	}
	opt := options[at]
	if one.Model != "" && opt.ModelsListed && !opt.ModelsPartial && !slices.Contains(opt.all, one.Model) {
		list := strings.Join(opt.Models, ", ")
		if opt.MoreModels > 0 {
			list += " and " + strconv.Itoa(opt.MoreModels) + " more"
		}
		problems = append(problems, "The model "+one.Model+" for "+place+" is not in the machine's list for "+opt.Name+". Choose one of: "+list+", or leave the model out.")
	}
	// The chosen model's own levels are read too: it can take one the agent's list lacks.
	levels, said := opt.levels[one.Model]
	if one.Effort != "" && opt.EffortsListed && !slices.Contains(opt.Efforts, one.Effort) && !slices.Contains(levels, one.Effort) {
		model := ""
		if said {
			model = " for " + one.Model
		} else {
			levels = opt.Efforts
		}
		choose := "Choose one of: " + strings.Join(levels, ", ") + ", or leave the effort out."
		if len(levels) == 0 {
			choose = "Leave the effort out."
		}
		problems = append(problems, opt.Name+" does not offer "+one.Effort+" effort"+model+" on this machine, for "+place+". "+choose)
	}
	return problems
}

// applyWorkOrderCrew gives the stages of each tier the crew names its first
// choice and backups, for this outcome only. A tier that names no backups
// keeps the saved crew's for it; outcomePieces drops one that is the first
// choice itself. Other tiers are left to the saved crew. A pipeline with
// criteria gets its verify stage first, so that stage follows its tier too.
func applyWorkOrderCrew(pipelines []gaffer.OutcomeSession, crew map[string]gaffer.WorkOrderMember, saved store.GafferCrew) {
	for i := range pipelines {
		pipelines[i].Stages = gaffer.WithVerifyStage(pipelines[i].Stages, len(pipelines[i].Criteria) > 0)
		for j := range pipelines[i].Stages {
			st := &pipelines[i].Stages[j]
			tier := st.Tier
			if tier == "" {
				tier = gaffer.DefaultStageTier(st.Kind)
			}
			member, ok := crew[tier]
			if !ok || st.Tool != "" {
				continue
			}
			st.Tool, st.Model, st.Effort = member.Tool, member.Model, member.Effort
			st.Backup, st.More = saved.Tier(tier).Backup, saved.Tier(tier).More
			if len(member.Backups) > 0 {
				var spares []store.GafferStageAgent
				for _, b := range member.Backups {
					spares = append(spares, store.GafferStageAgent{Tool: b.Tool, Model: b.Model, Effort: b.Effort})
				}
				st.Backup, st.More = &spares[0], spares[1:]
			}
		}
	}
}

// crewNoSignInNote says what sign_in_not_found means and does not. Said once, however many agents have it.
const crewNoSignInNote = "sign_in_not_found means the machine read the places the agent keeps a sign-in and no sign-in was found. The agent may be signed in another way, such as an API key, and a start does not ask, so it is still offered. If it is not signed in, its stage fails when it starts."

// mcpCrewOptions is the crew options as an MCP client reads them. With agent
// it is that one agent's, with every model the list holds as a page of items.
func (s *server) mcpCrewOptions(access mcpAccess, projectID, agent string, args map[string]any) (map[string]any, error) {
	uid := access.User.ID
	machine, _ := args["machine"].(string)
	if (machine == "") == (projectID == "") {
		return nil, errors.New("Name exactly one of project_id or machine.")
	}
	var project store.FolderProject
	if projectID != "" {
		var err error
		project, err = s.st.FolderProjectFor(uid, projectID)
		if err != nil {
			return nil, errCrewProject
		}
		machine = project.Host
	} else {
		machines, err := s.st.SyncAgentsToStartOnFor(uid)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(machines, func(m store.SyncAgent) bool { return m.ID == machine && m.ParentID == "" }) {
			return nil, errors.New("Use a machine id from reet_list_machines.")
		}
	}
	options, note, err := s.crewOptionsOn(uid, machine)
	if err != nil {
		return nil, err
	}
	crew, err := s.st.GafferCrewFor(uid)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"machine": machine, "saved_tiers": savedCrewTiers(crew), "note": note}
	var accounts []terminalproto.AgentAccount
	below := cmp.Or(crew.BalanceBelow, gaffer.DefaultBalanceBelow)
	now := time.Now()
	if access.canWrite() {
		kept, _, err := s.st.MachineAccountsFor(uid, machine)
		if err != nil {
			return nil, err
		}
		accounts = kept.Accounts
		prefs, err := s.crewPreferences(uid, project, crew)
		if err != nil {
			return nil, err
		}
		meta["preferences"], meta["balance_below"] = prefs, below
	}
	agents, tools := []map[string]any{}, []string{}
	anyNoSignIn := false
	for _, o := range options {
		tools = append(tools, o.Tool)
		if agent != "" && agent != o.Tool {
			continue
		}
		row := map[string]any{"tool": o.Tool, "name": o.Name, "models_listed": o.ModelsListed, "models_partial": o.ModelsPartial, "efforts": o.Efforts, "efforts_listed": o.EffortsListed}
		if access.canWrite() {
			row["balance"] = gaffer.RemainingBalance(accounts, o.Tool, "", below, now)
		}
		if o.SignInNotFound {
			row["sign_in_not_found"], anyNoSignIn = true, true
		}
		if agent != "" {
			items := []any{}
			for _, m := range o.ordered {
				item := map[string]any{"model": m}
				if access.canWrite() {
					item["balance"] = gaffer.RemainingBalance(accounts, o.Tool, m, below, now)
				}
				if own, differs := o.ownEfforts(m); differs {
					item["efforts"] = own
				}
				items = append(items, item)
			}
			maps.Copy(row, meta)
			if o.SignInNotFound {
				row["note"] = strings.TrimSpace(note + " " + crewNoSignInNote)
			}
			return mcpPage(items, args, row)
		}
		if access.canWrite() {
			balances := map[string]gaffer.PlanBalance{}
			for _, model := range o.Models {
				balances[model] = gaffer.RemainingBalance(accounts, o.Tool, model, below, now)
			}
			row["model_balances"] = balances
		}
		row["models"], row["more_models"] = o.Models, o.MoreModels
		if len(o.ModelEfforts) > 0 {
			row["model_efforts"] = o.ModelEfforts
		}
		agents = append(agents, row)
	}
	if agent != "" {
		return nil, errors.New("This project's machine cannot run " + agent + " as a Factory chat now. Agents it can run: " + cmp.Or(strings.Join(tools, ", "), "none") + ".")
	}
	if anyNoSignIn {
		note = strings.TrimSpace(note + " " + crewNoSignInNote)
	}
	meta["agents"], meta["note"] = agents, note
	return meta, nil
}

// gafferCrewOptions is the crew options for the outside-agent prompt.
func (s *server) gafferCrewOptions(w http.ResponseWriter, r *http.Request) {
	options, saved, note, err := s.crewOptions(s.uid(r), r.URL.Query().Get("project"))
	if errors.Is(err, errCrewProject) {
		writeErr(w, 404, "That project is not available to this account.")
		return
	}
	if err != nil {
		writeErr(w, 500, "The machine's agents could not be read.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"agents": options, "savedTiers": saved, "note": note})
}

// Project paths, starter prompts, billing sources and account identities
// stay on the controller. Only send choices relevant to scheduling.
func (s *server) crewPreferences(uid int64, project store.FolderProject, crew store.GafferCrew) (map[string]any, error) {
	p, err := s.st.ProfileFor(uid)
	if err != nil {
		return nil, err
	}
	f, err := s.st.ModelFavouritesFor(uid)
	if err != nil {
		return nil, err
	}
	tiers := map[string][]store.GafferStageAgent{}
	for _, name := range savedCrewTiers(crew) {
		t := crew.Tier(name)
		choices := []store.GafferStageAgent{{Tool: t.Tool, Model: t.Model, Effort: t.Effort}}
		for _, b := range store.Spares(t.Backup, t.More) {
			choices = append(choices, store.GafferStageAgent{Tool: b.Tool, Model: b.Model, Effort: b.Effort})
		}
		tiers[name] = choices
	}
	out := map[string]any{
		"session":    store.GafferStageAgent{Tool: p.DefaultTool, Model: p.DefaultModel, Effort: p.DefaultEffort},
		"favourites": f.Favourites, "efforts": f.Efforts, "tiers": tiers,
	}
	if project.ID != "" {
		out["project"] = store.GafferStageAgent{Tool: project.DefaultTool, Model: project.DefaultModel, Effort: project.DefaultEffort}
	}
	return out, nil
}
