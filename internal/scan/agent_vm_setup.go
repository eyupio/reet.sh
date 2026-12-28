package scan

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/quote"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// vmInteractive is whether answers can be typed, and vmOS this system; tests
// replace both.
var (
	vmInteractive = clientconfig.Interactive
	vmOS          = runtime.GOOS
)

// vmByHand is the set-up as the commands it runs, for where nothing can be asked.
const vmByHand = "reet agent vm on, then reet agent vm prepare --agent claude, then reet agent vm signin set NAME for each key or token a VM is handed"

// vmSetupCommand is the set-up as it is run again for this enrolment.
func vmSetupCommand(config string) string {
	if config == agentConfigPath() {
		return "reet agent vm setup"
	}
	return "reet agent vm setup --config " + quote.Shell(config)
}

// vmConfirm asks a yes or no question until it has one of them; Enter is def.
func vmConfirm(in io.Reader, out io.Writer, label, def string) (bool, error) {
	for {
		answer, err := clientconfig.Ask(in, out, label+" (yes/no)", def)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Fprintln(out, "Choose yes or no.")
	}
}

// runVMSetup is reet agent vm setup: what on, prepare and signin do, asked a
// step at a time. With --offer it first asks whether to, as an install does.
func runVMSetup(args []string, in io.Reader, out io.Writer, version string) error {
	f := flag.NewFlagSet("agent vm setup", flag.ContinueOnError)
	f.SetOutput(out)
	config := f.String("config", agentConfigPath(), "private machine enrolment file")
	prefix := f.String("service-prefix", "reet", "native service name prefix, to restart the agent under it")
	offer := f.Bool("offer", false, "ask first whether to set VMs up, and say nothing where they cannot be")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return errors.New("usage: reet agent vm setup [--offer] [--config PATH] [--service-prefix NAME]")
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	if *offer {
		OfferVMHostSetup(path, version, in, out)
		return nil
	}
	return vmSetup(path, version, *prefix, false, in, out)
}

// OfferVMHostSetup asks, where a machine was just connected, whether it should
// run sessions in VMs too. It keeps a completed enrolment whatever the answer,
// and says nothing where VMs cannot be or are on already. Enter is no, and
// automation is never asked: it never gains VM hosting.
func OfferVMHostSetup(config, version string, in io.Reader, out io.Writer) {
	config, err := filepath.Abs(config)
	if vmOS != "linux" || err != nil {
		return
	}
	c, err := loadAgentConfig(config)
	if err != nil || !c.TerminalEnabled || (c.VMs != nil && c.VMs.On) {
		return
	}
	resume := vmSetupCommand(config)
	if !vmInteractive(in) {
		fmt.Fprintf(out, "Running agent sessions in VMs is a separate local opt-in. Run %s in your terminal to turn it on for this machine.\n", resume)
		return
	}
	fmt.Fprintln(out, "\nSessions in VMs · your machine, your consent.")
	yes, err := vmConfirm(in, out, "Also let reet run agent sessions in VMs on "+c.Host+"? Each VM is a throwaway copy of a template and sees nothing else on this machine.", "no")
	if err == nil && !yes {
		fmt.Fprintf(out, "VMs stay off. Turn them on later with %s.\n", resume)
		return
	}
	if err == nil {
		err = vmSetup(config, version, "reet", true, in, out)
	}
	if err != nil {
		fmt.Fprintf(out, "VM set-up paused: %v\nResume with: %s\n", err, resume)
	}
}

