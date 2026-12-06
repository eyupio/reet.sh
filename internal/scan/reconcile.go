package scan

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

// managedFolders are the home skills folders that follow reet, with the agent
// each belongs to. Reconcile writes nothing else: not project folders, not
// an agent's own folder (see ownFolders), which it only reads, and not a
// custom CLAUDE_CONFIG_DIR or XDG_CONFIG_HOME.
var managedFolders = []struct{ Dir, Agent string }{{".agents/skills", "agents"}, {".claude/skills", "claude"}, {".cursor/skills", "cursor"}, {".config/opencode/skills", "opencode"}}

// ownFolders are skills folders other agents keep for themselves, with what
// a copy of a library skill there does to that agent (<name> is the skill's
// name). Reconcile reads them
// and never writes, makes or removes anything in them.
var ownFolders = []struct{ Dir, Clash string }{
	{".codex/skills", "Codex has its own copy in ~/.codex/skills, so it lists this skill twice and $<name> stops working. Delete that copy; reet does not change ~/.codex/skills."},
	{".pi/agent/skills", "Pi has its own copy in ~/.pi/agent/skills and uses it instead of your library's. Delete that copy; reet does not change ~/.pi/agent/skills."},
	{".gemini/config/skills", "Antigravity has its own copy in ~/.gemini/config/skills and uses it instead of your library's. Delete that copy; reet does not change ~/.gemini/config/skills."},
	{".copilot/skills", "Copilot has its own copy in ~/.copilot/skills and may use it instead of your library's. Delete that copy; reet does not change ~/.copilot/skills."},
}

// reservedSkill is why a skill named synced is not written to Claude Code's
// folder.
const reservedSkill = "Claude Code keeps the folder name synced for itself and never loads a skill from it, so reet does not write it to ~/.claude/skills. Rename the skill to give it to Claude Code."

// reservedSkillName says whether name is one the agent of the managed folder
// rel keeps for itself: Claude Code's synced, where it keeps the skills it
// syncs. reet never writes, removes or lists it there.
func reservedSkillName(rel, name string) bool {
	return rel == ".claude/skills" && skillKey(name) == "synced"
}

// bundleFetcher returns the files of an Active skill's revision.
type bundleFetcher func(ctx context.Context, s store.DesiredSkill) ([]skillbundle.ContentFile, error)

const sharedSkillsDir = ".agents/skills"

var skillDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// These are what the pass uses to touch disk; tests replace them to stand
// for a disk that does not keep files exactly, or a move that fails.
var (
	readBackDigest  = privateSkillDigest
	reconcileBackup = backupSkill
	reconcileMove   = moveEntryCopying
)

// reconcileOrder visits ~/.agents/skills first, because Cursor and OpenCode
// link to the copy there, and Claude's own copies last.
var reconcileOrder = []int{0, 2, 3, 1}

// reconcileOptions are what the agent adds to a pass.
type reconcileOptions struct {
	// unmanaged are folders, such as enrolled projects, that no managed
	// folder may lead into.
	unmanaged []string
	// news is told each edit or removal as soon as its backup is made, and
	// retract an edit whose replacement then failed and was put back.
	news, retract func(store.SkillReportEntry)
	// room says whether a backup's record can still be kept until reported;
	// without it the pass makes no backup.
	room func() bool
}

// waitingToReport is why a skill waits while the records of earlier
// backups have not reached the controller.
const waitingToReport = "Waiting to report earlier changes first"

