package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/ownfolders"
	"github.com/eyupio/reet.sh/internal/store"
)

// skillsProtocolHeader is how an agent says which skills protocol it speaks.
// At store.CurrentSkillsProtocol it makes its skills folders match the
// desired state on every poll and reports what it did; below it, it gets no
// skill work.
const skillsProtocolHeader = "X-Reet-Skills-Protocol"

const (
	// skillPollBodyLimit bounds a poll's body: the version the machine has.
	skillPollBodyLimit = 4 << 10
	// skillReportMaxEntries bounds one report: one entry for each of the
	// 1,024 skills reet can hold in each of the four managed folders, with as
	// much again for skills found there. The agent never sends more.
	skillReportMaxEntries = 8192
	// skillReportBodyLimit gives each of those entries up to 1 KiB.
	skillReportBodyLimit = skillReportMaxEntries << 10
	// skillPollKickEvery is how often polls may kick the copy worker for an
	// account. Reports kick it every time.
	skillPollKickEvery = 30 * time.Second
	// skillsProtocolMax is the largest protocol an agent may announce; a
	// header past it is no protocol at all.
	skillsProtocolMax = 999
)

// scanHomeAgents are the agents whose home skills folders an inventory scan
// reads (homeDirs in internal/scan): the four reet manages, and those of Codex, Pi,
// Antigravity and Copilot, which reet leaves alone.
var scanHomeAgents = map[string]bool{"agents": true, "claude": true, "cursor": true, "codex": true, "opencode": true, "pi": true, "antigravity": true, "copilot": true}

// scanMakesItems says, for each sighting in an inventory scan, whether it may
// make a library item of a name the library does not have. An inventory scan
// only reports what a machine has: a skill in one of its home folders that
// reet does not know is New on a machine, from a skills report, until the
// person keeps it, so the scan makes nothing of it, whichever skills protocol
// the machine speaks. That holds after a deleted name is forgotten too: a
// machine that still has it does not quietly bring it back as Active. Codex's
// folder is left alone, so a skill only there appears nowhere. The same goes
// for a skill one of the machine's lock files names with no folder (an item
// with a source and no folder, in a scan that names its machine), and for a
// skill in a project folder (R45). A folder the person scans with --dir
// (agent "other") and names typed into the import are the person's choice and
// keep today's import. A sighting of a name the library has still joins it.
func scanMakesItems(item importItem, machine string) bool {
	// A project folder is neither scanned for new skills nor written (R45):
	// a sighting there only joins a skill the library has.
	if item.Host != "" && item.Project != "" {
		return false
	}
	home := item.Host != "" && scanHomeAgents[item.Agent]
	locked := strings.TrimSpace(machine) != "" && item.Host == "" && item.Agent == "" && strings.TrimSpace(item.Source) != ""
	return !home && !locked
}

func (s *server) registerSkillReconcile(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v2/sync/skills/report", s.requireWriter(s.reportSkills))
	mux.HandleFunc("GET /api/v2/sync/skills", s.syncSkillsState)
	mux.HandleFunc("GET /api/v2/sync/skills/compare", s.compareSharedSkillFiles)
	mux.HandleFunc("GET /api/v2/sync/skills/core-add", s.coreAddReceipt)
	mux.HandleFunc("POST /api/v2/sync/skills/core-add", s.requireWriter(s.requestCoreAdd))
	mux.HandleFunc("POST /api/v2/sync/skills/core-add/claim", s.claimCoreAdd)
	mux.HandleFunc("POST /api/v2/sync/skills/core-add/validate", s.validateCoreAdd)
	mux.HandleFunc("POST /api/v2/sync/skills/core-add/result", s.finishCoreAdd)
	mux.HandleFunc("GET /api/v2/sync/skills/core-restore", s.coreRestoreReceipt)
	mux.HandleFunc("POST /api/v2/sync/skills/core-restore", s.requireWriter(s.requestCoreRestore))
	mux.HandleFunc("GET /api/v2/sync/skills/core", s.readCoreSkills)
	mux.HandleFunc("PUT /api/v2/sync/skills/core", s.requireWriter(s.saveCoreSkills))
	mux.HandleFunc("PATCH /api/v2/sync/skills/policy", s.requireWriter(s.changeMachineSkillPolicy))
	mux.HandleFunc("POST /api/v2/sync/skills/retry", s.requireWriter(s.retrySyncSkills))
	mux.HandleFunc("POST /api/v2/sync/skills/remove-copy", s.requireWriter(s.removeOwnCopy))
	mux.HandleFunc("POST /api/v2/sync/skills/compare-copy", s.requireWriter(s.compareOwnCopy))
	mux.HandleFunc("GET /api/v2/sync/skills/compare-copy", s.requireWriter(s.ownCopyComparison))
	mux.HandleFunc("POST /api/v2/sync/skills/use-copy", s.requireWriter(s.useOwnCopyAsLibrary))
	mux.HandleFunc("POST /api/v2/sync/skills/dismiss-copy", s.requireWriter(s.dismissOwnCopy))
	mux.HandleFunc("POST /api/v2/sync/skills/undo-dismiss-copy", s.requireWriter(s.undoDismissOwnCopy))
	mux.HandleFunc("POST /api/v2/sync/skills/own-copy-files", s.uploadOwnCopyFiles)
}

