package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// skillInventory is the report of a machine that may not write: what the
// managed folders hold, changing nothing. Every copy of an Active or removed
// name is reported under that name, in any case: an Active copy that is reet's
// is installed and one that differs has failed; a removed name still present
// is installed, so the controller does not take it for gone. Only other
// skills are unknown. A folder the pass would leave alone says so, as it does
// in a pass.
func skillInventory(home string, d store.DesiredState, unmanaged []string) store.SkillReport {
	active, removals, refused := checkDesired(d)
	want := map[string]store.DesiredSkill{}
	for _, a := range active {
		want[skillKey(a.Name)] = a
	}
	gone := map[string]string{}
	for _, rm := range removals {
		gone[skillKey(rm.Name)] = rm.Name
	}
	claimed := claimedNames(active, removals, refused)
	rep := store.SkillReport{Version: d.Version, Blocked: "allow-apply", Entries: refused}
	if !filepath.IsAbs(home) {
		return rep
	}
	r := &reconciler{home: home, digests: map[string]copyDigest{}, entries: refused}
	roots := managedRoots(home, unmanaged)
	if roots[0].handled() {
		r.sharedReal = roots[0].real
	}
	for _, i := range reconcileOrder {
		f, root := newFolderRun(home, i, roots[i]), roots[i]
		if root.why != "" {
			r.leftAlone(f, root.why, active, removals)
			continue
		}
		if !root.handled() {
			continue
		}
		names, err := skillEntries(f.dir)
		if err != nil {
			// Reporting nothing would read as every removal done.
			r.failAll(f, active, removals, "cannot read "+f.label+": "+err.Error())
			continue
		}
		for _, lower := range slices.Sorted(maps.Keys(names)) {
			for _, name := range names[lower] {
				if a, ok := want[lower]; ok {
					if r.sameAs(f, name, a.Digest) {
						r.add(f.label, a.Name, "installed", a.Digest, "", "")
					} else {
						r.add(f.label, a.Name, "failed", "", "allow-apply is off", "")
					}
				} else if removed, ok := gone[lower]; ok {
					r.add(f.label, removed, "installed", r.copyAt(f, name).all, "", "")
				} else if digest, ok := r.skillAt(f, name); ok && !claimed[lower] {
					r.add(f.label, name, "unknown", digest, "", "")
				}
			}
		}
	}
	rep.Entries = r.entries
	return rep
}

// controllerBundles fetches an Active skill's revision from the controller,
// checking it as every private install does.
func controllerBundles(c agentConfig) bundleFetcher {
	return func(ctx context.Context, s store.DesiredSkill) ([]skillbundle.ContentFile, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// The download is named by bundle and revision; the skill's name,
		// which may hold a space or any letter, names only its folder.
		source := "private:" + s.Bundle + ":" + s.Revision + ":" + s.Digest
		return privateSkillFiles(c, store.SyncSkill{Slug: s.Bundle, SourceType: "private", Source: source})
	}
}

// desiredCache is <config>.desired: the last desired state a poll carried,
// with the controller and machine it was for.
type desiredCache struct {
	Server  string             `json:"server"`
	Agent   string             `json:"agent"`
	Desired store.DesiredState `json:"desired"`
}

// readDesiredSkills returns the desired state the last poll that carried one
// left, or nil. One kept for another controller or enrollment is not used.
func readDesiredSkills(config string, c agentConfig) *store.DesiredState {
	b, err := os.ReadFile(config + ".desired")
	if err != nil {
		return nil
	}
	var kept desiredCache
	if json.Unmarshal(b, &kept) != nil || kept.Server != c.Server || kept.Agent != c.ID {
		return nil
	}
	return &kept.Desired
}

// unsentCache is <config>.unsent: entries no report has delivered yet that a
// later pass would not report again, with the controller and machine they
// are for.
type unsentCache struct {
	Server  string                   `json:"server"`
	Agent   string                   `json:"agent"`
	Entries []store.SkillReportEntry `json:"entries"`
}

