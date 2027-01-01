package agenthealth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/eyupio/reet.sh/internal/privateconn"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	defaultBootstrapTimeout = 20 * time.Second
	defaultReportInterval   = 30 * time.Second
	defaultCollectTimeout   = 3 * time.Second
	defaultBackoffMin       = time.Second
	defaultBackoffMax       = 15 * time.Second
	// controlReadTimeout is the agent's liveness deadline: a control
	// connection that delivers nothing for this long is treated as dead. The
	// controller's own read limit is five minutes and its health probe is sent
	// every 30 seconds, so this fires only when a connection has genuinely
	// stopped delivering, and it fires long before the controller gives up.
	controlReadTimeout = 90 * time.Second
	// controlWriteTimeout bounds one control message write. A write that cannot
	// complete means the socket is no longer draining, which is itself proof of
	// a dead connection. This is the previous per-write timeout, kept so a
	// congested link is not newly treated as dead.
	controlWriteTimeout = 5 * time.Second
	// handshakeTimeout bounds the handshake write and the read of its
	// acknowledgement together. Five seconds each turned a briefly busy
	// controller into a dropped connection.
	handshakeTimeout = 15 * time.Second
	// stableSession is how long a connection must stay up before its loss stops
	// multiplying the retry delay. A handshake that succeeds and is torn down
	// immediately (a flapping link) is not evidence that the link is healthy,
	// so it keeps backing off instead of reconnecting once a second forever.
	stableSession = 30 * time.Second
)

// AgentConfig is the installed agent's private monitoring configuration. Health
// reporting is independent of terminal opt-in.
type AgentConfig struct {
	commandHistory     bool
	launch             bool
	resume             bool
	agentsV2           bool
	antigravity        bool
	antigravityACP     bool
	copilot            bool
	effortLevels       bool
	terminalProvider   bool
	worktree           bool
	browse             bool
	branches           bool
	branchPrune        bool
	branchSync         bool
	baseFresh          bool
	repoClone          bool
	repoCloneRemove    bool
	repoCloneFetch     bool
	repoCloneDetail    bool
	repoList           bool
	repoIssues         bool
	agentAccounts      bool
	accountIdentity    bool
	ollamaAccount      bool
	browseAllowed      bool
	clipboard          bool
	clipboardAllowed   bool
	uploads            bool
	uploadsAllowed     bool
	models             bool
	modelsRefresh      bool
	modelsDetail       bool
	modelsAllowed      bool
	software           bool
	softwareApply      bool
	diskCleanup        bool
	setupRead          bool
	setupApply         bool
	setupRollback      bool
	mirrorFirst        bool
	yoloAllowed        bool
	acpAgents          bool
	acp                bool
	acpWorktree        bool
	acpHistory         bool
	acpModel           bool
	acpLiveControls    bool
	acpStartOptions    bool
	acpProvider        bool
	acpProviderKeep    bool
	acpUsageV2         bool
	acpCommands        bool
	acpPreviews        bool
	acpToolDetails     bool
	acpModelCatalogue  bool
	acpUsage           bool
	acpBackground      bool
	acpRequestAge      bool
	acpAgentMode       bool
	acpAgentOptions    bool
	acpImages          bool
	acpLongPrompt      bool
	acpApproval        bool
	sessionMCP         bool
	sessionMode        bool
	sessionModeAgents  bool
	sessionModeEffort  bool
	nativeView         bool
	chatReattach       bool
	chatReattachDetail bool
	acpAgentReattach   bool
	chatGate           bool
	acpQuestion        bool
	inspect            bool
	inspectRequired    bool
	inspectPull        bool
	inspectFollow      bool
	terminalCommand    bool
	shellDir           bool
	with               bool
	deskShell          bool
	paneLog            bool
	terminalQuestion   bool
	attention          bool
	progress           bool
	// machineLock is machine-lock-v1 negotiated; locked is the lock as last
	// read, for capabilities. chatsHeld is set once a chat event was held
	// back because the machine was locked.
	machineLock bool
	// vmHost is vm-host-v1 negotiated; vmHostNow is the report as last read.
	vmHost    bool
	vmHostNow *terminalproto.VMHost
	// vmMake is vm-make-v1 negotiated.
	vmMake bool
	// vmEnd is vm-end-v1 negotiated.
	vmEnd bool
	// vmAgain is vm-again-v1 negotiated.
	vmAgain bool
	// vmOnly is vm-only-v1 negotiated.
	vmOnly bool
	// vmCopy is vm-copy-v1 negotiated.
	vmCopy bool
	// vmAgents is vm-agents-v1 negotiated.
	vmAgents bool
	// vmLimits is vm-limits-v1 negotiated.
	vmLimits bool
	// projectVars is project-vars-v1 negotiated.
	projectVars bool
	// projectVarsStart is project-vars-start-v1 negotiated.
	projectVarsStart bool
	// projectVarsVM is project-vars-vm-v1 negotiated.
	projectVarsVM bool
	sharedVMVars  bool
	// projectWork is project-work-v1 negotiated by a machine whose terminal control merges work (ProjectWork).
	projectWork bool
	// reconcilePartial is reconcile-partial-v1 negotiated.
	reconcilePartial bool
	locked           bool
	lockedAt         int64
	chatsHeld        *atomic.Bool
	OnConnection     func(bool)
	// OnError receives why the private connection is down, and "" once it is up.
	OnError           func(string)
	TerminalSession   TerminalFactory
	control           func(context.Context, terminalproto.Message) error
	ServerURL         string
	Token             string
	AgentID           string
	Secret            string
	Version           string
	InstanceID        string
	Home              string
	DataDir           string
	filesystemHealth  bool
	filesystemTargets *atomic.Pointer[[]terminalproto.FilesystemTarget]
	TerminalEnabled   bool
	TerminalReadiness terminalproto.Readiness
	// Consent is polled for local terminal opt-in and readiness changes.
	Consent func() (enabled bool, readiness terminalproto.Readiness, err error)
	// LaunchTools lists the agent CLIs this connector can start, from its
	// built-in presets. Nil means the connector cannot start agents.
	LaunchTools func() []string
	// Software reports installation evidence for agent CLIs on this machine.
	// It is a read-only observation; nil reports none.
	Software func() []terminalproto.SoftwareEntry
	// StructuredAgents observes installed adapter support without starting a chat.
	StructuredAgents func() []terminalproto.ACPAgent
	// GitAvailable reports whether git is on this connector's PATH, for run
	// worktrees. Nil means the connector cannot make worktrees.
	GitAvailable func() bool
	// GHAvailable reports whether gh is on this connector's PATH at an
	// absolute path, for cloning GitHub repositories. Nil means the connector
	// cannot clone.
	GHAvailable func() bool
	// BrowseAllowed re-reads the machine's local folder-browse switch
	// (reet terminal browse on|off). It is polled with Consent. Nil means
	// browsing is refused.
	BrowseAllowed func() bool
	// ClipboardAllowed re-reads the machine's local clipboard switch
	// (reet terminal clipboard on|off). It is polled with Consent. Nil means
	// forwarding is refused.
	ClipboardAllowed func() bool
	// UploadsAllowed re-reads the machine's local image-upload switch
	// (reet terminal uploads on|off). It is polled with Consent. Nil means
	// uploads are refused.
	UploadsAllowed func() bool
	// ModelsAllowed re-reads the machine's local model-listing switch
	// (reet terminal models on|off). It is polled with Consent. Nil means
	// model listing is refused.
	ModelsAllowed func() bool
	// YoloAllowed re-reads the machine's local YOLO switch
	// (reet terminal yolo on|off). It is polled with Consent. Nil means YOLO
	// is refused.
	YoloAllowed func() bool
	// TerminalAllowed re-reads the local terminal opt-in alone (the
	// enrollment is still this one and terminal access is on), without
	// probing readiness. Browse and branches requests are gated on it; nil
	// refuses them.
	TerminalAllowed func() bool
	// Locked re-reads the machine's local lock (reet agent lock). While it
	// reports true only the lock's allow-list is served. Nil means unlocked.
	Locked func() bool
	// LockedAt re-reads when the lock went on, in Unix seconds. Nil sends none.
	LockedAt func() int64
	// VMHost re-reads what the machine says about hosting VMs
	// (reet agent vm status). It is polled with Consent, so it must not wait
	// on anything slow. Nil, or a nil report, sends none.
	VMHost func() *terminalproto.VMHost
	// ProjectWork says the terminal control merges or discards work a VM brought back beside a folder.
	ProjectWork bool

	Collector        Collector
	HTTPClient       *http.Client
	Logf             func(format string, args ...any)
	BootstrapTimeout time.Duration
	ReportInterval   time.Duration
	CollectTimeout   time.Duration
	BackoffMin       time.Duration
	BackoffMax       time.Duration
	ConsentInterval  time.Duration
	// ReadTimeout is the longest silence tolerated on a live control
	// connection before it is treated as dead. Zero means controlReadTimeout.
	ReadTimeout time.Duration
	// StableSession is how long a connection must stay up before its loss stops
	// multiplying the retry delay. Zero means stableSession.
	StableSession time.Duration
}

// TerminalFactory is given only the authenticated private client's HTTP
// transport. Its returned cleanup must cancel and join all generation workers.
type TerminalFactory func(context.Context, *http.Client, http.Header, int64, Sender) (func(context.Context, terminalproto.Message) error, func())

// RunAgent maintains the private control connection and reports host health.
// Transient failures are retried with bounded backoff; only context
// cancellation stops the loop. It never changes the process working directory.
func RunAgent(ctx context.Context, cfg AgentConfig) error {
	if err := cfg.normalise(); err != nil {
		return err
	}
	return reconnectLoop(ctx, cfg, func(ctx context.Context, sequence *int64) (bool, error) {
		return runPrivateSession(ctx, cfg, sequence)
	})
}

