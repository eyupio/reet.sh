package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
)

// maxSkillPreferencesBodyBytes leaves room for 100 pins with every selector
// and a 300-byte skill ID.
const maxSkillPreferencesBodyBytes = 96 << 10

func (s *server) registerSkillPreferences(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/profile/skill-preferences", s.skillPreferencesGet)
	mux.HandleFunc("PUT /api/v2/profile/skill-preferences", s.requireWriter(s.skillPreferencesPut))
}

func (s *server) skillPreferencesGet(w http.ResponseWriter, r *http.Request) {
	out, err := s.st.SkillPreferencesFor(s.uid(r))
	if err != nil {
		writeErr(w, 500, "Your skill preferences could not be read.")
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) skillPreferencesPut(w http.ResponseWriter, r *http.Request) {
	var in skillbuddy.SkillPreferences
	if !decodeStrictJSON(w, r, maxSkillPreferencesBodyBytes, &in, "That skill preference form could not be read.") {
		return
	}
	if in.Version < 0 || len(in.Pins) > store.MaxSkillPins {
		writeErr(w, 400, "Reload your skill preferences and try again.")
		return
	}
	if err := store.ValidateSkillPreferences(in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	stored, err := s.st.SkillPreferencesFor(s.uid(r))
	if err != nil {
		writeErr(w, 500, "Your skill preferences could not be read.")
		return
	}
	pinned := make(map[string]bool, len(stored.Pins))
	for _, pin := range stored.Pins {
		pinned[pin.SkillID] = true
	}
	// A pin already saved stays while its skill is an Active library skill (a
	// skill that has since grown stays pinned) and is left out once the skill
	// was archived or deleted. A new pin must pass the load check.
	kept := make([]skillbuddy.SkillPin, 0, len(in.Pins))
	for _, pin := range in.Pins {
		if pinned[pin.SkillID] {
			if it, err := s.st.LibraryItemFor(s.uid(r), strings.TrimPrefix(pin.SkillID, "library:")); strings.HasPrefix(pin.SkillID, "library:") && err == nil && it.Status == store.SkillActive && it.ItemType == store.LibrarySkill {
				kept = append(kept, pin)
			}
			continue
		}
		// A pin reaches a Factory stage, which holds a large skill by reference.
		sk, err := s.stageSkill(s.uid(r), pin.SkillID)
		var refused skillCannotLoad
		if errors.As(err, &refused) && strings.HasPrefix(pin.SkillID, "library:") {
			writeErr(w, 422, refused.Error())
			return
		}
		if err != nil || sk.Source != "personal" {
			writeErr(w, 422, "A pinned skill must be an Active skill in your library.")
			return
		}
		kept = append(kept, pin)
	}
	in.Pins = kept
	out, err := s.st.SaveSkillPreferencesFor(s.uid(r), in)
	switch {
	case errors.Is(err, store.ErrSkillPreferencesStale):
		writeErr(w, 409, "Your skill preferences changed since this form was opened. Reload and try again.")
	case err != nil:
		writeErr(w, 400, err.Error())
	default:
		writeJSON(w, 200, out)
	}
}
