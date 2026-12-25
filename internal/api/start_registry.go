package api

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// maxStartsRunning is how many starts one account may have that have not ended, on machines and in VMs alike.
	maxStartsRunning = 32
	// maxStartsEnded is how many ended starts one account has held for it. Of more the oldest go: first those that are
	// held past cloneKept with nothing for their person to see to, then those that no browser asked for.
	maxStartsEnded = 50
	// startKept is how long a start that waits for its person can still be read, and one that started for a browser,
	// which reads it only while its page is looked at. Any other that ended is kept for cloneKept, as a clone job is.
	startKept = 24 * time.Hour
)

// Where a start is as a whole.
const (
	startStarting = "starting"
	startPaused   = "paused"
	startStopping = "stopping"
	startStarted  = "started"
	startFailed   = "failed"
	startStopped  = "stopped"
)

// startRunning reports whether a start in this phase has still to end.
func startRunning(phase string) bool {
	return phase == startStarting || phase == startPaused || phase == startStopping
}

// sessionStarts holds every account's starts in memory by uid/request id, the prompts they carry with them. Each runs
// in its own goroutine under the server's lifetime context.
type sessionStarts struct {
	mu     sync.Mutex
	starts map[string]*heldStart
	closed bool
	active sync.WaitGroup
	tells  sync.WaitGroup // the waits of tellOfStart, each begun while its start still counts in active
	images startImages
	done   []string        // the starts whose images unlock deletes
	gone   map[string]bool // the accounts that were deleted, whose ids no other account gets
}

// heldStart is one start and how far it is. in, plan and created are as they were when it was held, but for YOLO, which
// its person's answer turns off in plan.launch; the rest changes under the registry's lock, through update, and is read
// from a copy.
type heldStart struct {
	in       sessionStartInput
	plan     sessionPlan
	created  time.Time
	marks    []stageMark
	phase    string
	pause    *startPause    // what it asks, exactly while it is paused
	clone    string         // its clone job's id, once there is one
	launched bool           // its session is being asked for: too late to stop
	ended    time.Time      // when the phase became one that has ended; of a started one, when its session was there
	vm       *startMachine  // the VM it made, once its code is in it
	project  string         // the project it starts in, once that is there
	failure  createFailure  // why it failed; of a stopped one only the sentence, which says what it left behind
	session  map[string]any // {id, agent_id, title, machine, agent, model, effort}
	applied  []startApplied
	already  bool
	messages []startMessage // what its person wrote to it, in order; holdMessage adds to them

	unanswered *terminalLaunch // of a failed one, the create it sent and cannot say what became of, as it was sent
	replaces   string          // the key of the failed start it tries again
	vmRemade   bool            // the VM of that one had gone
	dismissed  bool            // its person wants to see it no more, and whoever asked for it can still read it
	imagesGone bool            // of a failed one, its images made room for another start's or were lost
	read       time.Time       // when its own page last read it
}

func startKey(uid int64, requestID string) string {
	return strconv.FormatInt(uid, 10) + "/" + requestID
}

// agent is the machine that h's session is on: the VM that it made, or the machine it named.
func (h *heldStart) agent() string {
	if h.vm != nil {
		return h.vm.AgentID
	}
	return h.plan.agent
}

// dir is the folder that h's session was asked for in: the one its code lands in, or the one it named.
func (h *heldStart) dir() string {
	if h.plan.job != nil {
		return h.plan.job.dir()
	}
	return h.plan.launch.Dir
}

func (h *heldStart) copied() heldStart {
	c := *h
	c.marks, c.messages = slices.Clone(h.marks), slices.Clone(h.messages)
	return c
}

