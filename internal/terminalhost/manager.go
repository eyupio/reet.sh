//go:build linux || darwin

package terminalhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type ManagerOptions struct {
	EnrollmentID string
	Layout       Layout
	Home         string
	// Consent must re-read locally bound enrollment/opt-in. A controller cannot
	// supply it. Later network callers must additionally authenticate the owner.
	Consent func() error
	// Git runs git for worktrees and branch listings; nil means ExecGit.
	// Only tests set it.
	Git GitRunner
	// BrowseConsent re-reads the machine's local folder-browse switch
	// (reet terminal browse on|off) before each browse request. nil or an
	// error refuses browsing. The connector reads it; the manager does not.
	BrowseConsent func() error
	// ClipboardConsent re-reads the machine's local clipboard switch
	// (reet terminal clipboard on|off). nil means forwarding is allowed, as
	// it is by default. An error turns the tmux server's set-clipboard off.
	ClipboardConsent func() error
	// UploadConsent re-reads the machine's local upload switch
	// (reet terminal uploads on|off). nil means uploads are allowed, as they
	// are by default. An error refuses every upload.
	UploadConsent func() error
	// ModelsConsent re-reads the machine's local model-listing switch
	// (reet terminal models on|off). nil means listing is refused, as it is
	// by default; an error refuses it too.
	ModelsConsent func() error
	// YoloConsent re-reads the machine's local YOLO switch
	// (reet terminal yolo on|off). nil means YOLO is refused, as it is by
	// default; an error refuses it too.
	YoloConsent func() error
	// HostAgents re-reads whether the machine starts agents on itself
	// (reet agent vm only on|off). nil means it does, as by default; an
	// error refuses every agent start, and never a plain shell or a desk.
	HostAgents func() error
	// Locked re-reads the machine's local lock (reet agent lock). While it
	// reports true, Run closes every attachment; sessions keep running.
	Locked func() bool
	// MakeVM makes a VM on this machine, starts it and enrols it under the
	// machine, and answers only when that is done or has failed; what it
	// made and could not finish, it removes. It reads the machine's own
	// settings and lock each time. With again it boots the VM of that name
	// the machine kept, and makes or removes none. nil where the machine
	// makes none.
	MakeVM func(ctx context.Context, req terminalproto.VMMake) terminalproto.VMMakeResult
	// EndVM ends a VM on this machine: shut down with its disk kept, or
	// destroyed. Nil where the machine's agent has no VMs.
	EndVM func(ctx context.Context, req terminalproto.VMEnd) terminalproto.VMEndResult
	// RebuildVMTemplate begins making the machine's template again, with its agents, and answers at once. Nil where
	// the machine's agent has no VMs.
	RebuildVMTemplate func() terminalproto.VMTemplateResult
	// SetVMLimits changes the machine's VM limits. Nil where the machine's agent has no VMs.
	SetVMLimits func(terminalproto.VMLimits) terminalproto.VMLimitsResult
	// SetProjectVars sets or removes one of a project's variables. Nil where the machine's agent keeps none.
	SetProjectVars func(terminalproto.ProjectVars) terminalproto.ProjectVarsResult
	// ProjectVars is where the machine keeps its projects' variables.
	ProjectVars projectvars.Store
	// ProjectWork merges or discards work a VM left beside a folder. Nil where the machine has none.
	ProjectWork func(ctx context.Context, req terminalproto.ProjectWork) terminalproto.ProjectWorkResult
	// ApplyConsent re-reads the machine's local allow-apply opt-in
	// (reet agent allow-apply on|off), the one skills use, before a setup
	// copy is planned, applied or undone. nil or an error refuses it.
	ApplyConsent func() error
	// OtherLive reports the live sessions this machine runs outside the
	// manager (its structured chats), so MaxLiveSessions is one number for
	// both. held is true when sessionID already holds a slot there (a session
	// changing kind), so its create takes no new one. moving names the sessions
	// in the middle of changing kind that are live on neither side for a
	// moment: each still holds its slot. nil counts none.
	OtherLive func(sessionID string) (n int, held bool, moving []string)
}

