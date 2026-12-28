package gaffer

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// MaxWorkOrderBytes is the most text a work order may be.
const MaxWorkOrderBytes = 64 << 10

// DefaultWorkOrderStages are the stages a pipeline runs when it names none,
// here and in reet_start_outcome.
var DefaultWorkOrderStages = []string{"code", "review", "test", "pr", "babysit", "merge"}

const workOrderPrefix = "reet: work-order/"

// MaxWorkOrderBackups is how many backups one tier of a work order's crew may name.
const MaxWorkOrderBackups = store.MaxGafferBackups

type WorkOrderMember struct {
	Tool   string `json:"tool"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// Backups replace the saved crew's backups for the tier, in the order
	// they are tried. A backup has none of its own.
	Backups []WorkOrderMember `json:"backups,omitempty"`
}

type WorkOrderProblem struct {
	Line int    `json:"line"` // 1-based; 0 when it is about the whole text
	Text string `json:"text"`
}

type WorkOrder struct {
	Objective string                     `json:"objective"`
	Project   string                     `json:"project,omitempty"`
	Pathway   string                     `json:"pathway,omitempty"`
	Continues string                     `json:"continues,omitempty"`
	Crew      map[string]WorkOrderMember `json:"crew,omitempty"` // key: light|standard|heavy
	Sessions  []OutcomeSession           `json:"sessions"`
	// Tells and SendBacks steer pipelines of the outcome continued. Nothing
	// applies them by itself: the person confirms each one.
	Tells     []WorkOrderTell     `json:"tells,omitempty"`
	SendBacks []WorkOrderSendBack `json:"sendBacks,omitempty"`
}

// WorkOrderTell is a ## Tell: section: text for the working agent of the pipeline of that title.
type WorkOrderTell struct {
	Pipeline string `json:"pipeline"`
	Text     string `json:"text"`
	Line     int    `json:"line"`
}

// WorkOrderSendBack is a ## Send back: section: the pipeline of that title sent back to a stage, with the reason.
type WorkOrderSendBack struct {
	Pipeline string `json:"pipeline"`
	Stage    string `json:"stage"`
	Reason   string `json:"reason"`
	Line     int    `json:"line"`
}

// WorkOrderSteerNeedsContinues is the problem of a steering section in a work order that continues no outcome.
const WorkOrderSteerNeedsContinues = "## Tell: and ## Send back: steer an outcome that is already running, so the header needs continues: <outcome id>, with the id from its work report."

const (
	tellForm     = "## Tell: <pipeline title>"
	sendBackForm = "## Send back: <pipeline title> / <stage name>"
)

// WorkOrderLimits are the figures a work order is held to, read from the
// constants and validators that enforce them.
func WorkOrderLimits() map[string]int {
	return map[string]int{
		"pipelines":        MaxOutcomeSessions,
		"objective_bytes":  MaxOutcomeObjectiveBytes,
		"brief_bytes":      MaxOutcomePromptBytes,
		"parts":            MaxStageParts,
		"part_brief_bytes": maxPartBriefBytes,
		"criteria":         store.MaxGafferCriteria,
		"criterion_bytes":  store.MaxGafferCriterionText,
		"title_runes":      terminalproto.MaxTitleRunes,
		"backups":          MaxWorkOrderBackups,
		"tier_why_bytes":   MaxTierWhyBytes,
	}
}

// workOrderBlock finds the work order in a paste: the line of its opening
// ---, the lines from there to the end of the order, and the first line of
// stray text before it (-1 for none; a fence around the order is not stray).
func workOrderBlock(text string) (block []string, offset, stray int, found bool) {
	text = strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	for i := 0; i+1 < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "---" || !strings.HasPrefix(strings.TrimSpace(lines[i+1]), workOrderPrefix) {
			continue
		}
		if i > 0 && strings.HasPrefix(strings.TrimSpace(lines[i-1]), "```") {
			// The wrapper closes at its first closing line while no fence inside the order is open.
			wrap, wrapLen := fenceRun(strings.TrimSpace(lines[i-1]))
			var inner byte
			innerLen := 0
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				c, run := fenceRun(t)
				switch {
				case c == 0:
				case inner == 0 && c == wrap && run >= wrapLen && run == len(t):
					// A later line that could also close the wrapper makes the end of the order a guess.
					for _, rest := range lines[j+1:] {
						if r := strings.TrimSpace(rest); r != "" && strings.Trim(r, string(wrap)) == "" && len(r) >= wrapLen {
							return lines[i:j], i, j, true
						}
					}
					return lines[i:j], i, -1, true
				case inner == 0:
					inner, innerLen = c, run
				case c == inner && run >= innerLen && run == len(t):
					inner = 0
				}
			}
			return lines[i:], i, -1, true
		}
		for k := 0; k < i; k++ {
			if strings.TrimSpace(lines[k]) != "" {
				return lines[i:], i, k, true
			}
		}
		return lines[i:], i, -1, true
	}
	return nil, 0, -1, false
}

