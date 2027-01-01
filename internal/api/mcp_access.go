package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

type mcpAccessKey struct{}
type mcpAccess struct {
	User       store.User
	Connection store.MCPConnection
}

func (a mcpAccess) canWrite() bool { return a.Connection.Scope == "write" && a.User.Role != "viewer" }

// inApp is Gaffer's own tools and the signed-in browser: the person's, not a
// stored connection a stage agent on their machine could also be using.
func (a mcpAccess) inApp() bool {
	return a.Connection.ID == 0 && (a.Connection.Kind == "gaffer" || a.Connection.Kind == "browser")
}

// MCP credentials are accepted only on the tool API surface, never on maintenance or admin routes.
func mcpAPIPath(method, path string) bool {
	if method == http.MethodGet {
		switch path {
		case "/api/skills", "/api/v2/skills", "/api/tags", "/api/environments", "/api/v2/lists", "/api/events", "/api/v2/skills/duplicates",
			"/api/v2/sync/skills", "/api/v2/skills/new":
			return true
		}
		if id, ok := strings.CutPrefix(path, "/api/v2/lists/"); ok {
			n, err := strconv.ParseInt(id, 10, 64)
			return err == nil && n > 0
		}
	}
	switch method + " " + path {
	case "POST /api/skills", "PATCH /api/skill", "POST /api/skill/tags", "POST /api/v2/lists",
		"POST /api/v2/skills/status", "POST /api/v2/skills/delete",
		"DELETE /api/v2/machines", "POST /api/v2/machines/merge",
		"POST /api/v2/environments/delete", "POST /api/v2/environments/merge", "POST /api/v2/skills/bulk",
		"POST /api/v2/tags",
		"POST /api/v2/sync/skills/retry", "POST /api/v2/skills/new":
		return true
	}
	if method == http.MethodPost {
		if middle, ok := strings.CutPrefix(path, "/api/v2/lists/"); ok {
			if id, found := strings.CutSuffix(middle, "/skills"); found {
				n, err := strconv.ParseInt(id, 10, 64)
				return err == nil && n > 0
			}
			if id, found := strings.CutSuffix(middle, "/skills/bulk"); found {
				n, err := strconv.ParseInt(id, 10, 64)
				return err == nil && n > 0
			}
			if id, found := strings.CutSuffix(middle, "/delete"); found {
				n, err := strconv.ParseInt(id, 10, 64)
				return err == nil && n > 0
			}
		}
		if middle, ok := strings.CutPrefix(path, "/api/v2/tags/"); ok {
			id, found := strings.CutSuffix(middle, "/delete")
			n, err := strconv.ParseInt(id, 10, 64)
			return found && err == nil && n > 0
		}
	}
	if method == http.MethodPatch {
		if middle, ok := strings.CutPrefix(path, "/api/v2/lists/"); ok {
			n, err := strconv.ParseInt(middle, 10, 64)
			return err == nil && n > 0
		}
		if middle, ok := strings.CutPrefix(path, "/api/v2/tags/"); ok {
			n, err := strconv.ParseInt(middle, 10, 64)
			return err == nil && n > 0
		}
	}
	if method == http.MethodDelete {
		if middle, ok := strings.CutPrefix(path, "/api/v2/lists/"); ok {
			id, found := strings.CutSuffix(middle, "/skills")
			n, err := strconv.ParseInt(id, 10, 64)
			return found && err == nil && n > 0
		}
	}
	return false
}

func (s *server) mcpCredential(raw, resource string) (mcpAccess, bool) {
	if s.authMode != AuthAccounts || !strings.HasPrefix(raw, "reet_mcp_") {
		return mcpAccess{}, false
	}
	u, c, ok, err := s.st.MCPUserFor(auth.HashToken(raw), time.Now().UnixMilli(), resource)
	return mcpAccess{u, c}, ok && err == nil
}

// Token headers cannot maintain credentials, even if the account also has a browser session.
func (s *server) mcpManagement(next http.HandlerFunc) http.HandlerFunc {
	return s.browserOnly("manage MCP access", "MCP access requires accounts mode", next)
}

