// SPDX-License-Identifier: AGPL-3.0-only
// Adapted from eyupio/zoomies, 3c4d09627f78afab72a6575e94624fb0e7710f3f.
// Original source: internal/assistant/provider/. See ../NOTICE.md for provenance.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/elicore"
)

// anthropicVersion is the API version header every request carries.
const anthropicVersion = "2023-06-01"

// anthropicDefaultMaxTokens bounds an answer when the request did not: the
// Messages API requires the field.
const anthropicDefaultMaxTokens = 4096

// Anthropic speaks the Messages API over plain HTTP, without an SDK dependency.
type Anthropic struct {
	cfg  Config
	base string
}

// NewAnthropic returns an adapter for the API at cfg.BaseURL.
//
// A gateway in front of the API usually publishes its address ending in /v1,
// and the Messages path begins with it, so a trailing /v1 is taken off once
// rather than doubled.
func NewAnthropic(cfg Config) *Anthropic {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	base = strings.TrimSuffix(base, "/v1")
	return &Anthropic{cfg: cfg, base: base}
}

// ephemeralCache marks one breakpoint in the prompt cache. Anthropic caches
// the prefix before each mark, so a repeated system prompt, tool list or
// conversation prefix is billed at the cheaper cached rate instead of being
// sent and charged in full every turn. The marks are always sent: a prefix
// below the model's minimum is simply not cached, and a gateway that does not
// support the field ignores it.
func ephemeralCache() map[string]any {
	return map[string]any{"type": "ephemeral"}
}

// cacheMessage puts one breakpoint at the end of message i, which is what lets
// a later request reuse the conversation up to there. Anthropic accepts the
// mark on a text, tool_use or tool_result block, so the content is always sent
// as blocks here rather than as a bare string.
func cacheMessage(msgs []map[string]any, i int) {
	if i < 0 || i >= len(msgs) {
		return
	}
	last := msgs[i]
	switch content := last["content"].(type) {
	case string:
		if content == "" {
			return
		}
		last["content"] = []any{map[string]any{"type": "text", "text": content, "cache_control": ephemeralCache()}}
	case []any:
		if len(content) == 0 {
			return
		}
		if block, ok := content[len(content)-1].(map[string]any); ok {
			block["cache_control"] = ephemeralCache()
		}
	}
}

func (p *Anthropic) body(req elicore.Request, maxTokens int) ([]byte, error) {
	if maxTokens <= 0 {
		maxTokens = anthropicDefaultMaxTokens
	}
	msgs := make([]map[string]any, 0, len(req.Messages))
	// The API refuses tool_use and tool_result blocks in a request that defines
	// no tools, so a call made earlier and its answer then go as plain text.
	plain := len(req.Tools) == 0
	// answered is the last finished answer: where the turns before this one end.
	answered := -1
	for _, m := range req.Messages {
		switch m.Role {
		case elicore.RoleSystem:
			// The API takes the system prompt as its own field; a system
			// message in the turns is folded into it.
			continue
		case elicore.RoleTool:
			if plain {
				msgs = append(msgs, map[string]any{"role": "user", "content": "The tool answered:\n" + m.Content})
				continue
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content},
			}})
		case elicore.RoleAssistant:
			if len(m.ToolCalls) == 0 {
				answered = len(msgs)
				msgs = append(msgs, map[string]any{"role": "assistant", "content": m.Content})
				continue
			}
			var blocks []any
			text := m.Content
			if m.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, c := range m.ToolCalls {
				input := c.Arguments
				if len(input) == 0 {
					input = json.RawMessage("{}")
				}
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": input})
				text = strings.TrimSpace(text + "\nI used the tool " + c.Name + " with this input: " + string(input))
			}
			if plain {
				msgs = append(msgs, map[string]any{"role": "assistant", "content": text})
				continue
			}
			msgs = append(msgs, map[string]any{"role": "assistant", "content": blocks})
		default:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.Content})
		}
	}
	cacheMessage(msgs, len(msgs)-1)
	// The newest turn can hold what the next request will not repeat, such as a
	// snapshot sent before the prompt, so the end of the earlier turns is marked
	// too: that prefix does repeat. With the system prompt and the tools that
	// makes four marks, the most the API takes.
	cacheMessage(msgs, answered)
	out := map[string]any{"model": p.model(req.Model), "max_tokens": maxTokens, "messages": msgs, "stream": true}
	if p.cfg.ReasoningEffort != "" {
		out["output_config"] = map[string]any{"effort": p.cfg.ReasoningEffort}
	}
	system := req.System
	for _, m := range req.Messages {
		if m.Role == elicore.RoleSystem {
			system = strings.TrimSpace(system + "\n\n" + m.Content)
		}
	}
	if system != "" {
		// A breakpoint after the system prompt caches it together with the
		// tool definitions, which are the two parts every turn repeats.
		out["system"] = []any{map[string]any{"type": "text", "text": system, "cache_control": ephemeralCache()}}
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for i, t := range req.Tools {
			schema := t.Parameters
			if len(schema) == 0 {
				schema = json.RawMessage(`{"type":"object"}`)
			}
			tool := map[string]any{"name": t.Name, "description": t.Description, "input_schema": schema}
			// A breakpoint on the last tool caches the whole list even when
			// there is no system prompt.
			if i == len(req.Tools)-1 {
				tool["cache_control"] = ephemeralCache()
			}
			tools = append(tools, tool)
		}
		out["tools"] = tools
	}
	return json.Marshal(out)
}

func (p *Anthropic) model(override string) string {
	if override != "" {
		return override
	}
	return p.cfg.Model
}

