//go:build linux || darwin

package terminalagent

import (
	"context"
	"slices"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (r *agentReq) handleAccounts(op *terminalproto.Accounts) error {
	callCtx, opts := r.callCtx, r.opts
	if !allowed(opts.Consent) {
		r.reply.Body = terminalproto.AccountsResult{Reason: terminalproto.AccountsOff}
		return r.send(callCtx, r.reply)
	}
	req, reader := *op, accountReader(opts.Home)
	identity := r.features.Has(terminalproto.AgentAccountIdentityFeature)
	ollama := r.features.Has(terminalproto.OllamaAccountFeature)
	return r.aside(callCtx, r.reply, accountsSlot, &accountsRunning, accountsAnswerAfter,
		terminalproto.AccountsResult{Reason: terminalproto.AccountsConflict}, terminalproto.AccountsResult{Reason: terminalproto.AccountsTimedOut},
		func(ctx context.Context) terminalproto.Body {
			accounts := reader.Read(ctx, req.Limits, req.Refresh)
			if !ollama {
				// An older controller refuses the whole answer for this id.
				accounts = slices.DeleteFunc(accounts, func(a terminalproto.AgentAccount) bool { return a.Tool == terminalproto.OllamaAccountTool })
			}
			if !identity {
				for i := range accounts {
					accounts[i].AccountKey = ""
				}
			}
			return terminalproto.AccountsResult{Accounts: accounts}
		})
}
