package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
)

// Private Factory pathways: the signed-in browser account's saved, ordered
// stages. Another account's pathway is not found, as with templates.
func (s *server) registerGafferPathwayRoutes(mux *http.ServeMux) {
	access := func(h http.HandlerFunc) http.HandlerFunc {
		return s.featureAccess(accessWords{
			accounts: "Factory pathways need a browser account.", signedOut: "Sign in to use Factory pathways.", readOnly: "This account is read-only, so it cannot use Factory pathways.",
		}, h)
	}
	mux.HandleFunc("GET /api/v2/gaffer/pathways", access(s.gafferPathways))
	mux.HandleFunc("POST /api/v2/gaffer/pathways", access(s.gafferPathwayCreate))
	mux.HandleFunc("GET /api/v2/gaffer/pathways/skills", access(s.gafferPathwaySkills))
	mux.HandleFunc("GET /api/v2/gaffer/pathways/{id}", access(s.gafferPathway))
	mux.HandleFunc("PUT /api/v2/gaffer/pathways/{id}", access(s.gafferPathwayEdit))
	mux.HandleFunc("DELETE /api/v2/gaffer/pathways/{id}", access(s.gafferPathwayDelete))
}

func gafferPathwayError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrGafferPathwayChanged):
		writeErrCode(w, http.StatusConflict, "pathway_changed", "", err.Error(), "")
	case errors.Is(err, store.ErrGafferPathwayLimit):
		writeErrCode(w, http.StatusConflict, "pathway_limit", "", err.Error(), "")
	case errors.Is(err, store.ErrGafferPathwayName):
		writeErrCode(w, http.StatusConflict, "pathway_name", "", err.Error(), "")
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "That pathway is not available.")
	default:
		gafferDeliveryError(w, err)
	}
}

// pathwayView is a pathway with what would refuse a start on it now.
type pathwayView struct {
	store.GafferPathway
	Problems []string `json:"problems"`
}

func (s *server) pathwayView(uid int64, p store.GafferPathway) pathwayView {
	v := pathwayView{p, s.gafferProviders.PathwayProblems(p, s.templateSkills(uid))}
	if v.Problems == nil {
		v.Problems = []string{}
	}
	return v
}

func (s *server) gafferPathways(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	rows, err := s.gafferProviders.Pathways(uid)
	if err != nil {
		gafferPathwayError(w, err)
		return
	}
	out := make([]pathwayView, len(rows))
	for i, p := range rows {
		out[i] = s.pathwayView(uid, p)
	}
	writeJSON(w, 200, map[string]any{"pathways": out})
}

func (s *server) gafferPathway(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	p, err := s.gafferProviders.Pathway(uid, r.PathValue("id"))
	if err != nil {
		gafferPathwayError(w, err)
		return
	}
	writeJSON(w, 200, s.pathwayView(uid, p))
}

// checkPathwaySkills loads the skills a pathway's stages name the way a start
// would, so a skill that cannot be used is refused when the pathway is saved,
// and sets each stage's skillNames from what loaded. The names the client sent
// are replaced.
//
// stored is the pathway as it is saved now, when this is an edit: a skill it
// already holds (on any stage) is not refused, so a pathway whose skill has
// since gone can still be switched off or changed in other ways, and it keeps
// the name it was saved under. Only a skill new to the pathway is checked. A
// create passes nil and every skill is checked. A stage whose skills are
// blank, repeated or more than a stage can use is left for the save to refuse
// in its own words; nothing is loaded for it.
func (s *server) checkPathwaySkills(uid int64, p *store.GafferPathway, stored *store.GafferPathway) error {
	load := s.templateSkills(uid)
	held := map[string]string{} // id -> the name it was saved under
	if stored != nil {
		for _, st := range stored.Stages {
			for _, id := range st.Skills {
				if _, ok := held[id]; !ok || held[id] == "" {
					held[id] = st.SkillNames[id]
				}
			}
		}
	}
	for i := range p.Stages {
		st := &p.Stages[i]
		st.SkillNames = nil
		if !gaffer.SkillsShapeOK(st.Skills) {
			continue
		}
		for _, id := range st.Skills {
			id = strings.TrimSpace(id)
			sk, err := load(id)
			name := sk.Name
			if err != nil {
				storedName, wasHeld := held[id]
				if !wasHeld {
					label := st.Name
					if label == "" {
						label = st.Kind
					}
					if label == "" {
						label = "unnamed"
					}
					return &gaffer.Invalid{Field: "stages", Message: "The " + label + " stage's skill cannot be used: " + err.Error() + " Remove it from the stage."}
				}
				name = storedName
			}
			if name == "" {
				continue
			}
			if st.SkillNames == nil {
				st.SkillNames = map[string]string{}
			}
			st.SkillNames[id] = name
		}
	}
	return nil
}