// vmSetup walks the five steps. consented is a yes already given to turning
// VMs on. Each step that is done already says so and asks nothing.
func vmSetup(config, version, prefix string, consented bool, in io.Reader, out io.Writer) error {
	c, err := loadAgentConfig(config)
	if err != nil {
		return err
	}
	h, err := vmHostFor(c)
	if err != nil {
		return err
	}
	again := vmSetupCommand(config)
	if !vmInteractive(in) {
		return errors.New("VM set-up asks its questions in a terminal; run " + again + " from your shell. For automation: " + vmByHand + ".")
	}
	ask := func(label, def string) (bool, error) {
		yes, err := vmConfirm(in, out, "  "+label, def)
		if err != nil {
			return false, fmt.Errorf("%w. What was answered is kept; run %s to carry on", err, again)
		}
		return yes, nil
	}
	run := func(args ...string) error { return agentVM(append(args, "--config", config), out, version, false) }
	step := func(n int, title string) { fmt.Fprintf(out, "\n%d of 5  %s\n", n, title) }
	fmt.Fprintf(out, "reet · run agent sessions in VMs on %s\n", c.Host)

	if c.Token != "" {
		fmt.Fprintln(out, "\n  ! This machine is enrolled with a personal token. A VM needs the machine's own credential, so it has to be enrolled again.")
		fmt.Fprintf(out, "  Open %s, choose Machines, Add a machine, and copy the enrolment code it shows. Nothing else about this machine changes.\n", c.Server)
		yes, err := ask("Enrol this machine again now?", "yes")
		if err != nil {
			return err
		}
		if !yes {
			return errors.New("VMs need this machine enrolled again. Run " + again + " when you have a code")
		}
		if err := enrolAgain(config, "", prefix, in, out, version); err != nil {
			return fmt.Errorf("%w. Run %s to try again", err, again)
		}
		if c, err = loadAgentConfig(config); err != nil {
			return err
		}
	}

	step(1, "This machine")
	missing := vmCheck(h, c, false)
	if !c.TerminalEnabled {
		missing = append(missing, vmNoTerminal)
	}
	if len(missing) > 0 {
		programs := false
		for _, line := range missing {
			fmt.Fprintln(out, "  ✕ "+line)
			programs = programs || strings.HasSuffix(line, " is not installed.")
		}
		if programs {
			fmt.Fprintln(out, "  On Debian or Ubuntu: sudo apt-get install qemu-system-x86 qemu-utils passt")
		}
		return errors.New("This machine cannot run VMs yet. Fix what is listed, then run " + again + " again.")
	}
	fmt.Fprintln(out, "  ✓ It can run VMs: Linux with KVM, qemu and passt, and terminal access on")

	step(2, "Turn VMs on")
	if c.VMs == nil || !c.VMs.On {
		if !consented {
			yes, err := ask("Let reet start VMs on "+c.Host+" when you ask for one in reet?", "yes")
			if err != nil {
				return err
			}
			if !yes {
				fmt.Fprintln(out, "VMs stay off. Nothing was changed.")
				return nil
			}
		}
		if err := vmSetOn(config, true); err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "  ✓ VMs are on")

	step(3, "The template")
	build, agent := false, ""
	if c.VMs != nil {
		agent = c.VMs.TemplateAgent
	}
	// Claude Code, and every other agent this machine has that reet can install.
	want := vmInOrder(append(vmMachineAgents(), "claude"))
	names := vmAgentNames(want)
	lacks := vmMissingAgents(c.VMs, want)
	info, statErr := os.Stat(h.Template())
	switch {
	case statErr != nil:
		fmt.Fprintln(out, "  Every VM starts as a copy of it. Building it downloads an image and takes several minutes.")
		build, err = ask("Build it now, with "+names+" in it?", "yes")
	case agent != "" && len(lacks) == 0:
		fmt.Fprintf(out, "  ✓ Made %s, with %s in it\n", info.ModTime().Local().Format("2006-01-02 15:04"), vmAgentNames(vmTemplateAgents(c.VMs)))
	default:
		known := "It was made before reet kept which agents are in one."
		if agent != "" {
			known = "It lacks " + vmAgentNames(lacks) + "."
		}
		fmt.Fprintf(out, "  ! Made %s. %s\n", info.ModTime().Local().Format("2006-01-02 15:04"), known)
		build, err = ask("Build it again, with "+names+" in it? It takes several minutes.", "no")
	}
	if err != nil {
		return err
	}
	if build {
		args := []string{"prepare"}
		for _, a := range want {
			args = append(args, "--agent", a)
		}
		if err := run(args...); err != nil {
			return fmt.Errorf("%w. What was answered is kept; run %s to carry on", err, again)
		}
		agent = "claude"
	}

	step(4, "Sign-ins handed to each VM")
	if c, err = loadAgentConfig(config); err != nil {
		return err
	}
	_, handed := c.VMs.signIns()
	has := func(name string) bool { _, ok := handed[name]; return ok }
	agents := vmTemplateAgents(c.VMs)
	signIns := []struct{ name, also, question string }{
		{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "Hand each VM an Anthropic API key, so Claude Code is signed in inside it?"},
		{codexKeyName, "", "Hand each VM an OpenAI API key, so Codex chats are signed in inside it?"},
		{"GH_TOKEN", "", "Hand each VM a GitHub token, to clone private repositories and push?"},
	}
	if slices.Contains(agents, "opencode") {
		for _, p := range agentaccounts.OpenCodeProviders {
			if vmOpenCodeKey(p) != "" {
				signIns = append(signIns, struct{ name, also, question string }{p.Key, "", "Hand each VM an API key for " + p.Name + ", so OpenCode chats are signed in to it?"})
			}
		}
	}
	for _, s := range signIns {
		switch {
		case has(s.name):
			fmt.Fprintf(out, "  ✓ %s is handed to each VM\n", s.name)
			continue
		case s.also != "" && has(s.also):
			fmt.Fprintf(out, "  ✓ %s is handed to each VM\n", s.also)
			continue
		case s.name == "ANTHROPIC_API_KEY" && c.VMs.Fence && vmClaudeSignedIn(config):
			fmt.Fprintln(out, "  ✓ Claude Code in each VM uses the Claude sign-in made on this machine")
			continue
		case s.name == "ANTHROPIC_API_KEY" && agent == "none", s.name == codexKeyName && !slices.Contains(agents, "codex"):
			continue // the template has no such agent to sign in
		}
		yes, err := ask(s.question, "yes")
		if err != nil {
			return err
		}
		if yes {
			// The value is asked for hidden, by the command that keeps it. One that is
			// not kept is said, and the rest of the set-up still happens.
			if err := run("signin", "set", s.name); err != nil {
				fmt.Fprintf(out, "  ! %s was not kept: %v. reet agent vm signin set %s hands it later.\n", s.name, err, s.name)
			}
		}
	}

	step(5, "Fence VMs")
	if c, err = loadAgentConfig(config); err != nil {
		return err
	}
	if c.VMs.Fence {
		fmt.Fprintln(out, "  ✓ VMs are fenced")
	} else if err := vmSetupFence(config, c, h, ask, run, in, out); err != nil {
		return err
	}

	if c, err = loadAgentConfig(config); err != nil {
		return err
	}
	fmt.Fprintln(out)
	left := vmCheck(h, c, true)
	if len(left) > 0 {
		printVMCheck(out, left)
	}
	vmNext(out, config, c, left)
	return nil
}