// removeOwnCopy asks a machine to remove one library skill's copy from one
// agent's own skills folder. The machine compares the copy with the library's
// before it removes anything, and refuses a copy that differs.
func (s *server) removeOwnCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID string `json:"agentId"`
		Folder  string `json:"folder"`
		Name    string `json:"name"`
		Force   bool   `json:"force"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if !ownfolders.Has(in.Folder) {
		writeErrCode(w, 400, errInvalidArgument, "folder", "That is not an agent's own skills folder.", "")
		return
	}
	if !ownfolders.ValidName(in.Name) {
		writeErrCode(w, 400, errInvalidArgument, "name", "That is not a plain skill name.", "")
		return
	}
	var err error
	if in.Force {
		err = s.st.RequestOwnCopyForceRemovalFor(s.uid(r), in.AgentID, in.Folder, in.Name, time.Now())
	} else {
		err = s.st.RequestOwnCopyRemovalFor(s.uid(r), in.AgentID, in.Folder, in.Name, time.Now())
	}
	var refused store.ErrOwnCopyRemovalRefused
	switch {
	case errors.Is(err, store.ErrNoSuchMachine):
		writeErrCode(w, 404, errMachineNotFound, "agentId", err.Error(), "")
		return
	case errors.As(err, &refused):
		writeErrCode(w, 409, errConflict, "", err.Error(), "")
		return
	case err != nil:
		writeFault(w, "could not ask that machine to remove the copy", err)
		return
	}
	s.eventRequest(r, "sync-skills-remove-copy", "", map[string]any{"agent": in.AgentID, "folder": in.Folder, "name": in.Name, "force": in.Force})
	writeJSON(w, 202, map[string]any{"folder": in.Folder, "name": in.Name, "force": in.Force})
}

// syncActivityShown is how many activity lines the Sync page shows.
const syncActivityShown = 50

// syncSkillsState is the Sync page: each machine, what it is doing, and what
// the machines did, newest first. work is what the Skills page's header
// counts, for the page's one sentence; active is how many skills go on every
// machine.
func (s *server) syncSkillsState(w http.ResponseWriter, r *http.Request) {
	uid, now := s.uid(r), time.Now()
	machines, err := s.st.SyncMachinesFor(uid, now)
	if err != nil {
		writeFault(w, "could not read the skills on that machine", err)
		return
	}
	work, err := s.st.SkillWorkFor(uid, now)
	if err != nil {
		writeFault(w, "could not read the skills on that machine", err)
		return
	}
	desired, err := s.st.DesiredSkillsFor(uid, now)
	if err != nil {
		writeFault(w, "could not read the skills on that machine", err)
		return
	}
	activity, err := s.st.SkillActivityFor(uid, syncActivityShown)
	if err != nil {
		writeFault(w, "could not read the skills on that machine", err)
		return
	}
	writeJSON(w, 200, map[string]any{"machines": machines, "activity": activity, "work": work, "active": len(desired.Active)})
}

// retrySyncSkills asks a machine to try failed skills again on its next poll.
func (s *server) retrySyncSkills(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID string   `json:"agentId"`
		Names   []string `json:"names"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	names, err := s.st.RequestSkillRetryFor(s.uid(r), in.AgentID, in.Names, time.Now())
	var refused store.SkillRetryRefused
	switch {
	case errors.Is(err, store.ErrNoSuchMachine):
		writeErrCode(w, 404, errMachineNotFound, "agentId", err.Error(), "")
		return
	case errors.As(err, &refused) && len(in.Names) == 0:
		writeErrCode(w, 400, errInvalidArgument, "names", err.Error(), "")
		return
	case errors.As(err, &refused):
		writeErrCode(w, 409, errConflict, "", err.Error(), "")
		return
	case err != nil:
		writeFault(w, "could not try the skills on that machine again", err)
		return
	}
	s.eventRequest(r, "sync-skills-retry", "", map[string]any{"agent": in.AgentID, "names": names})
	writeJSON(w, 200, map[string]any{"names": names})
}

