package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Projects from GitHub (docs/superpowers/specs/2026-11-13-github-repo-projects-design.md):
// the person names a repository and a machine; the machine clones it into
// ~/reet/repos/<owner>/<repo> with its own GitHub sign-in, and the folder is
// saved as an ordinary repository project that records where it came from.
// The controller never sees a GitHub credential. A clone can take minutes,
// so it runs as a job that outlives the request and the browser polls it.

const (
	// maxClonesRunning is how many clones one account may have running.
	maxClonesRunning = 5
	// cloneKept is how long a finished job's outcome can still be read.
	cloneKept = 10 * time.Minute
)

const (
	sentenceInvalidRepo = "Write the repository as owner/name, or paste its github.com link."
	sentenceCloneLimit  = "Five repositories are already being cloned. Wait for one to finish."
	sentenceCloneGone   = "That clone isn't on this account."
)

type cloneState string

const (
	cloneRunning cloneState = "cloning"
	cloneDone    cloneState = "done"
	cloneFailed  cloneState = "failed"
)

// cloneJob is one account's clone of one repository on one machine.
type cloneJob struct {
	uid         int64
	agent       string
	owner, repo string // as the person wrote them, after parsing
	name        string
	// temporary: the clone is for one start (Start an agent or a Factory
	// outcome), and its project is removed with it once nothing uses it.
	temporary bool
	// vm: the clone goes into a new VM on host, asked for first. agent is the
	// VM once it is there, and stage the step the job is at.
	vm    bool
	host  string
	stage string
	// marks: every stage the job has been at, with when.
	marks []stageMark
	// vmName: the name of the VM the host said it made, once it has.
	vmName string
	// like: the saved project this VM's clone stands in for, as it was when
	// the clone was asked for; the zero project when there is none.
	like store.FolderProject
	// copy: the VM gets a copy of like's folder from its host in place of a
	// clone from GitHub, and its work comes back beside that folder.
	copy bool
	// empty: the VM gets no code at all, for a plain terminal in its home
	// folder, and nothing comes back from it.
	empty bool
	// shell: a browser's plain terminal starts in the VM, which uses no skills, so none are waited for.
	shell bool
	// withoutSkills: the VM follows the library and had reported no skills
	// when the wait for them ran out.
	withoutSkills bool
	// stopped: the start this VM was for was stopped, and cancel ends the
	// job's waits and its clone call once it runs.
	stopped bool
	cancel  context.CancelFunc
	// left: what a failed job left on its host, in a sentence that is part
	// of its own; "" when nothing is left.
	left     string
	state    cloneState
	project  store.FolderProject // when done
	code     string              // when failed
	sentence string              // when failed
	ended    time.Time
}

// repoClones holds the clone jobs of every account in memory. Each job runs
// in its own goroutine under the server's lifetime context, which Close
// cancels before close waits for the jobs.
type repoClones struct {
	mu     sync.Mutex
	jobs   map[string]*cloneJob
	closed bool
	now    func() time.Time
	active sync.WaitGroup
}

var (
	errCloneLimit   = errors.New("too many clones running")
	errClonesClosed = errors.New("the server is closing")
)

func (c *repoClones) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// forgetEnded drops jobs that ended more than cloneKept ago. Callers hold mu.
func (c *repoClones) forgetEnded() {
	now := c.clock()
	for id, j := range c.jobs {
		if j.state != cloneRunning && now.Sub(j.ended) > cloneKept {
			delete(c.jobs, id)
		}
	}
}

// runningFor counts uid's clones that have not ended. Callers hold mu.
func (c *repoClones) runningFor(uid int64) int {
	n := 0
	for _, j := range c.jobs {
		if j.uid == uid && j.state == cloneRunning {
			n++
		}
	}
	return n
}