// unsentKept bounds new work while reports fail: with this many records not
// yet acknowledged, the pass makes no backup that would need another. A
// record is never dropped to make room. It is room for a whole library.
const unsentKept = 4096

// readUnsentSkills reads the records kept until reported. They belong to
// this machine's enrollment, whatever address the controller had: a
// controller that moved (reet agent set-server) keeps the enrollment and
// gets them. Another enrollment's are not used.
func readUnsentSkills(config string, c agentConfig) []store.SkillReportEntry {
	b, err := os.ReadFile(config + ".unsent")
	if err != nil {
		return nil
	}
	var kept unsentCache
	if json.Unmarshal(b, &kept) != nil || kept.Agent != c.ID {
		return nil
	}
	return kept.Entries
}

// withUnsent adds the entries kept until delivered: what earlier reports
// carried but never delivered, and news this pass passed on that its report
// does not carry, such as an edit whose skill then failed. Each
// goes just before this report's entry for the same skill and folder, which
// the controller records last, or at the end. An installed entry of the same
// revision says nothing an unsent edit does not, so it is left out.
func withUnsent(rep store.SkillReport, unsent []store.SkillReportEntry) store.SkillReport {
	// An entry this report already carries is not added twice.
	unsent = slices.DeleteFunc(slices.Clone(unsent), func(u store.SkillReportEntry) bool { return slices.Contains(rep.Entries, u) })
	if len(unsent) == 0 {
		return rep
	}
	key := func(e store.SkillReportEntry) string { return e.Folder + "\x00" + skillKey(e.Name) }
	waiting := map[string][]store.SkillReportEntry{}
	for _, u := range unsent {
		waiting[key(u)] = append(waiting[key(u)], u)
	}
	entries := make([]store.SkillReportEntry, 0, len(rep.Entries)+len(unsent))
	for _, e := range rep.Entries {
		before := waiting[key(e)]
		delete(waiting, key(e))
		entries = append(entries, before...)
		if n := len(before); n > 0 && e.State == "installed" && before[n-1].State == "edited" && before[n-1].Digest == e.Digest {
			continue
		}
		entries = append(entries, e)
	}
	for _, u := range unsent {
		if _, left := waiting[key(u)]; left {
			entries = append(entries, u)
		}
	}
	rep.Entries = entries
	return rep
}

// readInstalledSkills reads what reet last installed. A file that cannot be
// read as that is moved aside and said so, and the pass starts afresh: a
// copy that differs from reet's is then reported edited once.
func readInstalledSkills(config string, now time.Time, out io.Writer) map[string]string {
	installed := map[string]string{}
	b, err := os.ReadFile(config + ".installed")
	if errors.Is(err, fs.ErrNotExist) {
		return installed
	}
	if err == nil && json.Unmarshal(b, &installed) == nil && installed != nil {
		return installed
	}
	if err != nil {
		fmt.Fprintf(out, "Skills: could not read %s.installed (%v); every copy is checked afresh.\n", config, err)
		return map[string]string{}
	}
	aside := fmt.Sprintf("%s.installed.corrupt-%d", config, now.UnixMilli())
	if err := os.Rename(config+".installed", aside); err != nil {
		fmt.Fprintf(out, "Skills: %s.installed is damaged and could not be moved aside (%v); every copy is checked afresh.\n", config, err)
	} else {
		fmt.Fprintf(out, "Skills: %s.installed was damaged and is now %s; every copy is checked afresh.\n", config, filepath.Base(aside))
	}
	return map[string]string{}
}

// skillReportsSent holds, per enrollment file, the last skill report this
// process posted, so an unchanged report is not sent again.
var skillReportsSent = struct {
	sync.Mutex
	last map[string]string
}{last: map[string]string{}}