// reconcileWith makes the managed folders under home match d and reports
// what it found and did, one entry per skill and folder. installed maps
// "<folder>/<lower-case name>" to the digest reet last installed there; the
// map returned replaces it.
//
// ~/.agents/skills is created when an Active skill must go there, and so are
// ~/.claude/skills and ~/.config/opencode/skills when ~/.claude or
// ~/.config/opencode is there and no custom CLAUDE_CONFIG_DIR or
// XDG_CONFIG_HOME moves it. ~/.cursor/skills is used only when it exists when
// the pass starts. Cursor and OpenCode get links to the ~/.agents/skills
// copy, Claude gets its own. A
// folder that is a link to another managed folder is handled once, under the
// first of them, and one that leads into Codex's skills folder is left alone
// and says so. Anything removed or replaced is moved into a dated backup
// first. Names are matched ignoring case. A failure stops only that skill in
// that folder. A name Claude Code keeps for itself is never written to or
// removed from its folder (see reservedSkillName), and a copy of an Active
// skill in an agent's own folder is reported (see ownCopies).
func reconcileWith(ctx context.Context, home string, d store.DesiredState, installed map[string]string, fetch bundleFetcher, now time.Time, opts reconcileOptions) (store.SkillReport, map[string]string) {
	r := &reconciler{ctx: ctx, home: home, now: now, fetch: fetch, installed: installed, news: opts.news, retract: opts.retract, room: opts.room,
		next: map[string]string{}, bundles: map[string]fetchedBundle{}, digests: map[string]copyDigest{}, shared: map[string]string{}, allowed: map[string]bool{}}
	rep := store.SkillReport{Version: d.Version, Entries: []store.SkillReportEntry{}}
	active, removals, refused := checkDesired(d)
	r.entries = refused
	if !filepath.IsAbs(home) {
		// Without a home folder every path would be relative to wherever the
		// agent runs.
		for _, a := range active {
			r.add("", a.Name, "failed", "", "this machine's home folder is not known", "")
		}
		for _, rm := range removals {
			r.add("", rm.Name, "failed", "", "this machine's home folder is not known", "")
		}
		maps.Copy(r.next, installed)
		rep.Entries = r.entries
		return rep, r.next
	}
	r.forgetWaits(active)
	claimed := claimedNames(active, removals, refused)
	roots := managedRoots(home, opts.unmanaged)
	for i, root := range roots {
		r.roots = append(r.roots, rootPlace{label: "~/" + managedFolders[i].Dir, real: root.real})
	}
	r.clearStaging(roots)
	for _, root := range roots {
		if root.handled() {
			r.allowed[root.real] = true
		}
	}
	if roots[0].handled() {
		r.sharedReal = roots[0].real
	}
	for _, i := range reconcileOrder {
		f, root := newFolderRun(home, i, roots[i]), roots[i]
		switch {
		case root.why != "":
			r.leftAlone(f, root.why, active, removals)
		case root.handled() || !root.skip && (f.rel == sharedSkillsDir || root.agentHome):
			r.folder(f, active, removals, claimed)
		}
	}
	r.ownCopies(home, active)
	rep.Entries = r.entries
	return rep, r.next
}

// checkDesired keeps the names that can safely name a folder entry, and the
// Active skills with a digest to check their files against. Everything else
// becomes a failed entry and touches nothing. A name listed twice is used
// once, and a name both Active and removed stays Active.
func checkDesired(d store.DesiredState) ([]store.DesiredSkill, []store.DesiredRemoval, []store.SkillReportEntry) {
	refused := []store.SkillReportEntry{}
	seen := map[string]bool{}
	var active []store.DesiredSkill
	for _, a := range d.Active {
		lower := skillKey(a.Name)
		switch problem := skillNameProblem(a.Name); {
		case problem != "":
			refused = append(refused, store.SkillReportEntry{Name: a.Name, State: "failed", Detail: problem})
		case !skillDigestPattern.MatchString(a.Digest):
			refused = append(refused, store.SkillReportEntry{Name: a.Name, State: "failed", Detail: "refused: no digest to check the files against"})
		case seen[lower]:
			refused = append(refused, store.SkillReportEntry{Name: a.Name, State: "failed", Detail: "listed twice"})
		default:
			seen[lower] = true
			active = append(active, a)
		}
	}
	var removals []store.DesiredRemoval
	for _, rm := range d.Remove {
		lower := skillKey(rm.Name)
		switch problem := skillNameProblem(rm.Name); {
		case problem != "":
			refused = append(refused, store.SkillReportEntry{Name: rm.Name, State: "failed", Detail: problem})
		case !seen[lower]:
			seen[lower] = true
			removals = append(removals, rm)
		}
	}
	return active, removals, refused
}

