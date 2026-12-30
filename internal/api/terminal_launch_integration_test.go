//go:build linux || darwin

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/privateconn"
	"github.com/eyupio/reet.sh/internal/terminalagent"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// recordingAgent is a fake agent CLI. Each start writes its own directory
// holding $0, the physical working directory and every argument in its own
// file (so newlines and quotes survive), then stays alive as the pane command.
const recordingAgent = `#!/bin/sh
rec="RECORDS/$$"
mkdir -p "$rec"
printf '%s' "$0" > "$rec/argv0"
pwd -P > "$rec/pwd"
i=0
for a in "$@"; do
	i=$((i+1))
	printf '%s' "$a" > "$rec/arg.$i"
done
printf '%s' "$i" > "$rec/argc"
exec sleep 600
`

type recordedStart struct {
	argv0 string
	dir   string
	args  []string
}

func readStarts(t *testing.T, root string) []recordedStart {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var out []recordedStart
	for _, entry := range entries {
		dir := filepath.Join(root, entry.Name())
		count, err := os.ReadFile(filepath.Join(dir, "argc"))
		if err != nil {
			continue // still starting
		}
		n, _ := strconv.Atoi(string(count))
		argv0, _ := os.ReadFile(filepath.Join(dir, "argv0"))
		pwd, _ := os.ReadFile(filepath.Join(dir, "pwd"))
		start := recordedStart{argv0: string(argv0), dir: strings.TrimSuffix(string(pwd), "\n"), args: []string{}}
		for i := 1; i <= n; i++ {
			arg, err := os.ReadFile(filepath.Join(dir, "arg."+strconv.Itoa(i)))
			if err != nil {
				t.Fatal(err)
			}
			start.args = append(start.args, string(arg))
		}
		out = append(out, start)
	}
	return out
}

