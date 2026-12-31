package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// MaxFolderProjects is the most folder projects one account can have.
const MaxFolderProjects = 100

const maxFolderProjectPromptBytes = terminalproto.MaxPromptBytes

// maxFolderProjectNoteBytes bounds the stored note, a JSON list of saved
// Project names.
const maxFolderProjectNoteBytes = 4000

// noteNames reads a stored note: a JSON list of whole Project names.
// Anything else (never written today) reads as one name.
func noteNames(raw string) []string {
	if raw == "" {
		return nil
	}
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return []string{raw}
	}
	return names
}

// encodeNote stores the names as a JSON list; none is "".
func encodeNote(names []string) string {
	if len(names) == 0 {
		return ""
	}
	b, _ := json.Marshal(names)
	return string(b)
}

// noteText is how a note reads: the names joined by ", ".
func noteText(raw string) string { return strings.Join(noteNames(raw), ", ") }

// maxFolderProjectHostBytes bounds Host, the machine's enrollment id
// (sync_agents.id), as remote agent authentication bounds ids.
const maxFolderProjectHostBytes = 128

var (
	ErrFolderProjectLimit    = fmt.Errorf("an account can have at most %d projects", MaxFolderProjects)
	ErrFolderProjectExists   = errors.New("that machine and folder is already a project")
	ErrFolderProjectChanged  = errors.New("the project changed since it was read")
	ErrFolderProjectName     = fmt.Errorf("a project name is 1 to %d characters of plain text, and no other project may have it", MaxProjectNameRunes)
	ErrFolderProjectNotFound = errors.New("project not found")
	// ErrFolderProjectInvalid wraps every other field refusal. Messages name
	// the field and the rule and never repeat a value.
	ErrFolderProjectInvalid = errors.New("invalid project")
)

// FolderProject is one folder on one machine. Host is the machine's
// enrollment id (sync_agents.id), never its name, so a rename keeps it.
// WorktreeDefault is "inherit"
// (use the person's setting), "yes" or "no". PullLatest is the same three
// answers for whether an isolated session starts from GitHub's latest commit
// for the base branch rather than this machine's copy. LegacyProjectID names
// the old multi-repository Project member it was made from ("" for a new
// project), so the migration can run again without making a second copy.
type FolderProject struct {
	ID, Host, Dir, Name                                                                              string
	IsRepo                                                                                           bool
	BaseBranch, WorktreeDefault, PullLatest, DefaultTool, DefaultModel, DefaultEffort, StarterPrompt string
	// DefaultYolo preselects YOLO approvals for a session started in this project. The launch still
	// passes the account, machine and agent gates and is confirmed before it starts.
	DefaultYolo bool
	// Colour is the rail colour the person chose ("", red, amber, green, blue
	// or violet). It names an identity, not a state, so it is never used for
	// status.
	Colour string
	// Origin is the GitHub repository ("owner/name") the project was added
	// from, "" for a folder added by path. Cloned says reet itself made the
	// clone (its marker is in the folder). Both are written once, on create,
	// and never change.
	Origin string
	Cloned bool
	// CopiedFrom is the saved project whose folder reet copied into a VM to make this one, "" for any other
	// project. Written once, on create, like Origin; its work comes back beside that project's folder.
	CopiedFrom string
	// Temporary marks a project reet made for one start: a repository picked
	// From GitHub in Start an agent or a Factory outcome, cloned for it, or a
	// project's folder copied into a VM. reet removes it once nothing uses it:
	// a clone on a machine only when nothing in it would be lost, a VM with
	// what is in it. Set only on create; KeepFolderProjectFor (the
	// person keeping it) clears it, and so does moving it to another folder.
	Temporary bool
	// KeptBecause is why reet last left a temporary project and its clone in
	// place, as the person reads it; "" when it has not had to. Only the
	// clean-up writes it.
	KeptBecause string
	// Remote is the GitHub repository ("owner/name") a folder added by path
	// pushes to, as its machine last reported its origin; "" when it has none
	// on github.com or has not been asked. RemoteCheckedAt is when it was last
	// asked (0: never). The controller learns them; an edit that moves the
	// project forgets them. A project added From GitHub has Origin instead.
	Remote          string
	RemoteCheckedAt int64
	Position        int
	LegacyProjectID string
	// Note is a one-time notice from the migration of saved Projects, as it
	// reads: the names of the other Projects with this folder whose shared
	// prompts were not kept ("A, B"). It is stored as a list of whole names,
	// is written only by the migration, and an update can only clear it ("").
	Note string
	// DeliveryPolicy is what a Factory delivery in this project is held to
	// before it is accepted or merged. Its zero value is the policy the
	// person chose for every project (docs/handoffs/stage-4.md), so a row
	// written before it existed needs nothing filled in.
	DeliveryPolicy DeliveryPolicy
	// Isolation is where an agent may work in this project: anywhere ("") or
	// only in a worktree or a microVM (IsolationWorktree), or only in a
	// microVM (IsolationVM).
	Isolation string
	// NoYolo keeps reet's YOLO out of this project: no agent starts on it here, or is put on it (NoYoloProjectFor).
	NoYolo bool
	// IssueLabel is the GitHub label whose open issues in this project's
	// repository wait on the Factory page; "" reads none. One project of an
	// account can have one (ErrIssueIntakeTaken).
	IssueLabel                    string
	CreatedAt, UpdatedAt, Version int64
}