// vmSetupFence asks whether to fence VMs: yes, but no where a VM cannot run fenced, since a fenced
// machine refuses to start it. Each sign-in without a route is asked
// for its hosts first, because fencing stops at one.
func vmSetupFence(config string, c agentConfig, h *vmhost.Host, ask func(label, def string) (bool, error), run func(...string) error, in io.Reader, out io.Writer) error {
	def := "yes"
	vms, _ := h.List()
	var old []string
	for _, vm := range vms {
		if !vm.Fenceable {
			old = append(old, vm.Name)
		}
	}
	if len(old) > 0 {
		def = "no"
		fmt.Fprintf(out, "  Made from a template from before VMs could be fenced, so they cannot start fenced: %s. New ones can.\n", strings.Join(old, ", "))
	}
	fmt.Fprintln(out, "  A fenced VM has no network of its own, holds only stand-in keys, and reaches only the hosts you allow.")
	yes, err := ask("Fence VMs on this machine?", def)
	if err != nil || !yes {
		if err == nil {
			fmt.Fprintln(out, "  VMs stay unfenced. reet agent vm fence on turns it on later.")
		}
		return err
	}
	for _, name := range c.VMs.unrouted() {
		for {
			answer, err := clientconfig.Ask(in, out, "  Hosts "+name+" may be sent to, separated by commas, or plain to hand it as it is", "")
			if err != nil {
				return fmt.Errorf("%w. What was answered is kept; run %s to carry on", err, vmSetupCommand(config))
			}
			var routes []string
			for _, r := range strings.Split(answer, ",") {
				if r = strings.TrimSpace(r); r == "" {
					continue
				}
				if _, err := vmegress.ParseRoute(r); err != nil && r != "plain" {
					routes = nil
					fmt.Fprintf(out, "  ✕ %v\n", err)
					break
				}
				routes = append(routes, r)
			}
			if len(routes) == 0 {
				continue
			}
			if len(routes) > 1 && slices.Contains(routes, "plain") {
				fmt.Fprintln(out, "  ✕ Give hosts, or plain on its own, not both.")
				continue
			}
			err = editAgentConfig(config, func(c *agentConfig) error {
				if routes[0] == "plain" {
					if c.VMs.Plain == nil {
						c.VMs.Plain = map[string]bool{}
					}
					c.VMs.Plain[name] = true
					delete(c.VMs.Routes, name)
					return nil
				}
				if c.VMs.Routes == nil {
					c.VMs.Routes = map[string][]string{}
				}
				c.VMs.Routes[name] = routes
				delete(c.VMs.Plain, name)
				return nil
			})
			if err != nil {
				return err
			}
			break
		}
	}
	return run("fence", "on")
}
