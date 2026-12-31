package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// agreedControlFeatures is the feature list this connection negotiates: every
// private control feature, with agents-v2 only for a machine that claims it.
func agreedControlFeatures(c terminalproto.Capabilities) string {
	features := []string{terminalproto.CommandHistoryFeature, terminalproto.LaunchFeature, terminalproto.ResumeFeature, terminalproto.WorktreeFeature, terminalproto.BrowseFeature, terminalproto.BranchesFeature, terminalproto.BranchPruneFeature, terminalproto.BranchSyncFeature, terminalproto.BaseFreshFeature, terminalproto.ClipboardFeature, terminalproto.UploadFeature, terminalproto.ModelsFeature, terminalproto.ModelsRefreshFeature, terminalproto.ModelsDetailFeature, terminalproto.ACPFeature, terminalproto.ACPWorktreeFeature, terminalproto.ACPAgentsFeature, terminalproto.ACPHistoryFeature, terminalproto.ACPApprovalFeature, terminalproto.SessionModeFeature, terminalproto.SessionModeAgentsFeature, terminalproto.SessionModeEffortFeature, terminalproto.NativeViewFeature, terminalproto.ChatReattachFeature, terminalproto.ChatReattachDetailFeature, terminalproto.ACPQuestionFeature, terminalproto.ACPModelFeature, terminalproto.ACPModelCatalogueFeature, terminalproto.ACPLiveControlsFeature, terminalproto.ACPStartOptionsFeature, terminalproto.ACPProviderFeature, terminalproto.ACPProviderKeepFeature, terminalproto.ACPCommandsFeature, terminalproto.ACPPreviewsFeature, terminalproto.ACPUsageFeature, terminalproto.ACPUsageV2Feature, terminalproto.ACPBackgroundFeature, terminalproto.ACPRequestAgeFeature, terminalproto.ACPAgentModeFeature, terminalproto.ACPAgentOptionsFeature, terminalproto.ACPAgentReattachFeature, terminalproto.ACPToolDetailsFeature, terminalproto.ACPImageFeature, terminalproto.ACPLongPromptFeature, terminalproto.ShellDirFeature, terminalproto.WithFeature, terminalproto.DeskShellFeature, terminalproto.AttentionFeature, terminalproto.SoftwareFeature, terminalproto.SoftwareApplyFeature, terminalproto.SoftwareMirrorFirstFeature, terminalproto.ProgressFeature, terminalproto.InspectFeature, terminalproto.InspectRequiredFeature, terminalproto.InspectPullFeature, terminalproto.InspectFollowFeature, terminalproto.AntigravityFeature, terminalproto.AntigravityACPFeature, terminalproto.CopilotFeature, terminalproto.EffortLevelsFeature, terminalproto.TerminalProviderFeature, terminalproto.ChatGateFeature, terminalproto.RepoCloneFeature, terminalproto.AgentAccountsFeature, terminalproto.AgentAccountIdentityFeature, terminalproto.OllamaAccountFeature, terminalproto.TerminalCommandFeature, terminalproto.RepoCloneRemoveFeature, terminalproto.RepoCloneFetchFeature, terminalproto.RepoCloneDetailFeature, terminalproto.RepoListFeature, terminalproto.RepoIssuesFeature, terminalproto.TerminalQuestionFeature, terminalproto.MachineLockFeature, terminalproto.SetupReadFeature, terminalproto.SetupApplyFeature, terminalproto.SetupRollbackFeature, terminalproto.ReconcilePartialFeature, terminalproto.PaneLogFeature, terminalproto.SessionMCPFeature, terminalproto.FilesystemFeature, terminalproto.DiskCleanupFeature, terminalproto.VMHostFeature, terminalproto.VMMakeFeature, terminalproto.VMEndFeature, terminalproto.VMAgainFeature, terminalproto.VMOnlyFeature, terminalproto.VMCopyFeature, terminalproto.VMAgentsFeature, terminalproto.VMLimitsFeature, terminalproto.ProjectWorkFeature, terminalproto.ProjectVarsFeature, terminalproto.ProjectVarsStartFeature}
	if c.AgentsV2 {
		features = append(features, terminalproto.AgentsFeature)
	}
	return strings.Join(features, ",")
}

// privateControlFeatures is what the route advertises: the most a machine can agree.
var privateControlFeatures = agreedControlFeatures(terminalproto.Capabilities{AgentsV2: true})