type woLine struct {
	n int
	s string
}

type woPart struct {
	line, stage int
	kind, title string
	body        []woLine
}

// woSteer is a ## Tell: or ## Send back: section; title is all after the colon.
type woSteer struct {
	line  int
	back  bool
	title string
	body  []woLine
}

// woStage is a ### Stage: <stage> section: the agent, model and effort for that stage.
type woStage struct {
	line int
	kind string
	body []woLine
}

type woPipe struct {
	line     int
	title    string
	lead     []woLine
	stages   []*woStage
	parts    []*woPart
	crit     []woLine
	critLine int
}

// ParseWorkOrder never returns a usable order together with problems: any problem means start nothing.
func ParseWorkOrder(text string) (WorkOrder, []WorkOrderProblem) {
	var problems []WorkOrderProblem
	if len(text) > MaxWorkOrderBytes {
		return WorkOrder{}, []WorkOrderProblem{{0, "The work order is over " + strconv.Itoa(MaxWorkOrderBytes>>10) + " KB. Shorten the briefs."}}
	}
	block, offset, stray, found := workOrderBlock(text)
	if !found {
		return WorkOrder{}, []WorkOrderProblem{{0, "This is not a work order. It starts with a --- line, then reet: work-order/1."}}
	}
	bad := func(i int, msg string) { problems = append(problems, WorkOrderProblem{offset + i + 1, msg}) }
	whole := func(msg string) { problems = append(problems, WorkOrderProblem{0, msg}) }
	if stray > offset {
		problems = append(problems, WorkOrderProblem{stray + 1, "The code fence around the work order could close here or at a later line. Wrap the work order in a longer fence than any fence inside it or after it, such as ````."})
	} else if stray >= 0 {
		problems = append(problems, WorkOrderProblem{stray + 1, "Send the work order on its own, or inside one code fence. Remove the text before it."})
	}

	// The header: flat key: value lines up to the next ---.
	var order WorkOrder
	seen, at := map[string]bool{}, map[string]int{}
	end := -1
	for i := 1; i < len(block) && end < 0; i++ {
		line := strings.TrimSpace(block[i])
		switch {
		case line == "---":
			end = i
		case line == "":
		default:
			key, value, ok := strings.Cut(line, ":")
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			if !ok {
				bad(i, "Write each header line as key: value.")
				continue
			}
			if seen[key] {
				bad(i, "The header gives “"+key+"” twice. Keep one.")
				continue
			}
			seen[key], at[key] = true, i
			if value == "" && (key == "project" || key == "pathway" || key == "continues") {
				bad(i, "Give “"+key+"” a value, or remove the line.")
				continue
			}
			if (key == "project" || key == "pathway") && !terminalproto.ValidTitle(value) {
				bad(i, "“"+key+"” is a name of 1 to "+strconv.Itoa(terminalproto.MaxTitleRunes)+" plain characters. Shorten it.")
				continue
			}
			switch key {
			case "reet":
				if value != "work-order/1" {
					bad(i, "This controller reads work-order/1 only. Write reet: work-order/1.")
				}
			case "objective":
				order.Objective = value
			case "project":
				order.Project = value
			case "pathway":
				order.Pathway = value
			case "continues":
				order.Continues = value
			case "crew":
			default:
				bad(i, "The header has no “"+key+"” key. Use reet, objective, project, crew, pathway or continues.")
			}
		}
	}
	if end < 0 {
		bad(0, "The header needs a closing --- line.")
		return WorkOrder{}, problems
	}
	if order.Continues != "" {
		if !store.ValidGafferOutcomeID(order.Continues) {
			bad(at["continues"], "continues takes an outcome's id, as written in its work report.")
		}
		order.Objective = "" // ignored when pipelines are added to an outcome
		if i, ok := at["crew"]; ok {
			bad(i, "Remove crew: an outcome's crew was chosen when it started. Give the new stages a tier with tiers: instead.")
		}
	} else if !seen["objective"] {
		bad(1, "Add an objective: line to the header.")
	} else if o := order.Objective; o == "" || len(o) > MaxOutcomeObjectiveBytes || !store.ValidWorkerText(o) {
		bad(at["objective"], "Write the objective as plain text of up to "+strconv.Itoa(MaxOutcomeObjectiveBytes)+" bytes.")
	}
	if i, ok := at["crew"]; ok {
		if order.Pathway != "" {
			bad(i, "Remove crew: a pathway names its own agents.")
		} else if order.Continues == "" {
			_, raw, _ := strings.Cut(block[i], ":")
			order.Crew = workOrderCrew(strings.TrimSpace(raw), func(msg string) { bad(i, msg) })
		}
	}

	// The body: sections, with fenced code left alone.
	var pipes []*woPipe
	var steers []*woSteer
	var cur *[]woLine
	started, steering := false, false
	var fenceChar byte // the character and length of the open code fence; 0 when none
	fenceLen, fenceAt := 0, 0
	for i := end + 1; i < len(block); i++ {
		line := strings.TrimRight(block[i], " \t")
		trimmed := strings.TrimSpace(line)
		inFence := fenceChar != 0
		if c, run := fenceRun(trimmed); c != 0 {
			switch {
			case !inFence:
				fenceChar, fenceLen, fenceAt = c, run, i
			case c == fenceChar && run >= fenceLen && run == len(trimmed):
				fenceChar = 0
			}
		}
		var last *woPipe
		if len(pipes) > 0 {
			last = pipes[len(pipes)-1]
		}
		if !inFence && trimmed == "---" {
			if i+1 < len(block) && strings.HasPrefix(strings.TrimSpace(block[i+1]), workOrderPrefix) {
				bad(i, "Send one work order per paste. Remove everything from this line on.")
				return WorkOrder{}, problems
			}
			bad(i, "A brief cannot hold a --- line. Remove it.")
			continue
		}
		if heading := headingLevel(line); !inFence && heading > 0 && heading <= 3 {
			title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			switch {
			case heading == 2 && strings.HasPrefix(title, "Pipeline:"):
				last = &woPipe{line: i, title: strings.TrimSpace(strings.TrimPrefix(title, "Pipeline:"))}
				pipes = append(pipes, last)
				cur, steering = &last.lead, false
			case heading == 2 && (strings.HasPrefix(title, "Tell:") || strings.HasPrefix(title, "Send back:")):
				back := strings.HasPrefix(title, "Send back:")
				_, rest, _ := strings.Cut(title, ":")
				steer := &woSteer{line: i, back: back, title: strings.TrimSpace(rest)}
				steers = append(steers, steer)
				cur, steering = &steer.body, true
			case heading == 2 && steerNearMiss(title) != "":
				// Never read as something else: a near miss is refused with the form to write.
				bad(i, "Write this heading as "+steerNearMiss(title)+", with that spelling and letter case.")
				cur, steering = nil, true
			case heading == 3 && last != nil && !steering && strings.HasPrefix(title, "Part:"):
				kind, name, _ := strings.Cut(strings.TrimPrefix(title, "Part:"), "/")
				part := &woPart{line: i, kind: strings.TrimSpace(kind), title: strings.TrimSpace(name)}
				part.stage = stageIndex(part.kind)
				last.parts = append(last.parts, part)
				cur = &part.body
			case heading == 3 && last != nil && !steering && strings.HasPrefix(title, "Stage:"):
				stage := &woStage{line: i, kind: strings.TrimSpace(strings.TrimPrefix(title, "Stage:"))}
				last.stages = append(last.stages, stage)
				cur = &stage.body
			case heading == 3 && last != nil && !steering && title == "Criteria":
				if last.critLine != 0 {
					bad(i, "A pipeline has one ### Criteria list. Merge them.")
				}
				last.critLine = i + 1
				cur = &last.crit
			default:
				bad(i, "“"+trimmed+"” is not a section of a work order. Use ## Pipeline: <title>, ### Part: <stage> / <title>, ### Stage: <stage>, ### Criteria, "+tellForm+" or "+sendBackForm+"; inside a brief use headings of level 4 or deeper.")
				cur = nil
			}
			started = true
			continue
		}
		if cur == nil {
			if trimmed != "" && !started {
				bad(i, "Start each pipeline with ## Pipeline: <title>.")
				started = true
			}
			continue
		}
		*cur = append(*cur, woLine{i, line})
	}
	if fenceChar != 0 {
		bad(fenceAt, "This code block is never closed. Close it with a line of the same fence characters, so the headings after it are read as headings.")
	}
	if len(pipes) == 0 && len(steers) == 0 && len(problems) == 0 {
		whole("Add at least one ## Pipeline: <title> section.")
	}
	order.Tells, order.SendBacks = workOrderSteering(steers, order.Continues != "", offset, bad)

	titles := map[string]bool{}
	for k, p := range pipes {
		if k == MaxOutcomeSessions {
			bad(p.line, "A work order has at most "+strconv.Itoa(MaxOutcomeSessions)+" pipelines. Remove this one, or send it in another work order.")
			break
		}
		session := workOrderSession(p, titles, order.Pathway != "", order.Continues != "", bad)
		if !terminalproto.ValidTitle(p.title) {
			bad(p.line, "Give the pipeline a title of 1 to "+strconv.Itoa(terminalproto.MaxTitleRunes)+" plain characters.")
		} else if titles[p.title] {
			bad(p.line, "Give each pipeline its own title; “"+p.title+"” is used twice.")
		}
		titles[p.title] = true
		order.Sessions = append(order.Sessions, session)
	}
	if len(problems) > 0 {
		return WorkOrder{}, problems
	}

	// Everything the session rules cover is judged by the code that enforces
	// them. The agent here only stands in: a work order does not choose it.
	check := order.Sessions
	if order.Pathway != "" {
		// A pathway brings the stages that criteria need; judge those alone.
		check = make([]OutcomeSession, len(order.Sessions))
		for i, s := range order.Sessions {
			if len(s.Criteria) > 0 {
				if _, err := planCriteria(s.Criteria); err != nil {
					whole(workOrderWhy(err))
				}
			}
			s.Criteria = nil
			check[i] = s
		}
	}
	if len(check) == 0 {
		order.Sessions = []OutcomeSession{} // steering alone adds no pipeline
	} else if _, err := outcomePieces(check, "opencode", "", "", "", store.GafferCrew{}, false, map[string]bool{}, 0); err != nil {
		whole(workOrderWhy(err))
	}
	if len(problems) > 0 {
		return WorkOrder{}, problems
	}
	return order, nil
}

