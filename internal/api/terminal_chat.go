package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) registerTerminalChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat/previews/{previewId}", s.terminal(s.terminalChatPreview))
	for _, method := range []string{"GET", "POST", "PATCH"} {
		mux.HandleFunc(method+" /api/v2/terminal/sessions/{id}/chat/queue", s.terminal(s.terminalChatQueue))
	}
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat/usage", s.terminal(s.terminalChatUsage))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat/controls", s.terminal(s.terminalChatControls))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/controls", s.terminal(s.terminalChatControls))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat/commands", s.terminal(s.terminalChatCommands))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat", s.terminal(s.terminalChat))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/prompt", s.terminal(s.terminalChatPrompt))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/model", s.terminal(s.terminalChatModel))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/agent-mode", s.terminal(s.terminalChatAgentMode))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/cancel", s.terminal(s.terminalChatCancel))
	mux.HandleFunc("GET /api/v2/terminal/sessions/{id}/chat/permissions/{permissionId}", s.terminal(s.terminalChatPermissionText))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/permissions/{permissionId}", s.terminal(s.terminalChatPermission))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/questions/{questionId}", s.terminal(s.terminalChatQuestion))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/chat/approval-mode", s.terminal(s.terminalChatApprovalMode))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/mode", s.terminal(s.terminalSessionMode))
	mux.HandleFunc("POST /api/v2/terminal/sessions/{id}/reattach", s.terminal(s.terminalChatReattach))
}

// chatHeartbeatEvery is how often a chat stream sends a ping. The page judges a stream dead by its silence
// (web/src/lib/terminal/chatStream.ts), so the two change together.
var chatHeartbeatEvery = 15 * time.Second

func (s *server) terminalChat(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	snapshot, truncated, events, cancel := s.terminals.SubscribeChat(s.uid(r), r.PathValue("id"))
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming is unavailable")
		return
	}
	reset, _ := json.Marshal(map[string]bool{"truncated": truncated})
	_, _ = fmt.Fprintf(w, "event: reset\ndata: %s\n\n", reset)
	for _, event := range snapshot {
		writeChatSSE(w, event)
	}
	flusher.Flush()
	heartbeat := time.NewTicker(chatHeartbeatEvery)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			u, ok := s.sessionUser(r)
			access := ok && u.Role != "viewer"
			if !access || !s.terminalEnabled() {
				return
			}
			// A named event, not a comment: a page cannot see a comment, and it is by these that it knows the stream is
			// alive. A page loaded before this listens for reset and chat only, and an EventSource drops the rest.
			_, _ = fmt.Fprint(w, "event: ping\ndata: {}\n\n")
			flusher.Flush()
		case event, ok := <-events:
			if !ok {
				return
			}
			writeChatSSE(w, event)
			flusher.Flush()
		}
	}
}

func writeChatSSE(w http.ResponseWriter, event terminalbroker.ChatEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: chat\nid: %d\ndata: %s\n\n", event.Seq, data)
}

func (s *server) terminalChatPrompt(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Text   string   `json:"text"`
		Images []string `json:"images"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if !terminalproto.ValidACPPrompt(in.Text, in.Images) {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	if err := s.terminals.PromptChat(r.Context(), s.uid(r), r.PathValue("id"), in.Text, in.Images); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"sent": true})
}

func (s *server) terminalChatCancel(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	if err := s.terminals.CancelChat(r.Context(), s.uid(r), r.PathValue("id")); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"cancelled": true})
}

// terminalChatPermissionText is the whole command an approval asks to run, or the change it asks to make, for a card
// whose list row holds only its start. truncated is whether the machine itself cut it, which can only be denied.
func (s *server) terminalChatPermissionText(w http.ResponseWriter, r *http.Request) {
	session, ok := s.terminalChatTarget(w, r)
	if !ok {
		return
	}
	asked, ok := s.terminals.PendingPermissionChat(s.uid(r), session, r.PathValue("permissionId"))
	if !ok {
		writeErr(w, 404, "that approval is no longer waiting")
		return
	}
	writeJSON(w, 200, map[string]any{"command": asked.Command, "path": asked.Path, "diff": asked.Diff, "truncated": asked.Truncated})
}

func (s *server) terminalChatPermission(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Allow      bool `json:"allow"`
		ForSession bool `json:"forSession"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	permissionID := r.PathValue("permissionId")
	if !terminalproto.ValidPermissionID(permissionID) {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	if err := s.terminals.PermissionChat(r.Context(), s.uid(r), r.PathValue("id"), permissionID, in.Allow, in.ForSession); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"answered": true})
}

