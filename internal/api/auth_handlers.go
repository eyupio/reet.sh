package api

import (
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

func (s *server) authStatus(w http.ResponseWriter, r *http.Request) {
	mode := string(s.authMode)
	setupRequired, bootstrapRequired := false, false
	var user *store.User
	switch s.authMode {
	case AuthToken:
		if s.token == "" {
			mode = string(AuthNone)
		}
	case AuthAccounts:
		n, err := s.st.UserCount()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not check accounts")
			return
		}
		setupRequired = n == 0
		bootstrapRequired = setupRequired && s.token != ""
		if u, ok := s.sessionUser(r); ok {
			user = &u
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":              mode,
		"setupRequired":     setupRequired,
		"bootstrapRequired": bootstrapRequired,
		"signupEnabled":     s.authMode == AuthAccounts && s.signup && !setupRequired,
		"supportDesk":       s.supportDesk,
		"contactEmail":      s.contactEmail,
		"passwordReset":     s.mail != nil && s.mail.Delivers(),
		"user":              user,
		"sso":               s.ssoStatus(),
	})
}

func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	n, err := s.st.UserCount()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check accounts")
		return
	}
	if n > 0 {
		writeErr(w, http.StatusConflict, "this instance is already set up")
		return
	}
	if s.token != "" && !s.hasBootstrap(r) {
		writeErr(w, http.StatusUnauthorized, "the bootstrap token is required")
		return
	}
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strings.Contains(email, "@") || len(email) > 254 {
		writeErr(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if len(name) > 100 {
		writeErr(w, http.StatusBadRequest, "name is too long")
		return
	}
	if len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if len(in.Password) > 1024 {
		writeErr(w, http.StatusBadRequest, "password is too long")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create the account")
		return
	}
	user, created, err := s.st.CreateFirstOwner(email, name, "owner", hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !created {
		writeErr(w, http.StatusConflict, "this instance is already set up")
		return
	}
	if err := s.st.MigrateToOwner(user.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not migrate the library")
		return
	}
	if _, err := s.newSession(w, r, user); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start a session")
		return
	}
	s.event(user.ID, eventSource(r), "setup", "", map[string]any{"name": user.Name, "email": user.Email})
	writeJSON(w, http.StatusOK, user)
}

// signUp creates an ordinary member account when the operator opened signups.
// The first account must still go through setup so every instance has an owner.
func (s *server) signUp(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	if !s.signup {
		writeErr(w, http.StatusForbidden, "sign-ups are closed on this instance")
		return
	}
	n, err := s.st.UserCount()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check accounts")
		return
	}
	if n == 0 {
		writeErr(w, http.StatusConflict, "this instance is not set up yet")
		return
	}
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strings.Contains(email, "@") || len(email) > 254 {
		writeErr(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	name := strings.TrimSpace(in.Name)
	if len(name) > 100 {
		writeErr(w, http.StatusBadRequest, "name is too long")
		return
	}
	if len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if len(in.Password) > 1024 {
		writeErr(w, http.StatusBadRequest, "password is too long")
		return
	}
	if !s.limiter.Take("signup:all", "signup-ip:"+s.clientKey(r), "email:"+email) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create the account")
		return
	}
	user, err := s.st.CreateUser(email, name, "member", hash)
	if errors.Is(err, store.ErrUserExists) {
		writeErr(w, http.StatusConflict, "that email is already registered")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := s.newSession(w, r, user); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start a session")
		return
	}
	s.event(user.ID, eventSource(r), "signup", "", map[string]any{"name": user.Name, "email": user.Email})
	if s.mail != nil {
		if err := s.mail.Welcome(r.Context(), user); err != nil {
			log.Printf("email: queueing a welcome: %v", err)
		}
	}
	s.emitNewAccount(user)
	writeJSON(w, http.StatusOK, user)
}

func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	// No address is longer, and the address is a limiter key below.
	if len(email) > 254 {
		writeErr(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	// Failed attempts only are charged, to three keys: the address, the
	// email from that address, and the email from anywhere. The two that hold
	// an address are taken before the password is checked and given back if
	// it is right, so attempts made at once cannot all slip past a limit; an
	// attempt they refuse is given back at once, as it checked nothing.
	prefix := s.clientKey(r)
	keys := []struct {
		l   *auth.Limiter
		key string
	}{{s.addrLimiter, "ip:" + prefix}, {s.limiter, "sign-in:" + prefix + " " + email}}
	forgive := func(n int) {
		for _, k := range keys[:n] {
			k.l.Forgive(k.key)
		}
	}
	// The wait tells a per-minute limit (60) from the account's hourly cap
	// (more), but not which per-minute key, and is the same whether or not the
	// account exists. The message holds for either wait.
	refuse := func(l *auth.Limiter, key string) {
		wait := max(int(math.Ceil(l.Wait(key).Seconds())), 60)
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
	}
	for i, k := range keys {
		if !k.l.Take(k.key) {
			forgive(i)
			refuse(k.l, k.key)
			return
		}
	}
	// The email from anywhere is charged after the check, and for a failure
	// only: anybody can fill it for any email, so a full one refuses wrong
	// passwords and still lets the right one in. Taking it late loses nothing,
	// as a full one stops no check.
	account := "email:" + email
	failed := func() {
		if !s.accountLimiter.Take(account) {
			refuse(s.accountLimiter, account)
			return
		}
		writeErr(w, http.StatusUnauthorized, "email or password is not correct")
	}
	user, ok, err := s.st.UserByEmail(email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		_ = auth.VerifyPassword(s.dummyHash, in.Password)
		failed()
		return
	}
	good := auth.VerifyPassword(user.PasswordHash, in.Password)
	// Where password sign-in is off for everyone but the owner, a right
	// password is answered exactly as a wrong one: a different answer would
	// tell anybody guessing whether a leaked password is still good. The sign-in
	// page already points people at single sign-on.
	passwordsOff := s.ssoOn() && !s.sso.PasswordLogin() && user.Role != "owner"
	unusable := user.DisabledAt != 0 || !good
	if unusable || passwordsOff {
		failed()
		return
	}
	forgive(len(keys))
	if _, err := s.newSession(w, r, user); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start a session")
		return
	}
	s.event(user.ID, eventSource(r), "sign-in", "", map[string]any{"name": user.Name, "email": user.Email})
	writeJSON(w, http.StatusOK, user)
}

func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		hash := auth.HashToken(c.Value)
		if user, ok, _ := s.st.SessionUser(hash, time.Now().UnixMilli()); ok {
			s.event(user.ID, eventSource(r), "sign-out", "", map[string]any{"name": user.Name, "email": user.Email})
		}
		_ = s.st.DeleteSession(hash)
		s.endSessions([]string{hash})
	}
	s.clearSession(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	if user, ok := userFrom(r); ok {
		writeJSON(w, http.StatusOK, user)
		return
	}
	if s.authMode == AuthNone {
		writeJSON(w, http.StatusOK, map[string]any{"name": "", "role": "owner", "implicit": true})
		return
	}
	writeErr(w, http.StatusUnauthorized, "sign in required")
}
