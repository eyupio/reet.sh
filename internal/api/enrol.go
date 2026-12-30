package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

const (
	enrolPath       = "/api/v2/sync/agents"
	enrolCodePrefix = "reet_enrol_"
	enrolCodeLife   = 15 * time.Minute
	// maxEnrolCodes is how many unused, unexpired codes one account may hold.
	maxEnrolCodes = 20
	badEnrolCode  = "this enrolment code is not valid; make a new one under Machines, Add a machine"

	vmEnrolPath     = "/api/v2/sync/vm-enrolments"
	vmEnrolCodeLife = 15 * time.Minute
	// maxVMEnrolCodes is how many unused, unexpired child codes one host may hold.
	maxVMEnrolCodes = 8
	vmRefusal       = "A VM's enrolment does not open this."
)

// enrolCodeKey carries an enrolment code from auth to the enrolment handler.
type enrolCodeKey struct{}

// apiTokenKey marks a request a personal API token authenticated.
type apiTokenKey struct{}

func usedAPIToken(r *http.Request) bool { v, _ := r.Context().Value(apiTokenKey{}).(bool); return v }

func (s *server) tokenManagement(next http.HandlerFunc) http.HandlerFunc {
	return s.browserOnly("manage API tokens", "accounts are not enabled", next)
}

