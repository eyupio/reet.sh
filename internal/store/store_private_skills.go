package store

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
)

const (
	MaxPrivateSkillBundles   = 1024
	MaxPrivateSkillRevisions = 4096
	MaxPrivateSkillBytes     = 1 << 30
)

// privateSkillByteLimit, privateSkillBundleLimit and privateSkillRevisionLimit
// are the bounds above; tests that fill a bound lower them so they do not have
// to write a gibibyte or thousands of bundles and revisions.
var (
	privateSkillByteLimit     int64 = MaxPrivateSkillBytes
	privateSkillBundleLimit         = MaxPrivateSkillBundles
	privateSkillRevisionLimit       = MaxPrivateSkillRevisions
)

var (
	ErrPrivateSkillInvalid  = errors.New("invalid private skill revision")
	ErrPrivateSkillMissing  = errors.New("private skill unavailable")
	ErrPrivateSkillConflict = errors.New("private skill revision changed or request ID was reused")
	ErrPrivateSkillCapacity = errors.New("private skill storage limit reached")
	privateSkillID          = regexp.MustCompile(`^[a-f0-9]{32}$`)
	privateSkillRequestID   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)
)

type PrivateSkillOrigin struct {
	Kind        string `json:"kind"`
	Reference   string `json:"reference,omitempty"`
	DerivedFrom string `json:"derivedFrom,omitempty"`
}
type PrivateSkillBundle struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Head        string `json:"head"`
	CreatedAt   int64  `json:"createdAt"`
	ItemType    string `json:"itemType"`
	Format      string `json:"format,omitempty"`
	Application string `json:"application,omitempty"`
}
type PrivateSkillRevision struct {
	ID             string                    `json:"id"`
	BundleID       string                    `json:"bundleId"`
	Parent         string                    `json:"parent,omitempty"`
	ManifestDigest string                    `json:"manifestDigest"`
	Origin         PrivateSkillOrigin        `json:"origin"`
	CreatedAt      int64                     `json:"createdAt"`
	Manifest       *skillbundle.Manifest     `json:"manifest,omitempty"`
	Files          []skillbundle.ContentFile `json:"files,omitempty"`
}
type PrivateSkillWrite struct {
	RequestID    string                    `json:"requestId"`
	ExpectedBase *string                   `json:"expectedBase"`
	Name         string                    `json:"name"`
	Origin       PrivateSkillOrigin        `json:"origin"`
	Files        []skillbundle.ContentFile `json:"files"`
	ItemType     string                    `json:"itemType,omitempty"`
	Format       string                    `json:"format,omitempty"`
	Application  string                    `json:"application,omitempty"`
	// copyRule is set by the store, never by a request: an edit of a skill
	// reet holds as a copy keeps the loose name rule the copy was made under.
	copyRule bool
}
type PrivateSkillResult struct {
	ItemID   string               `json:"itemId,omitempty"`
	Bundle   PrivateSkillBundle   `json:"bundle"`
	Revision PrivateSkillRevision `json:"revision"`
}

