package terminalproto

import (
	"encoding/json"
	"path"
	"strings"
)

// WithFeature lets a controller start an agent with more folders than its
// own: other repositories it works in or reads. A connector without it is
// never sent a Create that names any.
const WithFeature = "with-dirs-v1"

// SupportsWith reports whether the peer advertised with-dirs-v1.
func SupportsWith(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == WithFeature {
			return true
		}
	}
	return false
}

// MaxWith is the most extra folders one session takes, on top of its own.
const MaxWith = 4

// Labels say what the person means to do in an extra folder. They are shown to
// the agent and nothing more: both kinds are mounted alike.
const (
	WithChange    = "change"
	WithReference = "reference"
)

// WithDir is one extra folder. Worktree asks for a worktree of its own in the
// same run as the session's (the controller sets it only when the session has
// one and the folder is a repository); Base is that worktree's start, as for
// Create.Base.
type WithDir struct {
	Dir      string `json:"dir"`
	Label    string `json:"label"`
	Base     string `json:"base,omitempty"`
	Worktree bool   `json:"worktree,omitempty"`
}

// EncodeWith is how Create.With is written: Create stays comparable, so the
// list travels as one JSON string.
func EncodeWith(dirs []WithDir) string {
	if len(dirs) == 0 {
		return ""
	}
	b, _ := json.Marshal(dirs)
	return string(b)
}

// ParseWith reads Create.With. ok is false for text that is not a valid list.
func ParseWith(raw string) (dirs []WithDir, ok bool) {
	if raw == "" {
		return nil, true
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&dirs) != nil || dec.More() || len(dirs) == 0 || len(dirs) > MaxWith {
		return nil, false
	}
	for _, d := range dirs {
		labelled := d.Label == WithChange || d.Label == WithReference
		if !validDir(d.Dir) || !labelled || d.Base != "" && !(d.Worktree && validRefName(d.Base)) {
			return nil, false
		}
	}
	return dirs, true
}

// validWith: extra folders belong to an agent start in a terminal, not a
// chat, resume or reopened session, and no two worktrees may share a name
// (they would share a place under ~/.reet/worktrees). A folder's
// worktree needs the session's own.
func (c Create) validWith() bool {
	if c.With == "" {
		return true
	}
	dirs, ok := ParseWith(c.With)
	if !ok || c.Tool == "" || c.Dir == "" || c.Structured || c.Resume || c.LaunchSession != "" {
		return false
	}
	names := map[string]bool{Slug(baseName(c.Dir), "repo"): true}
	for _, d := range dirs {
		if d.Dir == c.Dir {
			return false
		}
		if !d.Worktree {
			continue
		}
		slug := Slug(baseName(d.Dir), "repo")
		if names[slug] || c.Worktree == "" {
			return false
		}
		names[slug] = true
	}
	return true
}

func baseName(dir string) string {
	dir = strings.TrimRight(dir, "/")
	return dir[strings.LastIndex(dir, "/")+1:]
}

// WithTree is where an extra folder's worktree is: the repository slug and
// the folder, which status and remove take as they do for the session's own.
type WithTree struct{ Repo, Path string }

// WithTrees lists the worktrees a session's extra folders were given, from its
// create and the folder of its own worktree: the same project and run, one
// repository slug each (~/.reet/worktrees/<project>/<repo>/<run>). Nothing
// is reported back by the machine; this is the one place that derives them.
func (c Create) WithTrees(primary string) []WithTree {
	dirs, _ := ParseWith(c.With)
	var out []WithTree
	for _, d := range dirs {
		if !d.Worktree {
			continue
		}
		repo := Slug(baseName(d.Dir), "repo")
		out = append(out, WithTree{Repo: repo, Path: path.Join(path.Dir(path.Dir(primary)), repo, path.Base(primary))})
	}
	return out
}