// reconcileAgentSkills runs one reconcile with fresh, the desired state this
// poll carried, or else cached, the one an earlier poll left. With neither it
// does nothing. With allow-apply off it only reports what is there. retry
// names skills someone asked to have tried again: their waits end, so this
// pass tries them, and its report is sent even if it says what the last did,
// so the controller hears how the retry went.
func reconcileAgentSkills(ctx context.Context, c agentConfig, config string, fresh, cached *store.DesiredState, retry []string, removals, forceRemovals []store.OwnCopyRemoval, readCopies []store.OwnCopyReadRequest, version string, now time.Time, out io.Writer) error {
	var errs []error
	d := cached
	if fresh != nil {
		d = fresh
		was, _ := json.Marshal(cached)
		is, _ := json.Marshal(fresh)
		if !bytes.Equal(was, is) {
			if err := writePrivate(config+".desired", desiredCache{Server: c.Server, Agent: c.ID, Desired: *fresh}); err != nil {
				errs = append(errs, fmt.Errorf("could not keep the skills this machine should have: %w", err))
			}
		}
	}
	if d == nil {
		return nil
	}
	if len(retry) > 0 {
		endWaits(c.Home, retry)
		skillReportsSent.Lock()
		delete(skillReportsSent.last, config)
		skillReportsSent.Unlock()
	}
	// Read the local opt-in fresh, so allow-apply takes effect on the next
	// cycle without restarting the agent.
	local, err := loadAgentConfig(config)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	unsent := readUnsentSkills(config, c)
	keepUnsent := func() {
		if err := writePrivate(config+".unsent", unsentCache{Server: c.Server, Agent: c.ID, Entries: unsent}); err != nil {
			errs = append(errs, fmt.Errorf("could not keep what this pass did until it is reported: %w", err))
		}
	}
	var rep store.SkillReport
	foreign := false
	var ownerErr error
	if local.AllowApply && !local.Locked {
		var ours bool
		// Which connector keeps this folder is not known on an error, so
		// nothing is changed; the next pass asks again.
		ours, ownerErr = homeOwner(c.Home, config, c.Projects, now)
		foreign = ownerErr == nil && !ours
	}
	if local.AllowApply && !local.Locked && !foreign && ownerErr == nil {
		installed := readInstalledSkills(config, now, out)
		// Removals follow the same local gates as a reconcile: a copy is taken
		// out only where this machine would make a change on its own.
		outcomes := processOwnCopyRemovals(c.Home, removals, d, out)
		outcomes = append(outcomes, processOwnCopyRemovals(c.Home, forceRemovals, d, out)...)
		if len(outcomes) > 0 {
			// The report after a removal says what happened, even if it reads
			// as the last one did.
			skillReportsSent.Lock()
			delete(skillReportsSent.last, config)
			skillReportsSent.Unlock()
		}
		// Each edit or removal is kept the moment its backup is made, so an
		// agent stopped before the report still reports it.
		removalResults := map[string]string{}
		for _, o := range outcomes {
			key := "~/" + strings.TrimPrefix(o.Folder, "~/") + "\x00" + skillKey(o.Name)
			if o.Detail != "" {
				removalResults[key] = o.Detail
			} else {
				delete(removalResults, key)
			}
		}
		opts := reconcileOptions{unmanaged: c.Projects, removalResults: removalResults,
			room: func() bool { return len(unsent) < unsentKept },
			news: func(e store.SkillReportEntry) {
				unsent = append(unsent, e)
				keepUnsent()
			},
			retract: func(e store.SkillReportEntry) {
				if i := slices.Index(unsent, e); i >= 0 {
					unsent = slices.Delete(unsent, i, i+1)
					keepUnsent()
				}
			}}
		var next map[string]string
		rep, next = reconcileWith(ctx, c.Home, *d, installed, controllerBundles(c), now, opts)
		if !maps.Equal(installed, next) {
			if err := writePrivate(config+".installed", next); err != nil {
				errs = append(errs, err)
			}
		}
		errs = append(errs, processOwnCopyReads(ctx, c, c.Home, readCopies, version, out)...)
	} else {
		rep = skillInventory(c.Home, *d, c.Projects)
	}
	if ownerErr != nil {
		// The machine is not blocked, so the report says why each skill not in
		// place is not, and the error is returned too, for the local status.
		rep = ownerUnknown(rep, *d, ownerErr)
		errs = append(errs, ownerErr)
	}
	if foreign {
		rep.Blocked = "other-enrolment"
		for i := range rep.Entries {
			if rep.Entries[i].Detail == "allow-apply is off" {
				rep.Entries[i].Detail = "another reet connector keeps this home folder"
			}
		}
	}
	if local.Locked {
		// Installs wait for the owner to unlock, even with allow-apply on.
		rep.Blocked = "locked"
		for i := range rep.Entries {
			if rep.Entries[i].Detail == "allow-apply is off" {
				rep.Entries[i].Detail = terminalproto.LockedSentence
			}
		}
	}
	rep.Notes = customConfigNotes(c.Home)
	var undelivered []string
	sent := capSkillReport(withUnsent(rep, unsent), d.Remove)
	if err := postSkillReport(ctx, c, config, sent, version); err != nil {
		errs = append(errs, err)
	} else if unsent = slices.DeleteFunc(unsent, func(u store.SkillReportEntry) bool { return slices.Contains(sent.Entries, u) }); len(unsent) > 0 {
		// A report cut to the cap left these out; they wait for the next.
		keepUnsent()
	} else if err := os.Remove(config + ".unsent"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// The controller has every entry kept there now.
		errs = append(errs, err)
	}
	// Until the controller has heard of them, these backups may hold the
	// only copy of someone's work.
	for _, u := range unsent {
		if u.Backup != "" {
			undelivered = append(undelivered, fromTilde(c.Home, u.Backup))
		}
	}
	if local.AllowApply && !foreign && ownerErr == nil {
		errs = append(errs, pruneBackups(c.Home, now, c.Projects, undelivered...))
	}
	return errors.Join(errs...)
}

