package api

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) registerProfileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/profile", s.profileGet)
	mux.HandleFunc("PATCH /api/v2/profile", s.profileSave)
	// A token must not end its person's sessions or change their password:
	// it could keep them signed out, and only a browser can revoke it.
	sessions := func(h http.HandlerFunc) http.HandlerFunc { return s.accountBrowser("manage your sessions", h) }
	mux.HandleFunc("POST /api/v2/profile/password", s.accountBrowser("change your password", s.requireWriter(s.profilePassword)))
	mux.HandleFunc("GET /api/v2/profile/sessions", sessions(s.profileSessions))
	mux.HandleFunc("DELETE /api/v2/profile/sessions/{id}", sessions(s.requireWriter(s.profileEndSession)))
	mux.HandleFunc("POST /api/v2/profile/sessions/end-others", sessions(s.requireWriter(s.profileEndOtherSessions)))
	mux.HandleFunc("GET /api/v2/profile/activity", s.profileActivity)
}

func (s *server) profileGet(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	profile, err := s.st.ProfileFor(user.ID)
	if err != nil {
		writeFault(w, "could not read your profile", err)
		return
	}
	sessions, err := s.st.SessionsFor(user.ID)
	if err != nil {
		writeFault(w, "could not read the sessions", err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"user":         user,
		"profile":      profile,
		"chatEnabled":  chatEnabled(profile),
		"sessionCount": len(sessions),
		"accounts":     s.authMode == AuthAccounts,
	})
}