// start registers a copy of j and reports its id and folder. A running job
// for the same account, machine and repository (owner and repo compared
// without regard to case) is returned instead, with fresh false. The error is
// errCloneLimit when the account already runs maxClonesRunning clones and
// errClonesClosed once the server is closing. A fresh job must be run, and
// its run must call active.Done.
func (c *repoClones) start(j cloneJob) (id, dir string, fresh bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return "", "", false, errClonesClosed
	}
	c.forgetEnded()
	for id, other := range c.jobs {
		same := other.uid == j.uid && other.agent == j.agent && strings.EqualFold(other.owner, j.owner) && strings.EqualFold(other.repo, j.repo)
		// Each clone into a VM is a VM of its own.
		if same && other.state == cloneRunning && !j.vm && !other.vm {
			return id, cloneDir(other.owner, other.repo), false, nil
		}
	}
	if c.runningFor(j.uid) >= maxClonesRunning {
		return "", "", false, errCloneLimit
	}
	if c.jobs == nil {
		c.jobs = map[string]*cloneJob{}
	}
	id = cloneID()
	j.state = cloneRunning
	c.jobs[id] = &j
	c.active.Add(1)
	return id, cloneDir(j.owner, j.repo), true, nil
}

// stage records the step a clone into a VM is at.
func (c *repoClones) stage(id, stage string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j := c.jobs[id]
	j.stage = stage
	j.marks = append(j.marks, stageMark{stage, c.clock()})
}

// named records the name of the VM a clone made.
func (c *repoClones) named(id, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobs[id].vmName = name
}

// leaves records what a clone that failed left on its host.
func (c *repoClones) leaves(id, sentence string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobs[id].left = sentence
}

// waits gives job id the context of its waits and its clone call: it ends with
// server, or when the job is stopped, which it may have been already.
func (c *repoClones) waits(id string, server context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(server)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobs[id].cancel = cancel
	if c.jobs[id].stopped {
		cancel()
	}
	return ctx, cancel
}

// stop has a clone into a VM end early, because its start was stopped: its
// waits and its clone call end now, while a host that is making the VM is
// waited for, or nobody would know of the VM. A clone on the machine itself
// runs on. What the job does about its VM is runClone's.
func (c *repoClones) stop(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j := c.jobs[id]
	if j == nil || !j.vm {
		return
	}
	j.stopped = true
	if j.cancel != nil {
		j.cancel()
	}
}

// isStopped reports whether stop reached job id.
func (c *repoClones) isStopped(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jobs[id].stopped
}

// noSkills records that a clone into a VM ended before the VM's skills came.
func (c *repoClones) noSkills(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobs[id].withoutSkills = true
}

// finish records how job id ended.
func (c *repoClones) finish(id string, project store.FolderProject, code, sentence string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j := c.jobs[id]
	if code == "" {
		j.state, j.project = cloneDone, project
	} else {
		j.state, j.code, j.sentence = cloneFailed, code, sentence
	}
	j.ended = c.clock()
}

// lookup returns a copy of uid's job id; another account's is not found.
func (c *repoClones) lookup(uid int64, id string) (cloneJob, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.forgetEnded()
	j := c.jobs[id]
	if j == nil || j.uid != uid {
		return cloneJob{}, false
	}
	found := *j
	found.marks = slices.Clone(j.marks)
	return found, true
}

// running reports how many of uid's clones are running (tests).
func (c *repoClones) running(uid int64) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runningFor(uid)
}

// close refuses new jobs and waits for the running ones, whose context the
// server has already cancelled.
func (c *repoClones) close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.active.Wait()
}

func cloneID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure randomness unavailable")
	}
	return hex.EncodeToString(b[:])
}

// cloneDir is where the clone lands, as the person reads it.
func cloneDir(owner, repo string) string { return "~/reet/repos/" + owner + "/" + repo }

// dir is the folder the job's code lands in: its host puts a copy there, and an empty VM has only its home folder.
func (j cloneJob) dir() string {
	switch {
	case j.empty:
		return terminalproto.VMGuestHome
	case j.copy:
		return terminalproto.VMGuestRepos + "/" + terminalproto.VMWorkName(j.like.Dir)
	}
	return cloneDir(j.owner, j.repo)
}