// reconnectLoop is RunAgent's retry policy, separated so it can be exercised
// without a network. session reports whether the handshake was accepted; the
// loop decides, from how long that session then stayed up, whether the retry
// delay resets or keeps multiplying.
func reconnectLoop(ctx context.Context, cfg AgentConfig, session func(context.Context, *int64) (bool, error)) error {
	// The loop must be correct on its own, not only through RunAgent's
	// normalise: a zero StableSession would otherwise make every session look
	// stable and defeat the whole point of the policy.
	if cfg.BackoffMin <= 0 {
		cfg.BackoffMin = defaultBackoffMin
	}
	if cfg.BackoffMax < cfg.BackoffMin {
		cfg.BackoffMax = max(defaultBackoffMax, cfg.BackoffMin)
	}
	if cfg.StableSession <= 0 {
		cfg.StableSession = stableSession
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	sequence := int64(0)
	backoff := cfg.BackoffMin
	lastError := ""
	for {
		if ctx.Err() != nil {
			return nil
		}
		started := time.Now()
		connected, err := session(ctx, &sequence)
		if ctx.Err() != nil {
			return nil
		}
		// Only a session that was both accepted and stayed up resets the
		// delay. Resetting on the handshake alone let a flapping link
		// reconnect every second forever, and each reconnect fences the
		// previous generation and detaches live terminals and chats.
		stable := connected && time.Since(started) >= cfg.StableSession
		if stable {
			backoff = cfg.BackoffMin
			lastError = ""
		}
		// A permanent rejection is not going to start working on the fourth try.
		// Jump straight to the ceiling so the agent is not dialing a controller
		// that will keep refusing it, while still retrying in case it is
		// re-enrolled while the service runs.
		var refused *enrollmentRefusedError
		if errors.As(err, &refused) {
			backoff = cfg.BackoffMax
		}
		if cfg.OnError != nil && err != nil {
			cfg.OnError(err.Error())
		}
		if err != nil {
			message := err.Error()
			if message != lastError {
				cfg.Logf("private monitoring: %v", err)
				lastError = message
			}
		}
		timer := time.NewTimer(retryDelay(backoff, stable))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if !stable {
			backoff *= 2
			if backoff > cfg.BackoffMax {
				backoff = cfg.BackoffMax
			}
		}
	}
}

// retryDelay waits before the next attempt. A session that stayed up for a
// stable period gets its base interval with ±10% jitter, as before. A session
// that was never accepted, or died inside one stable period, is spread over the
// lower half of its (now growing) interval instead, so a fleet that lost the
// controller together does not dial it in lockstep while the delay climbs.
func retryDelay(backoff time.Duration, stable bool) time.Duration {
	if stable {
		return jitter(backoff)
	}
	return fullJitter(backoff)
}

// fullJitter returns a duration in [backoff/2, backoff). It never returns a
// near-zero delay, so a failing attempt cannot hot-loop, and it decorrelates
// machines far more than the ±10% jitter used on a healthy reconnect.
func fullJitter(backoff time.Duration) time.Duration {
	if backoff <= 0 {
		return backoff
	}
	return time.Duration(float64(backoff) * (0.5 + 0.5*rand.Float64()))
}

func (cfg *AgentConfig) normalise() error {
	u, err := url.Parse(cfg.ServerURL)
	if err != nil {
		return errors.New("private monitoring requires the controller origin")
	}
	noCredentials := u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
	plainPath := u.Path == "" || u.Path == "/"
	if !noCredentials || !plainPath {
		return errors.New("private monitoring requires the controller origin")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("private monitoring requires HTTPS")
	}
	cfg.ServerURL = strings.TrimRight(cfg.ServerURL, "/")
	// A machine enrolled by code has no personal token: its id and secret are its whole credential.
	valid := cfg.AgentID != "" && cfg.Secret != ""
	if !valid {
		return errors.New("private monitoring requires enrollment credentials")
	}
	if !terminalproto.ValidID(cfg.AgentID) {
		return errors.New("private monitoring needs a valid enrollment ID")
	}
	if cfg.InstanceID == "" {
		instance, err := randomID()
		if err != nil {
			return err
		}
		cfg.InstanceID = instance
	}
	if !terminalproto.ValidID(cfg.InstanceID) {
		return errors.New("private monitoring needs a valid agent instance ID")
	}
	if cfg.Home == "" {
		cfg.Home, _ = os.UserHomeDir()
	}
	if cfg.Collector == nil {
		cfg.Collector = NewCollector()
	}
	cfg.Collector = &boundedCollector{inner: cfg.Collector, busy: make(chan struct{}, 1)}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{
			Timeout: defaultBootstrapTimeout,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.BootstrapTimeout <= 0 {
		cfg.BootstrapTimeout = defaultBootstrapTimeout
	}
	if cfg.ReportInterval <= 0 {
		cfg.ReportInterval = defaultReportInterval
	}
	if cfg.CollectTimeout <= 0 {
		cfg.CollectTimeout = defaultCollectTimeout
	}
	if cfg.BackoffMin <= 0 {
		cfg.BackoffMin = defaultBackoffMin
	}
	if cfg.BackoffMax < cfg.BackoffMin {
		cfg.BackoffMax = defaultBackoffMax
	}
	if cfg.BackoffMax < cfg.BackoffMin {
		cfg.BackoffMax = cfg.BackoffMin
	}
	if cfg.ConsentInterval <= 0 {
		cfg.ConsentInterval = 5 * time.Second
	}
	if cfg.ReadTimeout <= 0 {
		cfg.ReadTimeout = controlReadTimeout
	}
	if cfg.StableSession <= 0 {
		cfg.StableSession = stableSession
	}
	return nil
}

// connectionError keeps the operator-facing sentence stable while preserving
// the underlying cause for the agent log. Without the cause, every drop looked
// identical ("private control connection lost") and could not be diagnosed.
// The cause is a transport error, never a payload or a credential.
func connectionError(sentence string, cause error) error {
	if cause == nil {
		return errors.New(sentence)
	}
	return fmt.Errorf("%s: %w", sentence, cause)
}

func runPrivateSession(ctx context.Context, cfg AgentConfig, sequence *int64) (bool, error) {
	// Refresh consent before EVERY handshake, including reconnects. Never
	// advertise the opt-in snapshot captured when the process first started.
	if cfg.Consent != nil {
		cfg.TerminalEnabled, cfg.TerminalReadiness = readConsent(cfg.Consent)
	}
	cfg.browseAllowed = readBrowseAllowed(cfg)
	cfg.clipboardAllowed = readClipboardAllowed(cfg)
	cfg.uploadsAllowed = readUploadsAllowed(cfg)
	cfg.modelsAllowed = readModelsAllowed(cfg)
	cfg.yoloAllowed = readYoloAllowed(cfg)
	cfg.locked, cfg.lockedAt = readLocked(cfg), readLockedAt(cfg)
	cfg.vmHostNow = readVMHost(cfg)
	cfg.chatsHeld = &atomic.Bool{}
	address, err := bootstrap(ctx, cfg)
	if err != nil {
		return false, err
	}
	client, err := privateconn.NewClient(address)
	if err != nil {
		return false, err
	}
	defer client.Close()
	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	dialCtx, dialCancel := context.WithTimeout(sessionCtx, 15*time.Second)
	headers := authHeaders(cfg)
	headers.Set(terminalproto.FeatureHeader, terminalproto.FilesystemFeature)
	conn, response, err := websocket.Dial(dialCtx, privateconn.Origin+"/private/v1/control", &websocket.DialOptions{
		HTTPClient: client.HTTPClient(),
		HTTPHeader: headers,
	})
	dialCancel()
	if err != nil {
		return false, connectionError("private control connection unavailable", err)
	}
	defer conn.CloseNow()
	advertised := ""
	if response != nil {
		advertised = response.Header.Get(terminalproto.FeatureHeader)
	}
	negotiateFeatures(&cfg, advertised)
	conn.SetReadLimit(terminalproto.MaxControlBytes)

	handshakeID, err := randomID()
	if err != nil {
		return false, err
	}
	handshake, err := terminalproto.EncodeHandshake(terminalproto.Handshake{
		ProtocolVersion: terminalproto.Version,
		RequestID:       handshakeID,
		AgentInstanceID: cfg.InstanceID,
		Capabilities:    capabilities(cfg),
	})
	if err != nil {
		return false, err
	}
	var writeMu sync.Mutex
	send := func(ctx context.Context, message terminalproto.Message) error {
		data, err := terminalproto.Encode(message)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		// A write needs to reach the peer, not merely be accepted by the local
		// socket. Bounding it turns a half-open connection (writes buffered,
		// nothing draining) into a detected failure instead of silence. The
		// bound is the write's own, not the caller's: see WriteControl.
		return WriteControl(ctx, conn, data, controlWriteTimeout)
	}
	// The handshake write and its acknowledgement share one deadline: a
	// controller that is briefly busy should not cost the whole connection.
	handshakeCtx, handshakeCancel := context.WithTimeout(sessionCtx, handshakeTimeout)
	err = conn.Write(handshakeCtx, websocket.MessageText, handshake)
	if err != nil {
		handshakeCancel()
		return false, connectionError("private handshake was not accepted", err)
	}
	kind, replyData, err := conn.Read(handshakeCtx)
	handshakeCancel()
	if err != nil || kind != websocket.MessageText {
		return false, connectionError("private handshake was not acknowledged", err)
	}
	reply, err := terminalproto.DecodeHandshakeReply(replyData)
	valid := err == nil && reply.ProtocolVersion == terminalproto.Version &&
		reply.RequestID == handshakeID
	if !valid {
		return false, errors.New("this agent protocol is not supported; update the agent or controller")
	}
	cfg.filesystemHealth = terminalproto.ParseFeatures(advertised).Has(terminalproto.FilesystemFeature)
	if cfg.filesystemHealth {
		cfg.filesystemTargets = &atomic.Pointer[[]terminalproto.FilesystemTarget]{}
		cfg.filesystemTargets.Store(&reply.FilesystemTargets)
	}
	generation := reply.Generation
	if cfg.OnConnection != nil {
		cfg.OnConnection(true)
		defer cfg.OnConnection(false)
	}
	if cfg.OnError != nil {
		cfg.OnError("")
	}
	if cfg.TerminalSession != nil {
		var closeTerminal func()
		terminalHeaders := authHeaders(cfg)
		setTerminalFeatures(terminalHeaders, cfg)
		cfg.control, closeTerminal = cfg.TerminalSession(sessionCtx, client.HTTPClient(), terminalHeaders, generation, holdChatEvents(cfg, cfg.chatsHeld, send))
		defer closeTerminal()
	}

	return true, runControlWorkers(sessionCtx, cfg, conn, generation, sequence, send)
}

// Join the old generation's workers before another generation can reuse its
// collector or sequence. Bounded collection makes cancellation prompt even if
// an OS collector is stuck in an uninterruptible filesystem operation.
func runControlWorkers(ctx context.Context, cfg AgentConfig, conn *websocket.Conn, generation int64, sequence *int64, send Sender) error {
	sessionCtx, cancel := context.WithCancel(ctx)
	errorsSeen := make(chan error, 3)
	var workers sync.WaitGroup
	start := func(fn func()) { workers.Add(1); go func() { defer workers.Done(); fn() }() }
	defer func() { cancel(); conn.CloseNow(); workers.Wait() }()
	control := cfg.control
	if control != nil {
		control = gateMachineRequests(cfg, control, send)
	}
	start(func() {
		readControlWithTerminal(sessionCtx, conn, generation, send, errorsSeen, terminalFeatures(cfg), cfg.ReadTimeout, control, cfg.filesystemTargets)
	})
	start(func() { reportHealth(sessionCtx, cfg, generation, sequence, send, errorsSeen) })
	if cfg.Consent != nil {
		// Consent is compared without the lock, which consentControl
		// tracks on its own.
		unlocked := cfg
		unlocked.locked = false
		initial := capabilities(unlocked)
		start(func() {
			consentControl(sessionCtx, cfg, generation, initial.TerminalEnabled, initial.Readiness, send, errorsSeen)
		})
	}
	select {
	case <-sessionCtx.Done():
		return nil
	case err := <-errorsSeen:
		cancel()
		return err
	}
}

// gateMachineRequests serves a browse or branches request whose feature was
// negotiated only while the connector would advertise the matching
// capability, worked out afresh (terminal consent and the browse switch are
// re-read) for each request; otherwise it answers off (browse) or denied
// (branches) itself, so the connector never serves more than it offers. Everything else, including a
// browse or branches request that was not negotiated (a protocol error
// there), goes to control.
func gateMachineRequests(cfg AgentConfig, control func(context.Context, terminalproto.Message) error, send Sender) func(context.Context, terminalproto.Message) error {
	return func(ctx context.Context, m terminalproto.Message) error {
		if readLocked(cfg) && !lockAllows(m.Body) {
			code := terminalproto.Denied
			if cfg.machineLock {
				code = terminalproto.Locked
			}
			m.Body = terminalproto.Result{Code: code}
			return send(ctx, m)
		}
		switch m.Body.(type) {
		case *terminalproto.DiskCleanup:
			if cfg.diskCleanup && !currentCapabilities(cfg).DiskCleanup {
				m.Body = terminalproto.DiskCleanupResult{State: "denied"}
				return send(ctx, m)
			}
		case *terminalproto.Browse:
			if cfg.browse && !currentCapabilities(cfg).Browse {
				m.Body = terminalproto.BrowseResult{Reason: terminalproto.BrowseOff}
				return send(ctx, m)
			}
		case *terminalproto.Branches:
			if cfg.branches && !currentCapabilities(cfg).Branches {
				m.Body = terminalproto.BranchesResult{Reason: terminalproto.BranchesDenied}
				return send(ctx, m)
			}
		case *terminalproto.BranchPrunePlan:
			if cfg.branchPrune && !currentCapabilities(cfg).BranchPrune {
				m.Body = terminalproto.BranchPrunePlanResult{Reason: terminalproto.BranchesDenied}
				return send(ctx, m)
			}
		case *terminalproto.BranchPrune:
			if cfg.branchPrune && !currentCapabilities(cfg).BranchPrune {
				m.Body = terminalproto.BranchPruneResult{Reason: terminalproto.BranchesDenied}
				return send(ctx, m)
			}
		case *terminalproto.BranchSync:
			if cfg.branchSync && !currentCapabilities(cfg).BranchSync {
				m.Body = terminalproto.BranchSyncResult{Reason: terminalproto.BranchesDenied}
				return send(ctx, m)
			}
		case *terminalproto.BaseCheck:
			if cfg.baseFresh && !currentCapabilities(cfg).BaseFresh {
				m.Body = terminalproto.BaseCheckResult{Reason: terminalproto.BranchesDenied}
				return send(ctx, m)
			}
		case *terminalproto.RepoClone:
			if cfg.repoClone && !currentCapabilities(cfg).RepoClone {
				m.Body = terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneDenied}
				return send(ctx, m)
			}
		case *terminalproto.RepoCloneStatus:
			caps := currentCapabilities(cfg)
			if (cfg.repoCloneRemove && !caps.RepoCloneRemove) || (fetches(m.Body) && !caps.RepoCloneFetch) {
				m.Body = terminalproto.RepoCloneState{Reason: terminalproto.RepoCloneDenied}
				return send(ctx, m)
			}
		case *terminalproto.RepoCloneRemove:
			if cfg.repoCloneRemove && !currentCapabilities(cfg).RepoCloneRemove {
				m.Body = terminalproto.RepoCloneRemoved{Reason: terminalproto.RepoCloneDenied}
				return send(ctx, m)
			}
		case *terminalproto.VMMake:
			// VMs are read again, as the report is: off since the connection
			// began refuses here.
			now := cfg
			now.vmHostNow = readVMHost(cfg)
			if cfg.vmMake && !currentCapabilities(now).VMMake {
				m.Body = terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.VMTemplate:
			now := cfg
			now.vmHostNow = readVMHost(cfg)
			if cfg.vmAgents && !currentCapabilities(now).VMTemplate {
				m.Body = terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.VMLimits:
			now := cfg
			now.vmHostNow = readVMHost(cfg)
			if cfg.vmLimits && !currentCapabilities(now).VMLimits {
				m.Body = terminalproto.VMLimitsResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.VMEnd:
			if cfg.vmEnd && !currentCapabilities(cfg).VMEnd {
				m.Body = terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.ProjectVars:
			if cfg.projectVars && !currentCapabilities(cfg).ProjectVars {
				m.Body = terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.ProjectWork:
			if cfg.projectWork && !currentCapabilities(cfg).ProjectWork {
				m.Body = terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeDenied}
				return send(ctx, m)
			}
		case *terminalproto.RepoList:
			if cfg.repoList && !currentCapabilities(cfg).RepoList {
				m.Body = terminalproto.RepoListResult{Reason: terminalproto.RepoListDenied}
				return send(ctx, m)
			}
		case *terminalproto.RepoIssues:
			if cfg.repoIssues && !currentCapabilities(cfg).RepoIssues {
				m.Body = terminalproto.RepoIssuesResult{Reason: terminalproto.RepoListDenied}
				return send(ctx, m)
			}
		case *terminalproto.Accounts:
			// Terminal access gates reading a sign-in as it gates a shell,
			// and it is read again here: switching it off holds at once.
			if cfg.agentAccounts && !currentCapabilities(cfg).AgentAccounts {
				m.Body = terminalproto.AccountsResult{Reason: terminalproto.AccountsOff}
				return send(ctx, m)
			}
		}
		return control(ctx, m)
	}
}

// lockedAt is when the lock went on, sent only with Locked; a time the
// protocol would refuse is not sent.
func lockedAt(cfg AgentConfig) int64 {
	if !cfg.machineLock || !cfg.locked || cfg.lockedAt <= 0 || cfg.lockedAt > terminalproto.MaxCounter {
		return 0
	}
	return cfg.lockedAt
}

// lockAllows is the allow-list a locked machine still serves: requests that
// only report whether sessions run, or end or stop something. Every other
// kind, including one added later, is refused while the machine is locked. A
// worktree's status is refused: it names the branch and the changed files.
// Of a pane's log only stopping it is served: turning one on, or reading
// where it is, is refused.
func lockAllows(body terminalproto.Body) bool {
	switch b := body.(type) {
	case *terminalproto.Reconcile, *terminalproto.End, *terminalproto.Detach, *terminalproto.ACPCancel,
		*terminalproto.NativeView, *terminalproto.Probe:
		return true
	case *terminalproto.PaneLog:
		return b.Action == terminalproto.PaneLogOff
	}
	return false
}

// readLocked reads the local lock; without a reader the machine is unlocked.
// The reader itself fails closed.
func readLocked(cfg AgentConfig) bool { return cfg.Locked != nil && cfg.Locked() }

// readVMHost reads what the machine says about hosting VMs; without a
// reader, nothing.
func readVMHost(cfg AgentConfig) *terminalproto.VMHost {
	if cfg.VMHost == nil {
		return nil
	}
	return cfg.VMHost()
}

// vmHost is the report as it is sent: only to a controller that asked for
// it, and only one the protocol takes, so a bad report costs the report and
// not the connection.
func vmHost(cfg AgentConfig) *terminalproto.VMHost {
	if !cfg.vmHost || cfg.vmHostNow == nil || !cfg.vmHostNow.Valid() {
		return nil
	}
	if (cfg.vmHostNow.Only && !cfg.vmOnly) || (cfg.vmHostNow.Copy && !cfg.vmCopy) || (cfg.vmHostNow.HasAgents() && !cfg.vmAgents) || (cfg.vmHostNow.Running != nil && !cfg.vmLimits) {
		// A controller from before vm-only-v1, vm-copy-v1, vm-agents-v1 or vm-limits-v1 refuses the word; the machine refuses all
		// the same.
		report := *cfg.vmHostNow
		report.Only = report.Only && cfg.vmOnly
		report.Copy = report.Copy && cfg.vmCopy
		if !cfg.vmAgents {
			report.Agents, report.Lacks, report.Rebuilding, report.RebuildFailed = nil, nil, false, ""
		}
		if !cfg.vmLimits {
			report.Running = nil
		}
		return &report
	}
	return cfg.vmHostNow
}

// readLockedAt reads when the lock went on; without a reader, never.
func readLockedAt(cfg AgentConfig) int64 {
	if cfg.LockedAt == nil {
		return 0
	}
	return cfg.LockedAt()
}

// ErrChatsHeld is what a chat event send returns while the machine is
// locked: the chat keeps the event in its own bounded buffer, as it does for
// a lost connection, and replays it on the next connection.
var ErrChatsHeld = errors.New("machine is locked; chat events are held")

// holdChatEvents stops chat streams to the controller while the machine is
// locked. Everything else, the session state reports included, still goes.
func holdChatEvents(cfg AgentConfig, held *atomic.Bool, send Sender) Sender {
	return func(ctx context.Context, m terminalproto.Message) error {
		switch m.Body.(type) {
		case *terminalproto.ACPEvent, terminalproto.ACPEvent:
			if readLocked(cfg) {
				held.Store(true)
				return ErrChatsHeld
			}
		}
		return send(ctx, m)
	}
}

// currentCapabilities is the browse and branches part of what the
// connector would advertise now, from cheap local reads only: the terminal
// opt-in (TerminalAllowed) and the browse switch are read again, git is
// looked up on PATH. It never calls Consent, whose readiness probe runs
// tmux and can take seconds; neither capability depends on readiness.
func currentCapabilities(cfg AgentConfig) terminalproto.Capabilities {
	enabled := cfg.TerminalAllowed != nil && cfg.TerminalAllowed()
	readiness := terminalproto.DisabledLocally
	if enabled {
		readiness = terminalproto.Ready
	}
	cfg.browseAllowed = readBrowseAllowed(cfg)
	cfg.clipboardAllowed = readClipboardAllowed(cfg)
	cfg.uploadsAllowed = readUploadsAllowed(cfg)
	cfg.modelsAllowed = readModelsAllowed(cfg)
	cfg.yoloAllowed = readYoloAllowed(cfg)
	return capabilitiesFor(cfg, enabled, readiness)
}

// readBrowseAllowed reads the local folder-browse switch; without one,
// browsing is refused.
func readBrowseAllowed(cfg AgentConfig) bool { return cfg.BrowseAllowed != nil && cfg.BrowseAllowed() }

// readClipboardAllowed reads the local clipboard switch; without one,
// forwarding is refused.
func readClipboardAllowed(cfg AgentConfig) bool {
	return cfg.ClipboardAllowed != nil && cfg.ClipboardAllowed()
}

// readUploadsAllowed reads the local image-upload switch; without one,
// uploads are refused.
func readUploadsAllowed(cfg AgentConfig) bool {
	return cfg.UploadsAllowed != nil && cfg.UploadsAllowed()
}

// readModelsAllowed reads the local model-listing switch; without one,
// listing is refused.
func readModelsAllowed(cfg AgentConfig) bool {
	return cfg.ModelsAllowed != nil && cfg.ModelsAllowed()
}

// readYoloAllowed reads the local YOLO switch; without one, YOLO is refused.
func readYoloAllowed(cfg AgentConfig) bool {
	return cfg.YoloAllowed != nil && cfg.YoloAllowed()
}

func readConsent(read func() (bool, terminalproto.Readiness, error)) (bool, terminalproto.Readiness) {
	enabled, readiness, err := read()
	if err != nil || capabilitiesFor(AgentConfig{}, enabled, readiness).Validate() != nil {
		return false, terminalproto.DisabledLocally
	}
	return enabled, readiness
}

// terminalQueueSize bounds the terminal messages waiting for the terminal
// dispatcher. The controller holds at most 32 calls per machine at once, but
// it gives up on a call after its timeout while the message may still wait
// here (behind a slow worktree create, for example), so its retries can fill
// the queue. A request that finds the queue full is answered unavailable by
// the reader; the connection is kept.
const terminalQueueSize = 64

// unavailable is the answer to a request the dispatcher cannot take: a
// worktree request gets a worktree_result, a browse or branches request its
// own result as conflict (busy), every other request a result, with the
// request's own envelope. A browse or branches request whose feature is not
// in features (what this connection negotiated) has no answer: it is a
// protocol error, as the dispatcher would treat it, and false is returned.
func unavailable(m terminalproto.Message, features string) (terminalproto.Message, bool) {
	switch m.Body.(type) {
	case *terminalproto.DiskCleanup:
		if !terminalproto.ParseFeatures(features).Has(terminalproto.DiskCleanupFeature) {
			return m, false
		}
		m.Body = terminalproto.DiskCleanupResult{State: "busy"}
	case *terminalproto.WorktreeStatus, *terminalproto.WorktreeRemove:
		m.Body = terminalproto.WorktreeResult{Code: terminalproto.Unavailable}
	case *terminalproto.Browse:
		if !terminalproto.SupportsBrowse(features) {
			return m, false
		}
		m.Body = terminalproto.BrowseResult{Reason: terminalproto.BrowseConflict}
	case *terminalproto.Branches:
		if !terminalproto.SupportsBranches(features) {
			return m, false
		}
		m.Body = terminalproto.BranchesResult{Reason: terminalproto.BranchesConflict}
	case *terminalproto.BranchPrunePlan:
		if !terminalproto.SupportsBranchPrune(features) {
			return m, false
		}
		m.Body = terminalproto.BranchPrunePlanResult{Reason: terminalproto.BranchesConflict}
	case *terminalproto.BranchPrune:
		if !terminalproto.SupportsBranchPrune(features) {
			return m, false
		}
		m.Body = terminalproto.BranchPruneResult{Reason: terminalproto.BranchesConflict}
	case *terminalproto.BranchSync:
		if !terminalproto.SupportsBranchSync(features) {
			return m, false
		}
		m.Body = terminalproto.BranchSyncResult{Reason: terminalproto.BranchesConflict}
	case *terminalproto.BaseCheck:
		if !terminalproto.SupportsBaseFresh(features) {
			return m, false
		}
		m.Body = terminalproto.BaseCheckResult{Reason: terminalproto.BranchesConflict}
	case *terminalproto.RepoClone:
		if !terminalproto.SupportsRepoClone(features) {
			return m, false
		}
		m.Body = terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneBusy}
	case *terminalproto.VMMake:
		if !terminalproto.SupportsVMMake(features) {
			return m, false
		}
		m.Body = terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.VMEnd:
		if !terminalproto.SupportsVMEnd(features) {
			return m, false
		}
		m.Body = terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.VMTemplate:
		if !terminalproto.SupportsVMAgents(features) {
			return m, false
		}
		m.Body = terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.VMLimits:
		if !terminalproto.SupportsVMLimits(features) {
			return m, false
		}
		m.Body = terminalproto.VMLimitsResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.ProjectVars:
		if !terminalproto.SupportsProjectVars(features) {
			return m, false
		}
		m.Body = terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.ProjectWork:
		if !terminalproto.SupportsProjectWork(features) {
			return m, false
		}
		m.Body = terminalproto.ProjectWorkResult{Reason: terminalproto.VMMakeBusy}
	case *terminalproto.RepoCloneStatus:
		if !terminalproto.SupportsRepoCloneRemove(features) || (fetches(m.Body) && !terminalproto.SupportsRepoCloneFetch(features)) {
			return m, false
		}
		m.Body = terminalproto.RepoCloneState{Reason: terminalproto.RepoCloneBusy}
	case *terminalproto.RepoCloneRemove:
		if !terminalproto.SupportsRepoCloneRemove(features) {
			return m, false
		}
		m.Body = terminalproto.RepoCloneRemoved{Reason: terminalproto.RepoCloneBusy}
	case *terminalproto.RepoList:
		if !terminalproto.SupportsRepoList(features) {
			return m, false
		}
		m.Body = terminalproto.RepoListResult{Reason: terminalproto.RepoListBusy}
	case *terminalproto.RepoIssues:
		if !terminalproto.SupportsRepoIssues(features) {
			return m, false
		}
		m.Body = terminalproto.RepoIssuesResult{Reason: terminalproto.RepoListBusy}
	case *terminalproto.Accounts:
		if !terminalproto.SupportsAgentAccounts(features) {
			return m, false
		}
		m.Body = terminalproto.AccountsResult{Reason: terminalproto.AccountsConflict}
	default:
		m.Body = terminalproto.Result{Code: terminalproto.Unavailable}
	}
	return m, true
}

// readControlWithTerminal answers probes on the reader itself and hands every
// other message to one dispatcher goroutine, in arrival order, over a bounded
// queue. A slow terminal request (a worktree's git, for example) therefore
// never delays a probe answer, and the terminal handler still sees one
// message at a time, as its attachment bookkeeping requires.
func readControlWithTerminal(ctx context.Context, conn *websocket.Conn, generation int64, send Sender, errorsSeen chan<- error, features string, liveness time.Duration, terminal func(context.Context, terminalproto.Message) error, storage ...*atomic.Pointer[[]terminalproto.FilesystemTarget]) {
	if liveness <= 0 {
		liveness = controlReadTimeout
	}
	report := func(err error) {
		select {
		case errorsSeen <- err:
		default: // an error is already waiting; the session ends on the first
		}
	}
	var queue chan terminalproto.Message
	if terminal != nil {
		queue = make(chan terminalproto.Message, terminalQueueSize)
		var dispatcher sync.WaitGroup
		dispatcher.Add(1)
		go func() {
			defer dispatcher.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case message := <-queue:
					if err := terminal(ctx, message); err != nil {
						report(err)
						return
					}
				}
			}
		}()
		// The reader reports its own error before this wait, so the session
		// cancels ctx and the dispatcher's current request ends.
		defer dispatcher.Wait()
	}
	for {
		// A read that delivers nothing for the whole liveness window means the
		// connection is dead, even if no write has failed yet. The controller
		// probes every 30 seconds, so silence is unambiguous here, and a
		// half-open socket is noticed now rather than on the next request.
		readCtx, cancel := context.WithTimeout(ctx, liveness)
		kind, data, err := conn.Read(readCtx)
		cancel()
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				report(connectionError("private control connection lost", errors.New("nothing received within the liveness window")))
			} else {
				report(connectionError("private control connection lost", err))
			}
			return
		}
		if kind != websocket.MessageText {
			report(terminalproto.ErrInvalid)
			return
		}
		message, err := terminalproto.Decode(data)
		if err != nil || message.Generation != generation {
			report(terminalproto.ErrInvalid)
			return
		}
		probe, ok := message.Body.(*terminalproto.Probe)
		if !ok {
			if queue == nil {
				report(terminalproto.ErrInvalid)
				return
			}
			select {
			case queue <- message:
			default:
				answer, ok := unavailable(message, features)
				if !ok {
					report(terminalproto.ErrInvalid)
					return
				}
				if err := send(ctx, answer); err != nil {
					report(err)
					return
				}
			}
			continue
		}
		if probe.FilesystemTargets != nil && len(storage) > 0 && storage[0] != nil {
			storage[0].Store(probe.FilesystemTargets)
		}
		result := terminalproto.ProbeResult{Sequence: probe.Sequence, Nonce: probe.Nonce}
		if err := send(ctx, terminalproto.Message{
			Version: terminalproto.Version, RequestID: message.RequestID, Generation: generation, Body: result,
		}); err != nil {
			report(err)
			return
		}
	}
}

