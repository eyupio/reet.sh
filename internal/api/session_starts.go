package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The server's own start of an agent session (docs/superpowers/specs/2026-12-19-micro-vm-everywhere-design.md): on a
// machine, or in a new reet microVM with the code from GitHub or copied from a saved project's folder. MCP, Gaffer,
// the machine's reet agent session start and the signed-in browser (start_routes.go) all reach it. A VM can take
// minutes to start, so a start answers at once and is asked again by its request id, which answers the same start and
// never makes a second VM.

// sessionStartInput is one start as it was asked for. Machine is the machine's id or name; at most one of ProjectID,
// Folder and Repo names the code.
type sessionStartInput struct {
	MCPYolo, ChatApproved                                                    bool
	MCPConnectionID                                                          int64 // authenticated creator only, never taken from a poll or tool arguments
	RequestID, Machine, ProjectID, Folder, Repo, Tool, Model, Effort, Prompt string
	Where                                                                    string // "vm", "machine", "" (the VM when vmChoiceFor offers it)
	From                                                                     string // "github", "folder", "" (vmChoiceFor's From)
	By                                                                       string // "mcp", "gaffer", "machine", "browser"
	ReadOnly                                                                 bool   // asked without consent because the start was held: read it, never start
	FromTurn                                                                 bool   // RequestID was made from a Gaffer turn and its arguments: a start already held under it is a repeated call

	// Read only when By is "browser", the one caller that may choose YOLO or trust a folder: the whole launch its form
	// sent, and a VM with no code in it.
	Launch terminalLaunch
	Empty  bool
	Images int    // how many images it was sent before it was posted (start_images.go)
	Code   string // the code that its form showed for a saved project in a new VM: a repository, or the folder that is copied
}

// sessionStart is what a start says about itself, as MCP and the command read it.
type sessionStart struct {
	RequestID string         `json:"request_id,omitempty"` // to ask again, when the server made it
	State     string         `json:"state"`                // starting|started|failed
	Stage     string         `json:"stage,omitempty"`      // a VM start's step: vm, connect, clone, skills
	Where     string         `json:"where"`                // vm|machine
	From      string         `json:"from,omitempty"`       // a VM start's code: github|folder
	Sentence  string         `json:"sentence,omitempty"`   // why it failed
	Session   map[string]any `json:"session,omitempty"`    // {id, agent_id, title, machine, agent, model, effort}
	Href      string         `json:"href,omitempty"`
	Applied   []startApplied `json:"applied,omitempty"`         // what was filled in from the person's defaults
	Already   bool           `json:"already_started,omitempty"` // a repeated call answered with the start it made, not a second
}

// sentenceStartRestarted answers a request id whose start was accepted before the controller last restarted.
const sentenceStartRestarted = "reet restarted while the session was starting. Look for it under Sessions, or ask again with a new request_id."

const (
	// sentenceStartNotHeld is the browser's, which has no request_id to be told of.
	sentenceStartNotHeld = "reet no longer holds this start. If its session began, it is under Sessions."
	sentenceStartStopped = "This start was stopped."
	sentenceShuttingDown = "reet is shutting down."
	sentenceAgentLost    = "That machine didn't start the agent. Check its terminal settings on that machine and try again."
	sentenceShellLost    = "That machine didn't open the terminal. Check its terminal settings on that machine and try again."
	// sentenceSessionOver answers a create that is sent again. Whether its session ever ran is not always known.
	sentenceSessionOver = "The session that was asked for before is not running. Try again starts a new one."
	// sentenceNeverHeard is that of a start that is uncertain.
	sentenceNeverHeard = "That machine did not say in time what became of the session, so reet does not know whether it runs. Try again finds out."
)

var startRequestID = regexp.MustCompile(`^[a-f0-9]{32}$`)

var (
	errStartLimit     = errors.New("too many starts running")
	errStartRestarted = errors.New(sentenceStartRestarted)
	errStartUnsaved   = errors.New("the start's request id could not be saved")
)

// startKnown reports whether uid already has a start under request id: asking again then reads it and starts nothing.
func (s *server) startKnown(uid int64, requestID string) bool {
	_, ok := s.sessionStarts.get(startKey(uid, requestID))
	return ok
}

// sessionStartAnswer is the one shape a start is answered in: its link is absolute, from the site's public origin.
func (s *server) sessionStartAnswer(st sessionStart) sessionStart {
	if st.Session != nil {
		st.Session = maps.Clone(st.Session)
		agent, _ := st.Session["agent_id"].(string)
		id, _ := st.Session["id"].(string)
		st.Href = s.publicOrigin() + sessionHref(agent, id)
	}
	return st
}