// cloneAsk is a clone as it was asked for: the clone route's body.
type cloneAsk struct {
	Host string `json:"host"`
	Repo string `json:"repo"`
	Name string `json:"name"`
	// Temporary: cloned for one start, removed once it is done with.
	Temporary bool `json:"temporary"`
	// VM: cloned into a new VM on the machine, for one start.
	VM bool `json:"vm"`
	// Like: a saved project to start in a VM. The machine and the
	// repository are that project's own, whatever host and repo say, and
	// the VM's project takes its settings.
	Like string `json:"like"`
	// From: where the VM's code comes from, "github" (the default) or
	// "folder", a copy of like's folder made by its machine.
	From string `json:"from"`
	// Empty: a new VM with no code in it, for a plain terminal.
	Empty bool `json:"empty"`
}

// checkClone is the job in comes to, or why it is refused: everything a
// create checks without the folder. It asks no machine.
func (s *server) checkClone(uid int64, in cloneAsk) (cloneJob, *projectRefusal) {
	no := func(status int, code, field, sentence string) (cloneJob, *projectRefusal) {
		return cloneJob{}, &projectRefusal{status, code, field, sentence, ""}
	}
	if in.Empty && (!in.VM || in.Like != "" || in.Repo != "" || in.From != "") {
		return no(http.StatusUnprocessableEntity, "empty_needs_vm", "", "Only a reet microVM can start empty, with no project or repository.")
	}
	copied := in.From == "folder"
	if in.From != "" && in.From != "github" && !copied {
		return no(http.StatusUnprocessableEntity, "from_unknown", "from", "Choose where a reet microVM gets its code: github or folder.")
	}
	if copied && (!in.VM || in.Like == "") {
		return no(http.StatusUnprocessableEntity, "copy_needs_project", "like", "Only a saved project's folder can be copied, and only into a reet microVM.")
	}
	var like store.FolderProject
	if in.Like != "" {
		p, err := s.st.FolderProjectFor(uid, in.Like)
		switch {
		case err != nil:
			return cloneJob{}, folderRefusal(err, "")
		case !in.VM:
			return no(http.StatusUnprocessableEntity, "like_needs_vm", "like", "A saved project is only cloned afresh for a reet microVM.")
		case p.Origin == "" && p.Remote == "" && !copied:
			return no(http.StatusUnprocessableEntity, "no_github", "like", "A reet microVM needs a repository on GitHub.")
		}
		like, in.Host, in.Repo = p, p.Host, p.Origin
		if in.Repo == "" {
			in.Repo = p.Remote
		}
	}
	// A copy needs no repository: the folder is the project's own.
	owner, repo, ok := terminalproto.ParseGitHubRepo(in.Repo)
	if !ok && !copied && !in.Empty {
		return no(http.StatusUnprocessableEntity, "invalid_repo", "repo", sentenceInvalidRepo)
	}
	names, err := s.machineNames(uid)
	if err != nil {
		return cloneJob{}, folderRefusal(err, "")
	}
	if _, enrolled := names[in.Host]; !enrolled {
		return no(http.StatusUnprocessableEntity, "unknown_machine", "host", sentenceFolderMachine)
	}
	name := strings.TrimSpace(in.Name)
	if name != "" && !folderNameShape(name) {
		return no(http.StatusUnprocessableEntity, "invalid_name", "name", sentenceFolderName)
	}
	machine := machineLabel(names, in.Host)
	if err := s.st.FolderProjectRoomFor(uid, name); err != nil {
		return cloneJob{}, folderRefusal(err, machine)
	}
	if in.VM && s.terminals.Locked(uid, in.Host) {
		return no(http.StatusConflict, "vm_locked", "", machine+" is locked. Unlock it on the machine first.")
	}
	if !s.terminals.Ready(uid, in.Host) {
		return no(http.StatusConflict, "machine_offline", "", machine+" is offline. Try again when it's back.")
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, in.Host)
	_, _, isVM := s.vmHostOf(uid, in.Host)
	switch {
	case in.VM && (err != nil || isVM || !caps.Capabilities.VMMake || !caps.Capabilities.VMEnd):
		// It must be able to remove what it makes: a start that fails leaves no VM behind.
		return no(http.StatusConflict, "vm_unsupported", "", sentenceNoVMs(machine))
	case !in.VM && (err != nil || !caps.Capabilities.RepoClone):
		return no(http.StatusConflict, "repo_clone_unsupported", "", sentenceRepoCloneOld(machine))
	case copied && (caps.Capabilities.VMHost == nil || !caps.Capabilities.VMHost.Copy):
		return no(http.StatusConflict, "vm_copy_unsupported", "", sentenceNoCopy(machine, caps.Capabilities.ProjectWork))
	}
	return cloneJob{uid: uid, agent: in.Host, owner: owner, repo: repo, name: name, temporary: in.Temporary || in.VM, vm: in.VM, host: in.Host, like: like, copy: copied, empty: in.Empty}, nil
}

