package scan

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyupio/reet.sh/internal/ownfolders"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

// errOwnCopyDiffers is why a copy in an agent's own folder is kept: it is not
// the library's copy, so it may hold work someone did on this machine.
var errOwnCopyDiffers = errors.New("This copy differs from your library's skill, so reet did not remove it. Compare it with your library's copy, and remove it yourself if you do not need it.")

// ownCopyMaxBytes bounds what Compare reads and uploads for one copy.
const ownCopyMaxBytes = 2 << 20

// ownCopyOutcome is what an asked-for removal did to one copy. Detail is
// empty when the copy is gone. Reason is "differs" when the copy was kept for
// differing from the library's.
type ownCopyOutcome struct{ Folder, Name, Detail, Reason string }

// processOwnCopyRemovals removes the requested copies and returns what
// happened to each, so the pass can say a copy differed and was left alone.
func processOwnCopyRemovals(home string, reqs []store.OwnCopyRemoval, d *store.DesiredState, out io.Writer) []ownCopyOutcome {
	outcomes := make([]ownCopyOutcome, 0, len(reqs))
	for _, req := range reqs {
		digest := ""
		if d != nil {
			for _, a := range d.Active {
				if skillKey(a.Name) == skillKey(req.Name) {
					digest = a.Digest
					break
				}
			}
		}
		var err error
		if req.Force {
			err = forceRemoveOwnCopy(home, req.Folder, req.Name)
		} else {
			err = removeOwnCopy(home, req.Folder, req.Name, digest)
		}
		outcome := ownCopyOutcome{Folder: req.Folder, Name: req.Name}
		if err != nil {
			outcome.Detail = err.Error()
			if errors.Is(err, errOwnCopyDiffers) {
				outcome.Reason = "differs"
			}
			fmt.Fprintf(out, "Skills: could not remove the copy of %s in %s: %v\n", req.Name, req.Folder, err)
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes
}

// ownCopyTarget is the checked real path of one skill's copy in an agent's
// own folder.
type ownCopyTarget struct{ dir, real string }

// resolveOwnCopy checks that folder is one of the agent's own folders, name is
// one plain path element, and the copy is a plain folder inside that folder,
// not a link and not leading outside it. It never reads or changes anything.
func resolveOwnCopy(home, folder, name string) (ownCopyTarget, error) {
	if !ownfolders.Has(folder) {
		return ownCopyTarget{}, errors.New("this is not an agent's own skills folder")
	}
	if !ownfolders.ValidName(name) {
		return ownCopyTarget{}, errors.New("this is not a plain skill name")
	}
	dir := filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(folder, "~/")))
	names, err := skillEntries(dir)
	if err != nil {
		return ownCopyTarget{}, err
	}
	matches := names[skillKey(name)]
	entry := ""
	for _, n := range matches {
		if n == name {
			entry = n
			break
		}
	}
	if entry == "" && len(matches) == 1 {
		entry = matches[0]
	}
	if entry == "" {
		if len(matches) == 0 {
			return ownCopyTarget{}, errors.New("there is no copy of " + name + " in " + folder)
		}
		return ownCopyTarget{}, errors.New("more than one copy has this name, so reet leaves them alone")
	}
	target := filepath.Join(dir, entry)
	st, err := os.Lstat(target)
	if err != nil {
		return ownCopyTarget{}, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return ownCopyTarget{}, errors.New("this copy is a link, so reet leaves it alone")
	}
	if !st.IsDir() {
		return ownCopyTarget{}, errors.New("this is not a skill folder")
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ownCopyTarget{}, err
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return ownCopyTarget{}, err
	}
	if samePath(realTarget, realDir) || !within(realTarget, realDir) {
		return ownCopyTarget{}, errors.New("this copy leads outside its folder, so reet leaves it alone")
	}
	return ownCopyTarget{dir: realDir, real: realTarget}, nil
}

// removeOwnCopy removes home/folder/name, one skill's copy in an agent's own
// folder, only when it is a plain folder inside that folder and holds the
// library skill's digest. It never removes the folder itself, and it refuses
// a link, a name that is not one path element, and a copy that differs.
func removeOwnCopy(home, folder, name, digest string) error {
	t, err := resolveOwnCopy(home, folder, name)
	if err != nil {
		return err
	}
	if digest == "" {
		return errors.New("your library has no copy of this skill to compare it with")
	}
	if !readCopyDigest(t.real).is(digest) {
		return errOwnCopyDiffers
	}
	return os.RemoveAll(t.real)
}

// forceRemoveOwnCopy removes a copy the person chose to remove anyway, with
// the same path checks as removeOwnCopy but without comparing its digest.
func forceRemoveOwnCopy(home, folder, name string) error {
	t, err := resolveOwnCopy(home, folder, name)
	if err != nil {
		return err
	}
	return os.RemoveAll(t.real)
}

// readOwnCopy reads a copy's files for Compare, using the same path checks as
// removeOwnCopy and refusing anything over 2 MB in total.
func readOwnCopy(home, folder, name string) ([]skillbundle.ContentFile, string, error) {
	t, err := resolveOwnCopy(home, folder, name)
	if err != nil {
		return nil, "", err
	}
	limits := skillbundle.Limits{FileBytes: ownCopyMaxBytes, TotalBytes: ownCopyMaxBytes}
	m, err := skillbundle.Scan(t.real, limits)
	if err != nil {
		return nil, "", ownCopyReadError(m)
	}
	read, files, err := skillbundle.ReadContentsWithin(t.real, m.Digest, limits)
	if err != nil {
		return nil, "", ownCopyReadError(read)
	}
	return files, m.Digest, nil
}

func ownCopyReadError(m skillbundle.Manifest) error {
	if len(m.Issues) > 0 {
		if m.Issues[0].Code == "byte_limit" {
			return errors.New("this copy is larger than 2 MB, so reet will not compare it")
		}
		return errors.New("reet could not read this copy: " + skillbundle.IssueWords(m.Issues[0].Code, m.Issues[0].Path))
	}
	return errors.New("reet could not read this copy")
}
