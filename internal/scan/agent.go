package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

type agentConfig struct {
	Server string `json:"server"`
	// Token is the personal API token a machine enrolled with one keeps
	// sending; such a machine stops when the token is revoked. A machine
	// enrolled with a code keeps only ID and Secret.
	Token      string   `json:"token,omitempty"`
	ID         string   `json:"id"`
	Secret     string   `json:"secret"`
	Host       string   `json:"host"`
	Hostname   string   `json:"hostname"`
	Home       string   `json:"home"`
	Projects   []string `json:"projects"`
	AllowApply bool     `json:"allowApply"`
	// Locked refuses everything the controller starts on this machine until
	// its owner runs reet agent unlock. Only a command here changes it.
	Locked bool `json:"locked,omitempty"`
	// LockedAt is when the lock went on, in Unix seconds; 0 while unlocked.
	LockedAt         int64                   `json:"lockedAt,omitempty"`
	TerminalEnabled  bool                    `json:"terminalEnabled,omitempty"`
	DiskHousekeeping *diskHousekeepingPolicy `json:"diskHousekeeping,omitempty"`
	// VMs is whether this machine hosts VMs and within which limits
	// (reet agent vm). Only a command here changes it.
	VMs *vmSettings `json:"vms,omitempty"`
	// BrowseOff refuses folder browsing locally (reet terminal browse off).
	BrowseOff bool `json:"browseOff,omitempty"`
	// ClipboardOff refuses OSC 52 clipboard forwarding locally
	// (reet terminal clipboard off).
	ClipboardOff bool `json:"clipboardOff,omitempty"`
	// UploadsOff refuses image uploads locally (reet terminal uploads off).
	UploadsOff bool `json:"uploadsOff,omitempty"`
	// ModelsOff refuses reading an agent's model list locally
	// (reet terminal models off).
	ModelsOff bool `json:"modelsOff,omitempty"`
	// YoloOff refuses YOLO sessions locally (reet terminal yolo off).
	YoloOff bool `json:"yoloOff,omitempty"`
	// FollowOff stops this machine following its controller to a new address
	// on its own (reet agent follow-moves off).
	FollowOff bool `json:"followOff,omitempty"`
	// MovingTo is the address a fenced controller named, kept until the new
	// controller there proves it holds this machine's record. It lets the
	// machine finish the move after a restart, and after the old controller
	// has been switched off. It is a hint, never trusted with a credential.
	MovingTo string `json:"movingTo,omitempty"`
	// LeftFrom is the controller this machine moved away from while it has
	// not yet heard that the machine left, and LeftAt when it moved. The old
	// controller's Move page counts the machine as moved only once told, so
	// a report lost to a timeout is sent again, until it lands or a week has
	// passed.
	LeftFrom string `json:"leftFrom,omitempty"`
	LeftAt   int64  `json:"leftAt,omitempty"`
}

func agentConfigPath() string { return AgentConfigPath() }

// restartWithFenceEnv is vmhost.RestartWithFenceEnv, which replaces this process: the tests put a stand-in here.
var restartWithFenceEnv = vmhost.RestartWithFenceEnv

// controllerOrigin checks a controller address the way enrollment does: an
// origin without credentials, path, query or fragment, over HTTPS (plain HTTP
// only to this machine), and returns it without a trailing slash.
func controllerOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("use the controller origin, e.g. https://reet.sh")
	}
	noCredentials := u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
	plainPath := u.Path == "" || u.Path == "/"
	if !noCredentials || !plainPath {
		return "", errors.New("use the controller origin, e.g. https://reet.sh")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return "", errors.New("remote enrollment requires HTTPS")
	}
	return strings.TrimRight(raw, "/"), nil
}

// AgentConfigPath is the default private enrollment file for this user.
func AgentConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "reet-agent.json"
	}
	return filepath.Join(dir, "reet", "agent.json")
}

// notConnected is a machine with no enrolment file, said as what to do about it.
type notConnected struct {
	path string
	err  error
}

func (e notConnected) Error() string {
	return "This machine is not connected to a controller yet. Connect it with reet agent enroll, or Connect machine in reet's home (no enrolment at " + e.path + ")"
}
func (e notConnected) Unwrap() error { return e.err }