// WorkOrderAfterProblems says which pipelines of an order that continues o start after one that neither o nor the
// order, above them, has.
func WorkOrderAfterProblems(o store.GafferOutcome, order WorkOrder) (problems []WorkOrderProblem) {
	known := map[string]bool{}
	for _, row := range o.Sessions {
		known[row.Title] = true
	}
	for _, item := range order.Sessions {
		if item.After != "" && !known[item.After] {
			problems = append(problems, WorkOrderProblem{Text: "“" + item.Title + "” starts after “" + item.After + "”, which is neither in this outcome nor above it in the work order. Correct its after: line, or remove it."})
		}
		known[item.Title] = true
	}
	return problems
}

// WorkOrderCrewLine is the 1-based line of the crew: header of a work order that
// has read without problems, or 0 when it has none. A check uses it to say which
// line a note is about. It is not kept in WorkOrder, which is the same order
// wherever in a paste it sits.
func WorkOrderCrewLine(text string) int {
	block, offset, _, found := workOrderBlock(text)
	for i := 1; found && i < len(block) && strings.TrimSpace(block[i]) != "---"; i++ {
		if key, _, ok := strings.Cut(block[i], ":"); ok && strings.TrimSpace(key) == "crew" {
			return offset + i + 1
		}
	}
	return 0
}