// answer is the start as MCP, Gaffer and the machine's command read it, who know of no pause and no stop.
func (h heldStart) answer() sessionStart {
	st := sessionStart{RequestID: h.in.RequestID, State: h.phase, Where: h.plan.where, From: h.plan.from,
		Sentence: h.failure.Sentence, Session: h.session, Applied: h.applied, Already: h.already}
	switch h.phase {
	case startPaused, startStopping:
		st.State = startStarting
	case startStopped:
		st.State, st.Sentence = startFailed, sentenceStartStopped
	case startStarted:
		return st
	}
	for _, m := range h.marks {
		switch m.Stage {
		case stageVM, stageConnect, stageClone, stageSkills:
			st.Stage = m.Stage
		}
	}
	return st
}

// add registers h under key, unless a start is there already: that one is returned, with fresh false. A fresh start
// must be run or dropped, and its run must call active.Done. It is errStartLimit when key's account already has
// maxStartsRunning starts that have not ended, errRetryUnavailable when the start it tries again is not there for it,
// and errImagesGone when that one's images are not.
func (r *sessionStarts) add(key string, h heldStart) (heldStart, bool, error) {
	r.mu.Lock()
	defer r.unlock()
	r.forget(time.Now())
	if held := r.starts[key]; held != nil {
		return held.copied(), false, nil
	}
	if r.closed {
		return heldStart{}, false, errClonesClosed
	}
	account, _, _ := strings.Cut(key, "/")
	running := 0
	for k, held := range r.starts {
		if startRunning(held.phase) && strings.HasPrefix(k, account+"/") {
			running++
		}
	}
	if running >= maxStartsRunning {
		return heldStart{}, false, errStartLimit
	}
	if h.replaces != "" {
		// Of two tries of one start only the first is held: it is about to take that start's place, or has done so.
		old := r.starts[h.replaces]
		if old == nil || r.triedAgain(h.replaces) {
			return heldStart{}, false, errRetryUnavailable
		}
		if old.imagesGone {
			return heldStart{}, false, errImagesGone
		}
	}
	if r.starts == nil {
		r.starts = map[string]*heldStart{}
	}
	r.starts[key] = &h
	r.active.Add(1)
	return h.copied(), true, nil
}

// triedAgain reports whether a start that tries the one under key again is held, and is about to take its place. Callers
// hold mu.
func (r *sessionStarts) triedAgain(key string) bool {
	for _, h := range r.starts {
		if h.replaces == key {
			return true
		}
	}
	return false
}

// letGo drops the ended start under key, and has its images deleted, unless a start that tries it again is about to take
// them over. Callers hold mu, and give it back with unlock.
func (r *sessionStarts) letGo(key string) {
	if !r.triedAgain(key) {
		r.done = append(r.done, key)
	}
	delete(r.starts, key)
}

// unlock gives mu back, and then deletes the images of the starts that needed theirs no more: no file is touched, and
// the images' own lock not taken, while mu is held.
func (r *sessionStarts) unlock() {
	done := r.done
	r.done = nil
	r.mu.Unlock()
	for _, key := range done {
		r.images.drop(key)
	}
}

// waits reports whether the start h has ended with something that its person has still to see: that it failed, or a
// message that is nowhere else.
func (h *heldStart) waits() bool {
	return (h.phase == startFailed || h.lostMessage()) && !h.dismissed
}

// forget drops the ended starts whose time is up at now, and those of an account that has too many (maxStartsEnded).
// Callers hold mu, and give it back with unlock.
func (r *sessionStarts) forget(now time.Time) {
	ended := map[string][]string{}
	for k, h := range r.starts {
		if startRunning(h.phase) {
			continue
		}
		kept := cloneKept
		if h.waits() || h.phase == startStarted && h.in.By == "browser" {
			kept = startKept
		}
		account, _, _ := strings.Cut(k, "/")
		if now.Sub(h.ended) > kept || r.gone[account] {
			r.letGo(k)
			continue
		}
		ended[account] = append(ended[account], k)
	}
	for _, keys := range ended {
		last := func(k string) int {
			switch h := r.starts[k]; {
			case now.Sub(h.ended) > cloneKept && !h.waits():
				return 0
			case h.in.By != "browser":
				return 1
			}
			return 2
		}
		slices.SortFunc(keys, func(a, b string) int {
			return cmp.Or(last(a)-last(b), r.starts[a].ended.Compare(r.starts[b].ended))
		})
		for _, k := range keys[:max(0, len(keys)-maxStartsEnded)] {
			r.letGo(k)
		}
	}
}