// claimedNames are the lower-case names the desired state speaks for, refused
// ones included, so a copy under one of them is never reported unknown.
func claimedNames(active []store.DesiredSkill, removals []store.DesiredRemoval, refused []store.SkillReportEntry) map[string]bool {
	claimed := map[string]bool{}
	for _, a := range active {
		claimed[skillKey(a.Name)] = true
	}
	for _, rm := range removals {
		claimed[skillKey(rm.Name)] = true
	}
	for _, e := range refused {
		claimed[skillKey(e.Name)] = true
	}
	return claimed
}

// skillKey is how the pass matches skill names: without case, and in one
// Unicode form (NFC), since a file system may hand back a name decomposed
// (NFD) that the controller sends composed.
func skillKey(name string) string { return strings.ToLower(norm.NFC.String(name)) }

// skillNameProblem says why a name from the controller cannot name an entry
// in a skills folder, or "" when it can: it must be one plain path element.
func skillNameProblem(name string) string {
	switch {
	case !validBackupName(name):
		return "refused: not a plain skill name"
	case len(name) > 255:
		return "refused: the name is longer than 255 bytes"
	case strings.HasPrefix(name, "."):
		return "refused: a skill name cannot start with a dot"
	}
	return ""
}

type fetchedBundle struct {
	files []skillbundle.ContentFile
	err   error
}

type reconciler struct {
	ctx           context.Context
	home          string
	now           time.Time
	fetch         bundleFetcher
	installed     map[string]string
	next          map[string]string
	news, retract func(store.SkillReportEntry)
	room          func() bool
	bundles       map[string]fetchedBundle // by lower-case name: one fetch a pass
	digests       map[string]copyDigest    // by path, for real folders read this pass
	shared        map[string]string        // lower-case name → reet's copy in ~/.agents/skills
	sharedReal    string                   // where ~/.agents/skills really is, once it exists
	allowed       map[string]bool          // the real folders this pass may write in
	entries       []store.SkillReportEntry
	roots         []rootPlace // every managed folder, for backup's last guard
}

// rootPlace is a managed folder: how a report names it, and where it really
// is (or would be made).
type rootPlace struct{ label, real string }

// hasRoom says whether the pass may make a backup whose record must be kept
// until the controller has it.
func (r *reconciler) hasRoom() bool { return r.room == nil || r.room() }

func (r *reconciler) add(folder, name, state, digest, detail, backup string) {
	r.entries = append(r.entries, store.SkillReportEntry{Folder: folder, Name: name, State: state, Digest: digest, Detail: detail, Backup: backup})
}

// tell passes on news a later pass could not see again.
func (r *reconciler) tell(e store.SkillReportEntry) {
	if r.news != nil {
		r.news(e)
	}
}

// skillEntries lists a skills folder's entries by lower-case name, leaving out
// hidden ones. A missing folder gives nil.
func skillEntries(dir string) (map[string][]string, error) {
	list, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, e := range list {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		lower := skillKey(e.Name())
		out[lower] = append(out[lower], e.Name())
	}
	return out, nil
}

// leftAlone reports the Active and removed names a folder left alone still
// holds as failed, saying why, so the controller does not count a removed
// name there as gone. Only the folder's names are read.
func (r *reconciler) leftAlone(f *folderRun, why string, active []store.DesiredSkill, removals []store.DesiredRemoval) {
	names, err := skillEntries(f.dir)
	if err != nil {
		r.failAll(f, active, removals, why+"; reet cannot read it to see what it holds: "+err.Error())
		return
	}
	for _, a := range active {
		if len(names[skillKey(a.Name)]) > 0 {
			r.fail(f.label, f.rel, a, why, "")
		}
	}
	for _, rm := range removals {
		if len(names[skillKey(rm.Name)]) > 0 {
			r.add(f.label, rm.Name, "failed", "", why, "")
		}
	}
}

// failAll reports every Active and removed name as failed in a folder the
// pass could not work in.
func (r *reconciler) failAll(f *folderRun, active []store.DesiredSkill, removals []store.DesiredRemoval, detail string) {
	for _, a := range active {
		r.fail(f.label, f.rel, a, detail, "")
	}
	for _, rm := range removals {
		r.add(f.label, rm.Name, "failed", "", detail, "")
	}
}

