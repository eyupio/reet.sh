package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillfetch"
	"github.com/eyupio/reet.sh/internal/skillimport"
	"gopkg.in/yaml.v3"
)

var ErrNamespaceTaken = errors.New("that username is already taken")
var ErrNamespaceSet = errors.New("your publishing username is already set")
var ErrHostedNameTaken = errors.New("you already have a skill with that name")

// ErrHostedChanged refuses a save or a rename based on another version of the skill than the one reet holds, or on one of a
// skill it holds no longer.
var ErrHostedChanged = errors.New("This skill was changed, renamed or deleted somewhere else since you opened it, so nothing was saved. Load your skills again to see what reet has now.")

// DefaultHostedPrefix keeps reet-hosted names recognisable next to skills
// imported from elsewhere. An empty prefix turns the behaviour off.
const DefaultHostedPrefix = "reet-"

var hostedName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// HostedSkill is an author's skill bundle. Published bundles are public.
type HostedSkill struct {
	Slug        string            `json:"slug"`
	Description string            `json:"description"`
	Content     string            `json:"content"`
	Files       map[string][]byte `json:"files"`
	Published   bool              `json:"published"`
	CreatedAt   int64             `json:"createdAt"`
	UpdatedAt   int64             `json:"updatedAt"`
	// Status and ItemID are the skill's library entry, told to its owner only. In a save Status is what a new or
	// deleted skill starts with, active when empty. For one that exists it changes nothing: beside UpdatedAt it is what
	// its page shows, and a save that shows it off machines is refused when it is on them.
	Status string `json:"status,omitempty"`
	ItemID string `json:"itemId,omitempty"`
	// New is said by a save of a skill its writer has not saved before, which is refused when they have one of that
	// name. In any other save UpdatedAt is the version it is based on, and it is refused when reet has another one or no
	// such skill. Neither is said by a client that checks nothing.
	New bool `json:"new,omitempty"`
}

// ValidHostedName follows the Agent Skills name format.
func ValidHostedName(name string) bool {
	return len(name) > 0 && len(name) <= 64 && hostedName.MatchString(name)
}

// MaxLibrarySkillNameBytes is the longest a library skill's name may be.
const MaxLibrarySkillNameBytes = 255

// ValidLibrarySkillName reports whether a library skill can be named name:
// any name a machine can keep a skill folder under, the agent's own rule
// (scan.skillNameProblem): one plain path element, not starting with a dot,
// with no NUL and at most 255 bytes. reet's copy of an imported or machine
// skill takes such a name; hosting one (ValidHostedName) needs more.
func ValidLibrarySkillName(name string) bool {
	return name != "" && len(name) <= MaxLibrarySkillNameBytes && utf8.ValidString(name) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\\x00")
}

// NormalizeHostedPrefix accepts a profile prefix such as "acme" or "acme-"
// and stores it with a single trailing hyphen. An empty result disables the
// prefix entirely.
func NormalizeHostedPrefix(raw string) (string, error) {
	prefix := strings.TrimRight(strings.ToLower(strings.TrimSpace(raw)), "-")
	if prefix == "" {
		return "", nil
	}
	if len(prefix) > 32 {
		return "", errors.New("the skill name prefix must be 32 characters or fewer")
	}
	if !hostedName.MatchString(prefix) {
		return "", errors.New("the skill name prefix needs lowercase letters, numbers and single hyphens")
	}
	return prefix + "-", nil
}

func ReservedUsername(name string) bool {
	switch name {
	case "api", "admin", "account", "hosting", "assets", "lists", "l", "shared", "spaces", "community", "join", "quick", "healthz", "skills", "www", "support", "projects", "docs", "desks":
		return true
	}
	return false
}

