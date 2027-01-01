package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Folder projects (docs/superpowers/specs/2026-10-26-agents-home-design.md,
// "Project registry"): one folder on one machine, per account. The routes
// take the Projects access rules (projectAccess), strict JSON, ETag/If-Match
// and one-sentence refusals naming the field. Nothing here asks a machine
// anything: the dialog browses beforehand, so isRepo and baseBranch are the
// client's hints, checked for shape only.

// folderProjectWriteLimit is how many folder-project writes one account may
// make per minute.
const folderProjectWriteLimit = 30

// maxFolderProjectBodyBytes bounds a request: the longest folder, name,
// branch, model and starter prompt, each JSON-escaped, fit well inside it, as
// does a reorder of 100 ids and versions.
const maxFolderProjectBodyBytes = 64 << 10

var folderAccessWords = accessWords{
	accounts:  "Using projects needs an account signed in through the browser.",
	signedOut: "Sign in to use projects.",
	readOnly:  "This account is read-only, so it can't use projects.",
}

// folderAccess is the Projects access rule with sentences naming projects.
func (s *server) folderAccess(next http.HandlerFunc) http.HandlerFunc {
	return s.featureAccess(folderAccessWords, next)
}

func (s *server) registerFolderProjectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/folder-projects", s.folderAccess(s.folderProjectList))
	mux.HandleFunc("POST /api/v2/folder-projects", s.folderAccess(s.folderProjectWrite(s.folderProjectCreate)))
	mux.HandleFunc("POST /api/v2/folder-projects/reorder", s.folderAccess(s.folderProjectWrite(s.folderProjectReorder)))
	mux.HandleFunc("POST /api/v2/folder-projects/import-saved", s.folderAccess(s.folderProjectWrite(s.folderProjectImportSaved)))
	mux.HandleFunc("POST /api/v2/folder-projects/from-github", s.folderAccess(s.folderProjectWrite(s.folderProjectFromGitHub)))
	mux.HandleFunc("GET /api/v2/folder-projects/clones/{id}", s.folderAccess(s.folderProjectClone))
	// The repositories a machine's GitHub sign-in reaches, to choose one to
	// clone. It makes the machine run gh, so it refuses another site and
	// counts as a write, as a clone's state does.
	mux.HandleFunc("GET /api/v2/folder-projects/github-repos", s.folderAccess(s.sameOriginRead(s.folderProjectWrite(s.folderProjectGitHubRepos))))
	mux.HandleFunc("GET /api/v2/folder-projects/{id}", s.folderAccess(s.folderProjectGet))
	// {part} is "clone" or "variables". The first makes a machine run git and
	// counts as a write, so unlike the other reads it refuses a request from
	// another site. The pattern is spelled with a wildcard because
	// ".../{id}/clone" and ".../clones/{id}" would both match ".../clones/clone".
	cloneState, variables := s.folderAccess(s.sameOriginRead(s.folderProjectWrite(s.folderProjectCloneState))), s.projectVariablesAccess(s.projectVariables)
	mux.HandleFunc("GET /api/v2/folder-projects/{id}/{part}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("part") == "variables" {
			variables(w, r)
			return
		}
		cloneState(w, r)
	})
	mux.HandleFunc("PUT /api/v2/folder-projects/{id}/variables/{name}", s.projectVariablesAccess(s.projectVariableSet))
	mux.HandleFunc("DELETE /api/v2/folder-projects/{id}/variables/{name}", s.projectVariablesAccess(s.projectVariableRemove))
	mux.HandleFunc("PATCH /api/v2/folder-projects/{id}", s.folderAccess(s.folderProjectWrite(s.folderProjectUpdate)))
	// Keep a temporary project (one reet cloned for a start): it becomes an
	// ordinary project and is never removed by reet.
	mux.HandleFunc("POST /api/v2/folder-projects/{id}/keep", s.folderAccess(s.folderProjectWrite(s.folderProjectKeep)))
	mux.HandleFunc("DELETE /api/v2/folder-projects/{id}", s.folderAccess(s.folderProjectWrite(s.folderProjectDelete)))
	s.registerProjectGroupRoutes(mux)
}

// folderProjectWrite admits at most folderProjectWriteLimit writes per
// account per minute. Every write that reaches it counts, refused or not.
func (s *server) folderProjectWrite(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.chargeFolderWrite(w, s.uid(r)) {
			return
		}
		next(w, r)
	}
}

// chargeFolderWrite counts one folder-project write for uid, or answers 429
// (and reports false) when the minute's writes are used up.
func (s *server) chargeFolderWrite(w http.ResponseWriter, uid int64) bool {
	key := strconv.FormatInt(uid, 10)
	s.folderWritesMu.Lock()
	allowed := s.folderWrites.Allow(key)
	if allowed {
		s.folderWrites.Hit(key)
	}
	s.folderWritesMu.Unlock()
	if !allowed {
		writeErrCode(w, http.StatusTooManyRequests, "project_rate_limited", "", sentenceSlowDown, "")
	}
	return allowed
}

// folderProjectBody decodes exactly one JSON object with no unknown fields.
func folderProjectBody(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFolderProjectBodyBytes)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err := d.Decode(out)
	if err == nil {
		if extra := d.Decode(new(any)); extra != io.EOF {
			err = extra
			if err == nil {
				err = errors.New("more than one JSON value")
			}
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeErrCode(w, http.StatusRequestEntityTooLarge, "too_large", "", "That request is too large for a project.", "")
	} else {
		writeErrCode(w, http.StatusBadRequest, "invalid_request", "", "That request isn't a project reet can read.", "")
	}
	return false
}