type Manager struct {
	enrollment string
	layout     Layout
	home       string
	tmux       Tmux
	consent    func() error
	// locked nil means the machine is never locked.
	locked    func() bool
	otherLive func(sessionID string) (int, bool, []string)
	// clipboardConsent nil means clipboard forwarding is allowed.
	clipboardConsent func() error
	// uploadConsent nil means image uploads are allowed.
	uploadConsent func() error
	// yoloConsent nil means YOLO sessions are refused.
	yoloConsent func() error
	// hostAgents nil means agents start on the machine itself.
	hostAgents func() error
	// projectVars is where the machine keeps its projects' variables.
	projectVars projectvars.Store
	// clipboardSet and clipboardOn remember the last set-clipboard value the
	// manager applied to the running tmux server.
	clipboardSet bool
	clipboardOn  bool
	// lookPath finds agent binaries for launch presets; tests replace it.
	lookPath func(string) (string, error)
	// toolVersion reads what an agent binary prints for --version; tests replace it.
	toolVersion func(context.Context, string) string
	// git runs git for worktrees (ExecGit); tests replace it.
	git GitRunner
	// worktreeMu is held for the whole of a worktree create and a worktree
	// remove, which release mu around git. It is always taken before mu.
	worktreeMu sync.Mutex
	mu         sync.Mutex
	uploadMu   sync.Mutex
	// uploadReserved counts quota already promised to uploads that are
	// streaming but have not published a file yet.
	uploadReserved map[string]uploadReservation
	closed         bool
	attachments    map[string]*Attachment
	deadSeen       map[string]time.Time
	// prompts remembers, per agent session, what the last look at its screen
	// found, so a question still on screen raises attention once.
	prompts map[string]promptWatch
	// promptEvery and promptAgain replace promptReadEvery and promptReadAgain
	// when set, so a test need not wait out the real gaps.
	promptEvery, promptAgain time.Duration
	// probeTimeout replaces the five seconds Run gives each look at tmux when
	// set, so a test need not wait them out.
	probeTimeout time.Duration
	// answered holds, per agent session, the question an option was last
	// chosen for, until that question leaves the screen or is drawn anew;
	// rounds counts the times a session's same question was asked again.
	answered map[string]answeredQuestion
	rounds   map[string]int
	// sendKeys replaces tmux send-keys for an answer when set, and paneDead
	// the check that the pane's process is still there; only tests set them.
	sendKeys func(ctx context.Context, pane string, keys []string) error
	paneDead func(ctx context.Context, pane string) (bool, error)
	// liveDir is each session's live working folder as the last sweep read
	// it, kept in memory only: the registry's strict reader on an older reet
	// would refuse a new field. List reports it as ManagedSession.LiveDir.
	liveDir map[string]string
	// readLiveDirs replaces liveDirs when set; only tests set it.
	readLiveDirs func(context.Context) (map[string]string, error)
	changed      chan struct{}
	// shell replaces the shell a plain create starts (loginShell) when set;
	// only tests set it.
	shell string
	// deskStarts records, per desk pane session this manager started, the
	// shell kind whose history it keeps or why it keeps none (desk_shell.go).
	// It is in memory only, like liveDir.
	deskStarts map[string]deskStart
	// deskForget holds each pane's pending second history removal; deskMu
	// guards it (its timers run without m.mu).
	deskMu     sync.Mutex
	deskForget map[string]*time.Timer
}

func NewManager(ctx context.Context, opts ManagerOptions) (*Manager, error) {
	if !terminalproto.ValidID(opts.EnrollmentID) || opts.Consent == nil {
		return nil, ErrTerminalDisabled
	}
	if err := Check(opts.Layout); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(opts.Home) {
		return nil, ErrUnsafePath
	}
	if info, err := os.Stat(opts.Home); err != nil || !info.IsDir() {
		return nil, ErrUnsafePath
	}
	tmux, err := FindTmux(ctx)
	if err != nil {
		return nil, err
	}
	git := opts.Git
	if git == nil {
		git = ExecGit
	}
	m := &Manager{enrollment: opts.EnrollmentID, layout: opts.Layout, home: opts.Home, tmux: tmux, consent: opts.Consent, locked: opts.Locked, otherLive: opts.OtherLive, clipboardConsent: opts.ClipboardConsent, uploadConsent: opts.UploadConsent, yoloConsent: opts.YoloConsent, hostAgents: opts.HostAgents, projectVars: opts.ProjectVars, lookPath: exec.LookPath, toolVersion: readToolVersion, git: git, attachments: map[string]*Attachment{}, deadSeen: map[string]time.Time{}, uploadReserved: map[string]uploadReservation{}, liveDir: map[string]string{}, changed: make(chan struct{}), deskStarts: map[string]deskStart{}, deskForget: map[string]*time.Timer{}}
	// Validate a present registry even when tmux is offline. Never silently
	// repair an unreadable file or adopt sessions from another enrollment.
	lock, err := m.registryLock(ctx)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	registry, err := m.loadRegistry()
	if err != nil {
		return nil, err
	}
	// Uploads are derived state: an unsweepable upload root must not stop the
	// connector. Only folders for sessions that still reserve quota survive.
	active := make(map[string]bool, len(registry.Sessions))
	for id, s := range registry.Sessions {
		if s.State.ReservesQuota() {
			active[id] = true
		}
	}
	_ = m.sweepUploads(active, time.Now())
	// Old desk pane history no session names goes too; the same never stops
	// the connector.
	_ = m.sweepDeskHistory(registry, time.Now())
	return m, nil
}