func consentControl(ctx context.Context, cfg AgentConfig, generation int64, enabled bool, readiness terminalproto.Readiness, send Sender, errorsSeen chan<- error) {
	ticker := time.NewTicker(cfg.ConsentInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		nextEnabled, nextReadiness := readConsent(cfg.Consent)
		nextBrowse := readBrowseAllowed(cfg)
		nextClipboard := readClipboardAllowed(cfg)
		nextUploads := readUploadsAllowed(cfg)
		nextModels := readModelsAllowed(cfg)
		nextYolo := readYoloAllowed(cfg)
		nextLocked, nextLockedAt := readLocked(cfg), readLockedAt(cfg)
		// The report as it would be sent: one that is left out is not news.
		sent := cfg
		sent.vmHostNow = readVMHost(cfg)
		nextVMHost := vmHost(sent)
		consentSame := nextEnabled == enabled && nextReadiness == readiness
		browseSame := nextBrowse == cfg.browseAllowed && nextClipboard == cfg.clipboardAllowed
		uploadsSame := nextUploads == cfg.uploadsAllowed && nextModels == cfg.modelsAllowed
		yoloSame := nextYolo == cfg.yoloAllowed && nextLocked == cfg.locked && nextLockedAt == cfg.lockedAt
		allSame := consentSame && browseSame && uploadsSame && yoloSame && reflect.DeepEqual(nextVMHost, vmHost(cfg))
		if allSame {
			continue
		}
		previousBrowse, previousClipboard, previousUploads, previousModels, previousYolo, previousLocked := cfg.browseAllowed, cfg.clipboardAllowed, cfg.uploadsAllowed, cfg.modelsAllowed, cfg.yoloAllowed, cfg.locked
		previousLockedAt, previousVMHost := cfg.lockedAt, cfg.vmHostNow
		cfg.lockedAt, cfg.vmHostNow = nextLockedAt, nextVMHost
		cfg.browseAllowed, cfg.clipboardAllowed, cfg.uploadsAllowed, cfg.modelsAllowed, cfg.yoloAllowed, cfg.locked = nextBrowse, nextClipboard, nextUploads, nextModels, nextYolo, nextLocked
		caps := capabilitiesFor(cfg, nextEnabled, nextReadiness)
		if caps.ValidateFor(terminalFeatures(cfg)) != nil {
			cfg.browseAllowed, cfg.clipboardAllowed, cfg.uploadsAllowed, cfg.modelsAllowed, cfg.yoloAllowed, cfg.locked = previousBrowse, previousClipboard, previousUploads, previousModels, previousYolo, previousLocked
			cfg.lockedAt, cfg.vmHostNow = previousLockedAt, previousVMHost
			continue
		}
		requestID, err := randomID()
		if err != nil {
			errorsSeen <- err
			return
		}
		if err := send(ctx, terminalproto.Message{
			Version: terminalproto.Version, RequestID: requestID, Generation: generation,
			Body: terminalproto.Hello{AgentInstanceID: cfg.InstanceID, Capabilities: caps},
		}); err != nil {
			errorsSeen <- err
			return
		}
		enabled, readiness = nextEnabled, nextReadiness
		if previousLocked && !nextLocked && cfg.chatsHeld != nil && cfg.chatsHeld.Load() {
			// The chats kept what they could not stream; a new connection
			// replays it.
			errorsSeen <- errors.New("machine unlocked; reconnecting to deliver held chat events")
			return
		}
	}
}

