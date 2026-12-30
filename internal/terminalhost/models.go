//go:build linux || darwin

package terminalhost

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// These are variables so a test can shorten the deadline and the caps. The
// output limits bound everything the connector reads into memory; Codex alone
// prints about 1 MB, nearly all of it prompt text.
var (
	modelListTimeout     = 10 * time.Second
	modelListOutputLimit = 8 << 20
	modelListStderrLimit = 4 << 10
)

// ListModels runs the connector-owned listing for tool and parses its output.
// Only an enabled preset with a ModelList runs anything; every other tool is
// unsupported without a process. Every step shares one deadline. The answer
// always fits the protocol's model reply size and is a valid ModelsResult.
func ListModels(ctx context.Context, tool string, lookPath func(string) (string, error), home string) terminalproto.ModelsResult {
	fail := func(reason terminalproto.ModelsReason) terminalproto.ModelsResult {
		return terminalproto.ModelsResult{Tool: tool, Reason: reason}
	}
	if !ListsModels(tool) {
		return fail(terminalproto.ModelsUnsupported)
	}
	p := launchPresets[tool]
	binary, ok := resolveBinary(p, lookPath)
	if home != "" {
		managed, found, err := agentsoftware.ManagedBinary(home, tool)
		if err != nil {
			return fail(terminalproto.ModelsUnreadable)
		}
		if found {
			binary, ok = managed, true
		}
	}
	if !ok {
		return fail(terminalproto.ModelsNotInstalled)
	}
	temp, err := os.MkdirTemp("", "reet-models-")
	if err != nil {
		return fail(terminalproto.ModelsExited)
	}
	defer os.RemoveAll(temp)
	dir := temp
	if tool == "cline" {
		if binary, dir, ok = clineCatalogue(binary, lookPath); !ok {
			return fail(terminalproto.ModelsUnsupported)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, modelListTimeout)
	defer cancel()
	env := modelListEnvironment(tool, home, p.modelList.Env)
	var out []byte
	var reason terminalproto.ModelsReason
	if tool == "copilot" {
		out, reason = askCopilot(ctx, binary, p.modelList, env, dir)
	} else {
		out, reason = runModelList(ctx, binary, p.modelList.Argv, p.modelList.Stdin, env, dir, temp)
	}
	models, readable := parseModels(tool, out, reason)
	refused := reason == terminalproto.ModelsExited || reason == "" && !readable
	if refused && len(p.modelList.Fallback) > 0 {
		out, reason = runModelList(ctx, binary, p.modelList.Fallback, "", env, dir, temp)
		models, readable = parseModels(tool, out, reason)
	}
	if reason != "" {
		return fail(reason)
	}
	if !readable {
		return fail(terminalproto.ModelsUnreadable)
	}
	result := modelsAnswer(tool, models)
	if tool == "opencode" {
		result = verifyOpenCodeModels(ctx, binary, env, result)
	}
	return result
}

var errModelsTooLarge = errors.New("model list too large")

// modelCommand is a listing process in its own group, so that the deadline
// kills anything it started.
func modelCommand(ctx context.Context, binary string, argv, env []string, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, argv...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}

// runModelList runs one listing command and returns what it printed. stdout is
// a file and not a pipe: OpenCode exits before a pipe is drained, which cuts a
// long list on a busy machine with exit code 0.
func runModelList(ctx context.Context, binary string, argv []string, stdin string, env []string, dir, temp string) ([]byte, terminalproto.ModelsReason) {
	out, err := os.CreateTemp(temp, "out-")
	if err != nil {
		return nil, terminalproto.ModelsExited
	}
	defer out.Close()
	// The output can hold values from the person's own configuration, so no name is left for a crash to leave behind.
	_ = os.Remove(out.Name())
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd := modelCommand(ctx, binary, argv, env, dir)
	if stdin != "" { // otherwise the child reads /dev/null
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stderr cappedBuffer
	stderr.limit = modelListStderrLimit
	cmd.Stdout = out
	cmd.Stderr = modelOutput{&stderr}
	// A process it left behind may hold stderr open; the list is complete without it.
	cmd.WaitDelay = time.Second
	limit := int64(modelListOutputLimit) // read once: the watcher below can outlive this call by a moment
	tooLarge := func() bool {
		info, err := out.Stat()
		return err == nil && info.Size() > limit
	}
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return nil, terminalproto.ModelsTimedOut
		}
		return nil, terminalproto.ModelsExited
	}
	go func() {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if tooLarge() {
					cancel(errModelsTooLarge)
				}
			}
		}
	}()
	err = cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	switch {
	case tooLarge():
		return nil, terminalproto.ModelsTooLarge
	case ctx.Err() != nil:
		// A cancelled context is a timeout: no answer can be trusted.
		return nil, terminalproto.ModelsTimedOut
	case !cmd.ProcessState.Success():
		if strings.Contains(stderr.String(), "Please sign in") { // Antigravity
			return nil, terminalproto.ModelsSignedOut
		}
		return nil, terminalproto.ModelsExited
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return nil, terminalproto.ModelsUnreadable
	}
	data, err := io.ReadAll(io.LimitReader(out, limit))
	if err != nil {
		return nil, terminalproto.ModelsUnreadable
	}
	return data, ""
}