// sessionPlan is a start that passed every check: the machine, where it runs, a clone to wait for first (into a VM,
// or of a repository on the machine), and the launch, whose folder is known now unless a clone makes it.
type sessionPlan struct {
	agent, host string
	where       string
	from        string // a VM start's: github or folder
	job         *cloneJob
	asleep      bool // the machine is a VM shut down with its disk kept, to be woken first
	asks        bool // a browser's start of an agent in a VM: it may stop and ask its person (askFirst)
	unskilled   bool // the VM it names follows the library, and is not known to have reported skills
	launch      terminalLaunch
	// again is the launch as its machine gets it, for a start that is tried again where its code is in place already, or
	// whose create is sent again. job then only says how the code came to be there, and is not run. A start that no
	// browser made has one once it is asked for a second time, without its starred effort (createReviewedChat).
	again *terminalLaunch
	// onMachine is how to start on the machine itself, for a VM the start chose without being asked, so that a VM the
	// machine then refuses says it as a refusal at planning would.
	onMachine string
}

// shape is what the start is made of, as its steps show it.
func (p sessionPlan) shape() startShape {
	shell := p.launch.Tool == ""
	if j := p.job; j != nil {
		return startShape{Code: !j.empty, Clone: !j.empty, Skills: j.vm && !j.empty && !shell || p.unskilled, Shell: shell}
	}
	// Images travel once the code is there: what the machine does after them is the agent's step, as after a clone.
	return startShape{Code: p.launch.Dir != "" || p.launch.ProjectID != "", Clone: len(p.launch.images) > 0, Skills: p.unskilled, Shell: shell}
}

// there is what is noted once the machine a start names is there. Where it asks about skills next, its code is there too;
// and where its code is in place already, only its skills may be missing.
func (p sessionPlan) there(at time.Time) []stageMark {
	marks := []stageMark{{"there", at}}
	if p.again != nil || p.unskilled && p.job == nil {
		marks = append(marks, stageMark{"cloned", at})
	}
	if p.again != nil && !p.unskilled {
		marks = append(marks, stageMark{"ready", at})
	}
	return marks
}

// onMachineHint is how the caller starts on host itself: the command's flag, or MCP's and Gaffer's where.
func onMachineHint(host, by string) string {
	if by == "machine" {
		return " To start on " + host + " itself, run the command again with --on-machine."
	}
	return " To start on " + host + ` itself, ask with where "machine".`
}

// startAgentSession starts in, or answers the start already registered under its request id. A start refused before
// anything is asked of a machine is an error ending "Nothing was started."; one that fails later says so in its
// answer's Sentence.
func (s *server) startAgentSession(uid int64, in sessionStartInput) (sessionStart, error) {
	if in.RequestID == "" {
		// An in-app caller (Gaffer) names no start of its own: the server does.
		in.RequestID = cloneID()
	}
	refused := func(sentence string) (sessionStart, error) {
		return sessionStart{}, errors.New(sentence + " Nothing was started.")
	}
	if !startRequestID.MatchString(in.RequestID) {
		return refused("The request id is not 32 lowercase hexadecimal characters.")
	}
	answer := func(h heldStart) (sessionStart, error) {
		st := h.answer()
		st.Already = st.Already || in.FromTurn
		return s.sessionStartAnswer(st), nil
	}
	h, held, err := s.startHeld(uid, in.RequestID)
	switch {
	case errors.Is(err, errStartRestarted):
		return sessionStart{}, err
	case err != nil:
		return refused("reet could not read its starts just now. Try again.")
	case held:
		return answer(h)
	case in.ReadOnly:
		return refused("reet no longer holds that start. Ask again with a new request_id to start one.")
	}
	if in.MCPYolo {
		if err := s.checkMCPYolo(uid, in.MCPConnectionID, "", true, in.ChatApproved); err != nil {
			return refused(err.Error())
		}
	}
	plan, sentence := s.planSessionStart(uid, in)
	if sentence != "" {
		return refused(sentence)
	}
	h, fresh, err := s.holdStart(uid, in, plan)
	switch {
	case errors.Is(err, errStartLimit):
		return refused(sentenceStartLimit())
	case errors.Is(err, errCloneLimit):
		return refused(sentenceCloneLimit)
	case errors.Is(err, errStartUnsaved):
		return refused("reet could not save the start just now. Try again.")
	case err != nil:
		return refused(sentenceShuttingDown)
	case !fresh:
		return answer(h)
	}
	return s.sessionStartAnswer(h.answer()), nil
}

func sentenceStartLimit() string {
	return strconv.Itoa(maxStartsRunning) + " sessions of yours are starting already. Ask again once one has started."
}

