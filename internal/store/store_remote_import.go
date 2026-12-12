package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
)

var ErrRemoteImport = errors.New("import changed, expired, unavailable or not approved")
var ErrRemoteImportCapacity = errors.New("import request history full")

type RemoteImport struct {
	SyncError     string `json:"syncError,omitempty"`
	FollowShelf   bool   `json:"followShelf,omitempty"`
	SyncSkillID   string `json:"syncSkillId,omitempty"`
	DestinationID string `json:"destinationId,omitempty"`
	SyncRunID     string `json:"syncRunId,omitempty"`
	SyncEnded     bool   `json:"syncEnded,omitempty"`
	// Chosen marks a copy a person asked for by name from one machine (taking
	// its version of a library item). It needs no second approval when every
	// file is allowed.
	Chosen        bool                 `json:"chosen,omitempty"`
	ID            string               `json:"id"`
	RequestKey    string               `json:"requestKey"`
	AgentID       string               `json:"agentId"`
	EnvironmentID string               `json:"environmentId"`
	Host          string               `json:"host"`
	Agent         string               `json:"agent"`
	Project       string               `json:"project"`
	Name          string               `json:"name"`
	Instance      string               `json:"instanceId"`
	State         string               `json:"state"`
	BundleID      string               `json:"bundleId"`
	ExpectedBase  string               `json:"expectedBase"`
	CreatedAt     int64                `json:"createdAt"`
	UpdatedAt     int64                `json:"updatedAt"`
	ExpiresAt     int64                `json:"expiresAt"`
	Preview       *skillimport.Preview `json:"preview,omitempty"`
	PreviewHash   string               `json:"previewHash,omitempty"`
	Excluded      []string             `json:"excluded"`
	Digest        string               `json:"digest,omitempty"`
	Receipt       *PrivateSkillResult  `json:"receipt,omitempty"`
	Error         string               `json:"error,omitempty"`

	// UseVersionItem and BackupPath make the capture Use this version: the
	// machine reads BackupPath, its backup of a copy edited there, which must
	// lie in the backups beside one of its managed skills folders, and the
	// files become a new revision of the library skill UseVersionItem, whose
	// bundle and head BundleID and ExpectedBase name. Only the controller
	// sets them.
	UseVersionItem string `json:"useVersionItem,omitempty"`
	BackupPath     string `json:"backupPath,omitempty"`
}
type ImportCapability struct {
	AgentID    string `json:"agentId"`
	Ready      bool   `json:"ready"`
	ObservedAt int64  `json:"observedAt"`
}
type RemoteImportCreate struct {
	FollowShelf   bool   `json:"followShelf,omitempty"`
	SyncSkillID   string `json:"syncSkillId,omitempty"`
	DestinationID string `json:"destinationId,omitempty"`
	RequestKey    string `json:"requestKey"`
	AgentID       string `json:"agentId"`
	EnvironmentID string `json:"environmentId"`
	Name          string `json:"name"`
	BundleID      string `json:"bundleId"`
	ExpectedBase  string `json:"expectedBase"`
	// Chosen is set only by the controller, never decoded from a request.
	Chosen bool `json:"-"`
	// UseVersionItem and BackupPath are set only by the controller, never
	// decoded from a request (see RemoteImport).
	UseVersionItem string `json:"-"`
	BackupPath     string `json:"-"`
}

