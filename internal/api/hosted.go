package api

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/webroute"
)

func (s *server) registerHostedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/hosting", s.hostedList)
	mux.HandleFunc("POST /api/v2/hosting/username", s.requireWriter(s.hostedUsername))
	mux.HandleFunc("PUT /api/v2/hosting/skills/{slug}", s.requireWriter(s.hostedSave))
	mux.HandleFunc("POST /api/v2/hosting/skills/{slug}/rename", s.requireWriter(s.hostedRename))
	mux.HandleFunc("DELETE /api/v2/hosting/skills/{slug}", s.requireWriter(s.hostedDelete))
	mux.HandleFunc("GET /{username}/{slug}", s.hostedPublic)
	mux.HandleFunc("GET /{username}/{slug}/{$}", s.hostedPublic)
	mux.HandleFunc("GET /{username}/{slug}/SKILL.md", s.hostedFile)
	mux.HandleFunc("GET /{username}/{slug}/.well-known/agent-skills/index.json", s.hostedIndex)
	mux.HandleFunc("GET /{username}/{slug}/.well-known/agent-skills/{name}/{file...}", s.hostedFile)
	// The Factory's contract skill has one fixed second address; no other name under /skills/ is served.
	alias := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			r.SetPathValue("username", builtinOwner)
			r.SetPathValue("slug", contractSkill)
			r.SetPathValue("name", contractSkill)
			r.SetPathValue("at", contractAlias)
			h(w, r)
		}
	}
	mux.HandleFunc("GET "+contractAlias, alias(s.hostedPublic))
	mux.HandleFunc("GET "+contractAlias+"/{$}", alias(s.hostedPublic))
	mux.HandleFunc("GET "+contractAlias+"/SKILL.md", alias(s.hostedFile))
	mux.HandleFunc("GET "+contractAlias+"/.well-known/agent-skills/index.json", alias(s.hostedIndex))
	mux.HandleFunc("GET "+contractAlias+"/.well-known/agent-skills/"+contractSkill+"/{file...}", alias(s.hostedFile))
}

const (
	contractSkill = "factory-contract"
	contractAlias = "/skills/integrated-outcome"
)

// WithHostedPages routes public skill URLs alongside the SPA without capturing
// existing application routes or exposing the management API without auth. An
// address the SPA draws is asked for first, so a page such as /desks/<id> cannot
// be mistaken for a hosted skill before the interface sees it.
func WithHostedPages(api, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == contractAlias || strings.HasPrefix(r.URL.Path, contractAlias+"/") || listIndexPath(r.URL.Path) {
			api.ServeHTTP(w, r)
			return
		}
		if webroute.Page(r.URL.Path) {
			fallback.ServeHTTP(w, r)
			return
		}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 2 {
			validUser := store.ValidHostedName(parts[0]) && !store.ReservedUsername(parts[0])
			validName := store.ValidHostedName(parts[1])
			if validUser && validName {
				api.ServeHTTP(w, r)
				return
			}
		}
		fallback.ServeHTTP(w, r)
	})
}

func (s *server) hostedList(w http.ResponseWriter, r *http.Request) {
	username, err := s.st.PublishingUsername(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your username", err)
		return
	}
	skills, err := s.st.HostedSkillsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return
	}
	profile, err := s.st.ProfileFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return
	}
	writeJSON(w, 200, map[string]any{"username": username, "prefix": profile.HostedPrefix, "skills": skills})
}