// announcedSkillsProtocol is the skills protocol the request's agent speaks:
// what it announced, or 0 for one that says nothing or what it cannot be. A
// protocol newer than this controller's is kept as it is, so the machine can
// be shown as needing a newer controller.
func announcedSkillsProtocol(r *http.Request) int {
	p, err := strconv.Atoi(r.Header.Get(skillsProtocolHeader))
	if err != nil || p < 0 || p > skillsProtocolMax {
		return 0
	}
	return p
}

// skillsAgentIdentity is agentIdentity for a poll or a skills report, which
// also records the skills protocol the machine's running build announced: it
// changes when reet on the machine is updated or put back. Only these two
// read it; an agent's other requests do not send it.
func (s *server) skillsAgentIdentity(w http.ResponseWriter, r *http.Request) (store.SyncAgent, bool) {
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return a, false
	}
	if protocol := announcedSkillsProtocol(r); protocol != a.SkillsProtocol {
		if err := s.st.SetAgentSkillsProtocolFor(s.uid(r), a.ID, protocol); err != nil {
			writeFault(w, "could not change the skills on that machine", err)
			return a, false
		}
		a.SetSkillsProtocol(protocol)
	}
	return a, true
}

// pollSkillsAgent answers the poll of an agent on the current skills
// protocol, or a newer one. It is sent its update job, if one is queued, and
// never another kind: its skills follow the desired state, which it is sent
// whenever its version differs from the one the machine has. A paused machine
// does no skill work, so it is sent none, and neither is one newer than this
// controller, whose desired state it may not read as this controller means
// it. Polls also make sure, at most every skillPollKickEvery, that reet is
// getting a copy of any skill it has none of.
func (s *server) pollSkillsAgent(w http.ResponseWriter, r *http.Request, a store.SyncAgent) {
	var in struct {
		SkillsVersion string `json:"skillsVersion"`
	}
	if !decodeAgentJSON(w, r, skillPollBodyLimit, &in, "Invalid or oversized poll.") {
		return
	}
	uid := s.uid(r)
	wireAgent := a
	if a.SkillPolicy != store.SkillPolicyLegacy {
		// Current and older protocol-2 connectors reuse cached desired state
		// when the reply omits desired. A mismatched reply protocol tells them
		// to skip that pass, but still scan and receive software updates.
		wireAgent.SkillsProtocol = 0
		wireAgent.SkillsState = ""
	}
	reply := map[string]any{"agent": wireAgent}
	if r.Header.Get("X-Reet-Core-Add") == "1" && !a.Paused && a.SkillPolicy == store.SkillPolicyCore && a.SkillsProtocol == store.CurrentSkillsProtocol {
		if id, err := s.st.NextCoreAddFor(uid, a.ID, time.Now(), r.Header.Get("X-Reet-Core-Update") == "1"); err == nil && id != "" {
			reply["coreAdd"] = id
		} else if err == nil && r.Header.Get("X-Reet-Core-Restore") == "1" {
			// A restore travels as a Core change of its own kind; only a machine that knows the kind is offered one.
			if id, err := s.st.NextCoreRestoreFor(uid, a.ID, time.Now()); err == nil && id != "" {
				reply["coreAdd"] = id
			}
		}
	}
	onProtocol := !wireAgent.Paused && wireAgent.SkillsProtocol == store.CurrentSkillsProtocol
	if onProtocol {
		// Read before a job is claimed, so a failure here leaves no job
		// claimed that the machine was never told about.
		desired, err := s.st.DesiredSkillsFor(uid, time.Now())
		if err != nil {
			writeFault(w, "could not read the skills on that machine", err)
			return
		}
		if desired.Version != in.SkillsVersion {
			reply["desired"] = desired
		}
		if s.skillPollKicks.due(uid) {
			s.kickSkillCopies(uid)
		}
	}
	s.maybeAutoUpdateAgent(r, a)
	job, err := s.st.ClaimSyncJob(uid, a)
	if err != nil {
		writeFault(w, "could not change the skills on that machine", err)
		return
	}
	reply["job"] = job
	if onProtocol {
		// Asked once: a retry handed over is gone, whatever the machine
		// then does with it. Taken last, so a poll that fails before this
		// leaves them for the next one; if taking them fails, the job just
		// claimed is still told, and they wait.
		retry, err := s.st.TakeSkillRetriesFor(uid, a.ID)
		if err != nil {
			log.Printf("skill retries of %s: %v", a.ID, err)
		} else if len(retry) > 0 {
			reply["retry"] = retry
		}
		// Taken only from a machine that says it can act on them: an older
		// connector would ignore the field, and the request must survive
		// until an updated one asks again.
		if r.Header.Get("X-Reet-Remove-Copies") == "1" {
			removals, err := s.st.TakeOwnCopyRemovalsFor(uid, a.ID)
			if err != nil {
				log.Printf("own copy removals of %s: %v", a.ID, err)
			} else if len(removals) > 0 {
				reply["removeCopies"] = removals
			}
		}
		if r.Header.Get("X-Reet-Own-Copy-Actions") == "1" {
			force, err := s.st.TakeOwnCopyForceRemovalsFor(uid, a.ID)
			if err != nil {
				log.Printf("own copy force removals of %s: %v", a.ID, err)
			} else if len(force) > 0 {
				reply["forceRemoveCopies"] = force
			}
			reads, err := s.st.TakeOwnCopyReadsFor(uid, a.ID)
			if err != nil {
				log.Printf("own copy reads of %s: %v", a.ID, err)
			} else if len(reads) > 0 {
				reply["readCopies"] = reads
			}
		}
	}
	writeJSON(w, 200, reply)
}

