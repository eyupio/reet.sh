//go:build linux || darwin

package acpagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// NativeTerminalSpec is connector-local. A terminal UI is a disposable client
// of this agent's authenticated loopback service, never a second agent worker.
// None of these fields is serialised or accepted from a controller.
type NativeTerminalSpec struct {
	Binary, Dir string
	Args, Env   []string
	Done        <-chan struct{}
}

type nativeOwnPrompt struct {
	text string
	at   int64
}
type nativeView struct {
	address, password, binary, dir string
	// version is the one reviewed version this session was offered the view on.
	version string
	env     []string
	client  *http.Client
	ctx     context.Context
	cancel  context.CancelFunc
	ready   atomic.Bool
	mu      sync.Mutex
	next    uint64
	own     map[uint64]nativeOwnPrompt
	// Only the observer goroutine touches the bounded native-message ledger.
	seen              map[string]bool
	since             int64  // when the oldest seeded message was written
	assistant         string // the reply being written; its parts are never a person's message
	order             []string
	permissions       map[string]string
	permissionReplies map[string]string
	permissionRetired map[string]bool
	retiredOrder      []string
}

// The first adapter is deliberately pinned to the native service/TUI contract
// exercised by the runtime probe. A newer ACP adapter can still work as chat
// without being advertised as a verified native terminal.
// A version is listed only after the shared-native-view workflow passed on it.
// The reason in internal/terminalbroker/native_view.go names these versions; change both together.
var nativeOpenCodeVersions = []string{"1.19.5", "1.19.6"}

