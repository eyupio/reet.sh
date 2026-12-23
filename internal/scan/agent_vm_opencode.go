package scan

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// vmOpenCodeKey is the API key this user's OpenCode uses for a provider, or nothing; tests replace it.
var vmOpenCodeKey = func(p agentaccounts.OpenCodeProvider) string {
	home, _ := os.UserHomeDir()
	return agentaccounts.New(agentaccounts.Options{Home: home, Env: os.Environ()}).OpenCodeKey(p)
}

// vmOpenCodeKeyFor is the provider whose key name is, and the key this machine's OpenCode has for it.
func vmOpenCodeKeyFor(name string) (provider, key string) {
	for _, p := range agentaccounts.OpenCodeProviders {
		if p.Key == name {
			return p.Name, vmOpenCodeKey(p)
		}
	}
	return "", ""
}

// vmModelsPrefix starts the name of each value that holds one provider's models: gzipped JSON, in base64.
const vmModelsPrefix = "REET_OPENCODE_MODELS_"

// vmOpenCodeModels is where this user's OpenCode keeps the list of models it last fetched; tests replace it.
var vmOpenCodeModels = func() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "opencode", "models.json")
}

type openCodeModels struct {
	Models map[string]map[string]any `json:"models"`
}

// withOpenCodeModels adds, for each provider a guest is handed the key of, the models this machine's OpenCode knows.
// The guest's own knows only those of the day it was built, fetches no list when reet starts it, and starts on another
// model without a word when it is asked for one it does not know.
func withOpenCodeModels(values map[string]string) map[string]string {
	var known map[string]openCodeModels
	for _, p := range agentaccounts.OpenCodeProviders {
		if values[p.Key] == "" {
			continue
		}
		if known == nil {
			b, err := os.ReadFile(vmOpenCodeModels())
			if err != nil || json.Unmarshal(b, &known) != nil || known == nil {
				return values
			}
		}
		for _, id := range p.IDs {
			if packed := packModels(id, known[id].Models); packed != "" {
				values[vmModelsPrefix+strings.ToUpper(strings.ReplaceAll(id, "-", "_"))] = packed
			}
		}
	}
	return values
}

// packModels is the newest of a provider's models that fit in one value: the newest are those a guest lacks.
func packModels(provider string, models map[string]map[string]any) string {
	ids := make([]string, 0, len(models))
	for id, m := range models {
		delete(m, "description")
		delete(m, "experimental") // an object in the list, and OpenCode does not start on settings that hold one
		ids = append(ids, id)
	}
	released := func(id string) string { s, _ := models[id]["release_date"].(string); return s }
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(strings.Compare(released(b), released(a)), strings.Compare(a, b))
	})
	for n := len(ids); n > 0; n = n * 3 / 4 {
		some := map[string]map[string]any{}
		for _, id := range ids[:n] {
			some[id] = models[id]
		}
		var b bytes.Buffer
		zip := gzip.NewWriter(&b)
		if json.NewEncoder(zip).Encode(map[string]openCodeModels{provider: {some}}) != nil || zip.Close() != nil {
			return ""
		}
		if packed := base64.StdEncoding.EncodeToString(b.Bytes()); vmhost.ValidSignIn(vmModelsPrefix, packed) == nil {
			return packed
		}
	}
	return ""
}

// vmOpenCodeSettings is OpenCode's machine-wide settings file, under vmGuestRoot. What it says of a provider's models
// is added to those OpenCode was built with.
const vmOpenCodeSettings = "etc/opencode/opencode.json"

// vmGuestModels gives a guest's OpenCode the models its host handed. What a settings file already there says stays,
// of a model too, and one that is not plain JSON is left as it is.
func vmGuestModels(values map[string]string) error {
	handed := map[string]openCodeModels{}
	for name, value := range values {
		if !strings.HasPrefix(name, vmModelsPrefix) {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return errors.New("they do not read")
		}
		zip, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return errors.New("they do not read")
		}
		if err := json.NewDecoder(io.LimitReader(zip, 16<<20)).Decode(&handed); err != nil { // adds to handed
			return errors.New("they do not read")
		}
	}
	if len(handed) == 0 {
		return nil
	}
	settings := map[string]any{}
	b, err := os.ReadFile(filepath.Join(vmGuestRoot, vmOpenCodeSettings))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && (json.Unmarshal(b, &settings) != nil || settings == nil) {
		return errors.New("/" + vmOpenCodeSettings + " is not plain JSON")
	}
	providers, _ := settings["provider"].(map[string]any)
	if providers == nil {
		providers = map[string]any{}
	}
	for id, p := range handed {
		provider, _ := providers[id].(map[string]any)
		if provider == nil {
			provider = map[string]any{}
		}
		models, _ := provider["models"].(map[string]any)
		if models == nil {
			models = map[string]any{}
		}
		for model, m := range p.Models {
			if own, ok := models[model].(map[string]any); ok {
				maps.Copy(m, own)
			}
			models[model] = m
		}
		provider["models"] = models
		providers[id] = provider
	}
	settings["provider"] = providers
	if b, err = json.Marshal(settings); err != nil {
		return err
	}
	return writeGuestFile(vmOpenCodeSettings, string(b), 0o644)
}
