package api

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/skillfetch"
	"github.com/eyupio/reet.sh/internal/store"
)

// Adding a list from an address. A person pastes the address of a list, previews what it holds, then adds it. The
// address is the person's, and the list it names is another server's to write: nothing from it is echoed but the list's
// name and description and the refs rebuilt from its skills' addresses (see skillfetch.ReadList). The add reads the list
// again and compares what it finds with what was shown, so a list that changed in between is reviewed again.
//
// Neither route has a limit of its own: add by link has none, and each preview is one request to one address, bounded by
// the fetcher's timeout and read cap.

const (
	sentenceUnreadableList = "could not read that list"
	sentenceListChanged    = "This list changed. Review it again."
	listImportBodyLimit    = 16 << 10 // an address, a status and a hash
)

// importError is an answer worded here, to be shown as it is.
type importError struct {
	status int
	msg    string
}

func (e importError) Error() string { return e.msg }

var errListOverCap = importError{http.StatusBadRequest, fmt.Sprintf("That list has more than %d skills, which is too many to add.", skillfetch.MaxListSkills)}

// importFault answers a list that could not be read. Only wording of this server's own is shown: the address a person
// typed that is not a list's, one the guard refuses, a list over the cap. Everything else, whatever the other server
// said or the transport said of it, is logged and answered as one sentence.
func importFault(w http.ResponseWriter, err error) {
	var shown importError
	if errors.As(err, &shown) {
		writeErr(w, shown.status, shown.msg)
		return
	}
	status := http.StatusBadGateway
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, skillfetch.ErrNotFound) {
		status = http.StatusNotFound
	} else {
		log.Printf("read list to add: %v", err)
	}
	writeErr(w, status, sentenceUnreadableList)
}

// readImportList reads the list at an address as it will be added: the skills are the refs that will be written, each
// from its own address, in the list's order, with this server's own skills hosted ones and none twice. An address on
// this server is read here, with the person's own access, and never fetched.
func (s *server) readImportList(r *http.Request, address string) (skillfetch.List, error) {
	a, err := skillfetch.ParseListAddress(address)
	if err != nil {
		return skillfetch.List{}, importError{http.StatusBadRequest, err.Error()}
	}
	var l skillfetch.List
	if s.ownHost(r, a.Host) {
		l, err = s.readOwnList(r, a)
	} else if reader, ok := s.skillFetcher.(skillListReader); ok {
		l, err = reader.ReadList(r.Context(), a)
	} else {
		err = errors.New("this server cannot read a list from another")
	}
	switch {
	case skillfetch.IsRefusedAddress(err):
		// What add by link says when a skill's files cannot be fetched from such an address.
		return skillfetch.List{}, importError{http.StatusBadRequest, skillCopyProblem(err)}
	case errors.Is(err, skillfetch.ErrListTooLarge):
		return skillfetch.List{}, errListOverCap
	case err != nil:
		return skillfetch.List{}, err
	case l.Name == "": // an answer that is not a list
		return skillfetch.List{}, errors.New("the list has no name")
	case len(l.Skills)+len(l.Rejected) > skillfetch.MaxListSkills: // however it was read, it is not cut short
		return skillfetch.List{}, errListOverCap
	}
	skills, rejected, err := s.importRefs(r, l.Skills)
	if err != nil {
		return skillfetch.List{}, err
	}
	l.Skills, l.Rejected = skills, append(l.Rejected, rejected...)
	return l, nil
}

// readOwnList reads a list on this server by the slug in its address, as the person asking may read it: one they may not
// is no different from one that is not there.
func (s *server) readOwnList(r *http.Request, a skillfetch.ListAddress) (skillfetch.List, error) {
	id, err := s.st.ListIDBySlug(a.Slug)
	if err != nil {
		return skillfetch.List{}, err
	}
	d, err := s.st.ListDetailFor(s.uid(r), s.role(r), id)
	if err != nil {
		return skillfetch.List{}, err
	}
	l := skillfetch.List{Name: d.Name, Description: d.Description, Origin: hostKey(a.Host)}
	for _, k := range d.Skills {
		rf, own, err := s.ownRef(r, k.URL)
		if !own {
			rf, err = ref.ParseListEntry(k.URL)
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return skillfetch.List{}, err
		}
		if err != nil {
			l.Rejected = append(l.Rejected, cmp.Or(k.Name, k.Slug))
			continue
		}
		l.Skills = append(l.Skills, rf)
	}
	return l, nil
}