// folderProjectOptionalBody is folderProjectBody for a request that may come
// without a body: an empty one leaves out as it is.
func folderProjectOptionalBody(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFolderProjectBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrCode(w, http.StatusRequestEntityTooLarge, "too_large", "", "That request is too large for a project.", "")
		return false
	}
	if strings.TrimSpace(string(raw)) == "" {
		return true
	}
	r.Body = io.NopCloser(strings.NewReader(string(raw)))
	return folderProjectBody(w, r, out)
}

// folderProjectInput is the body of a create or an update. On an update a
// field that is absent or null keeps its saved value, and "" clears a text
// field (name falls back to the folder's name).
type folderProjectInput struct {
	Host            *string `json:"host"`
	Dir             *string `json:"dir"`
	Name            *string `json:"name"`
	IsRepo          *bool   `json:"isRepo"`
	BaseBranch      *string `json:"baseBranch"`
	WorktreeDefault *string `json:"worktreeDefault"`
	PullLatest      *string `json:"pullLatest"`
	DefaultTool     *string `json:"defaultTool"`
	DefaultModel    *string `json:"defaultModel"`
	DefaultEffort   *string `json:"defaultEffort"`
	DefaultYolo     *bool   `json:"defaultYolo"`
	StarterPrompt   *string `json:"starterPrompt"`
	// Colour is the rail colour ("" clears it).
	Colour *string `json:"colour"`
	// Note can only be cleared (""): it is written by the migration of
	// saved Projects and shown once.
	Note *string `json:"note"`
	// DeliveryPolicy replaces the project's delivery policy whole: what a
	// Factory delivery here is held to before it is accepted or merged.
	DeliveryPolicy *store.DeliveryPolicy `json:"deliveryPolicy"`
	// IssueLabel is the GitHub label whose open issues wait on the Factory page ("" turns that off).
	IssueLabel *string `json:"issueLabel"`
	// Isolation is where an agent may work: anywhere (""), only in a worktree or a microVM ("worktree"), or only in a
	// microVM ("vm").
	Isolation *string `json:"isolation"`
	// NoYolo keeps every agent in the project off reet's YOLO. Turning it on turns DefaultYolo off.
	NoYolo *bool `json:"noYolo"`
}

// checkYolo refuses YOLO as the default of a project that does not allow it. p is the project with the body applied.
func (in folderProjectInput) checkYolo(p store.FolderProject) *projectRefusal {
	if p.NoYolo && in.DefaultYolo != nil && *in.DefaultYolo {
		return &projectRefusal{422, "yolo_conflict", "defaultYolo", "This project does not allow YOLO, so its sessions cannot open with it. Choose Ask me under Approvals.", ""}
	}
	return nil
}

// checkNote refuses a note other than "": only the migration writes one.
func (in folderProjectInput) checkNote() *projectRefusal {
	if in.Note != nil && *in.Note != "" {
		return &projectRefusal{422, "invalid_note", "note", "The note can only be cleared.", ""}
	}
	return nil
}

func (in folderProjectInput) apply(p store.FolderProject) store.FolderProject {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&p.Host, in.Host)
	set(&p.Dir, in.Dir)
	set(&p.Name, in.Name)
	set(&p.BaseBranch, in.BaseBranch)
	set(&p.WorktreeDefault, in.WorktreeDefault)
	set(&p.PullLatest, in.PullLatest)
	set(&p.DefaultTool, in.DefaultTool)
	set(&p.DefaultModel, in.DefaultModel)
	set(&p.DefaultEffort, in.DefaultEffort)
	set(&p.StarterPrompt, in.StarterPrompt)
	set(&p.Colour, in.Colour)
	set(&p.Note, in.Note)
	set(&p.IssueLabel, in.IssueLabel)
	set(&p.Isolation, in.Isolation)
	if in.IsRepo != nil {
		p.IsRepo = *in.IsRepo
	}
	if in.DefaultYolo != nil {
		p.DefaultYolo = *in.DefaultYolo
	}
	if in.NoYolo != nil {
		p.NoYolo = *in.NoYolo
	}
	if in.DeliveryPolicy != nil {
		p.DeliveryPolicy = *in.DeliveryPolicy
	}
	return p
}

var sentenceFolderPrompt = fmt.Sprintf("The starter prompt must be valid text of at most %d bytes, without control characters other than line breaks, and must not start with a dash.", terminalproto.MaxPromptBytes)

const (
	sentenceFolderNotFound = "That project isn't on this account."
	sentenceFolderChanged  = "Someone changed this project. Reload it, then try again."
	sentenceFolderDir      = "The folder must be an absolute path starting with /, at most 4096 bytes, without control characters or line separators."
	sentenceFolderName     = "Give the project a name of 1 to 80 characters, without line breaks or control characters."
	sentenceFolderMachine  = "That machine isn't enrolled on this account."
	sentenceFolderEffort   = "Choose a thinking level the agent offers, or the agent's default."
)

