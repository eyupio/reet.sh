package store

import (
	"database/sql"
	"testing"
)

// Tag rows are shared by every account and by the curated topics, so letting go of a tag, by renaming or by deleting it,
// removes the row only when nobody else has a use for it.
func TestATagRowGoesOnlyWhenNoAccountAndNoTopicUsesIt(t *testing.T) {
	letGo := map[string]func(*Store, int64, int64) (int, error){
		"delete": func(s *Store, uid, id int64) (int, error) { return s.DeleteTagFor(uid, id) },
		"rename": func(s *Store, uid, id int64) (int, error) { return s.RenameTagFor(uid, id, "renamed") },
	}
	for name, do := range letGo {
		for _, usedBy := range []string{"nobody", "account", "topic"} {
			t.Run(name+" used by "+usedBy, func(t *testing.T) {
				s, err := openTemplateStore(t)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				var id int64
				if err := s.withTx(func(tx *sql.Tx) (err error) {
					if _, err = tx.Exec(`INSERT INTO skills(id,created_at,updated_at) VALUES('a/b/c',1,1)`); err != nil {
						return err
					}
					if id, err = upsertTagTx(tx, "shared"); err != nil {
						return err
					}
					if _, err = tx.Exec(`INSERT INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(1,'a/b/c',?,'user',0)`, id); err != nil {
						return err
					}
					switch usedBy {
					case "account":
						_, err = tx.Exec(`INSERT INTO skill_tags(user_id,skill_id,tag_id,source,hidden) VALUES(2,'a/b/c',?,'user',0)`, id)
					case "topic":
						_, err = tx.Exec(`INSERT INTO topic_skills(tag_id,skill_id) VALUES(?,'a/b/c')`, id)
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				if n, err := do(s, 1, id); err != nil || n != 1 {
					t.Fatalf("changed %d skills, %v; want 1", n, err)
				}
				var rows int
				if err := s.db.QueryRow(`SELECT COUNT(*) FROM tags WHERE id=?`, id).Scan(&rows); err != nil {
					t.Fatal(err)
				}
				if kept := rows == 1; kept != (usedBy != "nobody") {
					t.Fatalf("tag row kept = %v when used by %s", kept, usedBy)
				}
			})
		}
	}
}