// folder reconciles one managed folder.
func (r *reconciler) folder(f *folderRun, active []store.DesiredSkill, removals []store.DesiredRemoval, claimed map[string]bool) {
	if f.real != "" {
		if err := r.writable(f); err != nil {
			r.failAll(f, active, removals, err.Error())
			return
		}
	}
	names, err := skillEntries(f.dir)
	if err != nil {
		r.failAll(f, active, removals, "cannot read "+f.label+": "+err.Error())
		return
	}
	for _, a := range active {
		if reservedSkillName(f.rel, a.Name) {
			r.fail(f.label, f.rel, a, reservedSkill, "")
			continue
		}
		r.activeSkill(f, a, names[skillKey(a.Name)])
	}
	if f.rel == sharedSkillsDir && f.real != "" {
		r.sharedReal = f.real
	}
	for _, rm := range removals {
		if reservedSkillName(f.rel, rm.Name) {
			continue
		}
		for _, name := range names[skillKey(rm.Name)] {
			if err := r.writable(f); err != nil {
				r.add(f.label, rm.Name, "failed", "", err.Error(), "")
				continue
			}
			if !r.hasRoom() {
				r.add(f.label, rm.Name, "failed", "", waitingToReport, "")
				continue
			}
			dest, err := r.backup(f.dir, name)
			if err != nil && dest != "" {
				// The backup is whole, so it is reported and kept, but part of
				// the skill is still in the folder: it was not removed.
				r.add(f.label, rm.Name, "failed", "", "backed up "+name+", but it is still partly here: "+err.Error(), r.tilde(dest))
				r.tell(r.entries[len(r.entries)-1])
				continue
			}
			if err != nil {
				r.add(f.label, rm.Name, "failed", "", "could not back up "+name+": "+err.Error(), "")
				continue
			}
			r.add(f.label, rm.Name, "removed", "", "", r.tilde(dest))
			r.tell(r.entries[len(r.entries)-1])
		}
	}
	for _, lower := range slices.Sorted(maps.Keys(names)) {
		if claimed[lower] || reservedSkillName(f.rel, lower) {
			continue
		}
		for _, name := range names[lower] {
			if digest, ok := r.skillAt(f, name); ok {
				r.add(f.label, name, "unknown", digest, "", "")
			}
		}
	}
}

// ownCopies reports, as failed, each Active skill that an agent's own folder
// (see ownFolders) also holds, under that folder, since the agent then lists
// it twice or uses that copy instead of the library's. An entry that leads
// into ~/.agents/skills, where reet keeps its copies, is not one, and nor is
// anything in an own folder that is itself a folder this pass works in: what
// is there is reet's, or reported under that folder. It only reads.
func (r *reconciler) ownCopies(home string, active []store.DesiredSkill) {
	for _, own := range ownFolders {
		dir := filepath.Join(home, filepath.FromSlash(own.Dir))
		real := resolvePath(dir)
		managed := false
		for p := range r.allowed {
			managed = managed || samePath(real, p)
		}
		if managed {
			continue
		}
		// A folder that cannot be read shows no copy to report.
		names, _ := skillEntries(dir)
		for _, a := range active {
			key := skillKey(a.Name)
			for _, name := range names[key] {
				// A link to a copy in ~/.agents/skills is reet's, whether or
				// not that copy was settled this pass (it may be waiting).
				if to := resolvePath(filepath.Join(dir, name)); r.sharedReal != "" && within(to, r.sharedReal) && !samePath(to, r.sharedReal) {
					continue
				}
				r.add("~/"+own.Dir, a.Name, "failed", "", strings.ReplaceAll(own.Clash, "<name>", a.Name), "")
				break
			}
		}
	}
}

// movedCopy is a copy moved into a backup during this pass, or, when own,
// reet's own unedited copy set aside in a private folder beside the staging
// folder, which is removed once the new copy is in place.
type movedCopy struct {
	original, backup string
	own              bool
}

// removeSetAside removes the private folder reet's own copy was set aside
// in; tests replace it. What it leaves, clearStaging removes on a later pass.
var removeSetAside = os.RemoveAll

// errNoReadBack is the reason a copy of reet's files that does not read back
// as itself is not used.
var errNoReadBack = errors.New("These files don't read back as reet's copy on this disk")

