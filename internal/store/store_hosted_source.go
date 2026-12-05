package store

import (
	"slices"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

// PublishedHostedFiles is the files of the published skill username/slug as its
// page serves them, or ErrNotFound when it is gone, unpublished or its author
// is disabled. A skill someone else published is copied from here.
func (s *Store) PublishedHostedFiles(username, slug string) ([]skillbundle.ContentFile, error) {
	sk, err := s.PublishedHostedSkill(username, slug)
	if err != nil {
		return nil, err
	}
	files := hostedContentFiles(sk)
	exec, err := s.PublishedHostedExecutable(username, slug)
	if err != nil {
		return nil, err
	}
	for i := range files {
		files[i].Executable = slices.Contains(exec, files[i].Path)
	}
	return files, nil
}

// PublishedHostedExecutable is the paths, sorted, that are executable in the page of username/slug: the ones marked so
// in the head revision of the library skill the page follows, and only those the page serves (never SKILL.md, which is
// read, not run). A page that is not published, whose author is disabled or whose skill is deleted names none. A
// head that moved on to content the page does not serve names none that its files lack. Nothing is stored for the
// page itself: it follows that head, and the author's bundle already carries modes forward.
func (s *Store) PublishedHostedExecutable(username, slug string) ([]string, error) {
	rows, err := s.db.Query(`SELECT f.path FROM publishers p
 JOIN users u ON u.id=p.user_id AND u.disabled_at=0
 JOIN hosted_skills h ON h.user_id=p.user_id AND h.slug=? AND h.published=1 AND `+hostedNotDeleted+`
 JOIN library_aliases a ON a.user_id=h.user_id AND a.kind='hosted' AND a.reference=h.slug
 JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id AND i.deleted_at=0
 JOIN private_skill_revision_files f ON f.user_id=i.user_id AND f.bundle_id=i.bundle_id AND f.revision_id=i.revision_id
 WHERE p.username=? AND f.executable=1 AND f.path<>'SKILL.md'
 AND json_type(h.files)='object' AND f.path IN (SELECT j.key FROM json_each(h.files) j) ORDER BY f.path`, slug, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}