// ownerUnknown turns the inventory rep of a pass that could not tell which
// connector keeps the home folder into its report: nothing is blocked, and
// every Active skill not in place is failed with the cause, including one
// that no folder holds, under ~/.agents/skills, where it would go first.
func ownerUnknown(rep store.SkillReport, d store.DesiredState, cause error) store.SkillReport {
	detail := "reet could not check which connector keeps this home folder: " + cause.Error()
	rep.Blocked = ""
	seen := map[string]bool{}
	for i, e := range rep.Entries {
		seen[skillKey(e.Name)] = true
		if e.Detail == "allow-apply is off" {
			rep.Entries[i].Detail = detail
		}
	}
	active, _, _ := checkDesired(d)
	for _, a := range active {
		if !seen[skillKey(a.Name)] {
			rep.Entries = append(rep.Entries, store.SkillReportEntry{Folder: "~/" + sharedSkillsDir, Name: a.Name, State: "failed", Detail: detail})
		}
	}
	return rep
}

// homeOwnerFile names, in one line, the settings file of the connector that
// keeps a home folder's skills in step with a library.
const homeOwnerFile = ".agents/.reet-owner"

// The connector that keeps a home folder refreshes the owner file's time when
// it is older than ownerRefresh. One not refreshed for ownerStale belongs to
// a connector that has stopped, though its settings file may still be on
// disk, and another connector takes the home over.
const (
	ownerRefresh = time.Minute
	ownerStale   = 10 * time.Minute
)

