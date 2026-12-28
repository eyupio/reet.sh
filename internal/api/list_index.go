package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/eyupio/reet.sh/internal/store"
)

// A public or link list is also an agent-skills index at its own address, so `npx skills add <address>` installs the
// skills on it that this server hosts. The index is built by listIndexEntries and nothing else: the page's count of
// what installs and the index itself cannot disagree.

// maxListIndexSkills is how many of a list's skills are examined for its index. Those past it are simply not listed,
// not installable and not served, as if they were not on the list: a list has no cap of its own, and one anonymous
// request must not do work in proportion to it.
const maxListIndexSkills = 200

// listIndexEntry is one skill the index serves: what hostedIndex writes for it. No bundle is held; the one skill whose
// file is asked for is loaded by its Username and Name, after the entry has said it qualifies.
type listIndexEntry struct {
	Name, Description string
	Files             []string // nil unless the entries were asked for with their files
	Executable        []string // the files that are scripts, with Files; empty for none
	Username          string
}

// listIndexPath reports whether path is the index of a list or one of its files. The API serves these; every other
// address under /l/ is a page the interface draws.
func listIndexPath(path string) bool {
	parts := strings.SplitN(path, "/", 6) // "", "l", slug, ".well-known", "agent-skills", the rest
	if len(parts) != 6 || parts[1] != "l" || parts[2] == "" || parts[3] != ".well-known" || parts[4] != "agent-skills" {
		return false
	}
	return parts[5] == "index.json" || strings.Contains(parts[5], "/")
}

// ownHost reports whether host is this server: the host of its public address when it has one, and the host the request
// came in by when it has not, as hostedRef names the rows of a hosted skill. Never both, so a Host header a caller chose
// does not make the rows of an old address this server's. A host is the same with or without the :443 an https address
// has anyway.
func (s *server) ownHost(r *http.Request, host string) bool {
	own := r.Host
	if origin := s.publicOrigin(); origin != "" {
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		own = u.Host
	}
	host = hostKey(host)
	return host != "" && host == hostKey(own)
}

// hostKey is a host as it is compared: lower case, without a default https port.
func hostKey(host string) string { return strings.TrimSuffix(strings.ToLower(host), ":443") }

// listIndexScope is the part of a list the index looks at.
func listIndexScope(skills []store.ListSkill) []store.ListSkill {
	return skills[:min(len(skills), maxListIndexSkills)]
}

// listIndexEntries is the one place that says which skills on a list the CLI can install from this server, for the
// index, the count on the list and the files it serves alike: hosted ones stored with this server's own host whose
// page is still published. A skill on another reet is for that reet to serve. The CLI throws away a whole index for one
// bad entry, so a skill without a valid name or a description is left out, and a name an earlier entry has is not
// listed again. SKILL.md is always among a skill's files. Only the index needs the file names (withFiles); no skill's
// content or files are ever read into memory here.
func (s *server) listIndexEntries(r *http.Request, skills []store.ListSkill, withFiles bool) ([]listIndexEntry, error) {
	var entries []listIndexEntry
	taken := map[string]bool{}
	for _, k := range listIndexScope(skills) {
		host, username, _ := strings.Cut(k.Source, "/")
		if k.SourceType != "hosted" || !s.ownHost(r, host) || taken[k.Slug] {
			continue
		}
		if sk, ok := builtinSkill(username, k.Slug); ok { // as its own page does, before anything stored under that name
			taken[sk.Slug] = true
			entries = append(entries, listIndexEntry{Name: sk.Slug, Description: sk.Description, Files: sk.IndexFiles(), Username: username})
			continue
		}
		sk, err := s.st.PublishedHostedSummary(username, k.Slug, withFiles)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !store.ValidHostedName(sk.Slug) || strings.TrimSpace(sk.Description) == "" {
			continue
		}
		var exec []string
		if withFiles {
			// The same field the skill's own index carries, so a copy made through the list keeps its scripts runnable.
			if exec, err = s.st.PublishedHostedExecutable(username, sk.Slug); err != nil {
				return nil, err
			}
		}
		taken[sk.Slug] = true
		entries = append(entries, listIndexEntry{Name: sk.Slug, Description: sk.Description, Files: sk.Files, Executable: exec, Username: username})
	}
	return entries, nil
}

// installable is how many skills the index of a list serves; none unless the list can be read at its public address.
func (s *server) installable(r *http.Request, d store.ListDetail) (int, error) {
	if d.Visibility != "public" && (d.Visibility != "link" || !s.linkListsEnabled()) {
		return 0, nil
	}
	entries, err := s.listIndexEntries(r, d.Skills, false)
	return len(entries), err
}

// readableList reads the list at /l/{slug} under the rule publicList uses. When it returns false the answer is written.
func (s *server) readableList(w http.ResponseWriter, r *http.Request) (store.ListDetail, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	d, err := s.publicListFor(r.PathValue("slug"))
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return d, false
	}
	if err != nil {
		writeFault(w, "could not read that list", err)
		return d, false
	}
	return d, true
}

func (s *server) listIndex(w http.ResponseWriter, r *http.Request) {
	d, ok := s.readableList(w, r)
	if !ok {
		return
	}
	entries, err := s.listIndexEntries(r, d.Skills, true)
	if err != nil {
		writeFault(w, "could not read that list", err)
		return
	}
	if len(entries) == 0 {
		http.NotFound(w, r)
		return
	}
	skills := make([]any, len(entries))
	for i, e := range entries {
		entry := map[string]any{"name": e.Name, "description": e.Description, "files": e.Files}
		if len(e.Executable) > 0 {
			entry["executable"] = e.Executable
		}
		skills[i] = entry
	}
	writeJSON(w, 200, map[string]any{"skills": skills})
}

func (s *server) listIndexFile(w http.ResponseWriter, r *http.Request) {
	d, ok := s.readableList(w, r)
	if !ok {
		return
	}
	// Only the skills that could be the one named are asked about, not all the list holds; of two that share a name the
	// first still wins, and the list is cut at the same place as for the index.
	var named []store.ListSkill
	for _, k := range listIndexScope(d.Skills) {
		if k.Slug == r.PathValue("name") {
			named = append(named, k)
		}
	}
	entries, err := s.listIndexEntries(r, named, false)
	if err != nil {
		writeFault(w, "could not read that list", err)
		return
	}
	if len(entries) == 0 {
		http.NotFound(w, r)
		return
	}
	if sk, ok := builtinSkill(entries[0].Username, entries[0].Name); ok {
		serveHostedFile(w, r, sk, r.PathValue("file"))
		return
	}
	// The one bundle read: the skill the entry named, loaded once it is known to be on the list.
	sk, err := s.st.PublishedHostedSkill(entries[0].Username, entries[0].Name)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeFault(w, "could not read that list", err)
		return
	}
	serveHostedFile(w, r, sk, r.PathValue("file"))
}