func (p *Anthropic) chat(ctx context.Context, req elicore.Request, maxTokens int) (elicore.Stream, error) {
	body, err := p.body(req, maxTokens)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	hr.Header.Set("x-api-key", p.cfg.APIKey)
	hr.Header.Set("anthropic-version", anthropicVersion)
	resp, err := p.cfg.client().Do(hr)
	if err != nil {
		return nil, fmt.Errorf("reaching the provider: %w", hideKey(err, p.cfg.APIKey))
	}
	if err := StatusError(resp, p.cfg.APIKey != "", p.cfg.APIKey); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return NewStream(resp, keySafeDecoder(newAnthropicDecoder(), p.cfg.APIKey)), nil
}

// Chat implements elicore.Provider.
func (p *Anthropic) Chat(ctx context.Context, req elicore.Request) (elicore.Stream, error) {
	return p.chat(ctx, req, req.MaxTokens)
}

// newAnthropicDecoder decodes the Messages stream: text deltas as they come,
// a tool_use block gathered from its input_json_delta fragments and emitted
// at its content_block_stop, usage from message_start and message_delta
// together, and message_stop as Done.
func newAnthropicDecoder() Decoder {
	type block struct {
		id, name string
		args     strings.Builder
		tool     bool
	}
	blocks := map[int]*block{}
	usage := elicore.Usage{}
	cut, refused := false, false
	return func(e ServerEvent) ([]elicore.Event, error) {
		var frame struct {
			Type         string `json:"type"`
			Index        int    `json:"index"`
			ContentBlock *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta *struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Message *struct {
				Usage *struct {
					Input         int `json:"input_tokens"`
					CacheCreation int `json:"cache_creation_input_tokens"`
					CacheRead     int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage *struct {
				Output int `json:"output_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if e.Data == "" {
			return nil, nil
		}
		if err := json.Unmarshal([]byte(e.Data), &frame); err != nil {
			return nil, fmt.Errorf("the provider sent a frame that is not JSON: %w", err)
		}
		switch frame.Type {
		case "error":
			msg := "unknown error"
			if frame.Error != nil {
				msg = frame.Error.Message
			}
			return nil, fmt.Errorf("the provider answered with an error: %s", msg)
		case "message_start":
			if frame.Message != nil && frame.Message.Usage != nil {
				// With cache marks input_tokens is only what was neither written to the cache nor read from it.
				u := frame.Message.Usage
				usage.InputTokens, usage.Reported = u.Input+u.CacheCreation+u.CacheRead, true
			}
		case "content_block_start":
			if frame.ContentBlock != nil && frame.ContentBlock.Type == "tool_use" {
				if frame.Index < 0 || blocks[frame.Index] != nil || len(blocks) >= maxToolCalls {
					return nil, fmt.Errorf("the provider sent an invalid or excessive tool block")
				}
				blocks[frame.Index] = &block{id: frame.ContentBlock.ID, name: frame.ContentBlock.Name, tool: true}
			}
		case "content_block_delta":
			if frame.Delta == nil {
				return nil, nil
			}
			switch frame.Delta.Type {
			case "text_delta":
				return []elicore.Event{{Delta: frame.Delta.Text}}, nil
			case "input_json_delta":
				if b := blocks[frame.Index]; b != nil {
					if b.args.Len()+len(frame.Delta.PartialJSON) > maxToolArgumentBytes {
						return nil, fmt.Errorf("the provider sent tool arguments larger than the supported limit")
					}
					b.args.WriteString(frame.Delta.PartialJSON)
				}
			}
		case "content_block_stop":
			if b := blocks[frame.Index]; b != nil && b.tool {
				delete(blocks, frame.Index)
				args := b.args.String()
				if args == "" {
					args = "{}"
				}
				return []elicore.Event{{ToolCall: &elicore.ToolCall{ID: b.id, Name: b.name, Arguments: json.RawMessage(args)}}}, nil
			}
		case "message_delta":
			// max_tokens is the provider's ceiling ending the answer, not the
			// model finishing; the end that follows says so.
			if frame.Delta != nil && frame.Delta.StopReason == "max_tokens" {
				cut = true
			}
			refused = refused || frame.Delta != nil && frame.Delta.StopReason == "refusal"
			if frame.Usage != nil {
				usage.OutputTokens, usage.Reported = frame.Usage.Output, true
			}
			if usage.Reported {
				u := usage
				return []elicore.Event{{Usage: &u}}, nil
			}
		case "message_stop":
			return []elicore.Event{{Done: true, Cut: cut, Refused: refused}}, nil
		}
		return nil, nil
	}
}

// Models implements elicore.ModelLister. The list is the first hundred the API
// returns, which is more than a person picks from.
func (p *Anthropic) Models(ctx context.Context) ([]string, error) {
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+"/v1/models?limit=100", nil)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", "application/json")
	hr.Header.Set("x-api-key", p.cfg.APIKey)
	hr.Header.Set("anthropic-version", anthropicVersion)
	resp, err := p.cfg.client().Do(hr)
	if err != nil {
		return nil, fmt.Errorf("reaching the provider: %w", hideKey(err, p.cfg.APIKey))
	}
	if err := StatusError(resp, p.cfg.APIKey != "", p.cfg.APIKey); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return modelsFrom(resp)
}

// Check implements elicore.Provider with one request of one token: the
// Messages API has no model list worth a second round trip.
func (p *Anthropic) Check(ctx context.Context) (elicore.CheckResult, error) {
	start := time.Now()
	reported, err := completeOneToken(ctx, func(ctx context.Context) (elicore.Stream, error) {
		return p.chat(ctx, elicore.Request{Messages: []elicore.Message{{Role: elicore.RoleUser, Content: "Say OK."}}}, 1)
	})
	if err != nil {
		return elicore.CheckResult{}, err
	}
	return elicore.CheckResult{Model: p.cfg.Model, Latency: time.Since(start), UsageReported: reported}, nil
}
