package cliui

import (
	"fmt"
	"io"
	"strings"
)

// Command is the catalog shared by home, help and the generated reference.
// Args go to the existing handler verbatim; home never supplies consent.
type Command struct {
	Name, Title, Summary, Group string
	Args                        []string
	Children                    []Command
	Expand                      bool
	// Edit has Enter open the arguments first, for a command that needs one or changes this machine.
	Edit bool
}

func Commands() []Command {
	return []Command{
		{Name: "doctor", Title: "Doctor", Summary: "Check this installation", Group: "Check & maintain", Args: []string{"doctor"}},
		{Name: "healthcheck", Title: "Healthcheck", Summary: "Check a server's /healthz", Group: "Check & maintain", Args: []string{"healthcheck"}},
		{Name: "upgrade", Title: "Upgrade", Summary: "Check, verify and install a release", Group: "Check & maintain", Args: []string{"upgrade"}},
		{Name: "backup", Title: "Backups", Summary: "List, take and restore sealed copies", Group: "Check & maintain", Args: []string{"backup"}, Children: []Command{
			{Name: "backup list", Title: "List backups", Summary: "Read local instance copies", Args: []string{"backup", "list"}},
			{Name: "backup run", Title: "Take a backup", Summary: "Write a sealed instance copy", Args: []string{"backup", "run"}},
			{Name: "backup restore", Title: "Restore a backup", Summary: "Press e to add the backup ID and options", Args: []string{"backup", "restore"}},
			{Name: "backup import", Title: "Import a backup", Summary: "Token mode only; press e to add the server, token file and copy", Args: []string{"backup", "import"}},
			{Name: "backup open", Title: "Open a backup", Summary: "Press e to add a file and options", Args: []string{"backup", "open"}},
		}},
		{Name: "branches", Title: "Branches", Summary: "List merged local branches and prune them", Group: "Check & maintain", Args: []string{"branches"}, Children: []Command{
			{Name: "branches status", Title: "Branch status", Summary: "Read which local branches are merged", Args: []string{"branches", "status"}},
			{Name: "branches prune", Title: "Prune branches", Summary: "Press e to add --dry-run, --yes or a folder", Args: []string{"branches", "prune"}},
		}},
		{Name: "scan", Title: "Scan", Summary: "Report installed skills to your account", Group: "Skills & setups", Args: []string{"scan"}},
		{Name: "setup", Title: "Setups", Summary: "Discover, save and restore agent setups", Group: "Skills & setups", Args: []string{"setup"}, Children: []Command{
			{Name: "setup scan", Title: "Discover setups", Summary: "Inspect known local setup locations", Args: []string{"setup", "scan"}},
			{Name: "setup profile", Title: "Setup profiles", Summary: "Open the existing create/push wizard", Args: []string{"setup", "profile"}},
			{Name: "setup list", Title: "List snapshots", Summary: "Read local snapshot headers", Args: []string{"setup", "list"}},
			{Name: "setup backup", Title: "Back up a setup", Summary: "Preview files selected for a snapshot", Args: []string{"setup", "backup", "--preview"}},
			{Name: "setup restore", Title: "Restore a setup", Summary: "Press e to select a snapshot or profile", Args: []string{"setup", "restore"}},
			{Name: "setup rollback", Title: "Roll back a restore", Summary: "Press e to select a journal or profile", Args: []string{"setup", "rollback"}},
			{Name: "setup inspect", Title: "Inspect a snapshot", Summary: "Press e to select a snapshot or profile; reads its header", Args: []string{"setup", "inspect"}},
			{Name: "setup verify", Title: "Verify a snapshot", Summary: "Press e to select a snapshot or profile; compares it with this machine", Args: []string{"setup", "verify"}},
			{Name: "setup journals", Title: "List journals", Summary: "List local apply and rollback records", Args: []string{"setup", "journals"}},
			{Name: "setup health", Title: "Setup health", Summary: "Local evidence and sign-in guidance for each agent", Args: []string{"setup", "health"}},
			{Name: "setup fetch", Title: "Fetch a snapshot", Summary: "Press e to add --s3 and a snapshot to download", Args: []string{"setup", "fetch"}},
			{Name: "setup remote", Title: "Remote snapshots", Summary: "Read the configured S3 snapshot prefix; test, delete and prune manage it", Args: []string{"setup", "remote", "list"}},
			{Name: "setup prune", Title: "Prune snapshots", Summary: "Press e to add --keep N; previews old local snapshots to remove", Args: []string{"setup", "prune"}},
			{Name: "setup support", Title: "Setup support", Summary: "Per-agent component and restore support", Args: []string{"setup", "support"}},
		}},
		{Name: "agent", Title: "Agent", Summary: "Enroll a machine and manage its local agent", Group: "Machines & access", Args: []string{"agent"}, Expand: true, Children: []Command{
			{Name: "agent enroll", Title: "Connect machine", Summary: "Enroll with a controller", Group: "Machines & access", Args: []string{"agent", "enroll"}},
			{Name: "agent status", Title: "Agent status", Summary: "This machine's enrollment and daemon", Group: "Machines & access", Args: []string{"agent", "status"}},
			{Name: "agent run", Title: "Run the agent", Summary: "Report this machine's skills, and follow your library if it is set to; backgrounds by default", Args: []string{"agent", "run"}},
			{Name: "agent start", Title: "Start the agent", Summary: "Start the background agent", Args: []string{"agent", "start"}},
			{Name: "agent stop", Title: "Stop the agent", Summary: "Stop the background agent", Args: []string{"agent", "stop"}},
			{Name: "agent restart", Title: "Restart the agent", Summary: "Restart the background agent", Args: []string{"agent", "restart"}},
			{Name: "agent allow-apply", Title: "Allow apply", Summary: "Whether reet may install and remove skills here; on or off changes it", Args: []string{"agent", "allow-apply", "status"}},
			{Name: "agent restore", Title: "Restore a skill backup", Summary: "List skill backups kept on this machine; add a name to restore one", Args: []string{"agent", "restore", "--list"}},
			{Name: "agent lock", Title: "Machine lock", Summary: "Whether this machine is locked; agent lock and agent unlock change it", Args: []string{"agent", "lock", "status"}},
			{Name: "agent disk-housekeeping", Title: "Disk housekeeping", Summary: "See the local cleanup policy and latest report or removal", Args: []string{"agent", "disk-housekeeping", "status"}},
			{Name: "agent session start", Title: "Start a session", Summary: "Press e to add --project, --folder or --repo and --agent; starts in a reet microVM unless --on-machine", Args: []string{"agent", "session", "start"}},
			{Name: "agent session list", Title: "List sessions", Summary: "Sessions running on this machine and in its reet microVMs; reet agent session end ID ends one", Args: []string{"agent", "session", "list"}},
			{Name: "agent vm", Title: "Virtual machines", Summary: "Set up reet microVMs on this machine, then start, stop and look after them", Args: []string{"agent", "vm"}, Children: []Command{
				{Name: "agent vm setup", Title: "Set up VMs", Summary: "Asks about each step in turn: turning VMs on, making the template, the sign-ins and the fence", Args: []string{"agent", "vm", "setup"}},
				{Name: "agent vm status", Title: "VM status", Summary: "What this machine is missing, its limits, its template and its VMs", Args: []string{"agent", "vm", "status"}},
				{Name: "agent vm prepare", Title: "Prepare the template", Summary: "Make the template new reet microVMs start as, which takes several minutes; add --agent NAME or --setup FILE to choose what is in it", Args: []string{"agent", "vm", "prepare"}, Edit: true},
				{Name: "agent vm start", Title: "Start a VM", Summary: "Add the VM's name; a new name makes a VM and enrols it under this machine", Args: []string{"agent", "vm", "start"}, Edit: true},
				{Name: "agent vm stop", Title: "Stop a VM", Summary: "Add the VM's name; its disk is kept", Args: []string{"agent", "vm", "stop"}, Edit: true},
				{Name: "agent vm destroy", Title: "Destroy a VM", Summary: "Add the VM's name and --confirm; deletes its disk for good", Args: []string{"agent", "vm", "destroy"}, Edit: true},
				{Name: "agent vm signin claude", Title: "Sign VMs in to Claude", Summary: "Sign in to Claude here once for every fenced VM", Args: []string{"agent", "vm", "signin", "claude"}},
				{Name: "agent vm signin set", Title: "Hand VMs a sign-in", Summary: "Add a name such as GH_TOKEN; its value is asked for next and is not shown", Args: []string{"agent", "vm", "signin", "set"}, Edit: true},
				{Name: "agent vm signin remove", Title: "Stop handing a sign-in", Summary: "Add the name of the sign-in VMs should no longer be handed", Args: []string{"agent", "vm", "signin", "remove"}, Edit: true},
				{Name: "agent vm limits", Title: "VM limits", Summary: "Add --vms, --cpus, --memory-mib or --disk-gib with a number; with none, shows the limits", Args: []string{"agent", "vm", "limits"}, Edit: true},
				{Name: "agent vm on", Title: "Turn VMs on", Summary: "Let reet start VMs on this machine", Args: []string{"agent", "vm", "on"}, Edit: true},
				{Name: "agent vm off", Title: "Turn VMs off", Summary: "Start no more VMs here; those running keep running", Args: []string{"agent", "vm", "off"}, Edit: true},
				{Name: "agent vm only", Title: "VMs only", Summary: "Start agents in VMs and nowhere else on this machine; change on to off to undo it", Args: []string{"agent", "vm", "only", "on"}, Edit: true},
				{Name: "agent vm fence", Title: "Fence VMs", Summary: "Start VMs with no network of their own and stand-in keys; change on to off to undo it", Args: []string{"agent", "vm", "fence", "on"}, Edit: true},
				{Name: "agent vm allow list", Title: "Allowed hosts", Summary: "The hosts a fenced VM may reach", Args: []string{"agent", "vm", "allow", "list"}},
				{Name: "agent vm allow add", Title: "Allow a host", Summary: "Add a host fenced VMs may reach; change add to remove to undo it", Args: []string{"agent", "vm", "allow", "add"}, Edit: true},
			}},
			{Name: "agent follow-moves", Title: "Follow moves", Summary: "Whether this machine follows a moved controller; on or off changes it", Args: []string{"agent", "follow-moves", "status"}},
			{Name: "agent terminal", Title: "Agent terminal access", Summary: "This machine's terminal access; setup, enable or disable changes it", Args: []string{"agent", "terminal", "status"}},
			{Name: "agent service", Title: "Agent service", Summary: "The system service that keeps the agent running; install or uninstall changes it", Args: []string{"agent", "service", "status"}},
			{Name: "agent set-server", Title: "Set controller URL", Summary: "Press e to add the new controller URL", Args: []string{"agent", "set-server"}},
			{Name: "agent skill import", Title: "Import a skill", Summary: "Press e to add --agent and --name; sends one skill to reet for review", Args: []string{"agent", "skill", "import"}},
		}},
		{Name: "terminal", Title: "Terminal", Summary: "Manage controller terminal access", Group: "Machines & access", Args: []string{"terminal"}, Children: []Command{
			{Name: "terminal status", Title: "Terminal status", Summary: "Inspect controller terminal availability", Args: []string{"terminal", "status"}},
			{Name: "terminal start", Title: "Start terminal access", Summary: "Use the existing connection setup flow", Args: []string{"terminal", "start"}},
			{Name: "terminal stop", Title: "Stop terminal access", Summary: "Preserve running host shells", Args: []string{"terminal", "stop"}},
			{Name: "terminal restart", Title: "Restart terminal access", Summary: "Restart controller terminal access", Args: []string{"terminal", "restart"}},
		}},
		{Name: "configure", Title: "Configure", Summary: "Save connection and release defaults", Group: "More commands", Args: []string{"configure"}},
		{Name: "install", Title: "Install", Summary: "Set up a binary or managed deployment", Group: "More commands", Args: []string{"install"}},
		{Name: "serve", Title: "Serve", Summary: "Run the web app (also the non-interactive default)", Group: "More commands", Args: []string{"serve"}},
		{Name: "version", Title: "Version", Summary: "Binary version and source commit", Group: "More commands", Args: []string{"version"}},
		{Name: "help", Title: "Help", Summary: "Read the command reference", Group: "More commands", Args: []string{"help"}},
	}
}