// ownRef says what an address is to this server. own is whether it is the address of a skill on this server, whoever
// has it. Then rf is the hosted ref, named as hostedRef names it, so that the skill has the one catalogue id however the
// address is written, and err is store.ErrNotFound when no one has published that skill here, as add by link requires, so
// that a list naming a skill that is not here, or a draft, cannot make a catalogue row for it. Any other err is the
// store's. An address that is not this server's is not own, and is for the caller to read as any other.
func (s *server) ownRef(r *http.Request, address string) (rf ref.Ref, own bool, err error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !s.ownHost(r, u.Host) {
		return ref.Ref{}, false, nil
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 {
		return ref.Ref{}, false, nil
	}
	if rf, err = s.hostedRef(r, parts[0], parts[1]); err != nil || rf.SourceType != "hosted" {
		return ref.Ref{}, false, nil // not a name a skill could have
	}
	if _, err = s.st.PublishedHostedSummary(parts[0], parts[1], false); err != nil {
		return ref.Ref{}, true, err
	}
	return rf, true, nil
}

// importRefs makes the refs of a list the ones to add. A skill read as another reet's whose address is on this server is
// this server's hosted skill, which is the one catalogue row it has, if it is published here; if it is not, it is one that
// cannot be added, named by its slug, and never a path source for the same address. The first of any two refs with one id
// is the one kept.
func (s *server) importRefs(r *http.Request, skills []ref.Ref) (kept []ref.Ref, rejected []string, err error) {
	kept = make([]ref.Ref, 0, len(skills))
	seen := map[string]bool{}
	for _, rf := range skills {
		if rf.SourceType == "well-known" {
			own, isOwn, err := s.ownRef(r, rf.URL)
			switch {
			case !isOwn:
			case errors.Is(err, store.ErrNotFound):
				rejected = append(rejected, rf.Slug)
				continue
			case err != nil:
				return nil, nil, err
			default:
				rf = own
			}
		}
		if !seen[rf.ID] {
			seen[rf.ID] = true
			kept = append(kept, rf)
		}
	}
	return kept, rejected, nil
}

// listImportHash pins what was reviewed: the ids, in the list's order. Nothing else about a skill can change what is
// added, so nothing else is in it.
func listImportHash(refs []ref.Ref) string {
	ids := make([]string, len(refs))
	for i, rf := range refs {
		ids[i] = rf.ID
	}
	sum := sha256.Sum256([]byte(strings.Join(ids, "\n")))
	return hex.EncodeToString(sum[:])
}

// importKind says where a skill comes from, as this server will store it.
func importKind(r ref.Ref) string {
	switch {
	case r.SourceType == "github":
		return "GitHub"
	case r.SourceType == "hosted":
		return "this reet"
	case r.SourceType == "well-known" && strings.Contains(r.Source, "/"):
		return "another reet"
	}
	return "web index"
}

// importSource is where a skill lives: the repository, the web site, or the reet and the person on it.
func importSource(r ref.Ref) string {
	if i := strings.LastIndex(r.Source, "/"); importKind(r) == "another reet" && i >= 0 {
		return r.Source[:i] // host/person/skill
	}
	return r.Source
}

type importSkill struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	OnShelf bool   `json:"onShelf"`
}

type importPreview struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Origin      string        `json:"origin"`
	Skills      []importSkill `json:"skills"`
	Rejected    []string      `json:"rejected"`
	NewCount    int           `json:"newCount"`
	Hash        string        `json:"hash"`
}

// previewListImport shows what adding the list at an address would add, and a hash of it.
func (s *server) previewListImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Address string `json:"address"`
	}
	if !decodeStrictJSON(w, r, listImportBodyLimit, &in, "Invalid or oversized request.") {
		return
	}
	l, err := s.readImportList(r, in.Address)
	if err != nil {
		importFault(w, err)
		return
	}
	ids := make([]string, len(l.Skills))
	for i, rf := range l.Skills {
		ids[i] = rf.ID
	}
	have, err := s.st.ShelfHas(s.uid(r), ids)
	if err != nil {
		writeFault(w, "could not read your library", err)
		return
	}
	out := importPreview{Name: l.Name, Description: l.Description, Origin: l.Origin, Skills: make([]importSkill, len(l.Skills)),
		Rejected: append([]string{}, l.Rejected...), Hash: listImportHash(l.Skills)}
	for i, rf := range l.Skills {
		out.Skills[i] = importSkill{Name: rf.Slug, Kind: importKind(rf), Source: importSource(rf), OnShelf: have[rf.ID]}
		if !have[rf.ID] {
			out.NewCount++
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// importList adds the list at an address, if it is still what the person reviewed.
func (s *server) importList(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Address string `json:"address"`
		Status  string `json:"status"`
		Hash    string `json:"hash"`
	}
	if !decodeStrictJSON(w, r, listImportBodyLimit, &in, "Invalid or oversized request.") {
		return
	}
	// As Add all asks: the status the new skills start as, Active unless the person chose Archived.
	if in.Status == "" {
		in.Status = store.SkillActive
	}
	if in.Status != store.SkillActive && in.Status != store.SkillArchived {
		writeErr(w, http.StatusBadRequest, "status must be active or archived")
		return
	}
	l, err := s.readImportList(r, in.Address)
	if err != nil {
		importFault(w, err)
		return
	}
	if listImportHash(l.Skills) != in.Hash {
		writeErr(w, http.StatusConflict, sentenceListChanged)
		return
	}
	added, skipped, err := s.st.AddRefsToShelf(s.uid(r), l.Skills, in.Status)
	if err != nil {
		writeFault(w, "could not add that list", err)
		return
	}
	s.kickSkillCopies(s.uid(r))
	s.eventRequest(r, "list-import", "", map[string]any{"list": l.Name, "origin": l.Origin, "count": added, "skipped": skipped, "status": in.Status})
	writeJSON(w, http.StatusOK, map[string]int{"added": added, "skipped": skipped})
}
