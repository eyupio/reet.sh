package terminalproto

import "regexp"

// VMAgentsFeature lets a machine say which agents its template has and which of its own the template lacks
// (VMHost.Agents, Lacks, Rebuilding, RebuildFailed), and lets the controller ask it to make the template again with
// them (VMTemplate).
const VMAgentsFeature = "vm-agents-v1"

// SupportsVMAgents reports whether features includes vm-agents-v1.
func SupportsVMAgents(features string) bool { return ParseFeatures(features).Has(VMAgentsFeature) }

// MaxVMAgents bounds VMHost.Agents and Lacks; MaxVMRebuildFailed bounds the sentence of a failed rebuild.
const (
	MaxVMAgents        = 16
	MaxVMRebuildFailed = 400
)

var vmAgentRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func validVMAgents(ids []string) bool {
	if len(ids) > MaxVMAgents {
		return false
	}
	for _, id := range ids {
		if !vmAgentRE.MatchString(id) {
			return false
		}
	}
	return true
}

// VMTemplate asks the machine to make its template again, in the background, with the agents it has and those the
// template has. It is sent only to a connection that negotiated vm-agents-v1.
type VMTemplate struct{}

func (VMTemplate) kind() string { return "vm_template" }
func (VMTemplate) valid() bool  { return true }

// VMTemplateResult answers a VMTemplate. Without a Reason the template is being made again; the report says when it
// is done (VMHost.Rebuilding, RebuildFailed). VMMakeDenied: VMs or terminal access are off. VMMakeFailed: it was not
// begun, and Detail is the machine's sentence why.
type VMTemplateResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}

func (VMTemplateResult) kind() string  { return "vm_template_result" }
func (r VMTemplateResult) valid() bool { return validVMAnswer(r.Reason, r.Detail) }