func (s *Store) PublishingUsername(userID int64) (string, error) {
	var name string
	err := s.db.QueryRow(`SELECT username FROM publishers WHERE user_id=?`, userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// ClaimPublishingUsername is immutable so another account cannot take over old install URLs.
func (s *Store) ClaimPublishingUsername(userID int64, name string) error {
	if !ValidHostedName(name) || ReservedUsername(name) {
		return errors.New("choose a username of lowercase letters, numbers and single hyphens (up to 64 characters)")
	}
	return s.withTx(func(tx *sql.Tx) error {
		var existing string
		err := tx.QueryRow(`SELECT username FROM publishers WHERE user_id=?`, userID).Scan(&existing)
		if err == nil {
			if existing == name {
				return nil
			}
			return ErrNamespaceSet
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var taken int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM publishers WHERE username=?`, name).Scan(&taken); err != nil {
			return err
		}
		if taken > 0 {
			return ErrNamespaceTaken
		}
		_, err = tx.Exec(`INSERT INTO publishers(username,user_id) VALUES(?,?)`, name, userID)
		return err
	})
}

// ValidateHostedSkill parses real YAML frontmatter and bounds the entire bundle.
func ValidateHostedSkill(sk *HostedSkill) error {
	if !ValidHostedName(sk.Slug) {
		return errors.New("skill names must use lowercase letters, numbers and single hyphens (up to 64 characters)")
	}
	if sk.Status != "" && !validLibraryStatus(sk.Status) {
		return errors.New("status must be active or archived")
	}
	// The private copy's own check of the names, so a skill that is saved can be copied.
	var name *skillbundle.PathError
	_, uncopied := skillbundle.FromContents(hostedContentFiles(*sk))
	if errors.As(uncopied, &name) {
		return fmt.Errorf("reet can't keep “%s”: %s. Rename it, then save again.", name.Path, name.Problem)
	}
	if err := validateSkillContent(sk, func(md string) bool { return md == sk.Slug }); err != nil {
		return err
	}
	if uncopied != nil { // the count of files and their size are within bounds here
		return fmt.Errorf("a skill can have at most %d files and folders. Remove some, then save again.", skillbundle.MaxEntries)
	}
	var blocked *skillimport.BlockedError
	if errors.As(refusedFile(hostedContentFiles(*sk)), &blocked) {
		return errors.New(RefusedFileSentence(blocked.Path, blocked.Reason))
	}
	return nil
}

// ValidateLibrarySkillCopy is the rule for reet's copy of a skill from a link or
// a machine: any folder name a machine accepts, and a SKILL.md that names it
// loosely (case, spaces, hyphens and underscores aside) and has a description.
// The connector, the CLI and every save of a copy all call it.
func ValidateLibrarySkillCopy(name string, skillMD []byte) error {
	if !ValidLibrarySkillName(name) {
		return ErrPrivateSkillInvalid
	}
	return validateSkillContent(&HostedSkill{Slug: name, Content: string(skillMD)},
		func(md string) bool { return skillfetch.SameName(md, name) })
}

const hostedPathRefused = "invalid supporting file path %q: it must be under 240 bytes, with no #, %%, ? or two dots in a row, no name starting with a dot, and not called SKILL.md"

// validateSkillContent checks a skill's SKILL.md and files; sameName says
// whether the name in its front matter names this skill.
func validateSkillContent(sk *HostedSkill, sameName func(string) bool) error {
	md := strings.ReplaceAll(sk.Content, "\r\n", "\n")
	if !utf8.ValidString(md) || !strings.HasPrefix(md, "---\n") {
		return errors.New("SKILL.md must start with YAML frontmatter containing name and description")
	}
	end := strings.Index(md[4:], "\n---\n")
	if end < 0 {
		return errors.New("SKILL.md needs a closing frontmatter delimiter on its own line")
	}
	var header struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(md[4:4+end]), &header); err != nil {
		return errors.New("invalid SKILL.md YAML frontmatter")
	}
	if !sameName(header.Name) {
		return errors.New("the SKILL.md name must match the skill name in the URL")
	}
	header.Description = strings.TrimSpace(header.Description)
	if header.Description == "" || len(header.Description) > 1024 {
		return errors.New("the SKILL.md description must contain 1–1024 bytes")
	}
	if strings.TrimSpace(md[4+end+5:]) == "" {
		return errors.New("add instructions below the SKILL.md frontmatter")
	}
	if len(sk.Files) > 100 {
		return errors.New("a skill can have at most 100 supporting files")
	}
	size := len(md)
	for name, content := range sk.Files {
		cleanRelative := !path.IsAbs(name) && path.Clean(name) == name
		noSeparators := !strings.ContainsAny(name, "\\\x00\r\n?#%") && !strings.Contains(name, "..")
		notReserved := !strings.EqualFold(name, "SKILL.md") && name != "." && !strings.HasPrefix(name, ".well-known/")
		validName := utf8.ValidString(name) && len(name) <= 240 && cleanRelative && noSeparators && notReserved
		if !validName {
			return fmt.Errorf(hostedPathRefused, name)
		}
		for _, part := range strings.Split(name, "/") {
			if part == "" || strings.HasPrefix(part, ".") {
				return fmt.Errorf(hostedPathRefused, name)
			}
		}
		size += len(content)
	}
	if size > 2<<20 {
		return errors.New("a skill bundle must be 2 MiB or smaller")
	}
	sk.Content, sk.Description = md, header.Description
	if sk.Files == nil {
		sk.Files = map[string][]byte{}
	}
	return nil
}

func scanHosted(row interface{ Scan(...any) error }, more ...any) (HostedSkill, error) {
	var sk HostedSkill
	var files string
	err := row.Scan(append([]any{&sk.Slug, &sk.Description, &sk.Content, &files, &sk.Published, &sk.CreatedAt, &sk.UpdatedAt}, more...)...)
	if err != nil {
		return sk, err
	}
	err = json.Unmarshal([]byte(files), &sk.Files)
	return sk, err
}

const hostedCols = `slug,description,content,files,published,created_at,updated_at`

// ownHostedCols is hostedCols of hosted_skills h with the library entry each skill is, for its owner only.
const ownHostedCols = hostedCols + `,COALESCE((SELECT i.id FROM ` + hostedItem + `),''),COALESCE((SELECT i.status FROM ` + hostedItem + `),'')`

const hostedItem = `library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id WHERE a.user_id=h.user_id AND a.kind='hosted' AND a.reference=h.slug`

func scanOwnHosted(row interface{ Scan(...any) error }) (HostedSkill, error) {
	var item, status string
	sk, err := scanHosted(row, &item, &status)
	sk.ItemID, sk.Status = item, status
	return sk, err
}

// hostedNotDeleted leaves out a written skill whose library item is deleted
// and waiting out its undo window, so its public page goes at once.
const hostedNotDeleted = `NOT EXISTS(SELECT 1 FROM ` + hostedItem + ` AND i.deleted_at<>0)`

// hostedWritten leaves out the public page of a library skill the person did
// not write (an import or a machine's skill they published from the Skills
// page): that skill is its library entry, not a skill of Write a skill's.
const hostedWritten = `NOT EXISTS(SELECT 1 FROM ` + hostedItem + ` AND i.origin<>'written')`

// HostedSkillsFor is the skills the person wrote in Write a skill, drafts
// included. The public pages of other library skills are not among them.
func (s *Store) HostedSkillsFor(userID int64) ([]HostedSkill, error) {
	rows, err := s.db.Query(`SELECT `+ownHostedCols+` FROM hosted_skills h WHERE user_id=? AND `+hostedNotDeleted+` AND `+hostedWritten+` ORDER BY slug`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HostedSkill{}
	for rows.Next() {
		sk, err := scanOwnHosted(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sk)
	}
	return out, rows.Err()
}

// hostedUpsert writes a hosted skill. Its time is its version: another text or another reader moves it on, and the same
// skill written again does not.
const hostedUpsert = `INSERT INTO hosted_skills(user_id,slug,description,content,files,published,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)
 ON CONFLICT(user_id,slug) DO UPDATE SET description=excluded.description,content=excluded.content,files=excluded.files,published=excluded.published,
 updated_at=CASE WHEN content=excluded.content AND files=excluded.files AND published=excluded.published THEN updated_at ELSE max(excluded.updated_at,updated_at+1) END`

// hostedOvertaken refuses the save sk when it would replace a version its writer has not seen, or put its words on
// machines when they were shown the skill as off them. A save of what is held already is one sent again because its
// answer was lost.
func hostedOvertaken(held, sk HostedSkill) error {
	switch {
	case held.Content == sk.Content && held.Published == sk.Published && maps.EqualFunc(held.Files, sk.Files, bytes.Equal):
		return nil
	case sk.New:
		return ErrHostedNameTaken
	case sk.UpdatedAt != 0 && (sk.UpdatedAt != held.UpdatedAt || sk.Status == SkillArchived && held.Status != SkillArchived):
		return ErrHostedChanged
	}
	return nil
}

// SaveHostedSkill writes the skill, a draft or public. Only a public one needs
// a publishing username.
func (s *Store) SaveHostedSkill(userID int64, sk HostedSkill) (HostedSkill, error) {
	if err := ValidateHostedSkill(&sk); err != nil {
		return sk, err
	}
	if sk.Published {
		username, err := s.PublishingUsername(userID)
		if err != nil {
			return sk, err
		}
		if username == "" {
			return sk, ErrPublishUsername
		}
	}
	files, err := json.Marshal(sk.Files)
	if err != nil {
		return sk, err
	}
	at := now()
	saved := sk
	err = s.withTx(func(tx *sql.Tx) error {
		held, err := scanOwnHosted(tx.QueryRow(`SELECT `+ownHostedCols+` FROM hosted_skills h WHERE user_id=? AND slug=?`, userID, sk.Slug))
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if exists {
			live := true
			// Saving over a skill whose item was deleted but not yet purged is
			// writing that skill again: bring the item back, or the save would
			// land on a hidden row that purge removes later.
			if id, err := libraryAliasID(tx, userID, "hosted", sk.Slug); err == nil {
				it, err := skillStateItemTx(tx, userID, id)
				if err != nil {
					return err
				}
				if live = it.deletedAt == 0; !live {
					if sk.UpdatedAt != 0 {
						return ErrHostedChanged
					}
					if err = undeleteSkillItemTx(tx, userID, it); err != nil {
						return err
					}
					if sk.Status != "" {
						if err = setSkillStatusTx(tx, userID, it, sk.Status, time.Now()); err != nil {
							return err
						}
					}
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if live {
				if err := hostedOvertaken(held, sk); err != nil {
					return err
				}
			}
		} else if sk.UpdatedAt != 0 {
			return ErrHostedChanged
		} else {
			// A new written skill cannot take a name the library already has.
			own, err := libraryAliasID(tx, userID, "hosted", sk.Slug)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			taken, err := skillNameTakenTx(tx, userID, LibrarySkill, sk.Slug, own)
			if err != nil {
				return err
			}
			if taken {
				return ErrSkillNameTaken
			}
		}
		if _, err = tx.Exec(hostedUpsert, userID, sk.Slug, sk.Description, sk.Content, string(files), sk.Published, at, at); err != nil {
			return err
		}
		id, err := libraryAliasID(tx, userID, "hosted", sk.Slug)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !exists && sk.Status == SkillArchived {
			// Not a change of status, which would ask machines to remove a skill they never had: see writtenNeverOn.
			if _, err = tx.Exec(`UPDATE library_items SET status=? WHERE user_id=? AND id=?`, SkillArchived, userID, id); err != nil {
				return err
			}
		}
		if err = settleArchivedTx(tx, userID, id); err != nil {
			return err
		}
		// Read before anyone else can save, or the answer would be a version this writer has not seen.
		saved, err = scanOwnHosted(tx.QueryRow(`SELECT `+ownHostedCols+` FROM hosted_skills h WHERE user_id=? AND slug=?`, userID, sk.Slug))
		return err
	})
	if err != nil {
		return sk, err
	}
	// The author's saved bytes remain available even if this item's private
	// capture hits a limit. Keep its last complete revision and report locally.
	if _, captureErr := s.hostedPrivateSource(userID, saved); captureErr != nil {
		_, err = s.db.Exec(`UPDATE library_items SET problem=? WHERE user_id=? AND id=(SELECT item_id FROM library_aliases WHERE user_id=? AND kind='hosted' AND reference=?)`, captureErr.Error(), userID, userID, sk.Slug)
	}
	return saved, err
}

func (s *Store) DeleteHostedSkill(userID int64, slug, skillID string) error {
	return s.withTx(func(tx *sql.Tx) error {
		// Found before the row goes: the delete trigger retires its alias.
		var item skillStateItem
		if id, err := libraryAliasID(tx, userID, "hosted", slug); err == nil {
			if item, err = skillStateItemTx(tx, userID, id); err != nil {
				return err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		result, err := tx.Exec(`DELETE FROM hosted_skills WHERE user_id=? AND slug=?`, userID, slug)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		// The name goes on the removal list, as a delete from Skills puts it. An
		// item already deleted from there is on it.
		if item.id != "" && item.deletedAt == 0 {
			if err = deleteSkillItemTx(tx, userID, item, time.Now()); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM hosted_sync_sources WHERE user_id=? AND slug=?`, userID, slug); err != nil {
			return err
		}
		if skillID != "" {
			if _, err := tx.Exec(`UPDATE skills SET hidden=1 WHERE id=?`, skillID); err != nil {
				return err
			}
		}
		// The row may have been made under another address of this server.
		_, err = tx.Exec(`UPDATE skills SET hidden=1 WHERE `+ownHostedRow, slug, userID)
		return err
	})
}

// ownHostedRow matches the catalogue rows of one person's written skill under
// every address this server was reached by: a hosted row's source is
// <host>/<username>. Its arguments are the slug and the user id.
const ownHostedRow = `source_type='hosted' AND slug=? AND substr(source,instr(source,'/')+1)=(SELECT username FROM publishers WHERE user_id=?)`

// HideHostedSkill hides the shelf projection of a person's written skill,
// whichever address of this server it was published from.
func (s *Store) HideHostedSkill(userID int64, slug string) error {
	_, err := s.db.Exec(`UPDATE skills SET hidden=1 WHERE `+ownHostedRow, slug, userID)
	return err
}

// HostedSkillRefs lists the catalogue rows of a person's written skill, one
// per address it was published from: the visible ones first, then the newest.
func (s *Store) HostedSkillRefs(userID int64, slug string) ([]ref.Ref, error) {
	rows, err := s.db.Query(`SELECT id,source,slug,source_type,url FROM skills WHERE `+ownHostedRow+` ORDER BY hidden,updated_at DESC,id`, slug, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []ref.Ref
	for rows.Next() {
		var r ref.Ref
		if err := rows.Scan(&r.ID, &r.Source, &r.Slug, &r.SourceType, &r.URL); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}

// MoveHostedSkillRef gives the catalogue row oldRef the address newRef, with
// its tags, notes and list membership. It must not be used when newRef has a
// row already.
func (s *Store) MoveHostedSkillRef(oldRef, newRef ref.Ref) error {
	return s.withTx(func(tx *sql.Tx) error { return moveHostedReferencesTx(tx, oldRef, newRef) })
}

// SetHostedSkillVisible shows or hides the shelf projection of a written skill.
// The row keeps its tags, notes and list membership while a draft or after delete.
func (s *Store) SetHostedSkillVisible(id string, visible bool) error {
	hidden := 1
	if visible {
		hidden = 0
	}
	_, err := s.db.Exec(`UPDATE skills SET hidden=? WHERE id=?`, hidden, id)
	return err
}

// ErrHostedNotWritten refuses a Write a skill change to the public page of a
// library skill the person did not write there.
var ErrHostedNotWritten = errors.New("You didn't write this skill here: it came into your library from elsewhere. Archive or delete it from Skills, and publish or unpublish it there.")

// HostedSkillNotWritten says whether slug is the public page of a library
// skill the person did not write in Write a skill.
func (s *Store) HostedSkillNotWritten(userID int64, slug string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id WHERE a.user_id=? AND a.kind='hosted' AND a.reference=? AND i.origin<>'written' AND i.deleted_at=0`, userID, slug).Scan(&n)
	return n > 0, err
}

func (s *Store) HostedSkillExists(userID int64, slug string) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM hosted_skills WHERE user_id=? AND slug=?`, userID, slug).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

var hostedNameLine = regexp.MustCompile(`(?m)^name\s*:.*$`)

func renameHostedContent(content, name string) string {
	md := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(md, "---\n") {
		return md
	}
	end := strings.Index(md[4:], "\n---\n")
	if end < 0 {
		return md
	}
	header := md[4 : 4+end]
	if hostedNameLine.MatchString(header) {
		header = hostedNameLine.ReplaceAllString(header, "name: "+name)
	} else {
		header = "name: " + name + "\n" + header
	}
	return "---\n" + header + "\n---\n" + md[4+end+5:]
}

// RenameHostedSkill changes a hosted skill's slug and keeps the frontmatter
// name in sync, so the bundle remains valid after the URL changes. oldRef and
// newRef are its public addresses, empty when the person has no username. base
// is the version the person saw, or 0 when their client did not say.
func (s *Store) RenameHostedSkill(userID int64, slug, newSlug string, oldRef, newRef ref.Ref, base int64) (HostedSkill, error) {
	if !ValidHostedName(newSlug) {
		return HostedSkill{}, errors.New("skill names must use lowercase letters, numbers and single hyphens (up to 64 characters)")
	}
	var renamed HostedSkill
	err := s.withTx(func(tx *sql.Tx) error {
		old, err := scanOwnHosted(tx.QueryRow(`SELECT `+ownHostedCols+` FROM hosted_skills h WHERE user_id=? AND slug=?`, userID, slug))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if base != 0 && base != old.UpdatedAt {
			return ErrHostedChanged
		}
		if slug == newSlug {
			renamed = old
			return nil
		}
		var one int
		err = tx.QueryRow(`SELECT 1 FROM hosted_skills WHERE user_id=? AND slug=?`, userID, newSlug).Scan(&one)
		if err == nil {
			return ErrHostedNameTaken
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		own, err := libraryAliasID(tx, userID, "hosted", slug)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		taken, err := skillNameTakenTx(tx, userID, LibrarySkill, newSlug, own)
		if err != nil {
			return err
		}
		if taken {
			return ErrSkillNameTaken
		}
		var oldItem skillStateItem
		if own != "" {
			if oldItem, err = skillStateItemTx(tx, userID, own); err != nil {
				return err
			}
			if oldItem.deletedAt != 0 {
				return ErrNotFound
			}
		}
		files, err := json.Marshal(old.Files)
		if err != nil {
			return err
		}
		content := renameHostedContent(old.Content, newSlug)
		at := max(now(), old.UpdatedAt+1)
		// A page from before versions names none here, and goes on with the one it had read: its words come next.
		version := at
		if base == 0 {
			version = old.UpdatedAt
		}
		// Move the logical identity before inserting the new display slug. The
		// insert trigger reuses it; deleting the old slug cannot retire it.
		if _, err := tx.Exec(`UPDATE library_aliases SET reference=? WHERE user_id=? AND kind='hosted' AND reference=?`, newSlug, userID, slug); err != nil {
			return err
		}
		// No machine has an Archived skill by its new name, so it is off from the start there: see writtenNeverOn.
		if _, err := tx.Exec(`UPDATE library_items SET name=?,updated_at=?,prev_status=CASE status WHEN 'archived' THEN '' ELSE prev_status END,status_at=CASE status WHEN 'archived' THEN 0 ELSE status_at END WHERE user_id=? AND id=(SELECT item_id FROM library_aliases WHERE user_id=? AND kind='hosted' AND reference=?)`, newSlug, at, userID, userID, newSlug); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO hosted_skills(user_id,slug,description,content,files,published,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`,
			userID, newSlug, old.Description, content, string(files), old.Published, old.CreatedAt, version); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM hosted_skills WHERE user_id=? AND slug=?`, userID, slug); err != nil {
			return err
		}
		// A private bundle's name is immutable, so the renamed skill binds to a
		// fresh bundle on its next sync; the old slug's binding is dropped here.
		if _, err := tx.Exec(`DELETE FROM hosted_sync_sources WHERE user_id=? AND slug=?`, userID, slug); err != nil {
			return err
		}
		if err := moveHostedReferencesTx(tx, oldRef, newRef); err != nil {
			return err
		}
		// The folder of the old name goes off every machine.
		if oldItem.id != "" {
			if err = addSkillRemovalTx(tx, userID, oldItem, "deleted", at); err != nil {
				return err
			}
		}
		renamed = HostedSkill{Slug: newSlug, Description: old.Description, Content: content, Files: old.Files, Published: old.Published, CreatedAt: old.CreatedAt, UpdatedAt: version, Status: old.Status, ItemID: old.ItemID}
		return nil
	})
	if err != nil || slug == newSlug {
		return renamed, err
	}
	// Bind the renamed skill to its private copy now, as a save does, so
	// machines are told the renamed files at once and not at the next listing.
	if _, captureErr := s.hostedPrivateSource(userID, renamed); captureErr != nil {
		_, err = s.db.Exec(`UPDATE library_items SET problem=? WHERE user_id=? AND id=(SELECT item_id FROM library_aliases WHERE user_id=? AND kind='hosted' AND reference=?)`, captureErr.Error(), userID, userID, newSlug)
	}
	return renamed, err
}

func moveHostedReferencesTx(tx *sql.Tx, oldRef, newRef ref.Ref) error {
	notHosted := oldRef.SourceType != "hosted" || newRef.SourceType != "hosted"
	if notHosted || oldRef.ID == newRef.ID {
		return nil
	}
	if _, err := tx.Exec(`UPDATE library_aliases SET reference=? WHERE kind='shelf' AND reference=?`, newRef.ID, oldRef.ID); err != nil {
		return err
	}
	var one int
	err := tx.QueryRow(`SELECT 1 FROM skills WHERE id=?`, oldRef.ID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO skills(`+cols+`,hidden)
			SELECT ?,?,?,?,?,?,description,notes,installs,installs_week,trend,liked,bookmarked,used,created_at,?,hidden
			FROM skills WHERE id=?
			ON CONFLICT(id) DO UPDATE SET source=excluded.source, slug=excluded.slug, source_type=excluded.source_type, url=excluded.url, hidden=excluded.hidden`,
		newRef.ID, newRef.Source, newRef.Slug, newRef.SourceType, newRef.URL, newRef.Slug, now(), oldRef.ID); err != nil {
		return err
	}
	for _, stmt := range []string{
		`INSERT OR IGNORE INTO shelf(user_id,skill_id,liked,notes,created_at,updated_at)
			SELECT user_id,?,liked,notes,created_at,updated_at FROM shelf WHERE skill_id=?`,
		`INSERT OR IGNORE INTO skill_tags(user_id,skill_id,tag_id,source,hidden)
			SELECT user_id,?,tag_id,source,hidden FROM skill_tags WHERE skill_id=?`,
		`INSERT OR IGNORE INTO skill_envs(skill_id,env_id,installed_at,last_seen,source_path)
			SELECT ?,env_id,installed_at,last_seen,source_path FROM skill_envs WHERE skill_id=?`,
		`INSERT OR IGNORE INTO list_skills(list_id,skill_id,note,added_by,position,added_at)
			SELECT list_id,?,note,added_by,position,added_at FROM list_skills WHERE skill_id=?`,
		`INSERT OR IGNORE INTO topic_skills(tag_id,skill_id)
			SELECT tag_id,? FROM topic_skills WHERE skill_id=?`,
	} {
		if _, err := tx.Exec(stmt, newRef.ID, oldRef.ID); err != nil {
			return err
		}
	}
	for _, table := range []string{`shelf`, `skill_tags`, `skill_envs`, `list_skills`, `topic_skills`} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE skill_id=?`, oldRef.ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE events SET skill_id=? WHERE skill_id=?`, newRef.ID, oldRef.ID); err != nil {
		return err
	}
	_, err = tx.Exec(`DELETE FROM skills WHERE id=?`, oldRef.ID)
	return err
}

func (s *Store) PublishedHostedSkill(username, slug string) (HostedSkill, error) {
	sk, err := scanHosted(s.db.QueryRow(`SELECT h.slug,h.description,h.content,h.files,h.published,h.created_at,h.updated_at FROM hosted_skills h JOIN publishers p ON p.user_id=h.user_id JOIN users u ON u.id=p.user_id WHERE p.username=? AND h.slug=? AND h.published=1 AND u.disabled_at=0 AND `+hostedNotDeleted, username, slug))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return sk, err
}

// HostedSummary is a published skill without its bundle: what an agent-skills index says of it.
type HostedSummary struct {
	Slug        string
	Description string
	// Files is SKILL.md and each supporting file by name, sorted, as an index lists them. It is nil unless asked for.
	Files []string
}

// PublishedHostedSummary is PublishedHostedSkill without the bytes: no content and no file is read into Go. With
// withFiles the supporting files are named, by SQLite itself reading the names out of the stored bundle; without it
// the bundle is not read at all. The skill is found as PublishedHostedSkill finds it, so the two never disagree.
func (s *Store) PublishedHostedSummary(username, slug string, withFiles bool) (HostedSummary, error) {
	var sum HostedSummary
	var names string
	err := s.db.QueryRow(`SELECT h.slug,h.description,CASE WHEN ? THEN (SELECT json_group_array(j.key) FROM json_each(h.files) j WHERE json_type(h.files)='object') ELSE '[]' END FROM hosted_skills h JOIN publishers p ON p.user_id=h.user_id JOIN users u ON u.id=p.user_id WHERE p.username=? AND h.slug=? AND h.published=1 AND u.disabled_at=0 AND `+hostedNotDeleted, withFiles, username, slug).Scan(&sum.Slug, &sum.Description, &names)
	if errors.Is(err, sql.ErrNoRows) {
		return sum, ErrNotFound
	}
	if err != nil {
		return sum, err
	}
	if withFiles {
		var supporting []string
		if err := json.Unmarshal([]byte(names), &supporting); err != nil {
			return sum, err
		}
		sum.Files = indexFiles(supporting)
	}
	return sum, nil
}

// indexFiles is what an agent-skills index lists for a skill: SKILL.md and each supporting file, sorted.
func indexFiles(supporting []string) []string {
	files := append([]string{"SKILL.md"}, supporting...)
	sort.Strings(files)
	return files
}

// IndexFiles is the files an agent-skills index lists for the skill.
func (sk HostedSkill) IndexFiles() []string {
	supporting := make([]string, 0, len(sk.Files))
	for name := range sk.Files {
		supporting = append(supporting, name)
	}
	return indexFiles(supporting)
}

// PublishedHostedSkillRef is the public address of a published skill.
type PublishedHostedSkillRef struct {
	Username  string
	Slug      string
	UpdatedAt int64
}

// PublishedHostedSkills lists the public skill pages, newest first. Disabled authors are left out, as their pages are.
func (s *Store) PublishedHostedSkills() ([]PublishedHostedSkillRef, error) {
	rows, err := s.db.Query(`SELECT p.username,h.slug,h.updated_at FROM hosted_skills h JOIN publishers p ON p.user_id=h.user_id JOIN users u ON u.id=p.user_id WHERE h.published=1 AND u.disabled_at=0 AND ` + hostedNotDeleted + ` ORDER BY h.updated_at DESC,h.slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []PublishedHostedSkillRef{}
	for rows.Next() {
		var r PublishedHostedSkillRef
		if err := rows.Scan(&r.Username, &r.Slug, &r.UpdatedAt); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}
