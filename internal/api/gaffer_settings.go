package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
)

// WithGafferProviders reuses the controller's stable instance key. It does
// not configure a provider or make a network request.
func WithGafferProviders(sealer *sealed.Sealer) Option {
	return func(s *server) { s.gafferSealer = sealer }
}

func (s *server) registerGafferRoutes(mux *http.ServeMux) {
	access := func(h http.HandlerFunc) http.HandlerFunc {
		return s.featureAccess(accessWords{
			accounts: "Gaffer provider settings need a browser account.", signedOut: "Sign in to configure Gaffer.", readOnly: "This account is read-only, so it cannot configure or test Gaffer providers.",
		}, h)
	}
	mux.HandleFunc("GET /api/v2/gaffer/providers", access(s.gafferList))
	mux.HandleFunc("POST /api/v2/gaffer/providers", access(s.gafferSave))
	mux.HandleFunc("PUT /api/v2/gaffer/providers/{id}", access(s.gafferSave))
	mux.HandleFunc("POST /api/v2/gaffer/providers/models", access(s.gafferModels))
	mux.HandleFunc("POST /api/v2/gaffer/providers/{id}/test", access(s.gafferAction))
	mux.HandleFunc("POST /api/v2/gaffer/providers/{id}/plan", access(s.gafferPlan))
	mux.HandleFunc("GET /api/v2/gaffer/providers/{id}/plan/{job}", access(s.gafferPlanResult))
	mux.HandleFunc("DELETE /api/v2/gaffer/providers/{id}/plan/{job}", access(s.gafferPlanStop))
	mux.HandleFunc("POST /api/v2/gaffer/providers/{id}/default", access(s.gafferAction))
	mux.HandleFunc("POST /api/v2/gaffer/providers/{id}/enabled", access(s.gafferAction))
	mux.HandleFunc("DELETE /api/v2/gaffer/providers/{id}", access(s.gafferAction))
	// The crew: which agent, model and effort does a light, a standard and a heavy stage.
	mux.HandleFunc("GET /api/v2/gaffer/crew", access(s.gafferCrewGet))
	mux.HandleFunc("PUT /api/v2/gaffer/crew", access(s.gafferCrewPut))
}

func (s *server) gafferCrewGet(w http.ResponseWriter, r *http.Request) {
	crew, err := s.gafferProviders.Crew(s.uid(r))
	if err != nil {
		gafferError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"crew": crew, "saved": crew.Saved(), "tiers": gaffer.StageTiers, "defaults": gafferTierDefaults(), "balance": gafferBalanceBounds})
}

// gafferBalanceBounds is what a person may choose for when a backup takes
// over, and what applies until they do.
var gafferBalanceBounds = map[string]int{"default": gaffer.DefaultBalanceBelow, "min": gaffer.MinBalanceBelow, "max": gaffer.MaxBalanceBelow}

// gafferTierDefaults is the tier each stage kind has until someone says otherwise.
func gafferTierDefaults() map[string]string {
	out := map[string]string{}
	for _, kind := range gaffer.StageKinds {
		out[kind] = gaffer.DefaultStageTier(kind)
	}
	return out
}

func (s *server) gafferCrewPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Light    store.GafferCrewTier `json:"light"`
		Standard store.GafferCrewTier `json:"standard"`
		Heavy    store.GafferCrewTier `json:"heavy"`
		// BalanceBelow is when a tier's backup takes over; absent keeps reet's default.
		BalanceBelow int `json:"balanceBelow"`
		// GafferDecides is where the outcome dialog starts for who decides.
		GafferDecides bool `json:"gafferDecides"`
		// VerifySkills are what a verify stage runs with when nothing more specific chose.
		VerifySkills []string `json:"verifySkills"`
		// AcceptDeliveriesMyself stops Gaffer accepting a delivery for the person.
		AcceptDeliveriesMyself bool `json:"acceptDeliveriesMyself"`
		// PipelinesAtOnce is how many pipelines may work at once on a machine, 0
		// for no limit. Absent keeps the saved one: a browser on an older page
		// must not lift it.
		PipelinesAtOnce *int `json:"pipelinesAtOnce"`
	}
	if !decodeStrictJSON(w, r, 8<<10, &in, "That crew is invalid.") {
		return
	}
	saved, err := s.st.GafferCrewFor(s.uid(r))
	if err != nil {
		gafferError(w, err)
		return
	}
	if in.PipelinesAtOnce == nil {
		in.PipelinesAtOnce = &saved.PipelinesAtOnce
	}
	// Only a skill new to the crew is checked: one it already holds that has
	// since gone does not stop its other settings being saved.
	if gaffer.SkillsShapeOK(in.VerifySkills) {
		load := s.templateSkills(s.uid(r))
		for _, id := range in.VerifySkills {
			id = strings.TrimSpace(id)
			if slices.Contains(saved.VerifySkills, id) {
				continue
			}
			if _, err := load(id); err != nil {
				gafferError(w, &gaffer.Invalid{Field: "crew", Message: "A verify skill cannot be used: " + err.Error()})
				return
			}
		}
	}
	crew, err := s.gafferProviders.SaveCrew(s.uid(r), store.GafferCrew{Light: in.Light, Standard: in.Standard, Heavy: in.Heavy, BalanceBelow: in.BalanceBelow, GafferDecides: in.GafferDecides, VerifySkills: in.VerifySkills, AcceptDeliveriesMyself: in.AcceptDeliveriesMyself, PipelinesAtOnce: *in.PipelinesAtOnce})
	if err != nil {
		gafferError(w, err)
		return
	}
	s.eventRequest(r, "gaffer-crew-changed", "", map[string]any{"light": in.Light.Tool, "standard": in.Standard.Tool, "heavy": in.Heavy.Tool})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"crew": crew, "saved": true, "tiers": gaffer.StageTiers, "defaults": gafferTierDefaults(), "balance": gafferBalanceBounds})
}

