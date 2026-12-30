package terminalproto

import (
	"encoding/json"
	"slices"
	"strings"
)

// ModelsFeature lets a connector list the models its agent reports, without a
// controller-supplied argument or a launch.
const ModelsFeature = "models-v1"

// ModelsRefreshFeature lets a person-pressed refresh ask the connector to run
// a fresh listing instead of answering its short cache. The field is sent only
// to a connector that negotiated it: an older connector's strict decoder would
// refuse the request.
const ModelsRefreshFeature = "models-refresh-v1"

// ModelsDetailFeature marks a connector that can list the models of every
// launchable agent, and lets each entry carry a name, its effort levels and its
// billing sources in a reply of up to MaxModelsReplyBytes. A peer without it
// strictly refuses those fields, a larger reply and the signed_out reason, so
// the connector sends it StripModelsDetail's answer instead.
const ModelsDetailFeature = "models-detail-v1"

const (
	// MaxModels bounds one machine's listed models.
	MaxModels = 500
	// MaxModelsReplyBytes keeps a list inside the 64 KiB control frame with its
	// envelope; a longer list is trimmed and More is set.
	MaxModelsReplyBytes = 48 << 10
	// legacyModelsReplyBytes is the limit a peer without models-detail-v1 enforces.
	legacyModelsReplyBytes = 12 << 10
	maxModelName           = 128
	maxModelEfforts        = 8
	maxModelSources        = 8
)

// SupportsModels reports whether the peer advertised models-v1.
func SupportsModels(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == ModelsFeature {
			return true
		}
	}
	return false
}

// SupportsModelsRefresh reports whether the peer advertised models-refresh-v1.
func SupportsModelsRefresh(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == ModelsRefreshFeature {
			return true
		}
	}
	return false
}

// SupportsModelsDetail reports whether the peer advertised models-detail-v1.
func SupportsModelsDetail(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == ModelsDetailFeature {
			return true
		}
	}
	return false
}

// ListsModels reports whether the machine can be asked for this agent's models.
// A connector without models-detail-v1 lists only OpenCode's, and its strict
// decoder ends the connection over an agent id it does not know.
func (c Capabilities) ListsModels(tool string) bool {
	return c.Models && ToolListsModels(tool) && (tool == "opencode" || c.ModelsDetail)
}

// Models asks the connector to run its own listing for one tool. Refresh asks
// for a fresh listing even when the connector's short cache would answer the
// last result; it is sent only to a connector that negotiated
// models-refresh-v1, because an older connector's strict decoder would refuse
// the field.
type Models struct {
	Tool    string `json:"tool"`
	Refresh bool   `json:"refresh,omitempty"`
}

func (Models) kind() string { return "models" }
func (m Models) valid() bool {
	return ValidToolV2(m.Tool)
}

// ModelEntry is one model the agent listed. Provider is the text before the
// first slash in ID, or empty when the id has no provider prefix.
//
// The rest is sent only under models-detail-v1. Efforts are the levels this
// model takes, lightest first: nil when the agent does not say, and empty but
// not nil when it says the model takes none. Sources are the billing sources
// (Cline) that offer the model; empty when the agent has none.
type ModelEntry struct {
	ID       string   `json:"id"`
	Provider string   `json:"provider"`
	Name     string   `json:"name,omitempty"`
	Efforts  []string `json:"efforts,omitzero"`
	Sources  []string `json:"sources,omitempty"`
}

func (e ModelEntry) validDetail() bool {
	if !plainText(e.Name, maxModelName) || len(e.Efforts) > maxModelEfforts || len(e.Sources) > maxModelSources {
		return false
	}
	for _, words := range [][]string{e.Efforts, e.Sources} {
		for i, word := range words {
			if !ValidModel(word) || slices.Contains(words[:i], word) {
				return false
			}
		}
	}
	return true
}

// ModelsReason is a closed refusal or failure reason. A result with a reason
// carries no models, version or More flag.
type ModelsReason string

