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
	// Bring takes the work done on the copied folder out of the VM and lands it beside Dir. It is sent only where
	// vm-copy-v1 was agreed, and never with Keep.
	Bring *VMBring `json:"bring,omitempty"`
}

// VMBring names the folder the VM's work lands beside.
type VMBring struct {
	Dir string `json:"dir"`
}

func (VMEnd) kind() string { return "vm_end" }
func (e VMEnd) valid() bool {
	return vmNameRE.MatchString(e.Name) && (e.Bring == nil || !e.Keep && validDir(e.Bring.Dir))
}

// VMWork is what landed from a VM: a branch or a patch beside the folder, and what changed. The host names the
// branch and the patch itself; nothing here is the guest's own word except Names, which the host has cleaned.
type VMWork struct {
	Branch string   `json:"branch,omitempty"`
	Patch  string   `json:"patch,omitempty"`
	Files  int      `json:"files"`
	Names  []string `json:"names,omitempty"`
}

func (w VMWork) valid() bool {
	if w.Files < 0 || int64(w.Files) > MaxCounter || len(w.Names) > MaxVMWorkNames || (w.Branch != "" && !workBranchRE.MatchString(w.Branch)) ||
		(w.Patch != "" && !validPatch(w.Patch)) || (w.Branch != "" && w.Patch != "") {
		return false
	}
	for _, name := range w.Names {
		if name == "" || !plainText(name, MaxVMWorkName) {
			return false
		}
	}
	return true
}

// VMEndResult answers a VMEnd. Without a Reason the VM is gone, or with
// Keep is stopped. With one nothing is promised; Detail is the machine's
// own sentence about a failure.
type VMEndResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
	// DiskBytes is what the kept VM's disk takes on the machine. It is sent
	// only where vm-again-v1 was agreed, and only with no Reason.
	DiskBytes int64 `json:"diskBytes,omitempty"`
	// Work is what a bring landed, sent only with no Reason and only where vm-copy-v1 was agreed.
	Work *VMWork `json:"work,omitempty"`
}

func (VMEndResult) kind() string { return "vm_end_result" }
func (r VMEndResult) valid() bool {
	return validVMAnswer(r.Reason, r.Detail) && (r.Work == nil || r.Reason == "" && r.Work.valid()) && r.DiskBytes >= 0 && r.DiskBytes <= MaxCounter && (r.Reason == "" || r.DiskBytes == 0)
}
