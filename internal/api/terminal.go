package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) registerTerminalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/machines/{agentId}/disk-cleanup", s.terminal(s.sameOriginRead(s.machineDiskCleanup)))
	mux.HandleFunc("POST /api/v2/machines/{agentId}/disk-cleanup", s.terminal(s.machineDiskCleanup))
	mux.HandleFunc("GET /api/v2/terminal/commands", s.terminalAccess(s.terminalCommands, true))
	mux.HandleFunc("POST /api/v2/terminal/commands", s.terminalAccess(s.terminalCommandSave, true))
	mux.HandleFunc("PATCH /api/v2/terminal/commands/{id}", s.terminalAccess(s.terminalCommandSave, true))
	mux.HandleFunc("DELETE /api/v2/terminal/commands/{id}", s.terminalAccess(s.terminalCommandDelete, true))
	mux.HandleFunc("GET /api/v2/terminal/prompts", s.terminalAccess(s.terminalPrompts, true))
	mux.HandleFunc("POST /api/v2/terminal/prompts", s.terminalAccess(s.terminalPromptSave, true))
	mux.HandleFunc("PATCH /api/v2/terminal/prompts/{id}", s.terminalAccess(s.terminalPromptSave, true))
	mux.HandleFunc("DELETE /api/v2/terminal/prompts/{id}", s.terminalAccess(s.terminalPromptDelete, true))
	mux.HandleFunc("GET /api/v2/terminal/status", s.terminal(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.terminalStatus())
	}))
	mux.HandleFunc("GET /api/v2/terminal/machines", s.terminal(s.terminalMachines))
	mux.HandleFunc("GET /api/v2/machines/{agentId}/yolo", s.terminalAccess(s.terminalMachineYolo, true))
	mux.HandleFunc("POST /api/v2/machines/{agentId}/uploads", s.terminal(s.terminalLaunchUpload))
	mux.HandleFunc("GET /api/v2/machines/{agentId}/launch-progress/{requestId}", s.terminal(s.terminalLaunchProgress))
	mux.HandleFunc("GET /api/v2/machines/{agentId}/base-check", s.terminal(s.sameOriginRead(s.machineBaseCheck)))
	mux.HandleFunc("GET /api/v2/terminal/sessions", s.terminal(s.terminalSessions))
	mux.HandleFunc("POST /api/v2/terminal/sessions", s.terminal(s.terminalCreate))
	mux.HandleFunc("PATCH /api/v2/terminal/sessions/{id}", s.terminal(s.terminalRename))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/end", s.terminal(s.terminalEnd))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/answer", s.terminal(s.terminalAnswer))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/log", s.terminal(s.terminalPaneLog))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/archive", s.terminalAccess(s.terminalArchive, true))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/seen", s.terminalAccess(s.terminalSessionSeen, true))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/native-view", s.terminal(s.terminalNativeView))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/attachments", s.terminal(s.terminalAttachment))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/uploads", s.terminal(s.terminalUpload))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/history", s.terminal(s.terminalHistory))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/command-history", s.terminal(s.terminalCommandHistory))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/inspect", s.terminal(s.terminalInspect))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/prompt", s.terminalAccess(s.terminalPrompt, true))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/skills", s.terminal(s.terminalSessionSkills))
	mux.HandleFunc("GET /api/v2/machines/{agentId}/skills", s.terminal(s.sameOriginRead(s.machineSkills)))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/skills/used", s.terminal(s.terminalSkillUsed))
	mux.HandleFunc("GET /api/v2/terminal/socket", s.terminal(s.terminalSocket))
	mux.HandleFunc("POST /api/v2/terminal/worktrees/status", s.terminal(s.terminalWorktreeStatus))
	mux.HandleFunc("POST /api/v2/terminal/worktrees/remove", s.terminal(s.terminalWorktreeRemove))
	s.registerTerminalChatRoutes(mux)
}

// Deliberately accounts-only in v1. Single-token, anonymous, API and MCP
// principals cannot inherit interactive shell access from the default owner.
// No auth middleware bypass is required, even for the exact socket handler.
func (s *server) terminal(next http.HandlerFunc) http.HandlerFunc {
	return s.terminalAccess(next, false)
}

