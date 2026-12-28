package scan

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var rootUser = func() bool { return os.Geteuid() == 0 }

// RunTerminalBrowse runs reet terminal browse on|off|status: the machine's
// local folder-browse switch, the same as reet agent terminal browse.
func RunTerminalBrowse(args []string, out io.Writer) error {
	return runAgentTerminalInput(append([]string{"browse"}, args...), os.Stdin, out, "")
}

// RunTerminalClipboard runs reet terminal clipboard on|off|status: the
// machine's local switch for forwarding an agent's OSC 52 writes to the
// browser, the same as reet agent terminal clipboard.
func RunTerminalClipboard(args []string, out io.Writer) error {
	return runAgentTerminalInput(append([]string{"clipboard"}, args...), os.Stdin, out, "")
}

// RunTerminalUploads runs reet terminal uploads on|off|status: the machine's
// local image-upload switch, the same as reet agent terminal uploads.
func RunTerminalUploads(args []string, out io.Writer) error {
	return runAgentTerminalInput(append([]string{"uploads"}, args...), os.Stdin, out, "")
}

// RunTerminalModels runs reet terminal models on|off|status: the machine's
// local switch for reading an agent's model list, the same as reet agent
// terminal models.
func RunTerminalModels(args []string, out io.Writer) error {
	return runAgentTerminalInput(append([]string{"models"}, args...), os.Stdin, out, "")
}

// RunTerminalYolo runs reet terminal yolo on|off|status: the machine's local
// switch for YOLO sessions, the same as reet agent terminal yolo.
func RunTerminalYolo(args []string, out io.Writer) error {
	return runAgentTerminalInput(append([]string{"yolo"}, args...), os.Stdin, out, "")
}