// startHeld is uid's start under requestID, if it is held. Starts are held in memory, and their request ids in the
// store: one a restart lost is errStartRestarted, never planned afresh, or a second VM would be made.
func (s *server) startHeld(uid int64, requestID string) (heldStart, bool, error) {
	// In this order: a start is held before its id is reserved, so an id found reserved whose start is then not held
	// was lost, and is not the same ask being taken at this moment.
	reserved, err := s.st.SessionStartReservedFor(uid, requestID)
	if h, ok := s.sessionStarts.get(startKey(uid, requestID)); ok {
		return h, true, nil
	}
	if err == nil && reserved {
		err = errStartRestarted
	}
	return heldStart{}, false, err
}

// holdStart holds a planned start under its request id and runs it. Held already, the start there is answered and
// fresh is false. An error means that nothing is held and nothing was asked of a machine.
func (s *server) holdStart(uid int64, in sessionStartInput, plan sessionPlan) (h heldStart, fresh bool, err error) {
	return s.hold(uid, heldStart{in: in, plan: plan, created: time.Now()})
}

// hold is holdStart for a start of which more than its input and its plan is known already.
func (s *server) hold(uid int64, h heldStart) (_ heldStart, fresh bool, err error) {
	in, plan, key := h.in, h.plan, startKey(uid, h.in.RequestID)
	h.phase = startStarting
	if h.marks == nil && !plan.asleep && (plan.job == nil || !plan.job.vm || plan.again != nil) {
		h.marks = plan.there(h.created)
	}
	if plan.job == nil {
		h.project = plan.launch.ProjectID
	}
	h, fresh, err = s.sessionStarts.add(key, h)
	if err != nil || !fresh {
		return h, false, err
	}
	if err := s.st.ReserveSessionStartFor(uid, in.RequestID); err != nil {
		s.sessionStarts.drop(key)
		return heldStart{}, false, fmt.Errorf("%w: %w", errStartUnsaved, err)
	}
	jobID := ""
	if plan.job != nil && plan.again == nil {
		id, _, freshClone, err := s.clones.start(*plan.job)
		if err != nil {
			// In this order: an id reserved for a start that is not held reads as one a restart lost.
			_ = s.st.ForgetSessionStartFor(uid, in.RequestID)
			s.sessionStarts.drop(key)
			return heldStart{}, false, err
		}
		jobID = id
		stopped := false
		s.sessionStarts.update(key, func(h *heldStart) { h.clone, stopped = id, h.phase == startStopping })
		if stopped {
			s.clones.stop(id) // The stop came before there was a clone to end: told before it runs, it makes no VM.
		}
		if freshClone {
			go s.runClone(id, *plan.job)
		}
	}
	if h.replaces != "" {
		s.sessionStarts.takeOver(h.replaces, key)
	}
	go s.runSessionStart(uid, key, jobID, h)
	return h, true, nil
}

