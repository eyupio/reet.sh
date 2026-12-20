package api

import (
	"context"
	"errors"
	"maps"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The server's own start of an agent session (docs/superpowers/specs/2026-12-19-micro-vm-everywhere-design.md): on a
// machine, or in a new reet microVM with the code from GitHub or copied from a saved project's folder. MCP, Gaffer and
// the machine's reet agent session start all reach it. A VM can take minutes to start, so a start answers at once and
// is asked again by its request id, which answers the same start and never makes a second VM.

// sessionStartInput is one start as it was asked for. Machine is the machine's id or name; at most one of ProjectID,
// Folder and Repo names the code.
type sessionStartInput struct {
	RequestID, Machine, ProjectID, Folder, Repo, Tool, Model, Effort, Prompt string
	Where                                                                    string // "vm", "machine", "" (the VM when vmChoiceFor offers it)
	From                                                                     string // "github", "folder", "" (vmChoiceFor's From)
	By                                                                       string // "mcp", "gaffer", "machine"
	ReadOnly                                                                 bool   // asked without consent because the start was held: read it, never start
	FromTurn                                                                 bool   // RequestID was made from a Gaffer turn and its arguments: a start already held under it is a repeated call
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

var startRequestID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// maxStartsRunning is how many starts one account may have starting at once, on machines and in VMs alike.
const maxStartsRunning = 32

var errStartLimit = errors.New("too many starts running")

const (
	startStarting = "starting"
	startStarted  = "started"
	startFailed   = "failed"
)

// sessionStarts holds every account's starts in memory by uid/request id. A start that has ended is kept for
// cloneKept, as a clone job is. Each runs in its own goroutine under the server's lifetime context.
type sessionStarts struct {
	mu     sync.Mutex
	starts map[string]*heldStart
	closed bool
	active sync.WaitGroup
}

type heldStart struct {
	st    sessionStart
	ended time.Time
}

// add registers st under key, unless a start is there already: that one is returned, with fresh false. A fresh start
// must be run or dropped, and its run must call active.Done. It is errStartLimit when key's account already has
// maxStartsRunning starts starting.
func (r *sessionStarts) add(key string, st sessionStart) (sessionStart, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, h := range r.starts {
		if h.st.State != startStarting && time.Since(h.ended) > cloneKept {
			delete(r.starts, k)
		}
	}
	if h := r.starts[key]; h != nil {
		return h.st, false, nil
	}
	if r.closed {
		return sessionStart{}, false, errClonesClosed
	}
	account, _, _ := strings.Cut(key, "/")
	running := 0
	for k, h := range r.starts {
		if h.st.State == startStarting && strings.HasPrefix(k, account+"/") {
			running++
		}
	}
	if running >= maxStartsRunning {
		return sessionStart{}, false, errStartLimit
	}
	if r.starts == nil {
		r.starts = map[string]*heldStart{}
	}
	r.starts[key] = &heldStart{st: st}
	r.active.Add(1)
	return st, true, nil
}

func (r *sessionStarts) get(key string) (sessionStart, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.starts[key]; h != nil {
		return h.st, true
	}
	return sessionStart{}, false
}

// startKnown reports whether uid already has a start under request id: asking again then reads it and starts nothing.
func (s *server) startKnown(uid int64, requestID string) bool {
	_, ok := s.sessionStarts.get(strconv.FormatInt(uid, 10) + "/" + requestID)
	return ok
}

// drop forgets a fresh start that could not be run.
func (r *sessionStarts) drop(key string) {
	r.mu.Lock()
	delete(r.starts, key)
	r.mu.Unlock()
	r.active.Done()
}

func (r *sessionStarts) update(key string, change func(*sessionStart)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.starts[key]; h != nil {
		change(&h.st)
		if h.st.State != startStarting {
			h.ended = time.Now()
		}
	}
}

// close refuses new starts and waits for the running ones, whose context the server has already cancelled.
func (r *sessionStarts) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.active.Wait()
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
// or of a repository on the machine), and the chat, whose folder is known now unless a clone makes it.
type sessionPlan struct {
	agent, host string
	where       string
	from        string // a VM start's: github or folder
	job         *cloneJob
	create      terminalproto.Create
	// onMachine is how to start on the machine itself, for a VM the start chose without being asked, so that a VM the
	// machine then refuses says it as a refusal at planning would.
	onMachine string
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
	key := strconv.FormatInt(uid, 10) + "/" + in.RequestID
	if st, ok := s.sessionStarts.get(key); ok {
		st.Already = st.Already || in.FromTurn
		return s.sessionStartAnswer(st), nil
	}
	// Starts are held in memory, and their request ids in the store: one a restart lost is never planned afresh, or a
	// second VM would be made.
	if reserved, err := s.st.SessionStartReservedFor(uid, in.RequestID); err != nil {
		return refused("reet could not read its starts just now. Try again.")
	} else if reserved {
		return sessionStart{}, errors.New(sentenceStartRestarted)
	}
	if in.ReadOnly {
		return refused("reet no longer holds that start. Ask again with a new request_id to start one.")
	}
	plan, sentence := s.planSessionStart(uid, in)
	if sentence != "" {
		return refused(sentence)
	}
	st, fresh, err := s.sessionStarts.add(key, sessionStart{RequestID: in.RequestID, State: startStarting, Where: plan.where, From: plan.from})
	if errors.Is(err, errStartLimit) {
		return refused(strconv.Itoa(maxStartsRunning) + " sessions of yours are starting already. Ask again once one has started.")
	}
	if err != nil {
		return refused("reet is shutting down.")
	}
	if !fresh {
		st.Already = st.Already || in.FromTurn
		return s.sessionStartAnswer(st), nil
	}
	if err := s.st.ReserveSessionStartFor(uid, in.RequestID); err != nil {
		s.sessionStarts.drop(key)
		return refused("reet could not save the start just now. Try again.")
	}
	jobID := ""
	if plan.job != nil {
		id, _, freshClone, err := s.clones.start(*plan.job)
		if err != nil {
			s.sessionStarts.drop(key)
			_ = s.st.ForgetSessionStartFor(uid, in.RequestID)
			if errors.Is(err, errCloneLimit) {
				return refused(sentenceCloneLimit)
			}
			return refused("reet is shutting down.")
		}
		if freshClone {
			go s.runClone(id, *plan.job)
		}
		jobID = id
	}
	go s.runSessionStart(uid, key, jobID, plan)
	return s.sessionStartAnswer(st), nil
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
	plan := sessionPlan{agent: machine.ID, host: machine.Host, where: in.Where,
		create: terminalproto.Create{Tool: strings.ToLower(in.Tool), Model: in.Model, Effort: in.Effort, Prompt: in.Prompt}}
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
		return no, strings.TrimSpace(machine.Host + " runs agents only in reet microVMs, so a session cannot start on the machine itself. " + choice.Why)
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
	plan.create.Dir, plan.create.ProjectID = firstOf(project.Dir, in.Folder), project.ID
	return plan, ""
}

// runSessionStart waits for the start's clone, if it has one, and then starts the chat where the clone put the code.
func (s *server) runSessionStart(uid int64, key, cloneID string, plan sessionPlan) {
	defer s.sessionStarts.active.Done()
	failed := func(sentence string) {
		s.sessionStarts.update(key, func(st *sessionStart) { st.State, st.Sentence = startFailed, sentence })
	}
	ctx := s.baseContext()
	agent, host, create := plan.agent, plan.host, plan.create
	if cloneID != "" {
		job, err := s.awaitClone(ctx, uid, cloneID, func(stage string) {
			s.sessionStarts.update(key, func(st *sessionStart) { st.Stage = stage })
		})
		switch {
		case err != nil && job.code == "vm_unsupported":
			// The machine refused the VM before making one, as when VMs were turned off since it last reported.
			failed(err.Error() + plan.onMachine + " Nothing was started.")
			return
		case err != nil && (job.code == "vm_locked" || job.code == "vm_busy"):
			failed(err.Error() + " Nothing was started.")
			return
		case err != nil:
			failed(err.Error())
			return
		}
		// A copied project has no worktree: createReviewedChat leaves its sessions in the copy.
		agent, create.Dir, create.ProjectID = job.project.Host, job.project.Dir, job.project.ID
		host = firstOf(s.machineHost(uid, agent), host)
	}
	_, requestID, _ := strings.Cut(key, "/")
	out, err := s.createReviewedChat(ctx, uid, agent, host, requestID, create)
	if err != nil && plan.where == "vm" {
		// The VM is there, so "nothing was started" would not be true. It is the VM's temporary project, which the
		// clean-up removes with the VM (bringing back a copy's work first) once nothing has used it for a while.
		why := strings.TrimSpace(strings.NewReplacer("Nothing was started.", "", "No session was started.", "").Replace(err.Error()))
		failed("reet made the reet microVM " + host + ", but the session could not start in it. " + why + " reet removes the VM by itself once nothing has used it for a while.")
		return
	}
	if err != nil {
		failed(err.Error())
		return
	}
	session, _ := out["session"].(map[string]any)
	applied, _ := out["applied"].([]startApplied)
	s.sessionStarts.update(key, func(st *sessionStart) {
		st.State, st.Stage, st.Session, st.Applied = startStarted, "", session, applied
		st.Already = out["already_started"] == true
	})
}

// awaitClone follows uid's clone job id until it ends, telling stage each step it reaches. A clone that failed is
// returned with its sentence as the error; the clone runs on under the server when ctx ends first.
func (s *server) awaitClone(ctx context.Context, uid int64, id string, stage func(string)) (cloneJob, error) {
	at := ""
	for {
		j, ok := s.clones.lookup(uid, id)
		if !ok {
			return cloneJob{}, errors.New(sentenceCloneGone)
		}
		if j.stage != at && j.stage != "" {
			at = j.stage
			stage(at)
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