// cloneNotTaken is why clones.start did not take a job.
func cloneNotTaken(err error) *projectRefusal {
	if errors.Is(err, errCloneLimit) {
		return &projectRefusal{http.StatusTooManyRequests, "clone_limit", "", sentenceCloneLimit, ""}
	}
	return &projectRefusal{http.StatusServiceUnavailable, "server_closing", "", "reet couldn't do that just now. Try again.", ""}
}

// folderProjectFromGitHub starts a clone of a GitHub repository on one of the
// account's machines, to be saved as a project when it is done. Everything
// checkClone checks is refused at once; the clone then runs as a job (202 with
// its id), read with folderProjectClone.
func (s *server) folderProjectFromGitHub(w http.ResponseWriter, r *http.Request) {
	var in cloneAsk
	if !folderProjectBody(w, r, &in) {
		return
	}
	job, refusal := s.checkClone(s.uid(r), in)
	if refusal != nil {
		refusal.write(w)
		return
	}
	id, dir, fresh, err := s.clones.start(job)
	if err != nil {
		cloneNotTaken(err).write(w)
		return
	}
	if job.copy || job.empty {
		dir = job.dir()
	}
	if fresh {
		// The job holds no part of the request: it reads only its own copy of
		// what was asked, and its outcome is read with folderProjectClone.
		go s.runClone(id, job)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"cloneId": id, "dir": dir})
}

// sentenceNoCopy says why machine cannot copy a folder into a VM: a reet that knows how (it can merge work back) has
// a template from before, and any other is older.
func sentenceNoCopy(machine string, projectWork bool) string {
	if projectWork {
		return "Run reet agent vm prepare on " + machine + " again to copy folders into VMs."
	}
	return "Update reet on " + machine + " to copy folders into VMs."
}

const sentenceReadOnlyNow = "This account is read-only now, so nothing was started."

func sentenceRepoCloneOld(machine string) string {
	return "Update reet on " + machine + " to add projects from GitHub. It also needs git and the GitHub CLI."
}