func prepareNativeView(opts Options, version, binary, password string) (*nativeView, []string) {
	if !opts.NativeTerminal || opts.Agent.Key != "opencode" || !slices.Contains(nativeOpenCodeVersions, version) {
		return nil, nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	v := &nativeView{version: version, address: "http://127.0.0.1:" + strconv.Itoa(port), password: password, binary: binary, dir: opts.Dir,
		env: agentEnvironment(opts.Agent, opts.Home, opts.BaseEnv, LaunchEnv{Model: opts.Model, Password: password}), ctx: ctx, cancel: cancel,
		own: map[uint64]nativeOwnPrompt{}, seen: map[string]bool{}, permissions: map[string]string{}, permissionReplies: map[string]string{},
		client: &http.Client{Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	// Global user configuration must not turn this private service into a LAN listener.
	return v, []string{"--hostname", "127.0.0.1", "--port", strconv.Itoa(port), "--mdns=false"}
}

func (v *nativeView) request(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.address+path, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("opencode", v.password)
	return v.client.Do(req)
}
func (v *nativeView) json(path string, out any) error {
	ctx, cancel := context.WithTimeout(v.ctx, 3*time.Second)
	defer cancel()
	response, err := v.request(ctx, path)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("native session unavailable")
	}
	return json.NewDecoder(io.LimitReader(response.Body, nativeReadLimit)).Decode(out)
}

// A message holds every file its tools wrote and the diff of each, so a few
// from a long chat come to many megabytes.
// shortcut: a sweep over 64 MiB fails and is tried again each second; decode it message by message if chats get there.
const (
	nativeReadLimit = 64 << 20
	nativeRecent    = 32
)

func (v *nativeView) recent(session string) ([]nativeMessage, error) {
	var messages []nativeMessage
	err := v.json("/session/"+url.PathEscape(session)+"/message?limit="+strconv.Itoa(nativeRecent), &messages)
	return messages, err
}

func (s *Session) startNativeView() {
	v := s.native
	if v == nil {
		return
	}
	// A startup refusal degrades only the optional view, never the existing chat.
	var health struct {
		Healthy bool   `json:"healthy"`
		Version string `json:"version"`
	}
	if v.json("/global/health", &health) != nil || !health.Healthy || health.Version != v.version {
		v.cancel()
		return
	}
	if err := v.seed(s.SessionID()); err != nil {
		v.cancel()
		return
	}
	response, err := v.request(v.ctx, "/event")
	if err != nil {
		v.cancel()
		return
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		v.cancel()
		return
	}
	if err := v.reconcile(s); err != nil {
		// Nothing will watch this session, so nothing could end a busy status.
		s.nativeStatus(false)
		response.Body.Close()
		v.cancel()
		return
	}
	v.ready.Store(true)
	go func() { <-s.Done(); v.ready.Store(false); v.cancel(); v.client.CloseIdleConnections() }()
	go v.observe(s, response)
	go v.watchStatus(s)
}

// nativeStatusPoll bounds how long a status the event stream dropped can leave a
// chat looking busy. The stream is the fast path; this snapshot is the backstop,
// so a late or lost idle cannot wedge the message queue behind a turn that has
// already ended.
var nativeStatusPoll = 5 * time.Second

// watchStatus re-reads the service's current status while this view believes a
// native turn is running. A busy event that lands after the turn's idle (or an
// idle the stream never delivered) would otherwise keep Working true, and a
// queued message would wait behind a turn nobody is running. It does not wait
// for the stream: a stream that is down is when the idle is missed.
func (v *nativeView) watchStatus(s *Session) {
	ticker := time.NewTicker(nativeStatusPoll)
	defer ticker.Stop()
	for {
		select {
		case <-v.ctx.Done():
			return
		case <-ticker.C:
		}
		s.turnMu.Lock()
		busy := s.nativeBusy
		s.turnMu.Unlock()
		if !busy {
			continue
		}
		_ = v.reconcileStatus(s)
	}
}

func (s *Session) NativeTerminal() (NativeTerminalSpec, bool) {
	v := s.native
	if v == nil || !v.ready.Load() {
		return NativeTerminalSpec{}, false
	}
	select {
	case <-s.Done():
		return NativeTerminalSpec{}, false
	default:
	}
	return NativeTerminalSpec{Binary: v.binary, Dir: v.dir, Args: []string{"attach", v.address, "--session", s.SessionID(), "--dir", v.dir},
		Env: append(append([]string{}, v.env...), "TERM=xterm-256color", "COLORTERM=truecolor"), Done: s.Done()}, true
}

func (v *nativeView) remember(id string) bool {
	if id == "" || v.seen[id] {
		return false
	}
	v.seen[id] = true
	v.order = append(v.order, id)
	if len(v.order) > 512 {
		delete(v.seen, v.order[0])
		v.order = v.order[1:]
	}
	return true
}

type nativeMessage struct {
	Info struct {
		ID, Role, SessionID string
		Time                struct{ Created int64 }
	} `json:"info"`
	Parts []struct {
		Type, Text         string
		Synthetic, Ignored bool
	} `json:"parts"`
}

func (v *nativeView) seed(session string) error {
	messages, err := v.recent(session)
	if err != nil {
		return err
	}
	for i, message := range messages {
		if i == 0 || message.Info.Time.Created < v.since {
			v.since = message.Info.Time.Created
		}
		if message.Info.Role == "user" {
			v.remember(message.Info.ID)
		}
	}
	return nil
}

const nativePromptLimit = 128
const nativePromptMaxAge = 5 * time.Minute

// Called under mu on insertion and matching, even if no native messages arrive.
func (v *nativeView) pruneOwn(now int64) {
	for id, prompt := range v.own {
		if now-prompt.at > nativePromptMaxAge.Milliseconds() {
			delete(v.own, id)
		}
	}
	for len(v.own) > nativePromptLimit {
		var oldest uint64
		for id := range v.own {
			if oldest == 0 || id < oldest {
				oldest = id
			}
		}
		delete(v.own, oldest)
	}
}

func (v *nativeView) expectUser(text string) func(error) {
	v.mu.Lock()
	v.pruneOwn(time.Now().UnixMilli())
	v.next++
	id := v.next
	v.own[id] = nativeOwnPrompt{text: text, at: time.Now().UnixMilli()}
	v.pruneOwn(time.Now().UnixMilli())
	v.mu.Unlock()
	return func(err error) {
		if err != nil {
			v.mu.Lock()
			delete(v.own, id)
			v.mu.Unlock()
		}
	}
}
func (v *nativeView) user(s *Session, id string) {
	if id == "" || v.seen[id] {
		return
	}
	var message nativeMessage
	if v.json("/session/"+url.PathEscape(s.SessionID())+"/message/"+url.PathEscape(id), &message) != nil || message.Info.Role != "user" || message.Info.SessionID != s.SessionID() {
		return
	}
	var texts []string
	for _, part := range message.Parts {
		if part.Type == "text" && !part.Synthetic && !part.Ignored {
			texts = append(texts, part.Text)
		}
	}
	text := strings.Join(texts, "\n")
	if text == "" || !v.remember(id) {
		return
	}
	v.mu.Lock()
	v.pruneOwn(time.Now().UnixMilli())
	own := false
	for key, prompt := range v.own {
		if message.Info.Time.Created >= prompt.at-1000 && prompt.text == text {
			own = true
			delete(v.own, key)
			break
		}
	}
	v.mu.Unlock()
	if !own {
		s.emit(Event{Kind: "user", Text: cutUTF8(text, 8<<10)})
	}
}

// readNativeStatus is the service's current busy state. A snapshot that cannot
// be read invents no state: a failed read never makes a running turn look idle.
func (v *nativeView) readNativeStatus(s *Session) (bool, error) {
	var statuses map[string]struct {
		Type string `json:"type"`
	}
	if err := v.json("/session/status", &statuses); err != nil {
		return false, err
	}
	if statuses == nil {
		return false, errors.New("missing native session status")
	}
	status, present := statuses[s.SessionID()]
	if present && status.Type != "idle" && status.Type != "busy" && status.Type != "retry" {
		return false, errors.New("unknown native session status")
	}
	return present && status.Type != "idle", nil
}

// reconcileStatus is the status-only backstop the watcher uses: no message
// sweep, so it is cheap enough to poll while the view stays connected. It only
// ends a turn, and only the one that was running when it asked: by the time the
// answer is here the stream may have ended that turn, or begun the next.
func (v *nativeView) reconcileStatus(s *Session) error {
	s.turnMu.Lock()
	epoch := s.nativeEpoch
	s.turnMu.Unlock()
	busy, err := v.readNativeStatus(s)
	if err != nil {
		return err
	}
	s.turnMu.Lock()
	same := s.nativeEpoch == epoch
	s.turnMu.Unlock()
	if !busy && same {
		s.nativeStatus(false)
	}
	return nil
}

// Read current state after subscribing: an idle event may have been missed
// during the gap. A failed snapshot must not invent an idle state.
func (v *nativeView) reconcile(s *Session) error {
	busy, err := v.readNativeStatus(s)
	if err != nil {
		return err
	}
	messages, err := v.recent(s.SessionID())
	for _, message := range messages {
		// An undo removes messages, and the same number then reaches further back.
		if message.Info.Role == "user" && message.Info.Time.Created >= v.since {
			v.user(s, message.Info.ID)
		}
	}
	// Apply the snapshot after the sweep: a user message typed in the native
	// TUI starts its turn, and this status is what actually ended it. A sweep
	// that failed does not make the status any less true.
	s.nativeStatus(busy)
	return err
}

func (v *nativeView) observe(s *Session, initial *http.Response) {
	defer v.ready.Store(false)
	for v.ctx.Err() == nil {
		v.consume(s, initial)
		initial = nil
		v.ready.Store(false)
		for v.ctx.Err() == nil {
			timer := time.NewTimer(time.Second)
			select {
			case <-v.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			response, err := v.request(v.ctx, "/event")
			if err != nil {
				continue
			}
			if response.StatusCode != http.StatusOK {
				response.Body.Close()
				continue
			}
			if v.reconcile(s) != nil {
				response.Body.Close()
				continue
			}
			initial = response
			v.ready.Store(true)
			break
		}
	}
}
func (v *nativeView) consume(s *Session, response *http.Response) {
	if response == nil {
		var err error
		response, err = v.request(v.ctx, "/event")
		if err != nil {
			return
		}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return
	}
	scanner := bufio.NewScanner(response.Body)
	// An edit's event carries the whole file and its diff.
	scanner.Buffer(make([]byte, 4096), maxLineBytes)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var event struct {
			Type       string          `json:"type"`
			Properties json.RawMessage `json:"properties"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event) != nil {
			continue
		}
		var p struct {
			SessionID string `json:"sessionID"`
			Status    struct {
				Type string `json:"type"`
			} `json:"status"`
			Info                 struct{ ID, Role, SessionID string }  `json:"info"`
			Part                 struct{ MessageID, SessionID string } `json:"part"`
			ID, RequestID, Reply string
			Tool                 struct {
				CallID string `json:"callID"`
			} `json:"tool"`
		}
		if json.Unmarshal(event.Properties, &p) != nil {
			continue
		}
		switch event.Type {
		case "session.status":
			if p.SessionID == s.SessionID() {
				busy := p.Status.Type != "idle"
				if busy && !s.Working() {
					// Events are read behind the agent, so this one may belong to a
					// turn that has already been answered. The service knows.
					if now, err := v.readNativeStatus(s); err == nil {
						busy = now
					}
				}
				s.nativeStatus(busy)
			}
		case "message.updated":
			if p.Info.SessionID == s.SessionID() {
				if p.Info.Role == "user" {
					v.user(s, p.Info.ID)
				} else {
					v.assistant = p.Info.ID
				}
			}
		case "message.part.updated":
			if p.Part.SessionID == s.SessionID() && p.Part.MessageID != v.assistant {
				v.user(s, p.Part.MessageID)
			}
		case "permission.asked":
			if p.SessionID == s.SessionID() {
				v.permissionAsked(p.ID, p.Tool.CallID)
			}
		case "permission.replied":
			if p.SessionID == s.SessionID() {
				if tool := v.permissionReplied(p.RequestID, p.Reply); tool != "" {
					s.nativePermissionReply(tool, p.Reply)
				}
			}
		}
	}
}

// A permission RPC can beat the native busy event. Admit that race only when
// the local service still owns this exact pending tool request. A late RPC by
// itself must never resurrect an idle or cancelled turn.
func (v *nativeView) confirmPermissionTurn(s *Session, tool string) {
	if tool == "" {
		return
	}
	s.turnMu.Lock()
	epoch := s.nativeEpoch
	cancelled := s.nativeCancelled || s.forceClosing || s.working && s.cancelledSeq == s.turnSeq
	s.turnMu.Unlock()
	if cancelled {
		return
	}
	v.mu.Lock()
	retired := v.permissionRetired[tool]
	v.mu.Unlock()
	if retired {
		return
	}
	var pending []struct {
		SessionID string `json:"sessionID"`
		Tool      struct {
			CallID string `json:"callID"`
		} `json:"tool"`
	}
	if v.json("/permission", &pending) != nil {
		return
	}
	found := false
	for _, request := range pending {
		if request.SessionID == s.SessionID() && request.Tool.CallID == tool {
			found = true
			break
		}
	}
	if !found {
		return
	}
	s.turnMu.Lock()
	admitted := s.nativeEpoch == epoch && !s.nativeCancelled && !s.forceClosing && !s.working
	if admitted && !s.nativeBusy {
		s.nativeBusy = true
		s.nativeEpoch++
	}
	s.turnMu.Unlock()
	if admitted {
		s.emit(Event{Kind: "status", State: "working"})
	}
}

// Native request IDs own replies. Unknown, replayed or already retired
// requests cannot grant consent to a later ACP card with a matching tool ID.
func (v *nativeView) permissionAsked(id, tool string) {
	if id == "" || tool == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.permissionRetired[tool] || len(v.permissions) >= 128 {
		return
	}
	if v.permissions == nil {
		v.permissions = map[string]string{}
	}
	v.permissions[id] = tool
}
func (v *nativeView) permissionReplied(id, reply string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	tool := v.permissions[id]
	delete(v.permissions, id)
	if tool == "" || v.permissionRetired[tool] {
		return ""
	}
	if v.permissionReplies == nil {
		v.permissionReplies = map[string]string{}
	}
	if len(v.permissionReplies) < 128 {
		v.permissionReplies[tool] = reply
	}
	return tool
}
func (v *nativeView) takePermissionReply(tool string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	reply := v.permissionReplies[tool]
	delete(v.permissionReplies, tool)
	if v.permissionRetired[tool] {
		return ""
	}
	return reply
}
func (v *nativeView) retirePermission(tool string) {
	if tool == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.permissionReplies, tool)
	for id, owner := range v.permissions {
		if owner == tool {
			delete(v.permissions, id)
		}
	}
	if v.permissionRetired == nil {
		v.permissionRetired = map[string]bool{}
	}
	if !v.permissionRetired[tool] {
		v.permissionRetired[tool] = true
		v.retiredOrder = append(v.retiredOrder, tool)
	}
	if len(v.retiredOrder) > 512 {
		delete(v.permissionRetired, v.retiredOrder[0])
		v.retiredOrder = v.retiredOrder[1:]
	}
}

func (s *Session) nativeStatus(busy bool) {
	s.turnMu.Lock()
	changed := s.nativeBusy != busy
	own := s.working
	if changed {
		s.nativeCancelled = false
		if busy {
			s.nativeEpoch++
		}
	}
	s.nativeBusy = busy
	s.turnMu.Unlock()
	if !changed || own {
		return
	}
	state := "idle"
	if busy {
		state = "working"
	}
	s.emit(Event{Kind: "status", State: state})
}

// A terminal can answer the same permission as its chat card. Retire the card
// when native evidence says the request was answered; never infer consent from output.
func (s *Session) nativePermissionReply(request, decision string) {
	s.mu.Lock()
	var ids []string
	for id, pending := range s.pending {
		if pending.toolID == request && request != "" {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	for _, id := range ids {
		choice := "reject"
		if decision == "once" || decision == "always" {
			choice = "once"
		}
		_ = s.resolve(id, choice, "")
	}
}

// Stop has the same bounded recovery when a turn was started in the native UI.
// The epoch prevents a delayed stop from terminating a later turn.
func (s *Session) armNativeStop(epoch uint64) {
	go func() {
		timer := time.NewTimer(s.opts.forceStopGrace())
		defer timer.Stop()
		select {
		case <-s.Done():
			return
		case <-timer.C:
		}
		if s.native != nil {
			// Ask before ending the chat: only the idle may have been missed.
			_ = s.native.reconcileStatus(s)
		}
		s.turnMu.Lock()
		stuck := s.nativeBusy && s.nativeEpoch == epoch && s.nativeCancelled
		s.turnMu.Unlock()
		if stuck {
			s.emit(Event{Kind: "notice", Bad: true, Text: "The agent did not confirm stopping, so this chat was ended."})
			s.Close()
		}
	}()
}
