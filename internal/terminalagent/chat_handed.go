package terminalagent

import (
	"slices"
	"strings"

	"github.com/eyupio/reet.sh/internal/acpagent"
)

// withHanded gives a chat agent what a VM's sessions are given
// (terminalhost.HandedEnv): env with the additions, and spec allowing each of
// them through, which its kind alone would not. The additions are the VM's
// owner's to name, unlike a variable that happens to be in the agent's own
// environment, which the kind's list still keeps out. spec is a copy: the
// kind's own list is shared and is not grown. A Codex chat handed its key is
// also told to sign in with it (acpagent.WithKeyLogin).
func withHanded(spec acpagent.Spec, env, handed []string) (acpagent.Spec, []string) {
	if len(handed) == 0 {
		return spec, env
	}
	spec.EnvAllowlist = slices.Clone(spec.EnvAllowlist)
	for _, entry := range handed {
		name, _, _ := strings.Cut(entry, "=")
		spec.EnvAllowlist = append(spec.EnvAllowlist, name)
	}
	return acpagent.WithKeyLogin(spec, append(slices.Clone(env), handed...))
}
