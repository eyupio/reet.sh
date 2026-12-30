package api

import (
	"encoding/json"
	"log"
	"net/http"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	// Marshal first: encoding/json escapes <, > and & in strings, and a
	// failure never leaves half an object on the wire.
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("could not encode an answer: %v", err)
		code, data = http.StatusInternalServerError, []byte(`{"error":"could not encode the answer"}`)
	}
	data = gzipJSON(w, code, data)
	w.WriteHeader(code)
	_, _ = w.Write(data)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// writeFault answers a failure the caller can do nothing about. The error goes
// to the log and never to the client: a database error names tables and columns,
// and reads "database is locked" at the worst moment.
func writeFault(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	writeErr(w, http.StatusInternalServerError, what)
}

// writeErrCode keeps the legacy error string and adds machine-readable fields
// so MCP clients can tell the agent what to change instead of retrying blindly.
func writeErrCode(w http.ResponseWriter, code int, errCode, field, msg, hint string) {
	out := map[string]string{"error": msg, "code": errCode, "message": msg}
	if field != "" {
		out["field"] = field
	}
	if hint != "" {
		out["hint"] = hint
	}
	writeJSON(w, code, out)
}

const (
	errConfirmRequired      = "confirm_required"
	errEnvironmentHasSkills = "environment_has_skills"
	errEnvironmentNotFound  = "environment_not_found"
	errLocalSkillInList     = "local_skill_not_allowed_in_list"
	errAmbiguousSkillID     = "ambiguous_skill_id"
	errSkillNotFound        = "skill_not_found"
	errListNotFound         = "list_not_found"
	errTagNotFound          = "tag_not_found"
	errMachineNotFound      = "machine_not_found"
	errInvalidArgument      = "invalid_argument"
	errConflict             = "conflict"
	errInvalidField         = "invalid_field"
	errUsernameNeeded       = "username-needed"
	errUsernameTaken        = "username-taken"
)

// decode reads exactly one JSON value of at most 16 MiB. It ignores a field it does not know, which an older web bundle
// or client may still send; a new route that has no such callers uses decodeStrictJSON.
func decodeLenientJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONBody(w, r, 16<<20, v, "invalid JSON body", false)
}
