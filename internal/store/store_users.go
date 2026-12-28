package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
)

const canonicalShelfJoin = ` LEFT JOIN library_aliases la INDEXED BY library_shelf_projection ON la.user_id=sh.user_id AND la.kind='shelf' AND la.reference=sh.skill_id LEFT JOIN library_items li INDEXED BY library_item_projection ON li.user_id=la.user_id AND li.id=la.item_id `
const canonicalShelfColumn = `,COALESCE(li.id||':'||li.status,'')`

// shelfCols reads a shelf row as a Skill. A shelf row has no In use or To
// test flags: its status is its library item's, Active or Archived.
const shelfCols = `s.id,s.source,s.slug,s.source_type,s.url,s.name,s.description,sh.notes,s.installs,s.installs_week,s.trend,sh.liked,0,0,sh.created_at,sh.updated_at`

func hasColumn(db *sql.DB, table, name string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var col, typ string
		var def sql.NullString
		if err := rows.Scan(&cid, &col, &typ, &notnull, &def, &pk); err != nil {
			return false, err
		}
		if col == name {
			return true, nil
		}
	}
	return false, rows.Err()
}

func migrateMultiUser(db *sql.DB) error {
	add := func(table, ddl string) error {
		ok, err := hasColumn(db, table, strings.Fields(ddl)[0])
		if err != nil || ok {
			return err
		}
		_, err = db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + ddl)
		return err
	}
	if err := add("environments", "user_id INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := add("environments", "project TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := add("events", "user_id INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	ok, err := hasColumn(db, "skill_tags", "user_id")
	if err != nil {
		return err
	}
	if !ok {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, stmt := range []string{
			`CREATE TABLE skill_tags_v2 (
				user_id INTEGER NOT NULL DEFAULT 0,
				skill_id TEXT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
				tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
				source TEXT NOT NULL DEFAULT 'user', hidden INTEGER NOT NULL DEFAULT 0,
				PRIMARY KEY (user_id, skill_id, tag_id))`,
			`INSERT INTO skill_tags_v2(user_id,skill_id,tag_id,source,hidden) SELECT 0,skill_id,tag_id,source,hidden FROM skill_tags`,
			`DROP TABLE skill_tags`,
			`ALTER TABLE skill_tags_v2 RENAME TO skill_tags`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	// A database made after skills-engine-drop-v1 has no ignore list.
	var ignoredList int
	if err = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='ignored'`).Scan(&ignoredList); err != nil {
		return err
	}
	ok, err = hasColumn(db, "ignored", "user_id")
	if err != nil {
		return err
	}
	if ignoredList > 0 && !ok {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, stmt := range []string{
			`CREATE TABLE ignored_v2 (
				user_id INTEGER NOT NULL DEFAULT 0, id TEXT NOT NULL, name TEXT NOT NULL DEFAULT '',
				reason TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL, PRIMARY KEY (user_id, id))`,
			`INSERT INTO ignored_v2(user_id,id,name,reason,at) SELECT 0,id,name,reason,at FROM ignored`,
			`DROP TABLE ignored`,
			`ALTER TABLE ignored_v2 RENAME TO ignored`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	for _, idx := range []string{
		`CREATE INDEX IF NOT EXISTS idx_skill_tags_tag ON skill_tags(tag_id)`,
		`CREATE INDEX IF NOT EXISTS idx_skill_tags_user ON skill_tags(user_id, skill_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_user ON events(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_environments_user ON environments(user_id)`,
	} {
		if _, err := db.Exec(idx); err != nil {
			return err
		}
	}
	if ignoredList > 0 {
		if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_ignored_user ON ignored(user_id)`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) OwnerUser() (User, bool, error) {
	return s.scanUser(s.db.QueryRow(`SELECT id,email,name,role,password_hash,created_at,disabled_at FROM users WHERE role='owner' ORDER BY id LIMIT 1`))
}

// DefaultOwner returns the owner account, creating a local one when the instance has no accounts.
func (s *Store) DefaultOwner() (int64, error) {
	u, ok, err := s.OwnerUser()
	if err != nil {
		return 0, err
	}
	if ok {
		if err := s.MigrateToOwner(u.ID); err != nil {
			return 0, err
		}
		return u.ID, nil
	}
	u, err = s.CreateUser("local@reet.invalid", "Local owner", "owner", "")
	if errors.Is(err, ErrUserExists) {
		u, _, err = s.UserByEmail("local@reet.invalid")
	}
	if err != nil {
		return 0, err
	}
	if err := s.MigrateToOwner(u.ID); err != nil {
		return 0, err
	}
	return u.ID, nil
}

func (s *Store) EnsureLocalOwner() (User, error) {
	id, err := s.DefaultOwner()
	if err != nil {
		return User{}, err
	}
	u, _, err := s.UserByID(id)
	return u, err
}

// MigrateToOwner copies legacy single-user state onto the first owner.
func (s *Store) MigrateToOwner(ownerID int64) error {
	if v, _ := s.GetSetting("shelf_migrated"); v == "1" {
		return nil
	}
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys=ON`); err != nil {
			return err
		}
		// These shelf rows cannot make a second item of a name: the
		// library_shelf_insert trigger joins the live item that has it.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO shelf(user_id,skill_id,liked,notes,created_at,updated_at)
			SELECT ?,id,liked,notes,created_at,updated_at FROM skills`, ownerID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO skill_tags(user_id,skill_id,tag_id,source,hidden)
			SELECT ?,skill_id,tag_id,source,hidden FROM skill_tags WHERE user_id=0`, ownerID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM skill_tags WHERE user_id=0`); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE events SET user_id=? WHERE user_id=0`, ownerID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE environments SET user_id=? WHERE user_id=0`, ownerID); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT id FROM environments WHERE user_id=?`, ownerID)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if !strings.HasPrefix(id, strconv.FormatInt(ownerID, 10)+"/") {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, oldID := range ids {
			newID := strconv.FormatInt(ownerID, 10) + "/" + oldID
			if _, err := tx.Exec(`UPDATE skill_envs SET env_id=? WHERE env_id=?`, newID, oldID); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE environments SET id=? WHERE id=?`, newID, oldID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO settings(key,value) VALUES('shelf_migrated','1')
			ON CONFLICT(key) DO UPDATE SET value='1'`)
		return err
	})
}

// attachMetaFor attaches tags and environments to skills read with
// canonicalShelfColumn, which already carry their library item and status.
func (s *Store) attachMetaFor(userID int64, skills []Skill) error {
	return s.attachMetaForMode(userID, skills, attachMode{})
}

// attachMode selects what attachMetaForMode loads and how.
type attachMode struct {
	// compact loads environment counts instead of environment rows.
	compact bool
	// library loads the canonical library item id and status.
	library bool
	// whole reports that the skills hold every visible shelf row of the user
	// (for example an unfiltered, unpaged listing).
	whole bool
}

// libraryStatusCode reads library_items.status as a small integer so a listing
// does not allocate a string per row for a value from a fixed set; the CHECK
// constraint on the column names exactly the values in libraryStatuses.
const libraryStatusCode = `CASE i.status WHEN 'active' THEN 1 WHEN 'archived' THEN 2 ELSE 0 END`

var libraryStatuses = [...]string{"", SkillActive, SkillArchived}

// attachMetaForMode loads tags, environments and (with mode.library) the
// canonical library item for skills, which all belong to userID. With
// mode.whole the per-user queries read the user's rows by range instead of
// probing an IN (...) list of every id. Both forms return a superset of the
// rows the skills need and rows for other skills are ignored through index, so
// the result is the same; whole only decides which form is cheaper.
func (s *Store) attachMetaForMode(userID int64, skills []Skill, mode attachMode) error {
	compact := mode.compact
	if len(skills) == 0 {
		return nil
	}
	index := make(map[string]int, len(skills))
	args := make([]any, 0, len(skills)+1)
	args = append(args, userID)
	for i := range skills {
		index[skills[i].ID] = i
		args = append(args, skills[i].ID)
	}
	forSkills := func(column string) (string, []any) {
		if mode.whole {
			return ``, args[:1]
		}
		return ` AND ` + column + ` IN (` + placeholders(len(skills)) + `)`, args
	}
	scope, scopeArgs := forSkills(`st.skill_id`)
	tagRows, err := s.readStmts.query(`SELECT st.skill_id,t.id,t.name,st.source
		FROM skill_tags st JOIN tags t ON t.id=st.tag_id
		WHERE st.user_id=? AND st.hidden=0`+scope+`
		ORDER BY lower(t.name)`, scopeArgs...)
	if err != nil {
		return err
	}
	var skillID string
	var tag Tag
	for tagRows.Next() {
		if err := tagRows.Scan(&skillID, &tag.ID, &tag.Name, &tag.Source); err != nil {
			tagRows.Close()
			return err
		}
		// The query returns only visible tags.
		tag.Hidden = false
		if i, ok := index[skillID]; ok {
			skills[i].Tags = append(skills[i].Tags, tag)
		}
	}
	if err := tagRows.Err(); err != nil {
		tagRows.Close()
		return err
	}
	tagRows.Close()
	if mode.library {
		scope, scopeArgs = forSkills(`a.reference`)
		libraryRows, err := s.readStmts.query(`SELECT a.reference,i.id,`+libraryStatusCode+` FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id WHERE a.user_id=? AND a.kind='shelf'`+scope, scopeArgs...)
		if err != nil {
			return err
		}
		for libraryRows.Next() {
			var reference, id string
			var status int
			if err = libraryRows.Scan(&reference, &id, &status); err != nil {
				break
			}
			if i, ok := index[reference]; ok {
				skills[i].LibraryItemID = id
				if status > 0 && status < len(libraryStatuses) {
					skills[i].Status = libraryStatuses[status]
				}
			}
		}
		if err == nil {
			err = libraryRows.Err()
		}
		libraryRows.Close()
		if err != nil {
			return err
		}
	}
	scope, scopeArgs = forSkills(`se.skill_id`)
	if compact {
		envRows, err := s.readStmts.query(`SELECT se.skill_id,COUNT(*) FROM skill_envs se JOIN environments e ON e.id=se.env_id
			WHERE e.user_id=?`+scope+`
			GROUP BY se.skill_id`, scopeArgs...)
		if err != nil {
			return err
		}
		defer envRows.Close()
		for envRows.Next() {
			var skillID string
			var count int
			if err := envRows.Scan(&skillID, &count); err != nil {
				return err
			}
			if i, ok := index[skillID]; ok {
				skills[i].EnvironmentCount = count
			}
		}
		return envRows.Err()
	}
	envRows, err := s.readStmts.query(`SELECT se.skill_id,e.id,e.name,e.kind,e.agent,e.host,e.path,e.project,
		e.first_seen,se.last_seen,se.source_path
		FROM skill_envs se JOIN environments e ON e.id=se.env_id
		WHERE e.user_id=?`+scope+`
		ORDER BY lower(e.name)`, scopeArgs...)
	if err != nil {
		return err
	}
	defer envRows.Close()
	for envRows.Next() {
		var skillID string
		var env Environment
		if err := envRows.Scan(&skillID, &env.ID, &env.Name, &env.Kind, &env.Agent, &env.Host, &env.Path,
			&env.Project, &env.FirstSeen, &env.LastSeen, &env.SourcePath); err != nil {
			return err
		}
		if i, ok := index[skillID]; ok {
			skills[i].Environments = append(skills[i].Environments, env)
		}
	}
	if err := envRows.Err(); err != nil {
		return err
	}
	for i := range skills {
		skills[i].EnvironmentCount = len(skills[i].Environments)
	}
	return s.attachListsFor(userID, skills)
}

func (s *Store) attachHiddenTagsFor(userID int64, skills []Skill) error {
	index := make(map[string]int, len(skills))
	for i := range skills {
		index[skills[i].ID] = i
	}
	rows, err := s.db.Query(`SELECT st.skill_id,t.id,t.name,st.source
		FROM skill_tags st JOIN tags t ON t.id=st.tag_id
		WHERE st.user_id=? AND st.hidden=1 ORDER BY lower(t.name)`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var skillID string
		var tag Tag
		if err := rows.Scan(&skillID, &tag.ID, &tag.Name, &tag.Source); err != nil {
			return err
		}
		tag.Hidden = true
		if i, ok := index[skillID]; ok {
			skills[i].HiddenTags = append(skills[i].HiddenTags, tag)
		}
	}
	return rows.Err()
}

// InstalledSkillsFor returns every skill the account's environments report on
// host, whatever the library shows. It is the machine inventory read through
// skill_envs, the same rows the installer uses to decide a skill is already
// there, so the session catalogue and the installer cannot disagree. A private
// draft installed on a machine is hidden from the library (skills.hidden) but
// is still installed, so hidden rows are included here; ListFor keeps hiding
// them.
func (s *Store) InstalledSkillsFor(userID int64, host string) ([]Skill, error) {
	rows, err := s.readStmts.query(`SELECT `+shelfCols+` FROM skills s JOIN shelf sh ON sh.skill_id=s.id AND sh.user_id=?
		WHERE s.id IN (SELECT se.skill_id FROM skill_envs se JOIN environments e ON e.id=se.env_id
			WHERE e.user_id=? AND e.host=? COLLATE NOCASE)
		AND NOT EXISTS (SELECT 1 FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id
			WHERE a.user_id=sh.user_id AND a.kind='shelf' AND a.reference=s.id AND i.deleted_at<>0)
		ORDER BY lower(s.name),s.id`, userID, userID, host)
	if err != nil {
		return nil, err
	}
	out := []Skill{}
	reader := newSkillRowScanner(false)
	for rows.Next() {
		skill, err := reader.scan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, skill)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := s.attachMetaForMode(userID, out, attachMode{library: true}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) GetFor(userID int64, id string) (Skill, bool, error) {
	k, err := scan(s.db.QueryRow(`SELECT `+shelfCols+canonicalShelfColumn+` FROM skills s JOIN shelf sh ON sh.skill_id=s.id`+canonicalShelfJoin+` WHERE sh.user_id=? AND s.id=?`, userID, id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return Skill{}, false, nil
	}
	if err != nil {
		return Skill{}, false, err
	}
	one := []Skill{k}
	if err := s.attachMetaFor(userID, one); err != nil {
		return Skill{}, false, err
	}
	return one[0], true, nil
}

// liveShelfRow keeps out shelf rows whose library skill is deleted, and
// archivedShelfRows are the shelf rows whose skill is Archived. Each takes
// the user's id. Both are subqueries SQLite reads once per listing, not once
// per row, starting from library_item_state: deleted and Archived skills are
// few, and a listing reads every shelf row of the account.
const (
	liveShelfRow      = ` AND sh.skill_id NOT IN (SELECT a.reference FROM library_items i INDEXED BY library_item_state JOIN library_aliases a ON a.user_id=i.user_id AND a.item_id=i.id AND a.kind='shelf' WHERE i.user_id=? AND i.deleted_at>0)`
	archivedShelfRows = `(SELECT a.reference FROM library_items i INDEXED BY library_item_state JOIN library_aliases a ON a.user_id=i.user_id AND a.item_id=i.id AND a.kind='shelf' WHERE i.user_id=? AND i.deleted_at=0 AND i.status='archived')`
)

// shelfRowActive says a shelf row's skill is in use: its library skill is
// Active and not deleted. A row with no library item yet reads as Active, as
// the item it gets starts.
const shelfRowActive = `NOT EXISTS(SELECT 1 FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id WHERE a.user_id=sh.user_id AND a.kind='shelf' AND a.reference=sh.skill_id AND (i.status<>'active' OR i.deleted_at<>0))`

// LibraryCounts counts a listing's skills over the whole library, whatever
// the filter: all of them, the liked ones, and how many are Active and
// Archived.
type LibraryCounts struct {
	All      int `json:"all"`
	Liked    int `json:"liked"`
	Active   int `json:"active"`
	Archived int `json:"archived"`
}

// Add counts more skills, such as the library skills no shelf row stands for.
func (c *LibraryCounts) Add(skills []Skill) {
	for _, sk := range skills {
		c.All++
		if sk.Liked {
			c.Liked++
		}
		switch sk.Status {
		case SkillActive:
			c.Active++
		case SkillArchived:
			c.Archived++
		}
	}
}

func (s *Store) ListFor(userID int64, f Filter) ([]Skill, LibraryCounts, error) {
	if f.Machine != "" {
		host, err := s.ResolveMachineHostFor(userID, f.Machine)
		if err != nil {
			return nil, LibraryCounts{}, err
		}
		f.Machine = host
	}
	// A shelf row whose library skill was deleted is gone from the listing
	// until Undo brings the skill back; the purge removes the row later.
	canonical := liveShelfRow
	canonicalArgs := []any{userID}
	if f.Canonical {
		canonical += ` AND NOT ((s.source='' OR s.source_type='local') AND EXISTS (SELECT 1 FROM skills linked JOIN shelf ls ON ls.skill_id=linked.id AND ls.user_id=sh.user_id WHERE linked.slug=s.slug AND linked.source<>'' AND linked.source_type<>'local' AND linked.hidden=0))`
	}
	var c LibraryCounts
	// A shelf row whose skill has no library item yet reads as Active, as
	// the item it gets starts.
	if err := s.readStmts.queryRow(`SELECT COUNT(*),COALESCE(SUM(sh.liked),0),COALESCE(SUM(sh.skill_id IN `+archivedShelfRows+`),0)
		FROM shelf sh JOIN skills s ON s.id=sh.skill_id WHERE sh.user_id=? AND s.hidden=0`+canonical, append([]any{userID, userID}, canonicalArgs...)...).Scan(&c.All, &c.Liked, &c.Archived); err != nil {
		return nil, c, err
	}
	c.Active = c.All - c.Archived
	// An unpaged list attaches the canonical item and status after its rows are
	// read (attachMode.library), by user range when it is the whole library:
	// a join is evaluated for every matching row and costs more than one range
	// read. A page selects its rows first and joins the metadata for those only.
	paged := f.Limit > 0 || f.Offset > 0
	q := `SELECT ` + shelfCols + ` FROM skills s JOIN shelf sh ON sh.skill_id=s.id WHERE sh.user_id=? AND s.hidden=0` + canonical
	args := append([]any{userID}, canonicalArgs...)
	// The old tabs: In use reads as Active, and nothing is To test any more.
	switch f.Tab {
	case "liked":
		q += ` AND sh.liked=1`
	case "used":
		q += ` AND sh.skill_id NOT IN ` + archivedShelfRows
		args = append(args, userID)
	case "bookmarked":
		q += ` AND 0`
	}
	// The old stages read as the new statuses: In use as Active, Parked as
	// Archived. Nothing is To test or Disabled any more.
	switch f.Stage {
	case "active", "use":
		q += ` AND sh.skill_id NOT IN ` + archivedShelfRows
		args = append(args, userID)
	case "archived", "shelf":
		q += ` AND sh.skill_id IN ` + archivedShelfRows
		args = append(args, userID)
	case "try", "disabled":
		q += ` AND 0`
	}
	for _, id := range f.Tags {
		q += ` AND EXISTS (SELECT 1 FROM skill_tags st WHERE st.user_id=? AND st.skill_id=sh.skill_id AND st.tag_id=? AND st.hidden=0)`
		args = append(args, userID, id)
	}
	term, tagNames := splitQuery(f.Query)
	for _, name := range tagNames {
		q += ` AND EXISTS (SELECT 1 FROM skill_tags st JOIN tags t ON t.id=st.tag_id
			WHERE st.user_id=? AND st.skill_id=sh.skill_id AND st.hidden=0 AND lower(t.name)=?)`
		args = append(args, userID, name)
	}
	if f.Env != "" {
		q += ` AND EXISTS (SELECT 1 FROM skill_envs se JOIN environments e ON e.id=se.env_id
			WHERE se.skill_id=sh.skill_id AND e.user_id=? AND e.id=?)`
		args = append(args, userID, f.Env)
	}
	if f.Machine != "" {
		q += ` AND EXISTS (SELECT 1 FROM skill_envs se JOIN environments e ON e.id=se.env_id WHERE se.skill_id=sh.skill_id AND e.user_id=? AND e.host=?)`
		args = append(args, userID, f.Machine)
	}
	if f.Only == "one-machine" {
		q += ` AND (SELECT COUNT(DISTINCT e.host) FROM skill_envs se JOIN environments e ON e.id=se.env_id
			WHERE se.skill_id=sh.skill_id AND e.user_id=?)=1`
		args = append(args, userID)
	}
	if f.SourceType != "" {
		q += ` AND s.source_type=?`
		args = append(args, f.SourceType)
	}
	if f.Untagged {
		q += ` AND NOT EXISTS (SELECT 1 FROM skill_tags st WHERE st.user_id=? AND st.skill_id=sh.skill_id AND st.hidden=0)`
		args = append(args, userID)
	}
	if term != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(term)) + "%"
		q += ` AND (lower(s.name) LIKE ? ESCAPE '\' OR lower(s.id) LIKE ? ESCAPE '\' OR lower(s.description) LIKE ? ESCAPE '\' OR lower(sh.notes) LIKE ? ESCAPE '\')`
		args = append(args, like, like, like, like)
	}
	switch f.Sort {
	case "name":
		q += ` ORDER BY lower(s.name) ASC`
	case "installs":
		q += ` ORDER BY s.installs DESC, lower(s.name) ASC`
	default:
		q += ` ORDER BY sh.updated_at DESC, sh.created_at DESC`
	}
	if f.Limit > 0 || f.Offset > 0 {
		limit := f.Limit
		if limit <= 0 {
			limit = -1
		}
		q += ` LIMIT ? OFFSET ?`
		args = append(args, limit, f.Offset)
	}
	if paged {
		// Select the requested page before looking up canonical metadata.
		// Joining first makes SQLite probe the entire shelf before LIMIT.
		q = `WITH selected AS MATERIALIZED (` + q + `) SELECT selected.*` + canonicalShelfColumn + ` FROM selected LEFT JOIN library_aliases la INDEXED BY library_shelf_projection ON la.user_id=? AND la.kind='shelf' AND la.reference=selected.id LEFT JOIN library_items li INDEXED BY library_item_projection ON li.user_id=la.user_id AND li.id=la.item_id`
		args = append(args, userID)
		switch f.Sort {
		case "name":
			q += ` ORDER BY lower(selected.name) ASC`
		case "installs":
			q += ` ORDER BY selected.installs DESC,lower(selected.name) ASC`
		default:
			q += ` ORDER BY selected.updated_at DESC,selected.created_at DESC`
		}
	}
	rows, err := s.readStmts.query(q, args...)
	if err != nil {
		return nil, c, err
	}
	capHint := c.All
	if f.Limit > 0 && f.Limit < capHint {
		capHint = f.Limit
	}
	if capHint > 256 {
		capHint = 256
	}
	out := make([]Skill, 0, capHint)
	reader := newSkillRowScanner(paged)
	for rows.Next() {
		k, err := reader.scan(rows)
		if err != nil {
			rows.Close()
			return nil, c, err
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, c, err
	}
	rows.Close()
	// c.All counts the same rows as the unfiltered query, so a result of that
	// size is the user's whole visible library.
	if err := s.attachMetaForMode(userID, out, attachMode{compact: f.Compact, library: !paged, whole: len(out) == c.All}); err != nil {
		return nil, c, err
	}
	return out, c, nil
}

func (s *Store) UpsertFor(userID int64, r ref.Ref, f Patch) (Skill, error) {
	return s.upsertFor(userID, r.ID, r.Source, r.Slug, r.SourceType, r.URL, r.Slug, f)
}

// AddFor is UpsertFor for a person adding a skill: a skill they deleted that
// is still waiting to be purged comes back (see reviveShelfItemTx), where a
// machine's sighting through UpsertFor leaves it deleted.
func (s *Store) AddFor(userID int64, r ref.Ref, f Patch) (Skill, error) {
	return s.upsertForRevive(userID, r.ID, r.Source, r.Slug, r.SourceType, r.URL, r.Slug, f, true, "")
}

// AddWithStatusFor is AddFor with the library status the person chose,
// active or archived, applied in the same transaction. A skill new to the
// library, or brought back to it, starts with it and has no grace period; one
// the library has moves to it as Archive or Restore would.
func (s *Store) AddWithStatusFor(userID int64, r ref.Ref, f Patch, status string) (Skill, error) {
	if !validLibraryStatus(status) {
		return Skill{}, ErrPrivateSkillInvalid
	}
	return s.upsertForRevive(userID, r.ID, r.Source, r.Slug, r.SourceType, r.URL, r.Slug, f, true, status)
}

func (s *Store) UpsertLocalFor(userID int64, name string, f Patch) (Skill, error) {
	return s.upsertFor(userID, "local/"+name, "local", name, "local", "", name, f)
}

// upsertFor adds a skill to the shelf or switches on its flags. A pasted or
// linked source cannot take a name the library already has; a machine
// sighting (a local row) joins the skill of its name instead.
func (s *Store) upsertFor(userID int64, id, source, slug, typ, url, name string, f Patch) (Skill, error) {
	return s.upsertForRevive(userID, id, source, slug, typ, url, name, f, false, "")
}

func (s *Store) upsertForRevive(userID int64, id, source, slug, typ, url, name string, f Patch, revive bool, status string) (Skill, error) {
	t := now()
	notes := ""
	if f.Notes != nil {
		notes = *f.Notes
	}
	err := s.withTx(func(tx *sql.Tx) error {
		var existed int
		if err := tx.QueryRow(`SELECT count(*) FROM shelf WHERE user_id=? AND skill_id=?`, userID, id).Scan(&existed); err != nil {
			return err
		}
		if typ != "local" {
			if err := linkedSkillNameFree(tx, userID, id, slug); err != nil {
				return err
			}
		}
		_, aliasErr := libraryAliasID(tx, userID, "shelf", id)
		if aliasErr != nil && !errors.Is(aliasErr, sql.ErrNoRows) {
			return aliasErr
		}
		fresh := aliasErr != nil
		if _, err := tx.Exec(`INSERT INTO skills(`+cols+`) VALUES(?,?,?,?,?,?,'','',0,0,'',0,0,0,?,?)
		ON CONFLICT(id) DO NOTHING`, id, source, slug, typ, url, name, t, t); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO shelf(user_id,skill_id,liked,notes,created_at,updated_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,skill_id) DO UPDATE SET
			updated_at=CASE WHEN shelf.liked=0 AND excluded.liked=1 THEN excluded.updated_at ELSE shelf.updated_at END,
			liked=shelf.liked OR excluded.liked`,
			userID, id, b2i(f.Liked), notes, t, t); err != nil {
			return err
		}
		if f.Notes != nil {
			if _, err := tx.Exec(`UPDATE shelf SET notes=? WHERE user_id=? AND skill_id=?`, *f.Notes, userID, id); err != nil {
				return err
			}
		}
		if revive {
			revived, err := reviveShelfItemTx(tx, userID, id)
			if err != nil {
				return err
			}
			fresh = fresh || revived
		}
		if status != "" {
			item, err := libraryAliasID(tx, userID, "shelf", id)
			if err != nil {
				return err
			}
			it, err := skillStateItemTx(tx, userID, item)
			if err != nil {
				return err
			}
			if err = setSkillStatusTx(tx, userID, it, status, time.Now()); err != nil {
				return err
			}
			if fresh {
				// It was not in the library a moment ago, so machines keep no earlier status for the grace period.
				_, err = tx.Exec(`UPDATE library_items SET prev_status='' WHERE user_id=? AND id=?`, userID, item)
			}
			return err
		}
		// Marking a skill already on the shelf In use or To test makes it
		// Active. A new row keeps the status of the item it made or joined, so
		// a sighting of an Archived skill stays Archived.
		if existed > 0 && f.makesActive() {
			return shelfStageStatusTx(tx, userID, id, SkillActive, time.Now())
		}
		return nil
	})
	if err != nil {
		return Skill{}, err
	}
	_ = s.applyTopicsFor(userID, id)
	sk, _, err := s.GetFor(userID, id)
	return sk, err
}

func (s *Store) PatchFor(userID int64, id string, p Patch) (Skill, error) {
	var notes sql.NullString
	if p.Notes != nil {
		notes = sql.NullString{String: *p.Notes, Valid: true}
	}
	err := s.withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE shelf SET liked=COALESCE(?,liked), notes=COALESCE(?,notes), updated_at=?
		WHERE user_id=? AND skill_id=?`,
			nullBool(p.Liked), notes, now(), userID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if status := p.stageStatus(); status != "" {
			return shelfStageStatusTx(tx, userID, id, status, time.Now())
		}
		return nil
	})
	if err != nil {
		return Skill{}, err
	}
	k, _, err := s.GetFor(userID, id)
	return k, err
}

func (s *Store) removeShelfTx(tx *sql.Tx, userID int64, id string, keepCatalogue bool) error {
	if _, err := tx.Exec(`DELETE FROM shelf WHERE user_id=? AND skill_id=?`, userID, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM skill_tags WHERE user_id=? AND skill_id=?`, userID, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM skill_envs WHERE skill_id=? AND env_id IN (SELECT id FROM environments WHERE user_id=?)`, id, userID); err != nil {
		return err
	}
	if !keepCatalogue {
		_, err := tx.Exec(`DELETE FROM skills WHERE id=? AND NOT EXISTS (SELECT 1 FROM shelf WHERE skill_id=?)
			AND NOT EXISTS (SELECT 1 FROM list_skills WHERE skill_id=?)`, id, id, id)
		return err
	}
	return nil
}

func (s *Store) PatchManyFor(userID int64, ids []string, p Patch) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if p.Notes != nil {
		return 0, errors.New("bulk notes are not supported")
	}
	q := `UPDATE shelf SET liked=COALESCE(?,liked), updated_at=?
		WHERE user_id=? AND skill_id IN (` + placeholders(len(ids)) + `)`
	args := []any{nullBool(p.Liked), now(), userID}
	for _, id := range ids {
		args = append(args, id)
	}
	var n int64
	err := s.withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(q, args...)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		status := p.stageStatus()
		if err != nil || status == "" {
			return err
		}
		for _, id := range ids {
			if err = shelfStageStatusTx(tx, userID, id, status, time.Now()); err != nil {
				return err
			}
		}
		return nil
	})
	return int(n), err
}

// TagManyFor tags the skills of ids that are in the person's library and returns how many that was.
func (s *Store) TagManyFor(userID int64, ids []string, add []string, remove []int64) (int, error) {
	tagged := 0
	err := s.withTx(func(tx *sql.Tx) error {
		var addIDs []int64
		for _, name := range add {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			tagID, err := upsertTagTx(tx, name)
			if err != nil {
				return err
			}
			addIDs = append(addIDs, tagID)
		}
		for _, skillID := range ids {
			var mine bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM shelf WHERE user_id=? AND skill_id=?)`, userID, skillID).Scan(&mine); err != nil {
				return err
			}
			// A new tag goes only on a skill in the person's library; hiding one touches only rows that exist.
			if mine {
				tagged++
				for _, tagID := range addIDs {
					if _, err := tx.Exec(`INSERT INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(?,?,?,'user',0)
						ON CONFLICT(user_id,skill_id,tag_id) DO UPDATE SET source='user', hidden=0`, userID, skillID, tagID); err != nil {
						return err
					}
				}
			}
			for _, tagID := range remove {
				// Keep a tombstone even for user tags: a later topic sync must
				// not undo an explicit removal. Adding the tag clears hidden.
				if _, err := tx.Exec(`UPDATE skill_tags SET hidden=1 WHERE user_id=? AND skill_id=? AND tag_id=?`, userID, skillID, tagID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return tagged, err
}

func (s *Store) AddSkillTagsFor(userID int64, skillID string, names []string) error {
	return s.withTx(func(tx *sql.Tx) error {
		for _, name := range names {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			tagID, err := upsertTagTx(tx, name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(?,?,?,'user',0)
				ON CONFLICT(user_id,skill_id,tag_id) DO UPDATE SET source='user', hidden=0`, userID, skillID, tagID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) RemoveSkillTagFor(userID int64, skillID string, tagID int64) error {
	_, err := s.TagManyFor(userID, []string{skillID}, nil, []int64{tagID})
	return err
}

func (s *Store) ListTagsFor(userID int64) ([]Tag, error) {
	rows, err := s.db.Query(`SELECT t.id,t.name,COUNT(st.skill_id)
		FROM tags t LEFT JOIN skill_tags st ON st.tag_id=t.id AND st.user_id=? AND st.hidden=0
		GROUP BY t.id ORDER BY lower(t.name)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) applyTopicsFor(userID int64, id string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO skill_tags(user_id,skill_id,tag_id,source,hidden)
		SELECT ?,?,tag_id,'topic',0 FROM topic_skills WHERE skill_id=?`, userID, id, id)
	return err
}

func (s *Store) ReplaceTopicsForAll(topics []Topic) error {
	users, err := s.ListUsers()
	if err != nil {
		return err
	}
	return s.withTx(func(tx *sql.Tx) error {
		for _, topic := range topics {
			tagID, err := upsertTagTx(tx, topic.Name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM topic_skills WHERE tag_id=?`, tagID); err != nil {
				return err
			}
			for _, id := range topic.Skills {
				if _, err := tx.Exec(`INSERT OR IGNORE INTO topic_skills(tag_id,skill_id) VALUES(?,?)`, tagID, id); err != nil {
					return err
				}
			}
			for _, user := range users {
				if len(topic.Skills) == 0 {
					if _, err := tx.Exec(`DELETE FROM skill_tags WHERE user_id=? AND tag_id=? AND source='topic' AND hidden=0`, user.ID, tagID); err != nil {
						return err
					}
					continue
				}
				args := []any{user.ID, tagID, user.ID}
				for _, id := range topic.Skills {
					args = append(args, id)
				}
				if _, err := tx.Exec(`DELETE FROM skill_tags WHERE user_id=? AND tag_id=? AND source='topic' AND hidden=0 AND (
					skill_id NOT IN (`+placeholders(len(topic.Skills))+`) OR NOT EXISTS (
						SELECT 1 FROM shelf sh WHERE sh.user_id=? AND sh.skill_id=skill_tags.skill_id))`, args...); err != nil {
					return err
				}
				args = []any{user.ID, tagID, user.ID}
				for _, id := range topic.Skills {
					args = append(args, id)
				}
				if _, err := tx.Exec(`INSERT OR IGNORE INTO skill_tags(user_id,skill_id,tag_id,source,hidden)
					SELECT ?,sh.skill_id,?,'topic',0 FROM shelf sh WHERE sh.user_id=? AND sh.skill_id IN (`+placeholders(len(topic.Skills))+`)`, args...); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Store) ListEnvironmentsFor(userID int64) ([]Environment, error) {
	rows, err := s.db.Query(`SELECT e.id,e.name,e.kind,e.agent,e.host,e.path,e.project,e.first_seen,e.last_seen,COUNT(se.skill_id)
		FROM environments e LEFT JOIN skill_envs se ON se.env_id=e.id
		WHERE e.user_id=? GROUP BY e.id ORDER BY lower(e.name)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Environment{}
	for rows.Next() {
		var e Environment
		if err := rows.Scan(&e.ID, &e.Name, &e.Kind, &e.Agent, &e.Host, &e.Path, &e.Project, &e.FirstSeen, &e.LastSeen, &e.SkillCount); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func EnvironmentIDFor(userID int64, host, agent, project string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	agent = strings.ToLower(strings.TrimSpace(agent))
	id := strconv.FormatInt(userID, 10) + "/" + host + "/" + agent
	if project = strings.TrimSpace(project); project != "" {
		if strings.HasPrefix(project, "/") {
			sum := sha256.Sum256([]byte(project))
			id += "/project-" + hex.EncodeToString(sum[:])
		} else {
			id += "/" + strings.ToLower(strings.ReplaceAll(project, "/", "-"))
		}
	}
	return id
}

func (s *Store) RecordEnvironmentFor(userID int64, skillID, host, agent, project, path, sourcePath string) error {
	host, err := s.ResolveMachineHostFor(userID, host)
	if err != nil {
		return err
	}
	if strings.TrimSpace(host) == "" || strings.TrimSpace(agent) == "" {
		return nil
	}
	t := now()
	id := EnvironmentIDFor(userID, host, agent, project)
	if err := s.TouchEnvironmentFor(userID, host, agent, project, path); err != nil {
		return err
	}
	if sourcePath == "" {
		sourcePath = path
	}
	_, err = s.db.Exec(`INSERT INTO skill_envs(skill_id,env_id,installed_at,last_seen,source_path)
		VALUES(?,?,?,?,?)
		ON CONFLICT(skill_id,env_id) DO UPDATE SET last_seen=excluded.last_seen, source_path=excluded.source_path`,
		skillID, id, t, t, sourcePath)
	return err
}

func (s *Store) TouchEnvironmentFor(userID int64, host, agent, project, path string) error {
	host, err := s.ResolveMachineHostFor(userID, host)
	if err != nil {
		return err
	}
	if strings.TrimSpace(host) == "" || strings.TrimSpace(agent) == "" {
		return nil
	}
	t := now()
	id := EnvironmentIDFor(userID, host, agent, project)
	name := EnvironmentName(host, agent, project)
	kind := "machine"
	if strings.TrimSpace(project) != "" {
		kind = "project"
	}
	_, err = s.db.Exec(`INSERT INTO environments(id,user_id,name,kind,agent,host,path,project,first_seen,last_seen)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET last_seen=excluded.last_seen, name=excluded.name,
			path=CASE WHEN environments.path='' THEN excluded.path ELSE environments.path END`,
		id, userID, name, kind, agent, host, path, project, t, t)
	return err
}

func (s *Store) PruneEnvironmentFor(userID int64, envID string, keep []string) (int64, error) {
	var owner int64
	if err := s.db.QueryRow(`SELECT user_id FROM environments WHERE id=?`, envID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if owner != userID {
		return 0, nil
	}
	if len(keep) == 0 {
		res, err := s.db.Exec(`DELETE FROM skill_envs WHERE env_id=?`, envID)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	args := []any{envID}
	for _, id := range keep {
		args = append(args, id)
	}
	res, err := s.db.Exec(`DELETE FROM skill_envs WHERE env_id=? AND skill_id NOT IN (`+placeholders(len(keep))+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) AddEventFor(userID int64, source, action, skillID string, detail any) error {
	detailJSON := ""
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			detailJSON = string(b)
		}
	}
	_, err := s.db.Exec(`INSERT INTO events(at,user_id,actor,source,action,skill_id,detail) VALUES(?,?,?,?,?,?,?)`,
		now(), userID, "", source, action, skillID, detailJSON)
	return err
}

// AddEventOnceFor records an event unless the same user, action and detail
// already exist. The insert and check are one SQL statement, so a retried
// launch cannot write the audit row twice.
func (s *Store) AddEventOnceFor(userID int64, source, action, skillID string, detail any) error {
	detailJSON := ""
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		detailJSON = string(b)
	}
	_, err := s.db.Exec(`INSERT INTO events(at,user_id,actor,source,action,skill_id,detail)
		SELECT ?,?,?,?,?,?,? WHERE NOT EXISTS (
			SELECT 1 FROM events WHERE user_id=? AND action=? AND detail=?)`,
		now(), userID, "", source, action, skillID, detailJSON, userID, action, detailJSON)
	return err
}

// AddEventIDFor records an event like AddEventFor and returns its id, so the
// caller can later update the same row with UpdateEventDetailFor.
func (s *Store) AddEventIDFor(userID int64, source, action, skillID string, detail any) (int64, error) {
	detailJSON := ""
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return 0, err
		}
		detailJSON = string(b)
	}
	res, err := s.db.Exec(`INSERT INTO events(at,user_id,actor,source,action,skill_id,detail) VALUES(?,?,?,?,?,?,?)`,
		now(), userID, "", source, action, skillID, detailJSON)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateEventDetailFor replaces the detail of one of the user's events with
// the given action. It changes nothing when no such row exists (for example
// after events were pruned).
func (s *Store) UpdateEventDetailFor(userID, id int64, action string, detail any) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE events SET detail=? WHERE id=? AND user_id=? AND action=?`, string(b), id, userID, action)
	return err
}

func (s *Store) ListEventsFor(userID int64, limit int, skillID string) ([]Event, error) {
	return s.listEvents(`WHERE ev.user_id=?`, []any{userID}, limit, skillID)
}

func (s *Store) ListAllEvents(limit int, skillID string) ([]Event, error) {
	return s.listEvents(``, nil, limit, skillID)
}

func (s *Store) listEvents(where string, args []any, limit int, skillID string) ([]Event, error) {
	q := `SELECT ev.id,ev.at,ev.actor,ev.source,ev.action,ev.skill_id,COALESCE(s.name,''),ev.detail
		FROM events ev LEFT JOIN skills s ON s.id=ev.skill_id`
	var clauses []string
	if where != "" {
		clauses = append(clauses, strings.TrimPrefix(where, "WHERE "))
	}
	if skillID != "" {
		clauses = append(clauses, "ev.skill_id=?")
		args = append(args, skillID)
	}
	if len(clauses) > 0 {
		q += " WHERE " + strings.Join(clauses, " AND ")
	}
	q += ` ORDER BY ev.at DESC, ev.id DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var ev Event
		if err := rows.Scan(&ev.ID, &ev.At, &ev.Actor, &ev.Source, &ev.Action, &ev.SkillID, &ev.SkillName, &ev.Detail); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) ExportFor(userID int64, includeEvents bool) (Snapshot, error) {
	skills, _, err := s.ListFor(userID, Filter{})
	if err != nil {
		return Snapshot{}, err
	}
	if err := s.attachHiddenTagsFor(userID, skills); err != nil {
		return Snapshot{}, err
	}
	// The ignore list is gone: a skill on it became an Archived skill, which
	// the export lists with the rest.
	snap := Snapshot{Version: 2, ExportedAt: now(), Skills: skills}
	if includeEvents {
		events, err := s.ListEventsFor(userID, 0, "")
		if err != nil {
			return Snapshot{}, err
		}
		snap.Events = events
	}
	return snap, nil
}

func (s *Store) RestoreSnapshotFor(userID int64, snapshot Snapshot) (skipped []string, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		for _, k := range snapshot.Skills {
			if err := rederive(&k); err != nil {
				return err
			}
			// A second skill of a name the library already holds would make a twin item, so it is left out and
			// reported. A skill already on the shelf, or an alias of one, is let through: it is the same skill.
			if err := linkedSkillNameFree(tx, userID, k.ID, k.Slug); err != nil {
				if errors.Is(err, ErrSkillNameTaken) {
					skipped = append(skipped, k.ID)
					continue
				}
				return err
			}
			t := now()
			if k.CreatedAt == 0 {
				k.CreatedAt = t
			}
			if k.UpdatedAt == 0 {
				k.UpdatedAt = t
			}
			// The skills row is shared by every account, so a restore adds a missing one with its identity only, as
			// EnsureSkill does, and never rewrites one that is there. Name, description and counts come from the
			// metadata fetch, never from an uploaded snapshot another account would then see.
			if _, err := tx.Exec(`INSERT INTO skills(`+cols+`) VALUES(?,?,?,?,?,?,'','',0,0,'',0,0,0,?,?)
				ON CONFLICT(id) DO NOTHING`,
				k.ID, k.Source, k.Slug, k.SourceType, k.URL, k.Slug, k.CreatedAt, k.UpdatedAt); err != nil {
				return err
			}
			// An upsert, not INSERT OR REPLACE: a REPLACE outer statement makes
			// the shelf trigger's INSERT OR IGNOREs replace too, which would
			// rebind the row's library alias and reset its library item.
			if _, err := tx.Exec(`INSERT INTO shelf(user_id,skill_id,liked,notes,created_at,updated_at)
				VALUES(?,?,?,?,?,?) ON CONFLICT(user_id,skill_id) DO UPDATE SET liked=excluded.liked,notes=excluded.notes,created_at=excluded.created_at,updated_at=excluded.updated_at`,
				userID, k.ID, b2i(&k.Liked), k.Notes, k.CreatedAt, k.UpdatedAt); err != nil {
				return err
			}
			// Putting back a row the old Remove just took brings its skill
			// back too.
			if err := undeleteShelfItemTx(tx, userID, k.ID); err != nil {
				return err
			}
			// A backup keeps each skill's status. One written before that, or with a status reet does not know,
			// leaves the library's own status alone. The offset keeps the undo window from showing a restored
			// Archived skill as Active.
			if k.Status == SkillActive || k.Status == SkillArchived {
				if err := shelfStageStatusTx(tx, userID, k.ID, k.Status, time.Now().Add(-SkillGrace)); err != nil {
					return err
				}
			}
			for _, tag := range k.Tags {
				tagID, err := upsertTagTx(tx, tag.Name)
				if err != nil {
					return err
				}
				source := tag.Source
				if source == "" {
					source = "user"
				}
				if _, err := tx.Exec(`INSERT OR REPLACE INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(?,?,?,?,?)`,
					userID, k.ID, tagID, source, b2i(&tag.Hidden)); err != nil {
					return err
				}
				// topic_skills is every account's, so a snapshot never writes it: only the topic sync does.
			}
			for _, tag := range k.HiddenTags {
				tagID, err := upsertTagTx(tx, tag.Name)
				if err != nil {
					return err
				}
				source := tag.Source
				if source == "" {
					source = "topic"
				}
				if _, err := tx.Exec(`INSERT OR REPLACE INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(?,?,?,?,1)`,
					userID, k.ID, tagID, source); err != nil {
					return err
				}
			}
			for _, env := range k.Environments {
				if env.Host == "" || env.Agent == "" {
					continue
				}
				canonical, err := resolveMachineHost(tx, userID, env.Host)
				if err != nil {
					return err
				}
				if canonical != env.Host {
					env.Host = canonical
					env.Name = EnvironmentName(canonical, env.Agent, env.Project)
				}
				id := EnvironmentIDFor(userID, env.Host, env.Agent, env.Project)
				name := env.Name
				if name == "" {
					name = EnvironmentName(env.Host, env.Agent, env.Project)
				}
				kind := env.Kind
				if kind == "" {
					kind = "machine"
				}
				first, last := env.FirstSeen, env.LastSeen
				if first == 0 {
					first = t
				}
				if last == 0 {
					last = t
				}
				if _, err := tx.Exec(`INSERT INTO environments(id,user_id,name,kind,agent,host,path,project,first_seen,last_seen)
					VALUES(?,?,?,?,?,?,?,?,?,?)
					ON CONFLICT(id) DO UPDATE SET name=excluded.name, path=CASE WHEN environments.path='' THEN excluded.path ELSE environments.path END,
						last_seen=MAX(environments.last_seen,excluded.last_seen)`,
					id, userID, name, kind, env.Agent, env.Host, env.Path, env.Project, first, last); err != nil {
					return err
				}
				if _, err := tx.Exec(`INSERT INTO skill_envs(skill_id,env_id,installed_at,last_seen,source_path)
					VALUES(?,?,?,?,?)
					ON CONFLICT(skill_id,env_id) DO UPDATE SET last_seen=excluded.last_seen, source_path=excluded.source_path`,
					k.ID, id, first, last, env.SourcePath); err != nil {
					return err
				}
			}
		}
		// An older export's ignore list is not restored: the list is gone,
		// and Archived skills took its place.
		return nil
	})
	return skipped, err
}

// APIToken is a named personal credential; the secret itself is never stored.
type APIToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
}

func (s *Store) CreateAPIToken(userID int64, name, hash string) (APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "token"
	}
	t := now()
	res, err := s.db.Exec(`INSERT INTO api_tokens(user_id,name,hash,created_at) VALUES(?,?,?,?)`, userID, name, hash, t)
	if err != nil {
		return APIToken{}, err
	}
	id, _ := res.LastInsertId()
	return APIToken{ID: id, Name: name, CreatedAt: t}, nil
}

func (s *Store) ListAPITokens(userID int64) ([]APIToken, error) {
	rows, err := s.db.Query(`SELECT id,name,created_at,last_used_at FROM api_tokens
		WHERE user_id=? AND revoked_at=0 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIToken(userID, id int64) error {
	res, err := s.db.Exec(`UPDATE api_tokens SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at=0`, now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RevokeUserTokens revokes the account's API tokens and MCP connections. A
// revoked connection takes its OAuth access and refresh tokens with it.
func (s *Store) RevokeUserTokens(userID int64) error {
	return s.withTx(func(tx *sql.Tx) error { return revokeUserTokensTx(tx, userID) })
}

func revokeUserTokensTx(tx *sql.Tx, userID int64) error {
	for _, table := range []string{"api_tokens", "mcp_connections", "operator_tokens"} {
		if _, err := tx.Exec(`UPDATE `+table+` SET revoked_at=? WHERE user_id=? AND revoked_at=0`, now(), userID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) HasActiveAPITokens(userID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE revoked_at=0 AND (?=0 OR user_id=?)`, userID, userID).Scan(&n)
	return n > 0, err
}

// APITokenUser resolves a live API token on the read handle; last_used_at is
// written at most once a minute per token.
func (s *Store) APITokenUser(hash string, at int64) (User, bool, error) {
	var u User
	err := s.read.QueryRow(`SELECT u.id,u.email,u.name,u.role,u.password_hash,u.created_at,u.disabled_at
		FROM api_tokens t JOIN users u ON u.id=t.user_id
		WHERE t.hash=? AND t.revoked_at=0 AND u.disabled_at=0`, hash).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.CreatedAt, &u.DisabledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	if s.stamps.due("token:"+hash, stampEvery) {
		_, _ = s.db.Exec(`UPDATE api_tokens SET last_used_at=? WHERE hash=?`, at, hash)
	}
	return u, true, nil
}

// Invite is a one-time account invitation, stored hashed.
type Invite struct {
	Email     string `json:"email"`
	Role      string `json:"role"`
	ExpiresAt int64  `json:"expiresAt"`
}

// CreateInvite replaces any earlier invite for the address, so only the
// newest link, with the newest role, works.
func (s *Store) CreateInvite(hash, email, role string, createdBy, expiresAt int64) error {
	email = normalizeEmail(email)
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM invites WHERE email=?`, email); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO invites(token_hash,email,role,created_by,created_at,expires_at)
			VALUES(?,?,?,?,?,?)`, hash, email, role, createdBy, now(), expiresAt)
		return err
	})
}