func reportHealth(ctx context.Context, cfg AgentConfig, generation int64, sequence *int64, send Sender, errorsSeen chan<- error) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		collectCtx, cancel := context.WithTimeout(ctx, cfg.CollectTimeout)
		if cfg.filesystemHealth {
			enabled := cfg.TerminalEnabled
			if cfg.Consent != nil {
				enabled, _ = readConsent(cfg.Consent)
			}
			paths := filesystemPaths{data: cfg.DataDir}
			if enabled && !readLocked(cfg) && cfg.filesystemTargets != nil {
				if targets := cfg.filesystemTargets.Load(); targets != nil {
					paths.targets = *targets
				}
			}
			collectCtx = context.WithValue(collectCtx, filesystemPathsKey{}, paths)
		}
		sample := cfg.Collector.Collect(collectCtx, cfg.Home)
		cancel()
		*sequence += 1
		if *sequence <= 0 || *sequence > terminalproto.MaxCounter {
			*sequence = 1
		}
		report := sample.HealthReport(cfg.InstanceID, *sequence)
		if report.Validate() != nil {
			errorsSeen <- terminalproto.ErrInvalid
			return
		}
		requestID, err := randomID()
		if err != nil {
			errorsSeen <- err
			return
		}
		if err := send(ctx, terminalproto.Message{
			Version: terminalproto.Version, RequestID: requestID, Generation: generation, Body: report,
		}); err != nil {
			errorsSeen <- err
			return
		}
		timer.Reset(jitter(cfg.ReportInterval))
	}
}