// DeliveryPolicy is a project's delivery policy. Each field's zero value is
// the default: every check on the pull request's head must pass, an open
// review thread and a change request hold the delivery back, and Gaffer
// accepts only a verify that ran on another agent or model than the work.
type DeliveryPolicy struct {
	// RequiredChecks names the checks that must pass, one per line (a string,
	// so a project stays comparable); empty means every check reported on the
	// pull request's head. A named check not reported yet is waited for, like
	// one still running.
	RequiredChecks string `json:"requiredChecks,omitempty"`
	// AllowOpenThreads lets a delivery be accepted and merged with review
	// threads open.
	AllowOpenThreads bool `json:"allowOpenThreads,omitempty"`
	// AllowChangesRequested lets it through when a reviewer asked for changes.
	AllowChangesRequested bool `json:"allowChangesRequested,omitempty"`
	// AllowSameReviewer lets Gaffer accept a verify that ran on the same agent
	// and model as the work.
	AllowSameReviewer bool `json:"allowSameReviewer,omitempty"`
	// AllowOverride lets the person, never Gaffer or an MCP connection,
	// accept a delivery the policy holds back, giving a reason. An override
	// counts only while this stays on.
	AllowOverride bool `json:"allowOverride,omitempty"`
}

// MaxRequiredChecks and maxRequiredCheckBytes bound a policy's check names.
const (
	MaxRequiredChecks     = 20
	maxRequiredCheckBytes = 100
)

// Scan reads the policy from its column: "" (every row written before the
// policy existed) is the default.
func (d *DeliveryPolicy) Scan(v any) error {
	*d = DeliveryPolicy{}
	var raw []byte
	switch v := v.(type) {
	case nil:
		return nil
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		return fmt.Errorf("delivery policy: unexpected %T", v)
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, d)
}

// Checks is RequiredChecks as a list; none means every check.
func (d DeliveryPolicy) Checks() []string {
	if d.RequiredChecks == "" {
		return nil
	}
	return strings.Split(d.RequiredChecks, "\n")
}

// column is the policy as stored: "" for the default, else its JSON.
func (d DeliveryPolicy) column() string {
	if d != (DeliveryPolicy{}) {
		raw, _ := json.Marshal(d)
		return string(raw)
	}
	return ""
}

// NormalizeDeliveryPolicy trims the check names, drops blank lines and
// repeats, and refuses a list too long or a name too long or not plain text.
func NormalizeDeliveryPolicy(d DeliveryPolicy) (DeliveryPolicy, error) {
	var names []string
	for _, name := range strings.Split(d.RequiredChecks, "\n") {
		name = strings.TrimSpace(name)
		if len(name) > maxRequiredCheckBytes || !plainText(name) {
			return d, folderInvalid("a required check is a name of at most %d bytes of plain text", maxRequiredCheckBytes)
		}
		if name == "" || slices.Contains(names, name) {
			continue
		}
		// Refused at the first name over the limit, so a long list is never compared whole.
		if len(names) == MaxRequiredChecks {
			return d, folderInvalid("name at most %d required checks", MaxRequiredChecks)
		}
		names = append(names, name)
	}
	d.RequiredChecks = strings.Join(names, "\n")
	return d, nil
}