// readAgentConfig reads the enrolment file and checks it is private, without
// asking whether it belongs to this machine and user.
func readAgentConfig(path string) (agentConfig, error) {
	var c agentConfig
	if err := terminalhost.CheckEnrollmentConfig(path); errors.Is(err, os.ErrNotExist) {
		return c, notConnected{path, err}
	} else if err != nil {
		return c, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	return c, nil
}

// loadAgentConfig is readAgentConfig plus the check that the enrolment was
// made by this machine and user.
func loadAgentConfig(path string) (agentConfig, error) {
	c, err := readAgentConfig(path)
	if err != nil {
		return c, err
	}
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	if c.Home == home && c.Hostname != hostname {
		return c, fmt.Errorf("this enrolment was made when the machine was called %s, and it is now %s. If the machine was renamed, run reet agent enroll --again to keep it. If this is a copy of another machine, remove %s and enrol it with reet agent enroll", c.Hostname, hostname, path)
	}
	if c.Hostname != hostname || c.Home != home {
		return c, errors.New("enrollment belongs to another local machine or user; enroll this installation separately")
	}
	return c, nil
}
func writePrivate(path string, data any) error {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".reet-agent-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func agentRequest(c agentConfig, path string, body any, result any, version string) error {
	return agentRequestContext(context.Background(), c, path, body, result, version)
}
func agentRequestContext(ctx context.Context, c agentConfig, path string, body any, result any, version string) error {
	return agentRequestWith(ctx, httpClient, c, path, body, result, version)
}

// agentRequestWith sends one authenticated request with the given client.
func agentRequestWith(ctx context.Context, client *http.Client, c agentConfig, path string, body any, result any, version string) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.Server+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	setAgentHeaders(req.Header, c, version)
	req.Header.Set("X-Reet-Skills-Protocol", "2")
	if path == "/api/v2/sync/poll" {
		// A controller holds back a Remove copy request until the machine can
		// act on it, so an older connector does not consume one it ignores.
		req.Header.Set("X-Reet-Remove-Copies", "1")
		// Compare, Remove anyway and dismissals need the newer poll fields.
		req.Header.Set("X-Reet-Own-Copy-Actions", "1")
	}
	if path == "/api/v2/sync/poll" && supportsCoreAdd() {
		req.Header.Set("X-Reet-Core-Add", "1")
		req.Header.Set("X-Reet-Core-Update", "1")
		req.Header.Set("X-Reet-Core-Restore", "1")
	}
	if path == coreAddClaimPath && supportsCoreAdd() {
		req.Header.Set("X-Reet-Core-Update", "1")
		req.Header.Set("X-Reet-Core-Restore", "1")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct{ Error, Code, MovedTo string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&e)
		return controllerError{Status: resp.StatusCode, Message: e.Error, Code: e.Code, MovedTo: e.MovedTo}
	}
	if result == nil {
		return nil
	}
	limit := int64(8 << 20)
	if path == coreAddClaimPath {
		limit = 16 << 20 // One bounded saved skill; JSON expands its file bytes.
	}
	return json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(result)
}

// setAgentHeaders names the machine and proves it with its secret. A
// personal token goes too only where the enrolment still holds one.
func setAgentHeaders(h http.Header, c agentConfig, version string) {
	if c.Token != "" {
		h.Set("X-Reet-Token", c.Token)
	}
	h.Set("X-Reet-Agent", c.ID)
	h.Set("X-Reet-Agent-Key", c.Secret)
	h.Set("X-Reet-Version", version)
	h.Set("X-Reet-Commit", buildCommit)
}

// ErrLibraryImportRemoved is what reet agent library-import says now that a
// skill found on a machine is offered on the Skills page instead.
var ErrLibraryImportRemoved = errors.New("reet agent library-import has been removed. Skills found on a machine that follows your library appear on the Skills page under New on a machine, where you keep or archive them.")

// RunAgent enrolls a scanner-only installation and processes typed controller jobs.
const agentUsage = "usage: reet agent enroll|set-server|follow-moves|start|stop|restart|status|run|restore|allow-apply|lock|unlock|disk-housekeeping|vm|vars|session|terminal|service|skill [--config PATH]; run backgrounds by default; --foreground for debugging"

func RunAgent(args []string, out io.Writer, version string) error {
	return runAgentInput(args, os.Stdin, out, version)
}

