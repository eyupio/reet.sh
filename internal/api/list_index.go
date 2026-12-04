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

// listIndexEntry is one skill the index serves: what hostedIndex writes for it, and the skill whose files are served.
type listIndexEntry struct {
	Name, Description string
	Files             []string
	Skill             store.HostedSkill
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

// ownHost reports whether host is this server: the host the request came in by, or that of its public address.
func (s *server) ownHost(r *http.Request, host string) bool {
	if host == "" {
		return false
	}
	if strings.EqualFold(host, r.Host) {
		return true
	}
	u, err := url.Parse(s.publicOrigin())
	return err == nil && strings.EqualFold(host, u.Host)
}

// listIndexEntries is the skills on a list that the CLI can install from this server: hosted ones stored with this
// server's own host whose page is still published. A skill on another reet is for that reet to serve. The CLI throws
// away a whole index for one bad entry, so a skill without a valid name or a description is left out, and a name an
// earlier entry has is not listed again. SKILL.md is always among a skill's files.
func (s *server) listIndexEntries(r *http.Request, skills []store.ListSkill) ([]listIndexEntry, error) {
	var entries []listIndexEntry
	taken := map[string]bool{}
	for _, k := range skills {
		host, username, _ := strings.Cut(k.Source, "/")
		if k.SourceType != "hosted" || !s.ownHost(r, host) || taken[k.Slug] {
			continue
		}
		sk, err := s.st.PublishedHostedSkill(username, k.Slug)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !store.ValidHostedName(sk.Slug) || strings.TrimSpace(sk.Description) == "" {
			continue
		}
		taken[sk.Slug] = true
		entries = append(entries, listIndexEntry{sk.Slug, sk.Description, hostedFileNames(sk), sk})
	}
	return entries, nil
}

// installable is how many skills the index of a list serves; none unless the list can be read at its public address.
func (s *server) installable(r *http.Request, d store.ListDetail) (int, error) {
	if d.Visibility != "public" && (d.Visibility != "link" || !s.linkListsEnabled()) {
		return 0, nil
	}
	entries, err := s.listIndexEntries(r, d.Skills)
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
	entries, err := s.listIndexEntries(r, d.Skills)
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
		skills[i] = map[string]any{"name": e.Name, "description": e.Description, "files": e.Files}
	}
	writeJSON(w, 200, map[string]any{"skills": skills})
}

func (s *server) listIndexFile(w http.ResponseWriter, r *http.Request) {
	d, ok := s.readableList(w, r)
	if !ok {
		return
	}
	// Only the skill asked for is loaded, not every bundle on the list; of two that share a name the first still wins.
	var named []store.ListSkill
	for _, k := range d.Skills {
		if k.Slug == r.PathValue("name") {
			named = append(named, k)
		}
	}
	entries, err := s.listIndexEntries(r, named)
	if err != nil {
		writeFault(w, "could not read that list", err)
		return
	}
	if len(entries) == 0 {
		http.NotFound(w, r)
		return
	}
	serveHostedFile(w, r, entries[0].Skill, r.PathValue("file"))
}