func (s *Store) migrateFolderProjects() error {
	return s.withTx(func(tx *sql.Tx) error {
		for _, stmt := range []string{
			`CREATE TABLE IF NOT EXISTS folder_projects (
				id TEXT NOT NULL, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				host TEXT NOT NULL, dir TEXT NOT NULL,
				name TEXT NOT NULL, name_key TEXT NOT NULL,
				is_repo INTEGER NOT NULL DEFAULT 0,
				base_branch TEXT NOT NULL DEFAULT '',
				worktree_default TEXT NOT NULL DEFAULT 'inherit' CHECK(worktree_default IN ('inherit','yes','no')),
				pull_latest TEXT NOT NULL DEFAULT 'inherit' CHECK(pull_latest IN ('inherit','yes','no')),
				default_tool TEXT NOT NULL DEFAULT '', default_model TEXT NOT NULL DEFAULT '',
				default_effort TEXT NOT NULL DEFAULT '',
				default_yolo INTEGER NOT NULL DEFAULT 0,
				starter_prompt TEXT NOT NULL DEFAULT '',
				colour TEXT NOT NULL DEFAULT '',
				origin TEXT NOT NULL DEFAULT '',
				cloned INTEGER NOT NULL DEFAULT 0,
				copied_from TEXT NOT NULL DEFAULT '',
				temporary INTEGER NOT NULL DEFAULT 0,
				kept_because TEXT NOT NULL DEFAULT '',
				remote TEXT NOT NULL DEFAULT '',
				remote_checked_at INTEGER NOT NULL DEFAULT 0,
				remote_tried_at INTEGER NOT NULL DEFAULT 0,
				position INTEGER NOT NULL CHECK(position>=0),
				legacy_project_id TEXT,
				note TEXT NOT NULL DEFAULT '',
				created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
				version INTEGER NOT NULL DEFAULT 1,
				PRIMARY KEY(user_id,id))`,
			`CREATE UNIQUE INDEX IF NOT EXISTS folder_projects_name ON folder_projects(user_id,name_key)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS folder_projects_legacy ON folder_projects(user_id,legacy_project_id) WHERE legacy_project_id IS NOT NULL`,
			// Which folder project each member of a saved Project became
			// (legacy_key "<projectID>:<position>"), also when two Projects
			// share one folder or the folder was already registered; a
			// legacy_key of just "<projectID>" with an empty folder_project_id
			// marks a Project whose migration was audited. No foreign key: a
			// folder project the person removes stays removed.
			`CREATE TABLE IF NOT EXISTS folder_project_legacy (
				user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				legacy_key TEXT NOT NULL, folder_project_id TEXT NOT NULL,
				PRIMARY KEY(user_id,legacy_key))`,
			// Each account's saved Projects as last migrated (counts and
			// newest change): a start passes over an account that matches.
			`CREATE TABLE IF NOT EXISTS folder_project_migration (
				user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
				fingerprint TEXT NOT NULL)`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		// Tables made before the migration notice gain the column.
		var hasNote int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name='note'`).Scan(&hasNote); err != nil {
			return err
		}
		if hasNote == 0 {
			if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN note TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
		// Tables made before the project colour gain the column too.
		var hasColour int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name='colour'`).Scan(&hasColour); err != nil {
			return err
		}
		if hasColour == 0 {
			if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN colour TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
		// Tables made before project effort gain the column. Existing rows
		// keep "", the agent's own default.
		var hasEffort int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name='default_effort'`).Scan(&hasEffort); err != nil {
			return err
		}
		if hasEffort == 0 {
			if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN default_effort TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
		// Tables made before a project could choose whether sessions start
		// from GitHub's latest commit gain the column; existing rows inherit.
		var hasPullLatest int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name='pull_latest'`).Scan(&hasPullLatest); err != nil {
			return err
		}
		if hasPullLatest == 0 {
			if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN pull_latest TEXT NOT NULL DEFAULT 'inherit'`); err != nil {
				return err
			}
		}
		// Tables made before a project could default to YOLO gain the column.
		// Existing rows keep 0, Ask me.
		var hasYolo int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name='default_yolo'`).Scan(&hasYolo); err != nil {
			return err
		}
		if hasYolo == 0 {
			if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN default_yolo INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
		}
		// Tables made before a project could come from GitHub gain its origin
		// and whether reet cloned it. Existing rows keep "" and 0: added by path.
		for _, col := range []struct{ name, def string }{
			{"origin", `origin TEXT NOT NULL DEFAULT ''`},
			{"cloned", `cloned INTEGER NOT NULL DEFAULT 0`},
			// Tables made before a project could be temporary: every
			// existing project stays.
			{"temporary", `temporary INTEGER NOT NULL DEFAULT 0`},
			{"kept_because", `kept_because TEXT NOT NULL DEFAULT ''`},
			// Tables made before folder repositories reported their GitHub
			// origin: every project is asked again.
			{"remote", `remote TEXT NOT NULL DEFAULT ''`},
			{"remote_checked_at", `remote_checked_at INTEGER NOT NULL DEFAULT 0`},
			{"remote_tried_at", `remote_tried_at INTEGER NOT NULL DEFAULT 0`},
			// Tables made before a folder could be copied into a VM: nothing was copied.
			{"copied_from", `copied_from TEXT NOT NULL DEFAULT ''`},
			// Tables made before a project had a delivery policy: every project has the default.
			{"delivery_policy", `delivery_policy TEXT NOT NULL DEFAULT ''`},
			// Tables made before a project could show GitHub issues: none does.
			{"issue_label", `issue_label TEXT NOT NULL DEFAULT ''`},
			// Tables made before a project could require isolation: none does.
			{"isolation", `isolation TEXT NOT NULL DEFAULT ''`},
			// Tables made before a project could refuse YOLO: none does.
			{"no_yolo", `no_yolo INTEGER NOT NULL DEFAULT 0`},
		} {
			var has int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('folder_projects') WHERE name=?`, col.name).Scan(&has); err != nil {
				return err
			}
			if has == 0 {
				if _, err := tx.Exec(`ALTER TABLE folder_projects ADD COLUMN ` + col.def); err != nil {
					return err
				}
			}
		}
		// Hosts were once machine names (index folder_projects_machine, on
		// lower(host)). Where exactly one of the account's machines has the
		// name, and no row already holds that machine and folder, the name
		// becomes the machine's id; any other row is left as it was. Runs
		// once: the old index is dropped right after.
		var old int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='folder_projects_machine'`).Scan(&old); err != nil {
			return err
		}
		if old > 0 {
			if _, err := tx.Exec(`UPDATE folder_projects SET host=(SELECT a.id FROM sync_agents a WHERE a.user_id=folder_projects.user_id AND lower(a.host)=lower(folder_projects.host))
				WHERE NOT EXISTS(SELECT 1 FROM sync_agents a WHERE a.user_id=folder_projects.user_id AND a.id=folder_projects.host)
				AND (SELECT COUNT(*) FROM sync_agents a WHERE a.user_id=folder_projects.user_id AND lower(a.host)=lower(folder_projects.host))=1
				AND NOT EXISTS(SELECT 1 FROM folder_projects q JOIN sync_agents a ON a.user_id=q.user_id AND a.id=q.host
					WHERE q.user_id=folder_projects.user_id AND q.dir=folder_projects.dir AND lower(a.host)=lower(folder_projects.host))`); err != nil {
				return err
			}
			if _, err := tx.Exec(`DROP INDEX folder_projects_machine`); err != nil {
				return err
			}
		}
		if err := migrateVMSources(tx); err != nil {
			return err
		}
		// The machine is its enrollment id (sync_agents.id), compared exactly.
		_, err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS folder_projects_agent_dir ON folder_projects(user_id,host,dir)`)
		return err
	})
}

// migrateVMSources adds what a VM was made from to its record, read once from the VM's projects for a VM made before it.
func migrateVMSources(tx *sql.Tx) error {
	var has int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('sync_agents') WHERE name='source_project_id'`).Scan(&has); err != nil || has > 0 {
		return err
	}
	for _, stmt := range []string{
		`ALTER TABLE sync_agents ADD COLUMN source_project_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sync_agents ADD COLUMN source_repo TEXT NOT NULL DEFAULT ''`,
		`UPDATE sync_agents SET
			source_project_id=COALESCE((SELECT p.copied_from FROM folder_projects p WHERE p.user_id=sync_agents.user_id AND p.host=sync_agents.id AND p.copied_from<>'' ORDER BY p.position LIMIT 1),''),
			source_repo=COALESCE((SELECT CASE WHEN p.origin<>'' THEN p.origin ELSE p.remote END FROM folder_projects p
				WHERE p.user_id=sync_agents.user_id AND p.host=sync_agents.id AND (p.copied_from<>'' OR p.origin<>'' OR p.remote<>'') ORDER BY p.copied_from='',p.position LIMIT 1),'')
			WHERE parent_id<>''`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func folderInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFolderProjectInvalid, fmt.Sprintf(format, args...))
}

// normalizeFolderProject validates every field except the name, which needs
// the account's other names (see resolveFolderName). It returns the project as
// it will be stored. ID, Position, times and Version are the caller's to set.
func normalizeFolderProject(p FolderProject) (FolderProject, error) {
	return normalizeFolder(p, true)
}

// normalizeFolder is normalizeFolderProject; checkPrompt false leaves the
// starter prompt unchecked (an update that keeps the saved one).
func normalizeFolder(p FolderProject, checkPrompt bool) (FolderProject, error) {
	return normalizeFolderWith(p, checkPrompt, true)
}

// normalizeFolderWith validates a folder project. checkDefaults is false for an
// update that leaves the three launch defaults untouched, so a row written
// before the model-needs-a-tool rule stays editable for other fields.
func normalizeFolderWith(p FolderProject, checkPrompt, checkDefaults bool) (FolderProject, error) {
	if p.NoYolo {
		p.DefaultYolo = false
	}
	validHost := p.Host != "" && len(p.Host) <= maxFolderProjectHostBytes
	plainHost := strings.TrimSpace(p.Host) == p.Host && plainText(p.Host)
	if !validHost || !plainHost {
		return p, folderInvalid("machine id is required, at most %d bytes, plain text", maxFolderProjectHostBytes)
	}
	dir, err := CleanProjectDir(p.Dir)
	if err != nil {
		return p, fmt.Errorf("%w: %v", ErrFolderProjectInvalid, err)
	}
	p.Dir = dir
	p.Name = strings.TrimSpace(p.Name)
	if p.Name != "" && !validFolderProjectName(p.Name) {
		return p, ErrFolderProjectName
	}
	if p.DeliveryPolicy, err = NormalizeDeliveryPolicy(p.DeliveryPolicy); err != nil {
		return p, err
	}
	if p.IssueLabel = strings.TrimSpace(p.IssueLabel); p.IssueLabel != "" && !terminalproto.ValidIssueLabel(p.IssueLabel) {
		return p, folderInvalid("an issue label is up to 50 characters of plain text without a comma")
	}
	if !ValidIsolation(p.Isolation) || p.Isolation != "" && !p.IsRepo {
		return p, folderInvalid("isolation must be empty, or worktree or vm in a git repository")
	}
	if p.BaseBranch != "" && !terminalproto.ValidRefName(p.BaseBranch) {
		return p, folderInvalid("base branch must be a valid git branch name of at most 255 bytes")
	}
	switch p.WorktreeDefault {
	case "":
		p.WorktreeDefault = "inherit"
	case "inherit", "yes", "no":
	default:
		return p, folderInvalid("worktree default must be inherit, yes or no")
	}
	switch p.PullLatest {
	case "":
		p.PullLatest = "inherit"
	case "inherit", "yes", "no":
	default:
		return p, folderInvalid("pull latest must be inherit, yes or no")
	}
	if p.Colour != "" && !validFolderProjectColour(p.Colour) {
		return p, folderInvalid("project colour must be blank, red, amber, green, blue or violet")
	}
	if p.Origin != "" && !validFolderProjectOrigin(p.Origin) {
		return p, folderInvalid("origin must be a GitHub repository written as owner/name")
	}
	if p.Cloned && p.Origin == "" {
		return p, folderInvalid("only a project from GitHub can be a clone reet made")
	}
	if p.DefaultTool != "" && !terminalproto.ValidToolV2(p.DefaultTool) {
		return p, folderInvalid("default agent must be one of claude, codex, opencode or cline")
	}
	if p.DefaultModel != "" && !terminalproto.ValidModel(p.DefaultModel) {
		return p, folderInvalid("default model has characters or a length the connector would refuse")
	}
	missingTool := checkDefaults && p.DefaultModel != "" && p.DefaultTool == ""
	if missingTool {
		return p, folderInvalid("default model needs a default agent")
	}
	if !terminalproto.ValidEffort(p.DefaultEffort) {
		return p, folderInvalid("default effort must be blank or a thinking level reet knows")
	}
	checkEffort := checkDefaults && p.DefaultEffort != ""
	if checkEffort && p.DefaultTool == "" {
		return p, folderInvalid("default effort needs a default agent")
	}
	if checkEffort && !terminalproto.ToolTakesEffortLevel(p.DefaultTool, p.DefaultEffort) && !terminalproto.ChatTakesEffort(p.DefaultTool) {
		return p, folderInvalid("default effort must be a thinking level the default agent offers")
	}
	hasPrompt := p.StarterPrompt != ""
	validPrompt := len(p.StarterPrompt) <= maxFolderProjectPromptBytes &&
		!strings.HasPrefix(p.StarterPrompt, "-") && terminalproto.ValidPrompt(p.StarterPrompt)
	validatePrompt := checkPrompt && hasPrompt
	if validatePrompt && !validPrompt {
		return p, folderInvalid("starter prompt must be valid text of at most %d bytes with no control characters except newline, and must not start with -", maxFolderProjectPromptBytes)
	}
	return p, nil
}

func validFolderProjectName(n string) bool {
	return utf8.RuneCountInString(n) >= 1 && utf8.RuneCountInString(n) <= MaxProjectNameRunes && plainText(n)
}

// validFolderProjectOrigin accepts exactly "owner/name", each part a valid
// GitHub owner and repository name.
func validFolderProjectOrigin(o string) bool {
	owner, repo, ok := strings.Cut(o, "/")
	return ok && terminalproto.ValidGitHubOwner(owner) && terminalproto.ValidGitHubRepo(repo)
}

// FolderProjectColours are the rail colours a project may carry, as ids. They
// are identity, not status: the UI's palette offers the same five.
var FolderProjectColours = []string{"red", "amber", "green", "blue", "violet"}

// validFolderProjectColour accepts "" (no colour) and the palette's ids.
func validFolderProjectColour(c string) bool {
	for _, allowed := range FolderProjectColours {
		if c == allowed {
			return true
		}
	}
	return false
}

// resolveFolderName settles the name inside the transaction. An explicit name
// that another project of the account has is ErrFolderProjectName. An empty
// name becomes the folder's name, with " (2)", " (3)"... on a clash. self is
// the project being updated (its own name is not a clash), or "".
func resolveFolderName(tx *sql.Tx, uid int64, self string, p FolderProject) (string, error) {
	taken := func(name string) (bool, error) {
		var n int
		err := tx.QueryRow(`SELECT COUNT(*) FROM folder_projects WHERE user_id=? AND name_key=? AND id<>?`, uid, nameKey(name), self).Scan(&n)
		return n > 0, err
	}
	if p.Name != "" {
		t, err := taken(p.Name)
		if err != nil {
			return "", err
		}
		if t {
			return "", ErrFolderProjectName
		}
		return p.Name, nil
	}
	base := path.Base(p.Dir)
	if r := []rune(base); len(r) > MaxProjectNameRunes {
		base = string(r[:MaxProjectNameRunes])
	}
	badBase := base == "/" || base == "." || !validFolderProjectName(base)
	if badBase {
		base = "project"
	}
	for i := 1; i < MaxFolderProjects+2; i++ {
		name := base
		if i > 1 {
			suffix := fmt.Sprintf(" (%d)", i)
			r := []rune(base)
			if len(r)+len([]rune(suffix)) > MaxProjectNameRunes {
				r = r[:MaxProjectNameRunes-len([]rune(suffix))]
			}
			name = string(r) + suffix
		}
		t, err := taken(name)
		if err != nil {
			return "", err
		}
		if !t {
			return name, nil
		}
	}
	return "", ErrFolderProjectName
}

// folderConflict maps a unique-index refusal to the matching error.
func folderConflict(err error) error {
	if err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}
	if strings.Contains(err.Error(), "name_key") {
		return ErrFolderProjectName
	}
	return ErrFolderProjectExists
}