const (
	ModelsNotInstalled ModelsReason = "not_installed"
	ModelsUnsupported  ModelsReason = "unsupported"
	ModelsTimedOut     ModelsReason = "timed_out"
	ModelsTooLarge     ModelsReason = "too_large"
	ModelsExited       ModelsReason = "exited"
	ModelsUnreadable   ModelsReason = "unreadable"
	ModelsDenied       ModelsReason = "denied"
	ModelsConflict     ModelsReason = "conflict"
	ModelsOff          ModelsReason = "off"
	// ModelsSignedOut is that the agent lists models only once signed in. Sent
	// only under models-detail-v1.
	ModelsSignedOut ModelsReason = "signed_out"
)

func (r ModelsReason) Valid() bool {
	switch r {
	case ModelsNotInstalled, ModelsUnsupported, ModelsTimedOut, ModelsTooLarge, ModelsExited, ModelsUnreadable, ModelsDenied, ModelsConflict, ModelsOff, ModelsSignedOut:
		return true
	}
	return false
}

// ModelsResult is one connector listing, or the reason it could not list.
type ModelsResult struct {
	Tool    string       `json:"tool"`
	Models  []ModelEntry `json:"models,omitempty"`
	More    bool         `json:"more,omitempty"`
	Version string       `json:"version,omitempty"`
	Reason  ModelsReason `json:"reason,omitempty"`
}

func (ModelsResult) kind() string { return "models_result" }

func (r ModelsResult) valid() bool {
	invalidReason := r.Reason != "" && !r.Reason.Valid()
	if !ValidToolV2(r.Tool) || invalidReason {
		return false
	}
	if r.Reason != "" {
		return len(r.Models) == 0 && !r.More && r.Version == ""
	}
	validCount := len(r.Models) <= MaxModels
	validMore := !r.More || len(r.Models) > 0
	validVersion := r.Version == "" || plainText(r.Version, 64)
	valid := validCount && validMore && validVersion
	if !valid {
		return false
	}
	seen := make(map[string]bool, len(r.Models))
	for _, entry := range r.Models {
		validID := ValidModel(entry.ID) && !seen[entry.ID]
		if !validID || !plainText(entry.Provider, 64) || !entry.validDetail() {
			return false
		}
		provider := entry.ID
		if index := strings.IndexByte(provider, '/'); index >= 0 {
			provider = provider[:index]
		} else {
			provider = ""
		}
		if entry.Provider != provider {
			return false
		}
		seen[entry.ID] = true
	}
	return r.fits(MaxModelsReplyBytes)
}

func (r ModelsResult) fits(limit int) bool {
	data, err := json.Marshal(r)
	return err == nil && len(data) <= limit
}

// Trim makes a long answer fit the reply limit: the names go first, then the
// efforts, and only then the tail of the list, which sets More.
func (r ModelsResult) Trim() ModelsResult { return r.trim(MaxModelsReplyBytes) }

func (r ModelsResult) trim(limit int) ModelsResult {
	if r.fits(limit) {
		return r
	}
	r.Models = slices.Clone(r.Models)
	for i := range r.Models {
		r.Models[i].Name = ""
	}
	if !r.fits(limit) {
		for i := range r.Models {
			r.Models[i].Efforts = nil
		}
	}
	for !r.fits(limit) && len(r.Models) > 0 {
		r.Models = r.Models[:len(r.Models)-1]
		r.More = true
	}
	return r
}

// StripModelsDetail is the answer for a peer without models-detail-v1. The
// given result is not changed.
func StripModelsDetail(r ModelsResult) ModelsResult {
	if r.Reason == ModelsSignedOut {
		r.Reason = ModelsExited
	}
	r.Models = slices.Clone(r.Models)
	for i, entry := range r.Models {
		r.Models[i] = ModelEntry{ID: entry.ID, Provider: entry.Provider}
	}
	return r.trim(legacyModelsReplyBytes)
}