// privateControl upgrades the exact private control route, authenticates the
// enrollment, assigns a connection generation, and then services typed control
// messages. The listener context, not a header, proves the transport.
// isPeerReply lists the terminal and chat messages the broker may receive.
// Health, probe and hello messages are handled before this check.
func isPeerReply(body terminalproto.Body) bool {
	switch body.(type) {
	case *terminalproto.Result, *terminalproto.Reconcile, *terminalproto.SessionChanged,
		*terminalproto.WorktreeState, *terminalproto.WorktreeResult,
		*terminalproto.BrowseResult, *terminalproto.BranchesResult, *terminalproto.ModelsResult,
		*terminalproto.NativeViewResult, *terminalproto.PaneLogState, *terminalproto.ACPEvent, *terminalproto.ACPControlResult, *terminalproto.ACPPreviewResult, *terminalproto.InspectResult,
		*terminalproto.RepoCloneResult, *terminalproto.RepoCloneState, *terminalproto.RepoCloneRemoved, *terminalproto.RepoListResult, *terminalproto.RepoIssuesResult,
		// A kind left off this list ends the machine's connection the moment
		// the machine sends it, answer or not. Every answer and note a machine
		// may send belongs here; TestPrivateControlKeepsTheLinkForEveryMachineAnswer
		// sends each one over a real connection.
		*terminalproto.LaunchProgress, *terminalproto.BaseCheckResult,
		*terminalproto.BranchSyncResult, *terminalproto.BranchPrunePlanResult, *terminalproto.BranchPruneResult,
		*terminalproto.SoftwareApplyResult, *terminalproto.DiskCleanupResult, *terminalproto.AccountsResult, *terminalproto.SetupFleetResult, *terminalproto.VMMakeResult, *terminalproto.VMEndResult, *terminalproto.VMTemplateResult, *terminalproto.VMLimitsResult, *terminalproto.ProjectVarsResult:
		return true
	}
	return false
}