func TestTerminalPrivateLaunchStartsTheRecordedAgent(t *testing.T) {
	tmux, err := terminalhost.FindTmux(t.Context())
	if err != nil {
		if os.Getenv("REET_BROWSER_TESTS") == "1" {
			t.Fatal("launch gate requires installed tmux", err)
		}
		t.Skip(err)
	}
	dir, err := os.MkdirTemp("/tmp", "reet-launch-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	home := filepath.Join(dir, "home")
	site := filepath.Join(home, "work", "site")
	records := filepath.Join(dir, "records")
	bin := filepath.Join(dir, "bin")
	outside := filepath.Join(dir, "outside")
	for _, d := range []string{site, records, bin, outside} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(home, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"claude", "opencode"} {
		script := strings.Replace(recordingAgent, "RECORDS", records, 1)
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// The connector finds agents on its own PATH: only the recording fakes,
	// tmux and the base system, never a real agent CLI installed here.
	t.Setenv("PATH", bin+":"+filepath.Dir(tmux.Path)+":/usr/bin:/bin")

	srv, st, agent, secret, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	layout, err := terminalhost.NewEnrollmentLayout(filepath.Join(dir, "agent.json"), agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := terminalhost.Ensure(layout); err != nil {
		t.Fatal(err)
	}
	tmuxProcess := exec.Command(tmux.Path, "-D", "-S", layout.Socket, "-f", layout.Config)
	tmuxProcess.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SHELL=/bin/sh", "TERM=xterm-256color"}
	if err := tmuxProcess.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		exec.Command(tmux.Path, "-S", layout.Socket, "kill-server").Run()
		tmuxProcess.Process.Kill()
		tmuxProcess.Wait()
	})
	tmuxOut := func(args ...string) string {
		t.Helper()
		out, _ := exec.Command(tmux.Path, append([]string{"-S", layout.Socket}, args...)...).Output()
		return strings.TrimSpace(string(out))
	}
	deadline := time.Now().Add(3 * time.Second)
	for !terminalhost.SocketActive(layout) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	tmuxOut("set-option", "-g", "default-command", "exec /bin/sh -i")
	sessionNames := func() []string {
		out := tmuxOut("list-sessions", "-F", "#{session_name}")
		if out == "" {
			return nil
		}
		return strings.Split(out, "\n")
	}

	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.s.privateHandler().ServeHTTP(w, r.WithContext(privateconn.WithPrivateTransport(r.Context())))
	}))
	defer private.Close()
	public := httptest.NewServer(srv)
	defer public.Close()
	srv.s.publicURL = public.URL
	base, _ := url.Parse(private.URL)
	privateClient := &http.Client{Transport: terminalTestTransport{base, http.DefaultTransport}}

	// The connector side negotiates exactly as agenthealth does: it claims
	// launch only when the controller advertised it, and reports the tools its
	// built-in presets find on PATH.
	headers := http.Header{"X-Reet-Agent": {agent.ID}, "X-Reet-Agent-Key": {secret}, "X-Reet-Version": {"test"}}
	ctx, cancel := context.WithCancel(t.Context())
	c, response, err := websocket.Dial(ctx, private.URL+"/private/v1/control", &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		t.Fatal(err)
	}
	advertised := response.Header.Get(terminalproto.FeatureHeader)
	if !terminalproto.SupportsLaunch(advertised) || !terminalproto.SupportsCommandHistory(advertised) {
		t.Fatal("controller did not advertise launch", advertised)
	}
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalControl: true, TerminalEnabled: true, HealthEnabled: true, Readiness: terminalproto.Ready, CommandHistory: true, Launch: true, DeskShell: true, Tools: terminalhost.InstalledTools(exec.LookPath)}
	if !slices.Equal(caps.Tools, []string{"claude", "opencode"}) {
		t.Fatal("installed tools", caps.Tools)
	}
	if !terminalproto.SupportsDeskShell(advertised) {
		t.Fatal("controller did not advertise desk-shell-v1", advertised)
	}
	headers.Set(terminalproto.FeatureHeader, terminalproto.CommandHistoryFeature+","+terminalproto.LaunchFeature+","+terminalproto.DeskShellFeature)
	handshake, _ := terminalproto.EncodeHandshake(terminalproto.Handshake{ProtocolVersion: 1, RequestID: terminalbroker.ID(), AgentInstanceID: terminalbroker.ID(), Capabilities: caps})
	if err = c.Write(ctx, websocket.MessageText, handshake); err != nil {
		t.Fatal(err)
	}
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := terminalproto.DecodeHandshakeReply(data)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	send := func(ctx context.Context, m terminalproto.Message) error {
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		return c.Write(ctx, websocket.MessageText, data)
	}
	factory := terminalagent.Factory(terminalhost.ManagerOptions{EnrollmentID: agent.ID, Layout: layout, Home: home, Consent: func() error { return nil }})
	handle, cleanup := factory(ctx, privateClient, headers, reply.Generation, agenthealth.Sender(send))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cleanup()
		for {
			_, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			m, err := terminalproto.Decode(data)
			if err != nil {
				return
			}
			if probe, ok := m.Body.(*terminalproto.Probe); ok {
				m.Body = terminalproto.ProbeResult(*probe)
				if send(ctx, m) != nil {
					return
				}
			} else if handle(ctx, m) != nil {
				return
			}
		}
	}()
	defer func() {
		cancel()
		c.CloseNow()
		<-done
	}()
	deadline = time.Now().Add(3 * time.Second)
	for !srv.s.terminals.Ready(uid, agent.ID) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !srv.s.terminals.Ready(uid, agent.ID) {
		t.Fatal("private connection never became terminal-ready")
	}

	request := func(in any) (int, map[string]any, string) {
		t.Helper()
		data, _ := json.Marshal(in)
		r, _ := http.NewRequestWithContext(t.Context(), "POST", public.URL+"/api/v2/terminal/sessions", strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", public.URL)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		resp, err := public.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out, string(raw)
	}
	waitStarts := func(n int) []recordedStart {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			starts := readStarts(t, records)
			if len(starts) >= n || time.Now().After(deadline) {
				return starts
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// A prompt shaped like flags, separators and shell syntax reaches the agent
	// as one argument, in the chosen folder.
	prompt := "fix the bug -- --help \"quoted\" $(id) `id`\nthen -rf ; exit"
	launchID := terminalbroker.ID()
	launch := map[string]any{"agentId": agent.ID, "requestId": launchID, "title": "Claude", "cols": 80, "rows": 24, "tool": "claude", "model": "sonnet", "dir": site, "prompt": prompt}
	code, first, raw := request(launch)
	if code != 200 || first["state"] != "running" {
		t.Fatal("launch", code, raw)
	}
	starts := waitStarts(1)
	if len(starts) != 1 {
		t.Fatal("agent did not start once", starts)
	}
	realSite, _ := filepath.EvalSymlinks(site)
	realHome, _ := filepath.EvalSymlinks(home) // /tmp is a symlink on macOS
	if starts[0].argv0 != filepath.Join(bin, "claude") || starts[0].dir != realSite || !slices.Equal(starts[0].args, []string{"--model", "sonnet", "--", prompt}) {
		t.Fatalf("recorded start %#v", starts[0])
	}
	if names := sessionNames(); len(names) != 1 {
		t.Fatal("tmux sessions after launch", names)
	}

	// A retry of the same request starts no second process.
	code, again, raw := request(launch)
	if code != 200 || again["id"] != first["id"] {
		t.Fatal("retry", code, raw)
	}
	time.Sleep(300 * time.Millisecond)
	if starts := readStarts(t, records); len(starts) != 1 || len(sessionNames()) != 1 {
		t.Fatal("retry started another agent", len(starts), sessionNames())
	}
	changed := map[string]any{}
	for k, v := range launch {
		changed[k] = v
	}
	changed["model"] = "opus"
	if code, _, raw := request(changed); code != 409 {
		t.Fatal("changed retry", code, raw)
	}

	// A plain create still opens the user's shell in home.
	code, plain, raw := request(map[string]any{"agentId": agent.ID, "requestId": terminalbroker.ID(), "title": "Shell", "cols": 80, "rows": 24})
	if code != 200 || plain["state"] != "running" {
		t.Fatal("plain create", code, raw)
	}
	deadline = time.Now().Add(3 * time.Second)
	var panes []string
	for time.Now().Before(deadline) {
		panes = strings.Split(tmuxOut("list-panes", "-a", "-F", "#{pane_current_command} #{pane_current_path}"), "\n")
		sort.Strings(panes)
		if plainAndAgentPanes(panes, realHome, realSite) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !plainAndAgentPanes(panes, realHome, realSite) {
		t.Fatal("plain shell and agent panes", panes)
	}
	if len(readStarts(t, records)) != 1 {
		t.Fatal("plain create started an agent")
	}

	// desk-shell-v1: each session's live folder reaches its record, and a cd
	// in the shell is reported on a later sweep.
	liveDir := func(id string, want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			s, err := st.TerminalSessionFor(uid, id)
			if err == nil && s.LiveDir == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("session %s live folder %q (%v), want %q", id, s.LiveDir, err, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	plainID, _ := plain["id"].(string)
	liveDir(first["id"].(string), realSite)
	liveDir(plainID, realHome)
	moved := filepath.Join(home, "moved here")
	if err := os.Mkdir(moved, 0o700); err != nil {
		t.Fatal(err)
	}
	realMoved, _ := filepath.EvalSymlinks(moved)
	shellSession := ""
	for _, line := range strings.Split(tmuxOut("list-panes", "-a", "-F", "#{session_name} #{pane_current_command}"), "\n") {
		name, command, _ := strings.Cut(line, " ")
		if command != "sleep" {
			shellSession = name
		}
	}
	tmuxOut("send-keys", "-t", "="+shellSession+":", "-l", "cd '"+moved+"'")
	tmuxOut("send-keys", "-t", "="+shellSession+":", "Enter")
	liveDir(plainID, realMoved)

	// Refusals leave no tmux session and start nothing.
	before, _ := st.TerminalSessionsFor(uid)
	for _, tc := range []struct {
		name   string
		fields map[string]any
		status int
		code   string
	}{
		{"escaping symlink", map[string]any{"tool": "claude", "dir": filepath.Join(home, "escape")}, 422, "folder_unavailable"},
		{"outside home", map[string]any{"tool": "opencode", "dir": outside}, 422, "folder_unavailable"},
		{"missing folder", map[string]any{"tool": "claude", "dir": filepath.Join(home, "missing")}, 422, "folder_unavailable"},
		{"not installed", map[string]any{"tool": "codex"}, 422, "tool_not_installed"},
		{"one-word prompt", map[string]any{"tool": "claude", "prompt": "purge"}, 422, "prompt_unsupported"},
	} {
		body := map[string]any{"agentId": agent.ID, "requestId": terminalbroker.ID(), "title": "Refused", "cols": 80, "rows": 24}
		for k, v := range tc.fields {
			body[k] = v
		}
		code, out, raw := request(body)
		if code != tc.status || out["code"] != tc.code {
			t.Fatal(tc.name, code, raw)
		}
		if names := sessionNames(); len(names) != 2 {
			t.Fatal(tc.name, "left a tmux session", names)
		}
	}
	after, _ := st.TerminalSessionsFor(uid)
	// The one-word prompt and the agent the machine does not advertise never
	// reached the connector or the store; the connector-refused launches are
	// recorded as lost, never running.
	if len(after) != len(before)+3 {
		t.Fatal("refusals recorded", len(before), len(after))
	}
	for _, s := range after {
		if s.Title == "Refused" && s.State != terminalproto.Lost {
			t.Fatal("refused launch recorded as", s.State)
		}
	}
	if len(readStarts(t, records)) != 1 {
		t.Fatal("a refused launch started an agent")
	}

	events := launchEvents(t, st, uid)
	if len(events) != 1 || !strings.Contains(events[0].Detail, `"tool":"claude"`) || strings.Contains(events[0].Detail, "fix the bug") {
		t.Fatal("launch audit", events)
	}

	// desk-shell-v1 reopen: a desk pane whose shell the machine reported in a
	// folder outside home reopens there once that shell has ended, and a
	// reported folder that is gone is answered as folder_gone.
	call := func(method, path string, in any) (int, map[string]any, string) {
		t.Helper()
		data, _ := json.Marshal(in)
		r, _ := http.NewRequestWithContext(t.Context(), method, public.URL+path, strings.NewReader(string(data)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", public.URL)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		resp, err := public.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out, string(raw)
	}
	realOutside, _ := filepath.EvalSymlinks(outside)
	tmuxOut("send-keys", "-t", "="+shellSession+":", "-l", "cd '"+outside+"'")
	tmuxOut("send-keys", "-t", "="+shellSession+":", "Enter")
	liveDir(plainID, realOutside)
	const pane = "a1b2c3d4e5f60718"
	code, desk, raw := call("POST", "/api/v2/desks", map[string]any{"name": "Reopen"})
	if code != 201 {
		t.Fatal("desk", code, raw)
	}
	deskID := desk["id"].(string)
	doc := map[string]any{"active": "t1", "tabs": []any{map[string]any{"id": "t1", "name": "Main", "colour": "", "zoomed": "", "active": pane, "root": map[string]any{"pane": pane},
		"panes": map[string]any{pane: map[string]any{"id": pane, "name": "outside", "colour": "", "host": agent.ID, "session": plainID, "kind": "shell", "dir": "", "dirAt": 0, "start": ""}}}}}
	code, desk, raw = call("PATCH", "/api/v2/desks/"+deskID, map[string]any{"expect": 1, "doc": doc})
	if code != 200 {
		t.Fatal("bind", code, raw)
	}
	if _, err := srv.s.terminals.End(t.Context(), uid, plainID, terminalbroker.ID()); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		s, _ := st.TerminalSessionFor(uid, plainID)
		if !s.State.ReservesQuota() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the bound shell did not end", s.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	current, err := st.DeskFor(uid, deskID)
	if err != nil || current.Doc.Tabs[0].Panes[pane].Dir != realOutside {
		t.Fatalf("pane folder %+v %v", current.Doc.Tabs[0].Panes[pane], err)
	}
	code, reopened, raw := call("POST", "/api/v2/desks/"+deskID+"/panes/"+pane+"/reopen", map[string]any{"expect": current.Version})
	if code != 200 {
		t.Fatal("reopen", code, raw)
	}
	reopenedID := reopened["session"].(map[string]any)["id"].(string)
	deadline = time.Now().Add(5 * time.Second)
	for {
		panes = strings.Split(tmuxOut("list-panes", "-a", "-F", "#{pane_current_command} #{pane_current_path}"), "\n")
		shellThere := false
		for _, line := range panes {
			command, path, _ := strings.Cut(line, " ")
			shellThere = shellThere || (command != "sleep" && path == realOutside)
		}
		if shellThere && len(panes) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reopened shell outside home", panes)
		}
		time.Sleep(20 * time.Millisecond)
	}
	liveDir(reopenedID, realOutside)

	// The machine's reported folder (here noted directly, later than any
	// sweep) is gone by the next reopen.
	gone := filepath.Join(outside, "gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTerminalLiveDirFor(uid, agent.ID, reopenedID, gone, time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.s.terminals.End(t.Context(), uid, reopenedID, terminalbroker.ID()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	current, _ = st.DeskFor(uid, deskID)
	code, out, raw := call("POST", "/api/v2/desks/"+deskID+"/panes/"+pane+"/reopen", map[string]any{"expect": current.Version})
	if code != 409 || out["code"] != "folder_gone" {
		t.Fatal("gone folder", code, raw)
	}
	if after, _ := st.DeskFor(uid, deskID); after.Doc.Tabs[0].Panes[pane].Session != "" {
		t.Fatal("a refused reopen kept its session on the pane", after.Doc.Tabs[0].Panes[pane])
	}
}

// plainAndAgentPanes reports whether the panes are exactly one interactive
// shell in home and the recorded agent in the launch folder. /bin/sh is dash on
// some systems and bash on others, so the shell's own name is not compared.
func plainAndAgentPanes(panes []string, home, site string) bool {
	if len(panes) != 2 {
		return false
	}
	shell, agent := panes[0], panes[1]
	if strings.HasPrefix(shell, "sleep ") {
		shell, agent = agent, shell
	}
	name, path, ok := strings.Cut(shell, " ")
	return ok && name != "sleep" && path == home && agent == "sleep "+site
}

// privateTerminals is a controller with one machine connected over the
// private listener, whose terminals run on a tmux server of the test's own
// (a private socket under a temporary folder; no other tmux is touched).
type privateTerminals struct {
	srv    *Server
	uid    int64
	agent  string
	tmux   string
	layout terminalhost.Layout
	home   string
	public *httptest.Server
	cookie string
	server *exec.Cmd
}

// startPrivateTerminals connects a desk-shell-v1 machine whose home is home.
// Its tmux server runs until the test ends or killServer stops it.
func startPrivateTerminals(t *testing.T, dir, home string) *privateTerminals {
	t.Helper()
	tmux, err := terminalhost.FindTmux(t.Context())
	if err != nil {
		if os.Getenv("REET_BROWSER_TESTS") == "1" {
			t.Fatal("restore test requires installed tmux", err)
		}
		t.Skip(err)
	}
	srv, st, agent, secret, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	layout, err := terminalhost.NewEnrollmentLayout(filepath.Join(dir, "agent.json"), agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := terminalhost.Ensure(layout); err != nil {
		t.Fatal(err)
	}
	pt := &privateTerminals{srv: srv, uid: uid, agent: agent.ID, tmux: tmux.Path, layout: layout, home: home, cookie: terminalLogin(t, st, uid)}
	pt.startServer(t)
	t.Cleanup(func() { pt.killServer(t) })

	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.s.privateHandler().ServeHTTP(w, r.WithContext(privateconn.WithPrivateTransport(r.Context())))
	}))
	t.Cleanup(private.Close)
	pt.public = httptest.NewServer(srv)
	t.Cleanup(pt.public.Close)
	srv.s.publicURL = pt.public.URL
	base, _ := url.Parse(private.URL)
	privateClient := &http.Client{Transport: terminalTestTransport{base, http.DefaultTransport}}

	headers := http.Header{"X-Reet-Agent": {agent.ID}, "X-Reet-Agent-Key": {secret}, "X-Reet-Version": {"test"}}
	ctx, cancel := context.WithCancel(t.Context())
	c, response, err := websocket.Dial(ctx, private.URL+"/private/v1/control", &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		t.Fatal(err)
	}
	if !terminalproto.SupportsDeskShell(response.Header.Get(terminalproto.FeatureHeader)) {
		t.Fatal("controller did not advertise desk-shell-v1")
	}
	caps := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalControl: true, TerminalEnabled: true, HealthEnabled: true, Readiness: terminalproto.Ready, CommandHistory: true, DeskShell: true}
	headers.Set(terminalproto.FeatureHeader, terminalproto.CommandHistoryFeature+","+terminalproto.DeskShellFeature)
	handshake, _ := terminalproto.EncodeHandshake(terminalproto.Handshake{ProtocolVersion: 1, RequestID: terminalbroker.ID(), AgentInstanceID: terminalbroker.ID(), Capabilities: caps})
	if err = c.Write(ctx, websocket.MessageText, handshake); err != nil {
		t.Fatal(err)
	}
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := terminalproto.DecodeHandshakeReply(data)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	send := func(ctx context.Context, m terminalproto.Message) error {
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		return c.Write(ctx, websocket.MessageText, data)
	}
	factory := terminalagent.Factory(terminalhost.ManagerOptions{EnrollmentID: agent.ID, Layout: layout, Home: home, Consent: func() error { return nil }})
	handle, cleanup := factory(ctx, privateClient, headers, reply.Generation, agenthealth.Sender(send))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cleanup()
		for {
			_, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			m, err := terminalproto.Decode(data)
			if err != nil {
				return
			}
			if probe, ok := m.Body.(*terminalproto.Probe); ok {
				m.Body = terminalproto.ProbeResult(*probe)
				if send(ctx, m) != nil {
					return
				}
			} else if handle(ctx, m) != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		c.CloseNow()
		<-done
	})
	pt.waitFor(t, "a terminal-ready connection", func() bool { return srv.s.terminals.Ready(uid, agent.ID) })
	return pt
}

// startServer starts the machine's tmux server on its private socket, as the
// machine's service does at boot.
func (pt *privateTerminals) startServer(t *testing.T) {
	t.Helper()
	pt.server = exec.Command(pt.tmux, "-D", "-S", pt.layout.Socket, "-f", pt.layout.Config)
	pt.server.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + pt.home, "SHELL=/bin/sh", "TERM=xterm-256color"}
	if err := pt.server.Start(); err != nil {
		t.Fatal(err)
	}
	pt.waitFor(t, "the tmux server", func() bool { return terminalhost.SocketActive(pt.layout) })
}

// killServer ends the private tmux server and every shell in it, as a reboot
// of the machine would: at once. A server asked to end first (kill-server) forks
// a helper to take each shell off the login records, and that child keeps the
// socket open a moment longer, so the next server reaches it and gives up.
func (pt *privateTerminals) killServer(t *testing.T) {
	t.Helper()
	if pt.server == nil {
		return
	}
	_ = pt.server.Process.Kill()
	_ = pt.server.Wait()
	pt.server = nil
}

func (pt *privateTerminals) tmuxOut(args ...string) string {
	out, _ := exec.Command(pt.tmux, append([]string{"-S", pt.layout.Socket}, args...)...).Output()
	return strings.TrimSpace(string(out))
}

func (pt *privateTerminals) call(t *testing.T, method, path string, in any) (int, map[string]any, string) {
	t.Helper()
	data, _ := json.Marshal(in)
	r, _ := http.NewRequestWithContext(t.Context(), method, pt.public.URL+path, strings.NewReader(string(data)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", pt.public.URL)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: pt.cookie})
	resp, err := pt.public.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

func (pt *privateTerminals) waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// typeIn types line and Enter into the only window of the tmux session that
// runs session.
func (pt *privateTerminals) typeIn(target, line string) {
	pt.tmuxOut("send-keys", "-t", "="+target+":", "-l", line)
	pt.tmuxOut("send-keys", "-t", "="+target+":", "Enter")
}

// The promise of desks: a machine that restarts loses its shells, and a pane
// whose shell was lost reopens through the route in the folder its shell was
// last in, with the pane's own command history loaded. Here the restart is
// the end of the machine's private tmux server, which takes every shell with
// it, and a new server started in its place.
func TestDeskPaneRestoredAfterTmuxServerEnds(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed, so a desk pane keeps no history here")
	}
	// The machine's plain shells are bash, as the service's SHELL says.
	t.Setenv("SHELL", bash)
	dir, err := os.MkdirTemp("/tmp", "reet-restore-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	home := filepath.Join(dir, "home")
	work := filepath.Join(home, "work", "api")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	realWork, _ := filepath.EvalSymlinks(work) // /tmp is a symlink on macOS
	pt := startPrivateTerminals(t, dir, home)
	st := pt.srv.s.st

	// A desk with one pane, started from the desk.
	const pane = "restore0123456789ab"
	code, out, raw := pt.call(t, "POST", "/api/v2/desks", map[string]any{"name": "Restore"})
	if code != 201 {
		t.Fatal("desk", code, raw)
	}
	deskID := out["id"].(string)
	doc := map[string]any{"active": "t1", "tabs": []any{map[string]any{"id": "t1", "name": "Main", "colour": "", "zoomed": "", "active": pane, "root": map[string]any{"pane": pane},
		"panes": map[string]any{pane: map[string]any{"id": pane, "name": "api", "colour": "", "host": pt.agent, "session": "", "kind": "shell", "dir": "", "dirAt": 0, "start": ""}}}}}
	if code, _, raw := pt.call(t, "PATCH", "/api/v2/desks/"+deskID, map[string]any{"expect": 1, "doc": doc}); code != 200 {
		t.Fatal("doc", code, raw)
	}
	reopen := func() string {
		t.Helper()
		current, err := st.DeskFor(pt.uid, deskID)
		if err != nil {
			t.Fatal(err)
		}
		code, out, raw := pt.call(t, "POST", "/api/v2/desks/"+deskID+"/panes/"+pane+"/reopen", map[string]any{"expect": current.Version})
		if code != 200 {
			t.Fatal("reopen", code, raw)
		}
		return out["session"].(map[string]any)["id"].(string)
	}
	onlySession := func() string {
		t.Helper()
		var name string
		pt.waitFor(t, "one tmux session", func() bool {
			names := strings.Fields(pt.tmuxOut("list-sessions", "-F", "#{session_name}"))
			if len(names) == 1 {
				name = names[0]
			}
			return len(names) == 1
		})
		return name
	}
	first := reopen()
	target := onlySession()

	// A command run in the pane's shell, in a folder of its own.
	marker := "echo reet-restored-$((6*7))"
	pt.typeIn(target, "cd '"+work+"' && "+marker)
	historyFile := filepath.Join(home, ".reet", "desks", "history", pane+".bash")
	pt.waitFor(t, "the command in the pane's history file", func() bool {
		data, _ := os.ReadFile(historyFile)
		return strings.Contains(string(data), marker)
	})
	pt.waitFor(t, "the pane's folder", func() bool {
		d, err := st.DeskFor(pt.uid, deskID)
		return err == nil && d.Doc.Tabs[0].Panes[pane].Dir == realWork
	})

	// The machine "restarts": its tmux server ends with every shell in it,
	// and a new one starts. The next sweep finds the shell gone.
	pt.killServer(t)
	pt.startServer(t)
	pt.waitFor(t, "the shell to be lost", func() bool {
		s, err := st.TerminalSessionFor(pt.uid, first)
		return err == nil && s.State == terminalproto.Lost
	})
	if d, _ := st.DeskFor(pt.uid, deskID); d.Doc.Tabs[0].Panes[pane].Session != first || d.Doc.Tabs[0].Panes[pane].Dir != realWork {
		t.Fatalf("the pane after the restart: %+v", d.Doc.Tabs[0].Panes[pane])
	}

	// Reopen: a new shell in the last folder, with the pane's history.
	second := reopen()
	if second == first {
		t.Fatal("reopen kept the lost session")
	}
	target = onlySession()
	pt.waitFor(t, "the reopened shell in the last folder", func() bool {
		return pt.tmuxOut("list-panes", "-t", "="+target+":", "-F", "#{pane_current_path}") == realWork
	})
	pt.typeIn(target, "history; echo reet-listed-$((1+1))")
	var screen string
	pt.waitFor(t, "the history listing", func() bool {
		screen = pt.tmuxOut("capture-pane", "-p", "-J", "-S", "-200", "-t", "="+target+":")
		return strings.Contains(screen, "reet-listed-2")
	})
	if !strings.Contains(screen, marker) {
		t.Fatalf("the reopened shell's history lacks the pane's command:\n%s", screen)
	}
	if d, _ := st.DeskFor(pt.uid, deskID); d.Doc.Tabs[0].Panes[pane].Session != second {
		t.Fatalf("the pane does not hold the reopened shell: %+v", d.Doc.Tabs[0].Panes[pane])
	}
}
