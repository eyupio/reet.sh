//go:build linux || darwin

package terminalhost

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// OpenCode lists the models of its catalogue, but it starts a session on its
// default model when the one asked for is not available to this account, and says
// nothing. The "opencode" provider is the one whose availability changes on the
// server, so each of its models is tried: a session is opened with the model chosen
// and the one it reports is read back. These are variables so a test can shorten them.
var (
	modelVerifyTimeout  = 6 * time.Second
	modelVerifyEach     = 4 * time.Second
	modelVerifyParallel = 4
	// modelListOverall is when the whole listing, the check included, must be done: inside the 12 seconds
	// the controller waits for an answer.
	modelListOverall = 11 * time.Second
	// modelVerdictFor is how long an answer is kept, so a refresh does not start a session per model again.
	modelVerdictFor = 10 * time.Minute
)

type modelVerdict struct {
	usable bool
	at     time.Time
}

var (
	modelVerdictsMu sync.Mutex
	modelVerdicts   = map[string]modelVerdict{}
)

// verifyOpenCodeModels drops the opencode-provider models that OpenCode will not
// start on. A model whose try is inconclusive (the program did not answer, or
// the deadline passed) stays listed: only a clear "started on another model" removes one.
func verifyOpenCodeModels(ctx context.Context, started time.Time, binary string, env []string, result terminalproto.ModelsResult) terminalproto.ModelsResult {
	var toTry []string
	for _, m := range result.Models {
		if m.Provider == "opencode" {
			toTry = append(toTry, m.ID)
		}
	}
	if len(toTry) == 0 {
		return result
	}
	deadline := time.Now().Add(modelVerifyTimeout)
	if end := started.Add(modelListOverall); end.Before(deadline) {
		deadline = end
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	unusable := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, modelVerifyParallel)
	for _, id := range toTry {
		key := binary + "\x00" + id
		modelVerdictsMu.Lock()
		v, seen := modelVerdicts[key]
		modelVerdictsMu.Unlock()
		if seen && time.Since(v.at) < modelVerdictFor {
			mu.Lock()
			unusable[id] = !v.usable
			mu.Unlock()
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			usable, known := openCodeStartsOn(ctx, binary, env, id)
			if !known {
				return
			}
			modelVerdictsMu.Lock()
			modelVerdicts[key] = modelVerdict{usable: usable, at: time.Now()}
			modelVerdictsMu.Unlock()
			mu.Lock()
			unusable[id] = !usable
			mu.Unlock()
		}()
	}
	wg.Wait()
	kept := result.Models[:0:0]
	for _, m := range result.Models {
		if !unusable[m.ID] {
			kept = append(kept, m)
		}
	}
	result.Models = kept
	return result
}

// openCodeStartsOn opens an ACP session configured for model and reports whether
// the session's own model is that one. known is false when it could not tell.
func openCodeStartsOn(ctx context.Context, binary string, env []string, model string) (usable, known bool) {
	ctx, cancel := context.WithTimeout(ctx, modelVerifyEach)
	defer cancel()
	dir, err := os.MkdirTemp("", "reet-model-try-")
	if err != nil {
		return false, false
	}
	defer os.RemoveAll(dir)
	config, err := json.Marshal(map[string]string{"model": model})
	if err != nil {
		return false, false
	}
	cmd := exec.Command(binary, "acp")
	cmd.Env = append(append([]string(nil), env...), "OPENCODE_CONFIG_CONTENT="+string(config))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return false, false
	}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return false, false
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	go func() { // a stuck read ends with the process, which the deadline kills
		<-ctx.Done()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}()
	lines := bufio.NewReaderSize(out, 1<<20)
	ask := func(id int, method string, params any) (json.RawMessage, bool) {
		line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err != nil {
			return nil, false
		}
		if _, err := in.Write(append(line, '\n')); err != nil {
			return nil, false
		}
		for {
			text, err := lines.ReadBytes('\n')
			if err != nil {
				return nil, false
			}
			var reply struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			if json.Unmarshal(text, &reply) != nil || reply.ID == nil || *reply.ID != id {
				continue
			}
			return reply.Result, len(reply.Error) == 0 && len(reply.Result) > 0
		}
	}
	if _, ok := ask(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}); !ok {
		return false, false
	}
	raw, ok := ask(2, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}})
	if !ok {
		return false, false
	}
	var created struct {
		ConfigOptions []struct {
			ID           string `json:"id"`
			CurrentValue string `json:"currentValue"`
		} `json:"configOptions"`
	}
	if json.Unmarshal(raw, &created) != nil {
		return false, false
	}
	for _, o := range created.ConfigOptions {
		if o.ID == "model" && o.CurrentValue != "" {
			return o.CurrentValue == model, true
		}
	}
	return false, false
}
