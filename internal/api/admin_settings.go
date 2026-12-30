package api

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
)

func settingEnabled(st *store.Store, key string) bool {
	v, _ := st.GetSetting(key)
	return v != "0"
}

func (s *server) probeSkillsSh(ctx context.Context) bool {
	if s.f.PageBase == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.f.PageBase, "/")+"/", nil)
	if err != nil {
		return false
	}
	client := s.f.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == http.StatusOK
}

func (s *server) adminStatus(w http.ResponseWriter, r *http.Request) {
	_, counts, err := s.st.ListFor(s.uid(r), store.Filter{})
	if err != nil {
		writeFault(w, "could not read your library", err)
		return
	}
	envs, err := s.st.ListEnvironmentsFor(s.uid(r))
	if err != nil {
		writeFault(w, "could not read the machine reports", err)
		return
	}
	events, err := s.st.ListAllEvents(100, "")
	if err != nil {
		writeFault(w, "could not read the activity", err)
		return
	}
	size, _ := s.st.Size()
	topicsSynced, _ := s.st.GetSetting("topics_last_synced")
	topicsError, _ := s.st.GetSetting("topics_last_error")
	metaOK, _ := s.st.GetSetting("meta_last_ok_at")
	metaError, _ := s.st.GetSetting("meta_last_error")
	instanceName, _ := s.st.GetSetting("instance_name")
	pruneDays := s.st.ServerPruneDays()
	writeJSON(w, 200, map[string]any{
		"version": s.version,
		"commit":  s.commit,
		"db": map[string]any{
			"path": filepath.Join(s.st.Path(), "reet.db"),
			"size": size,
		},
		"counts":        counts,
		"environments":  envs,
		"events":        events,
		"skillsSh":      s.probeSkillsSh(r.Context()),
		"metaLastOK":    metaOK,
		"metaLastError": metaError,
		"topics": map[string]any{
			"lastSynced": topicsSynced,
			"lastError":  topicsError,
		},
		"settings": map[string]any{
			"refreshEnabled":              settingEnabled(s.st, "refresh_enabled"),
			"topicsEnabled":               settingEnabled(s.st, "topics_enabled"),
			"linkListsEnabled":            s.linkListsEnabled(),
			"rollupIndividual":            s.rollupIndividual(),
			"pruneServerEnvironmentsDays": pruneDays,
			"instanceName":                instanceName,
		},
	})
}

func (s *server) adminSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshEnabled   *bool   `json:"refreshEnabled"`
		TopicsEnabled    *bool   `json:"topicsEnabled"`
		LinkListsEnabled *bool   `json:"linkListsEnabled"`
		RollupIndividual *bool   `json:"rollupIndividual"`
		PruneDays        *int    `json:"pruneServerEnvironmentsDays"`
		InstanceName     *string `json:"instanceName"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	// Checked before anything is saved: a refused save changes nothing.
	if in.PruneDays != nil && (*in.PruneDays < 0 || *in.PruneDays > 3650) {
		writeErrCode(w, 400, errInvalidArgument, "pruneServerEnvironmentsDays", "choose 0 to 3650 days", "0 turns automatic pruning off.")
		return
	}
	detail, values := map[string]any{}, map[string]string{}
	for _, flag := range []struct {
		on        *bool
		name, key string
	}{
		{in.RefreshEnabled, "refreshEnabled", "refresh_enabled"},
		{in.TopicsEnabled, "topicsEnabled", "topics_enabled"},
		{in.LinkListsEnabled, "linkListsEnabled", "link_lists_enabled"},
		{in.RollupIndividual, "rollupIndividual", "rollup_individual"},
	} {
		if flag.on != nil {
			detail[flag.name], values[flag.key] = *flag.on, settingFlag(*flag.on)
		}
	}
	if in.PruneDays != nil {
		detail["pruneServerEnvironmentsDays"], values["prune_server_environments_days"] = *in.PruneDays, strconv.Itoa(*in.PruneDays)
	}
	if in.InstanceName != nil {
		name := strings.TrimSpace(*in.InstanceName)
		detail["instanceName"], values["instance_name"] = name, name
	}
	if err := s.st.SetSettings(values); err != nil {
		writeFault(w, "could not change the instance settings", err)
		return
	}
	s.eventRequest(r, "settings", "", detail)
	writeJSON(w, 200, map[string]any{"ok": true})
}
