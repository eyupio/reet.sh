//go:build linux || darwin

package terminalagent

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// chatRecord is one structured chat the connector should try to reopen after
// its own process restarts (an upgrade, a crash or a reboot). It is written
// beside the terminal state, private to the agent's OS user. The agent's
// own store holds the conversation; this only remembers which conversation belongs
// to which reet session and how it was started.
type chatRecord struct {
	WorktreePath string `json:"worktreePath,omitempty"`
	WorktreeRepo string `json:"worktreeRepo,omitempty"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Tool         string `json:"tool"`
	Dir          string `json:"dir"`
	Model        string `json:"model"`
	Effort       string `json:"effort,omitempty"`
	// Provider is a Cline chat's source, applied before the model when the chat is reopened.
	Provider string `json:"provider,omitempty"`
	// Mode is the agent mode the person last switched the chat to; "" is the
	// mode the agent starts in.
	Mode      string `json:"mode,omitempty"`
	Yolo      bool   `json:"yolo,omitempty"`
	Trust     bool   `json:"trust,omitempty"`
	ACPSID    string `json:"acpSessionId"`
	UpdatedAt int64  `json:"updatedAt"`
	Attempts  int    `json:"attempts,omitempty"`
	// Vars and VarNames are the project whose variables the chat gets and which (terminalproto.Create), as the controller
	// last named them. The values are not here: a restart reads them again.
	Vars     string `json:"vars,omitempty"`
	VarNames string `json:"varNames,omitempty"`
	// Swapping is the mode a swap is moving the session to (terminalproto's
	// SessionModeTerminal or SessionModeChat), set before the swap stops either
	// side and cleared once it has settled, so a connector that stopped in
	// between can tell (settleSwap). "" for a chat no swap is moving.
	Swapping string `json:"swapping,omitempty"`
}

type chatRegistryFile struct {
	Version int          `json:"version"`
	Chats   []chatRecord `json:"chats"`
	// VarsChats are the chats with a project's variables, and are in no other list. A reet from before variables does not
	// read them, so it finds those chats lost: it would start them without their variables and say nothing.
	VarsChats []chatRecord `json:"varsChats,omitempty"`
}

// maxChatResumeAge bounds how stale a record may be before it is dropped. A
// chat left running by a machine that has been off for longer than this is
// history, not work to reopen.
const maxChatResumeAge = 7 * 24 * time.Hour

// maxChatResumeAttempts bounds repeated failed reopens so a broken agent
// store is not retried on every connector start forever.
const maxChatResumeAttempts = 3

// chatRegistry is the connector-side list of structured chats to reopen after
// a process restart. Writes are atomic; a corrupt file is ignored rather than
// failing the agent, and is replaced by the next successful write.
type chatRegistry struct {
	mu    sync.Mutex
	path  string
	chats map[string]chatRecord
}

func newChatRegistry(path string) *chatRegistry {
	r := &chatRegistry{path: path, chats: map[string]chatRecord{}}
	r.load()
	return r
}

func (r *chatRegistry) load() {
	data, err := os.ReadFile(r.path)
	if err != nil {
		return
	}
	var file chatRegistryFile
	if json.Unmarshal(data, &file) != nil || file.Version != 1 {
		return
	}
	for _, rec := range file.Chats {
		if r.valid(rec) {
			r.chats[rec.ID] = rec
		}
	}
	for _, rec := range file.VarsChats {
		if r.valid(rec) && rec.Vars != "" {
			r.chats[rec.ID] = rec
		}
	}
}

func (r *chatRegistry) valid(rec chatRecord) bool {
	if (rec.WorktreePath == "") != (rec.WorktreeRepo == "") || rec.WorktreePath != "" && (rec.Dir != rec.WorktreePath || !terminalproto.ValidDir(rec.WorktreePath) || !terminalproto.ValidSlug(rec.WorktreeRepo)) {
		return false
	}
	return terminalproto.ValidID(rec.ID) &&
		terminalproto.ValidStartVars(rec.Vars, rec.VarNames) &&
		terminalproto.ValidTitle(rec.Title) &&
		(rec.Model == "" || terminalproto.ValidModel(rec.Model)) &&
		(rec.Effort == "" || terminalproto.ValidModel(rec.Effort)) &&
		(rec.Provider == "" || terminalproto.ToolTakesProvider(rec.Tool) && terminalproto.ValidProvider(rec.Provider)) &&
		(rec.Mode == "" || terminalproto.ValidAgentMode(rec.Mode)) &&
		terminalproto.ReviewedChatTool(rec.Tool) &&
		acpagent.Describe(rec.Tool, true, "").History &&
		terminalproto.ValidDir(rec.Dir) &&
		terminalproto.ValidACPSessionIDFor(rec.Tool, rec.ACPSID)
}

// snapshot returns the records worth reopening, oldest first, and drops entries
// that are too old. The caller must not mutate the returned values.
func (r *chatRegistry) snapshot() []chatRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	out := make([]chatRecord, 0, len(r.chats))
	changed := false
	for id, rec := range r.chats {
		stale := rec.UpdatedAt <= 0 || now.Sub(time.UnixMilli(rec.UpdatedAt)) > maxChatResumeAge
		if stale || rec.Attempts >= maxChatResumeAttempts {
			delete(r.chats, id)
			changed = true
			continue
		}
		out = append(out, rec)
	}
	if changed {
		r.saveLocked()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt < out[j].UpdatedAt })
	return out
}

func (r *chatRegistry) remember(rec chatRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// A manual continuation replaces the failed row's restart record. Keeping
	// both would load the same conversation twice on the next connector start.
	for id, previous := range r.chats {
		sameChat := previous.Tool == rec.Tool && previous.ACPSID == rec.ACPSID
		if id != rec.ID && sameChat {
			delete(r.chats, id)
		}
	}
	rec.UpdatedAt = time.Now().UnixMilli()
	rec.Attempts = 0
	r.chats[rec.ID] = rec
	r.saveLocked()
}

// touch refreshes an existing record, for example after the owner switched
// approval mode. It does nothing for a session that is not recorded.
func (r *chatRegistry) touch(id string, yolo bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return
	}
	rec.Yolo = yolo
	rec.UpdatedAt = time.Now().UnixMilli()
	r.chats[id] = rec
	r.saveLocked()
}

// setModel updates an existing restart record from the process's read-back.
// It never recreates a record concurrently removed by End or a mode handoff.
func (r *chatRegistry) setModel(id, model string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return
	}
	rec.Model = model
	rec.UpdatedAt = time.Now().UnixMilli()
	r.chats[id] = rec
	r.saveLocked()
}

// setMode keeps the agent mode the process confirmed, so a restart can put the
// chat back in it. It never recreates a record removed by End or mode handoff.
func (r *chatRegistry) setMode(id, mode string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return
	}
	rec.Mode = mode
	rec.UpdatedAt = time.Now().UnixMilli()
	r.chats[id] = rec
	r.saveLocked()
}

// setControls never recreates a record removed by End or mode handoff, and
// never stores a value the record would be dropped for on the next load.
func (r *chatRegistry) setControls(id string, state terminalproto.ACPControls) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return false
	}
	before := rec
	rec.Model = state.Model
	rec.Effort = ""
	for _, o := range state.Options {
		if o.Category == "thought_level" {
			rec.Effort = o.Current
		}
	}
	if p := providerOf(state.Options); p != "" {
		rec.Provider = p
	}
	if !r.valid(rec) {
		return false
	}
	// Agents repeat option updates at every turn; an unchanged record is not rewritten.
	if rec == before {
		return true
	}
	rec.UpdatedAt = time.Now().UnixMilli()
	r.chats[id] = rec
	r.saveLocked()
	return true
}

// followAgentControls keeps the restart record on a model, effort or source the
// agent changed itself. A set reet sent holds cs.changing (under s.mu) until it
// has written the record, so an update in that window is left to it; checking
// again under s.mu before the write keeps a set that began meanwhile from being
// overwritten by this older read.
func (s *chatSupervisor) followAgentControls(cs *chatSession) {
	s.mu.Lock()
	process, busy := cs.process, cs.changing || cs.quiet
	s.mu.Unlock()
	controls, ok := process.(liveChatControls)
	if !ok || busy || s.registry == nil {
		return
	}
	state := controls.Controls()
	s.mu.Lock()
	defer s.mu.Unlock()
	if cs.changing || cs.quiet || !s.registry.setControls(cs.id, state) {
		return
	}
	cs.model = state.Model
	cs.effort = ""
	for _, o := range state.Options {
		if o.Category == "thought_level" {
			cs.effort = o.Current
		}
	}
	if p := providerOf(state.Options); p != "" {
		cs.provider = p
	}
}

// providerOf is the source a chat's options report, "" when they list none.
func providerOf(options []terminalproto.ACPSetting) string {
	for _, o := range options {
		if o.Category == "provider" {
			return o.Current
		}
	}
	return ""
}

// seen refreshes when a recorded chat last did something, so an active chat is
// not dropped by the age bound while it is still in use.
func (r *chatRegistry) seen(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return
	}
	rec.UpdatedAt = time.Now().UnixMilli()
	r.chats[id] = rec
	r.saveLocked()
}

// failed records one failed reopen. The record is dropped after the bounded
// number of attempts.
func (r *chatRegistry) failed(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok {
		return
	}
	rec.Attempts++
	if rec.Attempts >= maxChatResumeAttempts {
		delete(r.chats, id)
	} else {
		r.chats[id] = rec
	}
	r.saveLocked()
}

func (r *chatRegistry) remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.chats[id]; !ok {
		return
	}
	delete(r.chats, id)
	r.saveLocked()
}

// removeUnmarked removes a record no swap has marked; a marked one is left
// for its swap to settle.
func (r *chatRegistry) removeUnmarked(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.chats[id]; !ok || rec.Swapping != "" {
		return
	}
	delete(r.chats, id)
	r.saveLocked()
}

// markSwap writes rec marked as moving to the chat, for a chat a swap is about
// to start; unlike remember it leaves other records of the conversation alone.
// It reports a record that did not reach the disk.
func (r *chatRegistry) markSwap(rec chatRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec.UpdatedAt = time.Now().UnixMilli()
	rec.Swapping = terminalproto.SessionModeChat
	r.chats[rec.ID] = rec
	return r.saveLocked()
}

// setSwapping marks an existing record as moving to mode to, or clears the
// mark with "". The record takes vars and names, which the chat gets if it is
// reopened: with a mark those the swap named, without one the chat's own. A mark refreshes the record's age, so a chat idle for days is
// not dropped as stale before its swap settles. It never creates a record,
// and reports a change that did not reach the disk.
func (r *chatRegistry) setSwapping(id, to, vars, names string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.chats[id]
	if !ok || rec.Swapping == to {
		return nil
	}
	rec.Swapping = to
	rec.Vars, rec.VarNames = vars, names
	if to != "" {
		rec.UpdatedAt = time.Now().UnixMilli()
	}
	r.chats[id] = rec
	return r.saveLocked()
}

func (r *chatRegistry) saveLocked() error {
	file := chatRegistryFile{Version: 1, Chats: make([]chatRecord, 0, len(r.chats))}
	for _, id := range slices.Sorted(maps.Keys(r.chats)) {
		if rec := r.chats[id]; rec.Vars != "" {
			file.VarsChats = append(file.VarsChats, rec)
		} else {
			file.Chats = append(file.Chats, rec)
		}
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	dir := filepath.Dir(r.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// remember records a live chat so the next connector process can reopen it.
func (s *chatSupervisor) remember(cs *chatSession) {
	if s.registry == nil {
		return
	}
	s.mu.Lock()
	rec := chatRecord{
		ID: cs.id, Title: cs.title, Tool: cs.tool, Dir: cs.dir, Model: cs.model, Effort: cs.effort, Provider: cs.provider,
		Yolo: cs.yolo, Trust: cs.trust, ACPSID: cs.acpID,
		WorktreePath: cs.worktreePath, WorktreeRepo: cs.worktreeRepo, Vars: cs.vars, VarNames: cs.varNames,
	}
	s.mu.Unlock()
	valid := rec.ACPSID != "" && acpagent.Describe(rec.Tool, true, "").History &&
		terminalproto.ValidACPSessionIDFor(rec.Tool, rec.ACPSID) && terminalproto.ValidDir(rec.Dir)
	if !valid {
		return
	}
	s.registry.remember(rec)
}

// touchRecord updates the approval mode stored for a chat that is already
// recorded, so a restart does not restore a different mode than the person
// last chose. It never creates a record.
func (s *chatSupervisor) touchRecord(id string, yolo bool) {
	if s.registry != nil {
		s.registry.touch(id, yolo)
	}
}

// forgetRecord removes a chat the person ended. A chat a swap is handing to
// the agent's TUI keeps its marked record until the TUI runs (dropSwapRecord).
func (s *chatSupervisor) forgetRecord(id string) {
	if s.registry != nil {
		s.registry.removeUnmarked(id)
	}
}

// dropSwapRecord removes the record of a chat a swap left the session without,
// marked or not.
func (s *chatSupervisor) dropSwapRecord(id string) {
	if s.registry != nil {
		s.registry.remove(id)
	}
}

// chatBinary resolves the executable a chat runs, preferring reet's managed
// installation over PATH as a terminal launch does.
func (s *chatSupervisor) chatBinary(tool string) (acpagent.Spec, string, error) {
	spec, ok := acpagent.Lookup(tool)
	if !ok {
		return acpagent.Spec{}, "", acpagent.ErrUnsupported
	}
	binary, err := s.lookPath(spec.Command)
	managed, found, managedErr := agentsoftware.ManagedBinary(s.opts.Home, tool)
	if managedErr != nil {
		return acpagent.Spec{}, "", &acpagent.VersionError{Agent: spec.DisplayName, Required: spec.MinVersion, Reason: "reet's managed installation is broken"}
	}
	if found {
		binary, err = managed, nil
	}
	if err != nil {
		return acpagent.Spec{}, "", &acpagent.VersionError{Agent: spec.DisplayName, Required: spec.MinVersion, Reason: "the agent is not installed"}
	}
	return spec, binary, nil
}

// resumePersisted reopens the chats this connector was running when its
// previous process stopped. The agent keeps the conversation; reet only needs
// to start its ACP process again with session/load and the same reet session
// id, so a controller reconnect adopts the row instead of marking it lost.
// Every chat an interrupted swap left marked is settled first, each on its own
// goroutine, so none waits behind another chat's start or holds one up. The
// rest, which queueChats queued, are started one after another.
func (s *chatSupervisor) resumePersisted(queued []queuedChat) {
	for _, rec := range s.registry.snapshot() {
		if rec.Swapping == "" {
			continue
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
		s.wg.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.wg.Done()
			s.settleSwap(rec)
		}()
	}
	for _, q := range queued {
		if s.ctx.Err() != nil {
			return
		}
		s.startQueued(q)
	}
}

// queuedChat is a recorded chat and the session it is reported as until, and
// after, its process is started.
type queuedChat struct {
	rec chatRecord
	cs  *chatSession
}

// queueChats puts every recorded chat in the machine's sessions before any
// connection can ask for them. Each start may take a minute and they run one
// after another, and the controller records a chat the machine leaves out as
// lost, although it is about to come back.
func (s *chatSupervisor) queueChats() []queuedChat {
	var queued []queuedChat
	for _, rec := range s.registry.snapshot() {
		if rec.Swapping != "" {
			continue
		}
		if cs := s.queueChat(rec); cs != nil {
			queued = append(queued, queuedChat{rec, cs})
		}
	}
	return queued
}

// queueChat reports rec as a running chat whose process is still to start. It
// is nil when the chat is not to be reopened: the machine is locked, which
// keeps the record for after an unlock, or the session or its conversation is
// already there.
func (s *chatSupervisor) queueChat(rec chatRecord) *chatSession {
	if s.isLocked() {
		return nil
	}
	// A chat a swap was opening keeps its mark until it runs, so it cannot be ended before that.
	cs := &chatSession{id: rec.ID, title: rec.Title, tool: rec.Tool, dir: rec.Dir, model: rec.Model, effort: rec.Effort, provider: rec.Provider, acpID: rec.ACPSID,
		state: terminalproto.Running, busy: true, queued: rec.Swapping == "", yolo: rec.Yolo, trust: rec.Trust, worktreePath: rec.WorktreePath, worktreeRepo: rec.WorktreeRepo, vars: rec.Vars, varNames: rec.VarNames}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if _, exists := s.sessions[rec.ID]; exists || s.conversationInUseLocked(rec.Tool, rec.ACPSID) {
		return nil
	}
	s.sessions[rec.ID] = cs
	// From here the chat is reported as itself, with its conversation.
	s.endSettleLocked(rec.ID)
	return cs
}

// swapSettleWait bounds how long a starting connector keeps trying when it
// cannot read the terminal registry about a swap its previous process left
// between the two halves; swapSettlePoll is the gap between asks. Variables
// so tests can shorten them.
var (
	swapSettleWait = 60 * time.Second
	swapSettlePoll = 500 * time.Millisecond
)

// tmuxNotInstalled reports whether no tmux is on PATH at all; a variable so
// tests can choose.
var tmuxNotInstalled = func() bool {
	_, err := exec.LookPath("tmux")
	return errors.Is(err, exec.ErrNotFound)
}

// hideSwaps keeps each session an interrupted swap left marked out of every
// report of its terminal entry until settleSwap has decided it, as a swap in
// flight is. It is reported running, with its conversation when the swap was
// leaving a chat, so the controller keeps showing the session as it was.
func (s *chatSupervisor) hideSwaps() {
	for _, rec := range s.registry.snapshot() {
		if rec.Swapping == "" {
			continue
		}
		s.mu.Lock()
		s.markSwapLocked(rec.ID, rec.Title)
		s.settling[rec.ID] = ""
		if rec.Swapping == terminalproto.SessionModeTerminal {
			s.settling[rec.ID] = rec.ACPSID
		}
		s.mu.Unlock()
	}
}

// endSettleLocked shows a settled session as it is again; the caller holds s.mu.
func (s *chatSupervisor) endSettleLocked(id string) {
	if _, ok := s.settling[id]; !ok {
		return
	}
	delete(s.settling, id)
	delete(s.swapping, id)
	s.swapEpoch++
}

// settleSwap decides a chat whose record a swap marked and never cleared: the
// connector stopped between the swap's two halves. A TUI that runs under the
// id keeps the session and the record goes. A TUI that is verifiably not
// there (no entry, or an ended one, which is forgotten so the id is reported
// once) leaves the chat, which is reopened.
//
// While tmux does not answer it keeps asking, for as long as the supervisor
// runs: no connection can reconcile then either, so the hide changes nothing
// the controller sees. While the terminal registry cannot be opened, listed or
// cleaned, which a connection may still get past, it asks for swapSettleWait
// and then leaves the record marked for the next start, at most
// maxChatResumeAttempts in all.
func (s *chatSupervisor) settleSwap(rec chatRecord) {
	defer func() {
		s.mu.Lock()
		s.endSettleLocked(rec.ID)
		s.mu.Unlock()
	}()
	var shells swapSettler
	closeShells := func() {}
	defer func() { closeShells() }()
	var deadline time.Time
	for {
		state := swapUnreadable
		if shells == nil {
			ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
			opened, closer, err := swapRecoveryShells(ctx, s.opts)
			cancel()
			switch {
			case err == nil:
				shells, closeShells = opened, closer
			case s.noTUIWithout(err):
				state = swapTUIGone
			}
		}
		if shells != nil {
			state = s.swapLeftTUI(shells, rec.ID)
		}
		switch state {
		case swapTUIRuns:
			s.registry.remove(rec.ID)
			s.mu.Lock()
			s.endSettleLocked(rec.ID)
			link := s.link
			s.mu.Unlock()
			if link != nil {
				// While hidden the session was reported as it was, which for a swap to the TUI is the chat;
				// the controller follows a running report with no agent session id (adoptLateTerminal). With
				// no connection, the next one's reconcile reports the TUI.
				_ = link.send(s.ctx, terminalproto.Message{Version: terminalproto.Version, RequestID: newID(), SessionID: rec.ID,
					Generation: link.generation, Body: &terminalproto.SessionChanged{State: terminalproto.Running}})
			}
			return
		case swapTUIGone:
			s.resumeChat(rec)
			return
		case swapTmuxSilent:
			deadline = time.Time{}
		case swapUnreadable:
			if deadline.IsZero() {
				deadline = time.Now().Add(swapSettleWait)
			} else if time.Now().After(deadline) {
				s.registry.failed(rec.ID)
				return
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(swapSettlePoll):
		}
	}
}

// What one ask of the terminal manager found about an interrupted swap's TUI.
const (
	swapUnreadable = iota // the terminal registry could not be opened, listed or cleaned
	swapTmuxSilent        // tmux did not answer, so the registry's states are unread
	swapTUIRuns
	swapTUIGone
)

// noTUIWithout reports whether a terminal manager that would not open proves
// that no TUI runs: no terminal is set up on this connector, or no tmux is
// installed and no tmux server's socket is there.
func (s *chatSupervisor) noTUIWithout(err error) bool {
	switch {
	case errors.Is(err, terminalhost.ErrTerminalDisabled), errors.Is(err, fs.ErrNotExist):
		return true
	case errors.Is(err, terminalhost.ErrTmuxUnavailable):
		// tmux -V can time out or fail mid-upgrade while a server still runs.
		return tmuxNotInstalled() && !terminalhost.SocketActive(s.opts.Layout)
	}
	return false
}

// swapLeftTUI asks the terminal manager once whether the agent's TUI runs
// under id.
func (s *chatSupervisor) swapLeftTUI(shells swapSettler, id string) int {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	// Any failed reconcile also fails every connection's own (conn_session.go handleReconcile).
	answered := shells.Reconcile(ctx) == nil
	sessions, err := shells.List(ctx)
	if err != nil {
		return swapUnreadable
	}
	for _, t := range sessions {
		switch {
		case t.ID != id:
		case !answered:
			// The registry's state is not what tmux shows until a reconcile has read it.
			return swapTmuxSilent
		case t.State.ReservesQuota():
			return swapTUIRuns
		case shells.Forget(ctx, id) != nil:
			return swapUnreadable
		}
	}
	// A swap writes its terminal entry before tmux starts it, so no entry means no TUI.
	return swapTUIGone
}

func (s *chatSupervisor) resumeChat(rec chatRecord) {
	if cs := s.queueChat(rec); cs != nil {
		s.startQueued(queuedChat{rec, cs})
	}
}

// startQueued starts a queued chat's process. What the chat needs is checked
// here and not when it was queued: consent, YOLO or the lock can change while
// it waits behind the others.
func (s *chatSupervisor) startQueued(q queuedChat) {
	rec, cs := q.rec, q.cs
	// A VM's chats are brought back as it starts, perhaps before it has been handed its project's variables. That wait
	// comes before the checks, and is not the start's. An error is told below.
	_ = terminalhost.AwaitHandedVars(s.ctx)
	// A locked machine starts nothing, and keeps the record for after an unlock.
	if s.isLocked() {
		s.ended(cs, -1)
		return
	}
	drop := func() {
		s.registry.remove(rec.ID)
		s.ended(cs, -1)
	}
	if s.opts.Consent != nil && s.opts.Consent() != nil {
		drop()
		return
	}
	dir, err := terminalhost.ResolveDir(s.opts.Home, rec.Dir)
	if err != nil {
		drop()
		return
	}
	spec, binary, err := s.chatBinary(rec.Tool)
	if err != nil {
		drop()
		return
	}
	yolo := rec.Yolo
	consent := s.opts.YoloConsent == nil || s.opts.YoloConsent() != nil
	if yolo && consent {
		yolo = false
	}

	startCtx, cancel := context.WithTimeout(s.ctx, 60*time.Second)
	defer cancel()
	s.mu.Lock()
	if s.closed || rec.Swapping == "" && !cs.queued {
		// Closing, or the person ended it while it waited.
		s.mu.Unlock()
		return
	}
	cs.queued, cs.dir, cs.yolo, cs.cancel = false, dir, yolo, cancel
	s.mu.Unlock()

	// session/load replays the whole conversation to OnEvent. The controller
	// already shows that conversation (its live ring, or its stored one), so
	// the replay is dropped here and only events after startup are forwarded.
	// A chat a swap from the TUI was opening has never been shown: its replay
	// is forwarded, as the swap's own start does, unless it may hold values
	// that cannot be hidden.
	fromTUI := rec.Swapping == terminalproto.SessionModeChat
	var restored atomic.Bool
	known := !s.mayTellOldValues(rec.ID, rec.Tool, rec.ACPSID)
	leaveOut := fromTUI && !known
	restored.Store(fromTUI && !leaveOut)
	if fromTUI {
		// The controller adopts the row as a chat when told before the replay
		// (internal/terminalbroker Peer.Receive); with no connection yet, the
		// one that attaches is told first (flush). A failed start is reported by
		// ended below.
		s.mu.Lock()
		cs.unannounced = true
		s.mu.Unlock()
		s.announceRunning(cs)
	}
	terminalhost.PrepareClaude(s.opts.Home, dir) // in a VM, Claude Code's sign-in, first run and trust of dir
	handedSpec, baseEnv := withHanded(spec, os.Environ(), terminalhost.HandedEnv(os.Environ()))
	why := "This chat could not be restored after reet restarted on the machine. You can try Continue with history again, or start a new chat."
	// The names are those the controller last gave. One that has been removed since is not here, so the chat does not
	// start: the controller, which knows what the project has now, names them again when it is reconnected.
	project, names := rec.Vars, rec.VarNames
	if terminalhost.InVM() {
		project, names = "", "" // The VM may have been started again since, and was handed what was listed then.
	}
	vars, err := s.chatVars(startCtx, spec, project, names)
	var process chatProcess
	if err == nil {
		err = s.willGive(cs, vars)
	}
	if err != nil {
		why = "This chat was not restored after reet restarted on the machine. " + err.Error()
		if gone := (terminalhost.NoVarValue{}); errors.As(err, &gone) {
			why += " If it was removed on purpose, reconnect the chat."
		}
	} else {
		handedSpec, baseEnv = withVars(handedSpec, baseEnv, vars)
		s.hideGiven(cs, vars)
		process, err = s.start(startCtx, acpagent.Options{
			NativeTerminal: rec.Tool == "opencode",
			Agent:          handedSpec, Binary: binary, Dir: dir, Home: s.opts.Home, Model: rec.Model, Effort: rec.Effort, Provider: rec.Provider, Trust: rec.Trust, Resume: rec.ACPSID,
			BaseEnv: baseEnv,
			OnEvent: func(event acpagent.Event) {
				if restored.Load() {
					s.publish(cs, event)
				}
			},
		})
	}
	if err == nil {
		if err = restoreAgentMode(startCtx, process, rec.Mode); err != nil {
			process.Close()
		}
	}
	if err != nil {
		s.mu.Lock()
		cs.busy = false
		cs.state = terminalproto.Exited
		cs.cancel = nil
		s.mu.Unlock()
		s.registry.failed(rec.ID)
		s.publish(cs, acpagent.Event{Kind: "notice", Bad: true, Text: why})
		s.ended(cs, -1)
		return
	}

	// A lock taken while the chat was restoring stops it; its record stays.
	if s.isLocked() {
		s.mu.Lock()
		delete(s.sessions, rec.ID)
		s.mu.Unlock()
		process.Close()
		if fromTUI {
			// The controller was told this chat runs.
			s.ended(cs, -1)
		}
		return
	}
	restored.Store(true)
	acpID := process.SessionID()
	s.mu.Lock()
	if s.closed {
		delete(s.sessions, rec.ID)
		s.mu.Unlock()
		process.Close()
		return
	}
	cs.process = process
	if acpID != "" {
		cs.acpID = acpID
	}
	acpID = cs.acpID
	cs.state = terminalproto.Running
	cs.busy = false
	cs.cancel = nil
	s.wg.Add(1)
	s.mu.Unlock()

	s.registry.remember(chatRecord{ID: rec.ID, Title: rec.Title, Tool: rec.Tool, Dir: rec.Dir,
		Model: rec.Model, Effort: rec.Effort, Provider: rec.Provider, Mode: rec.Mode, Yolo: yolo, Trust: rec.Trust, ACPSID: acpID, WorktreePath: rec.WorktreePath, WorktreeRepo: rec.WorktreeRepo, Vars: rec.Vars, VarNames: rec.VarNames})
	s.conversationOpened(cs, known)
	s.announceRunning(cs)
	notice := "This chat was restored after reet restarted on the machine. A reply that was still running then was stopped."
	if fromTUI {
		notice = "reet restarted on the machine while this session was moving from the agent’s TUI to Gaffer. It has opened here as a chat."
	}
	s.publish(cs, acpagent.Event{Kind: "notice", Text: notice})
	if leaveOut {
		s.publish(cs, acpagent.Event{Kind: "notice", Text: historyLeftOut})
	}
	s.publish(cs, acpagent.Event{Kind: "status", State: "idle"})
	go func() {
		defer s.wg.Done()
		<-process.Done()
		s.ended(cs, 0)
	}()
}

// restoreAgentMode puts a reopened chat back in the mode the person chose. The
// adapter loads a conversation in its start mode, and the controller still
// shows the chosen one, so a mode that cannot be restored fails the reopen.
func restoreAgentMode(ctx context.Context, process chatProcess, mode string) error {
	reader, ok := process.(interface{ Mode() string })
	if mode == "" || !ok || reader.Mode() == mode {
		return nil
	}
	setter, ok := process.(interface {
		SetMode(context.Context, string) error
	})
	if !ok {
		return acpagent.ErrUnsupported
	}
	return setter.SetMode(ctx, mode)
}