func (m *Manager) name(id string) string {
	sum := sha256.Sum256([]byte(m.enrollment + "\x00" + id))
	return "reet-" + hex.EncodeToString(sum[:16])
}
func (m *Manager) allowed() error {
	if m.closed {
		return ErrManagerClosed
	}
	if m.consent() != nil {
		return ErrTerminalDisabled
	}
	return nil
}

// consented reads the local terminal switch on its own, so work a create can
// do before it takes the lock (fetching the base) is skipped when the machine
// is going to refuse it. The decision is made again under the lock.
func (m *Manager) consented() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open() == nil
}

// full reports whether a new session under sessionID would pass the machine's
// cap, counting the live sessions kept outside the manager too.
func (m *Manager) full(r hostRegistry, sessionID string) bool {
	other, held := 0, false
	var moving []string
	if m.otherLive != nil {
		other, held, moving = m.otherLive(sessionID)
	}
	return !held && liveSessions(r, moving...)+other >= MaxLiveSessions
}

// LiveSessions is how many terminal sessions reserve quota now, with those of
// moving (sessions changing kind) that are not among them.
func (m *Manager) LiveSessions(ctx context.Context, moving ...string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lock, err := m.registryLock(ctx)
	if err != nil {
		return 0, err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	return liveSessions(r, moving...), err
}

// liveSessions counts the sessions that reserve quota, and each of held that
// is not one of them: a slot kept for a session that is live nowhere just now.
func liveSessions(r hostRegistry, held ...string) int {
	n := 0
	for _, s := range r.Sessions {
		if s.State.ReservesQuota() {
			n++
		}
	}
	for _, id := range held {
		if s, ok := r.Sessions[id]; !ok || !s.State.ReservesQuota() {
			n++
		}
	}
	return n
}

func updatedAt(s ManagedSession) int64 {
	now := time.Now().UnixMilli()
	if now < s.UpdatedAt {
		return s.UpdatedAt
	}
	return now
}

// Changed signals durable metadata changes without queuing content or an
// unbounded event history. Obtain the channel BEFORE List, then reconcile again
// when it closes. A later broker must translate snapshots into notifications.
func (m *Manager) Changed() <-chan struct{} { m.mu.Lock(); defer m.mu.Unlock(); return m.changed }

// Create persists intent before issuing tmux new-session, then persists its
// receipt before returning. A retry is lookup/reconciliation, never recreation.
func (m *Manager) Create(ctx context.Context, requestID, sessionID string, in terminalproto.Create) (ManagedSession, error) {
	valid := terminalproto.ValidID(requestID) && terminalproto.ValidID(sessionID) &&
		in.Validate() == nil
	if !valid {
		return ManagedSession{}, terminalproto.ErrInvalid
	}
	// The base a worktree create starts from is fetched here, before the lock:
	// no call that reaches github.com may run while m.mu or the registry lock
	// is held, or one machine with hanging DNS would freeze every listing for
	// the whole fetch budget. PrepareWorktreeFrom resolves the start from what
	// this found, reaching nothing. A retry whose worktree is already there
	// fetches nothing (PlanBase).
	// Nothing is fetched for a create this machine will refuse anyway; the
	// answer is settled again under the lock below, which is the one that
	// decides.
	var plan BasePlan
	withDirs, _ := terminalproto.ParseWith(in.With)
	withPlans := make([]BasePlan, len(withDirs))
	if in.Worktree != "" && m.consented() {
		plan = PlanBase(ctx, m.home, in.Dir, in.Project, in.Worktree, in.Base, baseFresh(ctx), m.git)
		for i, d := range withDirs {
			if d.Worktree {
				withPlans[i] = PlanBase(ctx, m.home, d.Dir, in.Project, in.Worktree, d.Base, baseFresh(ctx), m.git)
			}
		}
	}
	// Here and not under a lock, as a VM that has only just started may still be taking them. An error is told below, once
	// a request made again has had its answer.
	handed, handedErr := HandedVars(ctx)
	// A worktree is made (or, on a retry with a new request id, adopted) last
	// before the intent is saved, and the agent starts in it. Until tmux has
	// shown that no session was started, a worktree this call created is
	// removed again on any failure; an adopted one is never touched.
	// A new request id with the SAME run token (and Project and repository)
	// adopts the existing worktree and starts another agent in it. Preventing
	// that is the orchestrator's job: it derives request ids from run,
	// position and attempt, and uses a new attempt only after a definite
	// refusal, when no agent was started.
	var worktree Worktree
	var withTrees []Worktree
	started := false
	if in.Worktree != "" {
		// worktreeMu, not m.mu, keeps this create and a remove of the same
		// worktree apart: git runs below with m.mu released. The undo is
		// deferred here so it too runs without m.mu.
		m.worktreeMu.Lock()
		defer m.worktreeMu.Unlock()
		defer func() {
			if !started {
				undoCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
				defer cancel()
				_ = worktree.Undo(undoCtx, m.git)
				for _, w := range withTrees {
					_ = w.Undo(undoCtx, m.git)
				}
			}
		}()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.open(); err != nil {
		return ManagedSession{}, err
	}
	consent := m.yoloConsent == nil || m.yoloConsent() != nil
	if in.Yolo && consent {
		return ManagedSession{}, ErrYoloRefused
	}
	if in.Tool != "" && m.hostAgents != nil && m.hostAgents() != nil {
		return ManagedSession{}, ErrVMOnly
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return ManagedSession{}, err
	}
	// lock is taken again after the worktree is made; a nil one closes harmlessly.
	defer func() { _ = lock.Close() }()
	r, err := m.loadRegistry()
	if err != nil {
		return ManagedSession{}, err
	}
	key := receiptKey("create", requestID)
	if op, ok := r.Operations[key]; ok {
		sameRequest := op.SessionID == sessionID && op.Create != nil && receiptOf(*op.Create) == receiptOf(in)
		if !sameRequest {
			return ManagedSession{}, ErrOperationConflict
		}
		// A save may prune an old ended session; its replay still answers it.
		s := r.Sessions[sessionID]
		err := m.reconcileLocked(ctx, &r)
		if now, ok := r.Sessions[sessionID]; ok {
			s = now
		}
		return s, err
	}
	if _, ok := r.Sessions[sessionID]; ok {
		return ManagedSession{}, ErrOperationConflict
	}
	if m.full(r, sessionID) {
		return ManagedSession{}, ErrSessionCapacity
	}
	// Read here so that a refusal comes before anything is made; the program's wrapper reads them again.
	if handedErr != nil {
		return ManagedSession{}, handedErr
	}
	if err := checkGivenVars(m.projectVars, handed, in.Vars, in.VarNames); err != nil {
		return ManagedSession{}, err
	}
	// Resolve the agent and folder before any intent is saved: a refused launch
	// (ErrLaunchUnavailable, reported as launch_failed) leaves no registry entry,
	// no receipt and no tmux session. A plain create keeps today's arguments.
	reportStage(ctx, terminalproto.StageResolving)
	dir, argv := m.home, []string(nil)
	var withRepos, withPaths []string
	if in.Tool != "" {
		if dir, err = ResolveDir(m.home, in.Dir); err != nil {
			return ManagedSession{}, err
		}
		managed := ""
		path, found, managedErr := agentsoftware.ManagedBinary(m.home, in.Tool)
		if managedErr != nil {
			return ManagedSession{}, launchUnavailable("managed installation is broken")
		}
		if found {
			managed = path
		}
		if withRepos, withPaths, err = m.resolveWith(in, withDirs, dir); err != nil {
			return ManagedSession{}, err
		}
		if argv, err = launchArgvWith(in, m.lookPath, managed, withPaths); err != nil {
			return ManagedSession{}, err
		}
		if len(argv) > 0 {
			if err = checkToolVersion(ctx, in, argv[0], m.toolVersion); err != nil {
				return ManagedSession{}, err
			}
		}
	} else if in.Dir != "" {
		if dir, err = ResolveDir(m.home, in.Dir); err != nil {
			return ManagedSession{}, err
		}
	} else if in.Desk.Dir != "" {
		// A desk pane's own folder, which the controller sends only when this
		// machine reported that pane's shell in it: no home rule.
		if dir, err = ResolveDeskDir(in.Desk.Dir); err != nil {
			return ManagedSession{}, err
		}
	}
	if !responsive(ctx, m.tmux, m.layout) {
		return ManagedSession{}, ErrNotRunning
	}
	// A server object without our durable intent must never be adopted.
	names, err := m.sessionNames(ctx)
	if err != nil {
		return ManagedSession{}, err
	}
	if names[m.name(sessionID)] {
		return ManagedSession{}, ErrOperationConflict
	}
	if err := m.defaults(ctx); err != nil {
		return ManagedSession{}, err
	}
	if in.Worktree != "" {
		reportStage(ctx, terminalproto.StageWorktree)
		// git can take a minute. Neither m.mu nor the registry lock is held
		// across it, or every listing, attach and lease renewal on this
		// machine would wait behind one slow repository.
		_ = lock.Close()
		m.mu.Unlock()
		worktree, err = PrepareWorktreeFrom(ctx, m.home, dir, in.Project, in.Worktree, in.Base, plan, m.git)
		// The extra folders' worktrees are made the same way, one after the
		// other; any failure undoes every one this call made (see the defer).
		for i, d := range withDirs {
			if err != nil || !d.Worktree {
				continue
			}
			var w Worktree
			w, err = PrepareWorktreeFrom(ctx, m.home, withRepos[i], in.Project, in.Worktree, d.Base, withPlans[i], m.git)
			withTrees = append(withTrees, w)
			if err == nil && w.Path != withPaths[i] {
				err = launchUnavailable("extra worktree is not where it was planned")
			}
		}
		m.mu.Lock()
		if err != nil {
			return ManagedSession{}, err
		}
		dir = worktree.Path
		// The registry is read afresh: other calls ran meanwhile, and the
		// checks made before git are made again on what they left.
		if lock, err = m.registryLock(ctx); err != nil {
			return ManagedSession{}, err
		}
		if r, err = m.loadRegistry(); err != nil {
			return ManagedSession{}, err
		}
		if err := m.open(); err != nil {
			return ManagedSession{}, err
		}
		_, replayed := r.Operations[key]
		if _, taken := r.Sessions[sessionID]; replayed || taken {
			return ManagedSession{}, ErrOperationConflict
		}
		if m.full(r, sessionID) {
			return ManagedSession{}, ErrSessionCapacity
		}
	}
	at := time.Now().UnixMilli()
	s := ManagedSession{ID: sessionID, Title: in.Title, Tool: in.Tool, State: terminalproto.Creating, CreatedAt: at, UpdatedAt: at, CreateRequestID: requestID}
	if in.Worktree != "" {
		s.WorktreePath, s.WorktreeRepo = worktree.Path, filepath.Base(filepath.Dir(worktree.Path))
		if worktree.Created && worktree.Base.Valid() {
			// Only this call's own worktree has a base it resolved; an adopted
			// one was started from a base another call chose, and a create
			// without base-fresh-v1 resolved none at all.
			base := worktree.Base
			s.Base = &base
		}
	}
	r.Sessions[sessionID] = s
	kept := receiptOf(in)
	r.Operations[key] = operationReceipt{RequestID: requestID, SessionID: sessionID, Kind: "create", Create: &kept}
	if err := m.saveRegistry(r); err != nil {
		return s, err
	}
	if err := m.open(); err != nil {
		return s, err
	}
	reportStage(ctx, terminalproto.StageStarting)
	args := []string{"new-session", "-d", "-s", m.name(sessionID), "-x", integer(in.Cols), "-y", integer(in.Rows), "-c", tmuxLiteral(dir), "-e", "HOME=" + m.home}
	if in.Tool == "" {
		// The tmux server starts with a limited environment. Give shells the
		// fenced guest's fixed proxy settings, never its handed sign-ins.
		for _, entry := range guestFenceEnv() {
			args = append(args, "-e", entry)
		}
	}
	if in.Tool == "" && in.Desk.Pane != "" {
		// A desk pane's plain shell keeps a history of its own through the
		// desk wrapper; without one it starts exactly as any plain shell.
		var env []string
		argv, env = m.deskShellStart(sessionID, in.Desk.Pane)
		for _, entry := range env {
			args = append(args, "-e", entry)
		}
	}
	if (in.Vars != "" || len(handed) > 0) && len(argv) == 0 {
		argv = m.plainShellArgv()
	}
	if argv, err = wrappedArgv(argv, in.Tool == "", len(handed) > 0, in.Vars, in.VarNames, m.projectVars); err != nil {
		return s, err
	}
	args = append(args, argv...)
	for i := range args {
		args[i] = tmuxArgument(args[i])
	}
	if _, err := m.command(ctx, 0, args...); err != nil {
		// Keep the worktree unless tmux proves the agent was not started.
		if names, nerr := m.sessionNames(context.WithoutCancel(ctx)); nerr != nil || names[m.name(sessionID)] {
			started = true
		}
		return s, err
	}
	started = true
	reportStage(ctx, terminalproto.StageConfirming)
	if err := m.reconcileLocked(ctx, &r); err != nil {
		return s, err
	}
	return r.Sessions[sessionID], nil
}

func (m *Manager) End(ctx context.Context, requestID, sessionID string) (ManagedSession, error) {
	if !terminalproto.ValidID(requestID) || !terminalproto.ValidID(sessionID) {
		return ManagedSession{}, terminalproto.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ManagedSession{}, ErrManagerClosed
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return ManagedSession{}, err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return ManagedSession{}, err
	}
	s, ok := r.Sessions[sessionID]
	if !ok {
		return s, ErrSessionMissing
	}
	key := receiptKey("end", requestID)
	if op, ok := r.Operations[key]; ok {
		if op.SessionID != sessionID {
			return s, ErrOperationConflict
		}
		if op.Complete {
			return s, nil
		}
	}
	if s.State.ReservesQuota() {
		s.State = terminalproto.EndRequested
		s.UpdatedAt = updatedAt(s)
		r.Sessions[sessionID] = s
	}
	r.Operations[key] = operationReceipt{RequestID: requestID, SessionID: sessionID, Kind: "end", Complete: !s.State.ReservesQuota()}
	if err := m.saveRegistry(r); err != nil {
		return s, err
	}
	if a := m.attachments[sessionID]; a != nil {
		_ = a.Close()
	}
	if !s.State.ReservesQuota() {
		return s, nil
	}
	if !responsive(ctx, m.tmux, m.layout) {
		return s, ErrNotRunning
	}
	names, err := m.sessionNames(ctx)
	if err != nil {
		return s, err
	}
	if names[m.name(sessionID)] {
		// The folder the shell was last in is read before it goes.
		_ = m.noteLiveDirsLocked(ctx, &r)
		if _, err := m.command(ctx, 0, "kill-session", "-t", "="+m.name(sessionID)); err != nil {
			return s, err
		}
	}
	if err := m.reconcileLocked(ctx, &r); err != nil {
		return s, err
	}
	return r.Sessions[sessionID], nil
}

// Forget removes a session that no longer reserves quota, with every operation
// receipt that names it, so its id can be created again. A session that still
// reserves quota is refused with ErrOperationConflict; an unknown id is
// ErrSessionMissing. A tmux object an ended session left behind (an exited pane
// not yet reaped) is killed first; only a failed kill is refused, with
// ErrOperationConflict. An upload still streaming to the session keeps its
// quota reservation until that transfer ends, and no longer.
func (m *Manager) Forget(ctx context.Context, sessionID string) error {
	if !terminalproto.ValidID(sessionID) {
		return terminalproto.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrManagerClosed
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return err
	}
	s, ok := r.Sessions[sessionID]
	if !ok {
		return ErrSessionMissing
	}
	if s.State.ReservesQuota() {
		return ErrOperationConflict
	}
	// An exited pane can linger briefly before reconcile kills it. Kill it now:
	// once the record is gone nothing would, and a later create under the same
	// id would be refused by its name.
	if responsive(ctx, m.tmux, m.layout) {
		names, err := m.sessionNames(ctx)
		if err != nil {
			return err
		}
		if names[m.name(sessionID)] {
			if _, err := m.command(ctx, 0, "kill-session", "-t", "="+m.name(sessionID)); err != nil {
				return ErrOperationConflict
			}
		}
	}
	delete(r.Sessions, sessionID)
	for key, op := range r.Operations {
		if op.SessionID == sessionID {
			delete(r.Operations, key)
		}
	}
	if err := m.saveRegistry(r); err != nil {
		return err
	}
	if a := m.attachments[sessionID]; a != nil {
		_ = a.Close()
		delete(m.attachments, sessionID)
	}
	delete(m.deadSeen, sessionID)
	delete(m.prompts, sessionID)
	_ = m.removeUploads(sessionID)
	return nil
}

func (m *Manager) Rename(ctx context.Context, sessionID, title string) error {
	if !terminalproto.ValidTitle(title) {
		return terminalproto.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.allowed(); err != nil {
		return err
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return err
	}
	s, ok := r.Sessions[sessionID]
	if !ok {
		return ErrSessionMissing
	}
	s.Title = title
	s.UpdatedAt = updatedAt(s)
	r.Sessions[sessionID] = s
	return m.saveRegistry(r)
}

func (m *Manager) List(ctx context.Context) ([]ManagedSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, ErrManagerClosed
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return nil, err
	}
	out := make([]ManagedSession, 0, len(r.Sessions))
	// A locked machine reports whether its sessions run, not where they work.
	locked := m.isLocked()
	for id, s := range r.Sessions {
		if !locked {
			s.LiveDir = m.liveDir[id]
		}
		if s.State == terminalproto.Running {
			s.Question = m.prompts[id].question
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt < out[j].CreatedAt || out[i].CreatedAt == out[j].CreatedAt && out[i].ID < out[j].ID
	})
	return out, nil
}

func (m *Manager) Reconcile(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrManagerClosed
	}
	lock, err := m.registryLock(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	r, err := m.loadRegistry()
	if err != nil {
		return err
	}
	return m.reconcileLocked(ctx, &r)
}

// cleanupClosedSessions drops the derived state of sessions that no longer
// reserve quota: attachments are closed and the private upload folder is
// removed. The caller holds m.mu.
func (m *Manager) cleanupClosedSessions(r *hostRegistry) {
	for id, s := range r.Sessions {
		if s.State.ReservesQuota() {
			continue
		}
		if a := m.attachments[id]; a != nil {
			_ = a.Close()
			delete(m.attachments, id)
		}
		_ = m.removeUploads(id)
		delete(m.prompts, id)
		delete(m.answered, id)
		delete(m.rounds, id)
	}
}

func (m *Manager) reconcileLocked(ctx context.Context, r *hostRegistry) error {
	names, err := m.sessionNames(ctx)
	if err != nil {
		// A stopped server forgets the option; a later server start must
		// apply the current switch again.
		m.clipboardSet = false
		return err
	}
	// A clipboard option that cannot be set must not end the manager; a later
	// reconcile tries again.
	_ = m.applyClipboard(ctx)
	// The live folders are read before the states move, so a session whose
	// shell is still there is read once more. A failed read never fails the
	// sweep.
	dirsChanged := m.noteLiveDirsLocked(ctx, r)
	changed, questionsChanged := false, false
	var listing map[string][]paneWindow
	for id, s := range r.Sessions {
		if !s.State.ReservesQuota() {
			continue
		}
		previous := s
		if !names[m.name(id)] {
			if s.State == terminalproto.EndRequested {
				s.State = terminalproto.Ended
			} else {
				s.State = terminalproto.Lost
			}
		} else if s.State == terminalproto.EndRequested {
			if _, err := m.command(ctx, 0, "kill-session", "-t", "="+m.name(id)); err != nil {
				return err
			}
			s.State = terminalproto.Ended
		} else {
			if listing == nil {
				if listing, err = m.allPanes(ctx); err != nil {
					return err
				}
			}
			rows := listing[m.name(id)]
			panes := make([]paneState, len(rows))
			belled := false
			for i, p := range rows {
				panes[i] = p.paneState
				belled = belled || p.bell
			}
			alive := false
			for _, p := range panes {
				if !p.dead {
					s.PaneID = p.id
					alive = true
					break
				}
			}
			if alive {
				s.State = terminalproto.Running
				actAt, bellAt, attErr := int64(0), int64(0), error(nil)
				if belled {
					// Reading a bell also clears it, which takes tmux commands of
					// its own; that path stays per session and runs only when a
					// bell is set.
					actAt, bellAt, attErr = m.readAttention(ctx, id)
				} else {
					for _, p := range rows {
						actAt = max(actAt, p.activity*1000)
					}
				}
				if attErr == nil {
					if actAt > s.ActivityAt {
						s.ActivityAt = actAt
					}
					if bellAt > s.BellAt {
						s.BellAt = bellAt
					}
				}
				// An agent that stops to ask does not always ring the bell. A
				// question newly on its screen counts as one; a bell that
				// already rang says as much. The screen is read either way,
				// for the question it shows.
				asked, news := m.askedOnScreen(ctx, id, s, rows)
				questionsChanged = questionsChanged || news
				if !belled && asked {
					if at := time.Now().UnixMilli(); at > s.BellAt {
						s.BellAt = at
					}
				}
			} else {
				s.State = terminalproto.Exited
				if len(panes) == 1 {
					s.ExitCode = panes[0].exit
				}
			}
		}
		stateChanged := s.State != previous.State || s.PaneID != previous.PaneID
		attentionChanged := s.ActivityAt != previous.ActivityAt || s.BellAt != previous.BellAt
		if stateChanged || attentionChanged {
			if stateChanged {
				s.UpdatedAt = updatedAt(s)
			}
			r.Sessions[id] = s
			changed = true
			if stateChanged {
				for key, op := range r.Operations {
					keep := op.Kind == "create" || !s.State.ReservesQuota()
					if op.SessionID == id && keep {
						op.Complete = true
						r.Operations[key] = op
					}
				}
			}
		}
	}
	if changed {
		if err := m.saveRegistry(*r); err != nil {
			return err
		}
	} else if dirsChanged || questionsChanged {
		m.signalLocked()
	}
	m.cleanupClosedSessions(r)
	// Persist the exit observation before removing dead panes. A later pass can
	// finish cleanup after a crash; never kill a live, unregistered session.
	for id, s := range r.Sessions {
		if s.State == terminalproto.Exited && names[m.name(id)] {
			panes, err := m.panes(ctx, id)
			if err != nil {
				return err
			}
			dead := len(panes) > 0
			for _, p := range panes {
				if !p.dead {
					dead = false
				}
			}
			if dead {
				// tmux can expose pane_dead before reaping the child's status.
				// Retain that pane briefly and allow a later Exited observation to
				// fill its initially unknown exit code, rather than destroying it.
				if len(panes) == 1 && s.ExitCode == nil {
					if panes[0].exit != nil {
						s.ExitCode = panes[0].exit
						s.UpdatedAt = updatedAt(s)
						r.Sessions[id] = s
						if err := m.saveRegistry(*r); err != nil {
							return err
						}
					} else {
						first, ok := m.deadSeen[id]
						if !ok {
							m.deadSeen[id] = time.Now()
							continue
						}
						if time.Since(first) < time.Second {
							continue
						}
					}
				}
				if _, err := m.command(ctx, 0, "kill-session", "-t", "="+m.name(id)); err != nil {
					return err
				}
				delete(m.deadSeen, id)
			}
		}
	}
	return nil
}

// Run observes exits and local disable. It never creates a replacement shell.
// The caller owns this loop and must wait for it before releasing its resources.
func (m *Manager) Run(ctx context.Context) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	lastSweep := time.Now()
	for {
		if ctx.Err() != nil {
			return m.Close()
		}
		m.mu.Lock()
		disabled := m.consent() != nil || m.locked != nil && m.locked()
		if disabled {
			for _, a := range m.attachments {
				_ = a.Close()
			}
		}
		m.mu.Unlock()
		timeout := m.probeTimeout
		if timeout == 0 {
			timeout = 5 * time.Second
		}
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		err := m.Reconcile(probeCtx)
		// A look that ran out of time says tmux was slow, not that it is gone (a busy machine, a flooded pane):
		// closing the manager here would leave every terminal unavailable until the agent reconnects.
		slow := probeCtx.Err() != nil
		cancel()
		unexpected := err != nil && !errors.Is(err, ErrNotRunning) && !slow
		if unexpected && ctx.Err() == nil {
			_ = m.Close()
			return err
		}
		if time.Since(lastSweep) >= uploadSweepInterval {
			if sessions, err := m.List(ctx); err == nil {
				active := make(map[string]bool, len(sessions))
				for _, s := range sessions {
					if s.State.ReservesQuota() {
						active[s.ID] = true
					}
				}
				_ = m.sweepUploads(active, time.Now())
			}
			lastSweep = time.Now()
		}
		select {
		case <-ctx.Done():
			return m.Close()
		case <-ticker.C:
		}
	}
}

// Close ends disposable clients only. Shells belong to the independent server.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	m.stopDeskForgets()
	close(m.changed)
	for _, a := range m.attachments {
		_ = a.Close()
	}
	return nil
}