// runClone asks the machine for the clone and saves the project through the
// same checks and store path as a create. It runs under the server's
// lifetime, bounded by the clone's own deadline.
func (s *server) runClone(id string, job cloneJob) {
	defer s.clones.active.Done()
	ctx, cancel := s.clones.waits(id, s.baseContext())
	defer cancel()
	failed := func(code, sentence string) { s.clones.finish(id, store.FolderProject{}, code, sentence) }
	var vm store.SyncAgent
	if job.vm {
		made, host, code, sentence := s.vmForClone(ctx, id, &job)
		if code != "" {
			failed(code, sentence)
			return
		}
		// The VM was made for this clone, so it goes when the clone fails.
		vm = made
		name, _, _ := strings.Cut(vm.Host, ".")
		failed = func(code, sentence string) {
			if code == string(terminalproto.RepoCloneNotSignedIn) {
				// It is gone by the time this is read, and its sign-ins are its host's to hand it.
				sentence = name + " has no GitHub sign-in that can read " + job.owner + "/" + job.repo + ". Give " + host.Host + "'s VMs one with reet agent vm signin set GH_TOKEN there, then try again."
			}
			s.clones.finish(id, store.FolderProject{}, code, s.vmUnused(id, job.uid, vm.ID, name, host, sentence))
		}
	}
	// A copy is in the VM once it runs. An empty VM stands in for no project, so it has no branch.
	result := terminalproto.RepoCloneResult{Dir: job.dir(), DefaultBranch: job.like.BaseBranch}
	if !job.copy && !job.empty {
		ctx, cancel := context.WithTimeout(ctx, terminalbroker.RepoCloneCallTimeout)
		defer cancel()
		var err error
		result, err = s.terminals.CloneRepo(ctx, job.uid, job.agent, terminalproto.RepoClone{Owner: job.owner, Repo: job.repo})
		machine := s.machineHost(job.uid, job.agent)
		if machine == "" {
			machine = "that machine"
		}
		if err != nil || result.Reason != "" {
			failed(cloneRefusal(err, result, machine, job.owner+"/"+job.repo))
			return
		}
	}
	// The one place that decides between the two ends of a stopped clone: here
	// the job still removes its VM, and once the project is saved the start does.
	if s.clones.isStopped(id) {
		failed("stopped", sentenceStartStopped)
		return
	}
	saved, refusal := s.saveCloned(job, result)
	if refusal != nil {
		failed(refusal.code, refusal.sentence)
		return
	}
	if job.vm {
		name, _, _ := strings.Cut(vm.Host, ".")
		_ = s.st.VMMade(job.uid, job.host, name) // it has its project: from here the VM is the person's
	}
	// A plain terminal starts no agent, so it does not wait for the VM's skills.
	if job.vm && !job.empty && !job.shell && s.vmAwaitSkills(ctx, id, job.uid, vm) {
		s.clones.noSkills(id)
	}
	s.clones.finish(id, saved, "", "")
}

// saveCloned saves the clone as a repository project, as a create would, and
// audits it as one with where it came from.
func (s *server) saveCloned(job cloneJob, result terminalproto.RepoCloneResult) (store.FolderProject, *projectRefusal) {
	names, err := s.machineNames(job.uid)
	if err != nil {
		return store.FolderProject{}, folderRefusal(err, "")
	}
	p := store.FolderProject{Host: job.agent, Dir: result.Dir, Name: job.name, IsRepo: true, BaseBranch: result.DefaultBranch,
		Origin: job.owner + "/" + job.repo, Cloned: result.Marked, Temporary: job.temporary}
	if job.copy {
		// A copy came from no repository: it is the folder of the project it was copied from.
		p.Origin, p.CopiedFrom = "", job.like.ID
	}
	if job.empty {
		p.Origin, p.IsRepo = "", false
	}
	var like *store.FolderProject
	if job.like.ID != "" {
		// Work in the VM starts where work on the saved project does, with
		// what it starts with. Not DefaultYolo: nothing about a VM turns YOLO on.
		// Checked as that project is when it is edited: settings it has kept
		// from before today's rules are no reason to throw the VM away.
		like = &job.like
		if like.BaseBranch != "" {
			p.BaseBranch = like.BaseBranch
		}
		p.WorktreeDefault, p.PullLatest, p.StarterPrompt = like.WorktreeDefault, like.PullLatest, like.StarterPrompt
		p.DefaultTool, p.DefaultModel, p.DefaultEffort = like.DefaultTool, like.DefaultModel, like.DefaultEffort
		if p.DefaultTool == "" {
			// A model saved with no agent, which only an older row has: the
			// store takes no new project with one.
			p.DefaultModel = ""
		}
	}
	if refusal := s.checkFolderProject(job.uid, names, &p, like); refusal != nil {
		return store.FolderProject{}, refusal
	}
	saved, err := s.st.CreateFolderProjectFor(job.uid, p)
	if err != nil {
		return store.FolderProject{}, folderRefusal(err, machineLabel(names, p.Host))
	}
	detail := folderAuditDetail(saved, names)
	detail["origin"], detail["cloned"] = saved.Origin, saved.Cloned
	if saved.CopiedFrom != "" {
		detail["copiedFrom"] = saved.CopiedFrom
	}
	s.event(job.uid, "ui", "project-add", "", detail)
	return saved, nil
}