// activeSkill keeps one copy of a in the folder that is reet's: the present
// one when its digest matches, or a new one. Every other copy under the same
// name, in any case, is backed up first, except reet's own unedited copy
// replaced by a new one: that is only set aside until the new one is in
// place, once it reads afresh, after the move, as reet's. If the new copy cannot then be put in place, the copies moved for it
// are put back.
func (r *reconciler) activeSkill(f *folderRun, a store.DesiredSkill, matches []string) {
	key := f.rel + "/" + skillKey(a.Name)
	keep := ""
	for _, name := range matches {
		if r.sameAs(f, name, a.Digest) && (keep == "" || name == a.Name) {
			keep = name
		}
	}
	// Every copy moved aside is a record kept until the controller has it;
	// with no room for one, the skill waits.
	if (len(matches) > 1 || len(matches) == 1 && keep == "") && !r.hasRoom() {
		if keep != "" {
			r.settle(f, a, keep)
			r.add(f.label, a.Name, "failed", "", waitingToReport, "")
			return
		}
		r.fail(f.label, f.rel, a, waitingToReport, "")
		return
	}
	prev, hadPrev := r.installed[key]
	// A copy that is neither this revision nor the one reet last put here
	// was changed on this machine, or is one reet cannot read to tell.
	edited := func(was copyDigest) bool { return !was.is(a.Digest) && !(hadPrev && was.is(prev)) }
	for _, name := range matches {
		if name == keep || !edited(r.copyAt(f, name)) {
			continue
		}
		if detail, waiting := r.editWait(f, a, name); waiting {
			if keep != "" {
				r.settle(f, a, keep)
				r.add(f.label, a.Name, "failed", "", detail, "")
				return
			}
			r.fail(f.label, f.rel, a, detail, "")
			return
		}
	}
	staging, source := "", ""
	if keep == "" {
		var err error
		if f.linked {
			if source = r.shared[skillKey(a.Name)]; source == "" {
				r.fail(f.label, f.rel, a, "not installed in ~/"+sharedSkillsDir+" to link to", "")
				return
			}
		} else if detail, waiting := r.waiting(f, a); waiting {
			r.fail(f.label, f.rel, a, detail, "")
			return
		} else if staging, err = r.stage(f, a); err != nil {
			r.failInstall(f, a, err.Error(), nil, nil)
			return
		}
	}
	if staging != "" {
		defer os.RemoveAll(staging)
	}
	var moved []movedCopy
	var edits []store.SkillReportEntry
	for _, name := range matches {
		if name == keep {
			continue
		}
		was := r.copyAt(f, name)
		if err := r.writable(f); err != nil {
			r.failInstall(f, a, err.Error(), moved, edits)
			return
		}
		if staging != "" && hadPrev && was.is(prev) {
			// reet's own copy, as it put it here: the library holds it, so
			// it needs no backup.
			original := filepath.Join(f.dir, name)
			aside, err := r.setAside(staging, name, original)
			if err != nil {
				r.failInstall(f, a, "could not set aside "+name+": "+err.Error(), moved, edits)
				return
			}
			// It was read when the folder was listed, before the fetch. Read
			// where it is now, afresh: a change made since is someone's work,
			// and goes into a backup like any edited copy.
			again, link := readAgain(aside)
			if link || again.is(prev) {
				moved = append(moved, movedCopy{original: original, backup: aside, own: true})
				continue
			}
			was = again
			dest, err := backupSkillFrom(aside, f.dir, name, r.now)
			if dest == "" {
				// Nothing was moved: the copy goes back where it was, and the
				// install fails as for any copy that cannot be backed up.
				// Should it not go back either, it must outlive the next
				// pass, which clears every .reet-private-* folder: the
				// folder that holds it takes a name that is kept.
				if kept := keptName(filepath.Dir(aside)); os.Rename(filepath.Dir(aside), kept) == nil {
					aside = filepath.Join(kept, filepath.Base(aside))
				}
				r.failInstall(f, a, "could not back up "+name+": "+err.Error(), append(moved, movedCopy{original: original, backup: aside}), edits)
				// Only an empty folder goes; a copy that could not go back stays.
				_ = os.Remove(filepath.Dir(aside))
				return
			}
			// The backup is whole; whatever a move across devices left of
			// the copy in the private folder goes with that folder.
			_ = removeSetAside(filepath.Dir(aside))
			moved = append(moved, movedCopy{original: original, backup: dest})
			e := r.editedEntry(f, a, name, was, dest)
			edits = append(edits, e)
			r.tell(e)
			continue
		}
		dest, err := r.backup(f.dir, name)
		if err != nil {
			detail := "could not back up " + name + ": " + err.Error()
			if dest != "" {
				// A whole backup whose original is still partly here: the
				// install cannot take the name, and the backup stays where it
				// is, reported, as it may hold someone's edit.
				detail = "backed up " + name + " to " + r.tilde(dest) + ", but it is still partly here: " + err.Error()
			}
			if keep != "" {
				// reet's copy is in place; only this other copy stays.
				r.settle(f, a, keep)
				r.add(f.label, a.Name, "failed", "", detail, r.firstBackup(moved))
				return
			}
			r.failInstall(f, a, detail, moved, edits)
			return
		}
		moved = append(moved, movedCopy{original: filepath.Join(f.dir, name), backup: dest})
		// An edited copy's backup may hold the only copy of someone's work,
		// so each one is passed on at once, under the name it had here.
		if edited(was) {
			e := r.editedEntry(f, a, name, was, dest)
			edits = append(edits, e)
			r.tell(e)
		}
	}
	switch {
	case f.linked && keep == "":
		err := r.makeFolder(f)
		if err == nil {
			err = r.writable(f)
		}
		if err == nil {
			err = r.link(f.real, source)
		}
		if err != nil {
			r.failInstall(f, a, err.Error(), moved, edits)
			return
		}
		keep = source
	case keep == "":
		dest := filepath.Join(f.dir, a.Name)
		if err := r.install(f, staging, dest, a.Digest); err != nil {
			r.failInstall(f, a, err.Error(), moved, edits)
			return
		}
		r.digests[dest] = copyDigest{all: a.Digest, sans: a.Digest}
		keep = a.Name
		r.recovered(f, a)
		for _, m := range moved {
			if m.own {
				// The install stands either way; what stays is cleared
				// on a later pass (see clearStaging).
				_ = removeSetAside(filepath.Dir(m.backup))
			}
		}
	}
	r.settle(f, a, keep)
	// The skill's own entry names the first copy that was not reet's.
	state, detail, backup := "installed", "", r.firstBackup(moved)
	if len(edits) > 0 {
		state, detail, backup = "edited", edits[0].Detail, edits[0].Backup
		r.replacedEdit(f, a)
	}
	r.add(f.label, a.Name, state, a.Digest, detail, backup)
}