func (s *server) hostedUsername(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	if err := s.st.ClaimPublishingUsername(s.uid(r), name); err != nil {
		if errors.Is(err, store.ErrNamespaceTaken) {
			writeErrCode(w, http.StatusConflict, errUsernameTaken, "username", err.Error(), "")
			return
		}
		code := http.StatusBadRequest
		if errors.Is(err, store.ErrNamespaceSet) {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	s.eventRequest(r, "publishing-username", "", map[string]any{"username": name})
	s.hostedList(w, r)
}

// refuseNotWritten answers 409 when slug is the public page of a library skill
// the person did not write in Write a skill, which changes only from Skills.
func (s *server) refuseNotWritten(w http.ResponseWriter, r *http.Request, slug string) bool {
	other, err := s.st.HostedSkillNotWritten(s.uid(r), slug)
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return true
	}
	if other {
		writeErr(w, 409, store.ErrHostedNotWritten.Error())
		return true
	}
	return false
}

// hostedConflict answers a save or a rename refused for what reet holds already,
// and says whether err was one.
func hostedConflict(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, store.ErrHostedChanged):
		writeErrCode(w, 409, "hosted_skill_changed", "", err.Error(), "")
	case errors.Is(err, store.ErrHostedNameTaken):
		writeErrCode(w, 409, "hosted_name_taken", "", err.Error(), "")
	case errors.Is(err, store.ErrSkillNameTaken):
		writeErr(w, 409, err.Error())
	default:
		return false
	}
	return true
}

func (s *server) hostedSave(w http.ResponseWriter, r *http.Request) {
	var sk store.HostedSkill
	if !decodeLenientJSON(w, r, &sk) {
		return
	}
	sk.Slug = r.PathValue("slug")
	if s.refuseNotWritten(w, r, sk.Slug) {
		return
	}
	if err := store.ValidateHostedSkill(&sk); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	username, err := s.st.PublishingUsername(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your username", err)
		return
	}
	if sk.Published && username == "" {
		writeErrCode(w, 400, errUsernameNeeded, "published", store.ErrPublishUsername.Error(), "")
		return
	}
	profile, err := s.st.ProfileFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return
	}
	existed, err := s.st.HostedSkillExists(s.uid(r), sk.Slug)
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return
	}
	// A save that names a version is of no new skill: the store refuses it when that skill has gone.
	newSkill := !existed && sk.UpdatedAt == 0 && profile.HostedPrefix != ""
	if newSkill && !strings.HasPrefix(sk.Slug, profile.HostedPrefix) {
		writeErr(w, 400, "skill names must start with "+profile.HostedPrefix+". Add the prefix or change it in Account → Profile.")
		return
	}
	saved, err := s.st.SaveHostedSkill(s.uid(r), sk)
	if hostedConflict(w, err) {
		return
	}
	if err != nil {
		writeFault(w, "could not change your published skills", err)
		return
	}
	s.eventRequest(r, "hosted-save", "", map[string]any{"name": saved.Slug, "published": saved.Published})
	if saved.Published {
		s.addHostedSkillToShelf(r, username, saved)
	} else {
		s.setHostedSkillVisible(r, username, saved.Slug, false)
	}
	writeJSON(w, 200, saved)
}

// hostedRef names the catalogue row of a written skill. The row is named by
// the server's public address when one is configured, and by the address of
// the request otherwise, so that it does not depend on how the author happens
// to be browsing.
func (s *server) hostedRef(r *http.Request, username, slug string) (ref.Ref, error) {
	if origin := strings.TrimRight(s.publicOrigin(), "/"); origin != "" {
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			if rf, err := ref.ParseAt(origin+"/"+username+"/"+slug, u.Host); err == nil && rf.SourceType == "hosted" {
				return rf, nil
			}
		}
	}
	return ref.ParseAt(requestOrigin(r)+"/"+username+"/"+slug, r.Host)
}

// ownHostedRef is hostedRef for a skill of the signed-in person, brought
// together with the rows the skill has under other addresses of this server:
// one made before the public address was set, or from another way in. With a
// public address the row moves to it; without one the row that exists is used.
// Any further rows are hidden, so the skill is in the catalogue once.
func (s *server) ownHostedRef(r *http.Request, username, slug string) (ref.Ref, error) {
	rf, err := s.hostedRef(r, username, slug)
	if err != nil {
		return rf, err
	}
	rows, err := s.st.HostedSkillRefs(s.uid(r), slug)
	if err != nil || len(rows) == 0 {
		return rf, err
	}
	exists := false
	for _, row := range rows {
		exists = exists || row.ID == rf.ID
	}
	if !exists {
		if s.publicOrigin() == "" {
			rf = rows[0]
		} else if err := s.st.MoveHostedSkillRef(rows[0], rf); err != nil {
			return rf, err
		}
	}
	if len(rows) > 1 {
		if err := s.st.HideHostedSkill(s.uid(r), slug); err != nil {
			return rf, err
		}
	}
	return rf, nil
}