// createEnrolCode makes a single-use code that enrols one machine for the
// signed-in account. Only its hash is kept.
func (s *server) createEnrolCode(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	if !s.enrolLimiter.Take("enrol-code:" + strconv.FormatInt(uid, 10)) {
		writeErr(w, http.StatusTooManyRequests, "too many enrolment codes made; try again later")
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not make an enrolment code")
		return
	}
	code := enrolCodePrefix + raw
	expires := time.Now().Add(enrolCodeLife)
	err = s.st.CreateEnrolCode(uid, auth.HashToken(code), expires.UnixMilli(), maxEnrolCodes)
	if errors.Is(err, store.ErrEnrolCodeLimit) {
		writeErr(w, http.StatusTooManyRequests, "you have "+strconv.Itoa(maxEnrolCodes)+" unused enrolment codes; use one or wait for them to expire")
		return
	}
	if err != nil {
		writeErr(w, 500, "could not make an enrolment code")
		return
	}
	s.eventRequest(r, "enrol-code-create", "", map[string]any{"expiresAt": expires.Unix()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expiresAt": expires.Unix()})
}

// createVMEnrolCode makes a single-use code that enrols one VM as a child of
// the machine asking. Only that machine's own id and secret, alone, ask: a
// machine that needs a personal token has nothing of its own to stand behind
// a VM, and a controller without accounts cannot tell machines apart at all.
// The VM spends the code where every machine enrols. Only its hash is kept.
func (s *server) createVMEnrolCode(w http.ResponseWriter, r *http.Request) {
	host, ok := authenticatedMachine(r)
	if !ok {
		writeErr(w, http.StatusForbidden, "Only an enrolled machine can enrol a VM, with its own id and secret. A machine enrolled with a personal token cannot: run reet agent enroll --again on it with a code from Machines, Add a machine.")
		return
	}
	if host.ParentID != "" {
		writeErr(w, http.StatusForbidden, "A VM cannot enrol VMs.")
		return
	}
	var in struct{ Name string }
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if !s.enrolLimiter.Take("vm-enrol-code:" + host.ID) {
		writeErr(w, http.StatusTooManyRequests, "too many VMs enrolled from this machine; try again later")
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not make an enrolment code")
		return
	}
	code := enrolCodePrefix + raw
	expires := time.Now().Add(vmEnrolCodeLife)
	name, err := s.st.CreateVMEnrolCode(s.uid(r), host.ID, in.Name, auth.HashToken(code), expires.UnixMilli(), maxVMEnrolCodes)
	var taken store.EnrolNameTaken
	switch {
	case errors.Is(err, store.ErrMachineName):
		writeErr(w, http.StatusBadRequest, "A VM's name is up to 31 small letters, digits and hyphens, and starts with a letter or a digit.")
		return
	case errors.As(err, &taken):
		writeErr(w, http.StatusConflict, string(taken))
		return
	case errors.Is(err, store.ErrEnrolCodeLimit):
		writeErr(w, http.StatusTooManyRequests, "this machine has "+strconv.Itoa(maxVMEnrolCodes)+" VMs waiting to enrol; wait for one to enrol or for its code to expire")
		return
	case errors.Is(err, store.ErrVMLimit):
		writeErr(w, http.StatusTooManyRequests, "this machine already has "+strconv.Itoa(store.MaxVMsPerHost)+" VMs; remove some under Machines")
		return
	case errors.Is(err, store.ErrNotAVMHost):
		writeErr(w, http.StatusForbidden, "This machine cannot enrol VMs.")
		return
	case err != nil:
		writeErr(w, 500, "could not make an enrolment code")
		return
	}
	s.eventRequest(r, "vm-enrol-code-create", "", map[string]any{"agent": host.ID, "host": name, "expiresAt": expires.Unix()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expiresAt": expires.Unix(), "host": name})
}

// machineAuthKey carries the machine whose own id and secret alone
// authenticated the request.
type machineAuthKey struct{}

func machineAuthenticated(r *http.Request) bool {
	_, ok := authenticatedMachine(r)
	return ok
}

func authenticatedMachine(r *http.Request) (store.SyncAgent, bool) {
	a, ok := r.Context().Value(machineAuthKey{}).(store.SyncAgent)
	return a, ok
}

// machineRoutes is every request an enrolled machine makes on the public
// address after enrolment, traced from its agent. Its id and secret alone
// (X-Reet-Agent and X-Reet-Agent-Key) open these and nothing else. The
// private listener's routes check the same secret themselves, and the
// agent-proof and moved routes need no credential.
var machineRoutes = []string{
	"POST /api/v2/sync/identity",            // status, update check, set-server
	"POST /api/v2/sync/poll",                // work and the desired skills
	"POST /api/v2/sync/result",              // a job's outcome
	"POST /api/v2/sync/agents/update/stage", // binary update stages
	"POST /api/v2/sync/private",             // private control connection address
	"POST /api/v2/sync/skills/core-add/claim",
	"POST /api/v2/sync/skills/core-add/validate",
	"POST /api/v2/sync/skills/core-add/result",
	"POST /api/v2/sync/skills/report",         // what its skills folders hold
	"POST /api/v2/sync/skills/own-copy-files", // the files of a copy to compare
	"POST /api/v2/sync/content-observations/prepare",
	"POST /api/v2/sync/content-observations",
	"GET /api/v2/sync/skill-import", // reet agent skill
	"POST /api/v2/sync/skill-import",
	"POST /api/v2/sync/skill-import/work", // imports asked for in the browser
	"POST /api/v2/sync/skill-import/preview",
	"POST /api/v2/sync/skill-import/transfer",
	"POST /api/v2/sync/skill-import/failure",
	"GET /api/v2/skill-bundles/{bundle}/revisions/{revision}", // a private skill's files to install
	"POST /api/import",                                        // its inventory scan
	"POST " + vmEnrolPath,                                     // a code that enrols a VM as its child
	"POST /api/v2/sync/sessions",                              // reet agent session start
	"POST /api/v2/sync/sessions/list",                         // reet agent session list
	"POST /api/v2/sync/sessions/end",                          // reet agent session end
}

// vmRoutes is what a VM's credential opens of machineRoutes: what a session
// needs, and the skills its host gets. A machine route that is not here is
// refused for a VM, so one added later stays shut until it is listed. A VM
// does not import skills into the library, report an inventory, take part in
// a Core addition, update itself or enrol VMs.
var vmRoutes = []string{
	"POST /api/v2/sync/identity",
	"POST /api/v2/sync/poll",
	"POST /api/v2/sync/result",
	"POST /api/v2/sync/private",
	"POST /api/v2/sync/skills/report",
	"GET /api/v2/skill-bundles/{bundle}/revisions/{revision}",
}

func routesMux(routes []string) *http.ServeMux {
	mux := http.NewServeMux()
	for _, pattern := range routes {
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
	}
	return mux
}

var machineMux, vmMux = routesMux(machineRoutes), routesMux(vmRoutes)

func machineRoute(r *http.Request) bool {
	_, pattern := machineMux.Handler(r)
	return pattern != ""
}

func vmRoute(r *http.Request) bool {
	_, pattern := vmMux.Handler(r)
	return pattern != ""
}

// tokenRefusal is what a machine enrolled with a personal token is told on a
// private connection when it did not send a live one.
const tokenRefusal = "This machine was enrolled with a personal token that was not sent or is no longer valid. Run reet agent enroll --again on it with a code from Machines, Add a machine."

// tokenStillLive reports whether a machine may use a private connection. One
// enrolled with a personal token must send a live token of its account;
// machines enrolled by code or by a signed-in browser, and any machine when
// the instance does not use accounts, are not asked for one.
func (s *server) tokenStillLive(r *http.Request, uid int64, a store.SyncAgent) bool {
	if s.authMode != AuthAccounts || a.EnrolledVia != store.EnrolledByToken {
		return true
	}
	tok := requestToken(r)
	if tok == "" {
		return false
	}
	u, ok, err := s.st.APITokenUser(auth.HashToken(tok), time.Now().UnixMilli())
	return err == nil && ok && u.ID == uid
}

// cutTokenMachines ends the live connections of every machine of the account
// that was enrolled with a personal token, so each one reconnects and sends
// its token again.
func (s *server) cutTokenMachines(uid int64) {
	if s.terminals == nil {
		return
	}
	agents, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		return
	}
	for _, a := range agents {
		if a.EnrolledVia == store.EnrolledByToken {
			s.terminals.Revoke(uid, a.ID)
		}
	}
}

// machineUser is the account and record of the enrolled machine the request
// names, when its secret matches, neither it nor the account has been
// removed, and it was enrolled by code or by a signed-in browser. A machine
// enrolled with a personal token keeps needing that token, so revoking the
// token still cuts it off.
func (s *server) machineUser(r *http.Request) (store.User, store.SyncAgent, bool) {
	uid, a, err := s.st.AuthenticateRemoteAgent(r.Header.Get("X-Reet-Agent"), r.Header.Get("X-Reet-Agent-Key"), r.Header.Get("X-Reet-Version"))
	if err != nil || (a.EnrolledVia != store.EnrolledByCode && a.EnrolledVia != store.EnrolledBySession) {
		return store.User{}, a, false
	}
	u, ok, err := s.st.UserByID(uid)
	return u, a, ok && err == nil && u.DisabledAt == 0
}
