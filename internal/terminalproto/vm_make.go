package terminalproto

import "regexp"

// VMMakeFeature lets the controller ask a machine that hosts VMs to make
// one. A machine offers it only while its owner has VMs on.
const VMMakeFeature = "vm-make-v1"

// MaxVMMakeDetail bounds the sentence a machine sends with a failure.
const MaxVMMakeDetail = 300

// SupportsVMMake reports whether features includes vm-make-v1.
func SupportsVMMake(features string) bool { return ParseFeatures(features).Has(VMMakeFeature) }

// VMAgainFeature lets the controller ask a machine to start a VM it kept, and
// lets the machine say what a kept VM's disk takes.
const VMAgainFeature = "vm-again-v1"

// SupportsVMAgain reports whether features includes vm-again-v1.
func SupportsVMAgain(features string) bool { return ParseFeatures(features).Has(VMAgainFeature) }

// vmNameRE is a VM's name on its host, as the host itself checks it.
var vmNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// VMMake asks the machine to make a VM called Name from its template, start
// it and enrol it under itself. It is sent only to a connection that
// negotiated vm-make-v1.
type VMMake struct {
	Name string `json:"name"`
	// Again boots the VM of that name the machine already has, kept from
	// before, and makes none. It is sent only where vm-again-v1 was agreed.
	Again bool `json:"again,omitempty"`
}

func (VMMake) kind() string  { return "vm_make" }
func (m VMMake) valid() bool { return vmNameRE.MatchString(m.Name) }

// VMMakeReason says why no VM was made.
type VMMakeReason string

const (
	// VMMakeBusy: the machine is already making one; nothing was started.
	VMMakeBusy VMMakeReason = "busy"
	// VMMakeDenied: the machine's owner has VMs, or terminal access, off.
	VMMakeDenied VMMakeReason = "denied"
	// VMMakeTimedOut: the machine ran out of time, and removed what it made.
	VMMakeTimedOut VMMakeReason = "timed_out"
	// VMMakeFailed: the VM was not made, or did not enrol and was removed.
	VMMakeFailed VMMakeReason = "failed"
)

func (r VMMakeReason) valid() bool {
	switch r {
	case VMMakeBusy, VMMakeDenied, VMMakeTimedOut, VMMakeFailed:
		return true
	}
	return false
}

// VMMakeResult answers a VMMake. Without a Reason the VM runs, is enrolled
// under the machine and holds its sign-ins. With one there is no such VM;
// Detail is the machine's own sentence about a failure, and never holds a
// sign-in or an enrolment code.
type VMMakeResult struct {
	Reason VMMakeReason `json:"reason,omitempty"`
	Detail string       `json:"detail,omitempty"`
}

func (VMMakeResult) kind() string  { return "vm_make_result" }
func (r VMMakeResult) valid() bool { return validVMAnswer(r.Reason, r.Detail) }

// validVMAnswer is the rule for a machine's answer about a VM: a known
// reason or none, and a sentence only with a failure.
func validVMAnswer(reason VMMakeReason, detail string) bool {
	if reason != VMMakeFailed {
		return detail == "" && (reason == "" || reason.valid())
	}
	return plainText(detail, MaxVMMakeDetail)
}