// reportSkills takes what a machine did on its last reconcile, one entry per
// skill and folder. The report is the authenticated machine's own: the body
// names no machine. Its folders and backups are the machine's words, kept
// and shown, never used as paths here.
func (s *server) reportSkills(w http.ResponseWriter, r *http.Request) {
	a, ok := s.skillsAgentIdentity(w, r)
	if !ok {
		return
	}
	if a.SkillsProtocol < store.CurrentSkillsProtocol {
		writeErr(w, 400, fmt.Sprintf("Send %s: %d with a skills report.", skillsProtocolHeader, store.CurrentSkillsProtocol))
		return
	}
	if a.SkillsProtocol > store.CurrentSkillsProtocol {
		writeErr(w, 409, "reet on this machine is newer than this controller. Update the controller to take its skills report.")
		return
	}
	var rep store.SkillReport
	if !decodeAgentJSON(w, r, skillReportBodyLimit, &rep, "Invalid or oversized skills report.") {
		return
	}
	if len(rep.Entries) > skillReportMaxEntries {
		writeErr(w, 400, fmt.Sprintf("A skills report holds at most %d entries.", skillReportMaxEntries))
		return
	}
	uid := s.uid(r)
	if err := s.st.RecordSkillReportFor(uid, a.ID, rep, time.Now()); err != nil {
		writeFault(w, "could not change the skills on that machine", err)
		return
	}
	// A report from an already-issued legacy pass can carry a backup
	// receipt even after the setting changes, but does not start capture.
	if a.SkillPolicy == store.SkillPolicyLegacy {
		s.kickSkillCopies(uid)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// pollKicks spaces the copy worker kicks polls make, per account.
type pollKicks struct {
	mu   sync.Mutex
	now  func() time.Time // tests only
	last map[int64]time.Time
}

// due reports whether a poll for uid may kick the copy worker now, and if so
// counts this kick. The first poll may; later ones once skillPollKickEvery has
// passed since the last kick a poll made.
func (k *pollKicks) due(uid int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	at := time.Now()
	if k.now != nil {
		at = k.now()
	}
	if last, ok := k.last[uid]; ok && at.Sub(last) < skillPollKickEvery {
		return false
	}
	if k.last == nil {
		k.last = map[int64]time.Time{}
	}
	k.last[uid] = at
	return true
}