// browserOnly lets only a same-origin request with an account's browser
// session through: a token cannot do what it guards (make credentials), so a
// leaked one cannot make its own replacement. action names it in the refusals.
func (s *server) browserOnly(action, offMessage string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authMode != AuthAccounts {
			writeErr(w, 404, offMessage)
			return
		}
		if requestToken(r) != "" {
			writeErr(w, 403, action+" from a signed-in browser")
			return
		}
		u, ok := s.sessionUser(r)
		if !ok {
			writeErr(w, 401, "sign in to "+action)
			return
		}
		if !s.sameOrigin(r) {
			writeErr(w, 403, "cross-site requests are not allowed")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, u)))
	}
}

// sameOrigin reports whether a browser request comes from this instance's own
// pages: its Origin names the Host it was sent to, or, behind a proxy that
// rewrites Host, exactly the configured public origin.
func (s *server) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		sameHost := err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host == r.Host && u.User == nil
		return sameHost || s.terminalOrigin(r)
	}
	return true
}

func (s *server) registerMCPRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/mcp", s.mcpManagement(s.mcpStatus))
	mux.HandleFunc("PATCH /api/v2/mcp", s.mcpManagement(s.mcpSettings))
	mux.HandleFunc("POST /api/v2/mcp/connections", s.mcpManagement(s.mcpCreate))
	mux.HandleFunc("PATCH /api/v2/mcp/connections/{id}", s.mcpManagement(s.mcpUpdate))
	mux.HandleFunc("DELETE /api/v2/mcp/connections/{id}", s.mcpManagement(s.mcpRevoke))
	mux.HandleFunc("POST /api/v2/mcp/connections/{id}/rotate", s.mcpManagement(s.mcpRotate))
	mux.HandleFunc("DELETE /api/v2/mcp/connections", s.mcpManagement(s.mcpRevokeAll))
	mux.HandleFunc("POST /api/v2/mcp/test", s.mcpManagement(s.mcpTest))
	s.mcpAPI = mux
	mux.Handle("/mcp", s.hostedMCP(mux))
	control := s.withMCPBearer(s.controlAPI(mux))
	mux.Handle("GET /mcp/v1/tools", control)
	mux.Handle("POST /mcp/v1/tools/{name}", control)
	mux.HandleFunc("GET /api/v2/mcp/browser/tools", s.mcpManagement(s.mcpBrowserTools))
	mux.HandleFunc("POST /api/v2/mcp/browser/call", s.mcpManagement(func(w http.ResponseWriter, r *http.Request) { s.mcpBrowserCall(w, r, mux) }))
	s.registerMCPOAuth(mux)
}