// steerNearMiss is the form a heading that is nearly ## Tell: or ## Send back: should be written in, else "".
func steerNearMiss(title string) string {
	word, _, ok := strings.Cut(title, ":")
	if !ok {
		return ""
	}
	switch strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(word)) {
	case "tell":
		return tellForm
	case "sendback":
		return sendBackForm
	}
	return ""
}

// workOrderSteering reads the steering sections. At most one of each kind per
// pipeline, titles compared in any letter case as they are matched.
func workOrderSteering(steers []*woSteer, continues bool, offset int, bad func(int, string)) (tells []WorkOrderTell, backs []WorkOrderSendBack) {
	told, sent := map[string]int{}, map[string]int{}
	for _, st := range steers {
		if !continues {
			bad(st.line, WorkOrderSteerNeedsContinues)
			continue
		}
		text := workOrderText(st.body)
		if !st.back {
			switch first, dup := told[strings.ToLower(st.title)]; {
			case st.title == "":
				bad(st.line, "Write this heading as "+tellForm+", with the pipeline's title as its work report gives it.")
			case dup:
				bad(st.line, "This work order already tells “"+st.title+"” something, at line "+strconv.Itoa(offset+first+1)+". Merge them into one ## Tell: section.")
			case text == "":
				bad(st.line, "Write what to tell the agent under this heading, or remove the heading.")
			case !store.ValidWorkerText(text):
				bad(st.line, "What to tell the agent is plain text of up to 8,000 UTF-8 bytes. Shorten it.")
			default:
				told[strings.ToLower(st.title)] = st.line
				tells = append(tells, WorkOrderTell{Pipeline: st.title, Text: text, Line: offset + st.line + 1})
			}
			continue
		}
		// The stage follows the last " / ", so a pipeline's title may hold a slash.
		cut := strings.LastIndex(st.title, " / ")
		if cut <= 0 || strings.TrimSpace(st.title[cut+3:]) == "" || strings.TrimSpace(st.title[:cut]) == "" {
			bad(st.line, "Write this heading as "+sendBackForm+". The stage name is what follows the last “ / ”, so a pipeline title may hold a slash.")
			continue
		}
		title, stage := strings.TrimSpace(st.title[:cut]), strings.TrimSpace(st.title[cut+3:])
		switch first, dup := sent[strings.ToLower(title)]; {
		case dup:
			bad(st.line, "This work order already sends “"+title+"” back, at line "+strconv.Itoa(offset+first+1)+". Keep one ## Send back: section for it.")
		case !validSendBackReason(text):
			bad(st.line, "Say why it is being sent back under this heading, in up to 2,000 UTF-8 bytes of plain text.")
		default:
			sent[strings.ToLower(title)] = st.line
			backs = append(backs, WorkOrderSendBack{Pipeline: title, Stage: stage, Reason: text, Line: offset + st.line + 1})
		}
	}
	return tells, backs
}

