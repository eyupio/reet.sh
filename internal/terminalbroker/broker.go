// Package terminalbroker binds owner-authorized browsers to authenticated
// private agent connections. It retains bounded metadata, never terminal logs.
package terminalbroker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	ErrDenied  = errors.New("terminal access denied")
	ErrOffline = errors.New("terminal machine is reconnecting")
	// ErrReadOnly means the account may not change its machines, or no longer may; nothing was sent.
	ErrReadOnly = errors.New("this account is read-only")
	ErrConflict = errors.New("terminal attachment conflicts with current writer")
	ErrTicket   = errors.New("terminal ticket expired or already used")
	// ErrLocked is a machine its owner locked there (reet agent lock). It is
	// the store's error, so a refusal found at reservation reads the same.
	ErrLocked = store.ErrMachineLocked
)

type Sender func(context.Context, terminalproto.Message) error
type key struct {
	uid   int64
	agent string
}
type Broker struct {
	mu                     sync.Mutex
	wg                     sync.WaitGroup
	st                     *store.Store
	peers                  map[key]*Peer
	tickets                map[string]ticket
	bridges                map[string]*Bridge
	chats                  map[chatKey]*chatLog
	queueWorkers           map[chatKey]chan struct{} // each worker's wake-up
	queueEvery             time.Duration
	workerMessagingEnabled func() bool
	queueOwner             string
	queueStop              chan struct{}
	// approvals holds the permission signatures a person allowed for the rest
	// of one chat. It is controller state only and never reaches the machine.
	approvals map[chatKey]map[string]bool
	// yoloAllows holds the audit row each YOLO chat's approvals are counted on.
	// It has its own lock because each approval is saved while it is held.
	yoloMu     sync.Mutex
	yoloAllows map[chatKey]*yoloRollup
	// switching holds the sessions a SwitchSessionMode is moving.
	switching map[chatKey]struct{}
	// reattaching holds the in-flight ReattachChat of each session and trust;
	// a second caller with the same trust joins it instead of sending another
	// request.
	reattaching map[reattachKey]*reattachCall
	closed      bool
	// lateRemoved hears of a remove whose ok answer came after its call.
	lateRemoved func(uid int64, target WorktreeTarget, result terminalproto.WorktreeResult)
	// sessionClosed hears that a row reached a closed state, so the server can
	// release what the end asked to remove (a worktree that is no longer in use).
	sessionClosed func(uid int64, agent, session string)
	// startGate runs the reservation of a new session, or refuses it: see OnSessionStart.
	// reattachGate refuses to start a stopped chat's agent again: see OnChatReattach.
	reattachGate func(uid int64, s store.TerminalSession) error
	startGate    func(uid int64, agent, request string, in terminalproto.Create, reserve func()) error
	// projectStart runs before a new session of a project: see OnProjectStart.
	projectStart func(ctx context.Context, uid int64, projectID, agent string) error
	// chatChanged hears that a chat's state changed, and what it is now: a turn began or ended, or an approval or question
	// was asked or answered.
	chatChanged func(uid int64, session, state string)
	// peerReady hears that a connection finished synchronizing, so the server
	// can resume cleanups that were waiting for the machine, restart included.
	peerReady func(uid int64, agent string)
	// sessionBase hears where a session's worktree started from, as its base
	// is stored. It is the one place every start path passes through, so the
	// server can record the notice once, whatever started the session.
	sessionBase func(uid int64, agent, session string, base terminalproto.BaseState)
	// lateReplies counts browse and branches answers that came after their
	// request gave up; they are dropped, never treated as protocol errors.
	lateReplies atomic.Int64
	// progress holds the launch stages machines report while a create runs.
	progress launchProgress
	// endRetries holds the sessions a pending end is being retried for, so a
	// transient answer failure does not leave it waiting forever.
	endRetries map[endKey]struct{}
	// forgetDesk holds the sessions whose end also removes their desk pane's
	// history on the machine (End.ForgetDesk), until the machine answers that
	// end. It lives in memory: an end resent after a controller restart ends
	// the shell and leaves the pane's history file on the machine.
	forgetDesk map[endKey]struct{}
}

// endKey is one session's pending end retry.
type endKey struct {
	uid     int64
	agent   string
	session string
}

// endRetryDelay is the first wait before an end that was sent but not
// answered is tried again. It grows to endRetryMax while the person keeps the
// session and the machine keeps the connection. endSweepInterval is how often
// a connected machine's pending ends are picked up.
var (
	endRetryDelay    = 2 * time.Second
	endRetryMax      = time.Minute
	endSweepInterval = 30 * time.Second
)

type Peer struct {
	b          *Broker
	key        key
	Generation int64
	send       Sender
	done       chan struct{}
	once       sync.Once
	mu         sync.Mutex
	ready      bool
	syncMu     sync.Mutex
	enabled    bool
	calls      map[string]chan terminalproto.Message
	streams    map[string]*expected
	next       int64
	// observations waits for the observation loop, oldest first; wake tells
	// the loop there is one. observed is each session's last observation on
	// this connection, to tell a repeat that carries only times.
	observations []queuedObservation
	wake         chan struct{}
	observed     map[string]observedState
	// removes remembers removes whose answer has not come, by request id, so
	// an ok that arrives after the call gave up can still be reported.
	removes map[string]WorktreeTarget
	// lateTargets holds removes whose late answer is waiting for the observer.
	lateTargets map[string]WorktreeTarget
	traffic     func(int64, int64, time.Time)
	// barriers are settleObservations waits, by marker request id.
	barriers map[string]chan struct{}
	// creates holds each create sent on this connection whose answer has not
	// been handled, by request id, so a reconcile does not call a session lost
	// while the machine is still starting it.
	creates map[string]*pendingCreate
	// questions holds the question each terminal session's agent waits on, as
	// the machine last reported it; answered the fingerprint an answer last
	// succeeded for, and answering the sessions with an answer on its way.
	// All are in memory only (terminal_question.go).
	questions map[string]terminalproto.TerminalQuestion
	answered  map[string]string
	answering map[string]bool
	// arrived counts the messages Receive has read, so a queued observation
	// knows when it came. fences holds, per session, the count when this
	// controller's own switch of it was answered: a report read before then
	// says what the session was, and does not undo the switch. In memory
	// only; a session's fence goes when it closes.
	arrived atomic.Int64
	fences  map[string]int64
	// reconciledAt is arrived when the last reconcile answer was read, for
	// the same fence (Synchronize runs one reconcile at a time).
	reconciledAt atomic.Int64
}

// pendingCreate is one create the machine has not answered yet. done closes
// once its answer was applied.
type pendingCreate struct {
	session string
	sent    time.Time
	done    chan struct{}
}

func (p *Peer) beginCreate(request, session string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.creates == nil {
		p.creates = map[string]*pendingCreate{}
	}
	p.creates[request] = &pendingCreate{session: session, sent: time.Now(), done: make(chan struct{})}
}

// settleCreate forgets a create whose answer was handled, or that was never
// sent, and wakes a replay waiting for it.
func (p *Peer) settleCreate(request string) {
	p.mu.Lock()
	if c := p.creates[request]; c != nil {
		delete(p.creates, request)
		close(c.done)
	}
	p.mu.Unlock()
}

// settleCreateOf is settleCreate by session, for an answer the observer applied.
func (p *Peer) settleCreateOf(session string) {
	p.mu.Lock()
	for request, c := range p.creates {
		if c.session == session {
			delete(p.creates, request)
			close(c.done)
		}
	}
	p.mu.Unlock()
}

// pendingCreateOf returns the unanswered create of a session, while it is
// younger than the longest time a machine takes to answer one.
func (p *Peer) pendingCreateOf(session string) *pendingCreate {
	p.mu.Lock()
	defer p.mu.Unlock()
	for request, c := range p.creates {
		if time.Since(c.sent) > WorktreeCallTimeout {
			delete(p.creates, request)
			close(c.done)
			continue
		}
		if c.session == session {
			return c
		}
	}
	return nil
}

func (p *Peer) SetTrafficObserver(fn func(int64, int64, time.Time)) {
	p.mu.Lock()
	p.traffic = fn
	p.mu.Unlock()
}
func (p *Peer) recordTraffic(input, output int) {
	p.mu.Lock()
	fn := p.traffic
	p.mu.Unlock()
	if fn != nil {
		fn(int64(input), int64(output), time.Now())
	}
}

type expected struct {
	hello   terminalproto.StreamHello
	conn    chan *websocket.Conn
	expires time.Time
	done    chan struct{}
	once    sync.Once
}

func (e *expected) close() {
	e.once.Do(func() {
		close(e.done)
		select {
		case c := <-e.conn:
			c.CloseNow()
		default:
		}
	})
}

type ticket struct {
	uid                                int64
	source, session, agent, attachment string
	generation                         int64
	opts                               Options
	expires                            time.Time
}
type Options struct {
	NativeView bool `json:"nativeView,omitempty"`
	Cols       int  `json:"cols"`
	Rows       int  `json:"rows"`
	Takeover   bool `json:"takeover"`
}

// ResetConnections invalidates transient authorization without ending shells.
func (b *Broker) ResetConnections() {
	b.mu.Lock()
	peers := make([]*Peer, 0, len(b.peers))
	for _, p := range b.peers {
		peers = append(peers, p)
	}
	b.tickets = make(map[string]ticket)
	bridges := make([]*Bridge, 0, len(b.bridges))
	for _, v := range b.bridges {
		bridges = append(bridges, v)
	}
	b.mu.Unlock()
	for _, v := range bridges {
		v.Close()
	}
	for _, p := range peers {
		p.Close()
	}
}