// homeOwner says whether the connector with settings file config keeps home's
// skills at now. Two connectors on one home folder would each undo the other,
// so the first to write ~/.agents/.reet-owner keeps it. A file that names this
// one is refreshed; one that is empty, names a settings file that is gone, or
// has not been refreshed for ownerStale is taken over; one that names another
// settings file that exists is left alone. Only a connector that may write
// calls this: it makes ~/.agents when the file is missing. Nothing is made or
// written through a ~/.agents that is a link, or in one the pass leaves alone
// (see managedRoots, with unmanaged the enrolled projects): the pass changes
// nothing there, so it is ours. A link in place of the file is neither
// followed nor written through; it is an error, and so is anything else that
// is not a plain file.
func homeOwner(home, config string, unmanaged []string, now time.Time) (ours bool, err error) {
	agents := filepath.Join(home, filepath.Dir(filepath.FromSlash(homeOwnerFile)))
	if st, err := os.Lstat(agents); err == nil && st.Mode()&os.ModeSymlink != 0 || managedRoots(home, unmanaged)[0].why != "" {
		return true, nil
	}
	path := filepath.Join(home, filepath.FromSlash(homeOwnerFile))
	st, err := os.Lstat(path)
	existing := false // a file that is stale or names a settings file that is gone
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, fmt.Errorf("could not read %s: %w", path, err)
	case !st.Mode().IsRegular():
		return false, fmt.Errorf("%s is not a plain file, so reet cannot tell which connector keeps this home folder", path)
	default:
		b, err := os.ReadFile(path)
		if err != nil {
			return false, fmt.Errorf("could not read %s: %w", path, err)
		}
		named := strings.TrimSpace(string(b))
		if named == config || named != "" && sameFile(named, config) {
			if now.Sub(st.ModTime()) > ownerRefresh {
				if err := os.Chtimes(path, now, now); err != nil {
					return false, fmt.Errorf("could not refresh %s: %w", path, err)
				}
			}
			return true, nil
		}
		if named != "" && filepath.IsAbs(named) && now.Sub(st.ModTime()) < ownerStale {
			if _, err := os.Stat(named); err == nil {
				return false, nil
			} else if !errors.Is(err, fs.ErrNotExist) {
				return false, fmt.Errorf("could not check the settings file %s names: %w", path, err)
			}
		}
		existing = true
	}
	if err = os.Mkdir(agents, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
		return false, fmt.Errorf("could not write %s: %w", path, err)
	}
	// Made just now or there already: never written through a link.
	if st, err := os.Lstat(agents); err != nil || !st.IsDir() {
		return true, nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".reet-owner-*")
	if err != nil {
		return false, fmt.Errorf("could not write %s: %w", path, err)
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(config + "\n"); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0644)
	}
	if err != nil {
		return false, fmt.Errorf("could not write %s: %w", path, err)
	}
	ownerClaimHook()
	if existing {
		// A stale claim goes first; the claim below still fails if another
		// connector takes the home in the same moment.
		if err = os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("could not write %s: %w", path, err)
		}
	}
	// The claim is exclusive: it fails when the file is there, so two
	// connectors that start together on a home nobody keeps cannot both win.
	err = os.Link(f.Name(), path)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		// A disk that cannot link: an exclusive create names the same winner.
		var w *os.File
		if w, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644); err == nil {
			_, err = w.WriteString(config + "\n")
			if cerr := w.Close(); err == nil {
				err = cerr
			}
		}
	}
	if errors.Is(err, fs.ErrExist) {
		// Another connector claimed it first: it keeps the home unless the
		// file names this one after all.
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return false, fmt.Errorf("could not read %s: %w", path, rerr)
		}
		named := strings.TrimSpace(string(b))
		return named == config || named != "" && sameFile(named, config), nil
	}
	if err != nil {
		return false, fmt.Errorf("could not write %s: %w", path, err)
	}
	return true, nil
}

// ownerClaimHook runs just before the owner file is claimed; tests use it to
// let another connector claim the home in that moment.
var ownerClaimHook = func() {}

// sameFile is whether a and b are the same file on disk, however each is spelled.
func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	return err == nil && os.SameFile(sa, sb)
}

// customConfigNotes are the report's notes for a Claude Code or OpenCode
// folder set elsewhere, which reet leaves alone.
func customConfigNotes(home string) []string {
	custom := customConfigRoots(home)
	var notes []string
	for _, n := range []struct{ env, code string }{{"CLAUDE_CONFIG_DIR", store.SkillNoteCustomClaudeDir}, {"XDG_CONFIG_HOME", store.SkillNoteCustomXDGHome}} {
		if custom[n.env] != "" {
			notes = append(notes, n.code)
		}
	}
	return notes
}