// cloneRefusal words a clone that left no project: the machine's reason, or
// the broker's error. machine is the machine's current name; repo is
// owner/name as the person wrote it.
func cloneRefusal(err error, result terminalproto.RepoCloneResult, machine, repo string) (code, sentence string) {
	switch {
	case errors.Is(err, terminalbroker.ErrReadOnly):
		return "read_only", sentenceReadOnlyNow
	case errors.Is(err, terminalbroker.ErrRepoCloneUnsupported):
		return "repo_clone_unsupported", sentenceRepoCloneOld(machine)
	case errors.Is(err, terminalbroker.ErrOffline):
		return "machine_offline", machine + " is offline. Try again when it's back."
	case err != nil:
		// No answer in time, an answer reet didn't expect, or the server
		// shutting down: whether anything was kept there is unknown.
		return string(terminalproto.RepoCloneFailed), "Couldn't clone " + repo + " on " + machine + "."
	}
	switch reason := result.Reason; reason {
	case terminalproto.RepoCloneNotSignedIn:
		return string(reason), machine + " isn't signed in to GitHub. Run gh auth login there, then try again."
	case terminalproto.RepoCloneNoAccess:
		return string(reason), "GitHub has no " + repo + " that " + machine + "'s sign-in can read."
	case terminalproto.RepoCloneExists:
		return string(reason), "~/reet/repos/" + repo + " on " + machine + " already holds something else. Move it, or add that folder as a project."
	case terminalproto.RepoCloneTimedOut:
		return string(reason), "Cloning " + repo + " took longer than 10 minutes and was stopped. Nothing was kept."
	case terminalproto.RepoCloneBusy:
		return string(reason), machine + " is already cloning a repository. Try again when it finishes."
	case terminalproto.RepoCloneDenied:
		// The machine answers denied for each of these and the controller is
		// not told which: a missing gh is not advertised again.
		return string(reason), machine + " refused to clone: terminal access is off there, or git or the GitHub CLI is missing."
	case terminalproto.RepoCloneSSHRewrite:
		return string(reason), machine + "'s git settings send github.com over ssh, which reet doesn't use for cloning. Clone " + repo + " there yourself and add the folder as a project."
	}
	said := ""
	if result.Detail != "" {
		said = " Git said: " + strings.TrimRight(result.Detail, ".") + "."
	}
	return string(terminalproto.RepoCloneFailed), "Couldn't clone " + repo + " on " + machine + "." + said
}