func ID() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure randomness unavailable")
	}
	return hex.EncodeToString(b[:])
}
func New(st *store.Store) *Broker {
	b := &Broker{st: st, peers: map[key]*Peer{}, tickets: map[string]ticket{}, bridges: map[string]*Bridge{}, chats: map[chatKey]*chatLog{}, approvals: map[chatKey]map[string]bool{}, queueWorkers: map[chatKey]chan struct{}{}, queueEvery: time.Second, queueOwner: ID(), queueStop: make(chan struct{}), endRetries: map[endKey]struct{}{}, forgetDesk: map[endKey]struct{}{}}
	b.wg.Add(1)
	go b.sweepEnds()
	return b
}

// sweepEnds starts a retry for every pending end of a connected machine. It is
// the safety net for a request whose first send failed before this broker was
// watching it (for example one made while the machine was reconnecting), so a
// live connection does not leave the session ending indefinitely.
func (b *Broker) sweepEnds() {
	defer b.wg.Done()
	ticker := time.NewTicker(endSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-b.queueStop:
			return
		case <-ticker.C:
		}
		b.mu.Lock()
		peers := make([]*Peer, 0, len(b.peers))
		for _, p := range b.peers {
			peers = append(peers, p)
		}
		b.mu.Unlock()
		for _, p := range peers {
			ops, err := b.st.PendingTerminalOperationsFor(p.key.uid, p.key.agent, p.Generation)
			if err != nil {
				continue
			}
			for _, op := range ops {
				if op.Kind == "end" {
					b.retryEnd(p.key.uid, p.key.agent, op.SessionID, op.RequestID, p.Generation)
				}
			}
		}
	}
}

func (b *Broker) Revoke(uid int64, agent string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := key{uid, agent}
	if p := b.peers[k]; p != nil {
		p.closeLocked()
		delete(b.peers, k)
	}
	for id, t := range b.tickets {
		if t.uid == uid {
			delete(b.tickets, id)
		}
	}
}
func (b *Broker) RevokeSource(source string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, t := range b.tickets {
		if t.source == source {
			delete(b.tickets, id)
		}
	}
	for _, v := range b.bridges {
		if v.source == source {
			v.Close()
		}
	}
}
func (b *Broker) Close() {
	b.mu.Lock()
	if !b.closed {
		close(b.queueStop)
	}
	b.closed = true
	ps := make([]*Peer, 0, len(b.peers))
	for _, p := range b.peers {
		ps = append(ps, p)
	}
	bs := make([]*Bridge, 0, len(b.bridges))
	for _, v := range b.bridges {
		bs = append(bs, v)
	}
	b.tickets = map[string]ticket{}
	b.mu.Unlock()
	for _, p := range ps {
		p.Close()
	}
	for _, v := range bs {
		v.Close()
	}
	b.mu.Lock()
	logs := make([]*chatLog, 0, len(b.chats))
	for _, l := range b.chats {
		logs = append(logs, l)
	}
	b.chats = map[chatKey]*chatLog{}
	b.approvals = map[chatKey]map[string]bool{}
	b.mu.Unlock()
	for _, l := range logs {
		l.close()
	}
	b.wg.Wait()
}

func (b *Broker) start() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.wg.Add(1)
	return true
}
func (b *Broker) Connect(uid int64, agent string, generation int64, enabled bool, send Sender) (*Peer, error) {
	b.restoreAgentChats(uid, agent)
	b.mu.Lock()
	defer b.mu.Unlock()
	k := key{uid, agent}
	old := b.peers[k]
	generationOK := terminalproto.ValidCounter(generation)
	stale := old != nil && old.Generation >= generation
	ready := !b.closed && send != nil && generationOK
	if !ready || stale {
		return nil, ErrOffline
	}
	if old != nil {
		old.closeLocked()
	}
	p := &Peer{b: b, key: k, Generation: generation, send: send, done: make(chan struct{}), enabled: enabled, calls: map[string]chan terminalproto.Message{}, streams: map[string]*expected{}, wake: make(chan struct{}, 1), observed: map[string]observedState{}, removes: map[string]WorktreeTarget{}}
	b.peers[k] = p
	b.wg.Add(1)
	go func() { defer b.wg.Done(); p.observe() }()
	return p, nil
}

// maxObservations is how many observations may wait for the observation loop.
const maxObservations = 64

type queuedObservation struct {
	m terminalproto.Message
	// at is arrived when it was queued.
	at int64
	// repeat marks a session change that says nothing but times (activity,
	// bell): one may be dropped, because a later one carries newer times.
	repeat bool
}

type observedState struct {
	state    terminalproto.SessionState
	code     int
	question string
}

// repeats reports whether s tells only times: the state, exit code and
// question are those of the session's last observation on this connection, and
// it carries no folder, worktree or chat id.
func (p *Peer) repeats(session string, s *terminalproto.SessionChanged) bool {
	now := observedState{state: s.State, code: -1}
	if s.ExitCode != nil {
		now.code = *s.ExitCode
	} else if s.ExitStatus != nil {
		now.code = *s.ExitStatus
	}
	if s.TerminalQuestion != nil {
		now.question = s.TerminalQuestion.Fingerprint
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	old, known := p.observed[session]
	p.observed[session] = now
	return known && old == now && s.Dir == "" && s.WorktreePath == "" && s.ACPSessionID == ""
}

// queueObservation hands m to the observation loop, in order. When
// maxObservations already wait, the oldest repeat makes room; with none to
// drop, a repeat is itself dropped and anything else is refused (false). A
// state change is never dropped and never overtakes an earlier one.
func (p *Peer) queueObservation(m terminalproto.Message, repeat bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.observations) >= maxObservations {
		oldest := slices.IndexFunc(p.observations, func(q queuedObservation) bool { return q.repeat })
		if oldest < 0 {
			return repeat
		}
		p.observations = slices.Delete(p.observations, oldest, oldest+1)
	}
	p.observations = append(p.observations, queuedObservation{m: m, at: p.arrived.Load(), repeat: repeat})
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return true
}

// observing reports whether an observation of the session still waits, which a
// change read now must not overtake.
func (p *Peer) observing(session string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.observations, func(q queuedObservation) bool { return q.m.SessionID == session })
}

// nextObservation waits for the oldest queued observation; false means the
// connection closed.
func (p *Peer) nextObservation() (queuedObservation, bool) {
	for {
		select {
		case <-p.done:
			return queuedObservation{}, false
		default:
		}
		p.mu.Lock()
		if len(p.observations) > 0 {
			q := p.observations[0]
			p.observations = p.observations[1:]
			p.mu.Unlock()
			return q, true
		}
		p.mu.Unlock()
		select {
		case <-p.done:
			return queuedObservation{}, false
		case <-p.wake:
		}
	}
}

func (p *Peer) observe() {
	for {
		q, ok := p.nextObservation()
		if !ok {
			return
		}
		m := q.m
		if m.Body == nil {
			// A settleObservations marker: everything before it is done.
			p.mu.Lock()
			done := p.barriers[m.RequestID]
			delete(p.barriers, m.RequestID)
			p.mu.Unlock()
			if done != nil {
				close(done)
			}
			continue
		}
		if r, ok := m.Body.(*terminalproto.WorktreeResult); ok {
			p.b.lateRemoval(p.key.uid, m.RequestID, *r, p)
			continue
		}
		s := m.Body.(*terminalproto.SessionChanged)
		code := s.ExitCode
		if code == nil && s.ExitStatus != nil {
			code = s.ExitStatus
		}
		err := p.b.observe(p, p.key.uid, p.key.agent, m.SessionID, p.Generation, s.State, code)
		observed := err == nil || errors.Is(err, store.ErrRemoteNotFound)
		hasActivity := s.ActivityAt > 0 || s.BellAt > 0
		hasOutcome := s.ExitStatus != nil || p.b.peerSupportsAttention(p.key.uid, p.key.agent)
		signal := hasActivity || hasOutcome
		if err == nil && signal {
			_ = p.b.st.ObserveTerminalAttentionFor(p.key.uid, p.key.agent, m.SessionID, p.Generation, s.ActivityAt, s.BellAt)
		}
		if err == nil {
			// A switch to chat whose answer came after its call gave up.
			p.adoptLateChatAt(m.SessionID, s, q.at)
			// A chat row whose machine runs the agent's TUI instead.
			p.adoptLateTerminalAt(m.SessionID, s, q.at)
			if s.State.Closed() {
				p.dropFence(m.SessionID)
			}
			p.noteQuestion(m.SessionID, s.State, s.TerminalQuestion)
		}
		if err == nil && s.ACPSessionID != "" {
			err = p.b.st.RecordTerminalACPSessionFor(p.key.uid, p.key.agent, m.SessionID, s.ACPSessionID)
		}
		if observed {
			// Like the chat id above: a folder is kept only for a change
			// the controller could observe.
			p.b.recordLiveDir(p.key.uid, p.key.agent, m.SessionID, s.Dir)
		}
		unexpected := err != nil && !errors.Is(err, store.ErrRemoteNotFound)
		if unexpected && !errors.Is(err, store.ErrTerminalConflict) {
			p.Close()
			return
		}
		// A worktree create's reply that came after its call gave up.
		_ = p.b.recordWorktree(p.key.uid, p.key.agent, m.SessionID, s)
		p.settleCreateOf(m.SessionID)
	}
}

// settleObservations waits, at most limit, until the observation loop has
// handled every observation the machine sent before this call, such as an
// ended notice that came just before a call's answer.
func (p *Peer) settleObservations(limit time.Duration) {
	id := ID()
	done := make(chan struct{})
	p.mu.Lock()
	if p.barriers == nil {
		p.barriers = map[string]chan struct{}{}
	}
	p.barriers[id] = done
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.barriers, id)
		p.mu.Unlock()
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	if !p.queueObservation(terminalproto.Message{RequestID: id}, false) {
		return
	}
	select {
	case <-done:
	case <-p.done:
	case <-timer.C:
	}
}