func (s *Store) migrateRemoteImports() error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS machine_import_capabilities(agent_id TEXT PRIMARY KEY,user_id INTEGER NOT NULL,instance TEXT NOT NULL,observed_at INTEGER NOT NULL,FOREIGN KEY(agent_id,user_id) REFERENCES sync_agents(id,user_id) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS machine_import_requests(id TEXT PRIMARY KEY,user_id INTEGER NOT NULL,agent_id TEXT NOT NULL,request_key TEXT NOT NULL,state TEXT NOT NULL,data TEXT NOT NULL,created_at INTEGER NOT NULL,UNIQUE(user_id,request_key),FOREIGN KEY(agent_id,user_id) REFERENCES sync_agents(id,user_id) ON DELETE CASCADE)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}
func activeImport(state string) bool {
	switch state {
	case "queued", "previewing", "reviewing", "approved", "uploading":
		return true
	}
	return false
}
func readImport(q interface{ QueryRow(string, ...any) *sql.Row }, uid int64, id string) (r RemoteImport, err error) {
	var raw string
	err = q.QueryRow(`SELECT data FROM machine_import_requests WHERE id=? AND user_id=? AND `+privateSkillAccount, id, uid, uid).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrPrivateSkillMissing
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &r)
	}
	return
}
func writeImport(tx *sql.Tx, uid int64, r RemoteImport) error {
	r.UpdatedAt = now()
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE machine_import_requests SET state=?,data=? WHERE id=? AND user_id=?`, r.State, string(raw), r.ID, uid)
	return err
}
func (s *Store) RemoteImportsFor(uid int64) ([]RemoteImport, []ImportCapability, error) {
	rows, err := s.db.Query(`SELECT data FROM machine_import_requests WHERE user_id=? AND `+privateSkillAccount+` ORDER BY created_at DESC`, uid, uid)
	if err != nil {
		return nil, nil, err
	}
	requests := []RemoteImport{}
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			break
		}
		var r RemoteImport
		if err = json.Unmarshal([]byte(raw), &r); err != nil {
			break
		}
		if activeImport(r.State) && r.ExpiresAt < now() {
			r.State = "expired"
		}
		r.Preview = nil
		if r.Receipt != nil {
			receipt := *r.Receipt
			receipt.Revision.Manifest = nil
			receipt.Revision.Files = nil
			r.Receipt = &receipt
		}
		requests = append(requests, r)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err = s.db.Query(`SELECT c.agent_id,c.observed_at,a.paused FROM machine_import_capabilities c JOIN sync_agents a ON a.id=c.agent_id AND a.user_id=c.user_id WHERE c.user_id=? AND `+privateSkillAccount, uid, uid)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	caps := []ImportCapability{}
	for rows.Next() {
		var c ImportCapability
		var paused bool
		if err = rows.Scan(&c.AgentID, &c.ObservedAt, &paused); err != nil {
			return nil, nil, err
		}
		c.Ready = !paused && c.ObservedAt > now()-90000
		caps = append(caps, c)
	}
	return requests, caps, rows.Err()
}
func (s *Store) CreateRemoteImportFor(uid int64, in RemoteImportCreate) (out RemoteImport, err error) {
	validName := in.Name != "" && contentobs.ValidText(in.Name, 255) && !strings.ContainsAny(in.Name, "/\\")
	plainName := in.Name != "." && in.Name != ".."
	validRequest := privateSkillRequestID.MatchString(in.RequestKey) && validName && plainName
	if !validRequest {
		return out, ErrPrivateSkillInvalid
	}
	pairedIDs := (in.BundleID == "") == (in.ExpectedBase == "")
	validIDs := in.BundleID == "" || (privateSkillID.MatchString(in.BundleID) && privateSkillID.MatchString(in.ExpectedBase))
	if !pairedIDs || !validIDs {
		return out, ErrPrivateSkillInvalid
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		// An import of a skill the library already lists without content fills
		// that entry. Without this the copy became a second entry of the same
		// name while the first went on waiting.
		policy, err := machineSkillPolicy(tx, uid, in.AgentID)
		if err != nil {
			return err
		}
		if policy == SkillPolicyLegacy && in.SyncSkillID == "" && in.BundleID == "" && in.DestinationID == "" && in.UseVersionItem == "" {
			in.SyncSkillID = pendingLibrarySkill(tx, uid, in.EnvironmentID, in.Name)
		}
		var existing string
		err = tx.QueryRow(`SELECT id FROM machine_import_requests WHERE user_id=? AND request_key=?`, uid, in.RequestKey).Scan(&existing)
		if err == nil {
			out, err = readImport(tx, uid, existing)
			if err != nil {
				return err
			}
			sameSource := out.FollowShelf == in.FollowShelf && out.SyncSkillID == in.SyncSkillID && out.DestinationID == in.DestinationID
			sameTarget := out.AgentID == in.AgentID && out.EnvironmentID == in.EnvironmentID && out.Name == in.Name
			sameBase := out.BundleID == in.BundleID && out.ExpectedBase == in.ExpectedBase
			sameVersion := out.UseVersionItem == in.UseVersionItem && out.BackupPath == in.BackupPath
			sameRequest := sameSource && sameTarget && sameBase && sameVersion
			if !sameRequest {
				return ErrRemoteImport
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := s.validateSyncImport(tx, uid, in); err != nil {
			return err
		}
		if err = contentAgent(tx, uid, in.AgentID); err != nil {
			return err
		}
		var instance string
		var observed int64
		if err = tx.QueryRow(`SELECT instance,observed_at FROM machine_import_capabilities WHERE agent_id=? AND user_id=?`, in.AgentID, uid).Scan(&instance, &observed); err != nil || observed < now()-90000 {
			return ErrRemoteImport
		}
		// Finished requests are history: those older than 30 days go, and the
		// caps count only the requests still waiting on a machine.
		if _, err = tx.Exec(`DELETE FROM machine_import_requests WHERE user_id=? AND state IN ('completed','failed','expired','cancelled') AND created_at<?`, uid, now()-30*24*60*60*1000); err != nil {
			return err
		}
		var total, busy int
		if err = tx.QueryRow(`SELECT count(*) FROM machine_import_requests WHERE user_id=? AND state IN ('queued','previewing','reviewing','approved','uploading')`, uid).Scan(&total); err != nil {
			return err
		}
		limit := 128
		if in.SyncSkillID != "" {
			limit = 1024
		}
		if total >= limit {
			return ErrRemoteImportCapacity
		}
		if err = tx.QueryRow(`SELECT count(*) FROM machine_import_requests WHERE agent_id=? AND state IN ('queued','previewing','reviewing','approved','uploading')`, in.AgentID).Scan(&busy); err != nil {
			return err
		}
		if busy > 0 && in.SyncSkillID == "" && !in.Chosen {
			return ErrRemoteImport
		}
		out = RemoteImport{UseVersionItem: in.UseVersionItem, BackupPath: in.BackupPath, Chosen: in.Chosen, FollowShelf: in.FollowShelf, SyncSkillID: in.SyncSkillID, DestinationID: in.DestinationID, ID: syncID(), RequestKey: in.RequestKey, AgentID: in.AgentID, EnvironmentID: in.EnvironmentID, Name: in.Name, Instance: instance, State: "queued", BundleID: in.BundleID, ExpectedBase: in.ExpectedBase, CreatedAt: now(), UpdatedAt: now(), ExpiresAt: now() + 10*60*1000, Excluded: []string{}}
		// A batch may wait behind other skills or an offline destination. No
		// file preview exists yet; start its short transfer lease on dispatch.
		if in.SyncSkillID != "" {
			out.ExpiresAt = now() + 24*60*60*1000
		}
		err = tx.QueryRow(`SELECT e.host,e.agent,e.project FROM environments e JOIN sync_agents a ON a.user_id=e.user_id AND a.host=e.host COLLATE NOCASE WHERE e.id=? AND e.user_id=? AND a.id=?`, in.EnvironmentID, uid, in.AgentID).Scan(&out.Host, &out.Agent, &out.Project)
		if err != nil || !contentobs.ValidScope(out.Agent, out.Project) {
			return ErrRemoteImport
		}
		if err := checkRemoteImportPolicy(tx, uid, policy, out); err != nil {
			return err
		}
		if in.BundleID != "" {
			b, e := privateSkillBundle(tx, uid, in.BundleID)
			if e != nil {
				return e
			}
			if b.Name != in.Name || b.Head != in.ExpectedBase {
				return ErrPrivateSkillConflict
			}
		}
		raw, _ := json.Marshal(out)
		_, err = tx.Exec(`INSERT INTO machine_import_requests(id,user_id,agent_id,request_key,state,data,created_at) VALUES(?,?,?,?,?,?,?)`, out.ID, uid, out.AgentID, out.RequestKey, out.State, string(raw), out.CreatedAt)
		return err
	})
	return
}

// releaseExpiredLibraryImport leaves the old process-bound preview expired,
// but frees the library's idempotency key so normal policy reconciliation can
// request a newly authorised capture. Never reuse its preview, exclusions,
// approval or upload receipt under another process generation.
func releaseExpiredLibraryImport(tx *sql.Tx, uid int64, r RemoteImport) error {
	currentLibraryRequest := r.SyncSkillID != "" && r.FollowShelf &&
		r.RequestKey == "library_"+secretHash(r.SyncSkillID)
	if r.State != "expired" || r.Error != "preview_expired" || !currentLibraryRequest || r.Receipt != nil {
		return nil
	}
	previousKey := r.RequestKey
	r.RequestKey = "retried_" + r.ID
	result, err := tx.Exec(`UPDATE machine_import_requests SET request_key=? WHERE id=? AND user_id=? AND request_key=? AND state='expired'`,
		r.RequestKey, r.ID, uid, previousKey)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	return writeImport(tx, uid, r)
}

func (s *Store) ClaimRemoteImportFor(uid int64, agent, instance string) (work *RemoteImport, err error) {
	if !contentobs.ValidID(instance) {
		return nil, ErrPrivateSkillInvalid
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if err := contentAgent(tx, uid, agent); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO machine_import_capabilities(agent_id,user_id,instance,observed_at) VALUES(?,?,?,?) ON CONFLICT(agent_id) DO UPDATE SET instance=excluded.instance,observed_at=excluded.observed_at`, agent, uid, instance, now())
		if err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT data FROM machine_import_requests WHERE agent_id=? AND user_id=? AND
			(state IN ('queued','previewing','reviewing','approved','uploading') OR
			 (state='expired' AND request_key LIKE 'library\_%' ESCAPE '\')) ORDER BY created_at`, agent, uid)
		if err != nil {
			return err
		}
		pending := []RemoteImport{}
		for rows.Next() {
			var raw string
			if err = rows.Scan(&raw); err != nil {
				break
			}
			var r RemoteImport
			if err = json.Unmarshal([]byte(raw), &r); err != nil {
				break
			}
			pending = append(pending, r)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return err
		}
		var running int
		if err = tx.QueryRow(`SELECT count(*) FROM sync_jobs WHERE agent_id=? AND user_id=? AND status='running'`, agent, uid).Scan(&running); err != nil {
			return err
		}
		policy, err := machineSkillPolicy(tx, uid, agent)
		if err != nil {
			return err
		}
		for _, r := range pending {
			if err := checkRemoteImportPolicy(tx, uid, policy, r); err != nil {
				if !errors.Is(err, ErrRemoteImport) {
					return err
				}
				if activeImport(r.State) {
					r.State = "cancelled"
					if err := writeImport(tx, uid, r); err != nil {
						return err
					}
				}
				continue
			}
			// Also recover captures stranded by an older controller before this
			// connection. Archived, cancelled, failed and manual imports retain
			// their existing semantics.
			if r.State == "expired" {
				if err = releaseExpiredLibraryImport(tx, uid, r); err != nil {
					return err
				}
				continue
			}
			active := r.State == "queued" && r.SyncSkillID != "" && r.ExpiresAt >= now()
			if active {
				r.Instance = instance
				if running == 0 {
					r.ExpiresAt = now() + 10*60*1000
				}
			}
			if r.Instance != instance || r.ExpiresAt < now() {
				r.State = "expired"
				r.Error = "preview_expired"
				if err = writeImport(tx, uid, r); err != nil {
					return err
				}
				if err = releaseExpiredLibraryImport(tx, uid, r); err != nil {
					return err
				}
				continue
			}
			if running > 0 || r.State == "reviewing" {
				continue
			}
			switch r.State {
			case "queued", "previewing":
				r.State = "previewing"
			case "approved", "uploading":
				r.State = "uploading"
			default:
				continue
			}
			if err = writeImport(tx, uid, r); err != nil {
				return err
			}
			work = &r
			return nil
		}
		return nil
	})
	return
}
func checkRemoteImportPolicy(tx *sql.Tx, uid int64, policy SkillPolicy, r RemoteImport) error {
	if policy == SkillPolicyLegacy {
		return nil
	}
	if r.SyncSkillID != "" || r.FollowShelf || r.DestinationID != "" || r.Chosen || r.UseVersionItem != "" {
		return ErrRemoteImport
	}
	ref := r.AgentID + ":" + r.Agent + ":" + r.Project + ":" + r.Name
	if r.BundleID == "" {
		// A new copy must not be bound to an existing library item by the
		// original machine-capture alias; updating it requires an exact head.
		if _, err := libraryAliasID(tx, uid, "machine_capture", ref); errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		return ErrRemoteImport
	}
	// A manual append may only update an archived machine copy, not a
	// published or shared library skill. Recheck inside the commit transaction
	// in case the destination changed while the owner reviewed the files.
	var allowed bool
	err := tx.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM library_items i JOIN library_aliases b ON b.user_id=i.user_id AND b.item_id=i.id AND b.kind='bundle'
		WHERE i.user_id=? AND b.reference=? AND i.bundle_id=b.reference AND i.item_type=? AND i.deleted_at=0 AND i.status=? AND i.origin='machine'
		AND NOT EXISTS(SELECT 1 FROM library_aliases a WHERE a.user_id=i.user_id AND a.item_id=i.id AND a.kind IN ('hosted','shelf'))
		AND NOT EXISTS(SELECT 1 FROM library_aliases a WHERE a.user_id=i.user_id AND a.kind='machine_capture' AND a.reference=? AND a.item_id<>i.id)
	)`, uid, r.BundleID, LibrarySkill, SkillArchived, ref).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRemoteImport
	}
	return nil
}

func checkRemoteImport(tx *sql.Tx, uid int64, r RemoteImport, agent, instance string) error {
	sameTarget := r.AgentID == agent && r.Instance == instance
	if !sameTarget || r.ExpiresAt < now() {
		return ErrRemoteImport
	}
	if err := contentAgent(tx, uid, agent); err != nil {
		return err
	}
	// A retry of a completed review returns its existing receipt, not a
	// new write. Its destination may have changed since completion.
	if r.State != "completed" {
		policy, err := machineSkillPolicy(tx, uid, agent)
		if err != nil {
			return err
		}
		if err := checkRemoteImportPolicy(tx, uid, policy, r); err != nil {
			return err
		}
	}
	var current string
	var seen int64
	err := tx.QueryRow(`SELECT instance,observed_at FROM machine_import_capabilities WHERE agent_id=? AND user_id=?`, agent, uid).Scan(&current, &seen)
	fresh := current == instance && seen >= now()-90000
	if err != nil || !fresh {
		return ErrRemoteImport
	}
	var count int
	if err := tx.QueryRow(`SELECT count(*) FROM environments e JOIN sync_agents a ON a.user_id=e.user_id AND a.host=e.host COLLATE NOCASE WHERE e.id=? AND e.user_id=? AND a.id=? AND e.agent=? AND e.project=?`, r.EnvironmentID, uid, agent, r.Agent, r.Project).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return ErrRemoteImport
	}
	return nil
}
func (s *Store) RecordRemotePreviewFor(uid int64, agent, id, instance string, p skillimport.Preview) error {
	hash, err := p.Hash()
	if err != nil {
		return ErrPrivateSkillInvalid
	}
	return s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		r, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		if err = checkRemoteImport(tx, uid, r, agent, instance); err != nil {
			return err
		}
		if r.PreviewHash != "" {
			if r.PreviewHash == hash {
				return nil
			}
			return ErrRemoteImport
		}
		if r.State != "previewing" {
			return ErrRemoteImport
		}
		r.Preview = &p
		r.PreviewHash = hash
		r.State = "reviewing"
		// A capture reet asked for itself (to install somewhere, or to give a
		// library entry its content) needs no review when every file is allowed.
		if (r.DestinationID != "" || r.SyncSkillID != "" || r.Chosen) && p.Allowed(nil) {
			m, e := p.Manifest(nil)
			if e != nil {
				return e
			}
			r.Digest = m.Digest
			r.State = "approved"
		}
		if ownLibraryCapture(r) && !p.Allowed(nil) {
			// Only reet's own capture: a person's import reaches their review as it is.
			// The person chose to copy this skill without the files reet will
			// not hold: the machine sends the rest.
			exclude, err := refusedFilesLeftOut(tx, uid, r, p)
			if err != nil {
				return err
			}
			if exclude != nil {
				m, e := p.Manifest(exclude)
				if e != nil {
					return e
				}
				r.Excluded, r.Digest, r.State = exclude, m.Digest, "approved"
				return writeImport(tx, uid, r)
			}
			if !p.SkillValid {
				r.State, r.Error = "failed", "capture_failed"
			}
			if err = tellLibraryCopyProblem(tx, uid, r, p); err != nil {
				return err
			}
		}
		return writeImport(tx, uid, r)
	})
}

// refusedFilesLeftOut is the sorted paths a capture for a library skill leaves
// out because the person chose to copy it without the files reet will not hold,
// or nil when it leaves none out or what remains could still not be copied.
func refusedFilesLeftOut(tx *sql.Tx, uid int64, r RemoteImport, p skillimport.Preview) ([]string, error) {
	item, err := libraryAliasID(tx, uid, "shelf", r.SyncSkillID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var skip int
	if err = tx.QueryRow(`SELECT copy_skip FROM library_items WHERE user_id=? AND id=?`, uid, item).Scan(&skip); err != nil {
		return nil, err
	}
	if skip != SkillCopySkipChosen {
		return nil, nil
	}
	var exclude []string
	for _, f := range p.Files {
		if f.Blocked != "" {
			exclude = append(exclude, f.Path)
		}
	}
	sort.Strings(exclude)
	if len(exclude) == 0 || !p.Allowed(exclude) {
		return nil, nil
	}
	return exclude, nil
}

// tellLibraryCopyProblem writes onto the library skill a capture was for why
// the capture cannot finish: a SKILL.md the machine cannot vouch for, or files
// reet will not copy (which a person may still leave out).
func tellLibraryCopyProblem(tx *sql.Tx, uid int64, r RemoteImport, p skillimport.Preview) error {
	item, err := libraryAliasID(tx, uid, "shelf", r.SyncSkillID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var host string
	if err = tx.QueryRow(`SELECT host FROM sync_agents WHERE user_id=? AND id=?`, uid, r.AgentID).Scan(&host); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	problem := "the SKILL.md on " + host + " needs a name that matches the folder, and a description. If it has both, update reet on " + host
	refused := false
	if p.SkillValid {
		var first string
		blocked := 0
		for _, f := range p.Files {
			if f.Blocked != "" {
				// The SKILL.md cannot be left out, so a refused one offers no choice.
				refused = f.Path != "SKILL.md" && (blocked == 0 || refused)
				if blocked == 0 {
					first = "reet will not copy " + f.Path + " on " + host
					first += " (" + skillimport.BlockDescription(f.Blocked) + ")"
				}
				blocked++
			}
		}
		if blocked == 0 {
			return nil
		}
		problem = first
		if blocked > 1 {
			problem = strings.Replace(first, " on "+host+" (", " on "+host+" and "+strconv.Itoa(blocked-1)+" more (", 1)
		}
	}
	_, err = tx.Exec(`UPDATE library_items SET copy_problem=?,copy_skip=`+copySkipAfterProblem(refused)+` WHERE user_id=? AND id=? AND item_type=? AND deleted_at=0 AND revision_id=''`, problem, uid, item, LibrarySkill)
	return err
}
func (s *Store) ApproveRemoteImportFor(uid int64, id, hash string, exclude []string) (out RemoteImport, err error) {
	sort.Strings(exclude)
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		r, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		if err = checkRemoteImport(tx, uid, r, r.AgentID, r.Instance); err != nil {
			return err
		}
		if r.Preview == nil {
			return ErrRemoteImport
		}
		if r.PreviewHash != hash || !r.Preview.Allowed(exclude) {
			return ErrRemoteImport
		}
		m, err := r.Preview.Manifest(exclude)
		if err != nil {
			return err
		}
		if r.State != "reviewing" {
			settled := r.State == "approved" || r.State == "uploading" || r.State == "completed"
			if settled && r.Digest == m.Digest {
				out = r
				return nil
			}
			return ErrRemoteImport
		}
		r.Excluded = append([]string{}, exclude...)
		r.Digest = m.Digest
		r.State = "approved"
		out = r
		return writeImport(tx, uid, r)
	})
	return
}
func (s *Store) FailRemoteImportFor(uid int64, agent, id, instance, code string) error {
	switch code {
	case "capture_failed", "scope_unavailable", "source_changed", "transfer_failed", "invalid_skill_manifest", "machine_locked":
	default:
		return ErrPrivateSkillInvalid
	}
	return s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		r, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		if r.AgentID != agent || r.Instance != instance {
			return ErrRemoteImport
		}
		if !activeImport(r.State) {
			return nil
		}
		r.State = "failed"
		r.Error = code
		return writeImport(tx, uid, r)
	})
}
func (s *Store) CancelRemoteImportFor(uid int64, id string) error {
	return s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		r, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		if activeImport(r.State) && r.ExpiresAt >= now() {
			r.State = "cancelled"
			return writeImport(tx, uid, r)
		}
		_, err = tx.Exec(`DELETE FROM machine_import_requests WHERE id=? AND user_id=?`, id, uid)
		return err
	})
}
func (s *Store) CommitRemoteImportFor(uid int64, agent, id, instance, sourceDigest string, files []skillbundle.ContentFile) (PrivateSkillResult, error) {
	r, err := readImport(s.db, uid, id)
	if err != nil {
		return PrivateSkillResult{}, err
	}
	if r.AgentID != agent || r.Preview == nil {
		return PrivateSkillResult{}, ErrRemoteImport
	}
	if r.Preview.SourceDigest != sourceDigest {
		return PrivateSkillResult{}, ErrRemoteImport
	}
	if r.UseVersionItem != "" {
		return s.commitUseVersion(uid, agent, instance, r, files)
	}
	in := MachineSkillImport{SchemaVersion: 1, RequestID: "remote_" + r.ID, BundleID: r.BundleID, ExpectedBase: &r.ExpectedBase, Agent: r.Agent, Project: r.Project, Name: r.Name, Digest: r.Digest, Files: files}
	return s.saveMachineSkillImportFor(uid, agent, in, r.SyncSkillID == "" && r.DestinationID == "" && r.BundleID == "", func(tx *sql.Tx) error {
		current, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		sameAgent := current.AgentID == agent && current.Instance == instance
		sameContent := current.Digest == r.Digest && current.PreviewHash == r.PreviewHash
		if !sameAgent || !sameContent {
			return ErrRemoteImport
		}
		if current.State == "completed" {
			return nil
		}
		if current.State != "uploading" {
			return ErrRemoteImport
		}
		return checkRemoteImport(tx, uid, current, agent, instance)
	}, func(tx *sql.Tx, result PrivateSkillResult) error {
		current, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		current.State = "completed"
		current.Receipt = &result
		if err := bindPrivateSync(tx, uid, current, result); err != nil {
			return err
		}
		return writeImport(tx, uid, current)
	})
}

func (s *Store) RemoteImportFor(uid int64, id string) (RemoteImport, error) {
	r, err := readImport(s.db, uid, id)
	stale := err == nil && activeImport(r.State)
	if stale && r.ExpiresAt < now() {
		r.State = "expired"
	}
	return r, err
}

// StopRemoteImportFor revokes outstanding approval, but preserves an already
// committed receipt when completion wins the race. Dismissing history is separate.
func (s *Store) StopRemoteImportFor(uid int64, id string) (out RemoteImport, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		r, err := readImport(tx, uid, id)
		if err != nil {
			return err
		}
		if activeImport(r.State) {
			r.State = "cancelled"
			if err = writeImport(tx, uid, r); err != nil {
				return err
			}
		}
		out = r
		return nil
	})
	return
}