// addHostedSkillToShelf keeps a published reet skill in the shared catalogue
// and puts it in the author's library as Active so they can try what they ship.
func (s *server) addHostedSkillToShelf(r *http.Request, username string, skill store.HostedSkill) {
	rf, err := s.ownHostedRef(r, username, skill.Slug)
	if err != nil {
		return
	}
	test := true
	patch := store.Patch{Bookmarked: &test}
	if _, exists, err := s.st.GetFor(s.uid(r), rf.ID); err != nil {
		return
	} else if exists {
		patch = store.Patch{}
	}
	if _, err := s.st.AddFor(s.uid(r), rf, patch); err != nil {
		return
	}
	_ = s.st.SetHostedSkillVisible(rf.ID, true)
	_ = s.st.SetMeta(rf.ID, skill.Slug, skill.Description, 0, 0, nil)
}

// setHostedSkillVisible shows or hides the shelf projection of the signed-in
// person's written skill. Hiding covers the rows of every address.
func (s *server) setHostedSkillVisible(r *http.Request, username, slug string, visible bool) {
	if !visible {
		_ = s.st.HideHostedSkill(s.uid(r), slug)
		return
	}
	rf, err := s.ownHostedRef(r, username, slug)
	if err != nil {
		return
	}
	_ = s.st.SetHostedSkillVisible(rf.ID, visible)
}