func (b *Broker) peerSupportsAttention(uid int64, agent string) bool {
	c, err := b.st.RemoteCapabilitiesFor(uid, agent)
	return err == nil && c.Capabilities.Attention
}
func (p *Peer) Done() <-chan struct{} { return p.done }
func (p *Peer) closeLocked() {
	p.once.Do(func() {
		close(p.done)
		for _, v := range p.b.bridges {
			if v.peer == p {
				v.Close()
			}
		}
	})
}
func (p *Peer) Close() {
	p.b.mu.Lock()
	p.closeLocked()
	if p.b.peers[p.key] == p {
		delete(p.b.peers, p.key)
	}
	p.b.mu.Unlock()
}
func (p *Peer) Capabilities(enabled bool) {
	p.mu.Lock()
	p.enabled = enabled
	p.mu.Unlock()
	if !enabled {
		p.b.mu.Lock()
		for _, v := range p.b.bridges {
			if v.peer == p {
				v.Close()
			}
		}
		p.b.mu.Unlock()
	}
}
func (b *Broker) peer(uid int64, agent string, ready bool) (*Peer, error) {
	b.mu.Lock()
	p := b.peers[key{uid, agent}]
	b.mu.Unlock()
	if p == nil {
		return nil, ErrOffline
	}
	p.mu.Lock()
	ok := !ready || p.ready && p.enabled
	p.mu.Unlock()
	select {
	case <-p.done:
		return nil, ErrOffline
	default:
	}
	if !ok {
		if b.Locked(uid, agent) {
			return nil, store.LockedError{Was: ErrOffline}
		}
		return nil, ErrOffline
	}
	return p, nil
}

// Connected reports whether the machine has a control connection, ready for requests or not.
func (b *Broker) Connected(uid int64, agent string) bool {
	_, err := b.peer(uid, agent, false)
	return err == nil
}

func (b *Broker) Ready(uid int64, agent string) bool {
	_, err := b.peer(uid, agent, true)
	return err == nil
}

// Locked reports whether the machine last said it is locked there. Only a
// machine that negotiated machine-lock-v1 says so.
func (b *Broker) Locked(uid int64, agent string) bool {
	c, err := b.st.RemoteCapabilitiesRawFor(uid, agent)
	return err == nil && c.Capabilities.Locked
}

// Receive runs on the sole authenticated control reader. Never wait for an
// RPC caller or a slow call here: a bounded one-element response slot suffices.
// It makes only small indexed reads and writes of one session's row: usage,
// chat ownership, the published chat event, and an inline chat adoption.
func (p *Peer) Receive(m terminalproto.Message) error {
	if m.Generation != p.Generation {
		return ErrConflict
	}
	at := p.arrived.Add(1)
	// A launch stage is not the call's answer, though it carries the call's
	// request id: it is noted and never reaches the waiting call.
	if note, ok := m.Body.(*terminalproto.LaunchProgress); ok {
		// Only a request this connection is still waiting on has stages.
		p.mu.Lock()
		pending := p.calls[m.RequestID] != nil || p.creates[m.RequestID] != nil
		p.mu.Unlock()
		if pending {
			p.b.progress.note(p.key.uid, p.key.agent, m.RequestID, note.Stage, time.Now())
		}
		return nil
	}
	p.mu.Lock()
	ch := p.calls[m.RequestID]
	p.mu.Unlock()
	if ch != nil {
		if _, ok := m.Body.(*terminalproto.Reconcile); ok {
			p.reconciledAt.Store(at)
		}
		select {
		case ch <- m:
			return nil
		default:
			return ErrConflict
		}
	}
	if _, ok := m.Body.(*terminalproto.WorktreeResult); ok && p.forgetRemove(m.RequestID) != nil {
		_ = p.queueObservation(m, false) // a late answer is reported only when there is room
		return nil
	}
	if event, ok := m.Body.(*terminalproto.ACPEvent); ok {
		if event.Kind == "usage" {
			// The agent's own numbers. They are kept beside the session, not in
			// its conversation, and only for a session that runs on the machine reporting it: another
			// machine's report is dropped quietly.
			if u := event.Usage; u != nil && p.b.sessionRunsOn(p.key.uid, m.SessionID, p.key.agent) {
				_ = p.b.st.RecordTerminalSessionUsage(p.key.uid, m.SessionID, store.TerminalUsageReport{Input: u.InputTokens, Output: u.OutputTokens, Cached: u.CachedTokens, Thought: u.ThoughtTokens,
					ContextUsed: u.ContextUsed, ContextSize: u.ContextSize, CostMicros: u.CostMicros, CostCurrency: u.CostCurrency})
			}
			return nil
		}
		if p.b.chatOwnedBy(p.key.uid, m.SessionID, p.key.agent) {
			if event.Kind == "notice" && event.Bad {
				event.Text = p.b.varsNotice(p.key.uid, event.Text)
			}
			p.b.publishChat(p.key.uid, m.SessionID, *event)
		}
		return nil
	}
	if s, ok := m.Body.(*terminalproto.SessionChanged); ok {
		if s.State == terminalproto.Running && s.ACPSessionID != "" && !p.b.chatExists(p.key.uid, m.SessionID) && !p.observing(m.SessionID) {
			// A chat reopened from its TUI replays at once: adopt it before the next message is read, so the replay finds
			// its ring. The observation loop would adopt it too, after the replay was dropped.
			p.adoptLateChatAt(m.SessionID, s, at)
		}
		// A full queue drops reports that carry only times and keeps the
		// connection; only a state change with no room ends it.
		if p.queueObservation(m, p.repeats(m.SessionID, s)) {
			return nil
		}
		return ErrOffline
	}
	// A response may arrive after a bounded RPC timeout. It is uncertain work,
	// not permission to recreate it; the next reconciliation resolves it.
	// A late worktree answer is likewise dropped: status is read again before
	// any remove, and a remove's outcome is read again by asking for status.
	if r, ok := m.Body.(*terminalproto.Result); ok {
		// A create refused after its call gave up is no longer starting. The reason is kept for whoever asks again.
		// What is no refusal is left to the next reconciliation.
		p.mu.Lock()
		create := p.creates[m.RequestID]
		p.mu.Unlock()
		if create != nil && rejectedTerminalResult(r) {
			if err := p.b.st.FailTerminalCreateWithResultFor(p.key.uid, p.key.agent, m.RequestID, p.Generation, *r); err != nil {
				log.Printf("terminal: could not fail the create %s that was refused late: %v", m.RequestID, err)
			}
		}
		p.settleCreate(m.RequestID)
	}
	switch m.Body.(type) {
	case *terminalproto.ACPControlResult, *terminalproto.ACPPreviewResult, *terminalproto.Result, *terminalproto.Reconcile, *terminalproto.WorktreeState, *terminalproto.WorktreeResult:
		return nil
	case *terminalproto.BrowseResult, *terminalproto.BranchesResult, *terminalproto.ModelsResult, *terminalproto.InspectResult, *terminalproto.RepoListResult, *terminalproto.RepoIssuesResult:
		// The machine answers a browse by 4 s, a listing by 8 s and a model
		// list or a repository list by its own deadline, which can be after
		// the request gave up.
		// Such an answer is read-only and has no request left to answer: it is
		// counted and dropped.
		p.b.lateReplies.Add(1)
		return nil
	case *terminalproto.BaseCheckResult, *terminalproto.BranchSyncResult, *terminalproto.BranchPrunePlanResult, *terminalproto.BranchPruneResult,
		*terminalproto.SoftwareApplyResult, *terminalproto.DiskCleanupResult, *terminalproto.RepoCloneResult, *terminalproto.NativeViewResult, *terminalproto.PaneLogState, *terminalproto.AccountsResult,
		*terminalproto.RepoCloneState, *terminalproto.RepoCloneRemoved, *terminalproto.SetupFleetResult, *terminalproto.VMMakeResult, *terminalproto.VMEndResult, *terminalproto.VMTemplateResult, *terminalproto.VMLimitsResult, *terminalproto.ProjectVarsResult:
		// An answer whose call already gave up. Refusing it here would end the
		// machine's connection over an answer that merely came late, so it is
		// counted and dropped. For a check, a plan, a sync, a view or a clone
		// state nothing is lost: asking again reads it again. A late clone
		// remove is read again the same way: the folder is gone or it is not.
		// A late branch prune or software
		// apply answer is different: the machine did the work, and the audit
		// row and the stored software entry are written only by the call that
		// was waiting, so that record is lost with it. It was lost before too,
		// when a late answer ended the connection; recording it is still owed.
		p.b.lateReplies.Add(1)
		return nil
	}
	return terminalproto.ErrInvalid
}

var (
	// callTimeout bounds an ordinary control call.
	callTimeout = 10 * time.Second
	// WorktreeCallTimeout bounds a worktree create, status or remove, and is
	// the one limit the API uses for them. On the machine a create takes at
	// most 90 seconds (60 for git, 30 to clean up a failed add) and a remove
	// at most 60, and the connector runs a create before a remove queued
	// behind it, so 180 seconds covers both back to back with a margin.
	WorktreeCallTimeout = 180 * time.Second
)

func (p *Peer) call(ctx context.Context, m terminalproto.Message) (terminalproto.Message, error) {
	return p.callWithin(ctx, m, callTimeout)
}

// errReplyLost is ErrOffline for a request that was sent but never answered:
// the machine may have done it.
type errReplyLost struct{}

func (errReplyLost) Error() string        { return ErrOffline.Error() }
func (errReplyLost) Is(target error) bool { return target == ErrOffline }

