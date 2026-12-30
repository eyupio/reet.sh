package api

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
)

func stageLabel(sk store.Skill) string {
	switch sk.Status {
	case store.SkillActive:
		return "Active"
	case store.SkillArchived:
		return "Archived"
	}
	if sk.Used {
		return "In use"
	}
	if sk.Bookmarked {
		return "To test"
	}
	return "Parked"
}

func filterFromRequest(r *http.Request) store.Filter {
	q := r.URL.Query()
	f := store.Filter{
		Tab:     q.Get("tab"),
		Query:   q.Get("q"),
		Sort:    q.Get("sort"),
		Env:     q.Get("env"),
		Machine: q.Get("machine"),
		Only:    q.Get("only"),
		Stage:   q.Get("stage"),
	}
	// status (active or archived) is the library status the MCP tools filter
	// on; the store reads it as the stage of the same name.
	if status := q.Get("status"); status != "" {
		f.Stage = status
	}
	for _, raw := range q["tag"] {
		for _, part := range strings.Split(raw, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
				f.Tags = append(f.Tags, id)
			}
		}
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 && n <= 1000 {
		f.Limit = n
	}
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		f.Offset = n
	}
	return f
}

// canonicalShelfListing folds an unlinked machine copy under a linked skill of
// the same name only for the unfiltered shelf. A narrowed view can be the only
// one that holds the machine copy, so folding there could hide the skill
// entirely; the person asked for that machine or stage and still gets its card.
func canonicalShelfListing(f store.Filter) bool {
	return f.Machine == "" && f.Env == "" && f.Stage == "" && f.Only == "" &&
		len(f.Tags) == 0 && f.Query == "" && f.SourceType == "" && !f.Untagged &&
		(f.Tab == "" || f.Tab == "all")
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	compact := q.Get("compact") == "1" || q.Get("compact") == "true" || q.Get("fields") != ""
	filter := filterFromRequest(r)
	filter.Compact = compact
	filter.Canonical = canonicalShelfListing(filter)
	skills, counts, err := s.st.ListFor(s.uid(r), filter)
	if err == nil && q.Get("library") == "1" {
		skills, err = s.withLibraryOnlySkills(s.uid(r), filter, skills, &counts)
	}
	if err != nil {
		writeFault(w, "could not read your library", err)
		return
	}
	if compact {
		fields := []string{"id", "name", "source", "sourceType", "stage", "liked", "bookmarked", "tags", "environment_count"}
		if raw := strings.TrimSpace(q.Get("fields")); raw != "" {
			fields = nil
			allowed := map[string]bool{"id": true, "name": true, "source": true, "sourceType": true, "status": true, "stage": true, "liked": true, "bookmarked": true, "tags": true, "environment_count": true}
			for _, field := range strings.Split(raw, ",") {
				field = strings.TrimSpace(field)
				if field == "" {
					continue
				}
				if !allowed[field] {
					writeErrCode(w, 400, errInvalidField, "fields", "unknown compact field: "+field, "Use id, name, source, sourceType, status, liked, tags or environment_count.")
					return
				}
				fields = append(fields, field)
			}
			if len(fields) == 0 {
				fields = []string{"id", "name"}
			}
		}
		if raw := strings.TrimSpace(q.Get("fields")); raw == "" {
			compactSkills := make([]compactSkill, len(skills))
			for i, sk := range skills {
				compactSkills[i] = compactSkill{
					ID: sk.ID, Name: sk.Name, Source: sk.Source, SourceType: sk.SourceType,
					Stage: stageKey(sk), Liked: sk.Liked, Bookmarked: sk.Bookmarked,
					Tags: compactTagNames(sk), EnvironmentCount: sk.EnvironmentCount,
				}
			}
			writeJSON(w, 200, map[string]any{"skills": compactSkills, "counts": counts})
			return
		}
		compactSkills := make([]map[string]any, 0, len(skills))
		for _, sk := range skills {
			row := make(map[string]any, len(fields))
			for _, field := range fields {
				switch field {
				case "id":
					row["id"] = sk.ID
				case "name":
					row["name"] = sk.Name
				case "source":
					row["source"] = sk.Source
				case "sourceType":
					row["sourceType"] = sk.SourceType
				case "status":
					row["status"] = sk.Status
				case "stage":
					row["stage"] = stageKey(sk)
				case "liked":
					row["liked"] = sk.Liked
				case "bookmarked":
					row["bookmarked"] = sk.Bookmarked
				case "tags":
					row["tags"] = compactTagNames(sk)
				case "environment_count":
					row["environment_count"] = sk.EnvironmentCount
				}
			}
			compactSkills = append(compactSkills, row)
		}
		writeJSON(w, 200, map[string]any{"skills": compactSkills, "counts": counts})
		return
	}
	writeJSON(w, 200, map[string]any{"skills": skills, "counts": counts})
}