// planSessionStart checks everything a start can be refused for before a machine is asked, and words the refusal.
func (s *server) planSessionStart(uid int64, in sessionStartInput) (sessionPlan, string) {
	var no sessionPlan
	if !s.terminalEnabled() || s.terminals == nil {
		return no, "Agent sessions are switched off on this controller."
	}
	agents, err := s.st.SyncAgentsToStartOnFor(uid)
	if err != nil {
		return no, "Your machines could not be read."
	}
	var machine store.SyncAgent
	for _, a := range agents {
		if a.ID == in.Machine || strings.EqualFold(a.Host, in.Machine) {
			machine = a
			break
		}
	}
	if machine.ID == "" {
		// A destroyed VM is not a machine to start on any more; say so rather than that it does not exist.
		if all, err := s.st.SyncAgentsWithVMsFor(uid); err == nil {
			for _, a := range all {
				if a.GoneAt > 0 && (a.ID == in.Machine || strings.EqualFold(a.Host, in.Machine)) {
					return no, s.goneVM(uid, a.ID)
				}
			}
		}
	}
	switch {
	case machine.ID == "":
		return no, "No machine of yours is called " + in.Machine + "."
	case machine.ParentID != "":
		return no, machine.Host + " is a reet microVM. Start on " + firstOf(s.machineHost(uid, machine.ParentID), "its machine") + " instead."
	case (in.ProjectID != "") && (in.Folder != "" || in.Repo != "") || in.Folder != "" && in.Repo != "":
		return no, "Name one of a project, a folder and a repository."
	case in.Where != "" && in.Where != "vm" && in.Where != "machine":
		return no, `Where is "vm" or "machine".`
	case in.From != "" && in.From != "github" && in.From != "folder":
		return no, `From is "github" or "folder".`
	case in.Tool == "":
		return no, "Name the agent to start."
	case len(in.Prompt) > terminalproto.MaxPromptBytes:
		// The launch protocol counts bytes; a schema can only count characters.
		return no, "The prompt is over 8,000 bytes. Shorten it."
	}
	notAProject := func(folder string) string {
		return folder + " is not a project in reet. Add it as a project first, or start on the machine."
	}
	// The project whose code it starts with: only the caller's own, and only on that machine.
	var project store.FolderProject
	switch {
	case in.ProjectID != "":
		p, err := s.st.FolderProjectFor(uid, in.ProjectID)
		if err != nil {
			return no, folderRefusal(err, "").sentence
		}
		if p.Host != machine.ID {
			return no, firstOf(p.Name, p.Dir) + " is on " + firstOf(s.machineHost(uid, p.Host), "another machine") + ", not on " + machine.Host + "."
		}
		project = p
	case in.Folder != "":
		projects, err := s.st.ListFolderProjectsFor(uid)
		if err != nil {
			return no, folderRefusal(err, "").sentence
		}
		for _, p := range projects {
			if p.Host == machine.ID && p.Dir == path.Clean(in.Folder) {
				project = p
			}
		}
		if project.ID == "" && in.Where != "machine" {
			return no, notAProject(in.Folder)
		}
	}
	if in.From == "folder" && project.ID == "" {
		return no, notAProject(firstOf(in.Folder, firstOf(in.Repo, "That folder")))
	}
	repo := in.Repo
	if project.ID != "" {
		repo = firstOf(project.Origin, project.Remote)
	}
	owner, name, ok := terminalproto.ParseGitHubRepo(repo)
	if in.Repo != "" && !ok {
		return no, sentenceInvalidRepo
	}
	if !ok {
		repo = ""
	}
	var caps *terminalproto.Capabilities
	if reported, err := s.st.RemoteCapabilitiesFor(uid, machine.ID); err == nil {
		caps = &reported.Capabilities
	}
	choice := vmChoiceFor(machine.Host, caps, repo, project.ID != "", false, false, project.Name)
	rule := machine.Host + " runs agents only in reet microVMs"
	if project.Isolation == store.IsolationVM {
		choice.Only, rule = true, project.Name+" only lets agents work in a microVM"
	}
	plan := sessionPlan{agent: machine.ID, host: machine.Host, where: in.Where,
		launch: terminalLaunch{Yolo: in.MCPYolo, AgentID: machine.ID, RequestID: in.RequestID, Tool: strings.ToLower(in.Tool), Model: in.Model, Effort: in.Effort, Prompt: in.Prompt, Structured: true}}
	// A start that names no place runs in a VM, and one that cannot is refused, never moved onto the machine: that is
	// asked for by name, so a session never runs on the machine itself without the person choosing it.
	switch {
	case in.Where == "vm" && !choice.Offer:
		return no, choice.Why
	case in.Where == "" && choice.Offer:
		plan.where = "vm"
		if !choice.Only {
			plan.onMachine = onMachineHint(machine.Host, in.By)
		}
	case choice.Only:
		return no, strings.TrimSpace(rule + ", so a session cannot start on the machine itself. " + choice.Why)
	case in.Where == "":
		return no, choice.Why + onMachineHint(machine.Host, in.By)
	}
	if plan.where == "vm" && s.terminals.Locked(uid, machine.ID) {
		return no, machine.Host + " is locked. Unlock it on the machine first."
	}
	if !s.terminals.Ready(uid, machine.ID) {
		return no, machine.Host + " is offline. Try again when it's back."
	}
	if plan.where == "vm" {
		if in.MCPYolo {
			if err := terminalbroker.NoYoloStart(s.st.NoYoloVMSourceFor(uid, machine.ID, project.ID, owner+"/"+name)); err != nil {
				return no, err.Error()
			}
		}
		from := firstOf(in.From, choice.From)
		if off := choice.Off[from]; off != "" {
			return no, off
		}
		if err := s.st.FolderProjectRoomFor(uid, ""); err != nil {
			return no, folderRefusal(err, machine.Host).sentence
		}
		// As the clone route does for a saved project: the VM's project takes its settings, and a copy is of its folder.
		plan.job = &cloneJob{uid: uid, agent: machine.ID, owner: owner, repo: name, temporary: true, vm: true, host: machine.ID, like: project, copy: from == "folder"}
		plan.from = from
		return plan, ""
	}
	if in.Repo != "" {
		if caps == nil || !caps.RepoClone {
			return no, sentenceRepoCloneOld(machine.Host)
		}
		if err := s.st.FolderProjectRoomFor(uid, ""); err != nil {
			return no, folderRefusal(err, machine.Host).sentence
		}
		plan.job = &cloneJob{uid: uid, agent: machine.ID, owner: owner, repo: name, temporary: true, host: machine.ID}
		return plan, ""
	}
	plan.launch.Dir, plan.launch.ProjectID = firstOf(project.Dir, in.Folder), project.ID
	return plan, ""
}