// folderRefusal maps every store error for folder projects to a code and one
// sentence. machine is the machine's name for project_exists (see
// machineLabel). Unknown errors are
// a 500 and are logged without request content.
func folderRefusal(err error, machine string) *projectRefusal {
	switch {
	case errors.Is(err, store.ErrFolderProjectNotFound):
		// The same code and sentence as a terminal create naming the project.
		return &projectRefusal{404, "project_not_found", "", sentenceFolderNotFound, ""}
	case errors.Is(err, store.ErrFolderProjectChanged):
		return &projectRefusal{409, "project_changed", "", sentenceFolderChanged, ""}
	case errors.Is(err, store.ErrFolderProjectExists):
		return &projectRefusal{409, "project_exists", "dir", machine + " already has a project for that folder.", ""}
	case errors.Is(err, store.ErrFolderProjectLimit):
		return &projectRefusal{409, "project_limit", "", fmt.Sprintf("You have %d projects, the most reet keeps. Remove one first.", store.MaxFolderProjects), ""}
	case errors.Is(err, store.ErrFolderProjectName):
		// The name's shape is checked before saving, so here it is a clash.
		return &projectRefusal{409, "name_taken", "name", "Another project on this account already has that name.", ""}
	case errors.Is(err, store.ErrIssueIntakeTaken):
		return &projectRefusal{409, "issues_elsewhere", "issueLabel", "Another project already shows its GitHub issues, and one project can at a time. Clear its label first.", ""}
	case errors.Is(err, store.ErrFolderProjectInvalid):
		return &projectRefusal{422, "invalid_project", "", "Something in that project can't be saved. Check each field and try again.", ""}
	}
	log.Printf("folder projects: store error: %v", err)
	return &projectRefusal{500, "server_error", "", "reet couldn't do that just now. Try again.", ""}
}

// validProjectColour accepts "" (no colour) and the store's palette ids, so
// the API refuses a bad colour against the field rather than the general
// invalid project.
func validProjectColour(c string) bool {
	if c == "" {
		return true
	}
	for _, allowed := range store.FolderProjectColours {
		if c == allowed {
			return true
		}
	}
	return false
}

// folderNameShape is the store's name rule: 1 to 80 characters of plain text.
func folderNameShape(name string) bool {
	n := utf8.RuneCountInString(name)
	validLength := n >= 1 && n <= store.MaxProjectNameRunes
	if !validLength || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		isControl := unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
		isSeparator := unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
		if isControl || isSeparator {
			return false
		}
	}
	return true
}

// machineNames maps each of the account's enrolled machines (its enrollment
// id, which a project's Host holds) to its current name. A VM is among them,
// under the name NAME.HOST: a project cloned into one is on it.
func (s *server) machineNames(uid int64) (map[string]string, error) {
	names, _, err := s.machineNamesAndVMs(uid)
	return names, err
}

// machineNamesAndVMs is machineNames, and which of those ids are VMs: a
// project on one is not offered to start an agent or a Factory outcome in.
func (s *server) machineNamesAndVMs(uid int64) (map[string]string, map[string]bool, error) {
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return nil, nil, err
	}
	names := make(map[string]string, len(agents))
	vms := make(map[string]bool)
	for _, a := range agents {
		names[a.ID] = a.Host
		if a.ParentID != "" {
			vms[a.ID] = true
		}
	}
	return names, vms, nil
}

// machineLabel is the machine's name for a sentence, or "that machine" when
// it is no longer enrolled.
func machineLabel(names map[string]string, host string) string {
	if name := names[host]; name != "" {
		return name
	}
	return "that machine"
}