func runAgentInput(args []string, in io.Reader, out io.Writer, version string) error {
	if len(args) == 0 {
		return errors.New(agentUsage)
	}
	action := args[0]
	if action == "help" || action == "-h" || action == "--help" {
		fmt.Fprintln(out, agentUsage)
		return nil
	}
	if len(args) > 1 && (args[1] == "help" || args[1] == "-h" || args[1] == "--help") {
		usage := map[string]string{"session": agentSessionUsage, "vars": agentVarsUsage, "terminal": agentTerminalUsage, "service": agentServiceUsage}[action]
		if usage != "" {
			fmt.Fprintln(out, usage)
			return nil
		}
	}
	if action == "run" {
		// A fenced guest's agent has no way out but its bridge, and net/http has read the proxy already: this restarts
		// the agent with it when it started without.
		if err := restartWithFenceEnv(); err != nil {
			fmt.Fprintln(out, "reet could not restart with the fence's proxy settings, so some requests may fail: "+err.Error())
		}
	}
	if handled, err := runAgentSubcommand(action, args, in, out, version); handled {
		return err
	}
	cmd, err := parseAgentCommand(action, args, out)
	if err != nil {
		return err
	}
	if cmd == nil {
		return nil
	}
	if cmd.endSessions && action != "lock" {
		return errors.New("--end-sessions goes with reet agent lock only")
	}
	switch action {
	case "enroll":
		return runAgentEnroll(cmd, in, out, version)
	case "allow-apply":
		c, err := loadAgentConfig(cmd.config)
		if err != nil {
			return err
		}
		return runAgentAllowApply(c, cmd.config, cmd.applyMode, out)
	case "lock", "unlock":
		c, err := loadAgentConfig(cmd.config)
		if err != nil {
			return err
		}
		return runAgentLock(c, cmd.config, cmd.lockMode, cmd.endSessions, out)
	case "status":
		return runAgentStatus(cmd, out, version)
	case "start", "stop", "restart":
		if _, err := loadAgentConfig(cmd.config); err != nil {
			return err
		}
		return controlAgent(action, cmd.config, cmd.servicePrefix, out)
	case "run":
	default:
		return errors.New("unknown agent command " + action + ". " + agentUsage)
	}
	return runAgentMain(cmd, out, version)
}

// runAgentSubcommand handles the commands that take no agent flags of their own.
func runAgentSubcommand(action string, args []string, in io.Reader, out io.Writer, version string) (bool, error) {
	switch action {
	case "disk-housekeeping":
		return true, runAgentDiskHousekeeping(args[1:], out)
	case "vm":
		if len(args) > 1 && args[1] == "setup" {
			return true, runVMSetup(args[2:], in, out, version)
		}
		return true, runAgentVM(args[1:], out, version)
	case "vars":
		return true, runAgentVars(args[1:], out)
	case "session":
		return true, runAgentSession(args[1:], out, version)
	case "library-import":
		return true, ErrLibraryImportRemoved
	case "skill":
		return true, runAgentSkillImport(args[1:], in, out, version)
	case "terminal":
		return true, runAgentTerminalInput(args[1:], in, out, version)
	case "set-server":
		return true, runAgentSetServer(args[1:], out, version)
	case "follow-moves":
		return true, runAgentFollowMoves(args[1:], out)
	case "restore":
		return true, runAgentRestore(args[1:], out)
	case "service":
		return true, runAgentService(args[1:], out)
	}
	return false, nil
}

type agentCommand struct {
	action            string
	config            string
	server            string
	code              string
	token             string
	tokenFile         string
	host              string
	once              bool
	foreground        bool
	supervised        bool
	servicePrefix     string
	remoteStatus      bool
	skipTerminalSetup bool
	allow             bool
	ifNeeded          bool
	endSessions       bool
	again             bool
	againKept         []string
	projects          multi
	applyMode         string
	lockMode          string
}

