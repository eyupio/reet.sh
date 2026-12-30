package scan

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// vmNodeSetup puts the Node.js 22 every installable agent runs on (newer than Ubuntu's) in /usr/local, checked
// against nodejs.org's sums. It runs once, before the agents.
const vmNodeSetup = `#!/bin/sh
set -eu
case $(uname -m) in x86_64) arch=x64 ;; aarch64) arch=arm64 ;; *) echo "no Node.js for $(uname -m)" >&2; exit 1 ;; esac
node=https://nodejs.org/dist/latest-v22.x
cd /tmp
curl -fsSL "$node/SHASUMS256.txt" -o node-sums
file=$(grep -o "node-v22[.0-9]*-linux-$arch.tar.gz" node-sums | head -n 1)
curl -fsSL "$node/$file" -o "$file"
grep "  $file\$" node-sums | sha256sum -c -
sudo tar -xzf "$file" -C /usr/local --strip-components=1 --wildcards --exclude='*/CHANGELOG.md' --exclude='*/LICENSE' --exclude='*/README.md'
rm -f "$file" node-sums
`

// vmAgentSetups install each agent reet can put in a template, in the order they run. Each ends by checking that
// what reet starts is there, so a template is never said to have an agent it lacks. A session's chat runs through
// the adapter reet measured, so that is installed with the agent where it is a separate one.
var vmAgentSetups = []struct{ id, script string }{
	// Claude Code comes from its own installer, fetched whole before it runs.
	{"claude", `#!/bin/sh
set -eu
curl -fsSL https://claude.ai/install.sh -o /tmp/claude-install.sh
bash /tmp/claude-install.sh
rm -f /tmp/claude-install.sh
sudo ln -sf "$HOME/.local/bin/claude" /usr/local/bin/claude
sudo npm install --global @agentclientprotocol/claude-agent-acp@` + acpagent.ClaudeCandidate.MinVersion + `
command -v claude claude-agent-acp
`},
	{"codex", `#!/bin/sh
set -eu
sudo npm install --global @openai/codex @agentclientprotocol/codex-acp@` + acpagent.CodexAdapterVersion + `
command -v codex codex-acp
`},
	// OpenCode makes its settings folder when it first runs, here as root, and reet puts skills only where it is.
	{"opencode", `#!/bin/sh
set -eu
mkdir -p "$HOME/.config/opencode"
sudo npm install --global ` + agentsoftware.OpenCodePackage + `@` + agentsoftware.OpenCodeReviewedVersion + `
command -v opencode
`},
	{"cline", `#!/bin/sh
set -eu
sudo npm install --global cline
command -v cline
`},
	{"copilot", `#!/bin/sh
set -eu
sudo npm install --global @github/copilot
command -v copilot
`},
}

// codexKeyName is the key Codex signs in with in a VM.
const codexKeyName = "OPENAI_API_KEY"

// vmInstallable is whether reet can put the agent id in a template.
func vmInstallable(id string) bool {
	return slices.ContainsFunc(vmAgentSetups, func(a struct{ id, script string }) bool { return a.id == id })
}

// vmMachineAgents are the agents this machine has that reet can put in a template. Tests replace it.
var vmMachineAgents = func() []string {
	home, _ := os.UserHomeDir()
	var out []string
	for _, id := range terminalhost.InstalledToolsForHome(home, exec.LookPath, true) {
		if vmInstallable(id) {
			out = append(out, id)
		}
	}
	return out
}

// vmTemplateAgents are the agents prepare last put in the template, as it recorded them.
func vmTemplateAgents(v *vmSettings) []string {
	switch {
	case v == nil:
		return nil
	case v.TemplateAgents != nil:
		return v.TemplateAgents
	case v.TemplateAgent == "claude":
		return []string{"claude"}
	}
	return nil
}

// vmMissingAgents are the agents this machine has that its template lacks. A template reet knows nothing of, or
// none at all, lacks nothing it can say.
func vmMissingAgents(v *vmSettings, machine []string) []string {
	if v == nil || v.TemplateAgent == "" {
		return nil
	}
	have := vmTemplateAgents(v)
	var out []string
	for _, id := range machine {
		if !slices.Contains(have, id) {
			out = append(out, id)
		}
	}
	return out
}

// vmAgentScripts are the scripts that install agents, Node.js first, in the order vmAgentSetups gives.
func vmAgentScripts(agents []string) [][]byte {
	if len(agents) == 0 {
		return nil
	}
	out := [][]byte{[]byte(vmNodeSetup)}
	for _, a := range vmAgentSetups {
		if slices.Contains(agents, a.id) {
			out = append(out, []byte(a.script))
		}
	}
	return out
}

// vmAgentNames names agents as people know them: "Claude Code, Codex and OpenCode".
func vmAgentNames(ids []string) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		name := id
		for _, p := range terminalhost.Catalogue {
			if p.ID == id {
				name = p.Name
			}
		}
		names = append(names, name)
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// vmAgentIDs is every agent reet can install, for a refusal to list.
func vmAgentIDs() string {
	ids := make([]string, 0, len(vmAgentSetups))
	for _, a := range vmAgentSetups {
		ids = append(ids, a.id)
	}
	return strings.Join(ids, ", ")
}

// vmInOrder is agents in the order they are installed, so that a record and a sentence read the same each time.
func vmInOrder(agents []string) []string {
	out := []string{}
	for _, a := range vmAgentSetups {
		if slices.Contains(agents, a.id) {
			out = append(out, a.id)
		}
	}
	return out
}