// startFromBrowser is startAgentSession for the signed-in browser, whose start carries everything its form does. It
// answers the start as the page reads it, and whether this call began it. Its error is one terminalCreateError answers,
// in the words of the clone and create routes, and leaves nothing held.
func (s *server) startFromBrowser(uid int64, in sessionStartInput) (view startView, fresh bool, err error) {
	if view, held, err := s.browserStartHeld(uid, in.RequestID); held || err != nil {
		return view, false, err
	}
	if in.Images < 0 || in.Images > maxStartImages || in.Images > 0 && in.Launch.Tool == "" {
		return startView{}, false, terminalproto.ErrInvalid // A plain terminal has no prompt to name them.
	}
	plan, err := s.planBrowserStart(uid, in)
	if err != nil {
		return startView{}, false, err
	}
	if in.Launch.Yolo || in.Launch.Trust {
		if err := codeRefusal(plan, in); err != nil {
			return startView{}, false, err
		}
	}
	images, key := &s.sessionStarts.images, startKey(uid, in.RequestID)
	if !images.arrived(key, in.Images) {
		// Unless this very start, posted twice at once, had them meanwhile and has started.
		if view, held, err := s.browserStartHeld(uid, in.RequestID); held || err != nil {
			return view, false, err
		}
		return startView{}, false, errImagesMissing
	}
	h, fresh, err := s.holdStart(uid, in, plan)
	if err != nil {
		return startView{}, false, startNotTaken(err)
	}
	if fresh {
		images.trim(key, in.Images)
	}
	return s.startViewOf(uid, &h, false), fresh, nil
}

// browserStartHeld is startHeld for the browser, with the start as the page reads it.
func (s *server) browserStartHeld(uid int64, requestID string) (view startView, held bool, err error) {
	if !startRequestID.MatchString(requestID) {
		return startView{}, false, terminalproto.ErrInvalid
	}
	h, held, err := s.startHeld(uid, requestID)
	switch {
	case errors.Is(err, errStartRestarted):
		return startView{}, false, &projectRefusal{http.StatusConflict, "start_restarted", "", sentenceStartNotHeld, ""}
	case err != nil:
		return startView{}, false, folderRefusal(err, "")
	case held:
		return s.startViewOf(uid, &h, false), true, nil
	}
	return startView{}, false, nil
}

// startNotTaken is why a browser's start could not be held, as its page is told.
func startNotTaken(err error) *projectRefusal {
	var refused *projectRefusal
	switch {
	case errors.As(err, &refused):
		return refused
	case errors.Is(err, errStartLimit):
		return &projectRefusal{http.StatusTooManyRequests, "start_limit", "", sentenceStartLimit(), ""}
	case errors.Is(err, errStartUnsaved):
		return folderRefusal(err, "")
	}
	return cloneNotTaken(err)
}

