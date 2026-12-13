//go:build linux || darwin

package terminalhost

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// These are variables so a test can shorten the deadline and the caps. The
// output limits bound everything the connector reads into memory.
var (
	modelListTimeout     = 10 * time.Second
	modelListOutputLimit = 64 << 10
	modelListStderrLimit = 4 << 10
)

// ListModels runs the connector-owned listing for tool and parses its output.
// Only an enabled preset with a ModelList runs anything; every other tool is
// unsupported without a process. The answer always fits the protocol's model
// reply size and is a valid ModelsResult.
func ListModels(ctx context.Context, tool string, lookPath func(string) (string, error), home string) terminalproto.ModelsResult {
	started := time.Now()
	result := terminalproto.ModelsResult{Tool: tool}
	p, ok := launchPresets[tool]
	valid := ok && p.modelList != nil && len(p.modelList.Argv) > 0
	if !valid {
		result.Reason = terminalproto.ModelsUnsupported
		return result
	}
	binary, ok := resolveBinary(p, lookPath)
	if home != "" {
		managed, found, err := agentsoftware.ManagedBinary(home, tool)
		if err != nil {
			result.Reason = terminalproto.ModelsUnreadable
			return result
		}
		if found {
			binary, ok = managed, true
		}
	}
	if !ok {
		result.Reason = terminalproto.ModelsNotInstalled
		return result
	}
	dir, err := os.MkdirTemp("", "reet-models-")
	if err != nil {
		result.Reason = terminalproto.ModelsExited
		return result
	}
	defer os.RemoveAll(dir)
	runCtx, cancel := context.WithTimeout(ctx, modelListTimeout)
	defer cancel()
	cmd := exec.Command(binary, p.modelList.Argv...)
	cmd.Env = modelListEnvironment(home, p.modelList.Env)
	cmd.Dir = dir
	// stdin is nil, so the child reads /dev/null.
	cmd.Stdin = nil
	// Its own process group lets a timeout kill anything it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr cappedBuffer
	stdout.limit = modelListOutputLimit
	stderr.limit = modelListStderrLimit
	// os/exec writes stdout and stderr itself, so Wait cannot race a pipe
	// reader. The writer swallows an overflow and keeps draining; the limit
	// is remembered and checked after Wait.
	cmd.Stdout = modelOutput{&stdout}
	cmd.Stderr = modelOutput{&stderr}
	if err := cmd.Start(); err != nil {
		result.Reason = terminalproto.ModelsExited
		return result
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timedOut := false
	var waitErr error
	select {
	case waitErr = <-done:
	case <-runCtx.Done():
		timedOut = true
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		waitErr = <-done
	}
	if stdout.overflow {
		result.Reason = terminalproto.ModelsTooLarge
		return result
	}
	if timedOut || runCtx.Err() != nil {
		// A cancelled context is a timeout: no answer can be trusted.
		result.Reason = terminalproto.ModelsTimedOut
		return result
	}
	failed := cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 0
	if waitErr != nil && failed {
		result.Reason = terminalproto.ModelsExited
		return result
	}
	result = parseModels(tool, stdout.Bytes())
	if tool == "opencode" && result.Reason == "" {
		result = verifyOpenCodeModels(ctx, started, binary, modelListEnvironment(home, p.modelList.Env), result)
	}
	return result
}

// modelOutput exposes only Write. cappedBuffer embeds bytes.Buffer, whose
// ReadFrom would otherwise let io.Copy bypass the limit entirely.
type modelOutput struct{ buf *cappedBuffer }

func (w modelOutput) Write(p []byte) (int, error) {
	if w.buf.overflow {
		return len(p), nil
	}
	if _, err := w.buf.Write(p); err != nil && !errors.Is(err, ErrOutputLimit) {
		return len(p), err
	}
	return len(p), nil
}

// modelListEnvironment starts from the launch allowlist, drops TERM and SHELL,
// pins HOME to the connector's home and applies the row's fixed opt-outs. A
// repeated key is replaced, never emitted twice.
func modelListEnvironment(home string, extra []string) []string {
	values := map[string]string{}
	for _, entry := range safeEnvironment() {
		key, value, ok := strings.Cut(entry, "=")
		blocked := key == "TERM" || key == "SHELL"
		if !ok || blocked {
			continue
		}
		values[key] = value
	}
	values["HOME"] = home
	for _, entry := range extra {
		key, value, ok := strings.Cut(entry, "=")
		validKey := ok && key != "" && !strings.ContainsAny(key, " \t\r\n\x00")
		if !validKey || !cleanEnvValue(value) {
			continue
		}
		values[key] = value
	}
	return envList(values)
}

// parseModels rejects a whole output that carries a control byte or ESC,
// skips lines the protocol cannot carry, de-duplicates, caps the list at 500
// and trims the encoded answer to MaxModelsReplyBytes.
func parseModels(tool string, out []byte) terminalproto.ModelsResult {
	result := terminalproto.ModelsResult{Tool: tool}
	for _, b := range out {
		notAllowed := b != '\n' && b != '\t'
		if b < 0x20 && notAllowed {
			result.Reason = terminalproto.ModelsUnreadable
			return result
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		valid := line != "" && terminalproto.ValidModel(line) && !seen[line]
		if !valid {
			continue
		}
		if len(result.Models) == terminalproto.MaxModels {
			result.More = true
			break
		}
		seen[line] = true
		provider := ""
		if index := strings.IndexByte(line, '/'); index >= 0 {
			provider = line[:index]
		}
		if len(provider) > 64 {
			continue
		}
		result.Models = append(result.Models, terminalproto.ModelEntry{ID: line, Provider: provider})
	}
	trimModels(&result)
	return result
}

// trimModels drops the tail of a too-large encoded answer and marks it cut.
func trimModels(result *terminalproto.ModelsResult) {
	for {
		data, err := json.Marshal(result)
		if err != nil || len(data) <= terminalproto.MaxModelsReplyBytes {
			return
		}
		if len(result.Models) == 0 {
			return
		}
		result.Models = result.Models[:len(result.Models)-1]
		result.More = true
	}
}