func parseAgentCommand(action string, args []string, out io.Writer) (*agentCommand, error) {
	applyMode := ""
	if action == "allow-apply" {
		mode, rest, err := parseAgentApply(args[1:], out)
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		applyMode, args = mode, rest
	}
	lockMode := ""
	if action == "lock" || action == "unlock" {
		mode, rest, err := parseAgentLock(args, out)
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		lockMode, args = mode, rest
	}
	fs := flag.NewFlagSet("agent "+action, flag.ContinueOnError)
	fs.SetOutput(out)
	config := fs.String("config", agentConfigPath(), "private machine enrollment file")
	server := fs.String("server", os.Getenv("REET_URL"), "controller URL")
	code := fs.String("code", "", "enrolment code from Machines, Add a machine; prefer the hidden prompt or REET_ENROL_CODE, as a command line is visible to other users")
	token := fs.String("token", "", "older way: a personal API token to enrol with (env REET_TOKEN)")
	tokenFile := fs.String("env-file", "", "older way: read REET_TOKEN for enrolment from an explicit env file")
	host := fs.String("env", clientconfig.EnvName(), "stable machine name")
	once := fs.Bool("once", false, "poll once, then exit (useful for a scheduler)")
	foreground := fs.Bool("foreground", false, "keep the agent attached to this terminal (debugging / supervisors)")
	supervised := fs.Bool("supervised", false, "run under the installed native service manager")
	servicePrefix := fs.String("service-prefix", "reet", "native service name prefix")
	remoteStatus := fs.Bool("remote", false, "also request controller status (may wait for the network)")
	skipTerminalSetup := fs.Bool("skip-terminal-setup", false, "skip the interactive terminal connection wizard after enrollment")
	allow := fs.Bool("allow-apply", false, "allow reet to install and remove skills on this machine (a new machine still starts in Scan only)")
	ifNeeded := fs.Bool("if-needed", false, "reuse an enrollment for the same site and machine (installer retries)")
	endSessions := fs.Bool("end-sessions", false, "with lock: also end every session and chat this machine runs, and shut down its VMs")
	again := fs.Bool("again", false, "enrol this machine again with an enrolment code, keeping every local setting (leaves a personal token behind)")
	var projects multi
	fs.Var(&projects, "project", "absolute project directory to track (repeatable at enrollment)")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		return nil, err
	}
	if fs.NArg() != 0 {
		return nil, errors.New("unexpected positional arguments")
	}
	var againKept []string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "server", "env", "project", "allow-apply", "if-needed":
			againKept = append(againKept, "--"+f.Name)
		}
	})
	absoluteConfig, err := filepath.Abs(*config)
	if err != nil {
		return nil, err
	}
	return &agentCommand{
		action: action, config: absoluteConfig, server: *server, code: *code, token: *token, tokenFile: *tokenFile,
		host: *host, once: *once, foreground: *foreground, supervised: *supervised, servicePrefix: *servicePrefix,
		remoteStatus: *remoteStatus, skipTerminalSetup: *skipTerminalSetup, allow: *allow, ifNeeded: *ifNeeded,
		endSessions: *endSessions, again: *again, againKept: againKept, projects: projects, applyMode: applyMode, lockMode: lockMode,
	}, nil
}