func workOrderWhy(err error) string {
	var invalid *Invalid
	if errors.As(err, &invalid) {
		return invalid.Message
	}
	return err.Error()
}

// headingLevel is the number of # opening a Markdown heading line, else 0.
// Up to three leading spaces still make a heading.
func headingLevel(line string) int {
	for k := 0; k < 3 && strings.HasPrefix(line, " "); k++ {
		line = line[1:]
	}
	n := len(line) - len(strings.TrimLeft(line, "#"))
	if n == 0 || n > 6 || len(line) == n || line[n] != ' ' {
		return 0
	}
	return n
}

// fenceRun is the character and length of the code fence a trimmed line
// starts with, or 0 when it starts none.
func fenceRun(t string) (byte, int) {
	if t == "" || t[0] != '`' && t[0] != '~' {
		return 0, 0
	}
	if run := len(t) - len(strings.TrimLeft(t, t[:1])); run >= 3 {
		return t[0], run
	}
	return 0, 0
}

// woSettings reads the setting lines directly under a heading. forms gives,
// for each of stage, stages, tier and tiers, the setting to write here; a
// line written as one of them (before : or =) in any other way is refused
// with that form. It returns the lines after the settings.
func woSettings(lines []woLine, forms map[string]string, place string, bad func(int, string)) (map[string]string, map[string]int, []woLine) {
	settings, at := map[string]string{}, map[string]int{}
	for len(lines) > 0 {
		t := strings.TrimSpace(lines[0].s)
		if t == "" {
			lines = lines[1:]
			continue
		}
		cut := strings.IndexAny(t, ":=")
		if cut < 0 {
			break
		}
		raw := strings.TrimSpace(t[:cut])
		key := strings.ToLower(raw)
		form, ok := forms[key]
		if !ok {
			break
		}
		switch {
		case raw != key || t[cut] != ':' || !strings.HasPrefix(form, key+":"):
			bad(lines[0].n, "This line reads as a setting. Write it as "+form+", in lower case with a colon, or start the brief with other words.")
		case at[key] != 0: // a body line is never line 0
			bad(lines[0].n, "“"+key+":” is given twice for this "+place+". Keep one.")
		default:
			settings[key], at[key] = strings.TrimSpace(t[cut+1:]), lines[0].n
		}
		lines = lines[1:]
	}
	return settings, at, lines
}

const (
	stagesForm = "stages: <stage>, <stage>"
	afterForm  = "after: <pipeline title>"
	tiersForm  = "tiers: <stage>=<tier>, <stage>=<tier>"
	tierForm   = "tier: light, standard or heavy"
)

var (
	pipelineSettings = map[string]string{"stage": stagesForm, "stages": stagesForm, "tier": tiersForm, "tiers": tiersForm, "after": afterForm}
	partSettings     = map[string]string{"stage": tierForm, "stages": tierForm, "tier": tierForm, "tiers": tierForm, "agent": agentForm, "model": modelForm, "effort": effortForm}
	// stageSettings are the lines of a ### Stage: section: who does the stage, and how hard it thinks.
	stageSettings = map[string]string{"agent": agentForm, "model": modelForm, "effort": effortForm}
)