const folderColumns = `id,host,dir,name,is_repo,base_branch,worktree_default,pull_latest,default_tool,default_model,default_effort,default_yolo,starter_prompt,colour,origin,cloned,copied_from,temporary,kept_because,remote,remote_checked_at,position,COALESCE(legacy_project_id,''),note,delivery_policy,issue_label,isolation,no_yolo,created_at,updated_at,version`

// folderDest is where a row of folderColumns is read into, in their order.
// Every read of folder_projects goes through it, so a new column is added in
// one place.
func folderDest(p *FolderProject) []any {
	return []any{&p.ID, &p.Host, &p.Dir, &p.Name, &p.IsRepo, &p.BaseBranch, &p.WorktreeDefault, &p.PullLatest, &p.DefaultTool, &p.DefaultModel, &p.DefaultEffort, &p.DefaultYolo,
		&p.StarterPrompt, &p.Colour, &p.Origin, &p.Cloned, &p.CopiedFrom, &p.Temporary, &p.KeptBecause, &p.Remote, &p.RemoteCheckedAt, &p.Position, &p.LegacyProjectID, &p.Note, &p.DeliveryPolicy, &p.IssueLabel, &p.Isolation, &p.NoYolo, &p.CreatedAt, &p.UpdatedAt, &p.Version}
}