// planBrowserStart checks what can be known without asking a machine, as the clone route and the create route do.
func (s *server) planBrowserStart(uid int64, in sessionStartInput) (sessionPlan, error) {
	launch := in.Launch
	launch.RequestID = in.RequestID
	if in.Images > 0 {
		launch.images = unsentImages
	}
	plan := sessionPlan{agent: launch.AgentID, where: in.Where, launch: launch}
	if in.Where != "vm" && in.Where != "machine" {
		return plan, &projectRefusal{http.StatusUnprocessableEntity, "where_unknown", "where", `Where is "vm" or "machine".`, ""}
	}
	var vm store.SyncAgent
	named := false // it names a VM to start in
	if in.Where == "machine" {
		vm, _, named = s.vmHostOf(uid, launch.AgentID)
	}
	plan.asks = launch.Tool != "" && (named || in.Where == "vm")
	if plan.asks && named && followsLibrary(vm) {
		reported, err := s.st.SkillReportedFor(uid, vm.ID)
		plan.unskilled = err != nil || !reported // looked at again before it is asked about
	}
	if in.Where == "machine" && in.Repo == "" && in.From == "" && !in.Empty {
		create, err := s.resolveLaunch(uid, launch)
		if err != nil {
			return plan, err
		}
		plan.host = s.machineHost(uid, launch.AgentID)
		if plan.asleep = named && vm.KeptAt != 0; plan.asleep {
			// What it can start is known once it is back.
			return plan, s.terminals.CheckLaunch(create)
		}
		// First, as a machine that is locked would only be said to be too old by the rest.
		if err := s.imagesRefused(uid, in); err != nil {
			return plan, err
		}
		err = s.terminals.CheckCreate(uid, launch.AgentID, in.RequestID, create)
		if named && errors.Is(err, terminalbroker.ErrYoloRefused) {
			// Its person is asked about that once it is held. What else is wrong is refused now.
			create.Yolo = false
			err = s.terminals.CheckCreate(uid, launch.AgentID, in.RequestID, create)
		}
		return plan, err
	}
	if launch.Resume || launch.ResumeACP != "" || len(launch.With) > 0 {
		return plan, &projectRefusal{http.StatusUnprocessableEntity, "not_in_a_new_place", "", "To continue an earlier session or link other projects, start on the machine itself.", ""}
	}
	if err := s.imagesRefused(uid, in); err != nil {
		return plan, err
	}
	job, refusal := s.checkClone(uid, cloneAsk{Host: launch.AgentID, Repo: in.Repo, Like: launch.ProjectID, From: in.From, Temporary: true, VM: in.Where == "vm", Empty: in.Empty})
	if refusal != nil {
		return plan, refusal
	}
	if job.vm && launch.Yolo {
		// Before a VM is made. One made for a project keeps that project's rule, whichever repository it has.
		if err := terminalbroker.NoYoloStart(s.st.NoYoloVMSourceFor(uid, job.host, job.like.ID, job.owner+"/"+job.repo)); err != nil {
			return plan, err
		}
	}
	job.shell = launch.Tool == ""
	if job.empty && !job.shell {
		// No clone waits for the skills of an empty VM, so an agent would start in it without them, unasked.
		return plan, &projectRefusal{http.StatusUnprocessableEntity, "empty_for_terminal", "empty", "An empty microVM is for a plain terminal. Choose a repository for the agent to work in.", ""}
	}
	plan.job, plan.agent, plan.host = &job, job.agent, s.machineHost(uid, job.agent)
	switch {
	case job.copy:
		plan.from = "folder"
	case job.vm && !job.empty:
		plan.from = "github"
	}
	// The folder is not there yet: its home is a VM's here, wherever it will be. A clone is a repository project, so an
	// agent in it gets a worktree, which a base needs.
	launch.Dir, launch.Worktree, launch.Project = strings.Replace(job.dir(), "~", terminalproto.VMGuestHome, 1), "", ""
	if !job.copy && !job.empty && !job.shell {
		launch.Worktree, launch.Project = worktreeRunToken(in.RequestID), "project"
	}
	create, err := launchCreate(launch)
	if err != nil {
		return plan, err
	}
	if err := s.terminals.CheckLaunch(create); err != nil {
		return plan, err
	}
	if create.Structured && s.st.ChatOffFor(uid, create.Tool) {
		// The other thing that the account refuses, whatever the machine can do.
		return plan, terminalbroker.ErrChatOff
	}
	return plan, nil
}

// startIn has the launch start in p, whose code is there. isolateWorktree gives it its worktree; a copied project has
// none, and its sessions are left in the copy.
func (l *terminalLaunch) startIn(p store.FolderProject) {
	l.AgentID, l.Dir, l.ProjectID = p.Host, p.Dir, p.ID
	l.Worktree, l.Project = "", ""
}

