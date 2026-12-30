package store

import (
	"database/sql"
	"errors"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// GitHub issues that wait on the Factory page: the open issues with a
// project's label, as its machine last listed them, one row for a repository
// and issue number. A row stays after its issue leaves the listing only while
// that issue is out of sight; one whose outcome was dropped while it was not
// listed has a row only for that. Which issues were started is
// read from the outcomes themselves, so the two can never disagree.

// ErrIssueIntakeTaken refuses a second project with an issue label.
var ErrIssueIntakeTaken = errors.New("another project already shows GitHub issues")

// GitHubIssue is one issue in the list. Hidden means the person chose Not this one, or the
// outcome started from it was dropped for age.
type GitHubIssue struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	UpdatedAt int64  `json:"updatedAt"`
	Hidden    bool   `json:"hidden,omitempty"`
}

// IssueProject is a project whose issues are read, and whose it is.
type IssueProject struct {
	UserID  int64
	Project FolderProject
}

// Repo is the project's GitHub repository ("owner/name"), "" when none is known.
func (p FolderProject) Repo() string {
	if p.Origin != "" {
		return p.Origin
	}
	return p.Remote
}

func (s *Store) migrateGitHubIssues() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS github_issues (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		repo TEXT NOT NULL COLLATE NOCASE, number INTEGER NOT NULL,
		label TEXT NOT NULL, title TEXT NOT NULL, author TEXT NOT NULL, issue_updated_at INTEGER NOT NULL,
		listed INTEGER NOT NULL DEFAULT 1, hidden INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(user_id,repo,number))`)
	return err
}

// issueIntakeFree refuses a label for project id while another of uid's has one.
func issueIntakeFree(tx *sql.Tx, uid int64, id, label string) error {
	if label == "" {
		return nil
	}
	var taken bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM folder_projects WHERE user_id=? AND id!=? AND issue_label!='')`, uid, id).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrIssueIntakeTaken
	}
	return nil
}

// IssueProjects is every account's project with an issue label.
func (s *Store) IssueProjects() ([]IssueProject, error) {
	rows, err := s.db.Query(`SELECT user_id,` + folderColumns + ` FROM folder_projects WHERE issue_label!='' ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueProject
	for rows.Next() {
		var p IssueProject
		if err := rows.Scan(append([]any{&p.UserID}, folderDest(&p.Project)...)...); err != nil {
			return nil, err
		}
		p.Project.Note = noteText(p.Project.Note)
		out = append(out, p)
	}
	return out, rows.Err()
}

// IssueProjectFor is uid's project with an issue label, or ErrFolderProjectNotFound.
func (s *Store) IssueProjectFor(uid int64) (FolderProject, error) {
	p, err := scanFolderProject(s.db.QueryRow(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? AND issue_label!=''`, uid))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrFolderProjectNotFound
	}
	return p, err
}

// SaveGitHubIssuesFor makes a machine's listing the repository's list: an
// issue seen before keeps its one row, and one no longer listed leaves.
func (s *Store) SaveGitHubIssuesFor(uid int64, repo, label string, issues []terminalproto.RepoIssue) error {
	return s.withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE github_issues SET listed=0 WHERE user_id=? AND repo=?`, uid, repo); err != nil {
			return err
		}
		for _, i := range issues {
			if _, err := tx.Exec(`INSERT INTO github_issues(user_id,repo,number,label,title,author,issue_updated_at) VALUES(?,?,?,?,?,?,?)
				ON CONFLICT(user_id,repo,number) DO UPDATE SET label=excluded.label,title=excluded.title,author=excluded.author,issue_updated_at=excluded.issue_updated_at,listed=1`,
				uid, repo, i.Number, label, i.Title, i.Author, i.UpdatedAt); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`DELETE FROM github_issues WHERE user_id=? AND repo=? AND listed=0 AND hidden=0`, uid, repo)
		return err
	})
}

// GitHubIssuesFor is the repository's list under label, most recently updated
// first, without the issues an outcome was started from.
func (s *Store) GitHubIssuesFor(uid int64, repo, label string) ([]GitHubIssue, error) {
	rows, err := s.db.Query(`SELECT number,title,author,issue_updated_at,hidden FROM github_issues g WHERE user_id=? AND repo=? AND label=? AND listed=1
		AND NOT EXISTS(SELECT 1 FROM gaffer_outcomes WHERE user_id=g.user_id AND json_extract(data,'$.issue.number')=g.number AND lower(json_extract(data,'$.issue.repo'))=lower(g.repo))
		ORDER BY issue_updated_at DESC,number DESC`, uid, repo, label)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitHubIssue{}
	for rows.Next() {
		var i GitHubIssue
		if err := rows.Scan(&i.Number, &i.Title, &i.Author, &i.UpdatedAt, &i.Hidden); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// HideGitHubIssueFor puts a listed issue out of sight, or brings it back.
func (s *Store) HideGitHubIssueFor(uid int64, repo string, number int, hidden bool) error {
	res, err := s.db.Exec(`UPDATE github_issues SET hidden=? WHERE user_id=? AND repo=? AND number=? AND listed=1`, hidden, uid, repo, number)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}