// install moves the staged copy to dest. Staging sits beside the folder, so
// this is normally a rename; when it had to copy, the copy that landed must
// read back as reet's too, or it is removed again.
func (r *reconciler) install(f *folderRun, staging, dest, digest string) error {
	if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("another copy appeared while installing")
	}
	if err := r.writable(f); err != nil {
		return err
	}
	copied, err := reconcileMove(staging, dest)
	if err != nil || !copied {
		return err
	}
	if got, err := readBackDigest(dest); err != nil || got != digest {
		// Only reet's own copy, made just now, is removed.
		os.RemoveAll(dest)
		return errNoReadBack
	}
	return nil
}

// settle records that reet's copy of a is in place as keep.
func (r *reconciler) settle(f *folderRun, a store.DesiredSkill, keep string) {
	if f.rel == sharedSkillsDir {
		r.shared[skillKey(a.Name)] = keep
	}
	r.next[f.rel+"/"+skillKey(a.Name)] = a.Digest
}

// firstBackup is where the first copy moved into a backup went; reet's own
// copies set aside are no backup.
func (r *reconciler) firstBackup(moved []movedCopy) string {
	for _, m := range moved {
		if !m.own {
			return r.tilde(m.backup)
		}
	}
	return ""
}

// fail reports a failed skill and keeps what reet last installed there.
func (r *reconciler) fail(label, rel string, a store.DesiredSkill, detail, backup string) {
	key := rel + "/" + skillKey(a.Name)
	if prev, ok := r.installed[key]; ok {
		r.next[key] = prev
	}
	r.add(label, a.Name, "failed", "", detail, backup)
}

