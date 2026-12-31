//go:build linux || darwin

package scan

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync/atomic"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/setup"
	"github.com/eyupio/reet.sh/internal/terminalagent"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// projectWorkWired is that terminalControl wires ProjectWork, so the machine may offer project-work-v1.
const projectWorkWired = true

// agentChats is this agent process's chats, for its local control socket.
var agentChats atomic.Pointer[terminalagent.ChatSupervisor]

func terminalControl(ctx context.Context, config string, c agentConfig, version string) agenthealth.TerminalFactory {
	layout, err := terminalhost.NewEnrollmentLayout(config, c.ID)
	if err != nil {
		return nil
	}
	// What starts with the agent: a VM its last run was still making for the
	// controller has nobody waiting for it.
	vmSweepUnfinished(c)
	opts := terminalhost.ManagerOptions{EnrollmentID: c.ID, Layout: layout, Home: c.Home, YoloConsent: func() error { return yoloConsent(config, c) }, HostAgents: hostAgents(config), Consent: func() error {
		current, err := loadAgentConfig(config)
		if err != nil {
			return err
		}
		same := current.ID == c.ID && current.Secret == c.Secret && current.Server == c.Server
		if !same || !current.TerminalEnabled {
			return errors.New("terminal access disabled locally")
		}
		return nil
	}, BrowseConsent: func() error { return browseConsent(config, c) }, ClipboardConsent: func() error { return clipboardConsent(config, c) }, UploadConsent: func() error { return uploadConsent(config, c) }, ModelsConsent: func() error { return modelsConsent(config, c) }, Locked: lockedNow(config), ApplyConsent: func() error { return applyConsent(config, c) }, MakeVM: vmMake(config, version), EndVM: vmEnd(config), RebuildVMTemplate: vmRebuildTemplate(config), SetVMLimits: vmChangeLimits(config), SetProjectVars: vmChangeProjectVars(config), ProjectVars: projectvars.Beside(config), ProjectWork: func(ctx context.Context, w terminalproto.ProjectWork) terminalproto.ProjectWorkResult {
		return terminalhost.LandedWork(ctx, c.Home, w)
	}}
	// Chat sessions are owned by this process, not by one control connection:
	// a reconnect adopts them instead of ending every running agent.
	chats := terminalagent.NewChatSupervisor(ctx, opts)
	agentChats.Store(chats)
	onAgentRestart(chats.Close)
	return terminalagent.FactoryWithChats(opts, chats)
}

// launchTools reports the agent CLIs this connector can start: those on PATH
// and any reet-managed copy it installed, from its built-in launch presets.
func launchTools(home string) []string {
	return terminalhost.InstalledToolsForHome(home, exec.LookPath, true)
}

// softwareInventory reports the installation evidence reet can show without
// running an installer. OpenCode is the first reviewed install method; the
// entry is reported even when it is missing so a plan can name the install.
func softwareInventory(home string) []terminalproto.SoftwareEntry {
	return []terminalproto.SoftwareEntry{terminalhost.InspectSoftware(home, "opencode", exec.LookPath)}
}

// gitAvailable reports whether git is on this connector's PATH (as an
// absolute path, the way the worktree runner finds it), for run worktrees.
func gitAvailable() bool {
	path, err := exec.LookPath("git")
	return err == nil && filepath.IsAbs(path)
}

// ghAvailable reports whether gh is on PATH at an absolute path, for
// cloning GitHub repositories with the machine's own sign-in.
func ghAvailable() bool {
	path, err := exec.LookPath("gh")
	return err == nil && filepath.IsAbs(path)
}

// browseAllowed re-reads the enrollment: folder browsing is allowed while it
// is still this enrollment, terminal access is on and browse is not off
// locally (reet terminal browse off).
func browseAllowed(config string, c agentConfig) func() bool {
	return func() bool { return browseConsent(config, c) == nil }
}

// clipboardAllowed re-reads the enrollment: clipboard forwarding is allowed
// while it is still this enrollment, terminal access is on and clipboard is
// not off locally (reet terminal clipboard off).
func clipboardAllowed(config string, c agentConfig) func() bool {
	return func() bool { return clipboardConsent(config, c) == nil }
}

// uploadsAllowed re-reads the enrollment: image uploads are allowed while it
// is still this enrollment, terminal access is on and uploads are not off
// locally (reet terminal uploads off).
func uploadsAllowed(config string, c agentConfig) func() bool {
	return func() bool { return uploadConsent(config, c) == nil }
}