func (s *server) privateControl(w http.ResponseWriter, r *http.Request) {
	if !s.privateCredentials() {
		writeErr(w, http.StatusForbidden, "private connections require an authenticated instance")
		return
	}
	uid, agent, err := s.st.AuthenticateRemoteAgent(r.Header.Get("X-Reet-Agent"), r.Header.Get("X-Reet-Agent-Key"), r.Header.Get("X-Reet-Version"))
	if err != nil {
		refuseMachine(w, err)
		return
	}
	if !s.tokenStillLive(r, uid, agent) {
		writeErr(w, http.StatusForbidden, tokenRefusal)
		return
	}
	w.Header().Set(terminalproto.FeatureHeader, privateControlFeatures)
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(terminalproto.MaxControlBytes)
	defer conn.CloseNow()

	readCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	kind, data, err := conn.Read(readCtx)
	cancel()
	if err != nil || kind != websocket.MessageText {
		_ = conn.Close(websocket.StatusPolicyViolation, "handshake required")
		return
	}
	handshake, err := terminalproto.DecodeHandshake(data)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid handshake")
		return
	}
	// Agree the connection's features first and validate the hello against
	// them: a machine that does not claim agents-v2 cannot store v2 tools or an
	// OS version.
	connectionFeatures := agreedControlFeatures(handshake.Capabilities)
	if handshake.Capabilities.ValidateFor(connectionFeatures) != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid capabilities")
		return
	}
	if !handshake.Capabilities.HealthEnabled {
		_ = conn.Close(websocket.StatusPolicyViolation, "health reporting is disabled")
		return
	}
	handshake.Capabilities = plausibleLockTime(handshake.Capabilities, time.Now())
	caps, err := s.st.BeginRemoteConnectionFor(uid, agent.ID, handshake.AgentInstanceID, handshake.Capabilities)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "connection rejected")
		return
	}
	storagePeer := terminalproto.ParseFeatures(r.Header.Get(terminalproto.FeatureHeader)).Has(terminalproto.FilesystemFeature)
	var storageTargets []terminalproto.FilesystemTarget
	if storagePeer && caps.Capabilities.TerminalEnabled && !caps.Capabilities.Locked {
		storageTargets = s.filesystemTargets(uid, agent.ID, agent.Host)
	}
	reply, err := terminalproto.EncodeHandshakeReply(terminalproto.HandshakeReply{
		ProtocolVersion:   terminalproto.Version,
		RequestID:         handshake.RequestID,
		Generation:        caps.Generation,
		FilesystemTargets: storageTargets,
	})
	if err != nil {
		_ = conn.Close(websocket.StatusInternalError, "connection rejected")
		return
	}
	var writeMu sync.Mutex
	// A caller that gives up, such as the page of a chat the person has just
	// left, must not end the link that every session on this machine shares:
	// see agenthealth.WriteControl.
	write := func(ctx context.Context, payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return agenthealth.WriteControl(ctx, conn, payload, 5*time.Second)
	}
	if err := write(r.Context(), reply); err != nil {
		return
	}
	var storageMu sync.Mutex
	targetsChecked := time.Now()
	send := func(ctx context.Context, message terminalproto.Message) error {
		if probe, ok := message.Body.(terminalproto.Probe); storagePeer && ok {
			storageMu.Lock()
			if time.Since(targetsChecked) >= 2*time.Minute {
				targetsChecked = time.Now()
				// Only share directories with the current, consented
				// connector generation, as with the initial handshake.
				targets := []terminalproto.FilesystemTarget{}
				current, err := s.st.RemoteCapabilitiesFor(uid, agent.ID)
				if err == nil && current.Generation == caps.Generation && current.Capabilities.TerminalEnabled && !current.Capabilities.Locked {
					targets = append(targets, s.filesystemTargets(uid, agent.ID, agent.Host)...)
				}
				probe.FilesystemTargets = &targets
				message.Body = probe
			}
			storageMu.Unlock()
		}
		payload, err := terminalproto.Encode(message)
		if err != nil {
			return err
		}
		return write(ctx, payload)
	}
	hubConn, err := s.healthHub.Connect(uid, agent.ID, caps.Generation, handshake.AgentInstanceID, caps.Capabilities, send)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "connection rejected")
		return
	}
	defer hubConn.Close()
	// Ten minutes on, the machine's owner is told if it has not come back.
	defer func() { s.machineDisconnected(uid, agent.ID, time.Now()) }()
	peer, err := s.terminals.Connect(uid, agent.ID, caps.Generation, s.terminalEnabled() && caps.Capabilities.TerminalControl && caps.Capabilities.TerminalEnabled && caps.Capabilities.Readiness == terminalproto.Ready, terminalbroker.Sender(send))
	if err != nil {
		return
	}
	defer peer.Close()
	// Re-read after registration: a live start/stop can race the initial
	// capability calculation and its reset snapshot.
	peer.Capabilities(s.terminalEnabled() && caps.Capabilities.TerminalControl && caps.Capabilities.TerminalEnabled && caps.Capabilities.Readiness == terminalproto.Ready)
	peer.SetTrafficObserver(hubConn.ReportTraffic)
	peerCtx, peerCancel := context.WithCancel(r.Context())
	var peerWorkers sync.WaitGroup
	defer func() { peerCancel(); peerWorkers.Wait() }()
	if s.terminalEnabled() && caps.Capabilities.TerminalControl {
		peerWorkers.Add(1)
		go func() { defer peerWorkers.Done(); _ = peer.Synchronize(peerCtx) }()
	}
	booted := agent.ParentID == "" // Whether a VM has said when it started, which only a new connection can change.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-hubConn.Done():
			conn.CloseNow()
		case <-peer.Done():
			conn.CloseNow()
		case <-done:
		}
	}()
	for {
		kind, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		if kind != websocket.MessageText {
			return
		}
		message, err := terminalproto.Decode(data)
		if err != nil || message.Generation != caps.Generation {
			return
		}
		switch body := message.Body.(type) {
		case *terminalproto.HealthReport:
			if body.AgentInstanceID != handshake.AgentInstanceID {
				return
			}
			now := time.Now()
			if up := body.HostUptimeSeconds.Value; !booted && up != nil {
				booted = s.st.VMBootedFor(uid, agent.ID, now.Add(-time.Duration(*up*float64(time.Second))).UnixMilli()) == nil
			}
			if !storagePeer && len(body.Filesystems) != 0 {
				return
			}
			if hubConn.Report(*body, now) && len(body.Filesystems) != 0 {
				s.observeFilesystems(uid, agent.ID, agent.Host, body.Scope, body.Filesystems, now)
			}
		case *terminalproto.ProbeResult:
			hubConn.ProbeResult(*body, time.Now())
		case *terminalproto.Hello:
			if body.Capabilities.ValidateFor(connectionFeatures) != nil {
				return
			}
			if body.AgentInstanceID != handshake.AgentInstanceID {
				return
			}
			body.Capabilities = plausibleLockTime(body.Capabilities, time.Now())
			if err := s.st.UpdateRemoteCapabilitiesFor(uid, agent.ID, body.AgentInstanceID, caps.Generation, body.Capabilities); err != nil {
				return
			}
			hubConn.UpdateCapabilities(body.Capabilities)
			peer.Capabilities(s.terminalEnabled() && body.Capabilities.TerminalControl && body.Capabilities.TerminalEnabled && body.Capabilities.Readiness == terminalproto.Ready)
			if s.terminalEnabled() && body.Capabilities.TerminalControl {
				peerWorkers.Add(1)
				go func() { defer peerWorkers.Done(); _ = peer.Synchronize(peerCtx) }()
			}
		default:
			if !isPeerReply(message.Body) {
				return
			}
			// A browse, branches or models answer that comes after its request
			// gave up is dropped by the broker; it does not end the connection.
			if !s.terminalEnabled() {
				continue
			}
			if err := peer.Receive(message); err != nil {
				return
			}
		}
	}
}

// lockTimeSkew is how far ahead of this controller's clock a machine's lock
// time may be and still be believed.
const lockTimeSkew = 5 * time.Minute

// plausibleLockTime drops a lock time from the future, keeping the lock: a
// machine's clock can be wrong, and the time is only ever shown.
func plausibleLockTime(c terminalproto.Capabilities, now time.Time) terminalproto.Capabilities {
	if c.LockedAt > now.Add(lockTimeSkew).Unix() {
		c.LockedAt = 0
	}
	return c
}
