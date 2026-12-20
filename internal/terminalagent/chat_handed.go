package terminalagent

import (
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/acpagent"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

// withHanded gives a chat agent what a VM's sessions are given
// (terminalhost.HandedEnv): env with the additions, and spec allowing each of
// them through, which its kind alone would not. The additions are the VM's
// owner's to name, unlike a variable that happens to be in the agent's own
// environment, which the kind's list still keeps out. spec is a copy: the
// kind's own list is shared and is not grown. A Codex chat handed its key is
// also told to sign in with it (acpagent.WithKeyLogin).
//
// In a fenced guest the proxy's names are let through too, handed or not: the
// agent restarts itself with them, so HandedEnv finds them already there and
// hands nothing, and without them the adapter has no way out.
func withHanded(spec acpagent.Spec, env, handed []string) (acpagent.Spec, []string) {
	allow := handed
	if vmhost.InFencedGuest() {
		allow = append(slices.Clone(handed), vmhost.FenceEnv...)
	}
	if len(allow) == 0 {
		return spec, env
	}
	spec.EnvAllowlist = slices.Clone(spec.EnvAllowlist)
	for _, entry := range allow {
		if name, _, _ := strings.Cut(entry, "="); !slices.Contains(spec.EnvAllowlist, name) {
			spec.EnvAllowlist = append(spec.EnvAllowlist, name)
		}
	}
	return acpagent.WithKeyLogin(spec, append(slices.Clone(env), handed...))
}