func (s *Store) migratePrivateSkills() error {
	err := s.withTx(func(tx *sql.Tx) error {
		for _, stmt := range []string{
			`CREATE TABLE IF NOT EXISTS private_skill_bundles(user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,id TEXT NOT NULL,name TEXT NOT NULL,head TEXT NOT NULL DEFAULT '',created_at INTEGER NOT NULL,PRIMARY KEY(user_id,id))`,
			`CREATE TABLE IF NOT EXISTS private_skill_blobs(user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,digest TEXT NOT NULL,data BLOB NOT NULL,PRIMARY KEY(user_id,digest))`,
			`CREATE TABLE IF NOT EXISTS private_skill_revisions(user_id INTEGER NOT NULL,bundle_id TEXT NOT NULL,id TEXT NOT NULL,parent TEXT NOT NULL,request_id TEXT NOT NULL,fingerprint TEXT NOT NULL,manifest TEXT NOT NULL,manifest_digest TEXT NOT NULL,origin TEXT NOT NULL,created_at INTEGER NOT NULL,PRIMARY KEY(user_id,bundle_id,id),UNIQUE(user_id,id),UNIQUE(user_id,request_id),FOREIGN KEY(user_id,bundle_id) REFERENCES private_skill_bundles(user_id,id) ON DELETE CASCADE)`,
			`CREATE TABLE IF NOT EXISTS private_skill_revision_files(user_id INTEGER NOT NULL,bundle_id TEXT NOT NULL,revision_id TEXT NOT NULL,path TEXT NOT NULL,digest TEXT NOT NULL,executable INTEGER NOT NULL,PRIMARY KEY(user_id,bundle_id,revision_id,path),FOREIGN KEY(user_id,bundle_id,revision_id) REFERENCES private_skill_revisions(user_id,bundle_id,id) ON DELETE CASCADE,FOREIGN KEY(user_id,digest) REFERENCES private_skill_blobs(user_id,digest))`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, column := range []struct{ name, ddl string }{
		{"item_type", "item_type TEXT NOT NULL DEFAULT 'skill'"},
		{"format", "format TEXT NOT NULL DEFAULT ''"},
		{"application", "application TEXT NOT NULL DEFAULT ''"},
	} {
		ok, e := hasColumn(s.db, "private_skill_bundles", column.name)
		if e != nil {
			return e
		}
		if !ok {
			if _, e = s.db.Exec(`ALTER TABLE private_skill_bundles ADD COLUMN ` + column.ddl); e != nil {
				return e
			}
		}
	}
	// A bundle saved before the id matched the agent's own holds "agy".
	_, err = s.db.Exec(`UPDATE private_skill_bundles SET application='antigravity' WHERE application='agy'`)
	return err
}
func privateSkillRandomID() (string, error) {
	var raw [16]byte
	_, err := rand.Read(raw[:])
	return hex.EncodeToString(raw[:]), err
}
func privateSkillOwner(tx *sql.Tx, uid int64) error {
	result, err := tx.Exec(`UPDATE users SET id=id WHERE id=? AND disabled_at=0 AND role<>'viewer'`, uid)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrPrivateSkillMissing
	}
	return nil
}

// privateSkillFileCheck is the test every save of a skill's files runs on each
// file: the one a fetch and a copy from a machine run. It returns a reason
// code, or "" for a file reet will hold. Tests swap it to seed older content.
var privateSkillFileCheck = skillimport.BlockedReason

// RefusedFileSentence says, for a file privateSkillFileCheck refused, which
// file it was and what to do about it.
func RefusedFileSentence(path, reason string) string {
	switch reason {
	case "key_material":
		return "reet will not hold " + path + ": files of that type usually hold a private key. Take it out, then save again."
	case "credential_content":
		return "reet will not hold " + path + ": its text looks like it contains a key or a token. Take the secret out, then save again."
	}
	return "reet will not hold " + path + ": files with that name usually carry settings or credentials. Rename it or take it out, then save again."
}

// refusedFile returns the error for the first of files the check refuses.
func refusedFile(files []skillbundle.ContentFile) error {
	for _, f := range files {
		if reason := privateSkillFileCheck(f); reason != "" {
			return &skillimport.BlockedError{Path: f.Path, Reason: reason}
		}
	}
	return nil
}

// CheckRestoredSkillFiles runs the checks a save of name's files as a restored
// copy runs (the file check on every file, the paths and the SKILL.md), and
// saves nothing. An import that must land a skill whole or not at all asks it
// first; the save itself still runs every check again.
func CheckRestoredSkillFiles(name string, files []skillbundle.ContentFile) error {
	base := ""
	_, err := validatePrivateSkill(PrivateSkillWrite{RequestID: "restore_check_only", ExpectedBase: &base, Name: name, Origin: PrivateSkillOrigin{Kind: "restore"}, Files: files})
	return err
}

func validatePrivateSkill(in PrivateSkillWrite) (skillbundle.Manifest, error) {
	validBase := in.ExpectedBase != nil &&
		(*in.ExpectedBase == "" || privateSkillID.MatchString(*in.ExpectedBase))
	// reet's copy of a skill from a link or a machine (original, capture,
	// import, use-version) takes any name a machine accepts; what a person
	// writes or forks keeps the hosted rule, which publishing needs.
	libraryCopy := false
	switch in.Origin.Kind {
	case "user", "fork":
	case "edit":
		libraryCopy = in.copyRule && (in.ItemType == LibrarySkill || in.ItemType == "")
	case "import", "original", "capture", "use-version", "restore":
		libraryCopy = in.ItemType == LibrarySkill || in.ItemType == ""
	default:
		return skillbundle.Manifest{}, ErrPrivateSkillInvalid
	}
	validName := ValidHostedName(in.Name) || libraryCopy && ValidLibrarySkillName(in.Name)
	validRequest := privateSkillRequestID.MatchString(in.RequestID) && validBase && validName
	if !validRequest {
		return skillbundle.Manifest{}, ErrPrivateSkillInvalid
	}
	validReference := len(in.Origin.Reference) <= 2048 && utf8.ValidString(in.Origin.Reference)
	validDerived := in.Origin.DerivedFrom == "" || privateSkillID.MatchString(in.Origin.DerivedFrom)
	if !validReference || !validDerived {
		return skillbundle.Manifest{}, ErrPrivateSkillInvalid
	}
	for _, r := range in.Origin.Reference {
		if unicode.IsControl(r) {
			return skillbundle.Manifest{}, ErrPrivateSkillInvalid
		}
	}
	if in.ItemType != LibrarySkill && in.ItemType != "" {
		return validateTypedLibraryContent(in)
	}
	if in.Format != "" || in.Application != "" {
		return skillbundle.Manifest{}, ErrPrivateSkillInvalid
	}
	m, err := skillbundle.FromContents(in.Files)
	if err != nil {
		return m, ErrPrivateSkillInvalid
	}
	if err := refusedFile(in.Files); err != nil {
		return m, fmt.Errorf("%w: %w", ErrPrivateSkillInvalid, err)
	}
	for _, f := range in.Files {
		if f.Path == "SKILL.md" {
			// Validate an isolated copy: hosted validation normalizes line endings, while
			// private identity and storage must retain the exact submitted bytes/modes.
			var err error
			if libraryCopy {
				// A copy's SKILL.md may name it loosely, as a fetch picks its
				// folder: case, spaces, hyphens and underscores aside.
				err = ValidateLibrarySkillCopy(in.Name, f.Data)
			} else {
				check := HostedSkill{Slug: in.Name, Content: string(f.Data)}
				err = validateSkillContent(&check, func(md string) bool { return md == in.Name })
			}
			if err != nil {
				return m, ErrPrivateSkillInvalid
			}
		}
	}
	return m, nil
}

// privateSkillFingerprint identifies a write, so a retried request is told from a different one reusing its id.
func privateSkillFingerprint(id string, in PrivateSkillWrite, digest string) string {
	data, _ := json.Marshal(struct {
		Target, Name, Base, Digest string
		Origin                     PrivateSkillOrigin
	}{id, in.Name, *in.ExpectedBase, digest, in.Origin})
	// Preserve the pre-Stage-2 skill fingerprint so existing receipt retries do
	// not conflict merely because an additive type field was introduced.
	if in.ItemType != LibrarySkill {
		data, _ = json.Marshal(struct {
			Legacy                        json.RawMessage
			ItemType, Format, Application string
		}{data, in.ItemType, in.Format, in.Application})
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SavePrivateSkillRevisionFor atomically creates an immutable revision and moves
// only its owned bundle's head. A digest never identifies an account or revision.
// Reusing an identical request returns its original receipt, even after later edits.
//
// It makes no name check, and does not need one: nothing outside the store's
// tests calls it. The person-initiated paths that make an item (SaveLibraryContentFor,
// the machine import and the location import) refuse a taken name themselves.
func (s *Store) SavePrivateSkillRevisionFor(uid int64, id string, in PrivateSkillWrite) (PrivateSkillResult, error) {
	return s.savePrivateSkillRevisionFor(uid, id, in, nil)
}
func (s *Store) savePrivateSkillRevisionFor(uid int64, id string, in PrivateSkillWrite, guard func(*sql.Tx) error) (PrivateSkillResult, error) {
	return s.savePrivateSkillRevisionWithReceipt(uid, id, in, guard, nil)
}
func (s *Store) savePrivateSkillRevisionWithReceipt(uid int64, id string, in PrivateSkillWrite, guard func(*sql.Tx) error, finish func(*sql.Tx, PrivateSkillResult) error, committed ...func(*sql.Tx, PrivateSkillResult) error) (out PrivateSkillResult, err error) {
	if id != "" && !privateSkillID.MatchString(id) {
		return out, ErrPrivateSkillMissing
	}
	if in.Origin.Kind == "" {
		in.Origin.Kind = "user"
	}
	if in.ItemType == "" {
		in.ItemType = LibrarySkill
	}
	// "agy" is the id this field took for Antigravity before it matched the agent's own.
	wasAgy := in.Application == "agy"
	if wasAgy {
		in.Application = "antigravity"
	}
	m, err := validatePrivateSkill(in)
	if err != nil {
		return out, err
	}
	manifest, _ := json.Marshal(m)
	origin, _ := json.Marshal(in.Origin)
	fingerprint := privateSkillFingerprint(id, in, m.Digest)
	// A request saved under "agy" before the change was fingerprinted with it; its retry is not a conflict.
	oldFingerprint := fingerprint
	if wasAgy {
		old := in
		old.Application = "agy"
		oldFingerprint = privateSkillFingerprint(id, old, m.Digest)
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if err := privateSkillOwner(tx, uid); err != nil {
			return err
		}
		if guard != nil {
			if err := guard(tx); err != nil {
				return err
			}
		}
		var priorBundle, priorRevision, priorFingerprint string
		e := tx.QueryRow(`SELECT bundle_id,id,fingerprint FROM private_skill_revisions WHERE user_id=? AND request_id=?`, uid, in.RequestID).Scan(&priorBundle, &priorRevision, &priorFingerprint)
		if e == nil {
			if priorFingerprint != fingerprint && priorFingerprint != oldFingerprint {
				return ErrPrivateSkillConflict
			}
			var err error
			out.Bundle, err = privateSkillBundle(tx, uid, priorBundle)
			if err != nil {
				return err
			}
			// The receipt describes the original write, not a later head movement.
			out.Bundle.Head = priorRevision
			out.Revision, err = privateSkillRevision(tx, uid, priorBundle, priorRevision, false)
			if err == nil && finish != nil {
				return finish(tx, out)
			}
			return err
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if id == "" {
			if *in.ExpectedBase != "" {
				return ErrPrivateSkillConflict
			}
			var n int
			if err := tx.QueryRow(`SELECT count(*) FROM private_skill_bundles WHERE user_id=?`, uid).Scan(&n); err != nil {
				return err
			}
			if n >= privateSkillBundleLimit {
				// Deleting or renaming a written skill leaves its bundle behind and
				// nothing can delete a bundle, so free those before refusing.
				freed, e := freeDeadHostedBundles(tx, uid, n-privateSkillBundleLimit+1)
				if e != nil {
					return e
				}
				if n-freed >= privateSkillBundleLimit {
					return ErrPrivateSkillCapacity
				}
			}
			id, e = privateSkillRandomID()
			if e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO private_skill_bundles(user_id,id,name,created_at,item_type,format,application) VALUES(?,?,?,?,?,?,?)`, uid, id, in.Name, now(), in.ItemType, in.Format, in.Application); e != nil {
				return e
			}
		}
		b, e := privateSkillBundle(tx, uid, id)
		if e != nil {
			return e
		}
		if b.Name != in.Name || b.Head != *in.ExpectedBase || b.ItemType != in.ItemType || b.Format != in.Format || b.Application != in.Application {
			return ErrPrivateSkillConflict
		}
		if in.Origin.DerivedFrom != "" {
			var n int
			if e = tx.QueryRow(`SELECT count(*) FROM private_skill_revisions WHERE user_id=? AND id=?`, uid, in.Origin.DerivedFrom).Scan(&n); e != nil {
				return e
			}
			if n != 1 {
				return ErrPrivateSkillMissing
			}
		}
		// Superseded history is freed before the bound refuses an edit, so the
		// bound only ever applies to revisions something still uses.
		revisionsFull := func() (bool, error) {
			var revisions int
			err := tx.QueryRow(`SELECT count(*) FROM private_skill_revisions WHERE user_id=?`, uid).Scan(&revisions)
			return revisions >= privateSkillRevisionLimit, err
		}
		full, e := revisionsFull()
		if e == nil && full {
			full, e = makeRoomInPrivateStorage(tx, uid, revisionsFull)
		}
		if e != nil {
			return e
		}
		if full {
			return ErrPrivateSkillCapacity
		}
		rid, e := privateSkillRandomID()
		if e != nil {
			return e
		}
		created := now()
		if _, e = tx.Exec(`INSERT INTO private_skill_revisions(user_id,bundle_id,id,parent,request_id,fingerprint,manifest,manifest_digest,origin,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, uid, id, rid, b.Head, in.RequestID, fingerprint, string(manifest), m.Digest, string(origin), created); e != nil {
			return e
		}
		for _, f := range in.Files {
			sum := sha256.Sum256(f.Data)
			digest := hex.EncodeToString(sum[:])
			data := f.Data
			if data == nil {
				data = []byte{}
			}
			if _, e = tx.Exec(`INSERT INTO private_skill_blobs(user_id,digest,data) VALUES(?,?,?) ON CONFLICT(user_id,digest) DO NOTHING`, uid, digest, data); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO private_skill_revision_files(user_id,bundle_id,revision_id,path,digest,executable) VALUES(?,?,?,?,?,?)`, uid, id, rid, f.Path, digest, f.Executable); e != nil {
				return e
			}
		}
		// This revision is not the head yet, so it is named explicitly: reclaiming
		// must never free the write that asked for the room.
		bytesFull := func() (bool, error) {
			var total int64
			err := tx.QueryRow(`SELECT coalesce(sum(length(data)),0) FROM private_skill_blobs WHERE user_id=?`, uid).Scan(&total)
			return total > privateSkillByteLimit, err
		}
		full, e = bytesFull()
		if e == nil && full {
			full, e = makeRoomInPrivateStorage(tx, uid, bytesFull, rid)
		}
		if e != nil {
			return e
		}
		if full {
			return ErrPrivateSkillCapacity
		}
		result, e := tx.Exec(`UPDATE private_skill_bundles SET head=? WHERE user_id=? AND id=? AND head=?`, rid, uid, id, b.Head)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrPrivateSkillConflict
		}
		b.Head = rid
		out = PrivateSkillResult{Bundle: b, Revision: PrivateSkillRevision{ID: rid, BundleID: id, Parent: *in.ExpectedBase, ManifestDigest: m.Digest, Origin: in.Origin, CreatedAt: created, Manifest: &m}}
		if err := recordLibraryPrivateRevision(tx, uid, out); err != nil {
			return err
		}
		for _, record := range committed {
			if err := record(tx, out); err != nil {
				return err
			}
		}
		if finish != nil {
			return finish(tx, out)
		}
		return nil
	})
	return out, err
}

type privateSkillQuery interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}

const privateSkillAccount = `EXISTS(SELECT 1 FROM users WHERE id=? AND disabled_at=0 AND role<>'viewer')`

func privateSkillBundle(q privateSkillQuery, uid int64, id string) (b PrivateSkillBundle, err error) {
	err = q.QueryRow(`SELECT id,name,head,created_at,item_type,format,application FROM private_skill_bundles WHERE user_id=? AND id=? AND `+privateSkillAccount, uid, id, uid).Scan(&b.ID, &b.Name, &b.Head, &b.CreatedAt, &b.ItemType, &b.Format, &b.Application)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrPrivateSkillMissing
	}
	return
}
func (s *Store) PrivateSkillBundleFor(uid int64, id string) (PrivateSkillBundle, error) {
	return privateSkillBundle(s.db, uid, id)
}
func (s *Store) PrivateSkillBundlesFor(uid int64) ([]PrivateSkillBundle, error) {
	rows, err := s.db.Query(`SELECT id,name,head,created_at,item_type,format,application FROM private_skill_bundles WHERE user_id=? AND `+privateSkillAccount+` ORDER BY name,id LIMIT ?`, uid, uid, MaxPrivateSkillBundles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrivateSkillBundle{}
	for rows.Next() {
		var b PrivateSkillBundle
		if err = rows.Scan(&b.ID, &b.Name, &b.Head, &b.CreatedAt, &b.ItemType, &b.Format, &b.Application); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func privateSkillRevision(q privateSkillQuery, uid int64, bundle, id string, contents bool) (r PrivateSkillRevision, err error) {
	var origin, manifest string
	err = q.QueryRow(`SELECT id,bundle_id,parent,manifest_digest,origin,created_at,manifest FROM private_skill_revisions WHERE user_id=? AND bundle_id=? AND id=? AND `+privateSkillAccount, uid, bundle, id, uid).Scan(&r.ID, &r.BundleID, &r.Parent, &r.ManifestDigest, &origin, &r.CreatedAt, &manifest)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrPrivateSkillMissing
	}
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal([]byte(origin), &r.Origin); err != nil {
		return r, err
	}
	var m skillbundle.Manifest
	if err = json.Unmarshal([]byte(manifest), &m); err != nil {
		return r, err
	}
	r.Manifest = &m
	if !contents {
		return r, nil
	}
	rows, err := q.Query(`SELECT f.path,b.data,f.executable FROM private_skill_revision_files f JOIN private_skill_blobs b ON b.user_id=f.user_id AND b.digest=f.digest WHERE f.user_id=? AND f.bundle_id=? AND f.revision_id=? ORDER BY f.path`, uid, bundle, id)
	if err != nil {
		return r, err
	}
	r.Files = []skillbundle.ContentFile{}
	for rows.Next() {
		var f skillbundle.ContentFile
		if err = rows.Scan(&f.Path, &f.Data, &f.Executable); err != nil {
			rows.Close()
			return r, err
		}
		if f.Data == nil {
			f.Data = []byte{}
		}
		r.Files = append(r.Files, f)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return r, err
	}
	recomputed, err := skillbundle.FromFiles(r.Files)
	expected, _ := json.Marshal(m)
	actual, _ := json.Marshal(recomputed)
	same := err == nil && recomputed.Digest == r.ManifestDigest && bytes.Equal(expected, actual)
	if !same {
		return r, errors.New("private skill stored contents failed integrity validation")
	}
	return r, nil
}
func (s *Store) PrivateSkillRevisionFor(uid int64, bundle, id string) (out PrivateSkillRevision, err error) {
	// One read transaction binds the account/metadata/content snapshot together.
	err = s.withTx(func(tx *sql.Tx) error {
		var e error
		out, e = privateSkillRevision(tx, uid, bundle, id, true)
		return e
	})
	return
}
func (s *Store) PrivateSkillRevisionsFor(uid int64, bundle string) ([]PrivateSkillRevision, error) {
	if _, err := s.PrivateSkillBundleFor(uid, bundle); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id,bundle_id,parent,manifest_digest,origin,created_at FROM private_skill_revisions WHERE user_id=? AND bundle_id=? AND `+privateSkillAccount+` ORDER BY created_at,id LIMIT ?`, uid, bundle, uid, MaxPrivateSkillRevisions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrivateSkillRevision{}
	for rows.Next() {
		var r PrivateSkillRevision
		var origin string
		if err = rows.Scan(&r.ID, &r.BundleID, &r.Parent, &r.ManifestDigest, &origin, &r.CreatedAt); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(origin), &r.Origin); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PrivateSkillIDValid is shared with transport validation; it conveys no access.
func PrivateSkillIDValid(id string) bool {
	return privateSkillID.MatchString(strings.TrimSpace(id)) && strings.TrimSpace(id) == id
}