func runAgentTerminal(args []string, out io.Writer) error {
	return runAgentTerminalInput(args, os.Stdin, out, "")
}
func runAgentTerminalInput(args []string, in io.Reader, out io.Writer, version string) error {
	if len(args) == 0 {
		return errors.New("usage: " + agentTerminalUsage)
	}
	action := args[0]
	// browse, clipboard, uploads, models and yolo take their own word: on,
	// off or status.
	sub := ""
	hasSubcommand := action == "browse" || action == "clipboard" || action == "uploads" ||
		action == "models" || action == "yolo"
	if hasSubcommand {
		usage := terminalBrowseUsage
		switch action {
		case "clipboard":
			usage = terminalClipboardUsage
		case "uploads":
			usage = terminalUploadUsage
		case "models":
			usage = terminalModelsUsage
		case "yolo":
			usage = terminalYoloUsage
		}
		for _, arg := range args[1:] {
			help := arg == "-h" || arg == "--help" || arg == "-help"
			if help {
				switch action {
				case "browse":
					fmt.Fprintln(out, usage+"\nAllow or refuse folder browsing from reet on this enrolled machine (on by default).\nBrowsing also needs terminal access on (reet agent terminal enable).")
				case "clipboard":
					fmt.Fprintln(out, usage+"\nAllow or refuse forwarding an agent's clipboard writes (OSC 52) from this machine to the attached browser (on by default).\nForwarding also needs terminal access on (reet agent terminal enable).")
				case "models":
					fmt.Fprintln(out, usage+"\nAllow or refuse reading the model list an agent on this machine reports (on by default).\nListing also needs terminal access on (reet agent terminal enable).")
				case "yolo":
					fmt.Fprintln(out, usage+"\nAllow or refuse sessions where the agent skips its own approval prompts (on by default).\nYOLO also needs terminal access on (reet agent terminal enable), the account setting and a confirmation for each session.")
				default:
					fmt.Fprintln(out, usage+"\nAllow or refuse storing images a controller uploads in a private folder for each session on this machine (on by default).\nUploads also need terminal access on (reet agent terminal enable).")
				}
				return nil
			}
		}
		valid := len(args) >= 2 && (args[1] == "on" || args[1] == "off" || args[1] == "status")
		if !valid {
			return errors.New("usage: " + usage)
		}
		sub, args = args[1], args[1:]
	}
	fs := flag.NewFlagSet("agent terminal "+action, flag.ContinueOnError)
	fs.SetOutput(out)
	config := fs.String("config", agentConfigPath(), "private machine enrollment file")
	session := fs.String("session", "", "local terminal session name")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	absolute, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	*config = absolute
	if action == "setup" {
		if !clientconfig.Interactive(in) {
			return errors.New("terminal setup needs an interactive terminal; run reet agent terminal setup from your shell. For automation, use explicit terminal enable and service install commands")
		}
		if err := SetupTerminalHost(TerminalSetupOptions{Config: *config, Version: version, Ask: func(label, current string) (string, error) { return clientconfig.Ask(in, out, label, current) }}, in, out); err != nil {
			return err
		}
		// A second local opt-in, asked only where the first was given.
		OfferVMHostSetup(*config, version, in, out)
		return nil
	}
	c, err := loadAgentConfig(*config)
	if err != nil {
		return err
	}
	layout, err := terminalhost.NewEnrollmentLayout(*config, c.ID)
	if err != nil {
		return err
	}
	switch action {
	case "enable":
		if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			return errors.New("terminal access is supported on Linux and macOS hosts")
		}
		tmux, err := terminalhost.FindTmux(context.Background())
		if err != nil {
			return err
		}
		if err := terminalhost.Ensure(layout); err != nil {
			return err
		}
		c.TerminalEnabled = true
		if err := editAgentConfig(*config, func(s *agentConfig) error { s.TerminalEnabled = c.TerminalEnabled; return nil }); err != nil {
			return err
		}
		fmt.Fprintf(out, "Terminal access enabled locally for %s.\n", c.Host)
		if rootUser() {
			fmt.Fprintln(out, "Remote shells run as root, the user owning this enrollment.")
		}
		fmt.Fprintf(out, "tmux: %s (%s)\nPrivate socket: %s\n", tmux.Path, tmux.Version, layout.Socket)
		fmt.Fprintf(out, "Install or refresh the independent services with: reet agent service install --config %q\n", *config)
		return nil
	case "disable":
		c.TerminalEnabled = false
		if err := editAgentConfig(*config, func(s *agentConfig) error { s.TerminalEnabled = c.TerminalEnabled; return nil }); err != nil {
			return err
		}
		fmt.Fprintf(out, "Remote terminal access disabled for %s. Local tmux sessions continue; list or end them with reet agent terminal sessions or end.\n", c.Host)
		return nil
	case "status":
		readiness := terminalhost.Readiness(context.Background(), layout, c.TerminalEnabled)
		fmt.Fprintf(out, "Machine: %s\nTerminal access: %t\nReadiness: %s\nFolder browse: %s\nClipboard: %s\nUploads: %s\nModels: %s\nYOLO: %s\n", c.Host, c.TerminalEnabled, readiness, browseState(c), clipboardState(c), uploadsState(c), modelsState(c), yoloState(c))
		if tmux, err := terminalhost.FindTmux(context.Background()); err == nil {
			fmt.Fprintf(out, "tmux: %s (%s)\n", tmux.Path, tmux.Version)
		} else {
			fmt.Fprintf(out, "tmux: %v\n", err)
		}
		fmt.Fprintf(out, "Private socket: %s\n", layout.Socket)
		if plan, err := servicePlan(*config, layout, true); err == nil {
			status := terminalhost.ReadStatus(context.Background(), plan)
			fmt.Fprintf(out, "Services installed: %t\nServices active: %t\n", status.Installed, status.Active)
		}
		return nil
	case "sessions":
		tmux, err := terminalhost.FindTmux(context.Background())
		if err != nil {
			return err
		}
		sessions, err := terminalhost.Sessions(context.Background(), tmux, layout)
		if errors.Is(err, terminalhost.ErrNotRunning) {
			fmt.Fprintln(out, "Terminal service is not running; no local sessions.")
			return nil
		}
		if err != nil {
			return err
		}
		if len(sessions) == 0 {
			fmt.Fprintln(out, "No local terminal sessions.")
			return nil
		}
		for _, item := range sessions {
			attached := ""
			if item.Attached {
				attached = " attached"
			}
			fmt.Fprintf(out, "%s  %s  %d window(s)%s\n", item.Name, time.UnixMilli(item.Created).Format(time.RFC3339), item.Windows, attached)
		}
		return nil
	case "end":
		if *session == "" {
			return errors.New("agent terminal end requires --session NAME")
		}
		tmux, err := terminalhost.FindTmux(context.Background())
		if err != nil {
			return err
		}
		if err := terminalhost.EndSession(context.Background(), tmux, layout, *session); err != nil {
			return err
		}
		fmt.Fprintf(out, "Ended local terminal session %s.\n", *session)
		return nil
	case "browse":
		switch sub {
		case "on", "off":
			c.BrowseOff = sub == "off"
			if err := editAgentConfig(*config, func(s *agentConfig) error { s.BrowseOff = c.BrowseOff; return nil }); err != nil {
				return err
			}
			switch {
			case c.BrowseOff:
				fmt.Fprintf(out, "Folder browse off for %s. reet can no longer list this machine's folders; a folder can still be typed.\n", c.Host)
			case !c.TerminalEnabled:
				fmt.Fprintf(out, "Folder browse on for %s, but terminal access is off on this machine, so reet still cannot list its folders. Turn terminal access on with: reet agent terminal enable\n", c.Host)
			default:
				fmt.Fprintf(out, "Folder browse on for %s. reet can list the folders in your home folder; file names never leave this machine.\n", c.Host)
			}
		default:
			fmt.Fprintf(out, "Folder browse: %s\n", browseState(c))
		}
		return nil
	case "clipboard":
		switch sub {
		case "on", "off":
			c.ClipboardOff = sub == "off"
			if err := editAgentConfig(*config, func(s *agentConfig) error { s.ClipboardOff = c.ClipboardOff; return nil }); err != nil {
				return err
			}
			switch {
			case c.ClipboardOff:
				fmt.Fprintf(out, "Clipboard off for %s. reet can no longer forward an agent's copies from this machine to the browser.\n", c.Host)
			case !c.TerminalEnabled:
				fmt.Fprintf(out, "Clipboard on for %s, but terminal access is off on this machine, so reet still cannot forward copies. Turn terminal access on with: reet agent terminal enable\n", c.Host)
			default:
				fmt.Fprintf(out, "Clipboard on for %s. reet can forward an agent's copies from this machine to the attached browser; the browser still decides whether to accept them.\n", c.Host)
			}
		default:
			fmt.Fprintf(out, "Clipboard: %s\n", clipboardState(c))
		}
		return nil
	case "uploads":
		switch sub {
		case "on", "off":
			c.UploadsOff = sub == "off"
			if err := editAgentConfig(*config, func(s *agentConfig) error { s.UploadsOff = c.UploadsOff; return nil }); err != nil {
				return err
			}
			switch {
			case c.UploadsOff:
				fmt.Fprintf(out, "Image uploads off for %s. reet can no longer store images a controller uploads for this machine's sessions.\n", c.Host)
			case !c.TerminalEnabled:
				fmt.Fprintf(out, "Image uploads on for %s, but terminal access is off on this machine, so reet still cannot accept images. Turn terminal access on with: reet agent terminal enable\n", c.Host)
			default:
				fmt.Fprintf(out, "Image uploads on for %s. reet stores images a controller uploads in a private folder for each session.\n", c.Host)
			}
		default:
			fmt.Fprintf(out, "Uploads: %s\n", uploadsState(c))
		}
		return nil
	case "models":
		switch sub {
		case "on", "off":
			c.ModelsOff = sub == "off"
			if err := editAgentConfig(*config, func(s *agentConfig) error { s.ModelsOff = c.ModelsOff; return nil }); err != nil {
				return err
			}
			switch {
			case c.ModelsOff:
				fmt.Fprintf(out, "Models off for %s. reet can no longer read the model list this machine's agents report.\n", c.Host)
			case !c.TerminalEnabled:
				fmt.Fprintf(out, "Models on for %s, but terminal access is off on this machine, so reet still cannot read its model list. Turn terminal access on with: reet agent terminal enable\n", c.Host)
			default:
				fmt.Fprintf(out, "Models on for %s. reet can read the model list this machine's OpenCode reports; only model names leave this machine.\n", c.Host)
			}
		default:
			fmt.Fprintf(out, "Models: %s\n", modelsState(c))
		}
		return nil
	case "yolo":
		switch sub {
		case "on", "off":
			c.YoloOff = sub == "off"
			if err := editAgentConfig(*config, func(s *agentConfig) error { s.YoloOff = c.YoloOff; return nil }); err != nil {
				return err
			}
			switch {
			case c.YoloOff:
				fmt.Fprintf(out, "YOLO off for %s. reet will not start sessions where the agent skips its own approval prompts.\n", c.Host)
			case !c.TerminalEnabled:
				fmt.Fprintf(out, "YOLO on for %s, but terminal access is off on this machine, so reet cannot start any session. Turn terminal access on with: reet agent terminal enable\n", c.Host)
			default:
				fmt.Fprintf(out, "YOLO on for %s. A person must still allow it for the account and confirm it for each session.\n", c.Host)
			}
		default:
			fmt.Fprintf(out, "YOLO: %s\n", yoloState(c))
		}
		return nil
	default:
		return errors.New("unknown terminal action; use enable, disable, status, sessions, end, browse, clipboard, uploads, models or yolo")
	}
}