// Only controller-local metadata handlers opt out of execution availability. Account,
// role, cookie-only and canonical-origin checks still apply to every route.
func (s *server) terminalAccess(next http.HandlerFunc, allowDisabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.authMode != AuthAccounts || requestToken(r) != "" {
			writeErr(w, 403, "terminal access requires an account browser session")
			return
		}
		u, ok := s.sessionUser(r)
		if !ok || u.Role == "viewer" {
			writeErr(w, 403, "terminal access requires an active browser session")
			return
		}
		// Always reject URL credentials, including an empty query on the stream.
		credentialsInQuery := r.URL.Query().Has("t") || r.URL.Query().Has("ticket")
		socketQuery := r.URL.Path == "/api/v2/terminal/socket" && (r.URL.RawQuery != "" || r.URL.ForceQuery)
		if credentialsInQuery || socketQuery {
			writeErr(w, 400, "terminal credentials must not appear in URLs")
			return
		}
		metadata := r.Method == http.MethodGet && (r.URL.Path == "/api/v2/terminal/status" || r.URL.Path == "/api/v2/terminal/machines" || r.URL.Path == "/api/v2/terminal/sessions")
		restricted := !metadata && !allowDisabled
		if restricted && !s.terminalEnabled() {
			writeErr(w, 403, "remote terminals are disabled by the server; monitoring and local shells remain available")
			return
		}
		if r.Method != http.MethodGet || r.URL.Path == "/api/v2/terminal/socket" {
			if !s.terminalOrigin(r) {
				writeErr(w, 403, "terminal origin is not allowed")
				return
			}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, u)))
	}
}
func (s *server) terminalConfigured() bool {
	enabled := s.remoteTerminals
	if override := s.terminalOverride.Load(); override != nil {
		enabled = *override
	}
	return enabled
}
func (s *server) terminalEnabled() bool {
	return s.terminalConfigured() && s.authMode == AuthAccounts && s.terminalOriginConfigured()
}
func (s *server) terminalOriginConfigured() bool { return validTerminalOrigin(s.publicOrigin()) }
func validTerminalOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	noCredentials := u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
	plainPath := u.Path == "" || u.Path == "/"
	validOrigin := noCredentials && plainPath
	if !validOrigin {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}
func (s *server) terminalUnavailableReason() string {
	return s.terminalStatus().Reason
}

type terminalControllerStatus struct {
	Configured bool   `json:"configured"`
	Available  bool   `json:"available"`
	Reason     string `json:"reason"`
}

func (s *server) terminalStatus() terminalControllerStatus {
	status := terminalControllerStatus{Configured: s.terminalConfigured()}
	switch {
	case !status.Configured:
		status.Reason = "disabled"
	case s.authMode != AuthAccounts:
		status.Reason = "accounts_required"
	case !s.terminalOriginConfigured():
		status.Reason = "https_required"
	default:
		status.Available = true
	}
	return status
}
func (s *server) terminalOrigin(r *http.Request) bool {
	u, err := url.Parse(s.publicOrigin())
	if err != nil {
		return false
	}
	noCredentials := u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
	validScheme := u.Scheme == "https" || u.Scheme == "http"
	plainPath := u.Path == "" || u.Path == "/"
	validOrigin := noCredentials && validScheme && plainPath
	if !validOrigin {
		return false
	}
	return r.Header.Get("Origin") == u.Scheme+"://"+u.Host
}
func terminalJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, terminalproto.MaxControlBytes)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		writeErr(w, 400, "invalid terminal request")
		return false
	}
	return true
}

// terminalOptionalJSON decodes an optional body as terminalJSON does: an
// empty body leaves out untouched, anything else must be one valid JSON
// value with no unknown fields.
func terminalOptionalJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, terminalproto.MaxControlBytes))
	if err != nil {
		writeErr(w, 400, "invalid terminal request")
		return false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	return terminalJSON(w, r, out)
}

// machineLocked answers a request the machine refused because its owner
// locked it there, and reports whether it did. Nothing here can lift it.
func machineLocked(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, terminalbroker.ErrLocked) {
		return false
	}
	writeErrCode(w, http.StatusConflict, "machine_locked", "", terminalproto.LockedSentence, "")
	return true
}

func terminalError(w http.ResponseWriter, err error) {
	if machineLocked(w, err) {
		return
	}
	status := 503
	message := "terminal machine is reconnecting; retry after it reconnects"
	switch {
	case errors.Is(err, store.ErrRemoteNotFound), errors.Is(err, terminalbroker.ErrDenied):
		status = 403
		message = "terminal access denied"
	case errors.Is(err, store.ErrTerminalCapacity):
		status = 409
		message = "terminal session limit reached"
	case errors.Is(err, terminalbroker.ErrConflict), errors.Is(err, store.ErrTerminalConflict):
		status = 409
		message = "terminal operation conflicts with current state"
	case errors.Is(err, terminalproto.ErrInvalid):
		status = 400
		message = "invalid terminal request"
	}
	writeErr(w, status, message)
}

// chatOffMessage is the one refusal for a chat whose switch the account has turned off. It names the setting, because
// updating reet on the machine would change nothing.
const chatOffMessage = "This chat is turned off for your account. Turn it on in Settings > Agents."