// ListModels runs the connector-owned listing for one tool with this
// manager's home and PATH. The connector checks terminal and models consent
// before calling it; this method only runs the local command.
func (m *Manager) ListModels(ctx context.Context, tool string) terminalproto.ModelsResult {
	return ListModels(ctx, tool, m.lookPath, m.home)
}

// WorktreeStatus reports a run's worktree (see the package function) after
// the same local consent check as every other operation. A locked machine
// refuses it: the answer names the branch and the changed files.
func (m *Manager) WorktreeStatus(ctx context.Context, in terminalproto.WorktreeStatus) (terminalproto.WorktreeState, error) {
	m.mu.Lock()
	err := m.open()
	m.mu.Unlock()
	if err != nil {
		return terminalproto.WorktreeState{}, err
	}
	return WorktreeStatus(ctx, m.home, in.Project, in.Repo, in.Run, m.git)
}

// WorktreeRemove removes a run's worktree (see the package function). It holds
// worktreeMu like a worktree Create, so a create adopting the same worktree
// never runs at the same time as its removal. m.mu is not held across git.
func (m *Manager) WorktreeRemove(ctx context.Context, in terminalproto.WorktreeRemove) (WorktreeRemoved, error) {
	m.worktreeMu.Lock()
	defer m.worktreeMu.Unlock()
	m.mu.Lock()
	err := m.open()
	m.mu.Unlock()
	if err != nil {
		return WorktreeRemoved{}, err
	}
	return RemoveWorktree(ctx, m.home, in.Project, in.Repo, in.Run, WorktreeCounts{Changed: in.Changed, Unpushed: in.Unpushed, Discard: in.Discard, Fingerprint: in.Fingerprint}, m.git)
}