// Unheard reports whether err leaves open what the machine did: it was asked, and no answer that can be read came.
func Unheard(err error) bool {
	var lost errReplyLost
	return errors.As(err, &lost) || errors.Is(err, ErrMachineTimeout) || errors.Is(err, ErrMachineAnswer) || errors.Is(err, context.DeadlineExceeded)
}

// ErrNotSent is ErrOffline for a request that never left the controller, because
// the machine was not connected when the request was due. Nothing reached the
// machine, so nothing changed there and the work can safely be left for later. A
// request whose connection dropped after it was sent is plain ErrOffline
// instead: the machine may already have acted on it.
var ErrNotSent error = notSent{}

type notSent struct{}

func (notSent) Error() string        { return ErrOffline.Error() }
func (notSent) Is(target error) bool { return target == ErrOffline }

// ErrNoRoom is ErrConflict for a request that never left either: the connection had as many in flight as it takes.
var ErrNoRoom error = noRoom{}

type noRoom struct{}

func (noRoom) Error() string        { return ErrConflict.Error() }
func (noRoom) Is(target error) bool { return target == ErrConflict }

func (p *Peer) callWithin(ctx context.Context, m terminalproto.Message, limit time.Duration) (terminalproto.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	m.Version = terminalproto.Version
	m.Generation = p.Generation
	if m.RequestID == "" {
		m.RequestID = ID()
	}
	ch := make(chan terminalproto.Message, 1)
	p.mu.Lock()
	if p.calls[m.RequestID] != nil {
		p.mu.Unlock()
		return m, ErrConflict
	}
	if len(p.calls) >= 32 {
		p.mu.Unlock()
		return m, ErrNoRoom
	}
	p.calls[m.RequestID] = ch
	p.mu.Unlock()
	defer func() { p.mu.Lock(); delete(p.calls, m.RequestID); p.mu.Unlock() }()
	if err := p.send(ctx, m); err != nil {
		return m, ErrOffline
	}
	answered := func(result terminalproto.Message) (terminalproto.Message, error) {
		same := result.SessionID == m.SessionID && result.AttachmentID == m.AttachmentID &&
			result.AttachmentGeneration == m.AttachmentGeneration
		if !same {
			return m, ErrConflict
		}
		// Every request a locked machine refuses comes back here, whatever
		// its kind, so one place turns it into ErrLocked.
		if r, ok := result.Body.(*terminalproto.Result); ok && r.Code == terminalproto.Locked {
			return result, store.LockedError{Was: ErrDenied}
		}
		return result, nil
	}
	// A reply the machine sent before the connection went may already be waiting. It is not a lost reply, so read it
	// before the select, where a connection closing at the same moment would otherwise turn an answered request into
	// an uncertain one.
	select {
	case result := <-ch:
		return answered(result)
	default:
	}
	select {
	case result := <-ch:
		return answered(result)
	case <-p.done:
		return m, errReplyLost{}
	case <-ctx.Done():
		return m, errReplyLost{}
	}
}
func resultOK(m terminalproto.Message) error {
	if r, ok := m.Body.(*terminalproto.Result); ok && r.Code == terminalproto.OK {
		return nil
	}
	return ErrDenied
}

// afterSynchronizeRead runs once Synchronize has read the rows and before it
// acts on them; tests use it to change a row in between.
var afterSynchronizeRead = func() {}

// Synchronize never resends uncertain creates after reconnect. The host's
// registry and actual tmux state are the only evidence of an existing shell.
// Pending ends are dispatched before the connection becomes attachable.
func (p *Peer) Synchronize(ctx context.Context) error {
	if !p.syncMu.TryLock() {
		return nil
	}
	defer p.syncMu.Unlock()
	p.mu.Lock()
	wasReady := p.ready
	p.ready = false
	p.mu.Unlock()
	synced := false
	defer func() {
		if synced {
			return
		}
		// A failed reconcile changed nothing: a connection that was usable
		// stays usable. One that never synchronized is closed, so the machine
		// connects again and starts afresh.
		if !wasReady {
			p.Close()
			return
		}
		p.mu.Lock()
		p.ready = true
		p.mu.Unlock()
	}()
	reply, err := p.call(ctx, terminalproto.Message{Body: terminalproto.Reconcile{}})
	if err != nil {
		return err
	}
	snapshot, ok := reply.Body.(*terminalproto.Reconcile)
	if !ok {
		return ErrOffline
	}
	// A switch answered after this snapshot was read is newer than it.
	readAt := p.reconciledAt.Load()
	byID := map[string]terminalproto.SessionSnapshot{}
	for _, s := range snapshot.Sessions {
		byID[s.ID] = s
	}
	sessions, err := p.b.st.TerminalSessionsFor(p.key.uid)
	if err != nil {
		return err
	}
	afterSynchronizeRead()
	caps, capsErr := p.b.st.RemoteCapabilitiesFor(p.key.uid, p.key.agent)
	sessionMode := capsErr == nil && caps.Generation == p.Generation && caps.Capabilities.SessionMode
	for _, s := range sessions {
		if s.AgentID != p.key.agent || !s.State.ReservesQuota() {
			continue
		}
		observed, exists := byID[s.ID]
		if !exists && !snapshot.Complete {
			// The machine has more live sessions than a snapshot holds
			// (reconcile-partial-v1): one it did not list is not lost.
			continue
		}
		if !exists && s.State == terminalproto.Creating && p.pendingCreateOf(s.ID) != nil {
			// The machine is still starting it (a worktree fetch can take a
			// while) and has not registered it yet; its answer settles the row.
			continue
		}
		state := terminalproto.Lost
		var code *int
		if exists {
			state = observed.State
			code = observed.ExitCode
			if code == nil && observed.ExitStatus != nil {
				code = observed.ExitStatus
			}
		}
		if err := p.b.observe(p, p.key.uid, p.key.agent, s.ID, p.Generation, state, code); err != nil {
			// One row the store will not move must not stop the others from
			// being reconciled, nor the pending ends below from being sent.
			if errors.Is(err, store.ErrTerminalConflict) || errors.Is(err, store.ErrRemoteNotFound) {
				continue
			}
			return err
		}
		hasActivity := observed.ActivityAt > 0 || observed.BellAt > 0
		hasOutcome := observed.ExitStatus != nil || p.b.peerSupportsAttention(p.key.uid, p.key.agent)
		signal := hasActivity || hasOutcome
		if exists && signal {
			_ = p.b.st.ObserveTerminalAttentionFor(p.key.uid, p.key.agent, s.ID, p.Generation, observed.ActivityAt, observed.BellAt)
		}
		if exists {
			// The machine has registered it; no create is outstanding.
			p.settleCreateOf(s.ID)
		}
		if exists {
			// A switch whose answer was lost still settles here: the row
			// follows the mode the machine reports.
			s = p.adoptSessionMode(s, observed, sessionMode, readAt)
		}
		// A row read before a switch was answered, or while one is in flight,
		// may no longer be a chat: the switch keeps its ring, or closed it.
		reserves := s.Structured && state.ReservesQuota() && !p.b.switchInFlight(p.key.uid, s.ID) && !p.fenced(s.ID, readAt)
		if exists && reserves {
			if observed.ActivityAt > s.ActivityAt {
				s.ActivityAt = observed.ActivityAt
			}
			if observed.BellAt > s.BellAt {
				s.BellAt = observed.BellAt
			}
			p.b.restoreChat(p.key.uid, s)
		}
		if exists && observed.Dir != s.LiveDir {
			p.b.recordLiveDir(p.key.uid, p.key.agent, s.ID, observed.Dir)
		}
		if exists && observed.ACPSessionID != "" {
			if err := p.b.st.RecordTerminalACPSessionFor(p.key.uid, p.key.agent, s.ID, observed.ACPSessionID); err != nil && !errors.Is(err, store.ErrTerminalConflict) {
				return err
			}
		}
	}
	ops, err := p.b.st.PendingTerminalOperationsFor(p.key.uid, p.key.agent, p.Generation)
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.Kind != "end" {
			continue
		}
		if err := p.end(ctx, op.SessionID, op.RequestID); err != nil {
			// The answer may have been lost even though the machine heard the
			// end. Keep trying while this connection lives rather than leave
			// the session ending indefinitely.
			p.b.retryEnd(p.key.uid, p.key.agent, op.SessionID, op.RequestID, p.Generation)
		}
	}
	synced = true
	p.mu.Lock()
	p.ready = true
	p.mu.Unlock()
	p.b.notifyPeerReady(p.key.uid, p.key.agent)
	return nil
}

// machineRefusedOption is the error for a machine's launch_option_unsupported
// answer. Only a machine with agents-v2 can have refused for the agent's
// version; an older one keeps the plain refusal, which asks for a reet update.
func (b *Broker) machineRefusedOption(uid int64, agent string) error {
	if caps, err := b.st.RemoteCapabilitiesFor(uid, agent); err == nil && caps.Capabilities.AgentsV2 {
		return ErrLaunchToolTooOld
	}
	return ErrLaunchOptionUnsupported
}