// terminalMachines lists the machines a start may choose from and, apart, their VMs: a VM is only ever the machine
// of a session that exists, so a page that names one reads it from its own list.
func (s *server) terminalMachines(w http.ResponseWriter, r *http.Request) {
	agents, err := s.st.SyncAgentsWithVMsFor(s.uid(r))
	if err != nil {
		terminalError(w, err)
		return
	}
	machines, vms := []map[string]any{}, []map[string]any{}
	for _, a := range agents {
		gone := a.GoneAt != 0
		item := map[string]any{"agentId": a.ID, "host": a.Host, "ready": !gone && s.terminalEnabled() && s.terminals.Ready(s.uid(r), a.ID), "serverEnabled": s.terminalEnabled(), "locked": false}
		if c, e := s.st.RemoteCapabilitiesFor(s.uid(r), a.ID); e == nil {
			item["capabilities"] = c.Capabilities
			item["locked"] = c.Capabilities.Locked
			if c.Capabilities.LockedAt > 0 {
				item["lockedAt"] = c.Capabilities.LockedAt
			}
		}
		if a.ParentID == "" {
			machines = append(machines, item)
			continue
		}
		item["parentId"] = a.ParentID
		if gone {
			// A destroyed VM's record is kept while it has sessions to read.
			item["gone"] = true
			if a.Origin != "" {
				// What a new VM is made from, for a session that ran here and is carried on.
				item["origin"] = a.Origin
			}
		}
		if a.KeptAt != 0 && !gone {
			// Shut down with its disk: a session asked for there starts it again.
			item["kept"] = true
		}
		vms = append(vms, item)
	}
	writeJSON(w, 200, map[string]any{"machines": machines, "vms": vms})
}

// terminalMachineYolo is the confirmation dialog's gate: whether the machine
// currently reports that it accepts YOLO, and when that was observed.
func (s *server) terminalMachineYolo(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.RemoteCapabilitiesFor(s.uid(r), r.PathValue("agentId"))
	if errors.Is(err, store.ErrRemoteNotFound) {
		writeJSON(w, 200, map[string]any{"accepts": false, "checkedAt": int64(0)})
		return
	}
	if err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"accepts": c.Capabilities.Yolo, "checkedAt": c.ObservedAt})
}

// terminalLaunchProgress reads the stages the machine has reported for one of
// this account's creates that is still running. It is a hint for the page's
// progress view and always answers 200: no stages means the machine reports none.
func (s *server) terminalLaunchProgress(w http.ResponseWriter, r *http.Request) {
	request := r.PathValue("requestId")
	type stage struct {
		Stage string `json:"stage"`
		At    int64  `json:"at"`
	}
	stages := []stage{}
	if terminalproto.ValidID(request) {
		for _, step := range s.terminals.LaunchProgress(s.uid(r), r.PathValue("agentId"), request) {
			stages = append(stages, stage{string(step.Stage), step.At.UnixMilli()})
		}
	}
	writeJSON(w, 200, map[string]any{"stages": stages})
}

