package scan

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyupio/reet.sh/internal/ownfolders"
	"github.com/eyupio/reet.sh/internal/store"
)

// errOwnCopyDiffers is why a copy in an agent's own folder is kept: it is not
// the library's copy, so it may hold work someone did on this machine.
var errOwnCopyDiffers = errors.New("This copy differs from your library's skill, so reet did not remove it. Compare it with your library's copy, and remove it yourself if you do not need it.")

// ownCopyOutcome is what an asked-for removal did to one copy. Detail is
// empty when the copy is gone.
type ownCopyOutcome struct{ Folder, Name, Detail string }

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
		err := removeOwnCopy(home, req.Folder, req.Name, digest)
		outcome := ownCopyOutcome{Folder: req.Folder, Name: req.Name}
		if err != nil {
			outcome.Detail = err.Error()
			fmt.Fprintf(out, "Skills: could not remove the copy of %s in %s: %v\n", req.Name, req.Folder, err)
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes
}

// removeOwnCopy removes home/folder/name, one skill's copy in an agent's own
// folder, only when it is a plain folder inside that folder and holds the
// library skill's digest. It never removes the folder itself, and it refuses
// a link, a name that is not one path element, and a copy that differs.
func removeOwnCopy(home, folder, name, digest string) error {
	if !ownfolders.Has(folder) {
		return errors.New("this is not an agent's own skills folder")
	}
	if !ownfolders.ValidName(name) {
		return errors.New("this is not a plain skill name")
	}
	dir := filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(folder, "~/")))
	names, err := skillEntries(dir)
	if err != nil {
		return err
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
			return errors.New("there is no copy of " + name + " in " + folder)
		}
		return errors.New("more than one copy has this name, so reet leaves them alone")
	}
	target := filepath.Join(dir, entry)
	st, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return errors.New("this copy is a link, so reet leaves it alone")
	}
	if !st.IsDir() {
		return errors.New("this is not a skill folder")
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if samePath(realTarget, realDir) || !within(realTarget, realDir) {
		return errors.New("this copy leads outside its folder, so reet leaves it alone")
	}
	if digest == "" {
		return errors.New("your library has no copy of this skill to compare it with")
	}
	if !readCopyDigest(realTarget).is(digest) {
		return errOwnCopyDiffers
	}
	return os.RemoveAll(realTarget)
}