// clineCatalogue finds what Cline's listing runs: node, in the npm package
// that holds the cline launcher, where the package's own model catalogue
// resolves. An installation of any other kind has no listing.
func clineCatalogue(binary string, lookPath func(string) (string, error)) (node, dir string, ok bool) {
	launcher, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return "", "", false
	}
	dir = filepath.Dir(filepath.Dir(launcher))
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	var pkg struct {
		Name string `json:"name"`
	}
	if err != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != "cline" {
		return "", "", false
	}
	node, err = lookPath("node")
	return node, dir, err == nil && filepath.IsAbs(node)
}

// askCopilot puts one request to Copilot's own server, whose messages are
// framed by a Content-Length header, and returns the answer to it.
func askCopilot(ctx context.Context, binary string, list *ModelList, env []string, dir string) ([]byte, terminalproto.ModelsReason) {
	failed := func() terminalproto.ModelsReason {
		if ctx.Err() != nil {
			return terminalproto.ModelsTimedOut
		}
		return terminalproto.ModelsExited
	}
	cmd := modelCommand(ctx, binary, list.Argv, env, dir)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, terminalproto.ModelsExited
	}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, failed()
	}
	defer func() {
		// It ends by itself once stdin closes, and is given a moment to finish writing its own files.
		_ = in.Close()
		stop := time.AfterFunc(time.Second, func() { _ = cmd.Cancel() })
		_ = cmd.Wait()
		stop.Stop()
	}()
	if _, err := fmt.Fprintf(in, "Content-Length: %d\r\n\r\n%s", len(list.Stdin), list.Stdin); err != nil {
		return nil, failed()
	}
	reader := textproto.NewReader(bufio.NewReader(io.LimitReader(out, int64(modelListOutputLimit))))
	for {
		header, err := reader.ReadMIMEHeader()
		if err != nil {
			return nil, failed()
		}
		size, err := strconv.Atoi(header.Get("Content-Length"))
		if err != nil || size < 0 {
			return nil, terminalproto.ModelsUnreadable
		}
		if size > modelListOutputLimit {
			return nil, terminalproto.ModelsTooLarge
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(reader.R, body); err != nil {
			return nil, failed()
		}
		var reply struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &reply) != nil {
			return nil, terminalproto.ModelsUnreadable
		}
		switch {
		case string(reply.ID) != "1" || reply.Method != "":
			continue
		case reply.Error == nil:
			return body, ""
		case strings.Contains(reply.Error.Message, "Not authenticated"):
			return nil, terminalproto.ModelsSignedOut
		default:
			return nil, terminalproto.ModelsExited
		}
	}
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
// repeated key is replaced, never emitted twice. On a VM it adds what a
// session there is handed, as RunWithHandedEnv does: its sign-ins and proxy.
func modelListEnvironment(tool, home string, extra []string) []string {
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
	env := envList(values)
	handed := HandedEnv(env)
	if tool == "claude" {
		handed = slices.DeleteFunc(handed, func(e string) bool { return strings.HasPrefix(e, claudeKeyName+"=") })
	}
	return append(env, handed...)
}