type rowScanner interface{ Scan(dest ...any) error }

func scanFolderProject(r rowScanner) (FolderProject, error) {
	var p FolderProject
	err := r.Scan(folderDest(&p)...)
	p.Note = noteText(p.Note)
	return p, err
}

// CreateFolderProjectFor stores a new project at the end of uid's list. The
// ID, Position, times and Version are assigned here; given ones are ignored.
func (s *Store) CreateFolderProjectFor(uid int64, p FolderProject) (FolderProject, error) {
	p, err := normalizeFolderProject(p)
	if err != nil {
		return FolderProject{}, err
	}
	var saved FolderProject
	err = s.withTx(func(tx *sql.Tx) error {
		if err := s.userExists(tx, uid); err != nil {
			return ErrFolderProjectNotFound
		}
		var note []string
		if p.Note != "" {
			note = []string{p.Note}
		}
		saved, err = insertFolderProject(tx, uid, p, encodeNote(note))
		return err
	})
	if err != nil {
		return FolderProject{}, err
	}
	return saved, nil
}

// FolderProjectRoomFor answers, before anything is made, what a create
// would refuse without its folder: ErrFolderProjectLimit when uid has no room
// for another project, ErrFolderProjectName when name (trimmed; "" for the
// folder's own) is another project's. The create checks both again.
func (s *Store) FolderProjectRoomFor(uid int64, name string) error {
	var n, taken int
	err := s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(name_key=?),0) FROM folder_projects WHERE user_id=?`, nameKey(strings.TrimSpace(name)), uid).Scan(&n, &taken)
	if err != nil {
		return err
	}
	if n >= MaxFolderProjects {
		return ErrFolderProjectLimit
	}
	if strings.TrimSpace(name) != "" && taken > 0 {
		return ErrFolderProjectName
	}
	return nil
}

// insertFolderProject stores p, already normalized, at the end of uid's list
// inside tx, with note as stored (see encodeNote): the limit, position and
// name are settled there.
func insertFolderProject(tx *sql.Tx, uid int64, p FolderProject, note string) (FolderProject, error) {
	var err error
	if p.ID, err = projectRandomID(); err != nil {
		return FolderProject{}, err
	}
	t := now()
	p.CreatedAt, p.UpdatedAt, p.Version = t, t, 1
	var n, next int
	if err := tx.QueryRow(`SELECT COUNT(*),COALESCE(MAX(position)+1,0) FROM folder_projects WHERE user_id=?`, uid).Scan(&n, &next); err != nil {
		return FolderProject{}, err
	}
	if n >= MaxFolderProjects {
		return FolderProject{}, ErrFolderProjectLimit
	}
	p.Position = next
	if p.Name, err = resolveFolderName(tx, uid, "", p); err != nil {
		return FolderProject{}, err
	}
	if err = issueIntakeFree(tx, uid, p.ID, p.IssueLabel); err != nil {
		return FolderProject{}, err
	}
	var legacy any
	if p.LegacyProjectID != "" {
		legacy = p.LegacyProjectID
	}
	// Only a clone or a copy reet made, or an empty VM's home folder, can be temporary; why one was kept is the
	// clean-up's to say.
	emptyVM := p.Dir == terminalproto.VMGuestHome && p.Origin == "" && !p.IsRepo
	p.Temporary, p.KeptBecause = p.Temporary && (p.Cloned || p.CopiedFrom != "" || emptyVM), ""
	_, err = tx.Exec(`INSERT INTO folder_projects(id,user_id,host,dir,name,name_key,is_repo,base_branch,worktree_default,pull_latest,default_tool,default_model,default_effort,default_yolo,starter_prompt,colour,origin,cloned,copied_from,temporary,position,legacy_project_id,note,delivery_policy,issue_label,isolation,no_yolo,created_at,updated_at,version)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
		p.ID, uid, p.Host, p.Dir, p.Name, nameKey(p.Name), p.IsRepo, p.BaseBranch, p.WorktreeDefault, p.PullLatest, p.DefaultTool, p.DefaultModel, p.DefaultEffort, p.DefaultYolo, p.StarterPrompt, p.Colour, p.Origin, p.Cloned, p.CopiedFrom, p.Temporary, p.Position, legacy, note, p.DeliveryPolicy.column(), p.IssueLabel, p.Isolation, p.NoYolo, t, t)
	if err != nil {
		return FolderProject{}, folderConflict(err)
	}
	p.Note = noteText(note)
	return p, nil
}