func (s *server) gafferPathwayCreate(w http.ResponseWriter, r *http.Request) {
	var in store.GafferPathway
	if !decodeStrictJSON(w, r, 128<<10, &in, "That pathway is invalid or too large.") {
		return
	}
	uid := s.uid(r)
	in.ID, in.CreatedAt, in.UpdatedAt = "", 0, 0
	if err := s.checkPathwaySkills(uid, &in, nil); err != nil {
		gafferPathwayError(w, err)
		return
	}
	saved, err := s.gafferProviders.SavePathway(uid, in, 0)
	if err != nil {
		gafferPathwayError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pathway-saved", "", map[string]any{"pathway": saved.ID})
	writeJSON(w, 201, s.pathwayView(uid, saved))
}

func (s *server) gafferPathwayEdit(w http.ResponseWriter, r *http.Request) {
	var in store.GafferPathway
	if !decodeStrictJSON(w, r, 128<<10, &in, "That pathway is invalid or too large.") {
		return
	}
	uid := s.uid(r)
	readAt := in.UpdatedAt
	if readAt < 1 { // a save with no read time would make a pathway under the client's id
		gafferPathwayError(w, store.ErrGafferPathwayChanged)
		return
	}
	in.ID = r.PathValue("id")
	var stored *store.GafferPathway
	switch was, err := s.gafferProviders.Pathway(uid, in.ID); {
	case err == nil:
		stored = &was
	case !errors.Is(err, store.ErrNotFound): // a missing pathway is the save's to refuse
		gafferPathwayError(w, err)
		return
	}
	if err := s.checkPathwaySkills(uid, &in, stored); err != nil {
		gafferPathwayError(w, err)
		return
	}
	saved, err := s.gafferProviders.SavePathway(uid, in, readAt)
	if err != nil {
		gafferPathwayError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pathway-edited", "", map[string]any{"pathway": saved.ID})
	writeJSON(w, 200, s.pathwayView(uid, saved))
}

func (s *server) gafferPathwayDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.gafferProviders.DeletePathway(s.uid(r), id); err != nil {
		gafferPathwayError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-pathway-deleted", "", map[string]any{"pathway": id})
	w.WriteHeader(http.StatusNoContent)
}

// gafferPathwaySkills lists what a pathway stage can load for the account: the
// built-ins that are on and its Active library skills, each with the bytes it
// adds to a stage's guidance. A skill too large to paste, or with files beside
// its SKILL.md, is listed as a stage holds it: by reference, at the size of the
// sentence that points the agent at its installed copy. A skill that cannot be
// loaded is left out; a failed read is a 500, so no skill is called gone that
// is not.
func (s *server) gafferPathwaySkills(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	catalogue, err := s.buddyCatalogue(uid)
	if err != nil {
		writeErr(w, 500, "Skills could not be read.")
		return
	}
	type row struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Bytes       int    `json:"bytes"`
	}
	out := []row{}
	for _, c := range catalogue {
		if c.Source == "community" {
			continue
		}
		sk, err := pathwaySkillLoad(s, uid, c.ID)
		var refused skillCannotLoad
		if errors.As(err, &refused) || errors.Is(err, store.ErrPrivateSkillMissing) {
			continue
		}
		if err != nil {
			writeErr(w, 500, "Skills could not be read.")
			return
		}
		out = append(out, row{c.ID, c.Name, c.Description, len(skillbuddy.Prompt(sk))})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	writeJSON(w, 200, map[string]any{"skills": out})
}

// pathwaySkillLoad loads a skill for the shelf as a stage holds it; a test
// stands in a failing read.
var pathwaySkillLoad = func(s *server, uid int64, id string) (skillbuddy.Skill, error) { return s.stageSkill(uid, id) }