const (
	agentForm  = "agent: <agent>"
	modelForm  = "model: <model>"
	effortForm = "effort: <level>"
)

// workOrderStageAgent reads the agent:, model: and effort: lines of a stage or part. The agent must be one reet can
// run; the model and effort are plain words reet does not check against a list (agents such as OpenCode only know
// their levels per model), so an effort the agent does not offer starts the stage on the nearest level it does.
func workOrderStageAgent(set map[string]string, at map[string]int, line int, bad func(int, string)) (tool, model, effort string) {
	for _, n := range at {
		if n < line || line == 0 {
			line = n
		}
	}
	tool, model, effort = set["agent"], set["model"], set["effort"]
	switch {
	case tool == "" && (model != "" || effort != ""):
		bad(line, "Name the agent: for this model or effort, as agent: <agent>.")
	case tool != "" && !terminalproto.ReviewedChatTool(tool):
		bad(line, "agent cannot be “"+tool+"”. Name an agent reet can run, from the crew list.")
	case model != "" && !terminalproto.ValidModel(model):
		bad(line, "Write the model as plain text, such as model: provider/name.")
	case effort != "" && (effort == "default" || !terminalproto.ValidModel(effort)):
		bad(line, "Write the effort as one plain word such as high, or leave the line out for the agent's default.")
	}
	return
}

// workOrderCrew reads <tier>=<agent>[/<model>[/<effort>]] entries, each
// with up to MaxWorkOrderBackups backups after a >.
func workOrderCrew(raw string, bad func(string)) map[string]WorkOrderMember {
	crew := map[string]WorkOrderMember{}
	for _, entry := range strings.Split(raw, ",") {
		tier, who, ok := strings.Cut(strings.TrimSpace(entry), "=")
		tier = strings.TrimSpace(tier)
		if !ok || !validStageTier(tier) {
			bad("Write crew as <tier>=<agent>, with light, standard or heavy for the tier; “" + strings.TrimSpace(entry) + "” is not that.")
			continue
		}
		if _, dup := crew[tier]; dup {
			bad("crew names the " + tier + " tier twice. Keep one.")
			continue
		}
		names := strings.Split(who, ">")
		if len(names)-1 > MaxWorkOrderBackups {
			bad("A tier has at most " + strconv.Itoa(MaxWorkOrderBackups) + " backups, and " + tier + " names " + strconv.Itoa(len(names)-1) + ". Remove some.")
			continue
		}
		member, ok := workOrderMember(names[0], bad)
		for _, name := range names[1:] {
			if !ok {
				break
			}
			if strings.TrimSpace(name) == "" {
				bad("crew has nothing after > for the " + tier + " tier. Name a backup agent after each >, or remove the >.")
				ok = false
				break
			}
			var spare WorkOrderMember
			if spare, ok = workOrderMember(name, bad); !ok {
				break
			}
			// The first choice, or a backup already named, is no backup at all.
			again := spare.Tool == member.Tool && spare.Model == member.Model && spare.Effort == member.Effort
			for _, have := range member.Backups {
				again = again || have.Tool == spare.Tool && have.Model == spare.Model && have.Effort == spare.Effort
			}
			if !again {
				member.Backups = append(member.Backups, spare)
			}
		}
		if ok {
			crew[tier] = member
		}
	}
	if len(crew) == 0 {
		return nil
	}
	return crew
}

