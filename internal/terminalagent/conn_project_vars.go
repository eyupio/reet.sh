package terminalagent

import "github.com/eyupio/reet.sh/internal/terminalproto"

// handleProjectVars sets or removes one of a project's variables on this machine. Log nothing of op: it holds the value.
func (r *agentReq) handleProjectVars(op *terminalproto.ProjectVars) error {
	if r.opts.SetProjectVars == nil || !allowed(r.opts.Consent) {
		r.reply.Body = terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}
	} else {
		r.reply.Body = r.opts.SetProjectVars(*op)
	}
	return r.send(r.callCtx, r.reply)
}