// vmPrepareAgain is the command, said as a sentence, that puts this machine's agents in its template.
const vmPrepareAgain = "reet agent vm prepare puts them in it, keeping those it has."

// vmRebuild is the template rebuild this machine's agent runs by itself, to put in this machine's reet and the agents
// it has that the template lacks: one at a time, and after a failure not again by itself for an hour, then two, up to
// a day.
type vmRebuild struct {
	mu      sync.Mutex
	running bool
	held    bool               // the agent is restarting: none starts
	cancel  context.CancelFunc // stops the one that runs
	done    chan struct{}      // closed when it has ended
	failed  string             // why the last rebuild failed, in prepare's words; "" after one that did not
	next    time.Time
	wait    time.Duration
}

var vmRebuilder = &vmRebuild{}

// state is whether a rebuild runs now, and why the last one failed.
func (r *vmRebuild) state() (running bool, failed string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, r.failed
}

// start begins a rebuild unless one runs, or, unless the owner asked (now), a failed one is too recent. It says
// whether one runs now.
func (r *vmRebuild) start(config string, now bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return true
	}
	if r.held || !now && time.Now().Before(r.next) {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r.running, r.cancel, r.done = true, cancel, done
	go func() {
		defer close(done)
		defer cancel()
		err := vmRebuildRun(ctx, config)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.running = false
		if err == nil || ctx.Err() != nil { // stopped for a restart is no failure
			r.failed, r.wait, r.next = "", 0, time.Time{}
			return
		}
		r.failed = err.Error()
		r.wait = min(max(2*r.wait, time.Hour), 24*time.Hour)
		r.next = time.Now().Add(r.wait)
	}()
	return true
}

// hold stops a rebuild that runs, and waits for it, before the agent restarts into another reet: it would build with
// the old one, and stand in the way of the rebuild the new one starts. None starts until release, for a restart that
// did not happen.
func (r *vmRebuild) hold() (release func()) {
	r.mu.Lock()
	r.held = true
	running, cancel, done := r.running, r.cancel, r.done
	r.mu.Unlock()
	if running {
		cancel()
		<-done
	}
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.held = false
	}
}

// settle forgets a failure once the template needs nothing, as when the owner has made it again by hand.
func (r *vmRebuild) settle() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		r.failed, r.wait, r.next = "", 0, time.Time{}
	}
}

// vmRebuildRun runs reet agent vm prepare as a command of its own, as the owner would: it holds the prepare lock,
// stops with the agent's service, and keeps what it put in. Tests replace it.
var vmRebuildRun = func(ctx context.Context, config string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, self, "agent", "vm", "prepare", "--config", config)
	// Asked to stop, prepare ends its build VM. One that does not is killed, and the next prepare clears up after it.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 15 * time.Second
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return vmRebuildError(out.String(), err)
	}
	return nil
}

// vmRebuildError is prepare's last line, which says why it stopped, bounded for a report.
func vmRebuildError(said string, err error) error {
	lines := strings.Split(strings.TrimSpace(said), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		last = err.Error()
	}
	if r := []rune(last); len(r) > 300 {
		last = string(r[:299]) + "…"
	}
	return errors.New("The template could not be made again: " + last)
}

// vmKeepTemplate starts a rebuild by itself when the template lacks an agent this machine has, or holds another reet
// than this machine's, as after an update: a new VM runs the reet in it. Where reet does not know which it holds, that
// alone starts none. A template with something of the owner's in it is left (vmTemplateKept).
func vmKeepTemplate(config, dir string, v *vmSettings, lacks []string) {
	now, kept := vmReetVersion(), vmTemplateKept(dir, v) != ""
	if !kept && (len(lacks) > 0 || v.TemplateReet != "" && now != "" && now != v.TemplateReet) {
		vmRebuilder.start(config, false)
		return
	}
	vmRebuilder.settle()
}

// vmRebuildTemplate is the owner's ask, from reet, to make the template again now, whatever an earlier failure.
func vmRebuildTemplate(config string) func() terminalproto.VMTemplateResult {
	return func() terminalproto.VMTemplateResult {
		c, err := loadAgentConfig(config)
		switch {
		case err != nil:
			return terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain("Its settings could not be read: %v", err)}
		case c.VMs == nil || !c.VMs.On:
			return terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeDenied}
		}
		h, err := vmHostFor(c)
		if err != nil {
			return terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain("%v", err)}
		}
		if kept := vmTemplateKept(h.Dir, c.VMs); kept != "" {
			return terminalproto.VMTemplateResult{Reason: terminalproto.VMMakeFailed, Detail: kept}
		}
		vmRebuilder.start(config, true)
		return terminalproto.VMTemplateResult{}
	}
}

// vmSetupKept and vmImageKept are why a template made with something of the owner's is not made again from reet.
const (
	vmSetupKept = "Its template was made with a --setup script, which reet keeps no copy of, so it is not made again from here. On the machine, run reet agent vm prepare --setup FILE."
	vmImageKept = "Its template was made from an image of your own, which reet keeps no copy of, so it is not made again from here. On the machine, run reet agent vm prepare --image FILE."
)

// vmTemplateKept is why reet does not make this template again: a rebuild would lose what the owner put in it. "" for
// one it may. dir is where the machine's VMs are: a template from before reet kept whose image it was made from was
// made from the owner's where no stock one was ever fetched.
func vmTemplateKept(dir string, v *vmSettings) string {
	switch {
	case v.TemplateSetup:
		return vmSetupKept
	case v.TemplateImage != nil && *v.TemplateImage, v.TemplateImage == nil && !vmhost.ImageFetched(dir):
		return vmImageKept
	}
	return ""
}