// runSessionStart brings the start h, held under key, to its session: it waits for its clone or wakes its VM, and then
// starts the session where the code is.
func (s *server) runSessionStart(uid int64, key, cloneID string, h heldStart) {
	defer s.sessionStarts.active.Done()
	defer s.tellOfStart(uid, key)
	note := func(stage string, at time.Time) {
		s.sessionStarts.update(key, func(h *heldStart) { h.marks = append(h.marks, stageMark{stage, at}) })
	}
	left := ""                     // what it leaves behind, in a sentence, when a person stops it
	var unanswered *terminalLaunch // the create it sent, when it fails without knowing what became of that
	failed := func(why createFailure) {
		s.sessionStarts.update(key, func(h *heldStart) {
			if h.phase == startStopping {
				// Whatever else went wrong since is no news to whoever stopped it.
				h.phase, h.failure = startStopped, createFailure{Sentence: left}
				return
			}
			h.phase, h.failure, h.unanswered = startFailed, why, unanswered
		})
	}
	ctx := s.baseContext()
	plan, launch, host, fromBrowser := h.plan, h.plan.launch, h.plan.host, h.in.By == "browser"
	if plan.again != nil {
		launch = *plan.again
		host = firstOf(s.machineHost(uid, launch.AgentID), host)
	}
	unskilled := plan.unskilled // its person is asked before it goes on without skills
	if cloneID != "" {
		job, err := s.awaitClone(ctx, uid, cloneID, func(j cloneJob) {
			s.sessionStarts.update(key, func(h *heldStart) { h.marks = j.marks })
		})
		if err != nil {
			left = job.left
			why := createFailure{Code: job.code, Sentence: err.Error()}
			switch {
			case fromBrowser:
				if errors.Is(err, context.Canceled) {
					why.Sentence = sentenceShuttingDown
				}
			case job.code == "vm_unsupported":
				// The machine refused the VM before making one, as when VMs were turned off since it last reported.
				why.Sentence += plan.onMachine + " Nothing was started."
			case job.code == "vm_locked" || job.code == "vm_busy":
				why.Sentence += " Nothing was started."
			}
			failed(why)
			return
		}
		launch.startIn(job.project)
		h.project = job.project.ID
		if job.vm {
			// Its record may be out of reach, and what is said of the VM must not name its host instead.
			h.vm = &startMachine{launch.AgentID, firstOf(s.machineHost(uid, launch.AgentID), job.vmName+"."+plan.host)}
		}
		host = firstOf(s.machineHost(uid, launch.AgentID), host)
		unskilled = unskilled || plan.asks && job.withoutSkills
		s.sessionStarts.update(key, func(held *heldStart) {
			held.project, held.vm = h.project, h.vm
			done := job.doneMarks()
			if held.phase == startStopping || unskilled {
				done = done[:1] // It came no further: the stop cut the wait for its skills short, or its person is asked first.
			}
			held.marks = append(held.marks, done...)
		})
	}
	// mayNotStart ends a start that is no longer starting. Only a stop removes the VM: one that failed, as when nobody
	// answered, keeps it.
	mayNotStart := func() {
		if now, _ := s.sessionStarts.get(key); now.phase == startStopping {
			left = s.endStartVM(uid, &h)
		}
		failed(createFailure{})
	}
	if plan.asleep {
		if _, why := s.wakeKeptVM(ctx, uid, launch.AgentID); why != "" {
			s.sessionStarts.update(key, func(h *heldStart) {
				if h.phase == startStarting { // or a stop came first, and the VM has still to go
					h.phase, h.failure = startFailed, createFailure{Code: "vm_not_started", Field: "agentId", Sentence: why}
				}
			})
			mayNotStart()
			return
		}
		s.sessionStarts.update(key, func(h *heldStart) { h.marks = append(h.marks, plan.there(time.Now())...) })
	}
	if plan.unskilled {
		if reported, _ := s.st.SkillReportedFor(uid, launch.AgentID); reported {
			unskilled = false
			s.sessionStarts.update(key, func(h *heldStart) { h.reachLastStep(false) })
		}
	}
	if plan.asks {
		s.askFirst(ctx, uid, key, &launch, unskilled)
	}
	s.sendImages(ctx, uid, key, &h, &launch)
	if !s.sessionStarts.beginLaunch(key) {
		mayNotStart()
		return
	}
	if ctx.Err() != nil {
		if h.launched {
			unanswered = &launch // It was sent in an earlier try, and still nothing is known.
		}
		failed(createFailure{Sentence: sentenceShuttingDown})
		return
	}
	if !fromBrowser && launch.Yolo {
		if err := s.checkMCPYolo(uid, h.in.MCPConnectionID, "", true, h.in.ChatApproved); err != nil {
			failed(createFailure{Sentence: err.Error()})
			return
		}
	}
	stages := 0
	sent := launch // the create that its machine got last
	var out startOutcome
	done := make(chan struct{})
	go func() {
		defer close(done)
		if fromBrowser {
			out = s.browserSession(ctx, uid, host, launch, h.launched)
		} else {
			out = s.reviewedSession(ctx, uid, host, launch, plan.where == "vm", func(request string) {
				sent.RequestID, sent.Effort = request, ""
				again := sent
				s.sessionStarts.update(key, func(h *heldStart) { h.plan.again = &again })
			})
		}
	}()
	for waiting := true; waiting; {
		select {
		case <-done:
			waiting = false
		case <-time.After(vmLookEvery):
		}
		// The machine's own stages, copied as they come: the broker forgets them long before the start goes.
		for reported := s.terminals.LaunchProgress(uid, launch.AgentID, launch.RequestID); stages < len(reported); stages++ {
			note(string(reported[stages].Stage), reported[stages].At)
		}
	}
	if out.failure != nil {
		if plan.job == nil && stages == 0 {
			// A machine that is there and names no stages: only the refusal says that the last step was reached.
			s.sessionStarts.update(key, func(h *heldStart) { h.reachLastStep(false) })
		}
		if s.createUnanswered(uid, &sent) {
			unanswered = &sent
			if !fromBrowser {
				// Told that nothing started, its caller would ask under a new id, for a second agent.
				out.failure.Sentence = runMemberSentences["unknown_outcome"]
				if plan.where == "vm" {
					out.failure.Sentence = "reet made the reet microVM " + host + ". " + out.failure.Sentence
				}
			}
		} else {
			// Before the start is seen as failed, so that no listing has both by then.
			s.unlistRefused(uid, sent.AgentID, sent.RequestID)
		}
		failed(*out.failure)
		return
	}
	// Grant once, before publishing started. A replay, including another connection
	// polling the same request ID, must never acquire or restore permissions.
	if h.in.MCPConnectionID > 0 && !out.already {
		session, _ := out.session["id"].(string)
		if err := s.st.GrantMCPStartedSession(uid, h.in.MCPConnectionID, session); err != nil {
			// The chat is running. Reporting failure here could cause a duplicate launch.
			out.session["access_warning"] = "Session started but automatic access was unavailable. Check reet_list_context_access and reet_list_worker_access before continuing."
		}
	}
	s.sendMessages(ctx, uid, key, out)
}