// UpdateFolderProjectFor replaces the editable fields of project p.ID of uid.
// Position, LegacyProjectID and CreatedAt are kept. Origin and Cloned are
// kept while Host and Dir stay the same, and cleared in the same write when
// either changes. A non-zero expect is the
// version the caller read: a different stored one is ErrFolderProjectChanged.
// Zero means the last write wins. Either way the version goes up by one.
// The starter prompt is checked only when it changes, so a saved one that
// today's rules refuse does not block editing the other fields. The note can
// only be cleared: an empty Note clears it, any other value keeps it.
func (s *Store) UpdateFolderProjectFor(uid int64, p FolderProject, expect int64) (FolderProject, error) {
	saved, _, err := s.PatchFolderProjectFor(uid, p, expect, true, true, true)
	return saved, err
}

// PatchFolderProjectFor is UpdateFolderProjectFor for an edit that may leave
// the delivery policy, the isolation or NoYolo out (setsPolicy, setsIsolation,
// setsNoYolo false): the stored one is then kept as it is in the same transaction, not as the caller last read it, so an
// unrelated edit never puts back a policy someone changed meanwhile. It also
// returns the project as it was just before the edit.
func (s *Store) PatchFolderProjectFor(uid int64, p FolderProject, expect int64, setsPolicy, setsIsolation, setsNoYolo bool) (FolderProject, FolderProject, error) {
	id := p.ID
	var before FolderProject
	err := s.withTx(func(tx *sql.Tx) error {
		var cur FolderProject
		cur, err := scanFolderProject(tx.QueryRow(`SELECT `+folderColumns+` FROM folder_projects WHERE id=? AND user_id=?`, id, uid))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrFolderProjectNotFound
		}
		if err != nil {
			return err
		}
		if expect != 0 && expect != cur.Version {
			return ErrFolderProjectChanged
		}
		before = cur
		if !setsPolicy {
			p.DeliveryPolicy = cur.DeliveryPolicy
		}
		if !setsIsolation {
			p.Isolation = cur.Isolation
		}
		if !setsNoYolo {
			p.NoYolo = cur.NoYolo
		}
		// Where a project came from is a fact of its create, not an edit: an
		// edit keeps it, unless it moves the project to another machine or
		// folder, which is not where it came from (or what reet cloned).
		p.Origin, p.Cloned, p.CopiedFrom, p.Temporary, p.KeptBecause = cur.Origin, cur.Cloned, cur.CopiedFrom, cur.Temporary, cur.KeptBecause
		p.Remote, p.RemoteCheckedAt = cur.Remote, cur.RemoteCheckedAt
		defaultsChanged := p.DefaultTool != cur.DefaultTool || p.DefaultModel != cur.DefaultModel || p.DefaultEffort != cur.DefaultEffort
		if p, err = normalizeFolderWith(p, p.StarterPrompt != cur.StarterPrompt, defaultsChanged); err != nil {
			return err
		}
		if p.Host != cur.Host || p.Dir != cur.Dir {
			p.Origin, p.Cloned, p.CopiedFrom, p.Temporary, p.KeptBecause = "", false, "", false, ""
			p.Remote, p.RemoteCheckedAt = "", 0
		}
		if p.Note != "" {
			p.Note = cur.Note
		}
		if p.Name, err = resolveFolderName(tx, uid, id, p); err != nil {
			return err
		}
		if err = issueIntakeFree(tx, uid, id, p.IssueLabel); err != nil {
			return err
		}
		t := now()
		if t < cur.CreatedAt {
			t = cur.CreatedAt
		}
		p.ID, p.Position, p.LegacyProjectID, p.CreatedAt, p.UpdatedAt, p.Version = id, cur.Position, cur.LegacyProjectID, cur.CreatedAt, t, cur.Version+1
		res, err := tx.Exec(`UPDATE folder_projects SET host=?,dir=?,name=?,name_key=?,is_repo=?,base_branch=?,worktree_default=?,pull_latest=?,default_tool=?,default_model=?,default_effort=?,default_yolo=?,starter_prompt=?,colour=?,origin=?,cloned=?,copied_from=?,temporary=?,kept_because=?,remote=?,remote_checked_at=?,remote_tried_at=CASE WHEN ?=0 THEN 0 ELSE remote_tried_at END,note=CASE WHEN ?='' THEN '' ELSE note END,delivery_policy=?,issue_label=?,isolation=?,no_yolo=?,updated_at=?,version=? WHERE id=? AND user_id=? AND version=?`,
			p.Host, p.Dir, p.Name, nameKey(p.Name), p.IsRepo, p.BaseBranch, p.WorktreeDefault, p.PullLatest, p.DefaultTool, p.DefaultModel, p.DefaultEffort, p.DefaultYolo, p.StarterPrompt, p.Colour, p.Origin, p.Cloned, p.CopiedFrom, p.Temporary, p.KeptBecause, p.Remote, p.RemoteCheckedAt, p.RemoteCheckedAt, p.Note, p.DeliveryPolicy.column(), p.IssueLabel, p.Isolation, p.NoYolo, t, p.Version, id, uid, cur.Version)
		if err != nil {
			return folderConflict(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrFolderProjectChanged
		}
		if p.Host != cur.Host {
			return removingProjectVariables(tx, uid, id, cur.Host, "")
		}
		return nil
	})
	if err != nil {
		return FolderProject{}, FolderProject{}, err
	}
	return p, before, nil
}

