package terminalproto

import (
	"regexp"
	"slices"
)

// VMHostFeature negotiates the VMHost capability: what a machine whose owner
// turned VMs on (reet agent vm on) says about hosting them. A controller
// changes none of it by the report; VMLimits asks for other limits.
const VMHostFeature = "vm-host-v1"

const (
	// MaxVMHostMissing bounds the reasons in one report.
	MaxVMHostMissing = 12
	maxVMHostReason  = 300
	maxVMHostSignIns = 16
	// maxVMHostLimit is far above any limit a machine accepts; it only keeps a number a number.
	maxVMHostLimit = 1 << 20
)

// SupportsVMHost reports whether features includes vm-host-v1.
func SupportsVMHost(features string) bool { return ParseFeatures(features).Has(VMHostFeature) }

// VMOnlyFeature lets a machine's VMHost report say it is set to VM only: it starts agents in its VMs and refuses
// one on itself. A controller from before it refuses a field it does not know, so the word travels only where
// this was agreed; the machine refuses all the same.
const VMOnlyFeature = "vm-only-v1"

// SupportsVMOnly reports whether features includes vm-only-v1.
func SupportsVMOnly(features string) bool { return ParseFeatures(features).Has(VMOnlyFeature) }

// VMHost is a machine's own account of whether it can host VMs. It names the
// sign-ins its VMs are handed and never holds one.
type VMHost struct {
	// Missing is what keeps the machine from hosting VMs, a sentence each,
	// in the machine's words. None means it can.
	Missing []string `json:"missing,omitempty"`
	// TemplateAt is when the template was made, in Unix seconds; 0 with none.
	TemplateAt int64 `json:"templateAt,omitempty"`
	// The limits: how many VMs run at once, and what each may have.
	MaxVMs    int `json:"maxVMs"`
	CPUs      int `json:"cpus"`
	MemoryMiB int `json:"memoryMiB"`
	DiskGiB   int `json:"diskGiB"`
	// Running is how many VMs take a place under MaxVMs now, as a start counts them; nil from a machine that does not
	// say. Sent only where vm-limits-v1 was agreed.
	Running *int `json:"running,omitempty"`
	// SignIns names what each VM is handed when it starts, sorted.
	SignIns []string `json:"signIns,omitempty"`
	// Only says the machine starts no agent on itself (reet agent vm only on). Sent only where vm-only-v1 was
	// agreed.
	Only bool `json:"only,omitempty"`
	// Copy says the template has reet-work.service, so a folder can be copied in and its work brought back. Sent
	// only where vm-copy-v1 was agreed.
	Copy bool `json:"copy,omitempty"`
	// Agents are the agents reet put in the template, and Lacks those this machine has that the template does not,
	// by preset id. Rebuilding says the machine is making the template again now; RebuildFailed is why the last time
	// failed. Sent only where vm-agents-v1 was agreed.
	Agents        []string `json:"agents,omitempty"`
	Lacks         []string `json:"lacks,omitempty"`
	Rebuilding    bool     `json:"rebuilding,omitempty"`
	RebuildFailed string   `json:"rebuildFailed,omitempty"`
}

// HasAgents is whether the report says anything only vm-agents-v1 carries.
func (v VMHost) HasAgents() bool {
	return len(v.Agents) > 0 || len(v.Lacks) > 0 || v.Rebuilding || v.RebuildFailed != ""
}

var vmHostSignInRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// Valid bounds every part of a report, which a controller stores and shows.
func (v VMHost) Valid() bool {
	if len(v.Missing) > MaxVMHostMissing || len(v.SignIns) > maxVMHostSignIns || v.TemplateAt < 0 || v.TemplateAt > MaxCounter ||
		!validVMAgents(v.Agents) || !validVMAgents(v.Lacks) || v.RebuildFailed != "" && !plainText(v.RebuildFailed, MaxVMRebuildFailed) {
		return false
	}
	if v.Running != nil && (*v.Running < 0 || *v.Running > maxVMHostLimit) {
		return false
	}
	for _, reason := range v.Missing {
		if reason == "" || !plainText(reason, maxVMHostReason) {
			return false
		}
	}
	for _, limit := range []int{v.MaxVMs, v.CPUs, v.MemoryMiB, v.DiskGiB} {
		if limit < 1 || limit > maxVMHostLimit {
			return false
		}
	}
	for i, name := range v.SignIns {
		if !vmHostSignInRE.MatchString(name) || (i > 0 && v.SignIns[i-1] >= name) {
			return false
		}
	}
	return slices.IsSorted(v.SignIns)
}