func (s *server) terminalSessions(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	sessions, err := s.st.TerminalSessionsForListing(uid, r.URL.Query().Get("session"))
	if err != nil {
		terminalError(w, err)
		return
	}
	for i := range sessions {
		s.terminals.ApplyChatAttention(uid, &sessions[i])
		s.terminals.ApplyTerminalQuestion(uid, &sessions[i])
	}
	writeJSON(w, 200, map[string]any{"sessions": sessions})
}
func (s *server) terminalCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID   string `json:"agentId"`
		RequestID string `json:"requestId"`
		Title     string `json:"title"`
		Cols      int    `json:"cols"`
		Rows      int    `json:"rows"`
		Tool      string `json:"tool"`
		Base      string `json:"base"`
		// PullLatest overrides, for this one start, whether an isolated session
		// starts from GitHub's latest commit for Base (true) or this machine's
		// copy (false). Absent uses the project's setting, else the account's.
		PullLatest *bool  `json:"pullLatest"`
		Effort     string `json:"effort"`
		// Provider is the billing source a Cline chat or terminal session starts on.
		Provider string `json:"provider"`
		Yolo     bool   `json:"yolo"`
		Resume   bool   `json:"resume"`
		Model    string `json:"model"`
		Dir      string `json:"dir"`
		Prompt   string `json:"prompt"`
		// Worktree is a run token chosen by the caller (the Projects run
		// derives it), never generated here: a retried request must carry the
		// same token so the machine adopts the worktree it already made.
		Worktree string `json:"worktree"`
		Project  string `json:"project"`
		// ProjectID is the folder project the session belongs to, checked
		// here and recorded by the controller only; the machine never sees it.
		ProjectID string `json:"projectId"`
		// Structured starts a reviewed chat; trust confirms the repository
		// plugin warning, which OpenCode is the only reviewed tool to read. Both
		// are controller-side choices and are never inferred by the machine.
		Structured bool   `json:"structured"`
		Trust      bool   `json:"trust"`
		ResumeACP  string `json:"resumeAcp"`
		// TitleOrigin says who named a supplied title: the client may claim
		// "prompt" or "fallback" only for the exact title the controller would
		// have chosen. Anything else, or no claim, is the person's own title.
		TitleOrigin string `json:"titleOrigin"`
		// DeskPane is the desk pane a plain shell is opened for (New tab and
		// Split on a desk). On a machine with desk-shell-v1 it goes as
		// Create.Desk.Pane, so the shell keeps that pane's own command history
		// there; an older machine starts the plain shell without it. It only
		// names a history file under the machine user's own ~/.reet folder.
		DeskPane string `json:"deskPane"`
		// With names other saved projects on the same machine for the agent
		// to have as well, each marked "change" (the default) or "reference".
		With []struct {
			ProjectID string `json:"projectId"`
			Label     string `json:"label"`
		} `json:"with"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if in.DeskPane != "" && !terminalproto.ValidID(in.DeskPane) {
		writeErrCode(w, 400, "desk_invalid", "deskPane", "That desk pane can't be used.", "")
		return
	}
	create := terminalproto.Create{Title: in.Title, Cols: in.Cols, Rows: in.Rows, Tool: in.Tool, Model: in.Model, Dir: in.Dir, Prompt: in.Prompt, Worktree: in.Worktree, Project: in.Project, ProjectID: in.ProjectID, Base: in.Base, Effort: in.Effort, Provider: in.Provider, Yolo: in.Yolo, Resume: in.Resume, Structured: in.Structured, Trust: in.Trust, ResumeACP: in.ResumeACP}
	if in.PullLatest != nil {
		create.PullLatest = map[bool]string{true: "yes", false: "no"}[*in.PullLatest]
	}
	// A session started without a title is named from its prompt, or its agent
	// and folder, and the name's owner is recorded with it. Both depend only on
	// the request, so a retry whose reply was lost asks for the same session
	// under the same name and origin.
	create.Title, create.TitleOrigin = terminalproto.ResolveTitle(in.Title, in.TitleOrigin, in.Tool, in.Prompt, in.Dir)
	uid := s.uid(r)
	if gone := s.goneVM(uid, in.AgentID); gone != "" {
		writeErrCode(w, 409, "vm_destroyed", "agentId", gone, "")
		return
	}
	// The project is checked before any machine is asked, so an unknown
	// project is refused the same way whether the machine is online or not.
	// The store checks it again when it reserves the session. A resend of a
	// create already recorded (its reply was lost) skips this check: the
	// store compares its project with the recorded one and answers the
	// session that started, even if the project was removed since.
	if in.ProjectID != "" && !s.terminalCreateRecorded(uid, in.AgentID, in.RequestID) {
		if err := s.st.TerminalProjectCheckFor(uid, in.AgentID, in.ProjectID, in.Dir); err != nil {
			s.terminalCreateError(w, err, uid, in.AgentID, in.Tool)
			return
		}
	}
	// A launch in a saved git repository always gets a worktree of its own.
	s.isolateWorktree(uid, in.AgentID, in.RequestID, &create)
	if len(in.With) > 0 && !s.terminalCreateWith(w, uid, in.AgentID, in.RequestID, in.With, &create) {
		return
	}
	s.terminalCreateDeskPane(uid, in.AgentID, in.DeskPane, &create)
	// Last of this handler's own checks, so a start refused for its project boots nothing. What the broker refuses
	// (the session limit, a launch it will not send) is still found after the VM is back.
	if asleep := s.wakeKeptVM(r.Context(), uid, in.AgentID); asleep != "" {
		writeErrCode(w, 409, "vm_not_started", "agentId", asleep, "")
		return
	}
	session, started, err := s.terminals.CreateSession(r.Context(), uid, in.AgentID, in.RequestID, create)
	if err != nil {
		s.terminalCreateError(w, err, uid, in.AgentID, in.Tool)
		return
	}
	if started && create.Tool != "" {
		s.auditTerminalLaunch(uid, in.AgentID, create, session)
	}
	writeJSON(w, 200, session)
}

// terminalCreateWith turns the projects a launch names into Create.With. A
// resend of a create already recorded keeps the list it was recorded with, as
// isolateWorktree keeps the worktree's: a project removed or re-based while a
// reply was uncertain cannot change a retry. Each project is checked here
// (it is this account's, on this machine) and gets a worktree of its own
// only when the session has one and it is a repository.
func (s *server) terminalCreateWith(w http.ResponseWriter, uid int64, agent, requestID string, with []struct {
	ProjectID string `json:"projectId"`
	Label     string `json:"label"`
}, c *terminalproto.Create) bool {
	if op, err := s.st.TerminalOperationFor(uid, agent, "create", requestID); err == nil && op.Create != nil {
		c.With = op.Create.With
		return true
	}
	dirs := make([]terminalproto.WithDir, 0, len(with))
	for _, x := range with {
		p, err := s.st.FolderProjectFor(uid, x.ProjectID)
		if err != nil {
			s.terminalCreateError(w, err, uid, agent, c.Tool)
			return false
		}
		if p.Host != agent {
			writeErrCode(w, http.StatusUnprocessableEntity, "project_machine_mismatch", "with", "That project is on another machine. Add only projects on the machine the session starts on.", "")
			return false
		}
		d := terminalproto.WithDir{Dir: p.Dir, Label: x.Label}
		if d.Label == "" {
			d.Label = terminalproto.WithChange
		}
		if c.Worktree != "" && p.IsRepo {
			d.Worktree, d.Base = true, s.isolatedBase(uid, agent, p, "", c.PullLatest)
		}
		dirs = append(dirs, d)
	}
	c.With = terminalproto.EncodeWith(dirs)
	if c.Validate() != nil {
		writeErrCode(w, http.StatusUnprocessableEntity, "with_invalid", "with", "Those projects can't be started together: at most 4 more, each a different folder, labelled change or reference.", "")
		return false
	}
	return true
}

// terminalCreateDeskPane ties a plain shell to its desk pane when the machine
// negotiated desk-shell-v1; for anything else, or an older machine, the
// create is left exactly as it was.
func (s *server) terminalCreateDeskPane(uid int64, agent, pane string, create *terminalproto.Create) {
	plainShell := create.Tool == "" && !create.Structured && create.Worktree == "" && create.Project == ""
	if pane == "" || !plainShell {
		return
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil || !caps.Capabilities.DeskShell {
		return
	}
	create.Desk.Pane = pane
}

// terminalCreateRecorded reports whether uid already has a create with this
// request id on agent.
func (s *server) terminalCreateRecorded(uid int64, agent, requestID string) bool {
	if requestID == "" {
		return false
	}
	_, err := s.st.TerminalOperationFor(uid, agent, "create", requestID)
	return err == nil
}

// terminalCreateError maps launch refusals to stable codes and plain
// sentences; every other error keeps its existing terminal mapping.
func (s *server) terminalCreateError(w http.ResponseWriter, err error, uid int64, agent, tool string) {
	if machineLocked(w, err) {
		return
	}
	var trust *terminalbroker.ACPTrustError
	if errors.As(err, &trust) {
		message := "This folder has " + terminalproto.ToolName(tool) + " plugins. Start only in a folder you trust."
		if tool == "antigravity" {
			message = "AGY workspace hooks and customizations may run. Start only in a folder you trust."
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": message, "code": "acp_trust_required", "detail": trust.Detail})
		return
	}
	var acpUnavailable *terminalbroker.ACPUnavailableError
	if errors.As(err, &acpUnavailable) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": acpUnavailable.Detail, "code": "acp_unavailable", "detail": acpUnavailable.Detail})
		return
	}
	switch {
	case errors.Is(err, store.ErrFolderProjectNotFound):
		// The same reply for an unknown id and another account's id.
		writeErrCode(w, http.StatusNotFound, "project_not_found", "projectId", "That project isn't on this account.", "")
	case errors.Is(err, store.ErrProjectMachineMismatch):
		writeErrCode(w, http.StatusUnprocessableEntity, "project_machine_mismatch", "projectId", "That project is on another machine. Start the session on its machine.", "")
	case errors.Is(err, store.ErrProjectFolderMismatch):
		writeErrCode(w, http.StatusUnprocessableEntity, "project_folder_mismatch", "dir", "That isn't the project's folder. Start the session in the project's folder.", "")
	case errors.Is(err, terminalbroker.ErrResumeUnsupported):
		writeErrCode(w, http.StatusConflict, "resume_unsupported", "", "Update reet on that machine to continue sessions.", "")
	case errors.Is(err, terminalbroker.ErrLaunchOptionUnsupported) && s.terminalAgentsV2(uid, agent):
		// Updating a machine that already has agents-v2 would not help.
		writeErrCode(w, http.StatusConflict, "launch_option_unsupported", "", "That agent doesn't take that option.", "")
	case errors.Is(err, terminalbroker.ErrLaunchOptionUnsupported):
		writeErrCode(w, http.StatusConflict, "launch_option_unsupported", "", "Update reet on that machine to use that option.", "")
	case errors.Is(err, terminalbroker.ErrLaunchOptionNeedsReet):
		writeErrCode(w, http.StatusConflict, "launch_option_needs_update", "", "Update reet on that machine to use that option.", "")
	case errors.Is(err, terminalbroker.ErrLaunchToolTooOld):
		name := terminalproto.ToolName(tool)
		if name == "" {
			name = "that agent"
		}
		writeErrCode(w, http.StatusConflict, "launch_tool_too_old", "", "Update "+name+" on that machine to use that option.", "")
	case errors.Is(err, terminalbroker.ErrNoChatForTool):
		name := terminalproto.ToolName(tool)
		if name == "" {
			name = "That agent"
		}
		writeErrCode(w, http.StatusUnprocessableEntity, "no_chat_for_tool", "", name+" has no Gaffer chat. Start it in its TUI.", "")
	case errors.Is(err, terminalbroker.ErrToolUnavailable):
		writeErrCode(w, http.StatusUnprocessableEntity, "tool_unavailable", "tool", "reet doesn't start this agent yet.", "")
	case errors.Is(err, terminalbroker.ErrToolNotInstalled):
		writeErrCode(w, http.StatusUnprocessableEntity, "tool_not_installed", "tool", "That agent isn't installed on that machine.", "")
	case errors.Is(err, terminalbroker.ErrYoloNotAllowed):
		writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", "An owner or admin can allow YOLO for this account in Settings.", "")
	case errors.Is(err, terminalbroker.ErrYoloRefused):
		writeErrCode(w, http.StatusConflict, "yolo_refused", "", "That machine doesn't accept YOLO sessions.", "")
	case errors.Is(err, terminalbroker.ErrPromptUnsupported):
		writeErrCode(w, http.StatusUnprocessableEntity, "prompt_unsupported", "prompt", "Write the opening prompt as at least two words.", "")
	case errors.Is(err, terminalbroker.ErrACPWorktreeUnsupported):
		writeErrCode(w, http.StatusConflict, "acp_worktree_unsupported", "", "Update reet on that machine to start chats in isolated worktrees.", "")
	case errors.Is(err, terminalbroker.ErrWorktreeUnsupported):
		writeErrCode(w, http.StatusConflict, "worktree_unsupported", "", "Update reet on that machine to start agents with worktrees.", "")
	case errors.Is(err, terminalbroker.ErrWorktreeRefused):
		var refusal *terminalbroker.WorktreeError
		if errors.As(err, &refusal) && refusal.Reason == terminalproto.WorktreeBaseMissing {
			writeErrCode(w, http.StatusUnprocessableEntity, "base_missing", "base", "That branch isn't in the repository on "+s.machineHost(uid, agent)+".", "")
			return
		}
		writeWorktreeRefusal(w, err, worktreeCreating)
	case errors.Is(err, terminalbroker.ErrWorktreeMismatch):
		writeErrCode(w, http.StatusServiceUnavailable, "worktree_mismatch", "", "That machine's answer did not match the request. Check again.", "")
	case errors.Is(err, terminalbroker.ErrLaunchUnsupported):
		writeErrCode(w, http.StatusConflict, "launch_unsupported", "", "Update reet on that machine to start agents.", "")
	case errors.Is(err, terminalbroker.ErrLaunchFailed) && !s.terminalToolInstalled(uid, agent, tool):
		writeErrCode(w, http.StatusUnprocessableEntity, "tool_not_installed", "tool", "That agent isn't installed on that machine.", "")
	case errors.Is(err, terminalbroker.ErrLaunchFailed):
		writeErrCode(w, http.StatusUnprocessableEntity, "folder_unavailable", "dir", "That folder isn't available on that machine.", "")
	case errors.Is(err, terminalbroker.ErrWithUnsupported):
		writeErrCode(w, http.StatusConflict, "with_unsupported", "", "Update reet on that machine to start agents with more than one project.", "")
	case errors.Is(err, terminalbroker.ErrShellDirUnsupported):
		writeErrCode(w, http.StatusConflict, "shell_dir_unsupported", "", "Update reet on that machine to open a terminal in that folder.", "")
	case errors.Is(err, terminalbroker.ErrACPHistoryUnsupported):
		writeErrCode(w, http.StatusConflict, "acp_history_unsupported", "", "Update reet on that machine to reopen reet sessions with their history.", "")
	case errors.Is(err, terminalbroker.ErrACPResumeNotFound):
		writeErrCode(w, http.StatusNotFound, "acp_resume_not_found", "", "That reet session's history is no longer available on that machine.", "")
	case errors.Is(err, terminalbroker.ErrChatOff):
		writeErrCode(w, http.StatusConflict, "chat_off", "", chatOffMessage, "")
	case errors.Is(err, terminalbroker.ErrACPUnsupported):
		writeErrCode(w, http.StatusConflict, "acp_unavailable", "", "Update reet on that machine to use Gaffer chats.", "")
	case errors.Is(err, terminalbroker.ErrACPVersion):
		detail := "Gaffer needs a newer agent on that machine."
		var version *terminalbroker.ACPVersionError
		if errors.As(err, &version) && version.Detail != "" {
			detail = version.Detail
		}
		writeErrCode(w, http.StatusConflict, "acp_version", "", detail, "")
	default:
		terminalError(w, err)
	}
}

// terminalAgentsV2 reports whether the machine's stored capabilities
// negotiated agents-v2, so a refused option is not blamed on its version.
func (s *server) terminalAgentsV2(uid int64, agent string) bool {
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	return err == nil && caps.Capabilities.AgentsV2
}

// terminalToolInstalled reads the machine's reported tools: the connector's
// launch_failed does not say whether the tool or the folder was refused.
func (s *server) terminalToolInstalled(uid int64, agent, tool string) bool {
	caps, err := s.st.RemoteCapabilitiesFor(uid, agent)
	return err == nil && slices.Contains(caps.Capabilities.Tools, tool)
}

// auditTerminalLaunch records who started which agent where. The opening
// prompt is deliberately absent: it is user text kept only with the session.
func (s *server) auditTerminalLaunch(uid int64, agent string, in terminalproto.Create, session store.TerminalSession) {
	host := s.machineHost(uid, agent)
	detail := map[string]string{"machine": agent, "host": host, "tool": in.Tool, "model": in.Model, "dir": in.Dir, "effort": in.Effort, "provider": in.Provider, "base": in.Base, "yolo": strconv.FormatBool(in.Yolo), "resume": strconv.FormatBool(in.Resume), "structured": strconv.FormatBool(in.Structured), "with": in.With}
	if in.ProjectID != "" {
		detail["projectId"] = in.ProjectID
	}
	// For a worktree launch: the run token, project and branch, and the
	// folder the machine reported making (absent only if that report was lost).
	if in.Worktree != "" {
		detail["worktreeRun"] = in.Worktree
		detail["project"] = in.Project
		detail["branch"] = worktreeBranch(in.Project, in.Worktree)
		if session.WorktreePath != "" {
			detail["worktree"] = session.WorktreePath
		}
	}
	s.event(uid, "ui", "terminal-launch", "", detail)
}
func (s *server) machineHost(uid int64, agent string) string {
	if agents, err := s.st.SyncAgentsWithVMsFor(uid); err == nil {
		for _, a := range agents {
			if a.ID == agent {
				return a.Host
			}
		}
	}
	return ""
}
func (s *server) terminalRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if err := s.st.RenameTerminalFor(s.uid(r), r.PathValue("id"), in.Title); err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *server) terminalEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RequestID     string `json:"requestId"`
		RemoveHistory bool   `json:"removeHistory"`
		// ForgetDesk says the session is a desk pane's shell ended for good
		// (End the shell on a desk): the machine also removes that pane's own
		// command history, when it negotiated desk-shell-v1.
		ForgetDesk bool `json:"forgetDesk"`
		// FactoryOutcome is the person's choice for an outcome whose pipeline
		// still works in this session: "" leaves it alone, "archive" stops
		// following it and hides it, "delete" stops following it and erases it.
		FactoryOutcome string `json:"factoryOutcome"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	switch in.FactoryOutcome {
	case gaffer.SessionEndLeave, gaffer.SessionEndArchive, gaffer.SessionEndDelete:
	default:
		writeErr(w, 400, "Choose leave, archive or delete for a Factory outcome.")
		return
	}
	// A session with a worktree keeps its place in history until the worktree
	// is gone: onSessionClosed checks and removes it once the machine confirms
	// the session stopped, and archives the session only when nothing is left
	// behind. Uncommitted changes are never discarded without a person.
	uid, id := s.uid(r), r.PathValue("id")
	var session store.TerminalSession
	var err error
	if in.ForgetDesk {
		session, err = s.terminals.EndDeskPane(r.Context(), uid, id, in.RequestID, in.RemoveHistory)
	} else {
		session, err = s.terminals.End(r.Context(), uid, id, in.RequestID, in.RemoveHistory)
	}
	if err != nil {
		terminalError(w, err)
		return
	}
	// The outcome is released only after the end request is accepted. It is
	// the person's explicit choice, confirmed in the session's end dialog; a
	// failure is recorded and leaves the session end (already requested) alone.
	if in.FactoryOutcome != gaffer.SessionEndLeave && s.gafferProviders != nil {
		if err := s.gafferProviders.EndSessionOutcome(uid, id, in.FactoryOutcome); err != nil {
			s.event(uid, "system", "factory-outcome-not-released", "", map[string]string{"session": id, "action": in.FactoryOutcome})
		}
	}
	writeJSON(w, 200, session)
}
func (s *server) terminalArchive(w http.ResponseWriter, r *http.Request) {
	var in worktreeConfirm
	if !terminalOptionalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	id := r.PathValue("id")
	// A session is never removed while its worktree stays behind: the worktree
	// goes first, and uncommitted changes need the person's confirmation.
	if sess, err := s.st.TerminalSessionFor(uid, id); err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		hold := s.releaseSessionWorktree(ctx, uid, sess, in)
		cancel()
		if hold != nil {
			body := map[string]any{"error": hold.Msg, "code": hold.Code}
			if hold.State != nil {
				body["worktree"] = worktreeStateJSON(*hold.State)
			}
			writeJSON(w, hold.Status, body)
			return
		}
	}
	if err := s.st.ArchiveTerminalFor(uid, id); err != nil {
		if errors.Is(err, store.ErrTerminalConflict) {
			writeErr(w, 409, "Request the session to end before removing it from history.")
			return
		}
		terminalError(w, err)
		return
	}
	s.terminals.CloseChat(uid, id)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *server) terminalAttachment(w http.ResponseWriter, r *http.Request) {
	var in terminalbroker.Options
	if !terminalJSON(w, r, &in) {
		return
	}
	cookie, _ := r.Cookie(sessionCookie)
	ticket, err := s.terminals.Ticket(s.uid(r), auth.HashToken(cookie.Value), r.PathValue("id"), in)
	if err != nil {
		terminalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ticket": ticket, "expiresIn": 30})
}
func (s *server) terminalHistory(w http.ResponseWriter, r *http.Request) {
	lines := 200
	if raw := r.URL.Query().Get("lines"); raw != "" {
		var err error
		lines, err = strconv.Atoi(raw)
		if err != nil {
			terminalError(w, terminalproto.ErrInvalid)
			return
		}
	}
	data, err := s.terminals.History(r.Context(), s.uid(r), r.PathValue("id"), lines)
	if err != nil {
		terminalError(w, err)
		return
	}
	u, ok := s.sessionUser(r)
	sameUser := ok && u.ID == s.uid(r)
	if !sameUser || u.Role == "viewer" {
		terminalError(w, terminalbroker.ErrDenied)
		return
	}
	if _, err := s.st.TerminalSessionFor(s.uid(r), r.PathValue("id")); err != nil {
		terminalError(w, terminalbroker.ErrDenied)
		return
	}
	serveTerminalHistory(w, r, data)
}

// A snapshot is inert downloadable text even when a shell prints HTML. The
// standard file-serving path also avoids arbitrary response-writer wrappers
// treating a network-derived terminal buffer as an HTML response.
func serveTerminalHistory(w http.ResponseWriter, r *http.Request, data []byte) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="terminal-history.txt"`)
	w.Header().Set("X-Reet-History-Snapshot", "true")
	http.ServeContent(w, r, "terminal-history.txt", time.Time{}, bytes.NewReader(data))
}
func (s *server) terminalSocket(w http.ResponseWriter, r *http.Request) {
	// The wrapper already checked the exact scheme and origin; the library
	// also checks the explicit canonical host when running behind a proxy.
	origin, err := url.Parse(s.publicOrigin())
	if err != nil {
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{origin.Host}})
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(terminalproto.MaxBinaryBytes)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	kind, data, err := c.Read(ctx)
	cancel()
	var hello struct {
		Ticket    string `json:"ticket"`
		Heartbeat bool   `json:"heartbeat"`
	}
	validKind := err == nil && kind == websocket.MessageText
	validSize := len(data) <= 1024
	validHello := json.Unmarshal(data, &hello) == nil && terminalproto.ValidID(hello.Ticket)
	validHelloMessage := validKind && validSize && validHello
	if !validHelloMessage {
		_ = c.Close(websocket.StatusPolicyViolation, "fresh attachment authorization required")
		return
	}
	cookie, _ := r.Cookie(sessionCookie)
	hash := auth.HashToken(cookie.Value)
	uid := s.uid(r)
	authorize := func() bool {
		if !s.terminalEnabled() {
			return false
		}
		u, ok, err := s.st.SessionUser(hash, time.Now().UnixMilli())
		return err == nil && ok && u.ID == uid && u.Role != "viewer"
	}
	if err := s.terminals.Serve(r.Context(), uid, hash, hello.Ticket, c, authorize, hello.Heartbeat); err != nil {
		_ = c.Close(websocket.StatusPolicyViolation, "attachment closed; obtain fresh authorization and resynchronise")
	}
}
func (s *server) privateTerminalData(w http.ResponseWriter, r *http.Request) {
	if !s.privateCredentials() || !s.terminalEnabled() {
		http.NotFound(w, r)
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
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(terminalproto.MaxBinaryBytes)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	kind, data, err := c.Read(ctx)
	cancel()
	if err != nil || kind != websocket.MessageText {
		return
	}
	h, err := terminalproto.DecodeStreamHello(data)
	if err != nil {
		return
	}
	_ = s.terminals.Bind(r.Context(), uid, agent.ID, h, c)
}
