package api

import (
	"errors"
	"net/http"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// terminalPrompt serves the whole opening prompt to the session's owner. The
// list carries only an excerpt because it goes to every open tab; this is the
// one route that returns the full text, so it is never logged or audited, and
// terminalAccess already marks the reply no-store. An archived session answers
// an empty prompt, as its text was cleared when it was archived.
func (s *server) terminalPrompt(w http.ResponseWriter, r *http.Request) {
	prompt, err := s.st.TerminalPromptFor(s.uid(r), r.PathValue("id"))
	switch {
	case err == nil:
		writeJSON(w, 200, map[string]string{"prompt": prompt})
	case errors.Is(err, terminalproto.ErrInvalid):
		writeErr(w, 400, "invalid session")
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, 404, "session not found")
	default:
		writeErr(w, 500, "the prompt could not be read")
	}
}

// terminalVariables is what a session was given of its project's variables, by name, as it was at its start, with what its VM
// may hold now. Null is that there is nothing to say. It is a route of its own so that no list, event or agent is given the names with the session.
func (s *server) terminalVariables(w http.ResponseWriter, r *http.Request) {
	read := s.st.SessionVariablesSaidFor
	if s.terminals != nil {
		read = s.terminals.SessionVars
	}
	said, err := read(s.uid(r), r.PathValue("id"))
	switch {
	case err == nil:
		writeJSON(w, 200, map[string]any{"variables": said})
	case errors.Is(err, store.ErrRemoteNotFound):
		writeErr(w, 404, "session not found")
	default:
		writeErr(w, 500, "what this session was given could not be read")
	}
}