var (
	// ErrNoChatForTool means a Gaffer chat was asked for an agent reet has no chat for; updating reet would not help.
	ErrNoChatForTool = errors.New("that agent has no Gaffer chat")
	// ErrLaunchUnsupported means the machine did not negotiate launch-v1; the
	// launch fields were not sent and nothing was reserved.
	ErrLaunchOptionUnsupported = errors.New("machine does not support that launch option")
	// ErrLaunchOptionNeedsReet means the machine's reet has not negotiated the
	// feature the option needs; updating reet there helps.
	ErrLaunchOptionNeedsReet = errors.New("machine's reet is too old for that launch option")
	// ErrLaunchToolTooOld means the controller's checks passed and the machine
	// still refused the option, which only the agent's version floor causes.
	ErrLaunchToolTooOld  = errors.New("the agent on that machine is too old for that launch option")
	ErrYoloNotAllowed    = errors.New("YOLO sessions are not allowed for this account")
	ErrYoloRefused       = errors.New("YOLO sessions are not allowed")
	ErrLaunchUnsupported = errors.New("machine does not support starting agents")
	// ErrResumeUnsupported means the machine did not negotiate resume-v1; the
	// resume field was not sent and nothing was reserved.
	ErrResumeUnsupported = errors.New("machine does not support continuing sessions")
	// ErrWithUnsupported means the machine did not negotiate with-dirs-v1;
	// extra folders are never dropped silently.
	ErrWithUnsupported = errors.New("machine does not support extra folders")
	// ErrShellDirUnsupported means the machine did not negotiate shell-dir-v1;
	// a plain shell in a chosen folder was not reserved.
	ErrShellDirUnsupported = errors.New("machine does not support a shell in that folder")
	// ErrDeskShellUnsupported means the machine did not negotiate
	// desk-shell-v1; a create naming a desk pane was not reserved or sent.
	ErrDeskShellUnsupported = errors.New("machine does not support desk shells")
	// ErrFolderGone means the machine refused a desk pane's folder: it is
	// missing, not a directory or cannot be entered there (launch_failed with
	// the folder_gone detail).
	ErrFolderGone = errors.New("that folder no longer exists on the machine")
	// ErrLaunchFailed means the connector refused to start the agent
	// (launch_failed): the tool or the folder is unavailable there.
	ErrLaunchFailed = errors.New("machine could not start that agent")
	// ErrToolUnavailable means no connector starts that agent: it is disabled
	// in the catalogue or unknown.
	ErrToolUnavailable = errors.New("that agent is not started by reet")
	// ErrToolNotInstalled means the machine did not advertise that agent.
	ErrToolNotInstalled = errors.New("that agent is not installed on the machine")
	// ErrPromptUnsupported means the opening prompt is one word for a tool that
	// could read it as a subcommand; it was refused before sending.
	ErrPromptUnsupported = errors.New("opening prompt must be at least two words for that agent")
)

// yoloAllowed is why the Allow YOLO setting refuses YOLO, or nil; absent is off. undone is what did not happen when it
// could not be read.
func (b *Broker) yoloAllowed(undone string) error {
	off, err := b.yoloSettingOff(undone)
	if err == nil && off {
		return ErrYoloNotAllowed
	}
	return err
}

// auditYoloLaunch records the one successful YOLO launch for a session,
// including when the create reply was lost and a retry recovered it.
func (b *Broker) auditYoloLaunch(uid int64, agent string, in terminalproto.Create, s store.TerminalSession) {
	if !in.Yolo {
		return
	}
	_ = b.st.AddEventOnceFor(uid, "machine", "yolo-launch", "", map[string]string{
		"machine": agent, "tool": in.Tool, "session": s.ID, "worktree": s.WorktreePath,
	})
}

func launchRequested(in terminalproto.Create) bool {
	return in.Base != "" || in.Effort != "" || in.Provider != "" || in.Yolo || in.Resume || in.Tool != "" || in.Model != "" || in.Dir != "" || in.Prompt != "" || worktreeRequested(in) || in.Desk != (terminalproto.DeskRef{})
}
func worktreeRequested(in terminalproto.Create) bool { return in.Worktree != "" || in.Project != "" }

func (b *Broker) Create(ctx context.Context, uid int64, agent, request string, in terminalproto.Create) (store.TerminalSession, error) {
	s, _, err := b.CreateSession(ctx, uid, agent, request, in)
	return s, err
}

// CreateSession also reports whether this call is the one that learned the
// session started (false for a replay of a known outcome), so callers can
// record a launch exactly once.
func (b *Broker) CreateSession(ctx context.Context, uid int64, agent, request string, in terminalproto.Create) (store.TerminalSession, bool, error) {
	return b.CreateSessionReserved(ctx, uid, agent, request, in, nil)
}

// checkLaunchShape refuses a launch that no machine could start.
func checkLaunchShape(in terminalproto.Create) error {
	// A launch is checked in full before any peer state, so a malformed or
	// refused launch never reserves a session or reaches the connector.
	// An agent no connector starts (disabled or unknown) is refused as such,
	// not as a malformed request.
	if in.Tool != "" && !terminalproto.ValidToolV2(in.Tool) {
		return ErrToolUnavailable
	}
	// Before Validate, which would call a chat for such an agent malformed.
	if in.Structured && in.Tool != "" && !terminalproto.ReviewedChatTool(in.Tool) {
		return ErrNoChatForTool
	}
	if launchRequested(in) && in.Validate() != nil {
		return terminalproto.ErrInvalid
	}
	if terminalproto.PromptNeedsWords(in.Tool, in.Prompt) {
		return ErrPromptUnsupported
	}
	return nil
}

// CheckLaunch refuses what can be refused of a launch before there is a machine to start it on. checkCreate does not
// call it: with no request id to look up, a request already recorded would be refused once YOLO is switched off.
func (b *Broker) CheckLaunch(in terminalproto.Create) error {
	if err := checkLaunchShape(in); err != nil {
		return err
	}
	if in.Yolo {
		if err := b.yoloAllowed("nothing was started"); err != nil {
			return err
		}
	}
	if in.Yolo && !terminalproto.ToolTakesYolo(in.Tool) {
		return ErrLaunchOptionUnsupported
	}
	return nil
}

// CheckCreate is the error CreateSession would refuse this create with before it reserves a session, or nil. It
// reserves and sends nothing. What is only found on reserving can still refuse a create that passed: a project or VM
// that is being removed (the start gate), and the session limit.
func (b *Broker) CheckCreate(uid int64, agent, request string, in terminalproto.Create) error {
	_, _, err := b.checkCreate(uid, agent, request, in)
	return err
}

// checkCreate is every check of a create before its reservation. It returns the machine's peer, and the create as
// that machine takes it.
func (b *Broker) checkCreate(uid int64, agent, request string, in terminalproto.Create) (*Peer, terminalproto.Create, error) {
	// The project whose variables it gets, and which, are worked out here alone, whatever the caller says.
	in.Vars, in.VarNames = "", ""
	if err := checkLaunchShape(in); err != nil {
		return nil, in, err
	}
	if in.Yolo {
		// The account's Allow YOLO setting is checked before the machine is
		// asked. A replay of a request already recorded is answered from that
		// reservation below, even if the setting has since been turned off.
		_, lookupErr := b.st.TerminalOperationFor(uid, agent, "create", request)
		switch {
		case errors.Is(lookupErr, store.ErrRemoteNotFound):
			if err := b.yoloAllowed("nothing was started"); err != nil {
				return nil, in, err
			}
			with, _ := terminalproto.ParseWith(in.With) // checked with the launch's shape above
			if err := b.CheckProjectYolo(uid, agent, in.ProjectID, in.Dir, with); err != nil {
				return nil, in, err
			}
		case lookupErr != nil:
			return nil, in, lookupErr
		}
	}
	if in.ResumeACP != "" {
		// Only a closed session this account already owns may be loaded. A
		// replay of an existing request skips this: its row is the evidence.
		_, lookupErr := b.st.TerminalOperationFor(uid, agent, "create", request)
		if errors.Is(lookupErr, store.ErrRemoteNotFound) {
			ok, err := b.st.CanResumeACPToolSessionFor(uid, agent, in.Tool, in.ResumeACP, in.Dir)
			if err != nil {
				return nil, in, err
			}
			if !ok {
				return nil, in, ErrACPResumeNotFound
			}
		} else if lookupErr != nil {
			return nil, in, lookupErr
		}
	}
	p, err := b.peer(uid, agent, true)
	if err != nil {
		return nil, in, err
	}
	if in.ResumeACP != "" {
		// An account that turned this chat off is told so, not that the machine cannot continue it.
		if in.Structured && b.st.ChatOffFor(uid, in.Tool) {
			return nil, in, ErrChatOff
		}
		caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
		if err != nil || caps.Generation != p.Generation {
			return nil, in, ErrOffline
		}
		if chat, ok := caps.Capabilities.ChatAgent(in.Tool); !ok || !chat.History {
			return nil, in, ErrACPHistoryUnsupported
		}
	}
	// A request id the controller already reserved is answered from that
	// reservation below, whatever the machine advertises now: the agent may be
	// running, and a refusal here would read as "nothing started". Only a new
	// request is checked against the capabilities.
	_, lookupErr := b.st.TerminalOperationFor(uid, agent, "create", request)
	if launchRequested(in) && lookupErr != nil {
		if in.Structured && b.st.ChatOffFor(uid, in.Tool) {
			return nil, in, ErrChatOff
		}
		caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
		if err != nil || caps.Generation != p.Generation {
			return nil, in, ErrOffline
		}
		if in.Yolo && !terminalproto.ToolTakesYolo(in.Tool) {
			return nil, in, ErrLaunchOptionUnsupported
		}
		if in.Yolo && !caps.Capabilities.Yolo {
			return nil, in, ErrYoloRefused
		}
		// An option no version of the agent takes is refused before any version
		// check, so it is never answered with "update reet".
		badEffort := !in.Structured && !terminalproto.ToolTakesEffortLevel(in.Tool, in.Effort)
		badModel := in.Model != "" && !terminalproto.ToolTakesModel(in.Tool)
		badProvider := in.Provider != "" && !(in.Structured && terminalproto.ToolTakesProvider(in.Tool) || !in.Structured && terminalproto.ToolTakesTerminalProvider(in.Tool))
		badChatEffort := in.Structured && in.Effort != "" && !terminalproto.ChatTakesEffort(in.Tool)
		if badEffort || badModel || badProvider || badChatEffort {
			return nil, in, ErrLaunchOptionUnsupported
		}
		needsV2 := in.Base != "" || (!in.Structured && in.Effort != "") ||
			(in.Tool != "" && !terminalproto.ValidTool(in.Tool))
		if needsV2 && !caps.Capabilities.AgentsV2 {
			return nil, in, ErrLaunchOptionUnsupported
		}
		// Options the agent's preset has no mapping for are refused here, not
		// by the machine after a session is reserved.
		needsStartOptions := in.Structured && in.Effort != ""
		if needsStartOptions && !caps.Capabilities.ACPStartOptions {
			return nil, in, ErrLaunchOptionNeedsReet
		}
		// A provider is a Cline session's billing source. A chat sends it only to
		// a machine that negotiated acp-provider-v1, a terminal session only to
		// one that negotiated terminal-provider-v1; an older one refuses it.
		if in.Provider != "" && !(in.Structured && caps.Capabilities.ACPProvider || !in.Structured && caps.Capabilities.TerminalProvider) {
			return nil, in, ErrLaunchOptionNeedsReet
		}
		// A level beyond low, medium and high goes only to a machine that
		// negotiated effort-levels-v1; an older one refuses it as invalid.
		if !in.Structured && !terminalproto.BasicEffort(in.Effort) && !caps.Capabilities.EffortLevels {
			return nil, in, ErrLaunchOptionNeedsReet
		}
		// reet's own MCP server goes only to a machine that negotiated
		// session-mcp, and only for a chat; an older one would refuse the
		// field, so it is left off and the chat starts without the tools.
		if in.MCP != nil && !(caps.Capabilities.SessionMCP && in.Structured) {
			in.MCP = nil
		}
		// A peer without resume-v1 is never sent the resume field.
		if in.Resume && !caps.Capabilities.Resume {
			return nil, in, ErrResumeUnsupported
		}
		// A peer without worktree-v1 is never sent the worktree fields, and the
		// launch is not started without its worktree.
		if in.Structured && worktreeRequested(in) && !caps.Capabilities.ACPWorktree {
			return nil, in, ErrACPWorktreeUnsupported
		}
		if worktreeRequested(in) && !caps.Capabilities.Worktree {
			return nil, in, ErrWorktreeUnsupported
		}
		if in.With != "" && !caps.Capabilities.With {
			return nil, in, ErrWithUnsupported
		}
		if _, ok := caps.Capabilities.ChatAgent(in.Tool); in.Structured && !ok {
			return nil, in, ErrACPUnsupported
		}
		chat, ok := caps.Capabilities.ChatAgent(in.Tool)
		validResume := ok && chat.History
		if in.ResumeACP != "" && !validResume {
			return nil, in, ErrACPHistoryUnsupported
		}
		deskShell := in.Desk != (terminalproto.DeskRef{})
		if in.Tool == "" && (in.Dir != "" || deskShell) {
			// A desk reference reaches only a machine that negotiated
			// desk-shell-v1, a folder only one with shell-dir-v1.
			if deskShell && !caps.Capabilities.DeskShell {
				return nil, in, ErrDeskShellUnsupported
			}
			if in.Dir != "" && !caps.Capabilities.ShellDir {
				return nil, in, ErrShellDirUnsupported
			}
		} else {
			if !caps.Capabilities.Launch {
				return nil, in, ErrLaunchUnsupported
			}
			if in.Tool != "" && !slices.Contains(caps.Capabilities.Tools, in.Tool) {
				return nil, in, ErrToolNotInstalled
			}
		}
	}
	if in.Vars, in.VarNames, err = b.createVars(uid, p, request, in); err != nil {
		return nil, in, err
	}
	return p, in, nil
}

