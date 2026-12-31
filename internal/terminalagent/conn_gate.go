//go:build linux || darwin

package terminalagent

import (
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// checkFeatures is the gate every message passes first: a create asking for
// something the generation did not negotiate, or any body of a kind it did not
// negotiate, is refused here. It reports whether the message was answered, in
// which case err is what the dispatcher returns.
func (r *agentReq) checkFeatures() (answered bool, err error) {
	msg, callCtx, features := r.msg, r.callCtx, r.features
	// Launch fields are served only on a generation that negotiated
	// launch-v1; a plain shell is never substituted for them.
	launchCreate, launchOK := msg.Body.(*terminalproto.Create)
	launchNeeded := launchOK && launchCreate.Tool != ""
	if launchNeeded && !features.Has(terminalproto.LaunchFeature) {
		return true, r.respond(terminalhost.ErrLaunchUnavailable)
	}
	// A resume is accepted only on a generation that negotiated
	// resume-v1; an older controller never sends it.
	resumeCreate, resumeOK := msg.Body.(*terminalproto.Create)
	resumeNeeded := resumeOK && resumeCreate.Resume
	if resumeNeeded && !features.Has(terminalproto.ResumeFeature) {
		r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
		return true, r.send(callCtx, r.reply)
	}
	// Likewise a worktree is made only on a generation that negotiated
	// worktree-v1; without it the agent is never started in the folder.
	worktreeCreate, worktreeOK := msg.Body.(*terminalproto.Create)
	worktreeNeeded := worktreeOK && worktreeCreate.Worktree != ""
	if worktreeNeeded && !features.Has(terminalproto.WorktreeFeature) {
		return true, r.respond(terminalhost.ErrLaunchUnavailable)
	}
	if create, ok := msg.Body.(*terminalproto.Create); ok {
		if create.Structured && create.Worktree != "" && !features.Has(terminalproto.ACPWorktreeFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		if create.Tool == "antigravity" && !features.Has(terminalproto.AntigravityFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		if create.Tool == "copilot" && !features.Has(terminalproto.CopilotFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		if create.Tool == "antigravity" && create.Structured && !features.Has(terminalproto.AntigravityACPFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		needsStartOptions := create.Structured && create.Effort != ""
		if needsStartOptions && !features.Has(terminalproto.ACPStartOptionsFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		if !create.Structured && !terminalproto.BasicEffort(create.Effort) && !features.Has(terminalproto.EffortLevelsFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		// A chat's source needs acp-provider-v1, a terminal session's terminal-provider-v1.
		providerFeature := terminalproto.TerminalProviderFeature
		if create.Structured {
			providerFeature = terminalproto.ACPProviderFeature
		}
		if create.Provider != "" && !features.Has(providerFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		// reet's own MCP server is taken only on a generation that
		// negotiated session-mcp; an older controller never sends it.
		if create.MCP != nil && !features.Has(terminalproto.SessionMCPFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		needsAgents := create.Base != "" || (!create.Structured && create.Effort != "") ||
			create.Yolo || (create.Tool != "" && !terminalproto.ValidTool(create.Tool))
		if needsAgents && !features.Has(terminalproto.AgentsFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
	}
	if err := bodyFeatureError(msg.Body, features); err != nil {
		return true, err
	}
	// Terminals do not read Vars yet, and one started without its secrets would say nothing.
	if c, ok := msg.Body.(*terminalproto.Create); ok && !c.Structured && c.Vars != "" {
		r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
		return true, r.send(callCtx, r.reply)
	}
	// Chats do not read Vars yet, and one started without its secrets would say nothing.
	if c, ok := msg.Body.(*terminalproto.Create); ok && c.Structured && c.Vars != "" {
		r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
		return true, r.send(callCtx, r.reply)
	}
	// VMs do not read Project yet, and one started without its secrets would say nothing.
	if m, ok := msg.Body.(*terminalproto.VMMake); ok && m.Project != "" {
		r.reply.Body = terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "This machine's reet cannot give a microVM a project's variables yet. Update reet on this machine."}
		return true, r.send(callCtx, r.reply)
	}
	create, ok := msg.Body.(*terminalproto.Create)
	if ok {
		if create.With != "" && !features.Has(terminalproto.WithFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
			return true, r.send(callCtx, r.reply)
		}
		needsShellDir := create.Tool == "" && create.Dir != ""
		if needsShellDir && !features.Has(terminalproto.ShellDirFeature) {
			r.reply.Body = terminalproto.Result{Code: terminalproto.Unavailable}
			return true, r.send(callCtx, r.reply)
		}
	}
	acpCreate, acpOK := msg.Body.(*terminalproto.Create)
	needsACP := acpOK && acpCreate.Structured
	if needsACP && !features.Has(terminalproto.ACPFeature) {
		r.reply.Body = terminalproto.Result{Code: terminalproto.ACPUnavailable}
		return true, r.send(callCtx, r.reply)
	}
	return false, nil
}