func (s *server) gafferPrincipal(r *http.Request) gaffer.Principal {
	role := s.role(r)
	return gaffer.Principal{UserID: s.uid(r), CanUseLocal: role == "owner" || role == "admin"}
}

func (s *server) gafferList(w http.ResponseWriter, r *http.Request) {
	rows, err := s.gafferProviders.List(s.gafferPrincipal(r))
	if err != nil {
		gafferError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"providers": rows, "presets": gaffer.Presets(), "available": s.gafferProviders.Available(), "canUseLocal": s.gafferPrincipal(r).CanUseLocal, "maxProviders": store.MaxGafferProviders})
}

func (s *server) gafferSave(w http.ResponseWriter, r *http.Request) {
	var in gaffer.Input
	if !decodeStrictJSON(w, r, 24<<10, &in, "That Gaffer provider request is invalid or too large.") {
		return
	}
	if r.Method == http.MethodPost && (in.ID != "" || in.Revision != 0) {
		writeErr(w, 400, "A new provider must not have an existing ID or revision.")
		return
	}
	if r.Method == http.MethodPut {
		if in.ID != "" && in.ID != r.PathValue("id") {
			writeErr(w, 400, "The provider IDs do not match.")
			return
		}
		in.ID = r.PathValue("id")
		if in.Revision < 1 {
			writeErr(w, 400, "Reload this provider before saving it.")
			return
		}
	}
	p, err := s.gafferProviders.Save(s.gafferPrincipal(r), in)
	if err != nil {
		gafferError(w, err)
		return
	}
	action := "gaffer-provider-updated"
	if r.Method == http.MethodPost {
		action = "gaffer-provider-added"
	}
	// Never audit the input: it may contain a new key or a private address.
	s.eventRequest(r, action, "", map[string]any{"provider": p.ID, "kind": p.Kind, "enabled": p.Enabled})
	s.gafferList(w, r)
}

func (s *server) gafferModels(w http.ResponseWriter, r *http.Request) {
	var in gaffer.Input
	if !decodeStrictJSON(w, r, 24<<10, &in, "That Gaffer model-list request is invalid or too large.") {
		return
	}
	models, err := s.gafferProviders.Models(r.Context(), s.gafferPrincipal(r), in)
	if err != nil {
		gafferError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"models": models})
}

func (s *server) gafferAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision int64 `json:"revision"`
		Enabled  *bool `json:"enabled"`
	}
	if !decodeStrictJSON(w, r, 1024, &in, "That Gaffer provider action is invalid.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this provider before changing it.")
		return
	}
	p, id := s.gafferPrincipal(r), r.PathValue("id")
	var err error
	action := "gaffer-provider-tested"
	switch {
	case r.Method == http.MethodDelete:
		action = "gaffer-provider-removed"
		err = s.gafferProviders.Delete(p, id, in.Revision)
	case r.URL.Path == "/api/v2/gaffer/providers/"+id+"/default":
		action = "gaffer-provider-default-set"
		err = s.gafferProviders.SetDefault(p, id, in.Revision)
	case r.URL.Path == "/api/v2/gaffer/providers/"+id+"/enabled":
		if in.Enabled == nil {
			writeErr(w, 400, "Choose whether this provider is enabled.")
			return
		}
		action = "gaffer-provider-paused"
		if *in.Enabled {
			action = "gaffer-provider-enabled"
		}
		err = s.gafferProviders.SetEnabled(p, id, in.Revision, *in.Enabled)
	default:
		_, err = s.gafferProviders.Test(r.Context(), p, id, in.Revision)
	}
	if err != nil {
		gafferError(w, err)
		return
	}
	s.eventRequest(r, action, "", map[string]any{"provider": id})
	s.gafferList(w, r)
}