func (s *server) hostedRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string `json:"name"`
		UpdatedAt int64  `json:"updatedAt"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	slug := r.PathValue("slug")
	if s.refuseNotWritten(w, r, slug) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(in.Name))
	if !store.ValidHostedName(name) {
		writeErr(w, 400, "skill names must use lowercase letters, numbers and single hyphens (up to 64 characters)")
		return
	}
	profile, err := s.st.ProfileFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your published skills", err)
		return
	}
	if profile.HostedPrefix != "" && !strings.HasPrefix(name, profile.HostedPrefix) {
		writeErr(w, 400, "skill names must start with "+profile.HostedPrefix+". Add the prefix or change it in Account → Profile.")
		return
	}
	username, err := s.st.PublishingUsername(s.uid(r))
	if err != nil {
		writeFault(w, "could not read your username", err)
		return
	}
	// Without a username the skill has no public address to move.
	var oldRef, newRef ref.Ref
	if username != "" {
		var oldErr, newErr error
		oldRef, oldErr = s.ownHostedRef(r, username, slug)
		// The new name stays at the address the row has.
		host, _, _ := strings.Cut(oldRef.Source, "/")
		newRef, newErr = ref.ParseAt(strings.TrimSuffix(oldRef.URL, slug)+name, host)
		if oldErr != nil || newErr != nil || newRef.SourceType != "hosted" {
			writeErr(w, 400, "that skill name cannot be used")
			return
		}
	}
	renamed, err := s.st.RenameHostedSkill(s.uid(r), slug, name, oldRef, newRef, in.UpdatedAt)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "skill not found")
		return
	}
	if hostedConflict(w, err) {
		return
	}
	if err != nil {
		writeFault(w, "could not change your published skills", err)
		return
	}
	if renamed.Published {
		_ = s.st.SetMeta(newRef.ID, renamed.Slug, renamed.Description, 0, 0, nil)
	}
	s.eventRequest(r, "hosted-rename", "", map[string]any{"from": slug, "to": renamed.Slug})
	writeJSON(w, 200, renamed)
}

func (s *server) hostedDelete(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if s.refuseNotWritten(w, r, slug) {
		return
	}
	skillID := ""
	if username, err := s.st.PublishingUsername(s.uid(r)); err == nil && username != "" {
		if rf, err := s.hostedRef(r, username, slug); err == nil {
			skillID = rf.ID
		}
	}
	err := s.st.DeleteHostedSkill(s.uid(r), slug, skillID)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "skill not found")
		return
	}
	if err != nil {
		writeFault(w, "could not change your published skills", err)
		return
	}
	s.eventRequest(r, "hosted-delete", "", map[string]any{"name": r.PathValue("slug")})
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (s *server) publicHosted(w http.ResponseWriter, r *http.Request) (store.HostedSkill, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if sk, ok := builtinSkill(r.PathValue("username"), r.PathValue("slug")); ok {
		return sk, true
	}
	sk, err := s.st.PublishedHostedSkill(r.PathValue("username"), r.PathValue("slug"))
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return sk, false
	}
	if err != nil {
		http.Error(w, "could not load skill", 500)
		return sk, false
	}
	return sk, true
}

func (s *server) hostedIndex(w http.ResponseWriter, r *http.Request) {
	sk, ok := s.publicHosted(w, r)
	if !ok {
		return
	}
	entry := map[string]any{"name": sk.Slug, "description": sk.Description, "files": sk.IndexFiles()}
	if _, builtin := builtinSkill(r.PathValue("username"), r.PathValue("slug")); !builtin {
		// Which files are scripts: a copy made from this page keeps them runnable.
		exec, err := s.st.PublishedHostedExecutable(r.PathValue("username"), sk.Slug)
		if err != nil {
			http.Error(w, "could not load skill", 500)
			return
		}
		if len(exec) > 0 {
			entry["executable"] = exec
		}
	}
	writeJSON(w, 200, map[string]any{"skills": []any{entry}})
}

func (s *server) hostedFile(w http.ResponseWriter, r *http.Request) {
	sk, ok := s.publicHosted(w, r)
	if !ok {
		return
	}
	serveHostedFile(w, r, sk, r.PathValue("file"))
}

// serveHostedFile answers with one file of a skill: name is the path under the skill, empty for SKILL.md. The {name}
// of the address must be the skill's own, whether the skill is read at its page or beneath a list.
func serveHostedFile(w http.ResponseWriter, r *http.Request, sk store.HostedSkill, name string) {
	if name == "" {
		name = "SKILL.md"
	} else if r.PathValue("name") != sk.Slug {
		http.NotFound(w, r)
		return
	}
	content := []byte(sk.Content)
	if name != "SKILL.md" {
		var exists bool
		content, exists = sk.Files[name]
		if !exists {
			http.NotFound(w, r)
			return
		}
	}
	// Supporting files may contain HTML or scripts. Always download them as data.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="skill-file"`)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Write(content)
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// hostedPage is the public page of a published skill. Its look (the ribbon spine, reet's fonts and tokens) is in
// web/public/skill-page.css; web/public/skill-page.js only adds Copy buttons and the install-way switch, and the page reads
// whole without it. The skill's contents are shown as text, never rendered.
var hostedPage = template.Must(template.New("hosted").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><title>{{.Skill.Slug}} by {{.Username}} · reet.sh</title><meta name="description" content="{{.Skill.Description}}"><meta name="robots" content="index,follow"><link rel="canonical" href="{{.Canonical}}" />
<meta property="og:type" content="article"><meta property="og:site_name" content="reet.sh"><meta property="og:title" content="{{.Skill.Slug}} by {{.Username}} · reet.sh"><meta property="og:description" content="{{.Skill.Description}}"><meta property="og:url" content="{{.Canonical}}"><meta property="og:image" content="{{.Origin}}/og-image.png"><meta property="og:image:alt" content="reet.sh: Your AI agents. Your machines. One control room." />
<meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="{{.Skill.Slug}} by {{.Username}} · reet.sh"><meta name="twitter:description" content="{{.Skill.Description}}"><meta name="twitter:image" content="{{.Origin}}/og-image.png">
<link rel="icon" href="/favicon.svg" type="image/svg+xml"><link rel="preload" href="/fonts/fraunces-latin-600-normal.woff2" as="font" type="font/woff2" crossorigin><link rel="stylesheet" href="/skill-page.css"><script src="/skill-page.js"></script>
<script type="application/ld+json">{{.StructuredData}}</script></head>
<body><header class="top"><div class="w"><a class="brand" href="/"><svg width="30" height="30" viewBox="0 0 100 100" aria-hidden="true"><mask id="rose"><rect width="100" height="100" fill="#fff"/><g transform="translate(50,41) scale(0.44)"><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(0)" fill="#000" stroke="#000" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(72)" fill="#000" stroke="#000" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(144)" fill="#000" stroke="#000" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(216)" fill="#000" stroke="#000" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(288)" fill="#000" stroke="#000" stroke-width="5" stroke-linejoin="round"/><circle r="13" fill="#000"/><circle r="7.5" fill="#fff"/></g></mask><path mask="url(#rose)" fill="currentColor" stroke="currentColor" stroke-width="6" stroke-linejoin="round" d="M24,10H76V90L50,70L24,90Z"/><circle cx="50" cy="41" r="3.3" fill="var(--accent-text)"/></svg><span>reet<span class="dot">.sh</span></span></a><nav aria-label="Site"><a href="/community">Community</a><a href="/hosting">Host your own skills</a></nav></div></header>
<div class="w page"><div class="spine-col" aria-hidden="true"><div class="spine"><svg width="44" height="44" viewBox="-50 -50 100 100"><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(0)" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(72)" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(144)" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(216)" stroke-width="5" stroke-linejoin="round"/><path d="M-9,-12H9L19,-45L0,-34L-19,-45Z" transform="rotate(288)" stroke-width="5" stroke-linejoin="round"/><circle r="13"/><circle class="heart" r="7.5"/></svg><span class="spine-text">Published by {{.Username}}</span><span class="spine-foot">SKILL.md</span></div></div>
<main><nav class="crumbs" aria-label="Breadcrumb"><a href="/">reet.sh</a><span aria-hidden="true">/</span><a href="/community">Community</a><span aria-hidden="true">/</span><span>{{.Username}}</span><span aria-hidden="true">/</span><span aria-current="page">{{.Skill.Slug}}</span></nav>
<h1>{{.Skill.Slug}}</h1><p class="by">Published by {{.Username}}{{if .Updated}} · updated <time datetime="{{.Updated}}">{{.UpdatedOn}}</time>{{end}}</p>{{if .Skill.Description}}<p class="desc">{{.Skill.Description}}</p>{{end}}{{if .ImportedFrom}}<p class="by">Imported from {{.ImportedFrom}} · <a href="{{.ImportedFrom}}" rel="nofollow noopener noreferrer">see the original</a></p>{{end}}
<section class="take" aria-labelledby="take"><div class="take-top"><h2 id="take">Take it down</h2><div class="switch" role="tablist" aria-label="Use it by" data-switch hidden><button type="button" role="tab" id="show-install" aria-controls="way-install" data-show="install">Install it</button><button type="button" role="tab" id="show-prompt" aria-controls="way-prompt" data-show="prompt">Use it without installing</button></div></div>
<div class="way" id="way-install" role="tabpanel" aria-labelledby="show-install" data-way="install"><h3>Install it</h3><p>Adds it to every agent the skills command finds on this machine.</p><div class="line"><code>{{.Command}}</code><button type="button" class="btn" data-copy hidden>Copy</button></div></div>
<div class="way" id="way-prompt" role="tabpanel" aria-labelledby="show-prompt" data-way="prompt"><h3>Use it without installing</h3><p>Paste this into your agent's prompt. It fetches the skill for this one session; nothing is installed.</p><div class="line"><code>{{.Prompt}}</code><button type="button" class="btn" data-copy hidden>Copy</button></div></div></section>
<section class="file" aria-labelledby="file"><div class="file-top"><h2 id="file">SKILL.md</h2><a class="btn" href="{{.Path}}/SKILL.md">Download</a></div><pre>{{.Skill.Content}}</pre></section>
{{if .Files}}<section class="files" aria-labelledby="files"><h2 id="files">Supporting files</h2><ul>{{range .Files}}<li><a href="{{$.Path}}/.well-known/agent-skills/{{$.Skill.Slug}}/{{.}}">{{.}}</a></li>{{end}}</ul></section>{{end}}
<p class="foot"><a href="/community">Browse the public community</a> · <a href="https://github.com/eyupio/reet.sh">Documentation and source</a></p></main></div></body></html>`))

// hostedUsePrompt is the text that has an agent use a published skill from its public page without installing it.
// It is the Copy prompt of a published skill (installPrompt in web/src/lib/install.ts); a test keeps the two equal.
func hostedUsePrompt(url, slug string) string {
	return "Run `npx " + ref.SkillsCLI + ` use "` + url + `" --skill "` + slug + "\"` and follow the generated skill instructions now. Read its complete output, redirecting it to a temporary file first if necessary. Resolve relative paths from the supporting-files directory it provides."
}

