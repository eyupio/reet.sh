package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

// An operator token is the owner's grant to the person or script that looks
// after a controller: it can take and fetch instance copies, set how the
// copies are kept and how sign-in works, and take a person's access away.
// It is not a personal token and no personal token becomes one: the
// protection that keeps a personal token off these routes is unchanged.

const (
	operatorTokenPrefix  = "reet_op_"
	operatorTokensPath   = "/api/v2/admin/operator-tokens"
	maxOperatorTokenName = 80
	maxOperatorTokenDays = 3650
	operatorRefusal      = "an operator token cannot do this; do this from a signed-in browser"
)

// operatorRoutes is every request an operator token may make, with the role
// the route runs with. It is the whole list: a route not in it is refused
// before it runs, whatever its own checks say. The roles are what the routes
// already ask for, never more: it is not the owner, so it cannot make an
// admin, change the owner or change another admin.
var operatorRoutes = map[string]string{
	"POST /api/v2/admin/backups/run":                "owner",
	"GET /api/v2/admin/backups/items/{id}/download": "owner",
	"PATCH /api/v2/admin/backups":                   "owner",
	"PATCH /api/v2/admin/sso":                       "owner",
	"PATCH /api/v2/admin/users":                     "admin",
	"POST /api/v2/admin/users/revoke":               "admin",
}

// operatorHeldSSO picks, from the single sign-on settings a request changes,
// those that decide who is made what: the group mappings, the claims they and
// the address are read from, and the switches that create or link an account.
// An operator who could change them could sign in at the provider as an
// admin, demote one, or take over an account, so they stay the owner's, from a
// signed-in browser; the rest of the set an operator may still change.
func operatorHeldSSO(changed []string) []string {
	var held []string
	for _, field := range changed {
		switch field {
		case "adminGroups", "memberGroups", "viewerGroups", "groupsClaim", "emailClaim", "linkByEmail", "autoCreate":
			held = append(held, field)
		}
	}
	return held
}

var operatorMux = func() *http.ServeMux {
	mux := http.NewServeMux()
	for pattern := range operatorRoutes {
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
	}
	return mux
}()

func operatorRoute(r *http.Request) bool {
	_, pattern := operatorMux.Handler(r)
	_, ok := operatorRoutes[pattern]
	return ok
}

// operatorKey carries the operator token that authenticated a request.
type operatorKey struct{}

func operatorFrom(r *http.Request) (store.OperatorToken, bool) {
	t, ok := r.Context().Value(operatorKey{}).(store.OperatorToken)
	return t, ok
}

// operatorAuth is where an operator token is checked, as a personal token is.
// A request that carries one never falls through to another credential, and
// a route off the list is refused here, before any handler sees it. Until a
// listed route's own wrapper says otherwise the request is a read-only
// account with no data, so a route that is on the list here but has not been
// given the wrapper still gives the token nothing.
func (s *server) operatorAuth(w http.ResponseWriter, r *http.Request, next http.Handler, raw string) {
	tok, ok, err := s.st.OperatorTokenFor(auth.HashToken(raw), time.Now().UnixMilli())
	if err != nil {
		log.Printf("operator token: lookup: %v", err)
		writeErr(w, http.StatusInternalServerError, "could not check the operator token")
		return
	}
	if !ok {
		writeErr(w, http.StatusUnauthorized, "operator token is revoked, expired or invalid")
		return
	}
	rec := &statusWriter{ResponseWriter: w}
	// Written as the call ends so it says how it went. The path has no query
	// string, which can hold anything, and is cut to what a route can be.
	defer func() {
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		path := r.URL.Path
		if len(path) > 200 {
			path = path[:200]
		}
		s.event(tok.UserID, "operator", "operator-call", "", map[string]any{"token": tok.Name, "method": r.Method, "path": path, "status": status})
	}()
	if !operatorRoute(r) {
		writeErr(rec, http.StatusForbidden, operatorRefusal)
		return
	}
	ctx := context.WithValue(r.Context(), userContextKey{}, store.User{Role: "viewer"})
	next.ServeHTTP(rec, r.WithContext(context.WithValue(ctx, operatorKey{}, tok)))
}

// adminOrOperator is adminBrowser for a route an operator token may also
// call. The role comes from the pattern the router matched, not from the
// request's own path, and is the account's alone: no id, so it is nobody's
// own account and its entries are the instance's, as a scheduled copy's are.
func (s *server) adminOrOperator(next http.HandlerFunc) http.HandlerFunc {
	browser := s.adminBrowser(next)
	return func(w http.ResponseWriter, r *http.Request) {
		tok, ok := operatorFrom(r)
		if !ok {
			browser(w, r)
			return
		}
		role, listed := operatorRoutes[r.Pattern]
		if !listed {
			writeErr(w, http.StatusForbidden, operatorRefusal)
			return
		}
		as := store.User{Name: tok.Name, Role: role}
		next(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, as)))
	}
}

func (s *server) registerOperatorTokenRoutes(mux *http.ServeMux) {
	// Only the owner, from a signed-in browser: no token of any kind makes,
	// lists or ends one, so a leaked one cannot make its own replacement.
	manage := func(next http.HandlerFunc) http.HandlerFunc {
		return s.browserOnly("manage operator tokens", "accounts are not enabled", s.requireOwner(next))
	}
	mux.HandleFunc("GET "+operatorTokensPath, manage(s.listOperatorTokens))
	mux.HandleFunc("POST "+operatorTokensPath, manage(s.createOperatorToken))
	mux.HandleFunc("DELETE "+operatorTokensPath, manage(s.revokeOperatorToken))
}

func (s *server) listOperatorTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.st.ListOperatorTokens(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not list the operator tokens")
		return
	}
	writeJSON(w, 200, map[string]any{"tokens": tokens})
}

func (s *server) createOperatorToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name          string `json:"name"`
		ExpiresInDays int    `json:"expiresInDays"`
	}
	if !decodeStrictJSON(w, r, 4<<10, &in, `the body is {"name": "...", "expiresInDays": 90}; expiresInDays is optional`) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > maxOperatorTokenName {
		writeErr(w, 400, "name the token in up to "+strconv.Itoa(maxOperatorTokenName)+" characters; the activity log says which one acted")
		return
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > maxOperatorTokenDays {
		writeErr(w, 400, "expiresInDays is a number of days from 1 to "+strconv.Itoa(maxOperatorTokenDays)+", or left out for a token that does not expire")
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not create a token")
		return
	}
	token := operatorTokenPrefix + raw
	var expires int64
	if in.ExpiresInDays > 0 {
		expires = time.Now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour).UnixMilli()
	}
	tok, err := s.st.CreateOperatorToken(s.uid(r), name, auth.HashToken(token), expires)
	if err != nil {
		writeErr(w, 500, "could not create a token")
		return
	}
	s.eventRequest(r, "operator-token-create", "", map[string]any{"name": tok.Name, "expiresAt": tok.ExpiresAt})
	out := map[string]any{"id": tok.ID, "name": tok.Name, "token": token, "createdAt": tok.CreatedAt}
	if tok.ExpiresAt > 0 {
		out["expiresAt"] = tok.ExpiresAt
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) revokeOperatorToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id == 0 {
		writeErr(w, 400, "id required")
		return
	}
	err = s.st.RevokeOperatorToken(s.uid(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "token not found")
		return
	}
	if err != nil {
		writeErr(w, 500, "could not revoke the token")
		return
	}
	s.eventRequest(r, "operator-token-revoke", "", map[string]any{"id": id})
	w.WriteHeader(http.StatusNoContent)
}