// checkFolderProject refuses, with a precise code and field, everything the
// store would refuse only as a general invalid project, and a machine that is
// not one of the account's enrolled machines. Host is the machine's
// enrollment id, matched exactly; p.Dir comes back cleaned. saved is the
// project being updated (nil on create): its own machine and folder stay
// acceptable after the machine is forgotten; anything else on it does not.
func (s *server) checkFolderProject(uid int64, names map[string]string, p *store.FolderProject, saved *store.FolderProject) *projectRefusal {
	dir, err := store.CleanProjectDir(p.Dir)
	if err != nil {
		return &projectRefusal{422, "invalid_dir", "dir", sentenceFolderDir, ""}
	}
	p.Dir = dir
	samePlace := saved != nil && p.Host == saved.Host && p.Dir == saved.Dir
	if !samePlace {
		if _, enrolled := names[p.Host]; !enrolled {
			return &projectRefusal{422, "unknown_machine", "host", sentenceFolderMachine, ""}
		}
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name != "" && !folderNameShape(p.Name) {
		return &projectRefusal{422, "invalid_name", "name", sentenceFolderName, ""}
	}
	if p.BaseBranch != "" && !terminalproto.ValidRefName(p.BaseBranch) {
		return &projectRefusal{422, "invalid_branch", "baseBranch", "The base branch must be blank or a valid git branch name of at most 255 bytes.", ""}
	}
	switch p.WorktreeDefault {
	case "", "inherit", "yes", "no":
	default:
		return &projectRefusal{422, "invalid_worktree_default", "worktreeDefault", "Choose whether each session gets a worktree: inherit, yes or no.", ""}
	}
	switch p.PullLatest {
	case "", "inherit", "yes", "no":
	default:
		return &projectRefusal{422, "invalid_pull_latest", "pullLatest", "Choose whether each session starts from GitHub's latest code: inherit, yes or no.", ""}
	}
	if _, err := store.NormalizeDeliveryPolicy(p.DeliveryPolicy); err != nil {
		return &projectRefusal{422, "invalid_delivery_policy", "deliveryPolicy", fmt.Sprintf("List at most %d required checks, one per line, each a name of up to 100 bytes of plain text.", store.MaxRequiredChecks), ""}
	}
	if !store.ValidIsolation(p.Isolation) {
		return &projectRefusal{422, "invalid_isolation", "isolation", "Choose where agents may work: anywhere, only in a worktree or a microVM, or only in a microVM.", ""}
	}
	if p.Isolation != "" && !p.IsRepo {
		return &projectRefusal{422, "isolation_needs_git", "isolation", "Only a git repository can keep agents to a worktree or a microVM. Let them work anywhere, or choose a repository's folder.", ""}
	}
	if p.Isolation == store.IsolationVM {
		if _, _, onVM := s.vmHostOf(uid, p.Host); onVM {
			return &projectRefusal{422, "isolation_in_vm", "isolation", "This project is already on a microVM, so its agents work in one.", ""}
		}
	}
	if label := strings.TrimSpace(p.IssueLabel); label != "" && !terminalproto.ValidIssueLabel(label) {
		return &projectRefusal{422, "invalid_issue_label", "issueLabel", "Name one GitHub label: up to 50 characters, without a comma.", ""}
	}
	if !validProjectColour(p.Colour) {
		return &projectRefusal{422, "invalid_colour", "colour", "Choose a colour from the palette, or no colour.", ""}
	}
	if p.DefaultTool != "" && !terminalproto.ValidToolV2(p.DefaultTool) {
		return &projectRefusal{422, "invalid_tool", "defaultTool", sentenceToolChoice, ""}
	}
	if p.DefaultModel != "" && !terminalproto.ValidModel(p.DefaultModel) {
		return &projectRefusal{422, "invalid_model", "defaultModel", sentenceModel, ""}
	}
	defaultsChanged := saved == nil || p.DefaultTool != saved.DefaultTool || p.DefaultModel != saved.DefaultModel || p.DefaultEffort != saved.DefaultEffort
	missingTool := p.DefaultModel != "" && p.DefaultTool == ""
	if defaultsChanged && missingTool {
		return &projectRefusal{422, "invalid_model", "defaultModel", "Choose a default agent before setting a default model.", ""}
	}
	if !terminalproto.ValidEffort(p.DefaultEffort) {
		return &projectRefusal{422, "invalid_effort", "defaultEffort", sentenceFolderEffort, ""}
	}
	checkEffort := defaultsChanged && p.DefaultEffort != ""
	if checkEffort && p.DefaultTool == "" {
		return &projectRefusal{422, "invalid_effort", "defaultEffort", "A default effort needs a default agent that takes one.", ""}
	}
	// An effort only the agent's chat takes (OpenCode) is kept, as the agent's own default effort is; a terminal is not sent it.
	if checkEffort && !terminalproto.ToolTakesEffortLevel(p.DefaultTool, p.DefaultEffort) && !terminalproto.ChatTakesEffort(p.DefaultTool) {
		return &projectRefusal{422, "invalid_effort", "defaultEffort", sentenceFolderEffort, ""}
	}
	// A saved prompt's shape is checked again only when it changes, so one
	// that today's rules refuse does not block editing anything else. The
	// two-words rule depends on the agent too, so it is checked again when
	// either changes.
	promptChanged := saved == nil || p.StarterPrompt != saved.StarterPrompt
	if p.StarterPrompt != "" && promptChanged {
		validLength := len(p.StarterPrompt) <= terminalproto.MaxPromptBytes &&
			!strings.HasPrefix(p.StarterPrompt, "-")
		if !validLength || !terminalproto.ValidPrompt(p.StarterPrompt) {
			return &projectRefusal{422, "invalid_prompt", "starterPrompt", sentenceFolderPrompt, ""}
		}
	}
	toolChanged := saved != nil && p.DefaultTool != saved.DefaultTool
	recheckPrompt := promptChanged || toolChanged
	if recheckPrompt && terminalproto.PromptNeedsWords(p.DefaultTool, p.StarterPrompt) {
		return &projectRefusal{422, "prompt_unsupported", "starterPrompt", "Write the starter prompt as at least two words.", ""}
	}
	return nil
}

// folderProjectView is a project as the API shows it. StarterPrompt is set
// only by the single read, for its owner's edit form.
type folderProjectView struct {
	ID string `json:"id"`
	// Host is the machine's enrollment id (the agentId of browse, branches
	// and terminal create); Machine is its current name, "" once forgotten.
	Host    string `json:"host"`
	Machine string `json:"machine"`
	// OnVM is true when the project is on a reet microVM; Start an agent and
	// a Factory outcome do not offer it.
	OnVM       bool   `json:"onVm,omitempty"`
	Dir        string `json:"dir"`
	Name       string `json:"name"`
	IsRepo     bool   `json:"isRepo"`
	BaseBranch string `json:"baseBranch"`
	Colour     string `json:"colour"`
	// Origin is the GitHub repository (owner/name) the project was added
	// from; Cloned says reet made that clone. Both are left out for a folder
	// added by path.
	Origin string `json:"origin,omitempty"`
	Cloned bool   `json:"cloned,omitempty"`
	// CopiedFrom is the saved project whose folder was copied into a VM to
	// make this one; left out for any other project.
	CopiedFrom string `json:"copiedFrom,omitempty"`
	// Temporary marks a project reet made for one start, which it removes
	// with its clone once nothing uses it and nothing would be lost;
	// KeptBecause is why it last stayed. Both are left out otherwise.
	Temporary   bool   `json:"temporary,omitempty"`
	KeptBecause string `json:"keptBecause,omitempty"`
	// Remote is the GitHub repository (owner/name) a folder added by path
	// pushes to, as its machine reported its origin; left out when it has none
	// on github.com or has not been asked yet.
	Remote          string `json:"remote,omitempty"`
	WorktreeDefault string `json:"worktreeDefault"`
	// PullLatest is whether an isolated session starts from GitHub's latest
	// commit for the base branch: "inherit" (the account's setting), "yes" or
	// "no".
	PullLatest       string  `json:"pullLatest"`
	DefaultTool      string  `json:"defaultTool"`
	DefaultModel     string  `json:"defaultModel"`
	DefaultEffort    string  `json:"defaultEffort"`
	DefaultYolo      bool    `json:"defaultYolo"`
	HasStarterPrompt bool    `json:"hasStarterPrompt"`
	StarterPrompt    *string `json:"starterPrompt,omitempty"`
	// DeliveryPolicy is what a Factory delivery here is held to; each field
	// left out is the default.
	DeliveryPolicy store.DeliveryPolicy `json:"deliveryPolicy"`
	// IssueLabel is the GitHub label whose open issues wait on the Factory page, absent when off.
	IssueLabel string `json:"issueLabel,omitempty"`
	// Isolation is where an agent may work, absent when anywhere.
	Isolation string `json:"isolation,omitempty"`
	// NoYolo is whether the project keeps its agents off reet's YOLO, absent when it does not.
	NoYolo bool `json:"noYolo,omitempty"`
	// GroupID is the group that holds the project ("" for ungrouped).
	GroupID string `json:"groupId,omitempty"`
	// Note is the migration's one-time notice: the saved Projects (by name)
	// with this folder whose shared prompts were not kept. "" when none.
	Note      string `json:"note"`
	Position  int    `json:"position"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Version   int64  `json:"version"`
	// Message is what a move to another machine left behind, in an edit's answer alone.
	Message string `json:"message,omitempty"`
}

func viewFolderProject(p store.FolderProject, names map[string]string, vms map[string]bool) folderProjectView {
	return folderProjectView{ID: p.ID, Host: p.Host, Machine: names[p.Host], OnVM: vms[p.Host], Dir: p.Dir, Name: p.Name, IsRepo: p.IsRepo, BaseBranch: p.BaseBranch, WorktreeDefault: p.WorktreeDefault, PullLatest: p.PullLatest,
		DefaultTool: p.DefaultTool, DefaultModel: p.DefaultModel, DefaultEffort: p.DefaultEffort, DefaultYolo: p.DefaultYolo, HasStarterPrompt: p.StarterPrompt != "", DeliveryPolicy: p.DeliveryPolicy, IssueLabel: p.IssueLabel, Isolation: p.Isolation, NoYolo: p.NoYolo, Colour: p.Colour, Origin: p.Origin, Cloned: p.Cloned, CopiedFrom: p.CopiedFrom, Temporary: p.Temporary, KeptBecause: p.KeptBecause, Remote: p.Remote, Note: p.Note, Position: p.Position,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, Version: p.Version}
}

// auditFolderProject records a change: the project, its machine (id, and
// name as host, as a terminal launch records them), folder and name. The
// starter prompt is never part of it.
func (s *server) auditFolderProject(uid int64, action string, p store.FolderProject, names map[string]string) {
	s.event(uid, "ui", action, "", folderAuditDetail(p, names))
}

// folderAuditDetail is what a folder project's audit row records.
func folderAuditDetail(p store.FolderProject, names map[string]string) map[string]any {
	return map[string]any{"project": p.ID, "machine": p.Host, "host": names[p.Host], "folder": p.Dir, "name": p.Name}
}

func (s *server) writeFolderProjects(w http.ResponseWriter, uid int64) {
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	waiting, err := s.st.SavedWaitingFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	members, err := s.st.FolderProjectGroupsFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	writeJSON(w, http.StatusOK, s.folderListAnswer(projects, names, vms, members, waiting, nil))
}

// folderListAnswer is the list answer: the projects in rail order and
// savedWaiting, how many saved Project repositories wait for room. extra
// adds fields (the import's counts and sentence).
func (s *server) folderListAnswer(projects []store.FolderProject, names map[string]string, vms map[string]bool, members map[string]string, waiting int, extra map[string]any) map[string]any {
	out := make([]folderProjectView, 0, len(projects))
	for _, p := range projects {
		v := viewFolderProject(p, names, vms)
		v.GroupID = members[p.ID]
		out = append(out, v)
	}
	answer := map[string]any{"projects": out, "savedWaiting": waiting}
	for k, v := range extra {
		answer[k] = v
	}
	return answer
}

// folderProjectImportSaved brings in the account's saved Project
// repositories that waited for room (MigrateProjectsToFoldersFor), with the
// migration's rules and audit. The body is empty or {}. Nothing waiting, or
// still no room, is a 200 that creates nothing and says so.
func (s *server) folderProjectImportSaved(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFolderProjectBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrCode(w, http.StatusRequestEntityTooLarge, "too_large", "", "That request is too large for a project.", "")
		return
	}
	if strings.TrimSpace(string(raw)) != "" {
		r.Body = io.NopCloser(strings.NewReader(string(raw)))
		var in struct{}
		if !folderProjectBody(w, r, &in) {
			return
		}
	}
	uid := s.uid(r)
	rep, err := s.st.MigrateProjectsToFoldersFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	projects, err := s.st.ListFolderProjectsFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	waiting, err := s.st.SavedWaitingFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	members, err := s.st.FolderProjectGroupsFor(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	var message string
	switch {
	case rep.Created > 0 && waiting > 0:
		message = fmt.Sprintf("Added %s as projects. %s still waiting for room.", savedRepositories(rep.Created), savedRepositoriesAre(waiting))
	case rep.Created > 0:
		message = fmt.Sprintf("Added %s as projects.", savedRepositories(rep.Created))
	case waiting > 0:
		message = fmt.Sprintf("%s waiting for room. Remove a project, then try again.", savedRepositoriesAre(waiting))
	default:
		// Only what could still become a project waits: a folder already in
		// reet (now, or brought in before and removed since) or one reet
		// cannot use is not counted.
		message = "Nothing is waiting to be added: every saved folder is already in reet, or can't be used as a project."
	}
	writeJSON(w, http.StatusOK, s.folderListAnswer(projects, names, vms, members, waiting, map[string]any{"created": rep.Created, "skipped": rep.Skipped, "message": message}))
}

func savedRepositories(n int) string {
	if n == 1 {
		return "1 saved repository"
	}
	return fmt.Sprintf("%d saved repositories", n)
}

func savedRepositoriesAre(n int) string {
	if n == 1 {
		return "1 saved repository is"
	}
	return fmt.Sprintf("%d saved repositories are", n)
}

func (s *server) folderProjectList(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("legacy") {
		s.folderProjectLegacy(w, r)
		return
	}
	s.writeFolderProjects(w, s.uid(r))
}

// folderProjectLegacy answers ?legacy=<saved Project id> with {id}, the
// folder project made from that Project's first folder still on the account,
// so an old /projects/<id> address can open it. Unknown ids, another
// account's and removed ones are the same 404.
func (s *server) folderProjectLegacy(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("legacy")
	if id == "" {
		folderRefusal(store.ErrFolderProjectNotFound, "").write(w)
		return
	}
	p, err := s.st.FolderProjectForLegacyFor(s.uid(r), id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID})
}

func (s *server) folderProjectGet(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	p, err := s.st.FolderProjectFor(uid, r.PathValue("id"))
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	v := viewFolderProject(p, names, vms)
	if members, err := s.st.FolderProjectGroupsFor(uid); err == nil {
		v.GroupID = members[p.ID]
	}
	prompt := p.StarterPrompt
	v.StarterPrompt = &prompt
	w.Header().Set("ETag", projectETag(p.Version))
	writeJSON(w, http.StatusOK, v)
}

func (s *server) folderProjectCreate(w http.ResponseWriter, r *http.Request) {
	var in folderProjectInput
	if !folderProjectBody(w, r, &in) {
		return
	}
	uid := s.uid(r)
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	if refusal := in.checkNote(); refusal != nil {
		refusal.write(w)
		return
	}
	p := in.apply(store.FolderProject{})
	if refusal := in.checkYolo(p); refusal != nil {
		refusal.write(w)
		return
	}
	if refusal := s.checkFolderProject(uid, names, &p, nil); refusal != nil {
		refusal.write(w)
		return
	}
	saved, err := s.st.CreateFolderProjectFor(uid, p)
	if err != nil {
		folderRefusal(err, machineLabel(names, p.Host)).write(w)
		return
	}
	detail := folderAuditDetail(saved, names)
	// A project that starts with a policy other than the default records it, as an edit does.
	if saved.DeliveryPolicy != (store.DeliveryPolicy{}) {
		detail["deliveryPolicy"] = saved.DeliveryPolicy
	}
	if saved.Isolation != "" {
		detail["isolation"] = saved.Isolation
	}
	if saved.NoYolo {
		detail["noYolo"] = true
	}
	if saved.IssueLabel != "" {
		detail["issueLabel"] = saved.IssueLabel
		s.nudgeIssues()
	}
	s.event(uid, "ui", "project-add", "", detail)
	s.nudgeFolderRemotes()
	w.Header().Set("ETag", projectETag(saved.Version))
	writeJSON(w, http.StatusCreated, viewFolderProject(saved, names, vms))
}

func folderVersionRefused(w http.ResponseWriter) {
	writeErrCode(w, http.StatusBadRequest, "invalid_version", "", "The If-Match header must be the project's version number.", "")
}

// folderProjectUpdate merges the body into the saved project and saves it.
// With If-Match the store saves only if the stored version is still that one
// (409 project_changed otherwise); without it the last write wins, as with
// Projects. A project removed meanwhile is 404 and is not recreated.
func (s *server) folderProjectUpdate(w http.ResponseWriter, r *http.Request) {
	var in folderProjectInput
	if !folderProjectBody(w, r, &in) {
		return
	}
	expect, ok := ifMatch(r)
	if !ok {
		folderVersionRefused(w)
		return
	}
	uid := s.uid(r)
	// A move leaves the project's variables behind, so it waits for a change to them, from before the project is read.
	defer s.variableLocks.lock(uid, r.PathValue("id"))()
	current, err := s.st.FolderProjectFor(uid, r.PathValue("id"))
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, vms, err := s.machineNamesAndVMs(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	if refusal := in.checkNote(); refusal != nil {
		refusal.write(w)
		return
	}
	p := in.apply(current)
	if refusal := in.checkYolo(p); refusal != nil {
		refusal.write(w)
		return
	}
	if refusal := s.checkFolderProject(uid, names, &p, &current); refusal != nil {
		refusal.write(w)
		return
	}
	if p.Host != current.Host || p.Dir != current.Dir {
		if sentence, err := s.copyAway(uid, current); err != nil || sentence != "" {
			refuseCopyAway(w, sentence, err)
			return
		}
	}
	variables, err := s.st.ProjectVariablesFor(uid, current.ID)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	var saved, before store.FolderProject
	// Not while reet removes it as a temporary project: see temporaryGate.
	// An edit that leaves the delivery policy out keeps the stored one.
	if !unlessRemoving(uid, current.ID, func() {
		saved, before, err = s.st.PatchFolderProjectFor(uid, p, expect, in.DeliveryPolicy != nil, in.Isolation != nil, in.NoYolo != nil)
	}) {
		writeErrCode(w, http.StatusConflict, "project_removing", "", sentenceTemporaryRemoving, "")
		return
	}
	if err != nil {
		folderRefusal(err, machineLabel(names, p.Host)).write(w)
		return
	}
	detail := folderAuditDetail(saved, names)
	// A changed delivery policy is recorded whole: it can loosen what a delivery
	// is held to. It is compared with the row the edit replaced, not the one read
	// before it.
	if saved.DeliveryPolicy != before.DeliveryPolicy {
		detail["deliveryPolicy"] = saved.DeliveryPolicy
	}
	// Turning either off loosens what agents may do, so both ways are recorded.
	if saved.Isolation != before.Isolation {
		detail["isolation"] = saved.Isolation
	}
	if saved.NoYolo != before.NoYolo {
		detail["noYolo"] = saved.NoYolo
	}
	if saved.IssueLabel != before.IssueLabel {
		detail["issueLabel"] = saved.IssueLabel
		s.nudgeIssues()
	}
	s.event(uid, "ui", "project-update", "", detail)
	message := ""
	if saved.Host != before.Host {
		s.auditVariablesRemoved(uid, "ui", before, names, variables)
		again := variablesToEnterAgain(variables, before.Host, machineLabel(names, saved.Host), vms[saved.Host])
		if s.settleVariables(uid, saved.ID) != nil { // What fails is still owed.
			if variables, err = s.st.ProjectVariablesFor(uid, saved.ID); err != nil {
				message = "Its variables may still be on " + machineLabel(names, before.Host) + "."
			} else {
				message = variablesLeftBehind(variables, saved.Host, names)
			}
		}
		message = strings.TrimSpace(again + " " + message)
	}
	if saved.Dir != current.Dir || saved.Host != current.Host {
		s.nudgeFolderRemotes()
	}
	v := viewFolderProject(saved, names, vms)
	v.Message = message
	// The rail replaces its card with this answer, so keep the group the project is in.
	if members, err := s.st.FolderProjectGroupsFor(uid); err == nil {
		v.GroupID = members[saved.ID]
	}
	w.Header().Set("ETag", projectETag(saved.Version))
	writeJSON(w, http.StatusOK, v)
}

// refuseCopyAway answers copyAway's refusal, or its error.
func refuseCopyAway(w http.ResponseWriter, sentence string, err error) {
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	writeErrCode(w, http.StatusConflict, "project_has_copy", "", sentence, "")
}

// folderProjectDelete removes the registry entry; sessions and worktrees stay
// on the machine. If-Match works as for an update. With the body
// {"deleteClone": true, "fingerprint": "..."} the clone reet made is deleted
// from the machine first (removeProjectClone), and the project is removed
// only when the machine confirms that; without it the folder is never
// touched and no machine is asked anything.
func (s *server) folderProjectDelete(w http.ResponseWriter, r *http.Request) {
	expect, ok := ifMatch(r)
	if !ok {
		folderVersionRefused(w)
		return
	}
	var in struct {
		DeleteClone bool   `json:"deleteClone"`
		Fingerprint string `json:"fingerprint"`
		DiscardWork bool   `json:"discard_work"`
	}
	if !folderProjectOptionalBody(w, r, &in) {
		return
	}
	uid := s.uid(r)
	id := r.PathValue("id")
	p, err := s.st.FolderProjectFor(uid, id)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	names, err := s.machineNames(uid)
	if err != nil {
		folderRefusal(err, "").write(w)
		return
	}
	if sentence, err := s.copyAway(uid, p); err != nil || sentence != "" {
		refuseCopyAway(w, sentence, err)
		return
	}
	// A copy's work is brought back by the sweep, which finds its VM through this project: removed, it never would be.
	if vm, host, onVM := s.vmHostOf(uid, p.Host); onVM {
		name, _, _ := strings.Cut(vm.Host, ".")
		folder, err := s.copyFolderOf(uid, p, host.ID, name)
		if err != nil {
			folderRefusal(err, "").write(w)
			return
		}
		running := p.Name + " still has its reet microVM. End its session first, so reet brings the work back to " + folder + "."
		if folder != "" && in.DiscardWork {
			// The person chose to lose the work a bring failed to bring back: the VM goes, and the copy with it.
			if !claimTemporary(uid, p) {
				writeErrCode(w, http.StatusConflict, "project_removing", "", sentenceTemporaryRemoving, "")
				return
			}
			defer releaseTemporary(uid, p.ID)
			if sentence := s.mayLoseWork(uid, p, vm.ID, name, folder, running); sentence != "" {
				code := map[bool]string{true: "copy_vm_running", false: "copy_not_brought"}[sentence == running]
				writeErrCode(w, http.StatusConflict, code, "", sentence, "")
				return
			}
			if sentence := s.removeVM(uid, vm.ID, name, host); sentence != "" {
				writeErrCode(w, http.StatusConflict, "vm_not_destroyed", "", sentence, "")
				return
			}
			s.forgetBringFailure(uid, host.ID+"/"+name)
			detail := folderAuditDetail(p, names)
			detail["vm"], detail["lostWork"] = name, folder
			s.event(uid, eventSource(r), "project-remove", "", detail)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Project removed, and its reet microVM with the work that never came back to " + folder + "."})
			return
		}
		if folder != "" {
			if sentence := s.bringByHand(uid, p, vm, host, folder, running); sentence != "" {
				s.refuseBring(w, uid, vm.ID, folder, sentence, running)
				return
			}
			if _, _, still := s.vmHostOf(uid, p.Host); !still {
				// The VM went once its work had landed, and its project with it.
				s.event(uid, eventSource(r), "project-remove", "", folderAuditDetail(p, names))
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Project removed. reet brought its work back to " + folder + " first, and its reet microVM is gone."})
				return
			}
		}
	}
	machine := machineLabel(names, p.Host)
	detail := folderAuditDetail(p, names)
	message := "Project removed. Its sessions and any worktrees stay on " + machine + "."
	answer := map[string]any{"ok": true}
	if vm, host, onVM := s.vmHostOf(uid, p.Host); onVM {
		name, _, _ := strings.Cut(vm.Host, ".")
		message = "Project removed. Its reet microVM " + name + " stays on " + host.Host + " with what is in it: destroy it on Machines when you are done with it."
	}
	if in.DeleteClone {
		if expect != 0 && expect != p.Version {
			folderRefusal(store.ErrFolderProjectChanged, machine).write(w)
			return
		}
		if !claimTemporary(uid, p) {
			writeErrCode(w, http.StatusConflict, "project_removing", "", sentenceTemporaryRemoving, "")
			return
		}
		defer releaseTemporary(uid, p.ID)
		removed, refusal := s.removeProjectClone(uid, p, machine, in.Fingerprint)
		if refusal != nil {
			if refusal.code == "clone_unconfirmed" {
				// The machine was asked and reet does not know what it did:
				// that is recorded, so a later plain remove is never the only
				// trace of a folder that may be gone.
				detail["unconfirmed"], detail["clonePath"] = true, p.Dir
				s.event(uid, eventSource(r), "project-clone-delete", "", detail)
			}
			refusal.write(w)
			return
		}
		// The clone is gone, so the project goes whatever its version is now.
		expect = 0
		detail["cloneDeleted"], detail["clonePath"] = true, removed
		answer["cloneDeleted"] = true
		message = "Project removed. " + cloneShown(p) + " was deleted from " + machine + "."
	}
	if p.Cloned && !in.DeleteClone {
		// A clone reet made, left alone by this removal. What became of it
		// before (an earlier delete reet could not confirm) is not known here.
		detail["cloned"] = true
	}
	left, err := s.removeFolderProject(uid, eventSource(r), p, names, expect)
	if left {
		message += " Its variables stay on their machine until reet can delete them there."
		answer["warn"] = true // the message says more than that it is done, so a page keeps it until it is dismissed
	}
	if in.DeleteClone && errors.Is(err, store.ErrFolderProjectNotFound) {
		// Another tab removed the project while the machine deleted the
		// clone, and recorded that removal: only the clone is recorded here.
		s.event(uid, eventSource(r), "project-clone-delete", "", detail)
		answer["message"] = message
		writeJSON(w, http.StatusOK, answer)
		return
	}
	if err != nil {
		if in.DeleteClone {
			// The folder is gone and the project is not: the deletion is
			// still recorded, under its own name.
			s.event(uid, eventSource(r), "project-clone-delete", "", detail)
			log.Printf("folder projects: store error after a clone was deleted: %v", err)
			writeErrCode(w, http.StatusInternalServerError, "clone_deleted_project_kept", "", "The clone on "+machine+" was deleted, but reet couldn't remove the project just now. Remove it again.", "")
			return
		}
		folderRefusal(err, machine).write(w)
		return
	}
	s.event(uid, eventSource(r), "project-remove", "", detail)
	if held, err := s.variableHolders(uid, p.ID); err != nil {
		log.Printf("folder projects: could not read what holds a removed project's variables: %v", err)
		message += " reet could not read which sessions and microVMs may still hold its variables."
		answer["warn"] = true
	} else if len(held) > 0 {
		answer["heldBy"], answer["warn"] = held, true
		message += variablesStillHeld(held)
	}
	answer["message"] = message
	writeJSON(w, http.StatusOK, answer)
}

// folderProjectReorder puts the account's projects in the order given. ids
// names every project once and versions[i] is the version read for ids[i]; a
// stale or partial view (including one naming a project another tab
// removed) is 409 project_changed and nothing moves. It answers
// the list in its new order, with the new versions.
func (s *server) folderProjectReorder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs      []string  `json:"ids"`
		Versions []int64   `json:"versions"`
		GroupIDs *[]string `json:"groupIds"`
	}
	if !folderProjectBody(w, r, &in) {
		return
	}
	idsMatchVersions := len(in.IDs) == len(in.Versions)
	groupsMatch := in.GroupIDs == nil || len(*in.GroupIDs) == len(in.IDs)
	validOrder := in.IDs != nil && idsMatchVersions && groupsMatch && len(in.IDs) <= store.MaxFolderProjects
	if !validOrder {
		writeErrCode(w, http.StatusUnprocessableEntity, "invalid_order", "ids", "List every project once, each with the version you read.", "")
		return
	}
	uid := s.uid(r)
	reorder := func() error {
		if in.GroupIDs == nil {
			return s.st.ReorderFolderProjectsFor(uid, in.IDs, in.Versions)
		}
		return s.st.ReorderFolderProjectsInGroupsFor(uid, in.IDs, in.Versions, *in.GroupIDs)
	}
	if err := reorder(); err != nil {
		if errors.Is(err, store.ErrProjectGroupForbidden) {
			writeErrCode(w, http.StatusUnprocessableEntity, "invalid_group", "groupIds", "Choose one of your groups for each project, or no group.", "")
			return
		}
		if errors.Is(err, store.ErrFolderProjectInvalid) {
			writeErrCode(w, http.StatusUnprocessableEntity, "invalid_order", "ids", "List every project once, each with the version you read.", "")
			return
		}
		folderRefusal(err, "").write(w)
		return
	}
	s.writeFolderProjects(w, uid)
}
