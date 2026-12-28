package store

import (
	"database/sql"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// WorkPlace is where an agent given a folder would work: that folder, and for one of reet's worktrees the project it was
// made from.
type WorkPlace struct {
	Worktree bool // the folder is one of reet's worktrees, or inside one
	home     bool
	folders  []string
	repo     string
}

// WorkPlaceFor reads where an agent given dir on a machine would work. One of reet's worktrees belongs to the project it
// was made from.
func (s *Store) WorkPlaceFor(uid int64, agent, dir string) (WorkPlace, error) {
	w := WorkPlace{home: dir == ""}
	dir = path.Clean(dir)
	w.folders = []string{dir}
	_, in, found := strings.Cut(dir, "/.reet/worktrees/")
	if !found {
		return w, nil
	}
	at := append(strings.SplitN(in, "/", 4), "", "") // <project>/<repo>/<run>, or a folder within it
	source, known, err := s.WorktreeSourceDir(uid, agent, at[1], at[2])
	if err != nil {
		return w, err
	}
	started, own, err := s.WorktreeSessionDirs(uid, agent, at[1], at[2])
	if err != nil {
		return w, err
	}
	w.Worktree = true
	if known {
		w.folders = append(w.folders, source)
	}
	if own || !known {
		w.folders = append(w.folders, started...)
	}
	if !own && !known {
		w.repo = at[1] // nothing says which folder it was made from: any of its name may be the one
	}
	return w, nil
}

// In reports whether the place is p's. A folder inside the project's is the project's own.
func (w WorkPlace) In(p FolderProject) bool {
	return w.home && homeShaped(p.Dir) || slices.ContainsFunc(w.folders, func(dir string) bool { return inFolder(dir, p.Dir) }) ||
		w.repo != "" && w.repo == terminalproto.Slug(path.Base(p.Dir), "repo")
}

func inFolder(dir, folder string) bool {
	return dir == folder || strings.HasPrefix(dir, strings.TrimSuffix(folder, "/")+"/")
}

// homeShaped reports whether dir looks like a person's home folder, where a machine starts an agent given no folder.
// shortcut: a home kept anywhere else is not recognised, until machines report theirs.
func homeShaped(dir string) bool {
	parent := path.Dir(dir)
	return dir == "/root" || dir == "/var/root" || parent == "/home" || parent == "/Users"
}

// NoYoloProjectFor is the project that keeps an agent off YOLO, or nil: the one the agent works for (projectID, "" when
// the start names none), one that dir on the machine agent belongs to, or on a VM the one its code came from. Anywhere
// in a VM an agent can reach that code, so dir does not matter there.
func (s *Store) NoYoloProjectFor(uid int64, agent, projectID, dir string) (*FolderProject, error) {
	rules, err := s.noYoloProjects(uid)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	if p, err := s.noYoloAt(uid, rules, agent, projectID, dir); p != nil || err != nil {
		return p, err
	}
	var parent, source, repo string
	err = s.db.QueryRow(`SELECT parent_id,source_project_id,source_repo FROM sync_agents WHERE user_id=? AND id=?`, uid, agent).Scan(&parent, &source, &repo)
	if errors.Is(err, sql.ErrNoRows) || err == nil && parent == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.noYoloSource(uid, rules, parent, agent, source, repo)
}

// NoYoloVMSourceFor is what NoYoloProjectFor would answer in a VM not made yet: one that the machine host makes for the
// project projectID, or with projectID "" for the repository repo ("owner/name").
func (s *Store) NoYoloVMSourceFor(uid int64, host, projectID, repo string) (*FolderProject, error) {
	rules, err := s.noYoloProjects(uid)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	return s.noYoloSource(uid, rules, host, "", projectID, repo)
}

func (s *Store) noYoloProjects(uid int64) ([]FolderProject, error) {
	rows, err := s.db.Query(`SELECT `+folderColumns+` FROM folder_projects WHERE user_id=? AND no_yolo=1 ORDER BY id`, uid)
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

// noYoloAt is the one of rules that an agent on a machine works in, for a project or by its folder.
func (s *Store) noYoloAt(uid int64, rules []FolderProject, agent, projectID, dir string) (*FolderProject, error) {
	for _, p := range rules {
		if p.ID == projectID {
			return &p, nil
		}
	}
	place, err := s.WorkPlaceFor(uid, agent, dir)
	if err != nil {
		return nil, err
	}
	for _, p := range rules {
		if p.Host == agent && place.In(p) {
			return &p, nil
		}
	}
	// A worktree stays its project's when the project moves to another folder, which its sessions still say.
	dir = path.Clean(dir)
	made, err := s.worktreeProjects(uid, agent, dir)
	if err != nil {
		return nil, err
	}
	for _, p := range rules {
		if slices.Contains(made, p.ID) {
			return &p, nil
		}
	}
	return nil, nil
}

// worktreeProjects is the projects of the sessions whose worktree dir is, or is inside.
func (s *Store) worktreeProjects(uid int64, agent, dir string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT project_id FROM terminal_sessions WHERE user_id=?1 AND agent_id=?2 AND project_id IS NOT NULL
		AND worktree_path<>'' AND (worktree_path=?3 OR substr(?3,1,length(worktree_path)+1)=worktree_path||'/')`, uid, agent, dir)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// noYoloSource is the one of rules that the code in a VM of host came from. source is the project the VM was made for,
// and that project alone counts for its repository, not another of the same one. With none recorded, any project of the
// machine with the VM's repository may be the one, as for a repository cloned into the VM later. vm is "" for a VM not
// made yet.
func (s *Store) noYoloSource(uid int64, rules []FolderProject, host, vm, source, repo string) (*FolderProject, error) {
	projects, err := s.ListFolderProjectsFor(uid)
	if err != nil {
		return nil, err
	}
	ids, repos, known := []string{source}, []string{}, []string{}
	if source == "" {
		repos = append(repos, repo)
	} else {
		known = append(known, repo)
		for _, p := range projects {
			if p.ID == source {
				known = append(known, p.Repo()) // A copy's repository may be learned only after it was made.
			}
		}
	}
	for _, p := range projects {
		switch {
		case vm == "" || p.Host != vm:
		case p.CopiedFrom != "":
			ids = append(ids, p.CopiedFrom)
		case !slices.ContainsFunc(known, func(repo string) bool { return strings.EqualFold(repo, p.Repo()) }):
			repos = append(repos, p.Repo())
		}
	}
	for _, p := range projects {
		same := func(repo string) bool { return repo != "" && strings.EqualFold(repo, p.Repo()) }
		if !slices.Contains(ids, p.ID) && (p.Host != host || !slices.ContainsFunc(repos, same)) {
			continue
		}
		if held, err := s.noYoloAt(uid, rules, p.Host, p.ID, p.Dir); held != nil || err != nil {
			return held, err
		}
		for _, r := range rules { // Its folder went into the VM with everything inside it.
			if r.Host == p.Host && inFolder(r.Dir, p.Dir) {
				return &r, nil
			}
		}
	}
	return nil, nil
}