// The usage lines of reet agent terminal and reet agent service.
const (
	agentTerminalUsage = "reet agent terminal setup|enable|disable|status|sessions|end|browse|clipboard|uploads|models|yolo [--config PATH]"
	agentServiceUsage  = "reet agent service install|status|uninstall [--config PATH]"
)

// terminalBrowseUsage is the usage line of the folder-browse switch.
const terminalBrowseUsage = "reet terminal browse on|off|status [--config PATH]"

// terminalClipboardUsage is the usage line of the clipboard switch.
const terminalClipboardUsage = "reet terminal clipboard on|off|status [--config PATH]"

// terminalUploadUsage is the usage line of the image-upload switch.
const terminalUploadUsage = "reet terminal uploads on|off|status [--config PATH]"

// terminalModelsUsage is the usage line of the model-listing switch.
const terminalModelsUsage = "reet terminal models on|off|status [--config PATH]"

// terminalYoloUsage is the usage line of the YOLO switch.
const terminalYoloUsage = "reet terminal yolo on|off|status [--config PATH]"

// browseState is the switch as status shows it: on or off, and whether
// browsing is unavailable anyway because terminal access is off.
func browseState(c agentConfig) string {
	if !c.BrowseOff && !c.TerminalEnabled {
		return "on (unavailable while terminal access is off)"
	}
	return onOff(!c.BrowseOff)
}