// forgetAccount lets go of all that uid, whose account was deleted, has here: its images, its ended starts, and each of
// the others once it has ended.
func (r *sessionStarts) forgetAccount(uid int64) {
	account := strconv.FormatInt(uid, 10)
	r.mu.Lock()
	if r.gone == nil {
		r.gone = map[string]bool{}
	}
	r.gone[account] = true
	r.forget(time.Now())
	r.unlock()
	// After that, as an image that came before it may be about to be kept.
	r.images.mu.Lock()
	defer r.images.mu.Unlock()
	for key := range r.images.sets {
		if strings.HasPrefix(key, account+"/") {
			r.images.remove(key)
		}
	}
}

// sweep is forget for the worker: an account that starts nothing more has its old starts dropped too, and the images
// that no start took.
func (r *sessionStarts) sweep(now time.Time) {
	r.mu.Lock()
	r.forget(now)
	r.unlock()
	r.images.sweep(now)
}

func (r *sessionStarts) get(key string) (heldStart, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.starts[key]; h != nil {
		return h.copied(), true
	}
	return heldStart{}, false
}

// read is get for the page of the start under key, and notes that the page read it, also once it has ended, when update
// changes nothing.
func (r *sessionStarts) read(key string) (heldStart, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.starts[key]; h != nil {
		h.read = time.Now()
		return h.copied(), true
	}
	return heldStart{}, false
}

// listed is uid's starts that the listing shows beside its sessions, newest first: those still to end, and those that
// ended with something to see yet; and one that started the session that was asked about, if any. The session of one
// may be listed too, from the moment that it is asked for: they are one, and the start's view names it. The listing
// reads its sessions before its starts, so a session that comes meanwhile is only in the next listing.
func (r *sessionStarts) listed(uid int64, session string) []heldStart {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []heldStart
	for k, h := range r.starts {
		if strings.HasPrefix(k, startKey(uid, "")) && (startRunning(h.phase) || h.waits() ||
			session != "" && h.phase == startStarted && !h.dismissed && h.session["id"] == session) {
			out = append(out, h.copied())
		}
	}
	slices.SortFunc(out, func(a, b heldStart) int { return b.created.Compare(a.created) })
	return out
}

// drop forgets a fresh start that could not be run. Its images wait for it to be posted again.
func (r *sessionStarts) drop(key string) {
	r.mu.Lock()
	delete(r.starts, key)
	r.mu.Unlock()
	r.active.Done()
}

// update changes the start under key, if it is still held and has not ended: what its runner learns after that changes
// nothing. It is the only way a held start's phase changes, and notes when that ended it, or tells its runner when that
// ended a pause.
func (r *sessionStarts) update(key string, change func(*heldStart)) {
	r.mu.Lock()
	defer r.unlock()
	h := r.starts[key]
	if h == nil || !startRunning(h.phase) {
		return
	}
	change(h)
	if h.pause != nil && h.phase != startPaused {
		close(h.pause.over)
		h.pause = nil
	}
	if !startRunning(h.phase) {
		now := time.Now()
		if h.ended.IsZero() {
			h.ended = now
		}
		if !h.keepsImages() {
			r.done = append(r.done, key)
		}
		r.forget(now)
	}
}

// close refuses new starts and waits for the running ones and for the tells, whose context the server has already
// cancelled.
func (r *sessionStarts) close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.active.Wait()
	r.tells.Wait()
	r.images.close()
}