// terminalChatQuestion answers a typed agent question. The body is
// {"action":"accept","answers":{...}}, {"action":"decline"} or {"action":"cancel"}.
// The machine validates the answers against the question it holds; a rejected
// answer is a 422 that leaves the question waiting.
func (s *server) terminalChatQuestion(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Action  string          `json:"action"`
		Answers json.RawMessage `json:"answers"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	questionID := r.PathValue("questionId")
	if !terminalproto.ValidQuestionID(questionID) {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	if bytes.Equal(bytes.TrimSpace(in.Answers), []byte("null")) {
		in.Answers = nil
	}
	if err := s.terminals.AnswerQuestionChat(r.Context(), s.uid(r), r.PathValue("id"), questionID, in.Action, in.Answers); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"answered": true})
}

func (s *server) terminalChatApprovalMode(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if in.Mode != "ask" && in.Mode != "yolo" {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	if err := s.terminals.SetChatYolo(r.Context(), s.uid(r), r.PathValue("id"), in.Mode == "yolo"); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"mode": in.Mode})
}

func (s *server) terminalChatTarget(w http.ResponseWriter, r *http.Request) (store.TerminalSession, bool) {
	id := r.PathValue("id")
	if !terminalproto.ValidID(id) {
		writeErr(w, 400, "invalid terminal request")
		return store.TerminalSession{}, false
	}
	session, err := s.st.TerminalSessionFor(s.uid(r), id)
	if err != nil || !session.Structured {
		writeErr(w, 404, "that reet session is not available")
		return store.TerminalSession{}, false
	}
	return session, true
}

func (s *server) terminalChatError(w http.ResponseWriter, err error) {
	if machineLocked(w, err) || projectNoYolo(w, err) {
		return
	}
	switch {
	case errors.Is(err, terminalbroker.ErrACPModelRejected), errors.Is(err, terminalbroker.ErrACPModelUnsupported),
		errors.Is(err, terminalbroker.ErrACPAgentModeRejected), errors.Is(err, terminalbroker.ErrACPAgentModeUnsupported), errors.Is(err, terminalbroker.ErrACPModeUnknown):
		writeErr(w, 409, err.Error())
	case errors.Is(err, terminalbroker.ErrChatOff):
		writeErrCode(w, 409, "chat_off", "", chatOffMessage, "")
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, 404, "that reet session is not available")
	case errors.Is(err, terminalbroker.ErrACPUnsupported), errors.Is(err, terminalbroker.ErrACPClosed):
		writeErr(w, 409, "that reet session is not running")
	case errors.Is(err, terminalbroker.ErrACPLongPromptUnsupported):
		writeErr(w, 409, terminalbroker.ErrACPLongPromptUnsupported.Error())
	case errors.Is(err, terminalbroker.ErrACPImagesUnsupported):
		writeErr(w, 409, "update reet on that machine to send images with a chat message")
	case errors.Is(err, terminalbroker.ErrACPImageUnavailable):
		writeErr(w, 409, "that image is no longer available on the machine; attach it again")
	case errors.Is(err, terminalbroker.ErrACPApprovalUnsupported):
		writeErr(w, 409, "update reet on that machine to switch approval mode")
	case errors.Is(err, terminalbroker.ErrACPQuestionUnsupported):
		writeErr(w, 409, "that machine or agent cannot answer questions from reet")
	case errors.Is(err, terminalbroker.ErrPermissionTruncated):
		writeErrCode(w, 409, "permission_truncated", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrQuestionGone):
		writeErrCode(w, 409, "question_gone", "", "That question is no longer waiting.", "")
	case errors.As(err, new(*terminalbroker.QuestionInvalidError)):
		var invalid *terminalbroker.QuestionInvalidError
		errors.As(err, &invalid)
		writeErrCode(w, 422, "question_invalid", "", "That answer was not accepted: "+invalid.Detail, "Check the highlighted answers and send them again.")
	case errors.Is(err, terminalbroker.ErrYoloNotAllowed):
		writeErr(w, 403, "an owner or admin can allow YOLO for this account in Settings")
	case errors.Is(err, terminalbroker.ErrYoloRefused):
		writeErr(w, 403, "that machine or this agent does not allow YOLO")
	case errors.Is(err, terminalbroker.ErrACPBusy):
		writeErr(w, 409, "that reet session is already working")
	case errors.Is(err, terminalbroker.ErrOffline):
		writeErr(w, 503, "terminal machine is reconnecting; retry after it reconnects")
	case errors.Is(err, terminalproto.ErrInvalid):
		writeErr(w, 400, "invalid terminal request")
	default:
		writeErr(w, 502, "the reet session could not complete that request")
	}
}

func (s *server) terminalChatModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Model string `json:"model"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if in.Model == "" || !terminalproto.ValidModel(in.Model) {
		writeErr(w, 400, "Choose a valid model.")
		return
	}
	if err := s.terminals.ModelChat(r.Context(), s.uid(r), r.PathValue("id"), in.Model); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"changed": true})
}