// fromTilde turns a report's ~/ path back into the path under home.
func fromTilde(home, p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, filepath.FromSlash(rest))
	}
	return p
}

// postSkillReport sends rep, cut to the controller's cap, unless this process
// already sent the same one. It returns nil once the controller has it.
func postSkillReport(ctx context.Context, c agentConfig, config string, rep store.SkillReport, version string) error {
	b, err := json.Marshal(capSkillReport(rep, nil))
	if err != nil {
		return err
	}
	skillReportsSent.Lock()
	same := skillReportsSent.last[config] == string(b)
	skillReportsSent.Unlock()
	if same {
		return nil
	}
	if err := agentRequestContext(ctx, c, "/api/v2/sync/skills/report", json.RawMessage(b), nil, version); err != nil {
		return fmt.Errorf("skills report not sent; it is sent again next cycle: %w", err)
	}
	skillReportsSent.Lock()
	skillReportsSent.last[config] = string(b)
	skillReportsSent.Unlock()
	return nil
}

// skillReportMaxEntries is the most entries the controller takes in one
// report (internal/api skill_reconcile.go); a longer report is refused every
// time, so the agent never sends one.
const skillReportMaxEntries = 8192

// skillReportMaxBytes is the most a report's JSON body may take, well under
// the controller's 8 MiB body limit (skillReportMaxEntries KiB), so long
// details and paths cannot make a report it refuses every time.
const skillReportMaxBytes = 6 << 20

// skillReportCut is the entry that ends a report cut to the cap; the
// controller reads it as SkillReport.Cut.
var skillReportCut = store.SkillReportEntry{Name: store.SkillReportCutName, State: "failed", Detail: store.SkillReportCutDetail}

// capSkillReport keeps rep within skillReportMaxEntries and
// skillReportMaxBytes. Past either, the report
// carries entries in a stable order, by folder and name, that keeps each
// skill's entries in the order they were made: first every entry that names
// a backup, which may be the only record of someone's work; then every entry
// for a name on the removal list, whose absence would read as the machine
// confirming the removal; then the first of the rest; and last one failed
// entry saying some are not shown.
func capSkillReport(rep store.SkillReport, removals []store.DesiredRemoval) store.SkillReport {
	size := func(v any) int {
		b, _ := json.Marshal(v)
		return len(b) + 1 // and the comma before it
	}
	if len(rep.Entries) <= skillReportMaxEntries && size(rep) <= skillReportMaxBytes {
		return rep
	}
	entries := slices.Clone(rep.Entries)
	slices.SortStableFunc(entries, func(a, b store.SkillReportEntry) int {
		if c := strings.Compare(a.Folder, b.Folder); c != 0 {
			return c
		}
		return strings.Compare(skillKey(a.Name), skillKey(b.Name))
	})
	removing := map[string]bool{}
	for _, r := range removals {
		removing[skillKey(r.Name)] = true
	}
	wanted := []func(store.SkillReportEntry) bool{
		func(e store.SkillReportEntry) bool { return e.Backup != "" },
		func(e store.SkillReportEntry) bool { return removing[skillKey(e.Name)] },
		func(store.SkillReportEntry) bool { return true },
	}
	room := skillReportMaxEntries - 1
	bytesLeft := skillReportMaxBytes - size(store.SkillReport{Version: rep.Version, Blocked: rep.Blocked, Entries: []store.SkillReportEntry{skillReportCut}})
	keep := make([]bool, len(entries))
	for _, wants := range wanted {
		for i, e := range entries {
			if room > 0 && !keep[i] && wants(e) {
				if n := size(e); n <= bytesLeft {
					keep[i] = true
					room--
					bytesLeft -= n
				}
			}
		}
	}
	kept := make([]store.SkillReportEntry, 0, skillReportMaxEntries)
	for i, e := range entries {
		if keep[i] {
			kept = append(kept, e)
		}
	}
	rep.Entries = append(kept, skillReportCut)
	return rep
}