// yoloConsent re-reads the enrollment and the machine's YOLO switch.
func yoloConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if current.YoloOff {
		return errors.New("YOLO disabled locally")
	}
	return nil
}

// yoloAllowed re-reads the enrollment: YOLO is allowed while it is still this
// enrollment, terminal access is on and YOLO is not off locally
// (reet terminal yolo off).
func yoloAllowed(config string, c agentConfig) func() bool {
	return func() bool { return yoloConsent(config, c) == nil }
}

// modelsAllowed re-reads the enrollment: model listing is allowed while it is
// still this enrollment, terminal access is on and models are not off locally
// (reet terminal models off).
func modelsAllowed(config string, c agentConfig) func() bool {
	return func() bool { return modelsConsent(config, c) == nil }
}

// terminalAllowed re-reads the enrollment alone: it is still this one and
// terminal access is on. Unlike the consent poll it probes no readiness
// (tmux), so it is cheap enough to check before every browse or branches
// request.
func terminalAllowed(config string, c agentConfig) func() bool {
	return func() bool {
		_, err := currentTerminalConfig(config, c)
		return err == nil
	}
}

// currentTerminalConfig loads the enrollment and checks it is still this
// one with terminal access on.
func currentTerminalConfig(config string, c agentConfig) (agentConfig, error) {
	current, err := loadAgentConfig(config)
	if err != nil {
		return agentConfig{}, err
	}
	same := current.ID == c.ID && current.Secret == c.Secret && current.Server == c.Server
	if !same || !current.TerminalEnabled {
		return agentConfig{}, errors.New("terminal access disabled locally")
	}
	return current, nil
}

// applyConsent re-reads the enrollment and the machine's allow-apply opt-in,
// the same switch that lets skills be written: a setup copy changes files on
// this machine only while it is on.
func applyConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if !current.AllowApply {
		return errors.New("remote apply disabled locally")
	}
	return nil
}

func browseConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if current.BrowseOff {
		return errors.New("folder browse disabled locally")
	}
	return nil
}

func clipboardConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if current.ClipboardOff {
		return errors.New("clipboard disabled locally")
	}
	return nil
}

func uploadConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if current.UploadsOff {
		return errors.New("image uploads disabled locally")
	}
	return nil
}

func modelsConsent(config string, c agentConfig) error {
	current, err := currentTerminalConfig(config, c)
	if err != nil {
		return err
	}
	if current.ModelsOff {
		return errors.New("model listing disabled locally")
	}
	return nil
}

// structuredAgents reports reviewed and candidate adapter availability without
// executing a CLI. OpenCode, Claude Code, Codex, Cline and Antigravity have a
// reviewed adapter.
func structuredAgents(home string) []terminalproto.ACPAgent {
	tools := launchTools(home)
	installed := func(tool string) bool {
		for _, t := range tools {
			if t == tool {
				return true
			}
		}
		return false
	}
	evidence := terminalhost.InspectSoftware(home, "opencode", exec.LookPath)
	version := ""
	if evidence.State == terminalproto.SoftwareInstalled {
		version = evidence.Version
	}
	entries := []terminalproto.ACPAgent{}
	for _, tool := range []string{"claude", "codex", "cline", "opencode", "antigravity"} {
		found := installed(tool)
		v := ""
		if tool == "opencode" {
			v = version
		}
		// Claude and Codex chats run through a separate adapter binary; Cline's
		// ACP server is the cline binary itself, so its install evidence is the
		// launch tool.
		if tool == "claude" || tool == "codex" {
			command := tool + "-acp"
			if tool == "claude" {
				command = "claude-agent-acp"
			}
			path, err := exec.LookPath(command)
			found = err == nil && filepath.IsAbs(path)
			if found {
				v = adapterVersion(command, path)
			}
		}
		entries = append(entries, acpagent.Describe(tool, found, v))
	}
	return entries
}

// adapterVersion reads the version from the package.json of the npm package
// that owns the adapter command, as OpenCode's is read. It runs nothing, and
// any doubt (no package, another package, a garbled file) reports no version.
func adapterVersion(command, path string) string {
	report := setup.Report{SchemaVersion: 2, Agents: []setup.Agent{{
		ID:         command,
		Executable: setup.Executable{Command: command, Path: path, State: "present"},
	}}}
	setup.InspectInstallations(&report)
	if o := report.Agents[0].Installation; o != nil && o.State == "matched" {
		return o.Version
	}
	return ""
}