// CreateSessionReserved is CreateSession with a hook that runs once, after this
// call reserved a new session and before the machine is asked to start it (a
// replay of a request already reserved does not run it). When the hook fails,
// the reservation is failed, nothing is sent and the hook's error is returned.
func (b *Broker) CreateSessionReserved(ctx context.Context, uid int64, agent, request string, in terminalproto.Create, reserved func(store.TerminalSession) error) (store.TerminalSession, bool, error) {
	p, in, err := b.checkCreate(uid, agent, request, in)
	if err != nil {
		return store.TerminalSession{}, false, err
	}
	// Before the gate, which must not wait for a machine.
	if err := b.clearProjectVars(ctx, uid, agent, request, in); err != nil {
		return store.TerminalSession{}, false, err
	}
	// Again, as that may have waited while one was saved or removed.
	if in.Vars, in.VarNames, err = b.createVars(uid, p, request, in); err != nil {
		return store.TerminalSession{}, false, err
	}
	var s store.TerminalSession
	var created bool
	reserve := func() { s, created, err = b.st.ReserveTerminalCreateFor(uid, agent, request, p.Generation, in) }
	b.mu.Lock()
	gate := b.startGate
	b.mu.Unlock()
	if gate == nil {
		reserve()
	} else if refused := gate(uid, agent, request, in, reserve); refused != nil {
		return store.TerminalSession{}, false, refused
	}
	if err != nil {
		return s, false, err
	}
	if created {
		// Snapshot the requested names now. The store exposes them only after a confirmed create.
		said, _ := b.varsSaid(uid, agent, in.ProjectID, startDir(in), in.Vars, in.VarNames)
		_ = b.st.SaySessionVariablesFor(uid, s.ID, said)
	}
	if created && reserved != nil {
		if hookErr := reserved(s); hookErr != nil {
			// Nothing was sent: the reservation is refused here, so the
			// session ends as lost and frees its place, and is removed from
			// Sessions' history at once, since nothing ever ran in it.
			if err := b.st.FailTerminalCreateFor(uid, agent, request, p.Generation, terminalproto.Unavailable); err != nil {
				log.Printf("terminal: could not fail the unsent create %s: %v", request, err)
			} else if err := b.st.ArchiveTerminalFor(uid, s.ID); err != nil {
				log.Printf("terminal: could not remove the unsent create %s from history: %v", request, err)
			}
			if failed, err := b.st.TerminalSessionFor(uid, s.ID); err == nil {
				s = failed
			}
			return s, false, hookErr
		}
	}
	if in.Structured {
		// The machine may stream its first status before the create reply
		// returns; the log must exist before the request is sent.
		b.chatLog(uid, s.ID)
	}
	if !created {
		if s.State == terminalproto.Creating {
			pending := p.pendingCreateOf(s.ID)
			if err := p.Synchronize(ctx); err != nil && pending == nil {
				return s, false, err
			}
			s, err = b.st.TerminalSessionFor(uid, s.ID)
			if err == nil && s.State == terminalproto.Creating && pending != nil {
				// The first request is still running on the machine, which has
				// not registered the session yet. Wait for its answer.
				wait := time.NewTimer(time.Until(pending.sent.Add(WorktreeCallTimeout)))
				defer wait.Stop()
				select {
				case <-pending.done:
				case <-wait.C:
					return s, false, errReplyLost{}
				case <-p.done:
					return s, false, errReplyLost{}
				case <-ctx.Done():
					return s, false, errReplyLost{}
				}
				s, err = b.st.TerminalSessionFor(uid, s.ID)
			}
			settled := s.State != terminalproto.Creating && s.State != terminalproto.Lost
			if err == nil && settled {
				b.auditYoloLaunch(uid, agent, in, s)
			}
			if err != nil || s.State != terminalproto.Lost {
				return s, settled && err == nil, err
			}
		}
		if s.State == terminalproto.Lost {
			if op, err := b.st.TerminalOperationFor(uid, agent, "create", request); err == nil && op.State == "failed" {
				if refusal := b.varsRefusal(uid, agent, in.Vars, op.Code, op.Detail); refusal != nil {
					return s, false, refusal
				}
				switch op.Code {
				case terminalproto.LaunchOptionUnsupported:
					return s, false, b.machineRefusedOption(uid, agent)
				case terminalproto.YoloRefused:
					return s, false, ErrYoloRefused
				case terminalproto.LaunchFailed:
					if op.Detail == terminalproto.FolderGone {
						return s, false, ErrFolderGone
					}
					return s, false, ErrLaunchFailed
				case terminalproto.WorktreeRefused:
					if op.Reason != "" {
						return s, false, &WorktreeError{Reason: op.Reason, Detail: op.Detail, Base: in.Base}
					}
					return s, false, ErrWorktreeRefused
				case terminalproto.Capacity:
					return s, false, store.ErrTerminalCapacity
				default:
					if refusal := acpRefusal(op.Code, op.Detail); refusal != nil {
						return s, false, refusal
					}
				}
			}
			return s, false, nil
		}
		if s.State != terminalproto.Creating {
			b.auditYoloLaunch(uid, agent, in, s)
		}
		return s, false, nil
	}
	limit := callTimeout
	if in.Structured {
		// The connector probes the version and opens an ACP session before it
		// answers; that is slower than a tmux create but bounded by its own
		// 60-second start context: load replay can be longer than a new chat.
		limit = 60 * time.Second
	}
	if worktreeRequested(in) {
		limit = WorktreeCallTimeout
	}
	// The project id is the controller's own record, never the machine's.
	wire := in
	wire.ProjectID = ""
	p.beginCreate(request, s.ID)
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: request, SessionID: s.ID, Body: wire}, limit)
	if err != nil {
		// Nothing started, so the create is closed as any refused one is and not left open until the next reconcile.
		var refused terminalproto.ResultCode
		switch {
		case errors.Is(err, ErrLocked):
			refused = terminalproto.Locked
		case errors.Is(err, ErrNoRoom):
			refused = terminalproto.Unavailable
		}
		if refused != "" {
			if failErr := b.st.FailTerminalCreateFor(uid, agent, request, p.Generation, refused); failErr != nil {
				log.Printf("terminal: could not fail the refused create %s: %v", request, failErr)
			}
		}
		var lost errReplyLost
		if !errors.As(err, &lost) {
			p.settleCreate(request) // never sent, or answered for another session
		}
		return s, false, err
	}
	defer p.settleCreate(request)
	var refusal error
	if state, ok := reply.Body.(*terminalproto.SessionChanged); ok {
		code := state.ExitCode
		if code == nil && state.ExitStatus != nil {
			code = state.ExitStatus
		}
		err = b.observe(p, uid, agent, s.ID, p.Generation, state.State, code)
		hasActivity := state.ActivityAt > 0 || state.BellAt > 0
		hasOutcome := state.ExitStatus != nil || b.peerSupportsAttention(uid, agent)
		signal := hasActivity || hasOutcome
		if err == nil && signal {
			_ = b.st.ObserveTerminalAttentionFor(uid, agent, s.ID, p.Generation, state.ActivityAt, state.BellAt)
		}
		if err == nil && state.ACPSessionID != "" {
			err = b.st.RecordTerminalACPSessionFor(uid, agent, s.ID, state.ACPSessionID)
		}
		if err == nil && in.Structured {
			// A chat starts in the first mode its descriptor lists; the machine refuses
			// to open it in any other.
			if mode := b.startAgentMode(uid, agent, in.Tool); mode != "" {
				_ = b.st.RecordTerminalAgentModeFor(uid, s.ID, mode)
			}
		}
		recordWorktree := err == nil && worktreeRequested(in)
		if recordWorktree && b.recordWorktree(uid, agent, s.ID, state) != nil {
			// The agent started, but the machine's report of where does not
			// match this run; nothing is recorded.
			refusal = ErrWorktreeMismatch
		}
	} else if r, ok := reply.Body.(*terminalproto.Result); ok && rejectedTerminalResult(r) {
		err = b.st.FailTerminalCreateWithResultFor(uid, agent, request, p.Generation, *r)
		switch r.Code {
		case terminalproto.LaunchOptionUnsupported:
			refusal = b.machineRefusedOption(uid, agent)
		case terminalproto.YoloRefused:
			refusal = ErrYoloRefused
		case terminalproto.LaunchFailed:
			refusal = ErrLaunchFailed
			if r.Detail == terminalproto.FolderGone {
				refusal = ErrFolderGone
			}
		case terminalproto.WorktreeRefused:
			refusal = &WorktreeError{Reason: r.Reason, Detail: r.Detail, Base: in.Base}
		case terminalproto.Capacity:
			// The machine is at its cap of live sessions, terminals and
			// chats together: said as the limit, not as a start that failed.
			refusal = store.ErrTerminalCapacity
		default:
			refusal = acpRefusal(r.Code, r.Detail)
		}
		if why := b.varsRefusal(uid, agent, in.Vars, r.Code, r.Detail); why != nil {
			refusal = why
		}
	} else {
		err = ErrOffline
	}
	if err != nil {
		return s, false, err
	}
	s, err = b.st.TerminalSessionFor(uid, s.ID)
	if err != nil {
		return s, false, err
	}
	if s.State != terminalproto.Creating && s.State != terminalproto.Lost {
		// A worktree-report mismatch still means the agent started; the audit
		// records the launch before the refusal is propagated.
		b.auditYoloLaunch(uid, agent, in, s)
	}
	started := s.State != terminalproto.Creating && s.State != terminalproto.Lost
	if refusal != nil {
		return s, started, refusal
	}
	return s, started, nil
}
func (p *Peer) end(ctx context.Context, session, request string, forgetDesk ...bool) error {
	k := endKey{uid: p.key.uid, agent: p.key.agent, session: session}
	p.b.mu.Lock()
	_, forget := p.b.forgetDesk[k]
	p.b.mu.Unlock()
	forget = forget || len(forgetDesk) > 0 && forgetDesk[0]
	// ForgetDesk reaches only a machine that negotiated desk-shell-v1; an
	// older one's strict decoder would refuse the whole end.
	if forget {
		caps, err := p.b.st.RemoteCapabilitiesFor(p.key.uid, p.key.agent)
		forget = err == nil && caps.Capabilities.DeskShell
	}
	reply, err := p.call(ctx, terminalproto.Message{RequestID: request, SessionID: session, Body: terminalproto.End{ForgetDesk: forget}})
	if err != nil {
		return err
	}
	// Any answer means the machine heard this end, so the mark has done its
	// work whatever the answer says.
	p.b.dropForgetDesk(k)
	switch body := reply.Body.(type) {
	case *terminalproto.SessionChanged:
		return p.b.observe(p, p.key.uid, p.key.agent, session, p.Generation, body.State, body.ExitCode)
	case *terminalproto.Result:
		if body.Code == terminalproto.NotFound {
			// The machine answers NotFound only when its registry no longer
			// holds this session. That is a final answer, not a lost one:
			// settle the row instead of waiting for a reconnect forever.
			return p.b.observe(p, p.key.uid, p.key.agent, session, p.Generation, terminalproto.Lost, nil)
		}
	}
	return ErrOffline
}