// clipboardState is the switch as status shows it: on or off, and whether
// forwarding is unavailable anyway because terminal access is off.
func clipboardState(c agentConfig) string {
	if !c.ClipboardOff && !c.TerminalEnabled {
		return "on (unavailable while terminal access is off)"
	}
	return onOff(!c.ClipboardOff)
}

// uploadsState is the switch as status shows it: on or off, and whether uploads
// are unavailable anyway because terminal access is off.
func uploadsState(c agentConfig) string {
	if !c.UploadsOff && !c.TerminalEnabled {
		return "on (unavailable while terminal access is off)"
	}
	return onOff(!c.UploadsOff)
}

// modelsState is the switch as status shows it: on or off, and whether
// listing is unavailable anyway because terminal access is off.
func modelsState(c agentConfig) string {
	if !c.ModelsOff && !c.TerminalEnabled {
		return "on (unavailable while terminal access is off)"
	}
	return onOff(!c.ModelsOff)
}

func yoloState(c agentConfig) string {
	if !c.YoloOff && !c.TerminalEnabled {
		return "on (unavailable while terminal access is off)"
	}
	return onOff(!c.YoloOff)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func runAgentService(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: " + agentServiceUsage)
	}
	action := args[0]
	fs := flag.NewFlagSet("agent service "+action, flag.ContinueOnError)
	fs.SetOutput(out)
	config := fs.String("config", agentConfigPath(), "private machine enrollment file")
	prefix := fs.String("service-prefix", "reet", "native service name prefix")
	syncOnly := fs.Bool("sync-only", false, "install only monitoring and skill sync, without tmux or terminal services")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *syncOnly && action != "install" {
		return errors.New("--sync-only is an install option; use reet agent status to inspect the sync agent")
	}
	absolute, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	c, err := loadAgentConfig(absolute)
	if err != nil {
		return err
	}
	layout, err := terminalhost.NewEnrollmentLayout(absolute, c.ID)
	if err != nil {
		return err
	}
	plan, err := terminalhost.PlanServices(context.Background(), terminalhost.ServiceOptions{Prefix: *prefix, ConfigPath: absolute, Layout: layout, AllowMissingTmux: action != "install" || *syncOnly})
	if err != nil {
		return err
	}
	switch action {
	case "install":
		if *syncOnly {
			return installSyncAgentService(plan, out)
		}
		if err := installAgentServices(plan, out); err != nil {
			return err
		}
		fmt.Fprintf(out, "Installed %s and %s.\n", plan.AgentName, plan.TerminalName)
		fmt.Fprintln(out, terminalhost.LingerGuidance(context.Background()))
		fmt.Fprintln(out, "A running terminal service is preserved during refresh. New tmux settings take effect after you explicitly restart it locally.")
		warnTerminalPrivileges(plan, out)
		return nil
	case "status":
		status := terminalhost.ReadStatus(context.Background(), plan)
		fmt.Fprintf(out, "Agent unit: %s\nTerminal unit: %s\nInstalled: %t\nActive: %t\n", plan.AgentPath, plan.TerminalPath, status.Installed, status.Active)
		warnTerminalPrivileges(plan, out)
		if !status.ManagerAvailable {
			fmt.Fprintln(out, "Service manager unavailable or user services are not enabled on this host.")
		}
		return nil
	case "uninstall":
		fmt.Fprintln(out, "Stopping the terminal service ends running local tmux sessions.")
		if err := terminalhost.Uninstall(context.Background(), plan); err != nil {
			return err
		}
		fmt.Fprintln(out, "Removed the agent and terminal services. Local terminal state and consent were left in place.")
		return nil
	default:
		return errors.New("unknown service action; use install, status or uninstall")
	}
}

func servicePlan(configPath string, layout terminalhost.Layout, allowMissingTmux bool) (terminalhost.ServicePlan, error) {
	return terminalhost.PlanServices(context.Background(), terminalhost.ServiceOptions{
		Prefix: "reet", Binary: "", ConfigPath: configPath, Layout: layout, AllowMissingTmux: allowMissingTmux,
	})
}

func terminalReadiness(configPath, agentID string, enabled bool) terminalproto.Readiness {
	layout, err := terminalhost.NewEnrollmentLayout(configPath, agentID)
	if err != nil {
		return terminalproto.SupervisorUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return terminalhost.Readiness(ctx, layout, enabled)
}

func warnTerminalPrivileges(plan terminalhost.ServicePlan, out io.Writer) {
	restricted, err := terminalhost.TerminalNoNewPrivileges(context.Background(), plan)
	if err == nil && restricted {
		fmt.Fprintln(out, "Existing terminal server has NoNewPrivileges set; sudo cannot elevate in its shells.")
		fmt.Fprintln(out, "Refreshing units preserves that server and cannot clear the flag. Finish its terminal work, then plan a local terminal-service restart from a normal SSH/login shell. Restarting the terminal service ends its sessions and jobs.")
	}
}