func (s *server) mcpStatus(w http.ResponseWriter, r *http.Request) {
	enabled, err := s.st.MCPEnabled(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read MCP settings")
		return
	}
	connections, err := s.st.MCPConnections(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read MCP connections")
		return
	}
	browser, scope, err := s.st.MCPBrowser(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read browser access")
		return
	}
	factory, err := s.st.MCPFactoryAccess(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read Factory access")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"factory": factory, "enabled": enabled, "browserEnabled": browser, "browserScope": scope, "connections": connections, "canWrite": s.role(r) != "viewer", "endpoint": s.oauthBase(r) + "/mcp"})
}

func (s *server) mcpSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled        *bool   `json:"enabled"`
		BrowserEnabled *bool   `json:"browserEnabled"`
		BrowserScope   *string `json:"browserScope"`
		// Factory is what every management connection of the account may do in the Factory.
		Factory *store.FactoryAccess `json:"factory"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	noChanges := in.Enabled == nil && in.BrowserEnabled == nil && in.BrowserScope == nil && in.Factory == nil
	if noChanges {
		writeErr(w, 400, "supply an MCP access setting")
		return
	}
	browser, scope, err := s.st.MCPBrowser(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read browser access")
		return
	}
	if in.BrowserEnabled != nil {
		browser = *in.BrowserEnabled
	}
	if in.BrowserScope != nil {
		scope = *in.BrowserScope
	}
	if s.role(r) == "viewer" && in.BrowserScope == nil {
		scope = "read"
	}
	validScope := scope == "read" || scope == "write"
	viewerWrite := scope == "write" && s.role(r) == "viewer"
	if !validScope || viewerWrite {
		writeErr(w, 403, "choose a permission available to your account")
		return
	}
	if in.Factory != nil && s.role(r) == "viewer" {
		writeErr(w, 403, "viewer accounts are read-only")
		return
	}
	if err = s.st.SaveMCPSettings(s.uid(r), browser, scope, in.Enabled, in.Factory); err != nil {
		writeFault(w, "could not save MCP settings", err)
		return
	}
	s.eventRequest(r, "mcp-access", "", map[string]any{"factory": in.Factory, "enabled": in.Enabled, "browserEnabled": browser, "browserScope": scope})
	s.mcpStatus(w, r)
}

// MCPTestResult is the answer the page's test button shows: whether the server answered this account, in plain
// words. It runs inside this process, so it cannot say a client can reach the public URL.
type MCPTestResult struct {
	Ok      bool   `json:"ok"`
	Message string `json:"message"`
}

// mcpTest checks the server for the signed-in account. It makes no credential and no row: the access it uses is a
// synthetic read only browser connection for this person.
func (s *server) mcpTest(w http.ResponseWriter, r *http.Request) {
	enabled, err := s.st.MCPEnabled(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read MCP settings")
		return
	}
	access := mcpAccess{User: s.currentUser(r), Connection: store.MCPConnection{Name: "Connection test", Kind: "browser", Scope: "read"}}
	if !enabled {
		writeJSON(w, 200, MCPTestResult{Message: "MCP access is paused. Turn it on above and try again."})
		return
	}
	if _, err := s.mcpGet(r.Context(), s.mcpAPI, access, s.oauthBase(r), "/api/skills", url.Values{"limit": {"1"}, "library": {"1"}}); err != nil {
		writeJSON(w, 200, MCPTestResult{Message: "The MCP server did not answer. Try again in a moment."})
		return
	}
	writeJSON(w, 200, MCPTestResult{Ok: true, Message: "The MCP service is on and answering for your account. Your client still has to reach the URL above."})
}

func mcpExpiry(days int) (int64, error) {
	if days < 1 || days > 365 {
		return 0, errors.New("expiry must be 1–365 days")
	}
	return time.Now().Add(time.Duration(days) * 24 * time.Hour).UnixMilli(), nil
}

func (s *server) mcpCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		YoloPermission string `json:"yoloPermission"`
		Name           string `json:"name"`
		Scope          string `json:"scope"`
		ExpiresInDays  int    `json:"expiresInDays"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if in.Scope == "" {
		in.Scope = "read"
	}
	if in.ExpiresInDays == 0 {
		in.ExpiresInDays = 30
	}
	if s.role(r) == "viewer" && in.Scope != "read" {
		writeErr(w, 403, "viewer connections are read-only")
		return
	}
	expires, err := mcpExpiry(in.ExpiresInDays)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not create MCP credential")
		return
	}
	secret := "reet_mcp_" + raw
	if in.YoloPermission != "" && in.YoloPermission != "off" && in.Scope != "write" {
		writeErr(w, 400, "YOLO requires Read & manage")
		return
	}
	c, err := s.st.CreateMCPWithPermission(s.uid(r), in.Name, in.Scope, auth.HashToken(secret), expires, in.YoloPermission)
	if err != nil {
		writeErr(w, 400, "use a name of 1–100 characters and read or write permission")
		return
	}
	s.eventRequest(r, "mcp-create", "", map[string]any{"yoloPermission": c.YoloPermission, "name": c.Name, "scope": c.Scope})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"connection": c, "token": secret})
}

