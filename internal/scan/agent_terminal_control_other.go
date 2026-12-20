//go:build !linux && !darwin

package scan

import (
	"context"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func terminalControl(context.Context, string, agentConfig, string) agenthealth.TerminalFactory {
	return nil
}

// projectWorkWired is false where there is no terminal control to merge a VM's work.
const projectWorkWired = false

// launchTools is nil where the connector cannot start terminal sessions.
var launchTools func() []string

// softwareInventory is nil where the connector cannot inspect agent software.
var softwareInventory func(string) []terminalproto.SoftwareEntry

// gitAvailable is nil where the connector cannot make run worktrees.
var gitAvailable func() bool

// browseAllowed is nil where the connector cannot browse folders.
func browseAllowed(string, agentConfig) func() bool { return nil }

// terminalAllowed is nil where the connector has no terminal access.
func terminalAllowed(string, agentConfig) func() bool { return nil }

var structuredAgents func(string) []terminalproto.ACPAgent
