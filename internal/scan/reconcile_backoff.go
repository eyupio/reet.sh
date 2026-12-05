package scan

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

// A skill whose install failed is tried again after installRetryFirst, then
// after twice as long each time, up to installRetryMost.
const (
	installRetryFirst = 5 * time.Second
	installRetryMost  = 5 * time.Minute
)

type installBackoff struct {
	digest, detail string
	failures       int
	next           time.Time
}

// installBackoffs remembers, per home and folded name, an install that
// failed, so a bundle that cannot be installed is not fetched every cycle.
// It lasts as long as the process; a restarted agent tries at once.
var installBackoffs = struct {
	sync.Mutex
	m map[string]installBackoff
}{m: map[string]installBackoff{}}

// editReplaced remembers, per waitKey, the digest reet put back over a copy
// that was changed on this machine, and when. A copy changed again within
// editReplacedFor of that waits for Retry. Like installBackoffs it lasts no
// longer than the process.
var editReplaced = struct {
	sync.Mutex
	m map[string]replacedAt
}{m: map[string]replacedAt{}}

type replacedAt struct {
	digest string
	at     time.Time
}

// editReplacedFor is how long a replaced edit makes the next change to that
// copy wait for Retry; after it, a change is replaced as any first one is.
const editReplacedFor = time.Hour

func (r *reconciler) waitKey(f *folderRun, a store.DesiredSkill) string {
	return r.home + "\x00" + f.rel + "\x00" + skillKey(a.Name)
}

// waiting says whether a's install in this folder failed lately for this
// revision, and why.
func (r *reconciler) waiting(f *folderRun, a store.DesiredSkill) (string, bool) {
	installBackoffs.Lock()
	defer installBackoffs.Unlock()
	b, ok := installBackoffs.m[r.waitKey(f, a)]
	if !ok || b.digest != a.Digest || r.now.After(b.next) {
		return "", false
	}
	return b.detail, true
}

func (r *reconciler) failedInstall(f *folderRun, a store.DesiredSkill, detail string) {
	installBackoffs.Lock()
	defer installBackoffs.Unlock()
	key := r.waitKey(f, a)
	b := installBackoffs.m[key]
	if b.digest != a.Digest {
		b = installBackoff{digest: a.Digest}
	}
	b.failures++
	wait := installRetryMost
	if b.failures <= 6 {
		wait = min(installRetryFirst<<(b.failures-1), installRetryMost)
	}
	b.next, b.detail = r.now.Add(wait), detail
	installBackoffs.m[key] = b
}

func (r *reconciler) recovered(f *folderRun, a store.DesiredSkill) {
	installBackoffs.Lock()
	defer installBackoffs.Unlock()
	delete(installBackoffs.m, r.waitKey(f, a))
}

// forgetWaits drops the waits of skills that are no longer Active.
func (r *reconciler) forgetWaits(active []store.DesiredSkill) {
	still := map[string]bool{}
	for _, a := range active {
		still[skillKey(a.Name)] = true
	}
	dropWaits(func(home, name string) bool { return home == r.home && !still[name] })
}

// endWaits drops the waits of names, in any case, in every folder under home,
// so the next pass tries them at once.
func endWaits(home string, names []string) {
	retry := map[string]bool{}
	for _, n := range names {
		retry[skillKey(n)] = true
	}
	dropWaits(func(h, name string) bool { return h == home && retry[name] })
}

// dropWaits drops every failed install and replaced edit whose home and
// folded name match.
func dropWaits(match func(home, name string) bool) {
	matches := func(key string) bool {
		home, rest, _ := strings.Cut(key, "\x00")
		_, name, _ := strings.Cut(rest, "\x00")
		return match(home, name)
	}
	installBackoffs.Lock()
	for key := range installBackoffs.m {
		if matches(key) {
			delete(installBackoffs.m, key)
		}
	}
	installBackoffs.Unlock()
	editReplaced.Lock()
	for key := range editReplaced.m {
		if matches(key) {
			delete(editReplaced.m, key)
		}
	}
	editReplaced.Unlock()
}

// editSettle is how long a copy changed on this machine must be still before
// reet replaces it, so a change still being made is not cut in half.
const editSettle = time.Minute

const (
	editSettling      = "Changed on this machine less than a minute ago. reet replaces it with your library's copy once it has been still for a minute."
	editKeepsChanging = "Changed again on this machine after reet replaced it. Press Retry to replace it once more (the changed copy is backed up first), or stop whatever writes into this skill's folder."
)

// editWait says why the changed copy name of a in this folder is left as it
// is this pass, if it is: reet replaced a change to this revision here less
// than editReplacedFor ago, so something keeps writing into it and it waits
// for Retry; or it
// changed less than editSettle ago. A change dated after now (a wrong clock,
// a restored archive) never waits.
func (r *reconciler) editWait(f *folderRun, a store.DesiredSkill, name string) (string, bool) {
	editReplaced.Lock()
	key := r.waitKey(f, a)
	was, ok := editReplaced.m[key]
	if ok && r.now.Sub(was.at) >= editReplacedFor {
		delete(editReplaced.m, key)
		ok = false
	}
	replaced := ok && was.digest == a.Digest
	editReplaced.Unlock()
	if replaced {
		return editKeepsChanging, true
	}
	if since := r.now.Sub(newestChange(filepath.Join(f.dir, name))); since >= 0 && since < editSettle {
		return editSettling, true
	}
	return "", false
}

// replacedEdit records that reet put a's revision back over a changed copy
// in this folder.
func (r *reconciler) replacedEdit(f *folderRun, a store.DesiredSkill) {
	editReplaced.Lock()
	defer editReplaced.Unlock()
	editReplaced.m[r.waitKey(f, a)] = replacedAt{digest: a.Digest, at: r.now}
}

// newestChange is the newest modification time of dir and everything in it.
// Links are not followed: a link counts by its own time. What cannot be read
// adds nothing.
func newestChange(dir string) time.Time {
	var newest time.Time
	filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest
}