// PrivateAddress asks the controller for this machine's private connection address with its own enrolment: the
// ServerURL, AgentID, Secret, Token, Version and HTTPClient of cfg. The address holds a preshared key, so never log
// or quote it; no error here does.
func PrivateAddress(ctx context.Context, cfg AgentConfig) (string, error) { return bootstrap(ctx, cfg) }

func bootstrap(ctx context.Context, cfg AgentConfig) (string, error) {
	if cfg.HTTPClient == nil {
		return "", errors.New("private bootstrap requires an HTTP client")
	}
	timeout := cfg.BootstrapTimeout
	if timeout <= 0 {
		timeout = defaultBootstrapTimeout
	}
	body, _ := json.Marshal(map[string]string{})
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, cfg.ServerURL+"/api/v2/sync/private", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	for key, values := range authHeaders(cfg) {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	resp, err := cfg.HTTPClient.Do(req)
	if err != nil {
		return "", errors.New("private bootstrap could not reach the controller")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			// A revoked or expired enrollment cannot be fixed by retrying, and
			// retrying it at full speed hides the problem: the machine simply
			// never appears connected and the agent log fills with identical
			// lines. This is surfaced as a distinct, permanent cause so the loop
			// backs off to its ceiling and the reason is named for the operator.
			return "", &enrollmentRefusedError{status: resp.StatusCode}
		}
		return "", fmt.Errorf("private bootstrap was refused (HTTP %d)", resp.StatusCode)
	}
	var reply struct {
		ProtocolVersion int    `json:"protocolVersion"`
		Address         string `json:"address"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&reply)
	valid := decodeErr == nil && reply.ProtocolVersion == terminalproto.Version && reply.Address != ""
	if !valid {
		return "", errors.New("private bootstrap reply is invalid")
	}
	return reply.Address, nil
}

// enrollmentRefusedError is a bootstrap rejection retrying cannot fix. It is a
// distinct type so the retry policy can treat it differently from a transport
// failure, and so the operator is told the truth: re-enrolling is the remedy.
type enrollmentRefusedError struct{ status int }

func (e *enrollmentRefusedError) Error() string {
	reason := "was refused"
	if e.status == http.StatusUnauthorized {
		reason = "was not accepted"
	}
	return fmt.Sprintf("this machine's enrollment %s (HTTP %d); re-enroll this machine, retrying cannot fix it", reason, e.status)
}

// authHeaders name the machine and prove it with its secret; a personal
// token goes too only where an older enrolment still holds one.
func authHeaders(cfg AgentConfig) http.Header {
	h := http.Header{
		"X-Reet-Agent":     {cfg.AgentID},
		"X-Reet-Agent-Key": {cfg.Secret},
		"X-Reet-Version":   {cfg.Version},
	}
	if cfg.Token != "" {
		h.Set("X-Reet-Token", cfg.Token)
	}
	return h
}

// negotiateFeatures records the optional extensions the controller advertised
// on the control upgrade. A feature it did not advertise is never claimed.
func negotiateFeatures(cfg *AgentConfig, advertised string) {
	cfg.commandHistory = terminalproto.SupportsCommandHistory(advertised)
	cfg.launch = terminalproto.SupportsLaunch(advertised)
	cfg.resume = terminalproto.SupportsResume(advertised)
	cfg.agentsV2 = terminalproto.SupportsAgents(advertised)
	cfg.antigravity = cfg.agentsV2 && terminalproto.SupportsAntigravity(advertised)
	cfg.antigravityACP = cfg.antigravity && terminalproto.SupportsAntigravityACP(advertised)
	cfg.copilot = cfg.agentsV2 && terminalproto.SupportsCopilot(advertised)
	cfg.effortLevels = cfg.agentsV2 && terminalproto.SupportsEffortLevels(advertised)
	cfg.terminalProvider = cfg.agentsV2 && terminalproto.SupportsTerminalProvider(advertised)
	cfg.worktree = terminalproto.SupportsWorktree(advertised)
	cfg.browse = terminalproto.SupportsBrowse(advertised)
	cfg.branches = terminalproto.SupportsBranches(advertised)
	cfg.branchPrune = terminalproto.SupportsBranchPrune(advertised)
	cfg.branchSync = terminalproto.SupportsBranchSync(advertised)
	cfg.baseFresh = terminalproto.SupportsBaseFresh(advertised)
	cfg.repoClone = terminalproto.SupportsRepoClone(advertised)
	cfg.repoCloneRemove = terminalproto.SupportsRepoCloneRemove(advertised)
	cfg.repoCloneFetch = terminalproto.SupportsRepoCloneFetch(advertised)
	cfg.repoCloneDetail = terminalproto.ParseFeatures(advertised).Has(terminalproto.RepoCloneDetailFeature)
	cfg.repoList = terminalproto.SupportsRepoList(advertised)
	cfg.repoIssues = terminalproto.SupportsRepoIssues(advertised)
	cfg.agentAccounts = terminalproto.SupportsAgentAccounts(advertised)
	cfg.accountIdentity = cfg.agentAccounts && terminalproto.ParseFeatures(advertised).Has(terminalproto.AgentAccountIdentityFeature)
	cfg.ollamaAccount = cfg.agentAccounts && terminalproto.ParseFeatures(advertised).Has(terminalproto.OllamaAccountFeature)
	cfg.clipboard = terminalproto.SupportsClipboard(advertised)
	cfg.uploads = terminalproto.SupportsUpload(advertised)
	cfg.models = terminalproto.SupportsModels(advertised)
	cfg.modelsRefresh = terminalproto.SupportsModelsRefresh(advertised) && cfg.models
	cfg.modelsDetail = terminalproto.SupportsModelsDetail(advertised) && cfg.models
	cfg.software = terminalproto.SupportsSoftware(advertised)
	cfg.softwareApply = terminalproto.SupportsSoftwareApply(advertised)
	cfg.diskCleanup = cfg.softwareApply && runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && terminalproto.ParseFeatures(advertised).Has(terminalproto.DiskCleanupFeature)
	cfg.mirrorFirst = cfg.softwareApply && terminalproto.SupportsSoftwareMirrorFirst(advertised)
	features := terminalproto.ParseFeatures(advertised)
	cfg.setupRead = features.Has(terminalproto.SetupReadFeature)
	cfg.setupApply = features.Has(terminalproto.SetupApplyFeature)
	cfg.setupRollback = features.Has(terminalproto.SetupRollbackFeature)
	cfg.acp = terminalproto.SupportsACP(advertised)
	cfg.acpAgents = terminalproto.SupportsACPAgents(advertised)
	cfg.acpWorktree = terminalproto.SupportsACPWorktree(advertised)
	cfg.acpHistory = terminalproto.SupportsACPHistory(advertised)
	cfg.acpModel = terminalproto.SupportsACPModel(advertised)
	cfg.acpLiveControls = terminalproto.SupportsACPLiveControls(advertised)
	cfg.acpStartOptions = terminalproto.SupportsACPStartOptions(advertised)
	cfg.acpProvider = terminalproto.SupportsACPProvider(advertised)
	cfg.acpProviderKeep = cfg.acpProvider && cfg.acpLiveControls && terminalproto.SupportsACPProviderKeep(advertised)
	// Passed on as advertised; the dispatcher also needs acp-usage-v1 before it sends the fields.
	cfg.acpUsageV2 = features.Has(terminalproto.ACPUsageV2Feature)
	cfg.acpCommands = terminalproto.SupportsACPCommands(advertised)
	cfg.acpPreviews = terminalproto.SupportsACPPreviews(advertised)
	cfg.acpToolDetails = features.Has(terminalproto.ACPToolDetailsFeature)
	cfg.acpModelCatalogue = features.Has(terminalproto.ACPModelCatalogueFeature)
	cfg.acpUsage = features.Has(terminalproto.ACPUsageFeature)
	cfg.acpBackground = features.Has(terminalproto.ACPBackgroundFeature)
	cfg.acpRequestAge = features.Has(terminalproto.ACPRequestAgeFeature)
	cfg.acpAgentMode = terminalproto.SupportsACPAgentMode(advertised)
	cfg.acpAgentOptions = terminalproto.SupportsACPAgentOptions(advertised)
	cfg.acpAgentReattach = terminalproto.SupportsACPAgentReattach(advertised)
	cfg.chatGate = terminalproto.SupportsChatGate(advertised)
	cfg.acpImages = terminalproto.SupportsACPImages(advertised)
	cfg.acpLongPrompt = terminalproto.SupportsACPLongPrompt(advertised)
	cfg.sessionMCP = terminalproto.SupportsSessionMCP(advertised)
	cfg.acpApproval = terminalproto.SupportsACPApproval(advertised)
	// session-mode-v1 stands on chats, their history and launches; it is
	// never claimed without all three.
	cfg.nativeView = terminalproto.SupportsNativeView(advertised) && cfg.acp && cfg.launch
	cfg.sessionMode = terminalproto.SupportsSessionMode(advertised) && cfg.acp && cfg.acpHistory && cfg.launch
	cfg.sessionModeAgents = cfg.sessionMode && terminalproto.SupportsSessionModeAgents(advertised)
	cfg.sessionModeEffort = cfg.sessionMode && terminalproto.SupportsSessionModeEffort(advertised)
	// chat-reattach-v1 stands on chats and their history; it is never
	// claimed without both.
	cfg.chatReattach = terminalproto.SupportsChatReattach(advertised) && cfg.acp && cfg.acpHistory
	// chat-reattach-detail-v1 only refines chat-reattach-v1's Conflict answer,
	// so it is claimed with it and needs no capability field.
	cfg.chatReattachDetail = terminalproto.SupportsChatReattachDetail(advertised) && cfg.chatReattach
	cfg.acpQuestion = terminalproto.SupportsACPQuestion(advertised)
	cfg.inspect = terminalproto.SupportsInspect(advertised)
	cfg.inspectRequired = cfg.inspect && terminalproto.SupportsInspectRequired(advertised)
	cfg.inspectPull = cfg.inspect && terminalproto.SupportsInspectPull(advertised)
	cfg.inspectFollow = cfg.inspect && terminalproto.SupportsInspectFollow(advertised)
	cfg.terminalCommand = terminalproto.SupportsTerminalCommand(advertised)
	cfg.shellDir = terminalproto.SupportsShellDir(advertised)
	cfg.with = terminalproto.SupportsWith(advertised)
	cfg.deskShell = terminalproto.SupportsDeskShell(advertised)
	cfg.paneLog = terminalproto.SupportsPaneLog(advertised)
	cfg.terminalQuestion = terminalproto.SupportsTerminalQuestion(advertised)
	cfg.attention = terminalproto.SupportsAttention(advertised)
	cfg.progress = terminalproto.SupportsProgress(advertised)
	cfg.machineLock = terminalproto.SupportsMachineLock(advertised)
	cfg.vmHost = terminalproto.SupportsVMHost(advertised)
	cfg.vmMake = terminalproto.SupportsVMMake(advertised)
	cfg.vmEnd = terminalproto.SupportsVMEnd(advertised)
	cfg.vmAgain = terminalproto.SupportsVMAgain(advertised)
	cfg.vmOnly = terminalproto.SupportsVMOnly(advertised)
	cfg.vmCopy = terminalproto.SupportsVMCopy(advertised)
	cfg.vmAgents = terminalproto.SupportsVMAgents(advertised)
	cfg.vmLimits = terminalproto.SupportsVMLimits(advertised)
	cfg.projectVars = terminalproto.SupportsProjectVars(advertised)
	cfg.projectVarsStart = terminalproto.ParseFeatures(advertised).Has(terminalproto.ProjectVarsStartFeature)
	cfg.sharedVMVars = terminalproto.ParseFeatures(advertised).Has(terminalproto.SharedVMVarsFeature)
	cfg.projectVarsVM = terminalproto.ParseFeatures(advertised).Has(terminalproto.ProjectVarsVMFeature)
	cfg.projectWork = cfg.ProjectWork && terminalproto.SupportsProjectWork(advertised)
	cfg.reconcilePartial = terminalproto.ParseFeatures(advertised).Has(terminalproto.ReconcilePartialFeature)
}

// setTerminalFeatures tells the terminal dispatcher which negotiated
// extensions it may serve on this connection generation.
func setTerminalFeatures(headers http.Header, cfg AgentConfig) {
	if features := terminalFeatures(cfg); features != "" {
		headers.Set(terminalproto.FeatureHeader, features)
	}
}

// terminalFeatures lists the negotiated extensions the terminal dispatcher
// may serve, comma-separated, or "" for none.
func terminalFeatures(cfg AgentConfig) string {
	var features []string
	// The dispatcher serves a software apply only for a connection that lists this, and the machine had negotiated it without ever
	// listing it, so every real apply was refused as invalid.
	if cfg.diskCleanup {
		features = append(features, terminalproto.DiskCleanupFeature)
	}
	if cfg.softwareApply {
		features = append(features, terminalproto.SoftwareApplyFeature)
	}
	if cfg.setupRead {
		features = append(features, terminalproto.SetupReadFeature)
	}
	if cfg.setupApply {
		features = append(features, terminalproto.SetupApplyFeature)
	}
	if cfg.setupRollback {
		features = append(features, terminalproto.SetupRollbackFeature)
	}
	if cfg.commandHistory {
		features = append(features, terminalproto.CommandHistoryFeature)
	}
	if cfg.agentsV2 {
		features = append(features, terminalproto.AgentsFeature)
	}
	if cfg.antigravity {
		features = append(features, terminalproto.AntigravityFeature)
	}
	if cfg.antigravityACP {
		features = append(features, terminalproto.AntigravityACPFeature)
	}
	if cfg.copilot {
		features = append(features, terminalproto.CopilotFeature)
	}
	if cfg.effortLevels {
		features = append(features, terminalproto.EffortLevelsFeature)
	}
	if cfg.terminalProvider {
		features = append(features, terminalproto.TerminalProviderFeature)
	}
	if cfg.launch {
		features = append(features, terminalproto.LaunchFeature)
	}
	if cfg.resume {
		features = append(features, terminalproto.ResumeFeature)
	}
	if cfg.worktree {
		features = append(features, terminalproto.WorktreeFeature)
	}
	if cfg.browse {
		features = append(features, terminalproto.BrowseFeature)
	}
	if cfg.branches {
		features = append(features, terminalproto.BranchesFeature)
	}
	if cfg.branchPrune {
		features = append(features, terminalproto.BranchPruneFeature)
	}
	if cfg.branchSync {
		features = append(features, terminalproto.BranchSyncFeature)
	}
	if cfg.baseFresh {
		features = append(features, terminalproto.BaseFreshFeature)
	}
	if cfg.repoClone {
		features = append(features, terminalproto.RepoCloneFeature)
	}
	if cfg.repoCloneRemove {
		features = append(features, terminalproto.RepoCloneRemoveFeature)
	}
	if cfg.repoCloneFetch {
		features = append(features, terminalproto.RepoCloneFetchFeature)
	}
	if cfg.repoCloneDetail {
		features = append(features, terminalproto.RepoCloneDetailFeature)
	}
	if cfg.repoList {
		features = append(features, terminalproto.RepoListFeature)
	}
	if cfg.repoIssues {
		features = append(features, terminalproto.RepoIssuesFeature)
	}
	if cfg.agentAccounts {
		features = append(features, terminalproto.AgentAccountsFeature)
	}
	if cfg.accountIdentity {
		features = append(features, terminalproto.AgentAccountIdentityFeature)
	}
	if cfg.ollamaAccount {
		features = append(features, terminalproto.OllamaAccountFeature)
	}
	if cfg.clipboard {
		features = append(features, terminalproto.ClipboardFeature)
	}
	if cfg.uploads {
		features = append(features, terminalproto.UploadFeature)
	}
	if cfg.models {
		features = append(features, terminalproto.ModelsFeature)
	}
	if cfg.modelsRefresh {
		features = append(features, terminalproto.ModelsRefreshFeature)
	}
	if cfg.modelsDetail {
		features = append(features, terminalproto.ModelsDetailFeature)
	}
	if cfg.acp {
		features = append(features, terminalproto.ACPFeature)
	}
	if cfg.acpAgents {
		features = append(features, terminalproto.ACPAgentsFeature)
	}
	if cfg.acpPreviews {
		features = append(features, terminalproto.ACPPreviewsFeature)
	}
	if cfg.acpToolDetails {
		features = append(features, terminalproto.ACPToolDetailsFeature)
	}
	if cfg.acpModelCatalogue {
		features = append(features, terminalproto.ACPModelCatalogueFeature)
	}
	if cfg.acpUsage {
		features = append(features, terminalproto.ACPUsageFeature)
	}
	if cfg.acpBackground {
		features = append(features, terminalproto.ACPBackgroundFeature)
	}
	if cfg.acpRequestAge {
		features = append(features, terminalproto.ACPRequestAgeFeature)
	}
	if cfg.acpStartOptions {
		features = append(features, terminalproto.ACPStartOptionsFeature)
	}
	if cfg.acpLiveControls {
		features = append(features, terminalproto.ACPLiveControlsFeature)
	}
	if cfg.acpProvider {
		features = append(features, terminalproto.ACPProviderFeature)
	}
	if cfg.acpProviderKeep {
		features = append(features, terminalproto.ACPProviderKeepFeature)
	}
	if cfg.acpUsageV2 {
		features = append(features, terminalproto.ACPUsageV2Feature)
	}
	if cfg.acpCommands {
		features = append(features, terminalproto.ACPCommandsFeature)
	}
	if cfg.acpModel {
		features = append(features, terminalproto.ACPModelFeature)
	}
	if cfg.acpAgentMode {
		features = append(features, terminalproto.ACPAgentModeFeature)
	}
	if cfg.acpAgentOptions {
		features = append(features, terminalproto.ACPAgentOptionsFeature)
	}
	if cfg.acpAgentReattach {
		features = append(features, terminalproto.ACPAgentReattachFeature)
	}
	if cfg.chatGate {
		features = append(features, terminalproto.ChatGateFeature)
	}
	if cfg.acpWorktree {
		features = append(features, terminalproto.ACPWorktreeFeature)
	}
	if cfg.acpHistory {
		features = append(features, terminalproto.ACPHistoryFeature)
	}
	if cfg.acpImages {
		features = append(features, terminalproto.ACPImageFeature)
	}
	if cfg.acpLongPrompt {
		features = append(features, terminalproto.ACPLongPromptFeature)
	}
	if cfg.sessionMCP {
		features = append(features, terminalproto.SessionMCPFeature)
	}
	if cfg.acpApproval {
		features = append(features, terminalproto.ACPApprovalFeature)
	}
	if cfg.nativeView {
		features = append(features, terminalproto.NativeViewFeature)
	}
	if cfg.sessionMode {
		features = append(features, terminalproto.SessionModeFeature)
	}
	if cfg.sessionModeAgents {
		features = append(features, terminalproto.SessionModeAgentsFeature)
	}
	if cfg.sessionModeEffort {
		features = append(features, terminalproto.SessionModeEffortFeature)
	}
	if cfg.chatReattach {
		features = append(features, terminalproto.ChatReattachFeature)
	}
	if cfg.chatReattachDetail {
		features = append(features, terminalproto.ChatReattachDetailFeature)
	}
	if cfg.acpQuestion {
		features = append(features, terminalproto.ACPQuestionFeature)
	}
	if cfg.inspect {
		features = append(features, terminalproto.InspectFeature)
	}
	if cfg.inspectRequired {
		features = append(features, terminalproto.InspectRequiredFeature)
	}
	if cfg.inspectPull {
		features = append(features, terminalproto.InspectPullFeature)
	}
	if cfg.inspectFollow {
		features = append(features, terminalproto.InspectFollowFeature)
	}
	if cfg.terminalCommand {
		features = append(features, terminalproto.TerminalCommandFeature)
	}
	if cfg.shellDir {
		features = append(features, terminalproto.ShellDirFeature)
	}
	if cfg.with {
		features = append(features, terminalproto.WithFeature)
	}
	if cfg.paneLog {
		features = append(features, terminalproto.PaneLogFeature)
	}
	if cfg.deskShell {
		features = append(features, terminalproto.DeskShellFeature)
	}
	if cfg.terminalQuestion {
		features = append(features, terminalproto.TerminalQuestionFeature)
	}
	if cfg.attention {
		features = append(features, terminalproto.AttentionFeature)
	}
	if cfg.progress {
		features = append(features, terminalproto.ProgressFeature)
	}
	if cfg.machineLock {
		features = append(features, terminalproto.MachineLockFeature)
	}
	if cfg.vmHost {
		features = append(features, terminalproto.VMHostFeature)
	}
	if cfg.vmMake {
		features = append(features, terminalproto.VMMakeFeature)
	}
	if cfg.vmEnd {
		features = append(features, terminalproto.VMEndFeature)
	}
	if cfg.vmAgain {
		features = append(features, terminalproto.VMAgainFeature)
	}
	if cfg.vmOnly {
		features = append(features, terminalproto.VMOnlyFeature)
	}
	if cfg.vmCopy {
		features = append(features, terminalproto.VMCopyFeature)
	}
	if cfg.vmAgents {
		features = append(features, terminalproto.VMAgentsFeature)
	}
	if cfg.vmLimits {
		features = append(features, terminalproto.VMLimitsFeature)
	}
	if cfg.projectVars {
		features = append(features, terminalproto.ProjectVarsFeature)
	}
	if cfg.projectVarsStart {
		features = append(features, terminalproto.ProjectVarsStartFeature)
	}
	if cfg.projectVarsVM {
		features = append(features, terminalproto.ProjectVarsVMFeature)
		if cfg.sharedVMVars {
			features = append(features, terminalproto.SharedVMVarsFeature)
		}
	}
	if cfg.projectWork {
		features = append(features, terminalproto.ProjectWorkFeature)
	}
	if cfg.mirrorFirst {
		features = append(features, terminalproto.SoftwareMirrorFirstFeature)
	}
	if cfg.reconcilePartial {
		features = append(features, terminalproto.ReconcilePartialFeature)
	}
	return strings.Join(features, ",")
}

// launchTools returns the installed tools to report, keeping only known ids
// in sorted order and within the protocol's bound.
func launchTools(cfg AgentConfig) []string {
	var tools []string
	for _, tool := range cfg.LaunchTools() {
		if tool == "antigravity" && !cfg.antigravity {
			continue
		}
		if tool == "copilot" && !cfg.copilot {
			continue
		}
		validTool := terminalproto.ValidTool(tool) || (cfg.agentsV2 && terminalproto.ValidToolV2(tool))
		if validTool && !slices.Contains(tools, tool) {
			tools = append(tools, tool)
		}
	}
	sort.Strings(tools)
	return tools
}

// softwareEntries keeps only valid, unique observations within the protocol's
// bound. It never asks the supplier for anything a second time.
func softwareEntries(cfg AgentConfig) []terminalproto.SoftwareEntry {
	var entries []terminalproto.SoftwareEntry
	seen := make(map[string]bool)
	for _, entry := range cfg.Software() {
		if !entry.Valid() || seen[entry.Tool] {
			continue
		}
		seen[entry.Tool] = true
		entries = append(entries, entry)
		if len(entries) == terminalproto.MaxSoftwareEntries {
			break
		}
	}
	return entries
}

func capabilities(cfg AgentConfig) terminalproto.Capabilities {
	if cfg.TerminalEnabled && cfg.TerminalReadiness == "" {
		cfg.TerminalReadiness = terminalproto.SupervisorUnavailable
	}
	return capabilitiesFor(cfg, cfg.TerminalEnabled, cfg.TerminalReadiness)
}

func capabilitiesFor(cfg AgentConfig, enabled bool, readiness terminalproto.Readiness) terminalproto.Capabilities {
	// A locked machine says terminal access is off, as every controller
	// understands, so nothing is offered and launches are refused before
	// they are sent.
	enabled = enabled && !cfg.locked
	osName := runtime.GOOS
	if osName != "linux" && osName != "darwin" {
		osName = "unknown"
		if !enabled {
			readiness = terminalproto.Unsupported
		}
	}
	if !enabled {
		resettable := readiness == "" || readiness == terminalproto.Ready ||
			readiness == terminalproto.TmuxUnavailable || readiness == terminalproto.SupervisorUnavailable ||
			readiness == terminalproto.CapacityReached || readiness == terminalproto.Reconnecting
		if resettable {
			if osName == "unknown" {
				readiness = terminalproto.Unsupported
			} else {
				readiness = terminalproto.DisabledLocally
			}
		}
	}
	if enabled && readiness == terminalproto.DisabledLocally {
		readiness = terminalproto.SupervisorUnavailable
	}
	username := "unknown"
	if current, err := user.Current(); err == nil && current.Username != "" {
		username = current.Username
	}
	launch := cfg.launch && cfg.TerminalSession != nil && cfg.LaunchTools != nil && (osName == "linux" || osName == "darwin")
	var tools []string
	if launch {
		tools = launchTools(cfg)
	}
	// Worktrees need launch (a run starts an agent in one), the negotiated
	// worktree-v1 and git on PATH.
	worktree := launch && cfg.worktree && cfg.GitAvailable != nil && cfg.GitAvailable()
	// Browse and branches act on this machine's folders for the controller,
	// so they need terminal access on as well as their negotiated feature:
	// browse also the local folder-browse switch on, branches worktrees.
	control := cfg.TerminalSession != nil && (osName == "linux" || osName == "darwin")
	// Descriptors are read once, and only on a connection that negotiated them.
	var described []terminalproto.ACPAgent
	canDescribe := cfg.acpAgents && cfg.acp && control && enabled
	if canDescribe && cfg.StructuredAgents != nil {
		for _, entry := range cfg.StructuredAgents() {
			if entry.Tool == "antigravity" && !cfg.antigravityACP {
				continue
			}
			// Only a controller that applies the per-account setting can hide a
			// gated agent, so toward any other it stays unverified.
			if !cfg.chatGate && slices.Contains(terminalproto.GatedChatTools(), entry.Tool) {
				entry = terminalproto.ACPAgent{Tool: entry.Tool, Adapter: entry.Adapter, State: "unverified"}
			}
			described = append(described, entry)
		}
	}
	// Chats are available when OpenCode is installed (what a controller without
	// descriptors assumes) or when a reviewed adapter reports itself available
	// for a tool installed here, so Claude does not need OpenCode.
	chatTool := slices.Contains(tools, "opencode")
	for _, entry := range described {
		usable := entry.Valid() && entry.State == "available"
		if usable && slices.Contains(tools, entry.Tool) {
			chatTool = true
		}
	}
	acp := cfg.acp && control && enabled && chatTool
	// A switch stands on chats, their history and a launchable chat agent.
	sessionMode := acp && cfg.acpHistory && cfg.sessionMode && launch && slices.ContainsFunc(tools, terminalproto.ReviewedChatTool)
	var software []terminalproto.SoftwareEntry
	softwareEnabled := cfg.software && cfg.Software != nil
	if softwareEnabled && control {
		software = softwareEntries(cfg)
	}
	var chatAgents *[]terminalproto.ACPAgent
	canDescribeAgents := cfg.acpAgents && cfg.acp && control && enabled
	if canDescribeAgents {
		entries := []terminalproto.ACPAgent{}
		{
			seen := map[string]bool{}
			for _, entry := range described {
				valid := entry.Valid() && !seen[entry.Tool]
				if !valid || len(entries) >= terminalproto.MaxACPAgents {
					continue
				}
				seen[entry.Tool] = true
				if entry.State == "available" {
					if !acp || !slices.Contains(tools, entry.Tool) {
						continue
					}
					entry.History = entry.History && cfg.acpHistory
					entry.Images = entry.Images && cfg.acpImages
					entry.Model = entry.Model && cfg.acpModel
					entry.Approval = entry.Approval && cfg.acpApproval
					if !cfg.acpAgentMode {
						entry.Modes = nil
					}
					if !cfg.acpAgentOptions {
						entry.Options = nil
					}
					if !cfg.acpAgentReattach {
						entry.Reattach = false
					}
					entry.Questions = entry.Questions && cfg.acpQuestion
				}
				entries = append(entries, entry)
			}
		}
		chatAgents = &entries
	}
	// In-place reattach has always covered OpenCode when chat-reattach-v1 was
	// negotiated. Another agent needs the per-agent claim as well, and only
	// when its own available descriptor asks for it here (after the claim was
	// stripped for a peer that did not negotiate it).
	reattachable := slices.Contains(tools, "opencode")
	if chatAgents != nil {
		for _, entry := range *chatAgents {
			if entry.State == "available" && entry.Reattach && slices.Contains(tools, entry.Tool) {
				reattachable = true
			}
		}
	}
	return terminalproto.Capabilities{
		ACPAgents: chatAgents,
		Launch:    launch,
		Resume:    launch && cfg.resume,
		AgentsV2:  cfg.agentsV2,
		// Only on a connection that negotiated effort-levels-v1: an older
		// controller's strict decoder would refuse the field.
		EffortLevels: launch && cfg.effortLevels,
		// Likewise only on a connection that negotiated terminal-provider-v1.
		TerminalProvider: launch && cfg.terminalProvider,
		Yolo:             launch && cfg.agentsV2 && enabled && cfg.yoloAllowed,
		OSVersion:        reportedOSVersion(cfg.agentsV2),
		Tools:            tools,
		Worktree:         worktree,
		Browse:           cfg.browse && control && enabled && cfg.browseAllowed,
		// Only on a connection that negotiated browse-v1: an older
		// controller's strict decoder would refuse the field.
		BrowseOff:       cfg.browse && control && enabled && !cfg.browseAllowed,
		Clipboard:       cfg.clipboard && control && enabled && cfg.clipboardAllowed,
		Uploads:         cfg.uploads && control && enabled && cfg.uploadsAllowed,
		UploadsOff:      cfg.uploads && control && enabled && !cfg.uploadsAllowed,
		Models:          cfg.models && control && enabled && cfg.modelsAllowed,
		ModelsOff:       cfg.models && control && enabled && !cfg.modelsAllowed,
		ModelsRefresh:   cfg.models && cfg.modelsRefresh && control && enabled && cfg.modelsAllowed,
		ModelsDetail:    cfg.models && cfg.modelsDetail && control && enabled && cfg.modelsAllowed,
		ACP:             acp,
		ACPWorktree:     acp && worktree && cfg.acpWorktree,
		ACPHistory:      acp && cfg.acpHistory,
		ACPModel:        acp && cfg.acpModel,
		ACPLiveControls: acp && cfg.acpLiveControls,
		ACPStartOptions: acp && cfg.acpLiveControls && cfg.acpStartOptions,
		ACPProvider:     acp && cfg.acpLiveControls && cfg.acpProvider,
		ACPProviderKeep: acp && cfg.acpLiveControls && cfg.acpProvider && cfg.acpProviderKeep,
		ACPCommands:     acp && cfg.acpLiveControls && cfg.acpCommands,
		ACPPreviews:     acp && cfg.acpPreviews,
		// Only on a connection that negotiated acp-usage-v1 and acp-usage-v2: an older controller's strict decoder would
		// refuse the field, and without v1 the dispatcher reports no usage at all.
		ACPUsage: acp && cfg.acpUsage && cfg.acpUsageV2,
		// Only when a descriptor lists a mode, so the flag never appears without one.
		ACPAgentMode: acp && cfg.acpAgentMode && anyModes(chatAgents),
		// Only when a descriptor lists another option, so the flag never appears
		// without one.
		ACPAgentOptions: acp && cfg.acpAgentOptions && anyOptions(chatAgents),
		// Only when a descriptor claims it, so the flag never appears without one.
		ACPAgentReattach: acp && cfg.acpAgentReattach && anyReattach(chatAgents),
		ACPImages:        acp && cfg.acpImages,
		ACPLongPrompt:    acp && cfg.acpLongPrompt,
		// Only on a connection that negotiated session-mcp: a structured
		// create may then carry reet's own MCP server for its agent.
		SessionMCP:  acp && cfg.sessionMCP,
		ACPApproval: acp && cfg.acpApproval,
		// Only on a connection that negotiated session-mode-v1, with chats and
		// their history, and only when a chat agent can be launched in a
		// terminal: a switch opens that agent's TUI. NativeView stays OpenCode's.
		NativeView:  acp && cfg.nativeView && launch && slices.Contains(tools, "opencode"),
		SessionMode: sessionMode,
		// Only with SessionMode, so the flag never appears without it.
		SessionModeAgents: sessionMode && cfg.sessionModeAgents,
		SessionModeEffort: sessionMode && cfg.sessionModeEffort,
		// Only on a connection that negotiated chat-reattach-v1, with chats and
		// their history, and for an agent that can reopen its stored
		// conversation: OpenCode, or one whose descriptor claims it.
		ChatReattach:    acp && cfg.acpHistory && cfg.chatReattach && reattachable,
		ACPQuestions:    acp && cfg.acpQuestion,
		Inspect:         cfg.inspect && control && enabled,
		InspectRequired: cfg.inspectRequired && control && enabled,
		InspectPull:     cfg.inspectPull && control && enabled,
		InspectFollow:   cfg.inspectFollow && control && enabled,
		TerminalCommand: cfg.terminalCommand && control && enabled,
		ShellDir:        cfg.shellDir && control && enabled,
		With:            cfg.with && control && enabled && launch,
		// The live folder is read for every running session, as attention
		// is, so it follows terminal control alone.
		DeskShell: cfg.deskShell && control,
		// Said while terminal access is off or the machine is locked too, so
		// a log that runs can still be stopped; starting one is refused there.
		PaneLog: cfg.paneLog && control,
		// The question is read with attention, for every running session;
		// whether an answer may be typed is the machine's terminal switch,
		// checked per answer.
		TerminalQuestion: cfg.terminalQuestion && control,
		Attention:        cfg.attention && control,
		Branches:         cfg.branches && worktree && enabled,
		BranchPrune:      cfg.branchPrune && worktree && enabled,
		BranchSync:       cfg.branchSync && worktree && enabled,
		// Fetching a worktree's base is part of making one, so it follows
		// Worktree, not enabled: a machine that makes worktrees fetches them.
		BaseFresh: cfg.baseFresh && worktree,
		// Cloning makes a project folder for runs, so it follows Worktree as
		// fetching a base does; it also needs gh, whose sign-in is what the
		// clone authenticates with, and terminal access on, as BranchSync does,
		// so a machine with access off is not offered. The sign-in itself, and
		// the machine's consent, are checked per clone.
		RepoClone: cfg.repoClone && worktree && enabled && cfg.GHAvailable != nil && cfg.GHAvailable(),
		// Reporting on a clone and deleting it need git only, never gh or the
		// network, so they do not follow RepoClone: a machine that lost gh can
		// still remove a clone. Terminal access must be on, as for a clone.
		RepoCloneRemove: cfg.repoCloneRemove && worktree && enabled,
		// A status that fetches reaches github.com with the machine's gh
		// sign-in, as a clone does, so it is offered where a clone is.
		RepoCloneFetch: cfg.repoCloneFetch && cfg.repoCloneRemove && worktree && enabled && cfg.GHAvailable != nil && cfg.GHAvailable(),
		// Listing repositories reads what the machine's gh sign-in reaches, to
		// offer them for a clone, so it is offered exactly where RepoClone is.
		RepoList: cfg.repoList && worktree && enabled && cfg.GHAvailable != nil && cfg.GHAvailable(),
		// Issues are read with the same sign-in, so they are offered there too.
		RepoIssues: cfg.repoIssues && worktree && enabled && cfg.GHAvailable != nil && cfg.GHAvailable(),
		// Reading a sign-in follows terminal access: a machine with access
		// off is not asked, and says so if it is.
		AgentAccounts: cfg.agentAccounts && control && enabled,
		Software:      software,
		SoftwareApply: cfg.softwareApply && control && enabled,
		DiskCleanup:   cfg.diskCleanup && control && enabled,
		// A setup copy reads and writes files as a terminal could, so each
		// step follows terminal access; writing also needs allow-apply,
		// which the machine checks per request.
		SetupRead:     cfg.setupRead && control && enabled,
		SetupApply:    cfg.setupApply && control && enabled,
		SetupRollback: cfg.setupRollback && control && enabled,
		// Mirror first only refines an apply, so it follows SoftwareApply.
		SoftwareMirrorFirst: cfg.mirrorFirst && control && enabled,
		Locked:              cfg.machineLock && cfg.locked,
		LockedAt:            lockedAt(cfg),
		VMHost:              vmHost(cfg),
		// A VM is for a session, so making one follows terminal access.
		VMMake: cfg.vmMake && control && enabled && vmHost(cfg) != nil,
		// Ending one does not need VMs on: off stops new VMs, not the
		// ending of old ones. It needs a machine that has the VM code.
		VMEnd: cfg.vmEnd && control && enabled && cfg.VMHost != nil,
		// Starting one it kept follows making one: only while VMs are on.
		VMAgain: cfg.vmAgain && control && enabled && vmHost(cfg) != nil,
		// Making the template again follows making a VM: only while VMs are on.
		VMTemplate: cfg.vmAgents && control && enabled && vmHost(cfg) != nil,
		// Limits are changed from the controller only where it may make a VM: a terminal there could change them too.
		VMLimits: cfg.vmLimits && control && enabled && vmHost(cfg) != nil,
		// Kept on the machine for its sessions, so it follows terminal access, with or without VMs.
		ProjectVars:      cfg.projectVars && control && enabled,
		ProjectVarsStart: cfg.projectVarsStart && control && enabled,
		SharedVMVars:     cfg.sharedVMVars && cfg.projectVarsVM && control && enabled,
		ProjectVarsVM:    cfg.projectVarsVM && control && enabled,
		// A merge changes a folder as a terminal could, so it follows terminal access, not VMs being on.
		ProjectWork:     cfg.projectWork && control && enabled,
		TerminalControl: cfg.TerminalSession != nil,
		CommandHistory:  cfg.commandHistory && cfg.TerminalSession != nil && (osName == "linux" || osName == "darwin"),
		ProtocolVersion: terminalproto.Version,
		OS:              osName,
		OSUser:          username,
		TerminalEnabled: enabled,
		HealthEnabled:   true,
		Readiness:       readiness,
	}
}

// HealthReport converts a sample at the given sequence. SampledAt is host time
// for diagnostics only; the controller uses receipt time for freshness.
func (s Sample) HealthReport(instance string, sequence int64) terminalproto.HealthReport {
	sampledAt := s.SampledAt
	if sampledAt.IsZero() {
		sampledAt = time.Now()
	}
	scope := s.Scope
	if scope != "host" && scope != "container" {
		scope = "host"
	}
	cpu := s.CPUPercent
	if cpu.Value == nil && cpu.Reason == "" {
		cpu.Reason = terminalproto.CollectionFailed
	}
	memory := fillCapacity(s.Memory)
	disk := fillCapacity(s.Disk)
	uptime := s.HostUptimeSeconds
	if uptime.Value == nil && uptime.Reason == "" {
		uptime.Reason = terminalproto.CollectionFailed
	}
	return terminalproto.HealthReport{
		SchemaVersion:     terminalproto.Version,
		Sequence:          sequence,
		AgentInstanceID:   instance,
		SampledAt:         sampledAt.UnixMilli(),
		Scope:             scope,
		CPUPercent:        cpu,
		Memory:            memory,
		Disk:              disk,
		Filesystems:       s.Filesystems,
		HostUptimeSeconds: uptime,
	}
}

func fillCapacity(capacity terminalproto.CapacityReading) terminalproto.CapacityReading {
	if capacity.Total.Value == nil && capacity.Total.Reason == "" {
		capacity.Total.Reason = terminalproto.CollectionFailed
	}
	if capacity.Available.Value == nil && capacity.Available.Reason == "" {
		capacity.Available.Reason = terminalproto.CollectionFailed
	}
	return capacity
}

func anyModes(agents *[]terminalproto.ACPAgent) bool {
	if agents == nil {
		return false
	}
	for _, a := range *agents {
		if len(a.Modes) > 0 {
			return true
		}
	}
	return false
}

func anyOptions(agents *[]terminalproto.ACPAgent) bool {
	if agents == nil {
		return false
	}
	for _, a := range *agents {
		if len(a.Options) > 0 {
			return true
		}
	}
	return false
}

func anyReattach(agents *[]terminalproto.ACPAgent) bool {
	if agents == nil {
		return false
	}
	for _, a := range *agents {
		if a.Reattach {
			return true
		}
	}
	return false
}

// fetches reports whether a body is a clone status that asks the machine to
// fetch from GitHub first.
func fetches(body terminalproto.Body) bool {
	status, ok := body.(*terminalproto.RepoCloneStatus)
	return ok && status.Fetch
}