func HomeCommands() []Command {
	var result []Command
	for _, c := range Commands() {
		if c.Expand {
			result = append(result, c.Children...)
		} else {
			result = append(result, c)
		}
	}
	return result
}

func Help(out io.Writer) {
	fmt.Fprint(out, "reet.sh — your AI agent toolkit. "+Tagline+"\n\nUsage: reet <command> [options]\n\n")
	group := ""
	for _, c := range Commands() {
		if c.Group != group {
			group = c.Group
			fmt.Fprintln(out, group)
		}
		fmt.Fprintf(out, "  %-13s %s\n", c.Name, c.Summary)
	}
	fmt.Fprint(out, "\nRun reet in an interactive terminal for home. Use ↑/↓ or j/k, Enter, / to search,\nEsc to go back and q to quit. Press e to edit a selected command's arguments,\nor ? to read its help. Arguments are parsed as words, never executed by a shell.\n\nRun reet <command> --help for options. init/update alias install/upgrade.\nREET_NO_TUI=1 keeps the no-command serve entry point. --tui is a compatibility\nalias for running a command and returning home, without a separate dashboard.\n")
}

// Reference is generated by cmd/command-reference; do not hand-edit its output.
func Reference(out io.Writer) {
	fmt.Fprint(out, "<!-- Generated by go run ./cmd/command-reference; do not edit. -->\n# Command reference\n\nRun `reet` in a terminal for the grouped home. Direct commands keep their existing\nflags, authentication and output. Use `reet COMMAND --help` for current options.\n\n")
	for _, c := range Commands() {
		fmt.Fprintf(out, "## reet %s\n\n%s.\n\n", c.Name, strings.TrimSuffix(c.Summary, "."))
		for _, child := range c.Children {
			fmt.Fprintf(out, "- `reet %s` — %s.\n", strings.Join(child.Args, " "), child.Summary)
			for _, step := range child.Children {
				fmt.Fprintf(out, "    - `reet %s` — %s.\n", strings.Join(step.Args, " "), step.Summary)
			}
		}
		if len(c.Children) > 0 {
			fmt.Fprintln(out)
		}
	}
	fmt.Fprint(out, "`reet init` and `reet update` alias `install` and `upgrade`.\n\n`reet sync` and `reet agent library-import` are removed. Machines that follow your\nlibrary keep up by themselves, and a skill found on one of them appears on the\nSkills page under New on a machine. Running either one prints a line saying what\nreplaced it.\n\nThe old dashboard is removed. `reet tui` is not a command. The legacy `--tui`\nflag runs the selected CLI command and offers a return home. It does not create\na second implementation of that command.\n")
}