// dropForgetDesk forgets that an end should remove its desk pane's history:
// the end was answered, or will not be sent again.
func (b *Broker) dropForgetDesk(k endKey) {
	b.mu.Lock()
	delete(b.forgetDesk, k)
	b.mu.Unlock()
}

// IsolationRequiredError refuses an agent that would work in a project's own folder, where the project keeps agents to
// a worktree or a microVM. Nothing was recorded or sent.
// Unread says the rule could not be read, so an earlier start of the same request may exist.
type IsolationRequiredError struct {
	Sentence string
	Unread   bool
}

func (e *IsolationRequiredError) Error() string { return e.Sentence }

// OnSessionStart sets fn to run each reservation of a new session, which it may refuse with an error, so that a start
// and the removal of what it would start in cannot pass each other. Nothing is recorded or sent when it refuses.
func (b *Broker) OnSessionStart(fn func(uid int64, agent, request string, in terminalproto.Create, reserve func()) error) {
	b.mu.Lock()
	b.startGate = fn
	b.mu.Unlock()
}

// OnChatReattach sets fn to be asked before a machine starts a stopped chat's agent again. Its error is the refusal.
func (b *Broker) OnChatReattach(fn func(uid int64, s store.TerminalSession) error) {
	b.mu.Lock()
	b.reattachGate = fn
	b.mu.Unlock()
}

// OnSessionClosed sets fn to hear that a session row reached a closed state.
// fn runs off the observer goroutine and must not block it; the server uses it
// to release a worktree the person asked to remove with the session.
func (b *Broker) OnSessionClosed(fn func(uid int64, agent, session string)) {
	b.mu.Lock()
	b.sessionClosed = fn
	b.mu.Unlock()
}

// OnChatChange sets fn to hear that a chat's state changed and what it is now
// (a state that was stored again unchanged is not told). fn runs on the
// goroutine that stored it and must not block; Gaffer uses it to look at a
// working chat soon instead of at its next timed look.
func (b *Broker) OnChatChange(fn func(uid int64, session, state string)) {
	b.mu.Lock()
	b.chatChanged = fn
	b.mu.Unlock()
}

// OnPeerReady sets fn to hear that a connection finished synchronizing. fn runs
// off the caller's goroutine and must not block it; the server uses it to
// resume cleanups that were waiting for the machine, including after a restart.
func (b *Broker) OnPeerReady(fn func(uid int64, agent string)) {
	b.mu.Lock()
	b.peerReady = fn
	b.mu.Unlock()
}

// OnSessionBase sets fn to hear what a session's worktree started from, as
// that is stored: once for the create that made it, and once for a reply that
// came after its call gave up (the same report again, which the store
// accepts). It runs on the caller's or the peer's observer goroutine and must
// not block it; the server uses it to record the notice, which it does once
// per session however often it is told. The store cannot write that notice
// itself: only the server knows the machine's name.
func (b *Broker) OnSessionBase(fn func(uid int64, agent, session string, base terminalproto.BaseState)) {
	b.mu.Lock()
	b.sessionBase = fn
	b.mu.Unlock()
}

// closedChat reports whether session is a chat recorded as closed. Machines
// report every second, so the row is read only for a chat no queue worker runs for.
func (b *Broker) closedChat(uid int64, session string) bool {
	k := chatKey{uid, session}
	b.mu.Lock()
	idle := b.chats[k] != nil && b.queueWorkers[k] == nil
	b.mu.Unlock()
	if !idle {
		return false
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	return err == nil && s.Structured && s.State.Closed()
}

// observe applies one authenticated state observation. Only a ready peer can
// reach the machine to release a worktree, so a close seen while a connection
// is still synchronizing is left to the peer-ready sweep.
func (b *Broker) observe(p *Peer, uid int64, agent, session string, generation int64, state terminalproto.SessionState, code *int) error {
	reopened := state == terminalproto.Running && b.closedChat(uid, session)
	err := b.st.ObserveTerminalStateFor(uid, agent, session, generation, state, code)
	if err == nil && reopened {
		b.startChatQueue(uid, session)
	}
	if err == nil && state.Closed() {
		// A session that closed has no pending end left to resend; an end
		// in flight already carries what its mark said.
		b.dropForgetDesk(endKey{uid: uid, agent: agent, session: session})
	}
	if err == nil && state.Closed() {
		// A close can archive the session (ended with remove from history and
		// no worktree to release); its transcript goes with it.
		if archived, aerr := b.st.TerminalArchivedFor(uid, session); aerr == nil && archived {
			b.closeChat(uid, session)
		}
	}
	if err == nil && state.Closed() && p.isReady() {
		b.mu.Lock()
		fn := b.sessionClosed
		b.mu.Unlock()
		if fn != nil {
			go fn(uid, agent, session)
		}
	}
	return err
}

// recordLiveDir keeps the live folder a desk-shell-v1 machine reported for a
// session on its record and on the desk pane that holds it. Only a machine
// that negotiated desk-shell-v1 ever sends one; empty means no news. A folder
// that cannot be recorded is dropped: it never costs the machine its link.
func (b *Broker) recordLiveDir(uid int64, agent, session, dir string) {
	if dir == "" {
		return
	}
	_ = b.st.RecordTerminalLiveDirFor(uid, agent, session, dir, time.Now().UnixMilli())
}

func (p *Peer) isReady() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ready
}