// startOutcome is what became of the session a start asked for: the session, or why there is none.
type startOutcome struct {
	session map[string]any
	applied []startApplied
	already bool
	failure *createFailure
}

// browserSession starts a browser's session exactly as the create route does. again says that its create was sent
// before.
func (s *server) browserSession(ctx context.Context, uid int64, host string, launch terminalLaunch, again bool) startOutcome {
	session, err := s.createFromLaunch(ctx, uid, launch)
	// The create of a session that has closed and was removed from history matches none any more.
	if again && (session.State == terminalproto.Lost || session.State == terminalproto.Ended || errors.Is(err, store.ErrTerminalConflict) && !s.createUnanswered(uid, &launch)) {
		return startOutcome{failure: &createFailure{Sentence: sentenceSessionOver}}
	}
	if err != nil {
		why := s.startFailureOf(err, uid, &launch)
		return startOutcome{failure: &why}
	}
	if session.State == terminalproto.Creating {
		// Its machine has the create and has not said what became of it. The route's page waits for that; a start says
		// what is known.
		why := s.startFailureOf(terminalbroker.ErrOffline, uid, &launch)
		return startOutcome{failure: &why}
	}
	// As the browser reads that route's answer: the machine took the request, and nothing runs there.
	if session.State == terminalproto.Lost || session.State == terminalproto.Ended {
		if launch.Tool == "" {
			return startOutcome{failure: &createFailure{Sentence: sentenceShellLost}}
		}
		return startOutcome{failure: &createFailure{Sentence: sentenceAgentLost}}
	}
	return startOutcome{session: map[string]any{"id": session.ID, "agent_id": launch.AgentID, "title": session.Title, "machine": host, "agent": launch.Tool, "model": launch.Model, "effort": launch.Effort}}
}

// reviewedSession starts any other caller's session, with the checked approval mode. again is createReviewedChat's.
func (s *server) reviewedSession(ctx context.Context, uid int64, host string, launch terminalLaunch, inVM bool, again func(request string)) startOutcome {
	out, err := s.createReviewedChat(ctx, uid, launch.AgentID, host, launch.RequestID,
		terminalproto.Create{Yolo: launch.Yolo, Tool: launch.Tool, Model: launch.Model, Effort: launch.Effort, Prompt: launch.Prompt, Dir: launch.Dir, ProjectID: launch.ProjectID}, again)
	if err != nil {
		sentence := err.Error()
		if inVM {
			// The VM is there, so "nothing was started" would not be true. It is the VM's temporary project, which the
			// clean-up removes with the VM (bringing back a copy's work first) once nothing has used it for a while.
			why := strings.TrimSpace(strings.NewReplacer("Nothing was started.", "", "No session was started.", "").Replace(sentence))
			sentence = "reet made the reet microVM " + host + ", but the session could not start in it. " + why + " reet removes the VM by itself once nothing has used it for a while."
		}
		return startOutcome{failure: &createFailure{Sentence: sentence}}
	}
	session, _ := out["session"].(map[string]any)
	applied, _ := out["applied"].([]startApplied)
	return startOutcome{session: session, applied: applied, already: out["already_started"] == true}
}

// awaitClone follows uid's clone job id until it ends, giving reached the job at each stage it comes to. A clone that
// failed is returned with its sentence as the error; the clone runs on under the server when ctx ends first.
func (s *server) awaitClone(ctx context.Context, uid int64, id string, reached func(cloneJob)) (cloneJob, error) {
	at := ""
	for {
		j, ok := s.clones.lookup(uid, id)
		if !ok {
			return cloneJob{}, errors.New(sentenceCloneGone)
		}
		if j.stage != at && j.stage != "" {
			at = j.stage
			reached(j)
		}
		switch j.state {
		case cloneDone:
			return j, nil
		case cloneFailed:
			return j, errors.New(j.sentence)
		}
		select {
		case <-ctx.Done():
			return j, ctx.Err()
		case <-time.After(vmLookEvery):
		}
	}
}
