package terminalproto

// VMLimitsFeature lets a machine say how many of its VMs run (VMHost.Running), and lets the controller ask it to
// change its VM limits (VMLimits), as reet agent vm limits does on it.
const VMLimitsFeature = "vm-limits-v1"

// SupportsVMLimits reports whether features includes vm-limits-v1.
func SupportsVMLimits(features string) bool { return ParseFeatures(features).Has(VMLimitsFeature) }

// VMLimits asks the machine to change its VM limits. One left at 0 stays as it is. The machine decides what it can
// take, and VMs that run already keep what they have. It is sent only to a connection that negotiated vm-limits-v1.
type VMLimits struct {
	MaxVMs    int `json:"maxVMs,omitempty"`
	CPUs      int `json:"cpus,omitempty"`
	MemoryMiB int `json:"memoryMiB,omitempty"`
	DiskGiB   int `json:"diskGiB,omitempty"`
}

func (VMLimits) kind() string { return "vm_limits" }
func (l VMLimits) valid() bool {
	for _, limit := range []int{l.MaxVMs, l.CPUs, l.MemoryMiB, l.DiskGiB} {
		if limit < 0 || limit > maxVMHostLimit {
			return false
		}
	}
	return l != VMLimits{}
}

// VMLimitsResult answers a VMLimits. Without a Reason the limits are saved. VMMakeDenied: VMs or terminal access are
// off. VMMakeFailed: nothing was changed, and Detail is the machine's sentence why.
type VMLimitsResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}

func (VMLimitsResult) kind() string  { return "vm_limits_result" }
func (r VMLimitsResult) valid() bool { return validVMAnswer(r.Reason, r.Detail) }