// gafferPlan asks the person's provider to propose the sessions for an
// objective. It reads no reet data and starts nothing: the browser shows the
// plan for review and starts approved sessions through the launch routes.
//
// Planning can take longer than a proxy in front of reet will hold a request
// open, so the provider call runs in the background and this answers 202 with
// a job ID. The browser polls gafferPlanResult, which is always short.
func (s *server) gafferPlan(w http.ResponseWriter, r *http.Request) {
	var in gaffer.OutcomePlanInput
	if !decodeStrictJSON(w, r, 16<<10, &in, "That outcome request is invalid or too large.") {
		return
	}
	if in.Revision < 1 {
		writeErr(w, 400, "Reload this provider before asking for a plan.")
		return
	}
	id := r.PathValue("id")
	job, err := s.gafferProviders.StartPlan(s.gafferPrincipal(r), id, in)
	if err != nil {
		gafferError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, map[string]string{"id": job, "state": "running"})
}

func (s *server) gafferPlanResult(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	phase := s.gafferProviders.PlanPhase(s.gafferPrincipal(r), id, r.PathValue("job"))
	plan, ready, err := s.gafferProviders.PlanResult(s.gafferPrincipal(r), id, r.PathValue("job"))
	if err != nil {
		gafferError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !ready {
		writeJSON(w, http.StatusOK, map[string]string{"state": "running", "phase": phase})
		return
	}
	s.eventRequest(r, "gaffer-outcome-planned", "", map[string]any{"provider": id, "sessions": len(plan.Sessions)})
	writeJSON(w, http.StatusOK, plan)
}

// gafferPlanStop cancels a plan the person stopped waiting for, so the provider request ends and its place is free.
func (s *server) gafferPlanStop(w http.ResponseWriter, r *http.Request) {
	if err := s.gafferProviders.StopPlan(s.gafferPrincipal(r), r.PathValue("id"), r.PathValue("job")); err != nil {
		gafferError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func gafferError(w http.ResponseWriter, err error) {
	var invalid *gaffer.Invalid
	var probe *gaffer.ProbeError
	switch {
	case errors.Is(err, gaffer.ErrTerminalPermissionChanged):
		writeErrCode(w, 409, "permission_changed", "revision", err.Error(), "")
	case errors.Is(err, gaffer.ErrToolClosed):
		writeErr(w, 409, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "That Gaffer provider is not available.")
	case errors.Is(err, store.ErrGafferConflict), errors.Is(err, store.ErrGafferLimit), errors.Is(err, store.ErrGafferChatBusy), errors.Is(err, store.ErrGafferGoalLimit), errors.Is(err, store.ErrGafferChatFull), errors.Is(err, store.ErrWorkerGrantFull), errors.Is(err, store.ErrWorkerMessageFull), errors.Is(err, store.ErrChatQueueConflict), errors.Is(err, store.ErrChatQueueFull):
		writeErr(w, 409, err.Error())
	case errors.Is(err, store.ErrGafferName):
		writeErrCode(w, 422, "invalid_provider", "name", err.Error(), "")
	case errors.As(err, &invalid) && (invalid.Field == "sessionId" || invalid.Field == "mode" || invalid.Field == "revision" || invalid.Field == "forSession" || invalid.Field == "index"):
		writeErrCode(w, 400, "invalid_permission", invalid.Field, invalid.Message, "")
	case errors.As(err, &invalid):
		code := "invalid_provider"
		if invalid.Field == "worker" {
			code = "invalid_worker"
		}
		if invalid.Field == "context" {
			code = "invalid_context"
		}
		if invalid.Field == "agent" {
			code = "agent_unavailable"
		}
		writeErrCode(w, 422, code, invalid.Field, invalid.Message, "")
	case errors.As(err, &probe):
		// Not 502: a proxy in front of reet replaces a 502's body with its own page, and the sentence is lost.
		writeErr(w, 500, probe.Message)
	case errors.Is(err, gaffer.ErrForbidden), errors.Is(err, gaffer.ErrContextForbidden):
		writeErr(w, 403, err.Error())
	case errors.Is(err, gaffer.ErrBusy), errors.Is(err, gaffer.ErrContextBusy):
		w.Header().Set("Retry-After", "30")
		writeErr(w, 429, err.Error())
	case errors.Is(err, gaffer.ErrUnavailable):
		writeErr(w, 503, err.Error())
	default:
		writeErr(w, 500, "Gaffer could not read or save these settings just now. Try again.")
	}
}