func (b *Broker) notifyPeerReady(uid int64, agent string) {
	b.mu.Lock()
	fn := b.peerReady
	b.mu.Unlock()
	if fn != nil {
		go fn(uid, agent)
	}
}

func (b *Broker) End(ctx context.Context, uid int64, session, request string, removeHistory ...bool) (store.TerminalSession, error) {
	return b.end(ctx, uid, session, request, false, removeHistory...)
}

// EndDeskPane is End for the shell of a desk pane that is gone for good (End
// the shell, or a desk deleted with its shells): a machine that negotiated
// desk-shell-v1 also removes that pane's history file. Taking a pane off a
// desk is not this; it keeps the history with the session.
func (b *Broker) EndDeskPane(ctx context.Context, uid int64, session, request string, removeHistory bool) (store.TerminalSession, error) {
	return b.end(ctx, uid, session, request, true, removeHistory)
}

func (b *Broker) end(ctx context.Context, uid int64, session, request string, forgetDesk bool, removeHistory ...bool) (store.TerminalSession, error) {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return s, err
	}
	s, err = b.st.RequestTerminalEndFor(uid, s.AgentID, session, request, removeHistory...)
	if err != nil {
		return s, err
	}
	// A shell that already exited is still sent this end, so the mark is
	// set whatever the session's state; it is kept for a retry or a
	// reconnect's resend and dropped once the end is answered or will not be
	// sent again.
	k := endKey{uid: uid, agent: s.AgentID, session: session}
	b.mu.Lock()
	if forgetDesk {
		b.forgetDesk[k] = struct{}{}
	}
	if v := b.bridges[session]; v != nil {
		v.Close()
	}
	b.mu.Unlock()
	if p, e := b.peer(uid, s.AgentID, false); e == nil {
		if err := p.end(ctx, session, request, forgetDesk); err != nil {
			b.retryEnd(uid, s.AgentID, session, request, p.Generation)
		}
	} else if !s.State.ReservesQuota() {
		// No pending end is left for a reconnect to resend.
		b.dropForgetDesk(k)
	}
	return b.st.TerminalSessionFor(uid, session)
}

// retryEnd keeps trying an end whose answer was lost while the same machine
// stays connected. A reconnect instead dispatches every pending end through
// Synchronize, so this stops when the peer goes away. It never invents a new
// request: the machine sees the original one every time.
func (b *Broker) retryEnd(uid int64, agent, session, request string, generation int64) {
	k := endKey{uid: uid, agent: agent, session: session}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	if _, retrying := b.endRetries[k]; retrying {
		b.mu.Unlock()
		return
	}
	b.endRetries[k] = struct{}{}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		defer func() {
			b.mu.Lock()
			delete(b.endRetries, k)
			b.mu.Unlock()
		}()
		delay := endRetryDelay
		for {
			p, err := b.peer(uid, agent, false)
			if err != nil || p.Generation != generation {
				// The machine is gone; a later connection reconciles the end.
				return
			}
			s, err := b.st.TerminalSessionFor(uid, session)
			if err != nil || !s.State.ReservesQuota() {
				b.dropForgetDesk(k) // settled without this end: never resent
				return
			}
			op, err := b.st.TerminalOperationFor(uid, agent, "end", request)
			if err != nil || op.State != "pending" {
				b.dropForgetDesk(k)
				return
			}
			if err := p.end(context.Background(), session, request); err == nil {
				return
			}
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-p.done:
				timer.Stop()
				return
			case <-b.queueStop:
				timer.Stop()
				return
			}
			if delay < endRetryMax {
				delay *= 2
				if delay > endRetryMax {
					delay = endRetryMax
				}
			}
		}
	}()
}

// maxAccountTickets bounds one account's unused attach tickets.
const maxAccountTickets = 16

// Ticket values are random, short lived, single use, and bound to the exact
// browser login (source is its hash), account, logical session and operation.
func (b *Broker) Ticket(uid int64, source, session string, opts Options) (string, error) {
	if source == "" || !terminalproto.ValidDimensions(opts.Cols, opts.Rows) {
		return "", ErrDenied
	}
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil || s.State != terminalproto.Running {
		return "", ErrDenied
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return "", err
	}
	if s.Structured != opts.NativeView {
		return "", ErrDenied
	}
	if opts.NativeView {
		caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
		if err != nil || caps.Generation != p.Generation || !caps.Capabilities.NativeView {
			return "", ErrDenied
		}
		// What is typed in that view starts a turn that no message of reet's does.
		if err := b.settleYoloRecheck(context.Background(), uid, session, viewNotOpened); err != nil {
			return "", err
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if v := b.bridges[session]; v != nil && !opts.Takeover {
		select {
		case <-v.ctx.Done():
		default:
			return "", ErrConflict
		}
	}
	for id, t := range b.tickets {
		if !now.Before(t.expires) {
			delete(b.tickets, id)
		}
	}
	// A newer ticket for the same login and session replaces the unused one,
	// and one account holds only its share of the outstanding tickets.
	held := 0
	for id, t := range b.tickets {
		if t.uid != uid {
			continue
		}
		if t.source == source && t.session == session {
			delete(b.tickets, id)
			continue
		}
		held++
	}
	if b.closed || len(b.tickets) >= 1024 || held >= maxAccountTickets {
		return "", ErrOffline
	}
	id := ID()
	b.tickets[id] = ticket{uid: uid, source: source, session: session, agent: s.AgentID, attachment: ID(), generation: p.Generation, opts: opts, expires: now.Add(30 * time.Second)}
	return id, nil
}
func rejectedTerminalResult(r *terminalproto.Result) bool {
	return r.Code != terminalproto.OK && r.Code != terminalproto.Unavailable
}

func (b *Broker) consume(id string, uid int64, source string) (ticket, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tickets[id]
	delete(b.tickets, id)
	valid := ok && t.uid == uid && t.source == source
	if !valid || !time.Now().Before(t.expires) {
		return ticket{}, ErrTicket
	}
	return t, nil
}

func (p *Peer) expect(session, attachment, operation string) (terminalproto.StreamHello, *expected, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.streams) >= 16 || p.next >= terminalproto.MaxCounter {
		return terminalproto.StreamHello{}, nil, ErrConflict
	}
	p.next++
	h := terminalproto.StreamHello{Version: terminalproto.Version, RequestID: ID(), SessionID: session, AttachmentID: attachment, Generation: p.Generation, AttachmentGeneration: p.next, Token: ID(), Operation: operation}
	e := &expected{hello: h, conn: make(chan *websocket.Conn, 1), expires: time.Now().Add(10 * time.Second), done: make(chan struct{})}
	p.streams[h.RequestID] = e
	return h, e, nil
}
func (p *Peer) forget(h terminalproto.StreamHello) {
	p.mu.Lock()
	delete(p.streams, h.RequestID)
	p.mu.Unlock()
}
func (b *Broker) Bind(ctx context.Context, uid int64, agent string, h terminalproto.StreamHello, c *websocket.Conn) error {
	if h.Validate() != nil {
		return ErrDenied
	}
	p, err := b.peer(uid, agent, false)
	if err != nil {
		return err
	}
	p.mu.Lock()
	e := p.streams[h.RequestID]
	valid := e != nil && e.hello == h && time.Now().Before(e.expires)
	if !valid {
		p.mu.Unlock()
		return ErrDenied
	}
	delete(p.streams, h.RequestID)
	e.conn <- c
	p.mu.Unlock()
	select {
	case <-e.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return ErrOffline
	}
}

// recordWorktree stores where the machine made a session's worktree, from a
// worktree create's reply. It answers ErrInvalid when the report does not
// match the session's own run (the folder must be that run's folder under
// ~/.reet/worktrees); a second, different report is a conflict and dropped.
// What the worktree started from is stored with it, best effort: the agent is
// already running, so an unusable or late base report is dropped rather than
// failing a launch that happened.
func (b *Broker) recordWorktree(uid int64, agent, session string, s *terminalproto.SessionChanged) error {
	if s.WorktreePath == "" {
		return nil
	}
	err := b.st.RecordTerminalWorktreeFor(uid, agent, session, s.WorktreePath, s.WorktreeRepo)
	if errors.Is(err, terminalproto.ErrInvalid) {
		return err
	}
	if err == nil && s.Base != nil {
		if b.st.RecordTerminalBaseFor(uid, agent, session, *s.Base) == nil {
			// Stored (or the same report again): the one place every start
			// path reaches, so the notice is recorded from here alone.
			b.mu.Lock()
			fn := b.sessionBase
			b.mu.Unlock()
			if fn != nil {
				fn(uid, agent, session, *s.Base)
			}
		}
	}
	return nil
}

// startAgentMode is the mode a new chat of this tool opens in: the first mode its
// descriptor lists, or "" when the agent offers no mode switch.
func (b *Broker) startAgentMode(uid int64, agent, tool string) string {
	caps, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil {
		return ""
	}
	chat, ok := caps.Capabilities.ChatAgent(tool)
	valid := ok && caps.Capabilities.ACPAgentMode && len(chat.Modes) > 0
	if !valid {
		return ""
	}
	return chat.Modes[0]
}