func runAgentEnroll(cmd *agentCommand, in io.Reader, out io.Writer, version string) error {
	config, server, host, projects := cmd.config, cmd.server, cmd.host, cmd.projects
	if cmd.again {
		for _, name := range []string{"token", "env-file"} {
			if (name == "token" && cmd.token != "") || (name == "env-file" && cmd.tokenFile != "") {
				return errors.New("reet agent enroll --again takes an enrolment code, never a personal token: it exists to leave the token behind. Make a code under Machines, Add a machine")
			}
		}
		if len(cmd.againKept) != 0 {
			return fmt.Errorf("reet agent enroll --again keeps this machine's settings as they are; leave out %s", strings.Join(cmd.againKept, ", "))
		}
		return enrolAgain(config, cmd.code, cmd.servicePrefix, in, out, version)
	}
	if _, err := os.Stat(config); err == nil {
		if cmd.ifNeeded {
			c, err := loadAgentConfig(config)
			if err != nil {
				return err
			}
			if c.Server != strings.TrimRight(server, "/") || !strings.EqualFold(c.Host, host) || len(projects) != 0 {
				return errors.New("existing enrollment is for another site, machine or project selection; inspect reet agent status before reconnecting")
			}
			if cmd.allow {
				c.AllowApply = true
				if err = os.MkdirAll(filepath.Join(c.Home, ".agents", "skills"), 0755); err != nil {
					return err
				}
				if err = editAgentConfig(config, func(s *agentConfig) error { s.AllowApply = true; return nil }); err != nil {
					return err
				}
			}
			fmt.Fprintf(out, "Already enrolled as %s. Reusing this machine's connection.\n", c.Host)
			return nil
		}
		if c, err := loadAgentConfig(config); err == nil {
			return fmt.Errorf("this machine is already connected to %s as %s. Check it with reet agent status. To give it a new credential and keep its settings, run reet agent enroll --again with a new enrolment code (enrolment file %s)", c.Server, c.Host, config)
		}
		return errors.New("configuration already exists; keep it or revoke the enrollment before replacing it")
	}
	if server == "" {
		value, err := clientconfig.ResolveURL("", in, os.Stderr)
		if err != nil {
			return err
		}
		server = value
	}
	if _, err := controllerOrigin(server); err != nil {
		return err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}
	if host == "" {
		host = hostname
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for i, p := range projects {
		if !filepath.IsAbs(p) {
			return errors.New("project paths must be absolute")
		}
		p, err = filepath.EvalSymlinks(p)
		if err != nil {
			return err
		}
		st, e := os.Stat(p)
		if e != nil || !st.IsDir() {
			return errors.New("project directory unavailable")
		}
		projects[i] = p
	}
	cred, err := clientconfig.ResolveEnrolment(cmd.code, cmd.token, cmd.tokenFile, strings.TrimRight(server, "/"), in, os.Stderr)
	if err != nil {
		return err
	}
	c := agentConfig{Server: strings.TrimRight(server, "/"), Token: cred.Code + cred.Token, Host: host, Hostname: hostname, Home: home, Projects: projects, AllowApply: cmd.allow}
	var result struct {
		Agent  store.SyncAgent
		Secret string
	}
	if err = agentRequest(c, "/api/v2/sync/agents", map[string]string{"host": host, "version": version, "commit": buildCommit}, &result, version); err != nil {
		var refused controllerError
		if cred.Code != "" && errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
			return errors.New("the enrolment code was not accepted: it may be mistyped, used already or expired. Make a new one under Machines, Add a machine, and run this again")
		}
		if cred.Token != "" && errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
			return fmt.Errorf("the personal API token from %s was not accepted; enrol with an enrolment code from Machines, Add a machine, instead: %w", cred.Source, err)
		}
		if cred.Code != "" && errors.As(err, &refused) && refused.Status == http.StatusConflict {
			return errors.New(refused.Message)
		}
		return err
	}
	c.ID = result.Agent.ID
	c.Secret = result.Secret
	c.Host = result.Agent.Host
	// A code is spent; a personal token is kept, because a machine
	// enrolled with one keeps needing it, and stops when it is revoked.
	c.Token = cred.Token
	if cred.Token != "" {
		fmt.Fprintln(out, "This machine keeps the personal API token and stops working if it is revoked. To give it its own credential and keep its settings, make an enrolment code under Machines, Add a machine, and run reet agent enroll --again.")
	}
	if err = writePrivate(config, c); err != nil {
		return fmt.Errorf("enrolled but could not save configuration; revoke enrollment in Machines before retrying: %w", err)
	}
	if c.AllowApply {
		if err = os.MkdirAll(filepath.Join(c.Home, ".agents", "skills"), 0755); err != nil {
			return fmt.Errorf("enrolled but could not prepare the shared skills folder: %w", err)
		}
	}
	fmt.Fprintf(out, "Enrolled %s. Private configuration: %s\nRun reet agent run --config %q to report this machine's skills. Remote apply enabled: %t\n", c.Host, config, config, c.AllowApply)
	fmt.Fprint(out, "A new machine starts in Scan only, so no skills change yet. To have it follow your library, choose Follow library on its Skills tab in Machines.")
	if !c.AllowApply {
		fmt.Fprintf(out, " Then run reet agent allow-apply on --config %q here.", config)
	}
	fmt.Fprintln(out)
	if !cmd.skipTerminalSetup {
		OfferTerminalHostSetup(TerminalSetupOptions{Config: config, Version: version}, in, out)
		// A second local opt-in, asked only where the first was given.
		OfferVMHostSetup(config, version, in, out)
	}
	return nil
}

func runAgentStatus(cmd *agentCommand, out io.Writer, version string) error {
	c, err := loadAgentConfig(cmd.config)
	if err != nil {
		return err
	}
	if err = printAgentStatus(cmd.config, out); err != nil {
		return err
	}
	fmt.Fprintf(out, "Locked on this machine: %s\n", onOff(c.Locked))
	if !cmd.remoteStatus {
		return nil
	}
	var a store.SyncAgent
	if err = agentRequest(c, "/api/v2/sync/identity", map[string]string{}, &a, version); err != nil {
		return err
	}
	fmt.Fprintf(out, "Machine: %s\nController: %s\nPaused: %t\nRemote apply enabled: %t\nTerminal access enabled locally: %t\n", a.Host, c.Server, a.Paused, c.AllowApply, c.TerminalEnabled)
	return nil
}