// workOrderMember reads one <agent>[/<model>[/<effort>]]. A model may hold
// slashes (OpenCode's are provider/model), so with three or more parts the
// last is the effort only when terminalproto.CrewEffortWord says so (an effort
// level reet or a built-in chat agent knows, never "default"); otherwise
// everything after the agent is the model. Two parts are always agent and
// model. An empty part is refused.
func workOrderMember(who string, bad func(string)) (WorkOrderMember, bool) {
	who = strings.TrimSpace(who)
	parts := strings.Split(who, "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	member := WorkOrderMember{Tool: parts[0]}
	if rest := parts[1:]; len(rest) > 1 && terminalproto.CrewEffortWord(rest[len(rest)-1]) {
		member.Model, member.Effort = strings.Join(rest[:len(rest)-1], "/"), rest[len(rest)-1]
	} else {
		member.Model = strings.Join(rest, "/")
	}
	if slices.Contains(parts, "") {
		bad("crew has an empty part in “" + who + "”. Write <agent>, <agent>/<model> or <agent>/<model>/<effort>, with no empty part between slashes.")
		return member, false
	}
	if !validAgentChoice(member.Tool, member.Model, member.Effort) {
		bad("crew cannot use “" + who + "”. Write an agent reet can run as <agent>/<model>/<effort>, with model and effort optional.")
		return member, false
	}
	return member, true
}

// splitOutsideBrackets splits a setting on the commas that are not inside a
// tier's reason.
func splitOutsideBrackets(raw string) []string {
	var out []string
	depth, from := 0, 0
	for i, c := range raw {
		switch {
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case c == ',' && depth == 0:
			out = append(out, raw[from:i])
			from = i + 1
		}
	}
	return append(out, raw[from:])
}

// tierWithWhy cuts a tier from the reason after it in brackets, as in
// "heavy (parses untrusted input)". problem is empty when both are well written.
func tierWithWhy(s string) (tier, why, problem string) {
	const form = "Write a tier's reason in one pair of brackets after the tier, such as heavy (parses untrusted input), with no other brackets."
	s = strings.TrimSpace(s)
	open := strings.IndexByte(s, '(')
	if open < 0 {
		if strings.Contains(s, ")") {
			return s, "", form
		}
		return s, "", ""
	}
	tier, rest := strings.TrimSpace(s[:open]), s[open+1:]
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return tier, "", "Close the reason after " + tier + " with ), as in heavy (parses untrusted input)."
	}
	why = strings.TrimSpace(rest[:end])
	switch {
	case strings.TrimSpace(rest[end+1:]) != "" || strings.Contains(why, "("):
		return tier, "", form
	case why == "":
		return tier, "", "Write a reason inside the brackets after " + tier + ", or remove the brackets."
	case len(why) > MaxTierWhyBytes:
		return tier, "", "A tier's reason is at most " + strconv.Itoa(MaxTierWhyBytes) + " bytes. Shorten it."
	case !store.ValidWorkerText(why):
		return tier, "", "Write a tier's reason as plain text."
	}
	return tier, why, ""
}