// terminalChatAgentMode moves a live chat to one of the modes its agent offers
// (Codex: read-only, workspace-write or agent). The machine confirms the mode with the agent
// before this answers 200.
func (s *server) terminalChatAgentMode(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if !terminalproto.ValidAgentMode(in.Mode) {
		writeErr(w, 400, "Choose a valid mode.")
		return
	}
	if err := s.terminals.SetAgentMode(r.Context(), s.uid(r), r.PathValue("id"), in.Mode); err != nil {
		s.terminalChatError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"mode": in.Mode})
}

// terminalSessionMode switches a running OpenCode session between Gaffer
// ("chat") and the OpenCode TUI ("terminal"). Unlike the chat routes it does
// not require a structured row: a session in the OpenCode TUI must be able to
// switch to chat. The switch can take the machine up to
// terminalproto.SessionModeTimeout; the server sets no response deadline, so
// the handler waits on the request context alone.
func (s *server) terminalSessionMode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !terminalproto.ValidID(id) {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	var in struct {
		Mode  string `json:"mode"`
		Trust bool   `json:"trust"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	if in.Mode != terminalproto.SessionModeTerminal && in.Mode != terminalproto.SessionModeChat {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	if _, err := s.st.TerminalSessionFor(s.uid(r), id); err != nil {
		writeErr(w, 404, "that reet session is not available")
		return
	}
	if err := s.terminals.SwitchSessionMode(r.Context(), s.uid(r), id, in.Mode, in.Trust); err != nil {
		s.terminalSessionModeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// variablesRefused answers a start that could not be given its project's variables with the sentence why, and reports
// whether it did. The error may wrap others, so it goes first.
func variablesRefused(w http.ResponseWriter, err error) bool {
	var vars *terminalbroker.ProjectVarsError
	if !errors.As(err, &vars) {
		return false
	}
	writeErrCode(w, http.StatusConflict, "project_variables", "", vars.Sentence, "")
	return true
}

func (s *server) terminalSessionModeError(w http.ResponseWriter, err error) {
	if machineLocked(w, err) || variablesRefused(w, err) {
		return
	}
	var trust *terminalbroker.ACPTrustError
	var unavailable *terminalbroker.ACPUnavailableError
	var isolation *terminalbroker.IsolationRequiredError
	switch {
	case errors.As(err, &isolation):
		writeErrCode(w, http.StatusConflict, isolationCode(isolation), "", isolation.Sentence, "")
	case errors.As(err, &unavailable):
		// The machine's own sentence (a switch it could not record, an agent that could not start), as a create shows it.
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": unavailable.Detail, "code": "acp_unavailable", "detail": unavailable.Detail})
	case errors.As(err, &trust):
		// The structured create's trust refusal, with the plugin files it names.
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This folder has agent plugins. Start only in a folder you trust.", "code": "acp_trust_required", "detail": trust.Detail})
	case errors.Is(err, terminalbroker.ErrSessionModeBusy):
		writeErrCode(w, 409, "session_mode_busy", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrSessionModeNoSession):
		writeErrCode(w, 409, "session_mode_no_session", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrSessionModeUnsupported):
		writeErrCode(w, 409, "session_mode_unsupported", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrSessionModeNoConversation):
		writeErrCode(w, 409, "session_mode_no_conversation", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrFolderUnknown):
		writeErrCode(w, 409, "session_mode_folder_unknown", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrSessionModeFailed):
		writeErrCode(w, 502, "session_mode_failed", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrSessionModeEnded):
		// The switch failed and the machine ended the session: not retryable.
		writeErrCode(w, 409, "session_mode_ended", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrYoloNotAllowed):
		// A YOLO session moving to the OpenCode TUI is a YOLO launch; the
		// same refusal and sentence as a launch.
		writeErrCode(w, http.StatusForbidden, "yolo_not_allowed", "", "An owner or admin can allow YOLO for this account in Settings.", "")
	default:
		s.terminalChatError(w, err)
	}
}

// terminalChatReattach reconnects a lost or exited chat in place. The
// call is held until the machine answers (up to about 75 s); the server sets no
// response deadline, so the handler waits on the request context alone.
//
// The body is optional: none, null or {} reconnect without trust, and
// {"trust":true} is a person's explicit confirmation that they trust the
// chat's folder (it may load agent plugins). Trust applies to this request
// only and is never stored by the controller (the machine keeps a started
// chat's trust in its restart record, see docs/structured-sessions.md).
func (s *server) terminalChatReattach(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !terminalproto.ValidID(id) {
		writeErr(w, 400, "invalid terminal request")
		return
	}
	var in struct {
		Trust bool `json:"trust"`
	}
	if !terminalOptionalJSON(w, r, &in) {
		return
	}
	session, err := s.st.TerminalSessionFor(s.uid(r), id)
	if err != nil {
		writeErr(w, 404, "that reet session is not available")
		return
	}
	if gone := s.goneVM(s.uid(r), session.AgentID); gone != "" {
		writeErrCode(w, 409, "vm_destroyed", "", gone, "")
		return
	}
	if err := s.terminals.ReattachChat(r.Context(), s.uid(r), id, in.Trust); err != nil {
		s.terminalReattachError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) terminalReattachError(w http.ResponseWriter, err error) {
	if machineLocked(w, err) || variablesRefused(w, err) {
		return
	}
	var trust *terminalbroker.ACPTrustError
	var isolation *terminalbroker.IsolationRequiredError
	switch {
	case errors.As(err, &isolation):
		writeErrCode(w, http.StatusConflict, isolationCode(isolation), "", isolation.Sentence, "")
	case errors.As(err, &trust):
		// Ruling R10: the browser shows the plugin files and offers an
		// explicit trusted reconnect or Continue with history, not a retry.
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This folder has agent plugins, which run as code on this machine, so reet did not reconnect automatically. Reconnect only if you trust it.", "code": "chat_reattach_trust", "detail": trust.Detail})
	case errors.Is(err, terminalbroker.ErrReattachUnsupported):
		writeErrCode(w, 409, "chat_reattach_unsupported", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrACPUnsupported):
		// The agent cannot chat there, or its descriptor does not claim
		// in-place reattach: updating reet would not help.
		writeErrCode(w, 409, "chat_reattach_unsupported", "", "This chat cannot be reconnected in place.", "")
	case errors.Is(err, terminalbroker.ErrACPClosed):
		// A person ended it: continuing is a deliberate new row.
		writeErrCode(w, 409, "chat_reattach_ended", "", "This chat was ended. Continue it with history as a new session.", "")
	case errors.Is(err, terminalbroker.ErrReattachNotClosed):
		writeErrCode(w, 409, "chat_reattach_not_closed", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrReattachArchived):
		writeErrCode(w, 409, "chat_reattach_archived", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrReattachNoConversation):
		writeErrCode(w, 409, "chat_reattach_no_conversation", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrFolderUnknown):
		writeErrCode(w, 409, "chat_reattach_folder_unknown", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrReattachStarting):
		writeErrCode(w, 409, "chat_reattach_starting", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrReattachConflict):
		writeErrCode(w, 409, "chat_reattach_conflict", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrYoloNotAllowed):
		// The same sentence as a YOLO launch the account does not allow.
		writeErrCode(w, 409, "chat_reattach_yolo_not_allowed", "", "An owner or admin can allow YOLO for this account in Settings.", "")
	case errors.Is(err, terminalbroker.ErrYoloRefused):
		writeErrCode(w, 409, "chat_reattach_yolo_refused", "", "YOLO is turned off on this machine, so this YOLO chat cannot be reconnected.", "")
	case errors.Is(err, store.ErrTerminalCapacity):
		writeErrCode(w, 409, "chat_reattach_capacity", "", "This machine has reached its session limit.", "")
	case errors.Is(err, terminalbroker.ErrReattachFailed):
		writeErrCode(w, 502, "chat_reattach_failed", "", err.Error(), "")
	case errors.Is(err, terminalbroker.ErrOffline):
		// A timed-out wait also surfaces as ErrOffline and the machine may in
		// fact have reattached, so the sentence is retryable.
		writeErr(w, 503, "Reconnecting took too long. Try again.")
	default:
		s.terminalChatError(w, err)
	}
}

func (s *server) terminalChatPreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.terminalChatTarget(w, r); !ok {
		return
	}
	data, mime, err := s.terminals.ChatPreview(r.Context(), s.uid(r), r.PathValue("id"), r.PathValue("previewId"))
	if err != nil {
		if errors.Is(err, terminalbroker.ErrOffline) {
			writeErr(w, 503, "Reconnect the machine to load this image preview.")
		} else {
			writeErr(w, 404, "This image preview is unavailable or has expired.")
		}
		return
	}
	writeImage(w, mime, data)
}

// writeImage answers with an image that a person or an agent sent, as nothing but an image.
func writeImage(w http.ResponseWriter, mime string, data []byte) {
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