// failInstall puts back the copies moved for an install that could not
// finish, takes back the edits it passed on whose copies went back, reports
// the failure and, for a copy of reet's files, waits before trying this
// folder again.
func (r *reconciler) failInstall(f *folderRun, a store.DesiredSkill, detail string, moved []movedCopy, edits []store.SkillReportEntry) {
	var left []movedCopy
	restored := map[string]bool{}
	// Nothing goes back through a folder that has moved.
	guard := r.writable(f)
	for i := len(moved) - 1; i >= 0; i-- {
		m := moved[i]
		err := guard
		if err == nil {
			err = errors.New(m.original + " is taken")
			if _, statErr := os.Lstat(m.original); errors.Is(statErr, fs.ErrNotExist) {
				err = moveEntry(m.backup, m.original)
			}
		}
		switch {
		case err != nil && m.own:
			// reet's own copy is no one's work: it goes, and the skill is
			// installed again next time.
			detail += "; reet's copy that was there could not be put back and is installed again next time: " + err.Error()
			_ = removeSetAside(filepath.Dir(m.backup))
		case err != nil:
			detail += "; the copy that was there stays in " + r.tilde(m.backup) + ": " + err.Error()
			left = append([]movedCopy{m}, left...)
		case m.own:
			_ = removeSetAside(filepath.Dir(m.backup))
		default:
			restored[r.tilde(m.backup)] = true
		}
		delete(r.digests, m.original)
	}
	// An edit whose copy is back in place was never replaced. One whose copy
	// stays in its backup is still news: the person's edit lives only there.
	for _, e := range edits {
		if restored[e.Backup] && r.retract != nil {
			r.retract(e)
		}
	}
	if !f.linked {
		r.failedInstall(f, a, detail)
	}
	r.fail(f.label, f.rel, a, detail, r.firstBackup(left))
}

// stage fetches and checks a's files, once a pass, and writes them into a
// staging folder beside where the folder really is, so the install is a
// rename. A missing folder is made first (see makeFolder). The staged copy
// must read back with a's digest.
func (r *reconciler) stage(f *folderRun, a store.DesiredSkill) (string, error) {
	lower := skillKey(a.Name)
	b, ok := r.bundles[lower]
	if !ok {
		if b.err = r.ctx.Err(); b.err == nil {
			b.files, b.err = r.fetch(r.ctx, a)
		}
		if b.err == nil {
			b.files, b.err = checkSkillFiles(b.files, a.Digest)
		}
		r.bundles[lower] = b
	}
	if b.err != nil {
		return "", b.err
	}
	if err := r.makeFolder(f); err != nil {
		return "", err
	}
	staging, err := r.stageIn(f, filepath.Dir(f.real), b.files)
	if err != nil && f.parent != filepath.Dir(f.real) {
		// The real folder may be a mount root, or sit in a folder this user
		// cannot write in. Beside the folder under home works then, and the
		// install reads back what lands if it had to copy. It is staged in
		// the parent by the resolved path stageIn checks, so a parent pointed
		// elsewhere after the check does not get it.
		staging, err = r.stageIn(f, f.parent, b.files)
	}
	if err != nil {
		return "", err
	}
	// On a disk that does not keep files exactly (fixed modes on SMB, exFAT
	// or some FUSE mounts), reet's copy would read as changed on every pass
	// and be replaced again each time. Nothing present is touched then.
	if got, err := readBackDigest(staging); err != nil || got != a.Digest {
		os.RemoveAll(staging)
		return "", errNoReadBack
	}
	return staging, nil
}

// makeFolder makes a managed folder that is missing, only where the pass
// found it would be, and lets the pass write in it. A folder that exists is
// left as it is.
func (r *reconciler) makeFolder(f *folderRun) error {
	if f.real != "" {
		return nil
	}
	moved := errors.New(f.label + " would not be made where reet expected; it is tried again next time")
	if resolvePath(f.dir) != f.planned {
		return moved
	}
	if err := os.MkdirAll(f.dir, 0755); err != nil {
		return err
	}
	real, err := resolveLinks(f.dir)
	if err != nil || real != f.planned {
		return moved
	}
	f.real, r.allowed[real] = real, true
	if f.rel == sharedSkillsDir {
		r.sharedReal = real
	}
	return nil
}