// withLibraryOnlySkills adds, for library=1 (the MCP tools), the library
// skills no shelf row stands for, such as one written and never published,
// keyed by library id (ruling R47). They have no likes, tags or machines, so
// a filter on those leaves them out; text matches name, id and description.
// The whole list is put back in the listing's order. A paged listing is left
// as it is.
//
// counts, when given, are the listing's counts over the whole library, and
// count these skills too, whatever the filter.
func (s *server) withLibraryOnlySkills(uid int64, f store.Filter, skills []store.Skill, counts *store.LibraryCounts) ([]store.Skill, error) {
	extra, err := s.st.LibrarySkillsWithoutShelfFor(uid)
	if err != nil || len(extra) == 0 {
		return skills, err
	}
	if counts != nil {
		counts.Add(extra)
	}
	if f.Limit > 0 || f.Offset > 0 || (f.Tab != "" && f.Tab != "all") || len(f.Tags) > 0 || f.Env != "" || f.Machine != "" || f.Only != "" || f.SourceType != "" {
		return skills, nil
	}
	switch f.Stage {
	case "", store.SkillActive, store.SkillArchived:
	default:
		return skills, nil
	}
	term := strings.ToLower(strings.TrimSpace(f.Query))
	if strings.Contains(term, "#") {
		return skills, nil
	}
	for _, sk := range extra {
		if f.Stage != "" && sk.Status != f.Stage {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(sk.Name+"\n"+sk.ID+"\n"+sk.Description), term) {
			continue
		}
		if f.Compact {
			sk.Tags = []store.Tag{}
		}
		skills = append(skills, sk)
	}
	sort.SliceStable(skills, func(i, j int) bool {
		a, b := skills[i], skills[j]
		switch f.Sort {
		case "name":
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "installs":
			if a.Installs != b.Installs {
				return a.Installs > b.Installs
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		if a.UpdatedAt != b.UpdatedAt {
			return a.UpdatedAt > b.UpdatedAt
		}
		return a.CreatedAt > b.CreatedAt
	})
	return skills, nil
}

// compactSkill is the default compact listing shape. A struct marshals much
// faster than a map per row; the custom fields= form keeps its map path.
type compactSkill struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Source           string   `json:"source"`
	SourceType       string   `json:"sourceType"`
	Stage            string   `json:"stage"`
	Liked            bool     `json:"liked"`
	Bookmarked       bool     `json:"bookmarked"`
	Tags             []string `json:"tags"`
	EnvironmentCount int      `json:"environment_count"`
}

func compactTagNames(sk store.Skill) []string {
	names := make([]string, 0, len(sk.Tags))
	for _, tag := range sk.Tags {
		names = append(names, tag.Name)
	}
	return names
}

// stageKey keeps the keys the Skills page reads until it shows Active and
// Archived: an Active skill reads as In use and an Archived one as Parked.
func stageKey(sk store.Skill) string {
	switch sk.Status {
	case store.SkillActive:
		return "use"
	case store.SkillArchived:
		return "shelf"
	}
	if sk.Used {
		return "use"
	}
	if sk.Bookmarked {
		return "try"
	}
	return "shelf"
}

// shelfNoteMax is how many characters a skill's note may hold: the most the
// MCP tools take (notes in mcp/src/server.ts), which is more than the note box
// on the Skills page does (4000). A note comes back on every list and is
// searched by every query, so it is bounded.
const shelfNoteMax = 20000

// stageFlagsRetired refuses the two flags the library no longer keeps, and says
// what to send instead.
func stageFlagsRetired(w http.ResponseWriter, p store.Patch) bool {
	if p.Bookmarked == nil && p.Used == nil {
		return false
	}
	writeErr(w, 400, "bookmarked and used are retired. Send status active or archived.")
	return true
}

// noteTooLong refuses a patch whose note is over shelfNoteMax, and says so.
func noteTooLong(w http.ResponseWriter, p store.Patch) bool {
	if p.Notes == nil || utf8.RuneCountInString(*p.Notes) <= shelfNoteMax {
		return false
	}
	writeErrCode(w, 400, errInvalidField, "notes", fmt.Sprintf("A note is at most %d characters.", shelfNoteMax), "Shorten the note and try again.")
	return true
}

func (s *server) add(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Input string `json:"input"`
		// Status is the library status the person chose, active or
		// archived, as Community's Save offers: a new skill starts with it,
		// and one the library has moves to it. Empty keeps today's add.
		Status string `json:"status"`
		store.Patch
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if stageFlagsRetired(w, in.Patch) {
		return
	}
	if in.Status != "" && in.Status != store.SkillActive && in.Status != store.SkillArchived {
		writeErr(w, 400, "status must be active or archived")
		return
	}
	if noteTooLong(w, in.Patch) {
		return
	}
	rf, err := s.parseSkillInput(r, in.Input)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	_, existed, err := s.st.GetFor(s.uid(r), rf.ID)
	if err == nil && existed {
		// A row whose skill was deleted and waits for its purge is added
		// afresh: AddFor brings it back.
		existed, err = s.st.LiveLibrarySkillFor(s.uid(r), "", rf.ID)
	}
	if err != nil {
		writeFault(w, "could not read your library", err)
		return
	}
	var sk store.Skill
	if in.Status != "" {
		// The status the person chose, applied in the same transaction:
		// a new skill starts with it, one the library has moves to it.
		sk, err = s.st.AddWithStatusFor(s.uid(r), rf, in.Patch, in.Status)
	} else {
		sk, err = s.st.AddFor(s.uid(r), rf, in.Patch)
	}
	if errors.Is(err, store.ErrSkillNameTaken) {
		writeErr(w, 409, "A skill with that name is already in your library.")
		return
	}
	if err != nil {
		writeFault(w, "could not change your library", err)
		return
	}
	s.enqueue(rf)
	s.kickSkillCopies(s.uid(r))
	s.eventRequest(r, "add", sk.ID, map[string]any{"name": sk.Name, "created": !existed})
	writeJSON(w, 200, struct {
		store.Skill
		Created bool `json:"created"`
	}{sk, !existed})
}

func (s *server) patch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
		store.Patch
	}
	if !decodeLenientJSON(w, r, &in) || stageFlagsRetired(w, in.Patch) || noteTooLong(w, in.Patch) {
		return
	}
	sk, err := s.st.PatchFor(s.uid(r), in.ID, in.Patch)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "skill not found")
		return
	}
	if err != nil {
		writeFault(w, "could not change your library", err)
		return
	}
	action, detail := patchEvent(sk, in.Patch)
	s.eventRequest(r, action, sk.ID, detail)
	writeJSON(w, 200, sk)
}

func patchEvent(updated store.Skill, p store.Patch) (string, map[string]any) {
	detail := map[string]any{"name": updated.Name}
	switch {
	case p.Notes != nil && p.Liked == nil:
		return "notes", detail
	case p.Liked != nil:
		if *p.Liked {
			return "like", detail
		}
		return "unlike", detail
	}
	return "patch", detail
}

func validIDs(ids []string) bool {
	if len(ids) == 0 || len(ids) > 500 {
		return false
	}
	for _, id := range ids {
		if id == "" {
			return false
		}
	}
	return true
}

// shelfRouteRemoved answers a route of the old shelf, which the Skills page no
// longer calls. A script that still uses one is told what to call instead, and
// nothing changes.
func shelfRouteRemoved(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, http.StatusGone, "This route is retired. Delete skills with POST /api/v2/skills/delete, change a status with POST /api/v2/skills/status and change one skill with PATCH /api/skill.")
}