func (s *server) mcpFind(w http.ResponseWriter, r *http.Request) (store.MCPConnection, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeErr(w, 404, "connection not found")
		return store.MCPConnection{}, false
	}
	connections, err := s.st.MCPConnections(s.uid(r))
	if err != nil {
		writeErr(w, 500, "could not read connections")
		return store.MCPConnection{}, false
	}
	for _, c := range connections {
		if c.ID == id {
			return c, true
		}
	}
	writeErr(w, 404, "connection not found")
	return store.MCPConnection{}, false
}

func (s *server) mcpUpdate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.mcpFind(w, r)
	if !ok {
		return
	}
	var in struct {
		YoloPermission *string `json:"yoloPermission"`
		Name           *string `json:"name"`
		Scope          *string `json:"scope"`
		Enabled        *bool   `json:"enabled"`
		ExpiresInDays  *int    `json:"expiresInDays"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	oldScope := c.Scope
	if in.Name != nil {
		c.Name = *in.Name
	}
	if in.Scope != nil {
		c.Scope = *in.Scope
	}
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	readOnlyOAuth := c.Kind == "oauth" && oldScope == "read"
	widening := in.Scope != nil && *in.Scope == "write"
	if readOnlyOAuth && widening {
		writeErr(w, 400, "reconnect this client to approve broader OAuth permissions")
		return
	}
	scopeGiven := in.Scope != nil && c.Scope != "read"
	if s.role(r) == "viewer" && scopeGiven {
		writeErr(w, 403, "viewer connections are read-only")
		return
	}
	if in.ExpiresInDays != nil {
		var err error
		expiry, expiryErr := mcpExpiry(*in.ExpiresInDays)
		err = expiryErr
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if c.Kind == "oauth" && expiry > c.ExpiresAt {
			writeErr(w, 400, "reconnect this OAuth client to renew authorization")
			return
		}
		c.ExpiresAt = expiry
	}
	if in.YoloPermission != nil && *in.YoloPermission != "off" && (c.Scope != "write" || s.role(r) == "viewer") {
		writeErr(w, 403, "YOLO requires Read & manage")
		return
	}
	if err := s.st.UpdateMCPWithPermission(s.uid(r), c.ID, c.Name, c.Scope, c.Enabled, c.ExpiresAt, in.YoloPermission); err != nil {
		writeErr(w, 400, "use a name of 1–100 characters and read or write permission")
		return
	}
	s.eventRequest(r, "mcp-update", "", map[string]any{"yoloPermission": in.YoloPermission, "name": c.Name, "scope": c.Scope, "enabled": c.Enabled})
	s.mcpStatus(w, r)
}

func (s *server) mcpRotate(w http.ResponseWriter, r *http.Request) {
	c, ok := s.mcpFind(w, r)
	if !ok {
		return
	}
	if c.Kind != "bearer" {
		writeErr(w, 400, "reconnect this OAuth client to renew authorization")
		return
	}
	raw, err := auth.NewToken()
	if err != nil {
		writeErr(w, 500, "could not rotate credential")
		return
	}
	secret := "reet_mcp_" + raw
	if err := s.st.RotateMCPConnection(s.uid(r), c.ID, auth.HashToken(secret)); err != nil {
		writeErr(w, 500, "could not rotate credential")
		return
	}
	s.eventRequest(r, "mcp-rotate", "", map[string]any{"name": c.Name})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"connection": c, "token": secret})
}

func (s *server) mcpRevoke(w http.ResponseWriter, r *http.Request) {
	c, ok := s.mcpFind(w, r)
	if !ok {
		return
	}
	if err := s.st.RevokeMCPConnection(s.uid(r), c.ID); err != nil {
		writeErr(w, 500, "could not revoke credential")
		return
	}
	s.eventRequest(r, "mcp-revoke", "", map[string]any{"name": c.Name})
	w.WriteHeader(204)
}

func (s *server) mcpRevokeAll(w http.ResponseWriter, r *http.Request) {
	if err := s.st.RevokeMCPConnections(s.uid(r)); err != nil {
		writeErr(w, 500, "could not revoke credentials")
		return
	}
	s.eventRequest(r, "mcp-revoke-all", "", nil)
	w.WriteHeader(204)
}
