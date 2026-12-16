package terminalproto

// VMEndFeature lets the controller ask a machine to end one of its VMs.
const VMEndFeature = "vm-end-v1"

// SupportsVMEnd reports whether features includes vm-end-v1.
func SupportsVMEnd(features string) bool { return ParseFeatures(features).Has(VMEndFeature) }

// VMEnd asks the machine to destroy the VM called Name: to end it and
// delete its disk. With Keep it is shut down and its disk kept. A VM the
// machine does not have is ended already. It is sent only to a connection
// that negotiated vm-end-v1.
type VMEnd struct {
	Name string `json:"name"`
	Keep bool   `json:"keep,omitempty"`
}

func (VMEnd) kind() string  { return "vm_end" }
func (e VMEnd) valid() bool { return vmNameRE.MatchString(e.Name) }

// VMEndResult answers a VMEnd. Without a Reason the VM is gone, or with
// Keep is stopped. With one nothing is promised; Detail is the machine's
// own sentence about a failure.
type VMEndResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
	// DiskBytes is what the kept VM's disk takes on the machine. It is sent
	// only where vm-again-v1 was agreed, and only with no Reason.
	DiskBytes int64 `json:"diskBytes,omitempty"`
}

func (VMEndResult) kind() string { return "vm_end_result" }
func (r VMEndResult) valid() bool {
	return validVMAnswer(r.Reason, r.Detail) && r.DiskBytes >= 0 && r.DiskBytes <= MaxCounter && (r.Reason == "" || r.DiskBytes == 0)
}