// workOrderSession turns one pipeline section into a session. earlier holds the titles above it; an order that
// continues an outcome may also start one after a pipeline that has, which WorkOrderAfterProblems checks.
func workOrderSession(p *woPipe, earlier map[string]bool, onPathway, continues bool, bad func(int, string)) OutcomeSession {
	settings, settingAt, rest := woSettings(p.lead, pipelineSettings, "pipeline", bad)
	session := OutcomeSession{Title: p.title, Prompt: workOrderText(rest), After: settings["after"]}
	if n, ok := settingAt["after"]; ok {
		switch {
		case session.After == "":
			bad(n, "Name the pipeline this one starts after, as "+afterForm+", or remove the line.")
		case !earlier[session.After] && !continues:
			bad(n, "“"+session.After+"” is not a pipeline above this one. Write the title of one that is, or remove the line.")
		}
	}
	written := false
	for _, c := range p.crit {
		if strings.TrimSpace(c.s) == "" {
			continue
		}
		written = true
		text := strings.TrimSpace(c.s)
		if !strings.HasPrefix(text, "- ") && !strings.HasPrefix(text, "* ") {
			bad(c.n, "Write each criterion as a list item starting with “- ”.")
			continue
		}
		session.Criteria = append(session.Criteria, strings.TrimSpace(text[2:]))
	}
	if p.critLine != 0 && !written {
		bad(p.critLine-1, "This ### Criteria list is empty. Add “- ” items, or remove the heading.")
	}
	if onPathway {
		for _, key := range []string{"stages", "tiers"} {
			if n, ok := settingAt[key]; ok {
				bad(n, "A pipeline on a pathway takes no "+key+". Remove the line, or remove pathway: from the header.")
			}
		}
		if len(p.stages) > 0 {
			bad(p.stages[0].line, "A pipeline on a pathway takes no ### Stage: sections. Remove them, or remove pathway: from the header.")
		}
		if len(p.parts) > 0 {
			bad(p.parts[0].line, "A pipeline on a pathway is not split into parts. Remove the part, or remove pathway: from the header.")
		}
		return session
	}

	kinds := DefaultWorkOrderStages
	if raw, ok := settings["stages"]; ok {
		kinds = nil
		last := -1
		for _, name := range strings.Split(raw, ",") {
			name = strings.TrimSpace(name)
			switch at := stageIndex(name); {
			case at < 0:
				bad(settingAt["stages"], "“"+name+"” is not a stage. The stages are "+strings.Join(StageKinds, ", ")+".")
			case at <= last:
				bad(settingAt["stages"], "Put the stages in pipeline order, each once: "+strings.Join(StageKinds, ", ")+".")
			default:
				last = at
				kinds = append(kinds, name)
			}
		}
	}
	has := func(kind string) bool {
		for _, k := range kinds {
			if k == kind {
				return true
			}
		}
		return false
	}
	tiers, whys := map[string]string{}, map[string]string{}
	if raw, ok := settings["tiers"]; ok {
		for _, entry := range splitOutsideBrackets(raw) {
			kind, tier, _ := strings.Cut(strings.TrimSpace(entry), "=")
			tier, why, problem := tierWithWhy(tier)
			kind = strings.TrimSpace(kind)
			switch {
			case problem != "":
				bad(settingAt["tiers"], problem)
			case !has(kind):
				bad(settingAt["tiers"], "tiers names “"+kind+"”, which is not one of this pipeline's stages.")
			case !validStageTier(tier):
				bad(settingAt["tiers"], "The tier of "+kind+" is light, standard or heavy, not “"+tier+"”.")
			case tiers[kind] != "":
				bad(settingAt["tiers"], "tiers gives "+kind+" a tier twice. Keep one.")
			default:
				tiers[kind], whys[kind] = tier, why
			}
		}
	}
	type stageAgent struct{ tool, model, effort string }
	agents := map[string]stageAgent{}
	for _, section := range p.stages {
		set, at, rest := woSettings(section.body, stageSettings, "stage", bad)
		switch {
		case !has(section.kind):
			bad(section.line, "This pipeline has no “"+section.kind+"” stage. Write ### Stage: <stage> for one of its stages.")
		case func() bool { _, again := agents[section.kind]; return again }():
			bad(section.line, "### Stage: "+section.kind+" is given twice. Keep one.")
		case len(set) == 0:
			bad(section.line, "Give this stage an agent:, and optionally a model: and an effort:.")
		case len(strings.TrimSpace(workOrderText(rest))) > 0:
			bad(section.line, "A ### Stage: section holds only agent:, model: and effort: lines.")
		default:
			tool, model, effort := workOrderStageAgent(set, at, section.line, bad)
			agents[section.kind] = stageAgent{tool, model, effort}
		}
	}
	split, firstPart := map[string][]OutcomeStageInput{}, map[string]int{}
	for _, part := range p.parts {
		switch {
		case part.title == "" || part.stage < 0:
			bad(part.line, "Write a part as ### Part: <stage> / <title>.")
			continue
		case !stageTakesParts(part.kind):
			bad(part.line, "The "+part.kind+" stage is not split into parts. Split plan, design, code, review or test.")
			continue
		case !has(part.kind):
			bad(part.line, "This pipeline has no "+part.kind+" stage to split. Add it to stages:.")
			continue
		}
		stage := OutcomeStageInput{Kind: part.kind, Part: part.title, Tier: tiers[part.kind], TierWhy: whys[part.kind]}
		own, ownAt, body := woSettings(part.body, partSettings, "part", bad)
		if raw, ok := own["tier"]; ok {
			tier, why, problem := tierWithWhy(raw)
			stage.Tier, stage.TierWhy = tier, why
			if problem != "" {
				bad(ownAt["tier"], problem)
			} else if !validStageTier(tier) {
				bad(ownAt["tier"], "A part's tier is light, standard or heavy, not “"+tier+"”.")
			}
		}
		stage.Tool, stage.Model, stage.Effort = workOrderStageAgent(own, ownAt, part.line, bad)
		stage.Brief = workOrderText(body)
		if len(split[part.kind]) == 0 {
			firstPart[part.kind] = part.line
		}
		split[part.kind] = append(split[part.kind], stage)
	}
	for _, kind := range kinds {
		if len(split[kind]) == 1 {
			bad(firstPart[kind], "Split a stage into 2 to "+strconv.Itoa(MaxStageParts)+" parts, or give “"+kind+"” no parts.")
		}
		if parts := split[kind]; len(parts) > 0 {
			session.Stages = append(session.Stages, parts...)
		} else {
			session.Stages = append(session.Stages, OutcomeStageInput{Kind: kind, Tier: tiers[kind], TierWhy: whys[kind]})
		}
	}
	// A stage's section names its agent for the stage and every part of it that does not name its own.
	for i := range session.Stages {
		if a, ok := agents[session.Stages[i].Kind]; ok && session.Stages[i].Tool == "" {
			session.Stages[i].Tool, session.Stages[i].Model, session.Stages[i].Effort = a.tool, a.model, a.effort
		}
	}
	// A reason in the order is the order's, so the Factory never shows it as Gaffer's.
	for i := range session.Stages {
		if session.Stages[i].TierWhy != "" {
			session.Stages[i].TierWhyFrom = TierWhyFromWorkOrder
		}
	}
	return session
}

func workOrderText(lines []woLine) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.s
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