// DeleteInvitesFor removes every invite addressed to email.
func (s *Store) DeleteInvitesFor(email string) error {
	_, err := s.db.Exec(`DELETE FROM invites WHERE email=?`, normalizeEmail(email))
	return err
}

func (s *Store) InviteByHash(hash string, at int64) (Invite, bool, error) {
	var i Invite
	err := s.db.QueryRow(`SELECT email,role,expires_at FROM invites WHERE token_hash=? AND expires_at>?`, hash, at).
		Scan(&i.Email, &i.Role, &i.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, false, nil
	}
	return i, err == nil, err
}

func (s *Store) PruneInvites(at int64) error {
	_, err := s.db.Exec(`DELETE FROM invites WHERE expires_at<=?`, at)
	return err
}

// UserMeta is a user plus the admin list's last-active and token counts.
type UserMeta struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	CreatedAt  int64  `json:"createdAt"`
	DisabledAt int64  `json:"disabledAt,omitempty"`
	LastActive int64  `json:"lastActive,omitempty"`
	Tokens     int    `json:"tokens"`
}

func (s *Store) ListUsersMeta() ([]UserMeta, error) {
	rows, err := s.db.Query(`SELECT u.id,u.email,u.name,u.role,u.created_at,u.disabled_at,
		COALESCE((SELECT MAX(s.last_seen) FROM sessions s WHERE s.user_id=u.id),0),
		(SELECT COUNT(*) FROM api_tokens t WHERE t.user_id=u.id AND t.revoked_at=0)
		FROM users u ORDER BY lower(u.name), lower(u.email)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserMeta{}
	for rows.Next() {
		var u UserMeta
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.DisabledAt, &u.LastActive, &u.Tokens); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUserRole(id int64, role string) error {
	switch role {
	case "owner", "admin", "member", "viewer":
	default:
		return errors.New("invalid role")
	}
	res, err := s.db.Exec(`UPDATE users SET role=? WHERE id=?`, role, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateUserAccess changes an account's role, whether it is disabled, or both, in one transaction; nil leaves that one
// as it is. Disabling also ends every session, which it returns, and revokes every token.
func (s *Store) UpdateUserAccess(id int64, role *string, disabled *bool) (ended []string, err error) {
	if role != nil && *role != "owner" && *role != "admin" && *role != "member" && *role != "viewer" {
		return nil, errors.New("invalid role")
	}
	err = s.withTx(func(tx *sql.Tx) error {
		if role != nil {
			if err := changeUserTx(tx, `UPDATE users SET role=? WHERE id=?`, *role, id); err != nil {
				return err
			}
		}
		if disabled == nil {
			return nil
		}
		if !*disabled {
			return changeUserTx(tx, `UPDATE users SET disabled_at=? WHERE id=?`, 0, id)
		}
		if err := changeUserTx(tx, `UPDATE users SET disabled_at=? WHERE id=?`, now(), id); err != nil {
			return err
		}
		if ended, err = endSessionsTx(tx, id, ""); err != nil {
			return err
		}
		return revokeUserTokensTx(tx, id)
	})
	return ended, err
}

// execer is the database or a transaction on it.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func changeUserTx(tx *sql.Tx, update string, args ...any) error {
	res, err := tx.Exec(update, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// endSessionsTx deletes an account's sessions but keep, and returns their ids, so that what hangs off them can be closed.
func endSessionsTx(tx *sql.Tx, userID int64, keep string) ([]string, error) {
	rows, err := tx.Query(`DELETE FROM sessions WHERE user_id=? AND id<>? RETURNING id`, userID, keep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CanChangeMachines reports whether the account may have reet change anything on its machines: it is there, not
// disabled and not read-only.
func (s *Store) CanChangeMachines(userID int64) (bool, error) {
	var can bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND disabled_at=0 AND role<>'viewer')`, userID).Scan(&can)
	return can, err
}

