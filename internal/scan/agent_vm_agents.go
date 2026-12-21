package scan

import (
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/terminalhost"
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
	{"opencode", `#!/bin/sh
set -eu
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
