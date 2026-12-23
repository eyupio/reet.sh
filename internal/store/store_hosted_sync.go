package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

// A skill someone wrote on the Hosting page can reach their machines without
// being published: the agent already installs private bundle revisions from
// the controller with its own token, so a draft is served that way. The
// binding below remembers which immutable revision holds the draft's current
// bytes, keyed by hosted slug rather than a shelf skill, because a draft has
// no shelf entry. Nothing here publishes, and the revisions are only readable
// by the owning account.
const hostedSyncSourcesTable = `CREATE TABLE IF NOT EXISTS hosted_sync_sources (user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, slug TEXT NOT NULL, bundle_id TEXT NOT NULL, revision_id TEXT NOT NULL, digest TEXT NOT NULL, PRIMARY KEY(user_id,slug))`

func hostedContentFiles(sk HostedSkill) []skillbundle.ContentFile {
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte(sk.Content)}}
	paths := make([]string, 0, len(sk.Files))
	for path := range sk.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		files = append(files, skillbundle.ContentFile{Path: path, Data: sk.Files[path]})
	}
	return files
}

// uncopiedError is why a written skill has no private copy when its person did
// nothing wrong: they read what to do, and the log what happened.
type uncopiedError struct {
	slug  string
	cause error
}

func (e uncopiedError) Error() string {
	return fmt.Sprintf("reet could not make a copy of %s to give your machines. Save it again, or try again in a few minutes.", e.slug)
}
func (e uncopiedError) Unwrap() error { return e.cause }

// hostedPrivateSource returns the private sync source for one hosted skill,
// appending a revision only when the skill's bytes differ from the bound one.
// Listing candidates for an unchanged draft writes nothing.
func (s *Store) hostedPrivateSource(uid int64, sk HostedSkill) (string, error) {
	files := hostedContentFiles(sk)
	m, err := skillbundle.FromContents(files)
	if err != nil {
		return "", ValidateHostedSkill(&sk) // the same check, in the words of a save
	}
	editorDigest := m.Digest
	var bundle, revision, digest string
	err = s.db.QueryRow(`SELECT bundle_id,revision_id,digest FROM hosted_sync_sources WHERE user_id=? AND slug=?`, uid, sk.Slug).Scan(&bundle, &revision, &digest)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	boundEditorDigest := digest
	var storedEditorDigest string
	if err == nil {
		e := s.db.QueryRow(`SELECT digest FROM library_hosted_editor_digests WHERE user_id=? AND slug=?`, uid, sk.Slug).Scan(&storedEditorDigest)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return "", e
		}
		if e == nil {
			boundEditorDigest = storedEditorDigest
		}
	}
	if err == nil && boundEditorDigest == editorDigest {
		var problem string
		if e := s.db.QueryRow(`SELECT i.problem FROM library_items i JOIN library_aliases a ON a.user_id=i.user_id AND a.item_id=i.id WHERE a.user_id=? AND a.kind='hosted' AND a.reference=?`, uid, sk.Slug).Scan(&problem); e != nil {
			return "", e
		}
		if problem != "" {
			filesJSON, e := json.Marshal(sk.Files)
			if e != nil {
				return "", e
			}
			// Restoring the exact last good bytes may need no new revision. Clear
			// the failure only while the current editor snapshot still matches.
			if _, e = s.db.Exec(`UPDATE library_items SET problem='' WHERE user_id=? AND id=(SELECT item_id FROM library_aliases WHERE user_id=? AND kind='hosted' AND reference=?) AND EXISTS(SELECT 1 FROM hosted_skills WHERE user_id=? AND slug=? AND content=? AND files=?) AND EXISTS(SELECT 1 FROM users WHERE id=? AND disabled_at=0 AND role<>'viewer')`, uid, uid, sk.Slug, uid, sk.Slug, sk.Content, string(filesJSON), uid); e != nil {
				return "", e
			}
		}
		return "private:" + bundle + ":" + revision + ":" + digest, nil
	}
	base := ""
	if bundle != "" {
		head, err := s.PrivateSkillBundleFor(uid, bundle)
		if err != nil {
			return "", err
		}
		base = head.Head
	}
	// The text editor does not edit executable modes. Retain the modes of
	// existing files when authoring bytes, while private content stays exact.
	if bundle != "" && revision != "" {
		prior, e := s.PrivateSkillRevisionFor(uid, bundle, revision)
		if e != nil {
			return "", e
		}
		modes := map[string]bool{}
		for _, file := range prior.Files {
			modes[file.Path] = file.Executable
		}
		for i := range files {
			files[i].Executable = modes[files[i].Path]
		}
		m, err = skillbundle.FromContents(files)
		if err != nil {
			return "", err
		}
	}
	// The request ID makes a retried write idempotent: the same draft bytes on
	// the same base never produce two revisions.
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%s", uid, sk.Slug, base, m.Digest)))
	in := PrivateSkillWrite{RequestID: "hosted_" + hex.EncodeToString(sum[:])[:40], ExpectedBase: &base, Name: sk.Slug, Origin: PrivateSkillOrigin{Kind: "user", Reference: "hosted:" + sk.Slug}, Files: files}
	result, err := s.savePrivateSkillRevisionWithReceipt(uid, bundle, in, func(tx *sql.Tx) error {
		// A delayed candidate read must not restore an older authored head after
		// another save. Keep both the binding and immutable write in this guard.
		current, e := scanHosted(tx.QueryRow(`SELECT `+hostedCols+` FROM hosted_skills WHERE user_id=? AND slug=?`, uid, sk.Slug))
		if e != nil {
			return e
		}
		manifest, e := skillbundle.FromContents(hostedContentFiles(current))
		if e != nil || manifest.Digest != editorDigest {
			return ErrPrivateSkillConflict
		}
		return nil
	}, func(tx *sql.Tx, result PrivateSkillResult) error {
		if _, e := tx.Exec(`INSERT INTO hosted_sync_sources(user_id,slug,bundle_id,revision_id,digest) VALUES(?,?,?,?,?) ON CONFLICT(user_id,slug) DO UPDATE SET bundle_id=excluded.bundle_id,revision_id=excluded.revision_id,digest=excluded.digest`, uid, sk.Slug, result.Bundle.ID, result.Revision.ID, result.Revision.ManifestDigest); e != nil {
			return e
		}
		if _, e := tx.Exec(`INSERT INTO library_hosted_editor_digests VALUES(?,?,?) ON CONFLICT(user_id,slug) DO UPDATE SET digest=excluded.digest`, uid, sk.Slug, editorDigest); e != nil {
			return e
		}
		id, e := libraryAliasID(tx, uid, "hosted", sk.Slug)
		if e != nil {
			return e
		}
		return attachLibraryBundle(tx, uid, id, result)
	})
	if err != nil {
		if errors.Is(err, ErrPrivateSkillCapacity) {
			// Old revisions and the bundles of deleted written skills are freed on
			// demand, so this means every slot holds a skill that is still in use.
			// Deleting a written skill is the one thing a person can do about that, and
			// it does free its slot.
			return "", fmt.Errorf("reet has no room for a copy of %s to give your machines: it keeps at most %d skills, %d saved versions and %d MiB per account, and one of those is used up. Delete a written skill you no longer need, then try again.", sk.Slug, privateSkillBundleLimit, privateSkillRevisionLimit, privateSkillByteLimit>>20)
		}
		log.Printf("skill copies: %s: %v", sk.Slug, err)
		return "", uncopiedError{sk.Slug, err}
	}
	return "private:" + result.Bundle.ID + ":" + result.Revision.ID + ":" + result.Revision.ManifestDigest, nil
}