// DeleteFolderProjectFor removes the project. A non-zero expect must match the
// stored version (ErrFolderProjectChanged otherwise); zero has no precondition.
func (s *Store) DeleteFolderProjectFor(uid int64, id string, expect int64) error {
	return s.withTx(func(tx *sql.Tx) error {
		var version int64
		if err := tx.QueryRow(`SELECT version FROM folder_projects WHERE id=? AND user_id=?`, id, uid).Scan(&version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrFolderProjectNotFound
			}
			return err
		}
		if expect != 0 && expect != version {
			return ErrFolderProjectChanged
		}
		res, err := tx.Exec(`DELETE FROM folder_projects WHERE id=? AND user_id=? AND version=?`, id, uid, version)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrFolderProjectChanged
		}
		return removingProjectVariables(tx, uid, id, "", "")
	})
}

// FolderProjectFor returns one of uid's projects.
func (s *Store) FolderProjectFor(uid int64, id string) (FolderProject, error) {
	p, err := scanFolderProject(s.db.QueryRow(`SELECT `+folderColumns+` FROM folder_projects WHERE id=? AND user_id=?`, id, uid))
	if errors.Is(err, sql.ErrNoRows) {
		return FolderProject{}, ErrFolderProjectNotFound
	}
	return p, err
}