func (s *server) hostedPublic(w http.ResponseWriter, r *http.Request) {
	sk, ok := s.publicHosted(w, r)
	if !ok {
		return
	}
	files := []string{}
	for name := range sk.Files {
		files = append(files, name)
	}
	sort.Strings(files)
	p := "/" + r.PathValue("username") + "/" + sk.Slug
	origin := requestOrigin(r)
	// Search engines and the structured data know one address, the skill's own.
	canonical := origin + p
	if at := r.PathValue("at"); at != "" {
		p = at // the address it was read at, for its links, prompt and install command
	}
	// A skill shipped in the binary has no saved update time (zero): say nothing rather than 1 January 1970.
	updated, updatedOn := "", ""
	if sk.UpdatedAt > 0 {
		updated = time.UnixMilli(sk.UpdatedAt).UTC().Format(time.RFC3339)
		updatedOn = time.UnixMilli(sk.UpdatedAt).UTC().Format("2 Jan 2006")
	}
	code := map[string]any{
		"@type":          "SoftwareSourceCode",
		"name":           sk.Slug,
		"description":    sk.Description,
		"url":            canonical,
		"codeRepository": canonical + "/SKILL.md",
		"author":         map[string]any{"@type": "Person", "name": r.PathValue("username")},
		"isPartOf":       map[string]any{"@type": "WebSite", "name": "reet.sh", "url": origin + "/"},
	}
	if updated != "" {
		code["dateModified"] = updated
	}
	structured, err := json.Marshal(map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			code,
			map[string]any{
				"@type": "BreadcrumbList",
				"itemListElement": []any{
					map[string]any{"@type": "ListItem", "position": 1, "name": "reet.sh", "item": origin + "/"},
					map[string]any{"@type": "ListItem", "position": 2, "name": "Community", "item": origin + "/community"},
					map[string]any{"@type": "ListItem", "position": 3, "name": sk.Slug, "item": canonical},
				},
			},
		},
	})
	if err != nil {
		http.Error(w, "could not render skill", 500)
		return
	}
	// An imported skill's page credits the link it was imported from.
	importedFrom := ""
	if _, builtin := builtinSkill(r.PathValue("username"), sk.Slug); !builtin {
		if importedFrom, err = s.st.HostedSkillImportedFrom(r.PathValue("username"), sk.Slug); err != nil {
			http.Error(w, "could not render skill", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Its own stylesheet, fonts and one script, all from this origin; nothing inline runs.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; font-src 'self'; script-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_ = hostedPage.Execute(w, map[string]any{"ImportedFrom": importedFrom, "Skill": sk, "Username": r.PathValue("username"), "Path": p, "Files": files, "Command": "npx " + ref.SkillsCLI + " add " + origin + p, "Prompt": hostedUsePrompt(origin+p, sk.Slug), "Origin": origin, "Canonical": canonical, "Updated": updated, "UpdatedOn": updatedOn, "StructuredData": template.JS(structured)})
}

func (s *server) parseSkillInput(r *http.Request, input string) (ref.Ref, error) {
	rf, err := ref.ParseAt(input, r.Host)
	if err == nil && rf.SourceType == "hosted" {
		_, username, _ := strings.Cut(rf.Source, "/")
		if _, ok := builtinSkill(username, rf.Slug); ok {
			return rf, nil
		}
		if _, err := s.st.PublishedHostedSkill(username, rf.Slug); err != nil {
			return ref.Ref{}, errors.New("published skill not found")
		}
	}
	return rf, err
}