// details are kept apart from the catalog so a command's one-line summary stays
// the single source for help and the generated reference.
var details = map[string]string{
	"doctor":       "Have a good look under the bonnet. Checks this installation, its service and its connection to your controller, and says what wants fettling.",
	"healthcheck":  "Ask a server if it's still breathing. Reads /healthz from your controller or from this machine.",
	"upgrade":      "Check, verify and install a newer release. Asks before it changes owt.",
	"backup":       "List, take and restore sealed copies of your instance, so nowt gets lost.",
	"branches":     "See which local branches are already merged, and tidy them away.",
	"scan":         "Tek stock of the skills on this machine and report them to your account. Uses the URL and token already in your .env, or this machine's own enrolment when there's no token.",
	"setup":        "Discover, save and restore agent setups so every machine's set up reight.",
	"agent enroll": "Enrol this machine with a controller, using an enrolment code from Machines, Add a machine, typed when asked or set in REET_ENROL_CODE. The machine keeps only its own id and secret, never a personal token. --again moves a machine enrolled with a personal token to a code and keeps its local settings.",
	"agent status": "This machine's enrolment and its background agent. Read-only.",
	"terminal":     "Manage controller terminal access.",
	"configure":    "Save the controller URL and release channel you use most, so you're not asked again.",
	"install":      "Set up a binary or managed deployment, native or compose, and get it running.",
	"serve":        "Run the web app. Also what you get with no command when not in a terminal.",
	"version":      "Which build you're running, and where it came from.",
	"help":         "Read the full command reference.",
}

// DetailFor is the longer text for a command, falling back to its summary.
func (c Command) DetailFor() string {
	if d := details[c.Name]; d != "" {
		return d
	}
	return c.Summary
}