func runAgentMain(cmd *agentCommand, out io.Writer, version string) error {
	c, err := loadAgentConfig(cmd.config)
	if err != nil {
		return err
	}
	if !cmd.once && !cmd.foreground {
		return controlAgent("start", cmd.config, cmd.servicePrefix, out)
	}
	lock, err := filelock.Acquire(cmd.config + ".lock")
	if err != nil {
		return fmt.Errorf("cannot lock agent enrollment: %w", err)
	}
	defer lock.Close()
	if !cmd.once {
		// First of all: a new build that crashes later in its start must
		// already have been counted.
		noteAgentStart(cmd.config)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancelAgent := context.WithCancel(ctx)
	defer cancelAgent()
	state := &agentRuntime{started: time.Now().UnixMilli(), version: version, supervised: cmd.supervised, servicePrefix: cmd.servicePrefix}
	if err := agentsoftware.RecoverManaged(c.Home, agentsoftware.OpenCodeTool); err != nil && !errors.Is(err, agentsoftware.ErrNotManaged) {
		log.Printf("managed software recovery: %v", err)
	}
	if !cmd.once {
		trimOwnAgentLog(cmd.config, c.ID)
		closeControl, err := serveAgentControl(cmd.config, state, cancelAgent)
		if err != nil {
			return err
		}
		defer closeControl()
		if err := notifyAgentReady(); err != nil {
			return err
		}
	}
	if !cmd.once {
		fmt.Fprintf(out, "Agent running in the foreground for %s. Press Ctrl+C to stop.\n", c.Host)
		fmt.Fprintf(out, "Inventory scans repeat every minute; monitoring continues between scans.\nFor a single upload and exit: reet agent run --once --config %q\n", cmd.config)
	}
	if !cmd.once {
		if diskHousekeepingSupported() {
			go watchDiskHousekeeping(ctx, cmd.config, c)
		}
		instance, err := agenthealth.NewInstanceID()
		if err != nil {
			return err
		}
		monitorDone := make(chan struct{})
		defer func() { cancelAgent(); <-monitorDone }()
		go func() {
			defer close(monitorDone)
			if err := agenthealth.RunAgent(ctx, agenthealth.AgentConfig{
				Home: c.Home, DataDir: filepath.Dir(cmd.config),
				TerminalSession:  terminalControl(ctx, cmd.config, c, version),
				LaunchTools:      func() []string { return launchTools(c.Home) },
				StructuredAgents: func() []terminalproto.ACPAgent { return structuredAgents(c.Home) },
				Software:         func() []terminalproto.SoftwareEntry { return softwareInventory(c.Home) },
				GitAvailable:     gitAvailable,
				GHAvailable:      ghAvailable,
				BrowseAllowed:    browseAllowed(cmd.config, c),
				ClipboardAllowed: clipboardAllowed(cmd.config, c),
				UploadsAllowed:   uploadsAllowed(cmd.config, c),
				ModelsAllowed:    modelsAllowed(cmd.config, c),
				YoloAllowed:      yoloAllowed(cmd.config, c),
				TerminalAllowed:  terminalAllowed(cmd.config, c),
				Locked:           lockedNow(cmd.config),
				LockedAt:         lockedSince(cmd.config),
				VMHost:           vmHostReport(cmd.config),
				ProjectWork:      projectWorkWired,
				OnConnection:     state.connected.Store,
				OnError:          func(message string) { state.note(&state.privateError, message) },
				ServerURL:        c.Server, Token: c.Token, AgentID: c.ID, Secret: c.Secret,
				Version: version, InstanceID: instance,
				TerminalEnabled: c.TerminalEnabled, TerminalReadiness: terminalReadiness(cmd.config, c.ID, c.TerminalEnabled),
				Consent: func() (bool, terminalproto.Readiness, error) {
					current, err := loadAgentConfig(cmd.config)
					if err != nil {
						return false, terminalproto.Unsupported, err
					}
					same := current.ID == c.ID && current.Secret == c.Secret && current.Server == c.Server
					if !same {
						return false, terminalproto.DisabledLocally, errors.New("local enrollment changed; restart the agent")
					}
					return current.TerminalEnabled, terminalReadiness(cmd.config, current.ID, current.TerminalEnabled), nil
				},
			}); err != nil {
				log.Printf("private monitoring: %v", err)
			}
		}()
	}
	lastScan := time.Time{}
	announcedWaiting := false
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	follower := &moveFollower{pending: c.MovingTo}
	departure := &departureReport{}
	waiting := &movedEcho{}
	for {
		departure.report(ctx, cmd.config, version)
		err = agentCycle(ctx, c, cmd.config, out, version, &lastScan, !cmd.once)
		if err != nil && follower.follow(ctx, err, c, cmd.config, out, version) {
			if cmd.once {
				// A single run has nothing else holding the old address, so
				// it carries on against the new one.
				if c, err = loadAgentConfig(cmd.config); err != nil {
					return err
				}
				return agentCycle(ctx, c, cmd.config, out, version, &lastScan, false)
			}
			// The monitoring connection and every setting read at start hold
			// the old address, so the process starts again from the file.
			if err := followRestartFn(); err != nil {
				fmt.Fprintf(out, "The new address was saved, but the agent could not restart itself (%v); run reet agent restart\n", err)
				state.note(&state.cycleError, "the controller moved and the new address is saved; run reet agent restart")
				return fmt.Errorf("the controller moved and the new address is saved, but the agent could not restart itself: %w", err)
			}
			return nil
		}
		if err != nil {
			if cmd.once {
				return err
			}
			if waiting.worthSaying(err) {
				fmt.Fprintf(out, "Agent: %v\n", err)
			}
			state.note(&state.cycleError, err.Error())
		} else if !cmd.once && !announcedWaiting {
			fmt.Fprintln(out, "Agent cycle complete. Still running: waiting for updates and the next inventory scan.")
			announcedWaiting = true
		}
		if err == nil {
			follower.settled(cmd.config, c, out)
			waiting.worthSaying(nil)
			state.lastCycle.Store(time.Now().UnixMilli())
			state.note(&state.cycleError, "")
		}
		if cmd.once {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// scanEcho remembers what the periodic scan last printed for each folder.
type scanEcho struct {
	mu   sync.Mutex
	last map[string]string
}

// periodicScans belongs to the one agent loop a process runs.
var periodicScans = &scanEcho{}

// changed reports whether text differs from what was last printed for scope,
// and remembers it.
func (e *scanEcho) changed(scope, text string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if previous, ok := e.last[scope]; ok && previous == text {
		return false
	}
	if e.last == nil {
		e.last = map[string]string{}
	}
	e.last[scope] = text
	return true
}

// controllerError is a refusal or failure the controller answered with. The
// status separates a permanent refusal from a server that is restarting.
type controllerError struct {
	Status  int
	Message string
	// Code and MovedTo are set by a fenced controller: the code names the
	// refusal and the address is where its owner said it went.
	Code    string
	MovedTo string
}

func (e controllerError) Error() string {
	return fmt.Sprintf("controller %d %s: %s", e.Status, http.StatusText(e.Status), e.Message)
}

// Unwrap exposes a 401 or 403 as the shared clientconfig.AuthError, so the
// token-replacement flow recognises a rejected token from any agent request.
func (e controllerError) Unwrap() error { return clientconfig.NewAuthError(e.Status, e.Message) }

// permanentAgentError reports a controller refusal that will not change by
// resending the same request.
func permanentAgentError(err error) bool {
	var refusal controllerError
	if !errors.As(err, &refusal) {
		return false
	}
	switch refusal.Status {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
		return true
	}
	return false
}

type agentResult struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

func agentCycle(ctx context.Context, c agentConfig, config string, out io.Writer, version string, lastScan *time.Time, allowRestart bool) error {
	// A completed result is durable before acknowledgment. Reconnect resends the
	// result, never the filesystem operation.
	if b, err := os.ReadFile(config + ".result"); err == nil {
		var result agentResult
		if err = json.Unmarshal(b, &result); err != nil {
			return err
		}
		if err = agentRequestContext(ctx, c, "/api/v2/sync/result", result, nil, version); err != nil {
			// A controller that has already closed this job will never take the
			// result, so drop it instead of blocking every later cycle on it.
			if permanentAgentError(err) {
				_ = os.Remove(config + ".result")
			}
			return err
		}
		if err = os.Remove(config + ".result"); err != nil {
			return err
		}
	}
	// A re-exec into a new build leaves a marker: prove the new build can reach
	// the controller, or put the previous one back.
	if _, err := checkPendingUpdate(c, config, version); err != nil {
		return err
	}
	// The lock is read fresh each cycle, as allow-apply is, so it holds
	// from the next cycle without restarting the agent.
	c.Locked = lockedNow(config)()
	handled, err := processRemoteImport(ctx, c, version)
	if handled {
		// A step that went through does not end the cycle: the poll below is
		// how the machine keeps its library's skills. Only a failed one does.
		// The step is done and the controller has moved on from it, so the
		// poll cannot run it a second time; this cycle polls once.
		if err != nil {
			return err
		}
	} else {
		// A controller that has moved refuses every request that follows too,
		// so the cycle ends here with the one reason.
		if _, moved := movedTo(err); moved {
			return err
		}
		if err != nil {
			fmt.Fprintln(out, "Skill import channel unavailable; continuing inventory and sync work.")
		}
	}
	// The controller sends the skills this machine should have only when they
	// differ from the version it last received; the copy kept then is what
	// every later cycle puts back on disk.
	cached := readDesiredSkills(config, c)
	skillsVersion := ""
	if cached != nil {
		skillsVersion = cached.Version
	}
	var reply struct {
		Agent   store.SyncAgent
		Job     *store.SyncJob
		Desired *store.DesiredState
		CoreAdd string
		// Retry names skills someone asked to have tried again now: their
		// waits end this cycle. The controller sends each request once.
		Retry []string
		// RemoveCopies are copies in agents' own folders someone asked to
		// remove. Each is compared with the library's copy first.
		RemoveCopies []store.OwnCopyRemoval
		// ForceRemoveCopies are copies the person chose to remove anyway.
		ForceRemoveCopies []store.OwnCopyRemoval
		// ReadCopies are copies the person asked to compare with the library.
		ReadCopies []store.OwnCopyReadRequest
	}
	if err := agentRequestContext(ctx, c, "/api/v2/sync/poll", map[string]string{"skillsVersion": skillsVersion}, &reply, version); err != nil {
		return err
	}
	c.Host = reply.Agent.Host
	if reply.Agent.Paused {
		return nil
	}
	// Only a controller on this agent's skills protocol keeps this machine's
	// skills. One on another (rolled back, say) gets no skill work from it,
	// and a desired state kept from before is left unused, not deleted.
	var skillErr error
	if reply.Agent.SkillsProtocol == store.CurrentSkillsProtocol {
		skillErr = reconcileAgentSkills(ctx, c, config, reply.Desired, cached, reply.Retry, reply.RemoveCopies, reply.ForceRemoveCopies, reply.ReadCopies, version, time.Now(), out)
	}
	if supportsCoreAdd() {
		skillErr = errors.Join(skillErr, processCoreAdd(ctx, c, config, version, reply.CoreAdd))
	}
	// The long-running agent scans every minute; its log gets a folder's
	// findings only when they differ from what was last printed for it.
	scanAll := func(periodic bool) error {
		dirs := append([]string{c.Home}, c.Projects...)
		var failures []error
		for _, dir := range dirs {
			var found bytes.Buffer
			if err := runVersionAt(dir, []string{"--server", c.Server, "--token", c.Token, "--env", c.Host, "--prune"}, &found, version, &c); err != nil {
				failures = append(failures, err)
			}
			if !periodic || periodicScans.changed(dir, found.String()) {
				_, _ = out.Write(found.Bytes())
			}
		}
		if err := errors.Join(failures...); err != nil {
			return err
		}
		return reportContentObservations(ctx, c, version)
	}
	if reply.Job == nil {
		if time.Since(*lastScan) >= time.Minute {
			*lastScan = time.Now()
			return errors.Join(skillErr, scanAll(allowRestart))
		}
		return skillErr
	}
	if skillErr != nil {
		// A claimed job still runs; the skills report is sent again next cycle.
		fmt.Fprintln(out, "Skills:", skillErr)
	}
	// The controller sends this machine one kind of job: a binary update.
	// Skills arrive with the desired state above.
	j := reply.Job
	result := agentResult{ID: j.ID, Status: "succeeded"}
	var operationErr error
	restartPath := ""
	switch j.Kind {
	case "update":
		if c.Locked {
			// Updating runs code the controller chose; a locked machine refuses.
			operationErr = errors.New(terminalproto.LockedSentence)
		} else if !allowRestart {
			operationErr = errors.New("updating reet requires the long-running background or service agent")
		} else {
			report := func(stage, detail string) { reportAgentStage(c, j.ID, stage, detail, version) }
			result.Message, restartPath, operationErr = updateAgentBinary(ctx, config, j.ID, j.Revision, version, report)
		}
	default:
		operationErr = fmt.Errorf("this agent no longer runs %q jobs; update the controller to match this agent", j.Kind)
	}
	if operationErr != nil {
		result.Status = "failed"
		result.Message = operationErr.Error()
	}
	if restartPath != "" {
		// The pending marker is the durable state now: the new process proves
		// itself and sends the result. If exec fails here, put the old binary
		// back and report the failure from this process instead.
		if err := restartAgent(restartPath); err != nil {
			undoPendingUpdate(config, restartPath)
			result.Status = "failed"
			result.Message = "The new binary was installed but the agent could not restart; the previous binary is in place. " + err.Error()
		} else {
			return nil
		}
	}
	if err := writePrivate(config+".result", result); err != nil {
		return err
	}
	if err := agentRequestContext(ctx, c, "/api/v2/sync/result", result, nil, version); err != nil {
		return err
	}
	return os.Remove(config + ".result")
}