// folderProjectClone answers one of the account's clone jobs: cloning, done
// with the saved project, or failed with a code and one sentence.
func (s *server) folderProjectClone(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	job, ok := s.clones.lookup(uid, r.PathValue("id"))
	if !ok {
		writeErrCode(w, http.StatusNotFound, "clone_not_found", "", sentenceCloneGone, "")
		return
	}
	switch job.state {
	case cloneDone:
		names, vms, err := s.machineNamesAndVMs(uid)
		if err != nil {
			folderRefusal(err, "").write(w)
			return
		}
		out := map[string]any{"state": cloneDone, "project": viewFolderProject(job.project, names, vms)}
		if job.withoutSkills {
			out["withoutSkills"] = true
		}
		writeJSON(w, http.StatusOK, out)
	case cloneFailed:
		writeJSON(w, http.StatusOK, map[string]any{"state": cloneFailed, "code": job.code, "sentence": job.sentence})
	default:
		out := map[string]any{"state": cloneRunning}
		if job.stage != "" {
			out["stage"] = job.stage
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// githubRepoJSON is one repository a machine's GitHub sign-in reaches.
type githubRepoJSON struct {
	Name     string `json:"name"`
	Private  bool   `json:"private"`
	PushedAt int64  `json:"pushedAt"`
}

// folderProjectGitHubRepos lists the GitHub repositories one of the account's
// machines can clone with its own gh sign-in (its own, its organizations' and
// those shared with it), most recently pushed first, at most 200. Nothing
// about GitHub is stored or reaches the controller but the names.
func (s *server) folderProjectGitHubRepos(w http.ResponseWriter, r *http.Request) {
	q, ok := machineQuery(r, "host")
	host := q.Get("host")
	if !ok || !terminalproto.ValidID(host) {
		writeErrCode(w, http.StatusUnprocessableEntity, "unknown_machine", "host", sentenceFolderMachine, "")
		return
	}
	uid := s.uid(r)
	names, err := s.machineNames(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	if _, enrolled := names[host]; !enrolled {
		writeErrCode(w, http.StatusUnprocessableEntity, "unknown_machine", "host", sentenceFolderMachine, "")
		return
	}
	machine := machineLabel(names, host)
	result, err := s.terminals.ListRepos(r.Context(), uid, host)
	if err != nil || result.Reason != "" {
		status, code, sentence := repoListRefusal(err, result.Reason, machine)
		writeErrCode(w, status, code, "", sentence, "")
		return
	}
	repos := make([]githubRepoJSON, 0, len(result.Repos))
	for _, e := range result.Repos {
		repos = append(repos, githubRepoJSON{Name: e.Name, Private: e.Private, PushedAt: e.PushedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": repos, "more": result.More})
}

// repoListRefusal words a listing that gave no list: the machine's reason,
// or the broker's error. machine is the machine's current name.
func repoListRefusal(err error, reason terminalproto.RepoListReason, machine string) (status int, code, sentence string) {
	switch {
	case errors.Is(err, terminalbroker.ErrRepoListUnsupported):
		return http.StatusConflict, "repo_list_unsupported", "Update reet on " + machine + " to list its GitHub repositories. You can still type one."
	case errors.Is(err, terminalbroker.ErrMachineTimeout):
		return http.StatusGatewayTimeout, "machine_timeout", machine + " didn't list its repositories in time. Try again, or type one."
	case errors.Is(err, terminalproto.ErrInvalid), errors.Is(err, terminalbroker.ErrMachineAnswer):
		return http.StatusBadGateway, "machine_error", "Couldn't list " + machine + "'s repositories. Type one instead."
	case err != nil:
		return http.StatusConflict, "machine_offline", machine + " is offline. Try again when it's back."
	}
	switch reason {
	case terminalproto.RepoListNotSignedIn:
		return http.StatusConflict, string(reason), machine + " isn't signed in to GitHub. Run gh auth login there, then try again."
	case terminalproto.RepoListDenied:
		return http.StatusConflict, string(reason), machine + " refused to list repositories: terminal access is off there, or the GitHub CLI is missing."
	case terminalproto.RepoListBusy:
		return http.StatusConflict, string(reason), machine + " is already listing its repositories. Try again in a moment."
	case terminalproto.RepoListTimedOut:
		return http.StatusGatewayTimeout, string(reason), "GitHub didn't answer " + machine + " in time. Try again, or type one."
	}
	return http.StatusBadGateway, string(terminalproto.RepoListFailed), "Couldn't list " + machine + "'s repositories. Type one instead."
}
