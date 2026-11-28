package clineusage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Extension task folder files. Older and newer Cline versions both write
// ui_messages.json; the usage of each model request is JSON in the text of an
// api_req_started entry. task_metadata.json names the task's model when the
// request itself does not.
const (
	uiMessagesFile   = "ui_messages.json"
	taskMetadataFile = "task_metadata.json"
)

type extensionMessage struct {
	Say       string          `json:"say"`
	Text      string          `json:"text"`
	Ts        *int64          `json:"ts"`
	ModelInfo *extensionModel `json:"modelInfo"`
	ModelID   string          `json:"modelId"`
	Model     string          `json:"model"`
}

type extensionModel struct {
	ID string `json:"id"`
}

type extensionRequest struct {
	TokensIn    *float64        `json:"tokensIn"`
	TokensOut   *float64        `json:"tokensOut"`
	CacheWrites *float64        `json:"cacheWrites"`
	CacheReads  *float64        `json:"cacheReads"`
	Partial     *bool           `json:"partial"`
	ModelInfo   *extensionModel `json:"modelInfo"`
	ModelID     string          `json:"modelId"`
	Model       string          `json:"model"`
}

type extensionMetadata struct {
	Model    string `json:"model"`
	ModelID  string `json:"model_id"`
	ModelUse []struct {
		ModelID string `json:"model_id"`
		Model   string `json:"model"`
	} `json:"model_usage"`
}

func (c *collector) collectExtension(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c.collectExtensionTask(filepath.Join(root, entry.Name()))
	}
}

func (c *collector) collectExtensionTask(dir string) {
	models, ok := c.extensionModels(filepath.Join(dir, taskMetadataFile))
	if !ok {
		c.skip()
	}
	uiPath := filepath.Join(dir, uiMessagesFile)
	if _, err := os.Stat(uiPath); err != nil {
		if !os.IsNotExist(err) {
			c.skip()
		}
		return
	}
	messages, ok := readExtensionMessages(uiPath)
	if !ok {
		c.skip()
		return
	}
	if len(messages) == 0 {
		return
	}
	counted := false
	for _, message := range messages {
		switch message.Say {
		case "subagent_usage", "deleted_api_reqs":
			// Subagent use is already inside the parent's totals; deleted
			// requests are the history's own edit, not usage to add.
			c.skip()
			continue
		case "api_req_started":
		default:
			continue
		}
		var request extensionRequest
		if strings.TrimSpace(message.Text) == "" || json.Unmarshal([]byte(message.Text), &request) != nil {
			c.skip()
			continue
		}
		if request.Partial != nil && *request.Partial {
			c.skip()
			continue
		}
		if request.TokensIn == nil || request.TokensOut == nil {
			c.skip()
			continue
		}
		day := dayFromMillis(value(message.Ts))
		if day == "" {
			c.skip()
			continue
		}
		model, found := requestModel(message, request, models)
		if !found {
			c.skip()
			continue
		}
		c.add(day, model, intCounter(request.TokensIn), intCounter(request.TokensOut), intCounter(request.CacheWrites), intCounter(request.CacheReads))
		counted = true
	}
	if counted {
		c.report.Tasks++
	}
}

// requestModel picks the request's own model, else the task's only recorded
// model. Several recorded models leave the request unlabelled as UnknownModel;
// none at all means the request cannot be counted.
func requestModel(message extensionMessage, request extensionRequest, models []string) (string, bool) {
	for _, model := range []string{modelID(message.ModelInfo), message.ModelID, message.Model, modelID(request.ModelInfo), request.ModelID, request.Model} {
		if model != "" {
			return model, true
		}
	}
	switch len(models) {
	case 0:
		return "", false
	case 1:
		return models[0], true
	default:
		return UnknownModel, true
	}
}

func modelID(m *extensionModel) string {
	if m == nil {
		return ""
	}
	return m.ID
}

func value(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// readExtensionMessages accepts the array Cline writes, and an object holding
// it under "messages" for any version that wrapped it.
func readExtensionMessages(path string) ([]extensionMessage, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, false
	}
	var messages []extensionMessage
	if json.Unmarshal(raw, &messages) == nil {
		return messages, true
	}
	var wrapped struct {
		Messages []extensionMessage `json:"messages"`
	}
	if json.Unmarshal(raw, &wrapped) == nil {
		return wrapped.Messages, true
	}
	return nil, false
}

// extensionModels reads the model names task_metadata.json knows. A missing
// file is fine and yields no models; a malformed one is counted as skipped.
func (c *collector) extensionModels(path string) ([]string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, true
		}
		return nil, false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, false
	}
	var metadata extensionMetadata
	if json.Unmarshal(raw, &metadata) != nil {
		return nil, false
	}
	seen := map[string]bool{}
	var models []string
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		models = append(models, name)
	}
	add(metadata.Model)
	add(metadata.ModelID)
	for _, use := range metadata.ModelUse {
		add(use.ModelID)
		add(use.Model)
	}
	return models, true
}