func (s *server) profileSave(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GafferAnimations      *bool            `json:"gafferAnimations"`
		GafferCompact         *bool            `json:"gafferCompact"`
		GafferStanding        *bool            `json:"gafferStanding"`
		GafferAutoMerge       *bool            `json:"gafferAutoMerge"`
		Name                  *string          `json:"name"`
		Theme                 *string          `json:"theme"`
		Timezone              *string          `json:"timezone"`
		DateFormat            *string          `json:"dateFormat"`
		ShelfView             *string          `json:"shelfView"`
		CardsExpanded         *bool            `json:"cardsExpanded"`
		TerminalRemoveOnClose *bool            `json:"terminalRemoveOnClose"`
		FactoryRemoveMode     *string          `json:"factoryRemoveMode"`
		FactorySessionEndMode *string          `json:"factorySessionEndMode"`
		HostedPrefix          *string          `json:"hostedPrefix"`
		DefaultBaseBranch     *string          `json:"defaultBaseBranch"`
		WorktreesByDefault    *bool            `json:"worktreesByDefault"`
		PullLatestByDefault   *bool            `json:"pullLatestByDefault"`
		DefaultTool           *string          `json:"defaultTool"`
		DefaultModel          *string          `json:"defaultModel"`
		DefaultEffort         *string          `json:"defaultEffort"`
		DefaultClineSource    *string          `json:"defaultClineSource"`
		ChatAgents            *map[string]bool `json:"chatAgents"`
		PlanLimits            *bool            `json:"planLimits"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	user := s.currentUser(r)
	if user.Role == "viewer" && in.Name != nil {
		writeErr(w, http.StatusForbidden, "read-only accounts can change their display preferences, but not their name")
		return
	}
	// Validate all new defaults before applying any profile changes.
	invalidView := in.ShelfView != nil && *in.ShelfView != "list" && *in.ShelfView != "board"
	if invalidView {
		writeErr(w, http.StatusBadRequest, "shelfView must be list or board")
		return
	}
	hostedPrefix := ""
	if in.HostedPrefix != nil {
		var err error
		hostedPrefix, err = store.NormalizeHostedPrefix(*in.HostedPrefix)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	baseBranch := ""
	if in.DefaultBaseBranch != nil {
		baseBranch = strings.TrimSpace(*in.DefaultBaseBranch)
		if baseBranch != "" && !terminalproto.ValidRefName(baseBranch) {
			writeErr(w, http.StatusBadRequest, "defaultBaseBranch must be blank or a valid git branch name of at most 255 bytes")
			return
		}
	}
	if in.DefaultClineSource != nil {
		if user.Role == "viewer" {
			writeErr(w, http.StatusForbidden, "read-only accounts can't change launch defaults")
			return
		}
		if !terminalproto.ValidProvider(*in.DefaultClineSource) {
			writeErr(w, 400, "defaultClineSource must be blank or a source id reet can pass on")
			return
		}
	}
	if in.ChatAgents != nil {
		if user.Role == "viewer" {
			writeErr(w, http.StatusForbidden, "read-only accounts can't change which chats are on")
			return
		}
		gated := terminalproto.GatedChatTools()
		for tool := range *in.ChatAgents {
			if !slices.Contains(gated, tool) {
				writeErr(w, http.StatusBadRequest, "chatAgents can only name "+strings.Join(gated, " or "))
				return
			}
		}
	}
	profile, err := s.st.ProfileFor(user.ID)
	if err != nil {
		writeFault(w, "could not read your profile", err)
		return
	}
	before := profile
	// Check the launch defaults as they will be stored: the incoming values
	// plus the saved row. A refused save changes nothing, including fields it
	// did not touch. Rows written before these rules may still hold a model
	// with no tool; they stay readable, and an edit that leaves the three
	// launch fields untouched is not blocked by that legacy pairing.
	defaultTool, defaultModel, defaultEffort := profile.DefaultTool, profile.DefaultModel, profile.DefaultEffort
	if in.DefaultTool != nil {
		defaultTool = *in.DefaultTool
	}
	if in.DefaultModel != nil {
		defaultModel = *in.DefaultModel
	}
	if in.DefaultEffort != nil {
		defaultEffort = *in.DefaultEffort
	}
	changed := in.DefaultTool != nil || in.DefaultModel != nil || in.DefaultEffort != nil
	if changed {
		if defaultTool != "" && !terminalproto.ValidToolV2(defaultTool) {
			writeErr(w, 400, "defaultTool must be blank or one of the agents reet can start")
			return
		}
		if defaultModel != "" && !terminalproto.ValidModel(defaultModel) {
			writeErr(w, 400, "defaultModel must be blank or a model name reet can pass on")
			return
		}
		if defaultModel != "" && defaultTool == "" {
			writeErr(w, 400, "defaultModel needs a defaultTool")
			return
		}
		if !terminalproto.ValidEffort(defaultEffort) {
			writeErr(w, 400, "defaultEffort must be blank or a thinking level reet knows")
			return
		}
		needsTool := defaultTool == "" || !terminalproto.ToolTakesEffort(defaultTool)
		if defaultEffort != "" && needsTool {
			writeErr(w, 400, "defaultEffort needs a defaultTool that takes an effort level")
			return
		}
		if !terminalproto.ToolTakesEffortLevel(defaultTool, defaultEffort) {
			writeErr(w, 400, "defaultEffort must be a thinking level the defaultTool offers")
			return
		}
	}
	detail := map[string]any{}
	name := user.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if len(name) > 100 {
			writeErr(w, 400, "name is too long")
			return
		}
	}
	if in.Theme != nil {
		theme := strings.ToLower(strings.TrimSpace(*in.Theme))
		switch theme {
		case "system", "light", "dark":
			profile.Theme = theme
			detail["theme"] = theme
		default:
			writeErr(w, 400, "theme must be system, light or dark")
			return
		}
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if len(tz) > 64 {
			writeErr(w, 400, "time zone is too long")
			return
		}
		profile.Timezone = tz
		detail["timezone"] = tz
	}
	if in.DateFormat != nil {
		format := strings.ToLower(strings.TrimSpace(*in.DateFormat))
		switch format {
		case "", "locale", "dmy", "mdy", "ymd":
			if format == "" {
				format = "locale"
			}
			profile.DateFormat = format
			detail["dateFormat"] = format
		default:
			writeErr(w, 400, "dateFormat must be locale, dmy, mdy or ymd")
			return
		}
	}
	if in.ShelfView != nil {
		profile.ShelfView = *in.ShelfView
		detail["shelfView"] = *in.ShelfView
	}
	if in.CardsExpanded != nil {
		profile.CardsExpanded = *in.CardsExpanded
		detail["cardsExpanded"] = *in.CardsExpanded
	}
	if in.GafferAnimations != nil {
		profile.GafferAnimations = *in.GafferAnimations
		detail["gafferAnimations"] = *in.GafferAnimations
	}
	if in.GafferCompact != nil {
		profile.GafferCompact = *in.GafferCompact
		detail["gafferCompact"] = *in.GafferCompact
	}
	if in.GafferStanding != nil {
		profile.GafferStanding = *in.GafferStanding
		detail["gafferStanding"] = *in.GafferStanding
	}
	if in.GafferAutoMerge != nil {
		profile.GafferAutoMerge = *in.GafferAutoMerge
		detail["gafferAutoMerge"] = *in.GafferAutoMerge
	}
	if in.TerminalRemoveOnClose != nil {
		profile.TerminalRemoveOnClose = *in.TerminalRemoveOnClose
		detail["terminalRemoveOnClose"] = *in.TerminalRemoveOnClose
	}
	if in.FactoryRemoveMode != nil {
		if *in.FactoryRemoveMode != "archive" && *in.FactoryRemoveMode != "delete" {
			writeErr(w, 400, "Choose archive or delete for finished outcomes.")
			return
		}
		profile.FactoryRemoveMode = *in.FactoryRemoveMode
		detail["factoryRemoveMode"] = *in.FactoryRemoveMode
	}
	if in.FactorySessionEndMode != nil {
		if *in.FactorySessionEndMode != "leave" && *in.FactorySessionEndMode != "archive" && *in.FactorySessionEndMode != "delete" {
			writeErr(w, 400, "Choose leave, archive or delete for a Factory outcome when ending its session.")
			return
		}
		profile.FactorySessionEndMode = *in.FactorySessionEndMode
		detail["factorySessionEndMode"] = *in.FactorySessionEndMode
	}
	if in.HostedPrefix != nil {
		profile.HostedPrefix = hostedPrefix
		detail["hostedPrefix"] = hostedPrefix
	}
	if in.DefaultBaseBranch != nil {
		profile.DefaultBaseBranch = baseBranch
		detail["defaultBaseBranch"] = baseBranch
	}
	if in.WorktreesByDefault != nil {
		profile.WorktreesByDefault = *in.WorktreesByDefault
		detail["worktreesByDefault"] = *in.WorktreesByDefault
	}
	if in.PullLatestByDefault != nil {
		profile.PullLatestByDefault = *in.PullLatestByDefault
		detail["pullLatestByDefault"] = *in.PullLatestByDefault
	}
	if in.DefaultTool != nil {
		profile.DefaultTool = defaultTool
		detail["defaultTool"] = defaultTool
	}
	if in.DefaultModel != nil {
		profile.DefaultModel = defaultModel
		detail["defaultModel"] = defaultModel
	}
	if in.DefaultEffort != nil {
		profile.DefaultEffort = defaultEffort
		detail["defaultEffort"] = defaultEffort
	}
	if in.DefaultClineSource != nil {
		profile.DefaultClineSource = *in.DefaultClineSource
		detail["defaultClineSource"] = *in.DefaultClineSource
	}
	if in.ChatAgents != nil {
		if profile.ChatAgents == nil {
			profile.ChatAgents = map[string]bool{}
		}
		for tool, on := range *in.ChatAgents {
			profile.ChatAgents[tool] = on
		}
		detail["chatAgents"] = *in.ChatAgents
	}
	if user.Role == "viewer" {
		// Its page sends the whole form, so only a value that would change is refused.
		looks := before
		looks.Theme, looks.Timezone, looks.DateFormat = profile.Theme, profile.Timezone, profile.DateFormat
		looks.ShelfView, looks.CardsExpanded = profile.ShelfView, profile.CardsExpanded
		looks.GafferAnimations, looks.GafferCompact = profile.GafferAnimations, profile.GafferCompact
		if !reflect.DeepEqual(looks, profile) {
			writeErr(w, http.StatusForbidden, "read-only accounts can change how reet looks to them, but not the settings for sessions, the Factory or publishing")
			return
		}
	}
	// Nothing is refused from here on, so the name and the profile are saved together.
	// PlanLimits is accepted from an older web bundle and changes nothing:
	// plan limits are read for every account.
	if err := s.st.SaveNameAndProfileFor(user.ID, name, profile); err != nil {
		writeFault(w, "could not save your profile", err)
		return
	}
	if name != user.Name {
		detail["name"] = name
	}
	if saved, err := s.st.ProfileFor(user.ID); err == nil {
		profile = saved
	}
	if len(detail) > 0 {
		s.event(user.ID, eventSource(r), "profile", "", detail)
	}
	updated, _, _ := s.st.UserByID(user.ID)
	writeJSON(w, 200, map[string]any{"user": updated, "profile": profile, "chatEnabled": chatEnabled(profile)})
}

// chatEnabled is the effective on or off state of every gated chat for the
// profile: the account's explicit choice, else the built-in default. The profile
// itself carries only the explicit choices.
func chatEnabled(p store.Profile) map[string]bool {
	out := map[string]bool{}
	for _, tool := range terminalproto.GatedChatTools() {
		out[tool] = p.ChatEnabled(tool)
	}
	return out
}

func (s *server) profilePassword(w http.ResponseWriter, r *http.Request) {
	if s.authMode != AuthAccounts {
		writeErr(w, http.StatusNotFound, "accounts are not enabled")
		return
	}
	var in struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	user := s.currentUser(r)
	if user.PasswordHash == "" {
		writeErr(w, 400, "this account has no password; ask an admin to reset it")
		return
	}
	if !s.limiter.Take("profile:" + strconv.FormatInt(user.ID, 10)) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, in.Current) {
		writeErr(w, http.StatusUnprocessableEntity, "that is not your current password")
		return
	}
	if len(in.Password) < 8 {
		writeErr(w, 400, "the new password must be at least 8 characters")
		return
	}
	if len(in.Password) > 1024 {
		writeErr(w, 400, "the new password is too long")
		return
	}
	if strings.EqualFold(strings.TrimSpace(in.Password), user.Email) {
		writeErr(w, 400, "choose a password that is not your email address")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, 500, "could not change the password")
		return
	}
	// This browser gets a fresh session and every other one ends with the
	// change, so a password change really does put a stranger out.
	token, err := s.newSessionFor(w, r, user)
	if err != nil {
		writeFault(w, "could not change the password", err)
		return
	}
	ended, err := s.st.SetUserPasswordKeep(user.ID, hash, auth.HashToken(token))
	if err != nil {
		writeFault(w, "could not change the password", err)
		return
	}
	s.endSessions(ended)
	// API tokens and MCP connections stay: machines sync with a token, and a
	// routine change must not cut them off. A reset by email link revokes them.
	s.event(user.ID, eventSource(r), "password-change", "", map[string]any{"name": user.Name})
	s.emitPasswordChanged(user, time.Now())
	writeJSON(w, 200, map[string]any{"ok": true})
}

// newSessionFor is newSession for an already-resolved user, without returning
// a second copy of the record.
func (s *server) newSessionFor(w http.ResponseWriter, r *http.Request, user store.User) (string, error) {
	token, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	expires := time.Now().Add(sessionTTL)
	// A session that replaces another is the same sign-in, so it stays the
	// provider's session when the one it replaces was: a later sign-out at the
	// provider has to find it.
	var issuer, sid, subject string
	if c, err := r.Cookie(sessionCookie); err == nil {
		issuer, sid, subject, _ = s.st.SessionSSO(auth.HashToken(c.Value), user.ID, time.Now().UnixMilli())
	}
	if issuer != "" {
		err = s.st.CreateSSOSession(auth.HashToken(token), user.ID, expires.UnixMilli(), r.UserAgent(), issuer, sid, subject)
	} else {
		err = s.st.CreateSession(auth.HashToken(token), user.ID, expires.UnixMilli(), r.UserAgent())
	}
	if err != nil {
		return "", err
	}
	s.setSession(w, r, token, expires)
	return token, nil
}

func (s *server) profileSessions(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	sessions, err := s.st.SessionsFor(user.ID)
	if err != nil {
		writeFault(w, "could not read the sessions", err)
		return
	}
	current := ""
	if c, err := r.Cookie(sessionCookie); err == nil {
		current = auth.HashToken(c.Value)
	}
	out := make([]map[string]any, 0, len(sessions))
	for _, x := range sessions {
		out = append(out, map[string]any{
			"id": x.ID, "device": x.UserAgent, "createdAt": x.CreatedAt,
			"lastSeen": x.LastSeen, "expiresAt": x.ExpiresAt, "current": x.ID == current,
		})
	}
	writeJSON(w, 200, map[string]any{"sessions": out})
}

func (s *server) profileEndSession(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	id := r.PathValue("id")
	if c, err := r.Cookie(sessionCookie); err == nil && auth.HashToken(c.Value) == id {
		writeErr(w, 400, "that is the session you are using; sign out instead")
		return
	}
	err := s.st.DeleteSessionFor(user.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "that session has already ended")
		return
	}
	if err != nil {
		writeFault(w, "could not change that session", err)
		return
	}
	s.endSessions([]string{id})
	s.event(user.ID, eventSource(r), "session-end", "", map[string]any{"session": id})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) profileEndOtherSessions(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		writeErr(w, 400, "this request carries no session to keep")
		return
	}
	ended, err := s.st.DeleteOtherSessions(user.ID, auth.HashToken(c.Value))
	if err != nil {
		writeFault(w, "could not change the sessions", err)
		return
	}
	s.endSessions(ended)
	s.event(user.ID, eventSource(r), "session-end-others", "", map[string]any{"ended": len(ended)})
	writeJSON(w, 200, map[string]any{"ended": len(ended)})
}

func (s *server) profileActivity(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		valid := err == nil && n > 0 && n <= 200
		if valid {
			limit = n
		}
	}
	events, err := s.st.ListEventsFor(s.uid(r), limit, "")
	if err != nil {
		writeFault(w, "could not read the activity", err)
		return
	}
	writeJSON(w, 200, map[string]any{"events": events})
}