// RepoProjectForDir returns the git-repository project uid saved for dir on
// the machine agent, if there is one. A folder that is not a saved repository
// is not found.
func (s *Store) RepoProjectForDir(uid int64, agent, dir string) (FolderProject, bool, error) {
	p, err := scanFolderProject(s.db.QueryRow(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? AND host=? AND dir=? AND is_repo=1`, uid, agent, path.Clean(dir)))
	if errors.Is(err, sql.ErrNoRows) {
		return FolderProject{}, false, nil
	}
	return p, err == nil, err
}

// IsolationWorktree keeps a project's agents out of its own folder: each works in a worktree or a microVM.
const IsolationWorktree = "worktree"

// IsolationVM keeps a project's agents off the machine itself: each works in a microVM.
const IsolationVM = "vm"

func ValidIsolation(v string) bool { return v == "" || v == IsolationWorktree || v == IsolationVM }

// IsolatedProjectsFor returns uid's projects on a machine whose agents must be isolated.
func (s *Store) IsolatedProjectsFor(uid int64, host string) ([]FolderProject, error) {
	rows, err := s.db.Query(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? AND host=? AND isolation!='' ORDER BY isolation='vm' DESC,id`, uid, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FolderProject
	for rows.Next() {
		p, err := scanFolderProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListFolderProjectsFor returns uid's projects in rail order (never nil).
func (s *Store) ListFolderProjectsFor(uid int64) ([]FolderProject, error) {
	rows, err := s.db.Query(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? ORDER BY position,created_at,id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FolderProject{}
	for rows.Next() {
		p, err := scanFolderProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReorderFolderProjectsFor puts uid's projects in the order of ids, which must
// name every project of the account once. versions[i] is the version the
// caller read for ids[i]; if any differs (or a project was added or deleted
// meanwhile) nothing moves and the result is ErrFolderProjectChanged. A
// project whose place changes gets a new version.
func (s *Store) ReorderFolderProjectsFor(uid int64, ids []string, versions []int64) error {
	if len(ids) != len(versions) {
		return folderInvalid("every project needs the version that was read")
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			return folderInvalid("a project appears twice")
		}
		seen[id] = true
		if versions[i] < 1 {
			return folderInvalid("every project needs the version that was read")
		}
	}
	return s.withTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id,position,version FROM folder_projects WHERE user_id=?`, uid)
		if err != nil {
			return err
		}
		type cur struct {
			pos int
			ver int64
		}
		have := map[string]cur{}
		for rows.Next() {
			var id string
			var c cur
			if err := rows.Scan(&id, &c.pos, &c.ver); err != nil {
				rows.Close()
				return err
			}
			have[id] = c
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if _, ok := have[id]; !ok {
				// An account with projects reads a missing one as a view
				// gone stale (another tab removed it); one with none has
				// nothing to reorder. Another account's id is just unknown.
				if len(have) > 0 {
					return ErrFolderProjectChanged
				}
				return ErrFolderProjectNotFound
			}
		}
		if len(have) != len(ids) {
			return ErrFolderProjectChanged
		}
		for i, id := range ids {
			if have[id].ver != versions[i] {
				return ErrFolderProjectChanged
			}
		}
		// Positions are unique only by convention, so moving one at a time is
		// safe; the whole change still commits or rolls back as one.
		t := now()
		for i, id := range ids {
			if have[id].pos == i {
				continue
			}
			res, err := tx.Exec(`UPDATE folder_projects SET position=?,updated_at=MAX(updated_at,?),version=version+1 WHERE id=? AND user_id=? AND version=?`,
				i, t, id, uid, versions[i])
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrFolderProjectChanged
			}
		}
		return nil
	})
}

// TemporaryFolderProject is one account's temporary project, for the clean-up.
type TemporaryFolderProject struct {
	UserID  int64
	Project FolderProject
}

// TemporaryFolderProjects lists every account's temporary projects, oldest
// first. Two made in the same millisecond are listed in the order they were
// made: the ID is random, so it would order them either way.
func (s *Store) TemporaryFolderProjects() ([]TemporaryFolderProject, error) {
	rows, err := s.db.Query(`SELECT user_id,` + folderColumns + ` FROM folder_projects WHERE temporary=1 ORDER BY created_at,rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TemporaryFolderProject
	for rows.Next() {
		var uid int64
		var p FolderProject
		err := rows.Scan(append([]any{&uid}, folderDest(&p)...)...)
		if err != nil {
			return nil, err
		}
		p.Note = noteText(p.Note)
		out = append(out, TemporaryFolderProject{UserID: uid, Project: p})
	}
	return out, rows.Err()
}

// SetFolderProjectKeptFor records why the clean-up left a temporary project
// in place ("" once it no longer has to say). It is the controller's note,
// not an edit: the version is unchanged, so an edit the person has open is
// not refused for it. A project that is not temporary is left alone.
func (s *Store) SetFolderProjectKeptFor(uid int64, id, because string) error {
	_, err := s.db.Exec(`UPDATE folder_projects SET kept_because=? WHERE user_id=? AND id=? AND temporary=1`, because, uid, id)
	return err
}

// KeepFolderProjectFor makes a temporary project an ordinary one: the person
// keeps it, so reet never removes it. It is an edit, so the version moves on.
func (s *Store) KeepFolderProjectFor(uid int64, id string) (FolderProject, error) {
	var saved FolderProject
	err := s.withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE folder_projects SET temporary=0,kept_because='',updated_at=?,version=version+1 WHERE user_id=? AND id=?`, now(), uid, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrFolderProjectNotFound
		}
		saved, err = scanFolderProject(tx.QueryRow(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? AND id=?`, uid, id))
		return err
	})
	return saved, err
}

// FolderRemoteTarget is one account's repository project to ask about its
// GitHub origin.
type FolderRemoteTarget struct {
	UserID  int64
	Project FolderProject
}

// FolderProjectsToAskRemote lists repository projects added by path whose
// origin was never learned, or last learned before since (Unix ms), and that
// were not tried at or after retrySince, least recently tried first, at most
// limit. A project whose machine could not be asked is noted as tried
// (NoteFolderRemoteTried), so it goes to the back and cannot hold the batch.
func (s *Store) FolderProjectsToAskRemote(since, retrySince int64, limit int) ([]FolderRemoteTarget, error) {
	rows, err := s.db.Query(`SELECT user_id,`+folderColumns+` FROM folder_projects WHERE is_repo=1 AND origin='' AND remote_checked_at<? AND remote_tried_at<? ORDER BY remote_tried_at,remote_checked_at,created_at,id LIMIT ?`, since, retrySince, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FolderRemoteTarget
	for rows.Next() {
		var uid int64
		var p FolderProject
		if err := rows.Scan(append([]any{&uid}, folderDest(&p)...)...); err != nil {
			return nil, err
		}
		p.Note = noteText(p.Note)
		out = append(out, FolderRemoteTarget{UserID: uid, Project: p})
	}
	return out, rows.Err()
}

// SetFolderProjectRemoteFor records what the project's machine said its
// origin is ("" for none on github.com), at checkedAt, if the project is
// still in dir on that machine (host). It is the controller's note, not an
// edit: no version moves.
func (s *Store) SetFolderProjectRemoteFor(uid int64, id, host, dir, remote string, checkedAt int64) error {
	if remote != "" && !validFolderProjectOrigin(remote) {
		return folderInvalid("remote must be a GitHub repository written as owner/name")
	}
	_, err := s.db.Exec(`UPDATE folder_projects SET remote=?,remote_checked_at=?,remote_tried_at=? WHERE user_id=? AND id=? AND host=? AND dir=? AND origin=''`, remote, checkedAt, checkedAt, uid, id, host, dir)
	return err
}

// NoteFolderRemoteTried records that the project's machine could not be
// asked about its origin at triedAt, so it is tried again only after the
// projects not tried since.
func (s *Store) NoteFolderRemoteTried(uid int64, id string, triedAt int64) error {
	_, err := s.db.Exec(`UPDATE folder_projects SET remote_tried_at=? WHERE user_id=? AND id=?`, triedAt, uid, id)
	return err
}