// SetUserPassword sets the password an administrator reset, ends every session, which it returns, and revokes every
// token, in one transaction.
func (s *Store) SetUserPassword(id int64, hash string) (ended []string, err error) {
	err = s.withTx(func(tx *sql.Tx) error {
		if err := changeUserTx(tx, `UPDATE users SET password_hash=? WHERE id=?`, hash, id); err != nil {
			return err
		}
		if ended, err = endSessionsTx(tx, id, ""); err != nil {
			return err
		}
		return revokeUserTokensTx(tx, id)
	})
	return ended, err
}

// ErrNotOwner means the account asking to hand over ownership no longer has it.
var ErrNotOwner = errors.New("only the owner can transfer ownership")

func (s *Store) TransferOwner(currentOwnerID, targetID int64) error {
	if currentOwnerID == targetID {
		return errors.New("already the owner")
	}
	return s.withTx(func(tx *sql.Tx) error {
		var role, hash string
		var disabled int64
		// Checked here, not only by the caller: another transfer may have
		// finished since the request was authorized.
		if err := tx.QueryRow(`SELECT role FROM users WHERE id=?`, currentOwnerID).Scan(&role); err != nil {
			return err
		}
		if role != "owner" {
			return ErrNotOwner
		}
		if err := tx.QueryRow(`SELECT role,password_hash,disabled_at FROM users WHERE id=?`, targetID).Scan(&role, &hash, &disabled); err != nil {
			return err
		}
		if disabled != 0 {
			return errors.New("the target account is disabled")
		}
		// The owner signs in with a password and never through a provider, and
		// a passwordless account cannot add one, so the transfer would leave
		// the new owner with no way in.
		if hash == "" {
			return errors.New("the target account has no password; the owner signs in with one")
		}
		if _, err := tx.Exec(`UPDATE users SET role='admin' WHERE id=?`, currentOwnerID); err != nil {
			return err
		}
		// What the old owner granted an operator is not the new owner's grant,
		// and must not come back if the role does.
		if _, err := tx.Exec(`UPDATE operator_tokens SET revoked_at=? WHERE user_id=? AND revoked_at=0`, now(), currentOwnerID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE users SET role='owner' WHERE id=?`, targetID)
		return err
	})
}

func (s *Store) DeleteUser(id int64) error {
	return s.withTx(func(tx *sql.Tx) error {
		var role, email string
		if err := tx.QueryRow(`SELECT role,email FROM users WHERE id=?`, id).Scan(&role, &email); err != nil {
			return err
		}
		if role == "owner" {
			return errors.New("transfer ownership before deleting the owner")
		}
		// An invite still out for the address would let the person back in.
		if _, err := tx.Exec(`DELETE FROM invites WHERE email=?`, email); err != nil {
			return err
		}
		for _, stmt := range []string{
			`DELETE FROM shelf WHERE user_id=?`,
			`DELETE FROM skill_tags WHERE user_id=?`,
			`DELETE FROM skill_envs WHERE env_id IN (SELECT id FROM environments WHERE user_id=?)`,
			`DELETE FROM environments WHERE user_id=?`,
			`DELETE FROM events WHERE user_id=?`,
			`DELETE FROM api_tokens WHERE user_id=?`,
			`DELETE FROM mcp_connections WHERE user_id=?`,
			`DELETE FROM mcp_access WHERE user_id=?`,
			`DELETE FROM sessions WHERE user_id=?`,
			`DELETE FROM invites WHERE created_by=?`,
			`DELETE FROM backup_remotes WHERE owner_id=?`,
			`DELETE FROM backup_settings WHERE owner_id=?`,
			`DELETE FROM backup_runs WHERE owner_id=?`,
			`DELETE FROM user_profiles WHERE user_id=?`,
			// No foreign key to users, so nothing else clears them.
			`DELETE FROM skill_activity WHERE user_id=?`,
			`DELETE FROM terminal_chat_events WHERE user_id=?`,
			`DELETE FROM worktree_cleanups WHERE user_id=?`,
			`DELETE FROM users WHERE id=?`,
		} {
			if _, err := tx.Exec(stmt, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// OutcomeEventsFor returns the activity recorded for one Factory outcome,
// newest first: every event of the account whose action starts "gaffer-" and
// whose detail names that outcome.
//
// since is when the outcome was approved: nothing about it is older, so the
// read looks no further back. What was done to it over MCP, or by Gaffer's
// own tools, is part of its history too.
func (s *Store) OutcomeEventsFor(userID int64, outcome string, since int64, limit int) ([]Event, error) {
	if limit < 1 || limit > 200 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT id,at,source,action,detail FROM events
 WHERE user_id=? AND at>=? AND (action LIKE 'gaffer-%' OR action='mcp-factory-control') AND json_valid(detail) AND json_extract(detail,'$.outcome')=?
 ORDER BY id DESC LIMIT ?`, userID, since, outcome, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var ev Event
		if err = rows.Scan(&ev.ID, &ev.At, &ev.Source, &ev.Action, &ev.Detail); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// AddEventUnlessRepeatedFor records an event unless the same user, action and
// detail were already recorded within window. It is for events that repeat
// unchanged many times an hour and say nothing new each time.
func (s *Store) AddEventUnlessRepeatedFor(userID int64, source, action string, detail any, window time.Duration) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO events(at,user_id,actor,source,action,skill_id,detail)
		SELECT ?,?,?,?,?,?,? WHERE NOT EXISTS (
			SELECT 1 FROM events WHERE user_id=? AND action=? AND detail=? AND at>?)`,
		now(), userID, "", source, action, "", string(b), userID, action, string(b), now()-window.Milliseconds())
	return err
}

// ActionEventsFor lists an account's events of the given actions from since on, oldest first.
func (s *Store) ActionEventsFor(userID, since int64, actions []string) ([]Event, error) {
	names, err := json.Marshal(actions)
	if err != nil {
		return nil, err
	}
	rows, err := s.read.Query(`SELECT id,at,source,action,detail FROM events
 WHERE user_id=? AND at>=? AND action IN (SELECT value FROM json_each(?)) ORDER BY id`, userID, since, string(names))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var ev Event
		if err = rows.Scan(&ev.ID, &ev.At, &ev.Source, &ev.Action, &ev.Detail); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// EventsSinceFor is when the oldest event kept for an account happened; zero when there is none.
func (s *Store) EventsSinceFor(userID int64) (int64, error) {
	var at int64
	err := s.read.QueryRow(`SELECT at FROM events WHERE user_id=? ORDER BY id LIMIT 1`, userID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return at, err
}
