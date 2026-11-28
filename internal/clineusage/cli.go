package clineusage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// CLI sessions live as <data root>/sessions/<id>/<id>.json (the manifest) and
// <id>.messages.json. The manifest's metadata.aggregateUsage is the session's
// whole total, subagents included. Per-message metrics only give a per-day and
// per-model breakdown while they still add up to that total; compaction folds
// them away, so the manifest wins whenever they disagree.
type cliCounts struct {
	Input      *float64 `json:"inputTokens"`
	Output     *float64 `json:"outputTokens"`
	CacheWrite *float64 `json:"cacheWriteTokens"`
	CacheRead  *float64 `json:"cacheReadTokens"`
}

func (c cliCounts) present() bool {
	return c.Input != nil || c.Output != nil || c.CacheWrite != nil || c.CacheRead != nil
}

func (c cliCounts) values() (input, output, cacheWrite, cacheRead int64) {
	return intCounter(c.Input), intCounter(c.Output), intCounter(c.CacheWrite), intCounter(c.CacheRead)
}

func (c cliCounts) allZero() bool {
	input, output, cacheWrite, cacheRead := c.values()
	return input == 0 && output == 0 && cacheWrite == 0 && cacheRead == 0
}

type cliManifest struct {
	SessionID    string `json:"session_id"`
	StartedAt    string `json:"started_at"`
	Status       string `json:"status"`
	Model        string `json:"model"`
	MessagesPath string `json:"messages_path"`
	Metadata     struct {
		Usage          cliCounts `json:"usage"`
		AggregateUsage cliCounts `json:"aggregateUsage"`
	} `json:"metadata"`
}

type cliMessage struct {
	Ts        *int64          `json:"ts"`
	ModelInfo *extensionModel `json:"modelInfo"`
	Metrics   *cliCounts      `json:"metrics"`
}

func (c *collector) collectCLI(sessions string) {
	entries, err := os.ReadDir(sessions)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c.collectCLISession(filepath.Join(sessions, entry.Name()))
	}
}

func (c *collector) collectCLISession(dir string) {
	manifestPath := filepath.Join(dir, filepath.Base(dir)+".json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		// The manifest is the session. Without it, only a message file can be read.
		raw = nil
	}
	var manifest cliManifest
	if raw != nil {
		if len(strings.TrimSpace(string(raw))) == 0 || json.Unmarshal(raw, &manifest) != nil {
			// A truncated manifest is still a readable session when its message
			// file survived, so count the damage and carry on with no manifest.
			c.skip()
			manifest = cliManifest{}
		}
	}

	messages := c.cliMessages(dir, manifest)
	messageTotals, messageDays, messageModels := cliMessageTotals(messages, manifest)
	manifestCounts, hasManifest := cliManifestCounts(manifest)
	manifestDay := dayFromISO(manifest.StartedAt)

	switch {
	case hasManifest && len(messages) > 0 && !manifestCounts.allZero() && equalCounts(manifestCounts, messageTotals):
		// The message detail is intact: keep its per-day and per-model split.
		if c.addMessages(messages, messageDays, messageModels, manifest, manifestDay) {
			c.report.Tasks++
		}
	case hasManifest && !(manifestCounts.allZero() && !messageTotals.allZero()):
		if !manifestCounts.allZero() {
			if day := manifestDay; day != "" {
				input, output, cacheWrite, cacheRead := manifestCounts.values()
				c.add(day, manifest.Model, input, output, cacheWrite, cacheRead)
				c.report.Tasks++
			}
		}
	case len(messages) > 0:
		if c.addMessages(messages, messageDays, messageModels, manifest, manifestDay) {
			c.report.Tasks++
		}
	}
}

// addMessages counts each message that carries metrics, reporting whether any
// was counted so a session with no readable usage is not counted as a task.
func (c *collector) addMessages(messages []cliMessage, days, models []string, manifest cliManifest, manifestDay string) bool {
	counted := false
	for i, message := range messages {
		if message.Metrics == nil {
			continue
		}
		day := days[i]
		if day == "" {
			day = manifestDay
		}
		if day == "" {
			continue
		}
		model := models[i]
		if model == "" {
			model = manifest.Model
		}
		input, output, cacheWrite, cacheRead := message.Metrics.values()
		c.add(day, model, input, output, cacheWrite, cacheRead)
		counted = true
	}
	return counted
}

// cliManifestCounts prefers aggregateUsage (root plus subagents) over usage.
func cliManifestCounts(m cliManifest) (cliCounts, bool) {
	if m.Metadata.AggregateUsage.present() {
		return m.Metadata.AggregateUsage, true
	}
	if m.Metadata.Usage.present() {
		return m.Metadata.Usage, true
	}
	return cliCounts{}, false
}

// cliMessageTotals sums the metrics that carry usage, recording each one's UTC
// day and model so an intact session can be split by both.
func cliMessageTotals(messages []cliMessage, manifest cliManifest) (total cliCounts, days, models []string) {
	var input, output, cacheWrite, cacheRead int64
	present := false
	days = make([]string, len(messages))
	models = make([]string, len(messages))
	for i, message := range messages {
		if message.Metrics == nil {
			continue
		}
		present = true
		days[i] = dayFromMillis(value(message.Ts))
		models[i] = modelID(message.ModelInfo)
		in, out, cw, cr := message.Metrics.values()
		input += in
		output += out
		cacheWrite += cw
		cacheRead += cr
	}
	if !present {
		return cliCounts{}, days, models
	}
	return cliCounts{
		Input:      floatPtr(input),
		Output:     floatPtr(output),
		CacheWrite: floatPtr(cacheWrite),
		CacheRead:  floatPtr(cacheRead),
	}, days, models
}

// cliMessages reads the session's message file, tolerating a truncated or
// malformed one by counting it as skipped and letting the manifest stand.
func (c *collector) cliMessages(dir string, manifest cliManifest) []cliMessage {
	path := manifest.MessagesPath
	if path == "" {
		path = filepath.Join(dir, filepath.Base(dir)+".messages.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		c.skip()
		return nil
	}
	var wrapped struct {
		Messages []cliMessage `json:"messages"`
	}
	if json.Unmarshal(raw, &wrapped) == nil {
		return wrapped.Messages
	}
	var list []cliMessage
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	c.skip()
	return nil
}

func equalCounts(a, b cliCounts) bool {
	ai, ao, aw, ar := a.values()
	bi, bo, bw, br := b.values()
	return ai == bi && ao == bo && aw == bw && ar == br
}

func floatPtr(v int64) *float64 {
	f := float64(v)
	return &f
}
