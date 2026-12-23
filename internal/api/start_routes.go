package api

import (
	"net/http"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The browser's own routes to a session start the server runs (session_starts.go), and a start as the pages read it.

type startMachine struct {
	AgentID string `json:"agentId"`
	Host    string `json:"host"`
}

type startSession struct {
	ID      string `json:"id"`
	AgentID string `json:"agentId"`
	Title   string `json:"title"`
}

// startView is a start as the browser reads it. The prompt is in Launch. The title of a start nobody named is made from
// its prompt, as a session's is.
type startView struct {
	RequestID  string        `json:"requestId"`
	State      string        `json:"state"` // starting|paused|stopping|started|failed|stopped
	By         string        `json:"by"`    // mcp|gaffer|machine|browser
	Title      string        `json:"title"` // what the session will be called
	Tool       string        `json:"tool"`  // "" for a plain shell
	Where      string        `json:"where"` // vm|machine
	From       string        `json:"from,omitempty"`
	Repo       string        `json:"repo,omitempty"` // owner/name, when GitHub is where the code comes from
	Structured bool          `json:"structured"`
	Machine    startMachine  `json:"machine"`
	VM         *startMachine `json:"vm,omitempty"`
	ProjectID  string        `json:"projectId,omitempty"`
	Steps      []startStep   `json:"steps"`
	// Why it failed, as the create and clone routes say it. Code and Field are empty where they name none. A stopped one
	// has a Sentence only when it left something behind.
	Code      string          `json:"code,omitempty"`
	Field     string          `json:"field,omitempty"`
	Sentence  string          `json:"sentence,omitempty"`
	Detail    string          `json:"detail,omitempty"`
	Pause     *startPause     `json:"pause,omitempty"` // what it asks while it is paused
	CanStop   bool            `json:"canStop"`
	CanRetry  bool            `json:"canRetry"`
	CanCopy   bool            `json:"canCopy"`             // it can be tried again with the project's folder in place of GitHub's code
	Uncertain bool            `json:"uncertain,omitempty"` // its machine was asked for the session and never said what became of it
	VMRemade  bool            `json:"vmRemade,omitempty"`  // the VM of the start it tries again had gone, so it makes another
	Session   *startSession   `json:"session,omitempty"`
	CreatedAt int64           `json:"createdAt"` // Unix ms, as every time here
	Now       int64           `json:"now"`       // the server's clock, which the steps' times are read against
	Launch    *terminalLaunch `json:"launch,omitempty"`
	Images    []startImage    `json:"images,omitempty"`   // those it holds yet, with Launch
	Messages  []startMessage  `json:"messages,omitempty"` // those its chat's queue does not have, with Launch
}

// startViewOf is h, a copy of a held start, as the browser reads it. whole adds what the start was asked with, its
// prompt included, which only its own page reads.
func (s *server) startViewOf(h *heldStart, whole bool) startView {
	launch, job := h.plan.launch, h.plan.job
	view := startView{RequestID: h.in.RequestID, State: h.phase, By: h.in.By, Tool: launch.Tool, Where: h.plan.where, From: h.plan.from,
		Structured: launch.Structured, Machine: startMachine{h.plan.agent, h.plan.host}, VM: h.vm, ProjectID: h.project,
		Steps: startSteps(h.plan.shape(), h.created, h.marks, h.phase, h.ended),
		Code:  h.failure.Code, Field: h.failure.Field, Sentence: h.failure.Sentence, Detail: h.failure.Detail,
		Pause:     h.pause,
		CanStop:   (h.phase == startStarting || h.phase == startPaused) && !h.launched,
		CanRetry:  h.canRetry(),
		CanCopy:   s.canCopy(h),
		Uncertain: h.unanswered != nil,
		VMRemade:  h.vmRemade,
		CreatedAt: h.created.UnixMilli(), Now: time.Now().UnixMilli()}
	dir := launch.Dir
	if job != nil {
		dir = job.dir()
		if !job.copy && !job.empty {
			view.Repo = job.owner + "/" + job.repo
		}
	}
	view.Title, _ = terminalproto.ResolveTitle(launch.Title, launch.TitleOrigin, launch.Tool, launch.Prompt, dir)
	if h.session != nil {
		id, _ := h.session["id"].(string)
		agent, _ := h.session["agent_id"].(string)
		title, _ := h.session["title"].(string)
		view.Session = &startSession{id, agent, title}
	}
	if whole {
		view.Launch, view.Messages = &launch, h.unsentMessages()
	}
	return view
}

// startsListed is uid's starts for the session listing, without what they were asked with.
func (s *server) startsListed(uid int64) []startView {
	views := []startView{}
	for _, h := range s.sessionStarts.listed(uid) {
		views = append(views, s.startViewOf(&h, false))
	}
	return views
}

// terminalStart takes a whole start from the browser.
func (s *server) terminalStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		terminalLaunch
		Where  string `json:"where"`
		From   string `json:"from"`
		Repo   string `json:"repo"`
		Empty  bool   `json:"empty"`
		Images int    `json:"images"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	view, fresh, err := s.startFromBrowser(uid, sessionStartInput{RequestID: in.RequestID, Where: in.Where, From: in.From, Repo: in.Repo, Empty: in.Empty, Images: in.Images,
		By: "browser", Launch: in.terminalLaunch})
	if err != nil {
		s.terminalCreateError(w, err, uid, in.AgentID, in.Tool)
		return
	}
	writeStart(w, view, fresh)
}

// writeStart answers a start that is held: 202 when this request began it, 200 when its id was held already.
func writeStart(w http.ResponseWriter, view startView, fresh bool) {
	status := http.StatusOK
	if fresh {
		status = http.StatusAccepted
	}
	writeJSON(w, status, view)
}

// terminalStartRead gives its owner a start back whole, prompt and choices included.
func (s *server) terminalStartRead(w http.ResponseWriter, r *http.Request) {
	key := startKey(s.uid(r), r.PathValue("id"))
	h, held := s.sessionStarts.get(key)
	if !held {
		errStartNotHeld.write(w)
		return
	}
	view := s.startViewOf(&h, true)
	view.Images = s.sessionStarts.images.list(key)
	writeJSON(w, http.StatusOK, view)
}

// terminalStartStop stops one of the account's starts, whoever asked for it.
func (s *server) terminalStartStop(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	view, err := s.stopStart(uid, r.PathValue("id"))
	if err != nil {
		s.terminalCreateError(w, err, uid, "", "")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// terminalStartAnswer answers what one of the account's starts asks: that it goes on without the skills that had not
// arrived, or without YOLO.
func (s *server) terminalStartAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Pause string `json:"pause"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	view, err := s.answerStart(uid, r.PathValue("id"), in.Pause)
	if err != nil {
		s.terminalCreateError(w, err, uid, "", "")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// terminalStartRetry tries one of the account's failed starts again, as terminalStart takes a new one.
func (s *server) terminalStartRetry(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RequestID string `json:"requestId"`
		From      string `json:"from"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid, id := s.uid(r), r.PathValue("id")
	view, fresh, err := s.retryStart(uid, id, in.RequestID, in.From)
	if err != nil {
		// In the words of terminalStart, which knows the machine and the agent. A refused start is held as it was.
		old, _ := s.sessionStarts.get(startKey(uid, id))
		agent := old.plan.agent
		if old.vm != nil {
			agent = old.vm.AgentID
		}
		s.terminalCreateError(w, err, uid, agent, old.plan.launch.Tool)
		return
	}
	writeStart(w, view, fresh)
}

// terminalStartDismiss lets go of one of the account's starts that has ended.
func (s *server) terminalStartDismiss(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	if err := s.dismissStart(uid, r.PathValue("id")); err != nil {
		s.terminalCreateError(w, err, uid, "", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