// stageIn writes files into a new staging folder in dir, beside the folder,
// only while the folder and its parent are still where the pass found them:
// the fetch, or a first try elsewhere, may have given them time to move.
func (r *reconciler) stageIn(f *folderRun, dir string, files []skillbundle.ContentFile) (string, error) {
	if err := r.writable(f); err != nil {
		return "", err
	}
	return stageSkillFiles(dir, files)
}

// link makes a link in the folder that is really at real to reet's copy
// source in ~/.agents/skills, relative from where the folder really is, so
// it holds when the folder is itself a link.
func (r *reconciler) link(real, source string) error {
	if r.sharedReal == "" {
		return errors.New("~/" + sharedSkillsDir + " is not there to link to")
	}
	canonical := filepath.Join(r.sharedReal, source)
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		return fmt.Errorf("installed %s not found in the shared skills folder: %w", source, err)
	}
	target, err := filepath.Rel(real, canonical)
	if err != nil {
		return err
	}
	return os.Symlink(target, filepath.Join(real, source))
}

// backup moves dir/name into the dated backups beside dir and returns where
// it went. A path comes back with an error when the backup is whole but part
// of the original is still there: the skill was not taken off.
func (r *reconciler) backup(dir, name string) (string, error) {
	p := filepath.Join(dir, name)
	if err := r.movable(p, name); err != nil {
		return "", err
	}
	dest, err := reconcileBackup(dir, name, r.now)
	delete(r.digests, p)
	// A move whose index could not be written still moved the copy; it is
	// listed by its folder name instead, and backupSkill says nothing of it.
	return dest, err
}

// movable is the last guard before an entry p, named name, is moved: one
// that is or holds a managed folder is never moved, whatever the folders
// around it. A link moves as a link, and takes nothing with it.
func (r *reconciler) movable(p, name string) error {
	if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink == 0 {
		real := resolvePath(p)
		for _, root := range r.roots {
			if within(root.real, real) {
				return errors.New(name + " holds " + root.label + ", so reet leaves it alone")
			}
		}
	}
	return nil
}

// setAside moves reet's own copy at p, named name, into a new private
// folder beside staging and returns where it went. An interrupted pass
// leaves that folder to clearStaging, and the skill is installed again.
func (r *reconciler) setAside(staging, name, p string) (string, error) {
	if err := r.movable(p, name); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Dir(staging), ".reet-private-old-")
	if err != nil {
		return "", err
	}
	aside := filepath.Join(dir, name)
	if err := moveEntry(p, aside); err != nil {
		// Only reet's own files were copied there, if any.
		_ = os.RemoveAll(dir)
		return "", err
	}
	delete(r.digests, p)
	return aside, nil
}

// keptName is the name a private set-aside folder takes when the edited copy
// in it can go neither into a backup nor back: one no clean-up removes.
func keptName(dir string) string {
	return filepath.Join(filepath.Dir(dir), strings.Replace(filepath.Base(dir), ".reet-private-old-", ".reet-kept-", 1))
}

// readAgain reads the digests of a copy set aside at p, never from what the
// pass read before, or says it is a link: a link moves as a link and holds no
// one's files, so it needs no backup.
func readAgain(p string) (copyDigest, bool) {
	st, err := os.Lstat(p)
	if err != nil {
		return copyDigest{}, false
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return copyDigest{}, true
	}
	return readCopyDigest(p), false
}

// editedEntry is the news of a copy, name, that was changed on this machine
// and is now in the backup dest.
func (r *reconciler) editedEntry(f *folderRun, a store.DesiredSkill, name string, was copyDigest, dest string) store.SkillReportEntry {
	e := store.SkillReportEntry{Folder: f.label, Name: name, State: "edited", Digest: a.Digest, Backup: r.tilde(dest)}
	if was.all == "" {
		e.Detail = "reet could not read this copy"
		if was.why != "" {
			e.Detail += ": " + was.why
		}
	}
	return e
}

// tilde writes p as a ~/ path when it is under home.
func (r *reconciler) tilde(p string) string {
	rel, err := filepath.Rel(r.home, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p
	}
	return "~/" + filepath.ToSlash(rel)
}
